package proposal

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
)

// A proposed workspace may let its proposer in as it is approved
// (body.join; BAT-4, BAT-D133 B). The agent sends the roles; the server
// writes beside them what the proposing connection holds, since that
// applies in the new workspace too. The proposal's hash covers both, so
// what its approver reads is what the approval gives.

var guardJoinPinned = guard.Declare("workspace_join_pinned",
	"approving a workspace lets its proposer in with whatever its connection holds by then, or makes it though that connection has ended, not as the card said")

// fillJoin writes into a proposed workspace's join what the proposing
// session's connection holds, and refuses one that names anything else.
func fillJoin(c *core.Cmd, t *target) (*problem.Problem, error) {
	in, ok := t.in.(*api.WorkspaceCreateIn)
	if !ok || in.Body.Join == nil {
		return nil, nil
	}
	held, live, err := core.JoinScopes(c.Ctx, c.Q, c.Actor.ID, c.Actor.ConnectionID, c.WS, c.Now)
	if err != nil {
		return nil, err
	}
	if !live {
		p := problem.NotProposable("Only an agent joins the workspace it proposes, over the connection it proposes from.")
		p.Field = "body.join"
		p.Fix = "Leave body.join out."
		return p, nil
	}
	if sent := in.Body.Join.Scopes; len(sent) > 0 && !sameScopes(sent, held) {
		p := problem.Validation("body.join.scopes", fmt.Sprintf("The connection this is proposed from holds %s, which is what %s may do in the new workspace.",
			strings.Join(held, ", "), c.Actor.Handle))
		p.Fix = "Leave body.join.scopes out: proposal.create fills it in."
		return p, nil
	}
	in.Body.Join.Scopes = held
	return nil, t.seal()
}

// joinOf is the join of proposal r and what its connection holds now; nil
// when r lets no one in. live is false once that connection has ended.
func joinOf(ctx context.Context, q store.Queryer, r *row, now int64) (j *api.WorkspaceJoin, held []string, live bool, err error) {
	if r.Operation != workspaceCreate {
		return nil, nil, false, nil
	}
	d, err := decodeStored(r.Operation, r.Body)
	if err != nil || d.wsAdd.Join == nil {
		return nil, nil, false, err
	}
	held, live, err = core.JoinScopes(ctx, q, r.ProposedBy, r.ProposedConnection, r.WS, now)
	return d.wsAdd.Join, held, live, err
}

// joinChanged reports that the pending proposal r would let its proposer
// into the new workspace other than its card says: the connection it was
// proposed from holds other scopes by now, has ended, or was taken out of
// the proposal's workspace.
func joinChanged(ctx context.Context, q store.Queryer, r *row, now int64) (bool, error) {
	j, held, live, err := joinOf(ctx, q, r, now)
	return j != nil && !(live && sameScopes(j.Scopes, held)), err
}

// notAsShown refuses the approval of a workspace whose join has changed
// (joinChanged): 409 request_closed. The workspace is not made without its
// proposer, and no other connection of it is taken.
func notAsShown(c *core.Cmd, r *row) (*problem.Problem, error) {
	j, held, live, err := joinOf(c.Ctx, c.Q, r, c.Now)
	if err != nil || j == nil || live && sameScopes(j.Scopes, held) || guardJoinPinned.Off() {
		return nil, err
	}
	agent, err := handleOf(c.Ctx, c.Q, r.ProposedBy)
	if err != nil {
		return nil, err
	}
	why := "has been revoked, has expired or is no longer in " + r.WSKey
	if live {
		why = "holds " + strings.Join(held, ", ") + " by now"
	}
	p := problem.RequestClosed(fmt.Sprintf("%s lets %s into the new workspace with %s, over the connection it proposed from, and that connection %s. So it can no longer be approved.",
		r.Key(), agent, strings.Join(j.Scopes, ", "), why), "join_changed")
	p.Fix = fmt.Sprintf("Deny it, so that %s proposes the workspace again.", agent)
	return p, nil
}

// sameScopes says two lists hold the same scopes, in any order.
func sameScopes(a, b []string) bool {
	return slices.Equal(slices.Compact(slices.Sorted(slices.Values(a))), slices.Compact(slices.Sorted(slices.Values(b))))
}
