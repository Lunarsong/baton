package identity

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"baton/internal/api"
	"baton/internal/check"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
)

// Workspace grants (BAT-4, BAT-D134 A): a person who runs the server lets
// one agent, over one connection, make a few workspaces before a date
// (workspace_grant.create), and the agent makes each one itself
// (provision.workspace_create). The giver, from the grant's row and never
// from the call, is the admin of each.
//
// A grant is its giver's right, lent: it ends for good, in the command that
// does it, once the giver no longer runs the server or is disabled, its
// agent is disabled, or its connection is revoked or gets another token
// (endWorkspaceGrants). Each use reads all of that again, for a change
// recorded by a program that knows no such grants.

const workspaceGrantPrefix = "wg"

// workspaceGrantShown is how long after it is over workspace_grant.list
// still lists a grant.
const workspaceGrantShown = 30 * 24 * time.Hour

// A workspace grant's end_reason.
const (
	grantEnded              = "ended"
	grantGiver              = "giver"
	grantAgent              = "agent"
	grantConnectionRevoked  = "connection_revoked"
	grantConnectionReplaced = "connection_replaced"
)

var (
	guardWGOwn = guard.Declare("workspace_grant_own",
		"any connection of any agent makes a workspace under a workspace grant, not only the one it was given to")
	guardWGExpiry = guard.Declare("workspace_grant_expiry",
		"a workspace grant makes a workspace after it expired")
	guardWGCount = guard.Declare("workspace_grant_count",
		"a workspace grant makes more workspaces than its giver allowed")
	guardWGRecheck = guard.Declare("workspace_grant_recheck",
		"a workspace grant is used without reading again whether its giver still runs the server, and its connection still stands")
	guardWGEnds = guard.Declare("workspace_grant_ends",
		"a workspace grant outlives its giver's right, its agent or its connection: it works again once they return, or over a new token")
	guardWGOne = guard.Declare("workspace_grant_one",
		"a connection may have several live workspace grants, so ending the one a person sees leaves another")
	guardWGPrefix = guard.Declare("workspace_grant_prefix",
		"an agent makes a workspace whose key does not start as its grant says")
	guardWGPinned = guard.Declare("workspace_grant_pinned",
		"an agent joins a workspace it makes with whatever its connection holds by then, not what the giver read")
	guardWGLikes = guard.Declare("workspace_grant_likes",
		"an agent makes, with no one looking, a workspace that could be taken for another")
	guardWGAlike = guard.Declare("workspace_grant_alike",
		"a refused key tells the agent whether a workspace has it or one only looks like it, and so which keys exist")
	guardWGSeen = guard.Declare("workspace_grant_seen",
		"workspace_grant.list shows every grant to anyone")
	guardWGProvision = guard.Declare("workspace_grant_provision",
		"a workspace grant is given to a connection that can never use it: one that is over, or holds no provision")
	guardWGCheck = guard.Declare("workspace_grant_check",
		"Check says nothing of a workspace an agent made under the person's grant, so they may not learn that it exists")
	guardWGAudit = guard.Declare("workspace_grant_audit",
		"audit verify passes a workspace an agent made under no grant, and a grant that counts, allows or ended other than its events say")
)

// workspaceGrant is a workspace_grant row, with what stands of the giver,
// the agent and the connection now.
type workspaceGrant struct {
	ID, AgentID, ConnectionID, GiverID string
	Max, Used                          int
	Prefix                             string
	JoinRoles, JoinScopes              []string // nil when it joins none
	ExpiresAt, CreatedAt, Version      int64
	EndedAt                            sql.NullInt64
	EndedBy, EndReason                 string

	Agent, Giver, HostLabel string
	giverRuns               bool // still runs the server, and is not disabled
	agentActive             bool
	held                    []string // what the connection holds
	connectionStands        bool     // enrolled and not revoked
	connectionExpires       sql.NullInt64
}

