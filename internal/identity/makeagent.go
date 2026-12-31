package identity

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"baton/internal/api"
	"baton/internal/check"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
)

// A workspace's admin makes a new agent for it with agent.create (BAT-322,
// BAT-D140 A): for one workspace, which they administer, with a handle that
// can't be taken for one that exists, and AgentsMade in AgentsWindow for
// the workspace. An
// operator makes one for any workspace, or none, without the limit, and may
// confirm a handle that reads as another's.

// AgentsMade is how many new agents a workspace's admins together make in
// AgentsWindow: a handle, once used, is never free again.
const (
	AgentsMade   = 10
	AgentsWindow = 30 * 24 * time.Hour
)

var (
	guardMakeScope = guard.Declare("agent_make_scope",
		"an admin who doesn't run the server makes an agent for no workspace")
	guardMakeLikes = guard.Declare("agent_make_likes",
		"a new agent takes a handle that reads as one that exists")
	guardMakeLikeSeen = guard.Declare("agent_make_like_seen",
		"the refusal of a handle that reads as another names one the caller may not see")
	guardMakeLimit = guard.Declare("agent_make_limit",
		"a workspace's admins make any number of new agents")
	guardMakeOwn = guard.Declare("agent_make_own",
		"an agent an operator makes counts towards the limit of the workspace's admins")
	guardMakerTold = guard.Declare("agent_maker_told",
		"agent.list and agent.get tell an admin of any workspace an agent is in who made it, and for which workspace")
	guardMakeAudit = guard.Declare("agent_make_audit",
		"audit verify misses an account whose maker or workspace no agent.created tells, or that keeps no word of what one tells")
)

// newAgent is what making an agent for a workspace rests on.
type newAgent struct {
	// ws is the workspace it is made for; zero when none, or several.
	ws workspace
	// admin says its maker does so as that workspace's admin, and runs no
	// server.
	admin bool
	// like is the handle of an account the new one could be taken for, ""
	// when there is none, and seen whether the caller may see that account.
	like string
	seen bool
}

