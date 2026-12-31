package proposal

import (
	"context"
	"fmt"
	"time"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
)

// workspaceCreate is the operation that makes a workspace. An agent
// proposes one in a workspace of its own, and names as admin the person
// who will approve it (BAT-4).
const workspaceCreate = "workspace.create"

const (
	// WorkspaceProposals is how many workspaces an agent may propose within
	// WorkspaceProposalsIn, whatever became of the proposals, so that
	// withdrawing one makes no room for another.
	WorkspaceProposals   = 3
	WorkspaceProposalsIn = 24 * time.Hour
)

var (
	guardNamedAdmin = guard.Declare("workspace_named_admin",
		"any operator approves a proposed workspace, so an agent makes someone an admin of a workspace they never agreed to")
	guardWorkspaceProposals = guard.Declare("workspace_proposals",
		"an agent proposes any number of workspaces, so it may flood the person who approves them")
	guardWorkspaceProposalsLock = guard.Declare("workspace_proposals_lock",
		"an agent's proposals of a workspace, made at once in two workspaces, are counted without waiting for each other")
	guardWorkspaceFacts = guard.Declare("workspace_facts",
		"the agent that proposed a workspace reads whether its key is used, and so which keys exist")
)

// workspaceApprover returns the id of the one person who may approve
// workspace.create's proposal r, the one it names as the new workspace's
// admin, or "" when they no longer may (core.WorkspaceApprover).
func workspaceApprover(ctx context.Context, q store.Queryer, r *row) (string, error) {
	d, err := decodeStored(r.Operation, r.Body)
	if err != nil {
		return "", err
	}
	return core.WorkspaceApprover(ctx, q, r.WS, d.wsAdd.Admin)
}

// namedAdmin reports whether a, a person on the web, is the one who may
// approve workspace.create's proposal r.
func namedAdmin(ctx context.Context, q store.Queryer, a *core.Actor, r *row) (bool, error) {
	if !a.Operator || guardNamedAdmin.Off() {
		return a.Operator, nil
	}
	id, err := workspaceApprover(ctx, q, r)
	return id != "" && id == a.ID, err
}

// approverGone reports that no one can approve the pending proposal r: it
// makes a workspace, and the person it names as admin no longer may. Its
// proposer reads it too, which tells it of a person it named itself, and
// nothing of any other.
func approverGone(ctx context.Context, q store.Queryer, r *row) (bool, error) {
	if r.Operation != workspaceCreate {
		return false, nil
	}
	id, err := workspaceApprover(ctx, q, r)
	return err == nil && id == "", err
}

// whoIsNamed is who_can for a proposed workspace: the operator it names as
// admin, or no one once they are gone (approverGone). As everywhere, only a
// person on the web is shown an operator.
func whoIsNamed(c *core.Cmd, r *row) problem.WhoCan {
	who := c.WhoCan(core.WhoCanQuery{Operators: true, Credential: core.CredWebSession})
	shown := len(who.Actors) > 0
	who.Actors = []string{}
	if gone, err := approverGone(c.Ctx, c.Q, r); err != nil || gone || !shown {
		return who
	}
	if d, err := decodeStored(r.Operation, r.Body); err == nil {
		who.Actors = append(who.Actors, d.wsAdd.Admin)
	}
	return who
}

// notNamedAdmin refuses the approval of a proposed workspace by an operator
// it does not name as admin: 403 access_required, naming the one it names,
// or saying that no one can approve it once they are gone.
func notNamedAdmin(c *core.Cmd, r *row) (*problem.Problem, error) {
	if r.Operation != workspaceCreate {
		return nil, nil
	}
	ok, err := namedAdmin(c.Ctx, c.Q, c.Actor, r)
	if err != nil || ok {
		return nil, err
	}
	d, err := decodeStored(r.Operation, r.Body)
	if err != nil {
		return nil, err
	}
	gone, err := approverGone(c.Ctx, c.Q, r)
	if err != nil {
		return nil, err
	}
	if gone {
		p := problem.AccessRequired(fmt.Sprintf("%s names %s as the new workspace's admin, who no longer runs this server or has left %s, so no one can approve it.", r.Key(), d.wsAdd.Admin, r.WSKey),
			whoCanApprove(c, r))
		p.Fix = fmt.Sprintf("Deny it, so that its proposer proposes the workspace again and names someone who runs this server and is a member of %s.", r.WSKey)
		return p, nil
	}
	p := problem.AccessRequired(fmt.Sprintf("%s names %s as the new workspace's admin, so only %s may approve it.", r.Key(), d.wsAdd.Admin, d.wsAdd.Admin),
		whoCanApprove(c, r))
	p.Fix = fmt.Sprintf("Leave it to %s, or deny it with a reason and make the workspace yourself.", d.wsAdd.Admin)
	return p, nil
}

// tooManyWorkspaces refuses an agent's proposal of a workspace past
// WorkspaceProposals within WorkspaceProposalsIn. The proposals may live in
// several workspaces, each with its own lock, so on PostgreSQL the count
// first locks the agent's row, which it holds until the proposal is
// committed; SQLite's one writer already puts them in turn.
func tooManyWorkspaces(c *core.Cmd, op string) (*problem.Problem, error) {
	if op != workspaceCreate || guardWorkspaceProposals.Off() {
		return nil, nil
	}
	if c.Engine().Store().Engine == store.Postgres && !guardWorkspaceProposalsLock.Off() {
		var id string
		if err := c.Q.QueryRowContext(c.Ctx, "SELECT id FROM actor WHERE id = ? FOR NO KEY UPDATE", c.Actor.ID).Scan(&id); err != nil {
			return nil, err
		}
	}
	var n int
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT COUNT(*) FROM proposal WHERE proposed_by = ? AND operation = ? AND created_at > ?",
		c.Actor.ID, workspaceCreate, c.Now-WorkspaceProposalsIn.Milliseconds()).Scan(&n); err != nil || n < WorkspaceProposals {
		return nil, err
	}
	p := problem.NotProposable(fmt.Sprintf("%s has proposed %d workspaces in the last 24 hours, the most it may; withdrawn and denied ones count.", c.Actor.Handle, n))
	p.Field = "operation"
	p.Fix = "Wait for the person who approves the ones that are open, or propose this one a day after the first."
	return p, nil
}

// workspaceFacts is what a new workspace's approver needs to know of the
// workspaces that exist, archived ones included: whether its key is used,
// and one it could be taken for, and whether its proposer can still join it
// as the card says. It tells which keys exist, so an operator
// on the web alone reads it, and only while the proposal is pending: once
// it is approved, its own workspace has the key.
func workspaceFacts(ctx context.Context, q store.Queryer, a *core.Actor, r *row, now int64) (*api.WorkspaceFacts, error) {
	if r.Operation != workspaceCreate || r.state(now) != StatePending {
		return nil, nil
	}
	if !(a.Kind == core.KindHuman && a.Cred == core.CredWebSession && a.Operator) && !guardWorkspaceFacts.Off() {
		return nil, nil
	}
	d, err := decodeStored(r.Operation, r.Body)
	if err != nil {
		return nil, err
	}
	f, err := core.WorkspaceLikes(ctx, q, d.wsAdd.Key, d.wsAdd.Name)
	if err != nil {
		return nil, err
	}
	f.JoinChanged, err = joinChanged(ctx, q, r, now)
	return f, err
}