const workspaceGrantSelect = `SELECT g.id, g.agent_id, g.connection_id, g.giver, g.max_count, g.used_count, g.key_prefix,
	g.join_roles, g.join_scopes, g.expires_at, g.created_at, g.version, g.ended_at, COALESCE(g.ended_by, ''), COALESCE(g.end_reason, ''),
	a.handle, p.handle, m.host_label, p.operator, p.disabled_at, a.disabled_at, m.scopes, m.enrolled_at, m.revoked_at, m.expires_at
	FROM workspace_grant g JOIN actor a ON a.id = g.agent_id JOIN actor p ON p.id = g.giver JOIN connection m ON m.id = g.connection_id`

// workspaceGrants reads the grants where names, newest first.
func workspaceGrants(ctx context.Context, q store.Queryer, where string, args ...any) ([]*workspaceGrant, error) {
	rows, err := q.QueryContext(ctx, workspaceGrantSelect+" "+where+" ORDER BY g.created_at DESC, g.id DESC", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*workspaceGrant
	for rows.Next() {
		var g workspaceGrant
		var roles sql.NullString
		var scopes, held string
		var operator int64
		var giverOff, agentOff, enrolled, revoked sql.NullInt64
		if err := rows.Scan(&g.ID, &g.AgentID, &g.ConnectionID, &g.GiverID, &g.Max, &g.Used, &g.Prefix, &roles, &scopes, &g.ExpiresAt, &g.CreatedAt,
			&g.Version, &g.EndedAt, &g.EndedBy, &g.EndReason, &g.Agent, &g.Giver, &g.HostLabel, &operator, &giverOff, &agentOff, &held, &enrolled,
			&revoked, &g.connectionExpires); err != nil {
			return nil, err
		}
		if roles.Valid {
			if err := errors.Join(unmarshal(roles.String, &g.JoinRoles), unmarshal(scopes, &g.JoinScopes)); err != nil {
				return nil, fmt.Errorf("workspace grant %s: %w", g.ID, err)
			}
		}
		if err := unmarshal(held, &g.held); err != nil {
			return nil, fmt.Errorf("connection %s scopes: %w", g.ConnectionID, err)
		}
		g.giverRuns = operator == 1 && !giverOff.Valid
		g.agentActive = !agentOff.Valid
		g.connectionStands = enrolled.Valid && !revoked.Valid
		out = append(out, &g)
	}
	return out, rows.Err()
}

// workspaceGrantBy reads one grant; nil when there is none.
func workspaceGrantBy(ctx context.Context, q store.Queryer, id string) (*workspaceGrant, error) {
	l, err := workspaceGrants(ctx, q, "WHERE g.id = ?", id)
	if err != nil || len(l) == 0 {
		return nil, err
	}
	return l[0], nil
}

func (g *workspaceGrant) ref() api.WorkspaceGrantRef {
	return api.WorkspaceGrantRef{ID: g.ID, Version: g.Version}
}

// lapsed is why a grant nobody ended is over all the same, or "": the
// giver's right, the agent or the connection is gone.
func (g *workspaceGrant) lapsed() string {
	switch {
	case guardWGRecheck.Off():
		return ""
	case !g.giverRuns:
		return grantGiver
	case !g.agentActive:
		return grantAgent
	case !g.connectionStands:
		return grantConnectionRevoked
	}
	return ""
}

// state is the one reading of whether a grant is live, for its use, its
// list and the giving of another: the state, and why when it ended. It
// expires with its connection, if that is sooner.
func (g *workspaceGrant) state(now int64) (state, why string) {
	switch why := g.lapsed(); {
	case g.EndedAt.Valid:
		return "ended", g.EndReason
	case g.Used >= g.Max && !guardWGCount.Off():
		return "used_up", ""
	case (now >= g.ExpiresAt || g.connectionExpires.Valid && now >= g.connectionExpires.Int64) && !guardWGExpiry.Off():
		return "expired", ""
	case why != "":
		return "ended", why
	}
	return "live", ""
}

// joinChanged reports that the connection holds other scopes than the
// grant's giver read, so that the agent would join with more, or less.
func (g *workspaceGrant) joinChanged() bool {
	return g.JoinRoles != nil && !sameList(g.JoinScopes, g.held)
}

// sameList says two lists hold the same words, in any order.
func sameList(a, b []string) bool { return slices.Equal(sortedCopy(a), sortedCopy(b)) }

func (s *svc) bindWorkspaceGrant(r *registry.Registry) {
	core.BindWrite(r, "workspace_grant.create", core.Write[api.WorkspaceGrantCreateIn, workspaceGrantTarget, api.WorkspaceGrantCreateOut]{
		Load: func(c *core.Cmd, in *api.WorkspaceGrantCreateIn) (*workspaceGrantTarget, error) {
			t := &workspaceGrantTarget{}
			var err error
			if t.m, err = connectionByID(c.Ctx, c.Q, in.Body.Connection); err != nil || t.m == nil {
				return t, err
			}
			if t.agent, err = actorBy(c.Ctx, c.Q, "id", t.m.AgentID); err != nil {
				return nil, err
			}
			t.others, err = workspaceGrants(c.Ctx, c.Q, "WHERE g.connection_id = ? AND g.ended_at IS NULL", t.m.ID)
			return t, err
		},
		Rules: s.workspaceGrantRules,
		Apply: s.createWorkspaceGrant,
	})
	core.BindRead(r, "workspace_grant.list", s.listWorkspaceGrants)
	core.BindWrite(r, "workspace_grant.end", core.Write[api.WorkspaceGrantEndIn, workspaceGrant, api.WorkspaceGrantEndOut]{
		Load: func(c *core.Cmd, in *api.WorkspaceGrantEndIn) (*workspaceGrant, error) {
			g, err := workspaceGrantBy(c.Ctx, c.Q, in.ID)
			if err == nil && g == nil {
				return nil, notFound("Workspace grant", in.ID)
			}
			return g, err
		},
		Rules: func(c *core.Cmd, in *api.WorkspaceGrantEndIn, g *workspaceGrant, v *core.Violations) {
			// One that only lapsed (state's recheck) is still ended for good.
			if state, _ := g.state(c.Now); g.EndedAt.Valid || state == "used_up" || state == "expired" {
				p := problem.RequestClosed("The workspace grant is over already: it "+
					map[string]string{"ended": "ended", "used_up": "made every workspace it allows", "expired": "expired"}[state]+".", state)
				p.Fix = "workspace_grant.list says when, and who ended it."
				v.Add(p)
			}
		},
		Apply: func(c *core.Cmd, in *api.WorkspaceGrantEndIn, g *workspaceGrant) (*api.WorkspaceGrantEndOut, error) {
			seq, err := endWorkspaceGrant(c, g.ID, g.Version, grantEnded)
			if err != nil {
				return nil, err
			}
			g.Version++
			return &api.WorkspaceGrantEndOut{Grant: g.ref(), UsedCount: g.Used, EventSeq: seq}, nil
		},
	})
}

// workspaceGrantTarget is what workspace_grant.create's phases share.
type workspaceGrantTarget struct {
	m      *connection
	agent  *actorRow
	others []*workspaceGrant // the connection's own that nobody ended
}

// workspaceGrantRules is workspace_grant.create's stage 10: a connection
// that can use the grant and has no live one, and a join that says what the
// connection holds.
func (s *svc) workspaceGrantRules(c *core.Cmd, in *api.WorkspaceGrantCreateIn, t *workspaceGrantTarget, v *core.Violations) {
	b := &in.Body
	why := ""
	switch {
	case t.m == nil:
		v.Add(connectionRef("No connection is "+b.Connection+".", "workspace_grant.list with connections=true lists those a grant may be given to."))
		return
	case guardWGProvision.Off():
	case !t.m.EnrolledAt.Valid:
		why = "is not enrolled yet"
	case t.m.RevokedAt.Valid:
		why = "was revoked"
	case t.m.ExpiresAt.Valid && t.m.ExpiresAt.Int64 <= c.Now:
		why = "has expired"
	case t.agent.DisabledAt.Valid:
		why = "is of a disabled agent"
	case !contains(t.m.Scopes, registry.Provision.String()):
		why = "doesn't hold provision, which making a workspace needs"
	}
	if why != "" {
		v.Add(connectionRef(fmt.Sprintf("%s's connection on %s %s.", t.agent.Handle, t.m.HostLabel, why),
			"workspace_grant.list with connections=true lists those a grant may be given to."))
	}
	for _, g := range t.others {
		if state, _ := g.state(c.Now); state == "live" && !guardWGOne.Off() {
			p := problem.Validation("connection", fmt.Sprintf("%s's connection on %s has a live grant already, %s.", g.Agent, g.HostLabel, g.ID))
			p.Fix = "End that one first (workspace_grant.end)."
			v.Add(p)
		}
	}
	if b.Join == nil {
		return
	}
	if p := core.Workspaces().JoinRoles("join.roles", b.Join.Roles); p != nil {
		v.Add(p)
	}
	if sent := b.Join.Scopes; len(sent) > 0 && !sameList(sent, t.m.Scopes) {
		p := problem.Validation("join.scopes", fmt.Sprintf("The connection holds %s by now, which is what %s may do in each workspace it joins.",
			strings.Join(t.m.Scopes, ", "), t.agent.Handle))
		p.Fix = "Read them, then send the grant again."
		v.Add(p)
	}
}

func connectionRef(detail, fix string) *problem.Problem {
	p := problem.InvalidReference(detail, fix)
	p.Field = "connection"
	return p
}

func (s *svc) createWorkspaceGrant(c *core.Cmd, in *api.WorkspaceGrantCreateIn, t *workspaceGrantTarget) (*api.WorkspaceGrantCreateOut, error) {
	b := &in.Body
	g := &workspaceGrant{ID: newID(workspaceGrantPrefix), Version: 1, ExpiresAt: c.Now + int64(b.ExpiresInDays)*24*time.Hour.Milliseconds()}
	if t.m.ExpiresAt.Valid {
		g.ExpiresAt = min(g.ExpiresAt, t.m.ExpiresAt.Int64)
	}
	var roles any
	scopes := []string{}
	payload := map[string]any{"grant": g.ID, "agent": t.agent.Handle, "connection": t.m.ID, "max_count": b.MaxCount, "expires_at": g.ExpiresAt}
	if b.KeyPrefix != "" {
		payload["key_prefix"] = b.KeyPrefix
	}
	out := &api.WorkspaceGrantCreateOut{Grant: g.ref(), Agent: t.agent.Handle, ExpiresAt: g.ExpiresAt}
	if b.Join != nil {
		roles, scopes, out.Scopes = jsonText(b.Join.Roles), t.m.Scopes, t.m.Scopes
		payload["join_roles"], payload["join_scopes"] = b.Join.Roles, scopes
	}
	if _, err := c.Tx.ExecContext(c.Ctx, `INSERT INTO workspace_grant (id, agent_id, connection_id, giver, max_count, key_prefix, join_roles, join_scopes,
		expires_at, created_at, created_by, updated_at, updated_by) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		g.ID, t.agent.ID, t.m.ID, c.Actor.ID, b.MaxCount, b.KeyPrefix, roles, jsonText(scopes), g.ExpiresAt, c.Now, by(c), c.Now, by(c)); err != nil {
		return nil, err
	}
	var err error
	out.EventSeq, err = c.Emit(core.EventIn{Stream: core.Instance, Type: "workspace_grant.created", ObjectType: "workspace_grant", ObjectID: g.ID,
		VersionAfter: 1, Payload: payload})
	return out, err
}

// endWorkspaceGrant ends the grant id, at version, for good.
func endWorkspaceGrant(c *core.Cmd, id string, version int64, reason string) (int64, error) {
	if _, err := c.Tx.ExecContext(c.Ctx, `UPDATE workspace_grant SET ended_at = ?, ended_by = ?, end_reason = ?, version = version + 1, updated_at = ?,
		updated_by = ? WHERE id = ? AND ended_at IS NULL`, c.Now, by(c), reason, c.Now, by(c), id); err != nil {
		return 0, err
	}
	return c.Emit(core.EventIn{Stream: core.Instance, Type: "workspace_grant.ended", ObjectType: "workspace_grant", ObjectID: id,
		VersionAfter: version + 1, Payload: map[string]any{"grant": id, "reason": reason}})
}

// endWorkspaceGrants ends, in the command that takes away what they rest
// on, the workspace grants whose column (giver, agent_id or connection_id)
// is id: the giver's right to run the server, the agent, the connection or
// its token. One that expired or was used up is over already. It returns the
// last event's sequence, or 0.
func endWorkspaceGrants(c *core.Cmd, column, id, reason string) (int64, error) {
	if guardWGEnds.Off() {
		return 0, nil
	}
	rows, err := c.Q.QueryContext(c.Ctx, "SELECT id, version FROM workspace_grant WHERE "+column+
		" = ? AND ended_at IS NULL AND used_count < max_count AND expires_at > ? ORDER BY created_at, id", id, c.Now)
	if err != nil {
		return 0, err
	}
	var live []workspaceGrant
	for rows.Next() {
		var g workspaceGrant
		if err := rows.Scan(&g.ID, &g.Version); err != nil {
			rows.Close()
			return 0, err
		}
		live = append(live, g)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	var seq int64
	for _, g := range live {
		if seq, err = endWorkspaceGrant(c, g.ID, g.Version, reason); err != nil {
			return 0, err
		}
	}
	return seq, nil
}

// listWorkspaceGrants is workspace_grant.list: an operator's on the web
// lists every grant, an agent's session its own, and anyone else's none
// (guard workspace_grant_seen).
func (s *svc) listWorkspaceGrants(ctx context.Context, c *core.ReadCmd, in *api.WorkspaceGrantListIn) (*api.WorkspaceGrantListOut, error) {
	var out *api.WorkspaceGrantListOut
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		out = &api.WorkspaceGrantListOut{Grants: []api.WorkspaceGrantRow{}}
		all := c.Actor.Kind == core.KindHuman && c.Actor.Cred == core.CredWebSession && c.Actor.Operator || guardWGSeen.Off()
		where, args := "WHERE g.agent_id = ?", []any{c.Actor.ID}
		if all {
			where, args = "WHERE 1 = 1", nil
		}
		if in.Agent != "" {
			where, args = where+" AND a.handle = ?", append(args, in.Agent)
		}
		read, err := workspaceGrants(ctx, q, where, args...)
		if err != nil {
			return err
		}
		// Live ones first, then those over for no longer than a month.
		var live, over []*workspaceGrant
		for _, g := range read {
			at := min(g.ExpiresAt, c.Now)
			if g.EndedAt.Valid {
				at = g.EndedAt.Int64
			}
			switch state, _ := g.state(c.Now); {
			case state == "live":
				live = append(live, g)
			case at > c.Now-workspaceGrantShown.Milliseconds():
				over = append(over, g)
			}
		}
		list := append(live, over...)
		out.Total = len(list)
		if all && in.Connections {
			if err := grantConnections(ctx, q, c.Now, in.Agent, live, out); err != nil {
				return err
			}
		}
		if in.Cursor != "" {
			i := slices.IndexFunc(list, func(g *workspaceGrant) bool { return g.ID == in.Cursor })
			if i < 0 {
				return problem.Validation("cursor", "The cursor is not one workspace_grant.list gave, or its grant is no longer listed.")
			}
			list = list[i+1:]
		}
		limit := in.Limit
		if limit <= 0 {
			limit = 20
		}
		more := len(list) > limit
		if more {
			list = list[:limit]
		}
		page, err := workspaceGrantRows(ctx, q, list, c.Now)
		if err != nil {
			return err
		}
		size := func() int {
			one := *out
			one.Connections = nil
			return core.EncodedLen(&one)
		}
		fitPage(len(page), func(k int) {
			out.Grants, out.NextCursor = page[:k], ""
			if k < len(page) || more {
				out.NextCursor = page[k-1].ID
			}
		}, size)
		return nil
	})
	return out, err
}

// workspaceGrantRows are the grants as workspace_grant.list lists them,
// with the workspaces each one made, from its workspace_grant.used events.
func workspaceGrantRows(ctx context.Context, q store.Queryer, list []*workspaceGrant, now int64) ([]api.WorkspaceGrantRow, error) {
	out := make([]api.WorkspaceGrantRow, 0, len(list))
	var ids []string
	for _, g := range list {
		if g.EndedBy != "" {
			ids = append(ids, g.EndedBy)
		}
	}
	hs, err := handles(ctx, q, ids...)
	if err != nil {
		return nil, err
	}
	made := map[string][]api.WorkspaceGrantMade{}
	if uses, args := usedIn(list); uses != "" {
		rows, err := q.QueryContext(ctx, uses, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var id, payload string
			var m api.WorkspaceGrantMade
			if err := rows.Scan(&id, &m.At, &payload); err != nil {
				return nil, err
			}
			if err := unmarshal(payload, &m); err != nil {
				return nil, fmt.Errorf("workspace grant %s: workspace_grant.used: %w", id, err)
			}
			made[id] = append(made[id], m)
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	for _, g := range list {
		state, why := g.state(now)
		out = append(out, api.WorkspaceGrantRow{ID: g.ID, Agent: g.Agent, Connection: g.ConnectionID, HostLabel: g.HostLabel, Giver: g.Giver, State: state,
			UsedCount: g.Used, MaxCount: g.Max, KeyPrefix: g.Prefix, JoinRoles: g.JoinRoles, JoinScopes: g.JoinScopes,
			JoinChanged: state == "live" && g.joinChanged(), Made: made[g.ID], CreatedAt: g.CreatedAt, ExpiresAt: g.ExpiresAt, EndedAt: g.EndedAt.Int64,
			EndedBy: hs[g.EndedBy], EndReason: why, Version: g.Version})
	}
	return out, nil
}

// usedIn is the statement that reads the uses of the grants in list that
// made anything, or "" when none did.
func usedIn(list []*workspaceGrant) (string, []any) {
	var args []any
	for _, g := range list {
		if g.Used > 0 {
			args = append(args, g.ID)
		}
	}
	if len(args) == 0 {
		return "", nil
	}
	return `SELECT object_id, at, payload FROM event WHERE workspace_id = 0 AND type || '' = 'workspace_grant.used' AND object_id IN (?` +
		strings.Repeat(", ?", len(args)-1) + `) ORDER BY seq`, args
}

// grantConnections adds to out the connections a grant may be given to: the
// live ones of active agents that hold provision, each with the live grant
// it has.
func grantConnections(ctx context.Context, q store.Queryer, now int64, agent string, live []*workspaceGrant, out *api.WorkspaceGrantListOut) error {
	has := map[string]string{}
	for _, g := range live {
		has[g.ConnectionID] = g.ID
	}
	where, args := "", []any{core.KindAgent, now}
	if agent != "" {
		where, args = " AND a.handle = ?", append(args, agent)
	}
	rows, err := q.QueryContext(ctx, `SELECT c.id, a.handle, c.host_label, c.scopes, COALESCE(c.expires_at, 0) FROM connection c JOIN actor a ON a.id = c.agent_id
		WHERE a.kind = ? AND a.disabled_at IS NULL AND c.enrolled_at IS NOT NULL AND c.revoked_at IS NULL
		AND (c.expires_at IS NULL OR c.expires_at > ?)`+where+` ORDER BY a.handle, c.host_label, c.id`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var o api.WorkspaceGrantConnection
		var scopes string
		if err := rows.Scan(&o.ID, &o.Agent, &o.HostLabel, &scopes, &o.ExpiresAt); err != nil {
			return err
		}
		if err := unmarshal(scopes, &o.Scopes); err != nil {
			return fmt.Errorf("connection %s scopes: %w", o.ID, err)
		}
		if !contains(o.Scopes, registry.Provision.String()) {
			continue
		}
		if out.ConnectionsTotal++; out.ConnectionsTotal <= api.WorkspaceGrantConnections {
			o.Grant = has[o.ID]
			out.Connections = append(out.Connections, o)
		}
	}
	return rows.Err()
}

// workspacesMade are the person's Check rows of the workspaces agents made
// under grants they gave (guard workspace_grant_check). A row names its
// workspace in workspace only while it is among mine, the live ones the
// person is a member of, by id: one they left or archived is still told
// of. The person's grants come first (CROSS JOIN), and type || ” keeps
// SQLite, which has no statistics, on event_object, by each grant's few
// events.
func workspacesMade(ctx context.Context, q store.Queryer, human string, mine map[int64]string, since api.CheckCursor) ([]api.CheckRow, error) {
	if guardWGCheck.Off() {
		return nil, nil
	}
	rows, err := q.QueryContext(ctx, `SELECT e.seq, e.at, g.id, a.handle, e.payload FROM workspace_grant g CROSS JOIN event e
		JOIN actor a ON a.id = g.agent_id
		WHERE g.giver = ? AND e.workspace_id = 0 AND e.object_id = g.id AND e.type || '' = 'workspace_grant.used' AND e.at >= ? ORDER BY e.seq`, human, since.At)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []api.CheckRow
	for rows.Next() {
		var seq int64
		var payload string
		r := api.CheckRow{Source: api.CheckWorkspaceMade, Read: "workspace_grant.list"}
		if err := rows.Scan(&seq, &r.At, &r.Object, &r.Actor, &payload); err != nil {
			return nil, err
		}
		var used struct {
			Workspace string `json:"workspace"`
			Name      string `json:"name"`
			Used      int    `json:"used_count"`
			Max       int    `json:"max_count"`
		}
		if err := unmarshal(payload, &used); err != nil {
			return nil, fmt.Errorf("workspace grant %s: workspace_grant.used: %w", r.Object, err)
		}
		r.ID = fmt.Sprintf("e0.%d", seq)
		if slices.Contains(slices.Collect(maps.Values(mine)), used.Workspace) {
			r.Workspace = used.Workspace
		}
		core.Cut(&used.Name, core.DisplayBytes)
		r.What = fmt.Sprintf("%s made the workspace %s, %s, as you allowed (%d of %d)", r.Actor, used.Workspace, used.Name, used.Used, used.Max)
		out = append(out, r)
	}
	return out, rows.Err()
}

// workspaceGrantAudit are audit verify's checks of the workspaces agents
// made (guard workspace_grant_audit). No agent makes one any other way: an
// approved proposal's is made by its approver. A payload is canonical JSON,
// so each fact it names is one substring.
func workspaceGrantAudit() []check.Check {
	if guardWGAudit.Off() {
		return nil
	}
	return []check.Check{
		check.CountZero("a workspace an agent made without its workspace_grant.used", Group, `SELECT COUNT(*) FROM workspace w JOIN actor a ON a.id = w.created_by
			WHERE a.kind = 'agent' AND NOT EXISTS (SELECT 1 FROM event e JOIN workspace_grant g ON g.id = e.object_id AND g.agent_id = a.id
			WHERE e.workspace_id = 0 AND e.type || '' = 'workspace_grant.used' AND e.payload LIKE '%"workspace":"' || w.key || '"%')`),
		check.CountZero("a workspace grant whose used_count is not its workspace_grant.used events", Group, `SELECT COUNT(*) FROM workspace_grant g
			WHERE g.used_count <> (SELECT COUNT(*) FROM event e WHERE e.workspace_id = 0 AND e.type || '' = 'workspace_grant.used' AND e.object_id = g.id)`),
		// The payload from its connection on, as createWorkspaceGrant writes it, its names in order.
		check.CountZero("a workspace grant that allows other than its workspace_grant.created", Group, `SELECT COUNT(*) FROM workspace_grant g
			WHERE NOT EXISTS (SELECT 1 FROM event e WHERE e.workspace_id = 0 AND e.type || '' = 'workspace_grant.created' AND e.object_id = g.id
			AND e.actor_id = g.giver AND e.payload LIKE '%"connection":"' || g.connection_id || '","expires_at":' || g.expires_at || ',"grant":"' || g.id || '"'
			|| CASE WHEN g.join_roles IS NULL THEN '' ELSE ',"join_roles":' || g.join_roles || ',"join_scopes":' || g.join_scopes END
			|| CASE WHEN g.key_prefix = '' THEN '' ELSE ',"key_prefix":"' || g.key_prefix || '"' END || ',"max_count":' || g.max_count || '}')`),
		check.CountZero("a workspace grant that ended without its workspace_grant.ended, or stands after it", Group, `SELECT COUNT(*) FROM workspace_grant g
			WHERE (g.ended_at IS NOT NULL) <> EXISTS (SELECT 1 FROM event e WHERE e.workspace_id = 0 AND e.type || '' = 'workspace_grant.ended'
			AND e.object_id = g.id)`),
	}
}