// likeOf reads which account's handle a new one could be taken for: one
// the caller may see, if any. An operator sees every one, anyone else those
// in a live workspace they are in. One whose handle is the very same is not
// among them (checkNewHandle).
func (n *newAgent) likeOf(ctx context.Context, q store.Queryer, cs *callerScope, handle string) error {
	if guardMakeLikes.Off() {
		return nil
	}
	for h := range reservedHandles {
		if core.ReadsAs(h) == core.ReadsAs(handle) {
			n.like, n.seen = h, true
		}
	}
	rows, err := q.QueryContext(ctx, "SELECT id, handle FROM actor WHERE handle <> ? ORDER BY handle", handle)
	if err != nil {
		return err
	}
	var ids []string
	names := map[string]string{}
	for rows.Next() {
		var id, h string
		if err := rows.Scan(&id, &h); err != nil {
			rows.Close()
			return err
		}
		if core.ReadsAs(h) == core.ReadsAs(handle) {
			ids, names[id] = append(ids, id), h
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	in := map[int64]bool{}
	for _, m := range cs.ms {
		in[m.WS] = true
	}
	for _, id := range ids {
		if n.seen {
			return nil
		}
		n.like, n.seen = names[id], cs.operator || guardMakeLikeSeen.Off()
		theirs, err := membershipsOf(ctx, q, id)
		if err != nil {
			return err
		}
		for _, m := range theirs {
			n.seen = n.seen || in[m.WS]
		}
	}
	return nil
}

// refuseLike refuses an admin a handle that could be taken for another's,
// which it names only when they may see that account, or is nil.
func (s *svc) refuseLike(c *core.Cmd, n *newAgent, handle string) *problem.Problem {
	if n.like == "" {
		return nil
	}
	p := problem.Validation("handle", fmt.Sprintf("The handle %s could be taken for one that exists.", handle))
	if n.seen {
		p = problem.Validation("handle", fmt.Sprintf("The handle %s could be taken for %s.", handle, n.like)).With("like", n.like)
	}
	p.Fix = "Choose a handle that can't be mistaken for another: l, i and 1 read alike, as do o and 0, and -, _ and . are read over."
	return c.Refuse(p)
}

// overLimit refuses an admin one more agent than AgentsMade in AgentsWindow
// for the workspace, made by any of its admins, or is nil. Disabled ones
// count: their handles are spent. next_at says when the first of them is
// AgentsWindow old, and who_can names operators, whose own don't count.
func (s *svc) overLimit(c *core.Cmd, n *newAgent) error {
	if !n.admin || guardMakeLimit.Off() {
		return nil
	}
	who := " AND admin_made = 1"
	if guardMakeOwn.Off() {
		who = ""
	}
	var made int
	var first sql.NullInt64
	window := AgentsWindow.Milliseconds()
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT COUNT(*), MIN(created_at) FROM actor WHERE made_for = ? AND created_at > ?"+who,
		n.ws.ID, c.Now-window).Scan(&made, &first); err != nil {
		return err
	}
	if made < AgentsMade {
		return nil
	}
	next := first.Int64 + window
	p := problem.AccessRequired(fmt.Sprintf("%s's admins have made %d new agents in the last 30 days, the most they may. They can make the next one from %s; an operator can make one now.",
		n.ws.Key, made, time.UnixMilli(next).UTC().Format("2 January 2006, 15:04 UTC")),
		c.WhoCan(core.WhoCanQuery{Operators: true, Credential: core.CredWebSession}))
	return c.Refuse(p.With("limit", AgentsMade).With("next_at", next))
}

// makeAgent makes the agent and records agent.created, with the workspace it
// is for and whether its admin made it, and extra's members. The caller
// makes it a member there in the same write.
func (s *svc) makeAgent(c *core.Cmd, handle, display string, n *newAgent, extra map[string]any) (*actorRow, int64, error) {
	p, err := s.createActor(c, core.KindAgent, handle, display, false, "")
	if err != nil {
		return nil, 0, err
	}
	payload := createdPayload(p)
	for k, v := range extra {
		payload[k] = v
	}
	if n.ws.ID > 0 {
		if _, err := c.Tx.ExecContext(c.Ctx, "UPDATE actor SET made_for = ?, admin_made = ? WHERE id = ?", n.ws.ID, boolInt(n.admin), p.ID); err != nil {
			return nil, 0, err
		}
		payload["made_for"], payload["by_admin"] = n.ws.Key, n.admin
	}
	seq, err := c.Emit(core.EventIn{Stream: core.Instance, Type: "agent.created", ObjectType: "agent", ObjectID: p.ID,
		VersionAfter: p.Version, Payload: payload})
	return p, seq, err
}

// agentMake is what agent.create's phases share.
type agentMake struct {
	newAgent
	cs  *callerScope
	all map[int64]workspace
	// taken says the handle is an account's already.
	taken bool
}

func (s *svc) loadAgentCreate(c *core.Cmd, in *api.AgentCreateIn) (*agentMake, error) {
	b := &in.Body
	t := &agentMake{}
	var err error
	if t.cs, t.all, err = s.callerOf(c.Ctx, c.Q, c.Actor); err != nil {
		return nil, err
	}
	if ids, _ := byKey(t.all, []string{b.Workspace}); len(ids) == 1 {
		t.ws = t.all[ids[0]]
		if err := c.LockWorkspaces(ids); err != nil {
			return nil, err
		}
	}
	t.admin = !t.cs.operator
	p, err := actorBy(c.Ctx, c.Q, "handle", b.Handle)
	if err != nil {
		return nil, err
	}
	t.taken = p != nil
	return t, t.likeOf(c.Ctx, c.Q, t.cs, b.Handle)
}

// authorizeAgentCreate: an operator makes any agent; anyone else one for a
// live workspace they administer, within its limit. A workspace that isn't
// there is answered as one they don't administer.
func (s *svc) authorizeAgentCreate(c *core.Cmd, in *api.AgentCreateIn, t *agentMake) error {
	b := &in.Body
	if t.admin {
		who := c.WhoCan(core.WhoCanQuery{Operators: true, Credential: core.CredWebSession})
		switch {
		case b.Workspace == "" && !guardMakeScope.Off():
			p := problem.AccessRequired("Making an agent for no workspace needs an operator; an admin makes one for a workspace.", who)
			p.Fix = "Name in workspace the one you make it for, which you administer."
			return c.Refuse(p)
		case b.Workspace != "" && (t.ws.ID == 0 || !t.cs.covers([]int64{t.ws.ID})):
			return c.Refuse(problem.AccessRequired(fmt.Sprintf("Making an agent for %s needs an admin of it, or an operator.", b.Workspace), who))
		}
	}
	if err := refuseArchivedIn(c, t.all, t.ws.ID); err != nil {
		return err
	}
	return s.overLimit(c, &t.newAgent)
}

func (s *svc) agentCreateRules(c *core.Cmd, in *api.AgentCreateIn, t *agentMake, v *core.Violations) {
	b := &in.Body
	if b.Workspace == "" && len(b.Roles) > 0 {
		v.Add(problem.Validation("roles", "Roles are the agent's in the workspace it is made for: name it in workspace."))
	}
	if b.Workspace != "" && t.ws.ID == 0 {
		p := problem.InvalidReference("Workspace "+b.Workspace+" does not exist.", "Name an existing workspace's key, or leave workspace out.")
		p.Field = "workspace"
		v.Add(p)
	}
	switch p := reservedHandle(b.Handle); {
	case p != nil:
		v.Add(p)
	case t.taken && t.admin:
		v.Add(c.Refuse(handleTaken(b.Handle)))
	case t.taken:
		v.Add(handleTaken(b.Handle))
	case t.admin:
		v.Add(s.refuseLike(c, &t.newAgent, b.Handle))
	case t.like != "" && !contains(b.Confirm, tickLikeHandle) && v.Len() == 0:
		p := problem.ConfirmationRequired(fmt.Sprintf("The handle %s could be taken for %s. List %s in confirm to make it all the same.",
			b.Handle, t.like, tickLikeHandle), []string{tickLikeHandle}).With("like", t.like)
		p.Fix = "Show the person the handle it is like, then resend with like_handle in confirm, or choose another handle."
		v.Add(c.Refuse(p))
	}
}

// createAgent makes the agent and, for a workspace, its membership there,
// in one transaction.
func (s *svc) createAgent(c *core.Cmd, in *api.AgentCreateIn, t *agentMake) (*api.AgentCreateOut, error) {
	b := &in.Body
	p, seq, err := s.makeAgent(c, b.Handle, b.DisplayName, &t.newAgent, nil)
	if err != nil {
		return nil, err
	}
	if t.ws.ID > 0 {
		if _, _, _, err := s.grantMembership(c, t.ws.ID, p, nonNilList(b.Roles), "", ""); err != nil {
			return nil, err
		}
	}
	return &api.AgentCreateOut{Agent: api.AgentCreated{Handle: p.Handle, Version: p.Version}, EventSeq: seq}, nil
}

// agentMaker is who made an agent and the workspace it was made for, by
// key, as a reader may be told: they answer for it.
type agentMaker struct{ by, ws string }

// agentMakers reads, for each of the agents, its maker and the workspace it
// was made for: for an operator, and for an admin of that workspace, alone.
// An agent made for no workspace tells an operator its maker.
func agentMakers(ctx context.Context, c *core.ReadCmd, q store.Queryer, admin map[int64]bool, agents ...*actorRow) (map[string]agentMaker, error) {
	out := map[string]agentMaker{}
	if len(agents) == 0 {
		return out, nil
	}
	args := make([]any, len(agents))
	for i, p := range agents {
		args[i] = p.ID
	}
	rows, err := q.QueryContext(ctx, `SELECT p.id, COALESCE(p.made_for, 0), COALESCE(w.key, ''), COALESCE(m.handle, '') FROM actor p
		LEFT JOIN workspace w ON w.id = p.made_for LEFT JOIN actor m ON m.id = p.created_by
		WHERE p.id IN (?`+strings.Repeat(", ?", len(args)-1)+")", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var ws int64
		var m agentMaker
		if err := rows.Scan(&id, &ws, &m.ws, &m.by); err != nil {
			return nil, err
		}
		if c.Actor.Operator || admin[ws] || guardMakerTold.Off() {
			out[id] = m
		}
	}
	return out, rows.Err()
}

// makerAudit is audit verify's check of whom each agent was made for (guard
// agent_make_audit): the account's workspace, maker and by whose say, and
// its agent.created's, are the same. A payload is canonical JSON, so each
// fact it names is one substring.
func makerAudit() []check.Check {
	if guardMakeAudit.Off() {
		return nil
	}
	return []check.Check{
		check.CountZero("an agent whose maker or workspace is not its agent.created's", Group, `SELECT COUNT(*) FROM actor p LEFT JOIN workspace w ON w.id = p.made_for
			WHERE p.kind = 'agent' AND (p.made_for IS NOT NULL OR p.admin_made <> 0) AND NOT EXISTS (SELECT 1 FROM event e
			WHERE e.workspace_id = 0 AND e.type || '' = 'agent.created' AND e.object_id = p.id AND e.actor_id = p.created_by
			AND e.payload LIKE '%"by_admin":' || CASE WHEN p.admin_made = 1 THEN 'true' ELSE 'false' END || '%'
			AND e.payload LIKE '%"made_for":"' || w.key || '"%')`),
		check.CountZero("an agent that keeps no word of the workspace its agent.created says it was made for", Group, `SELECT COUNT(*) FROM actor p
			WHERE p.kind = 'agent' AND p.made_for IS NULL AND EXISTS (SELECT 1 FROM event e
			WHERE e.workspace_id = 0 AND e.type || '' = 'agent.created' AND e.object_id = p.id AND e.payload LIKE '%"made_for":"%')`),
	}
}
