package identity

import (
	"fmt"

	"baton/internal/api"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/registry"
)

var guardAddWorkspaceScope = guard.Declare("add_workspace_scope",
	"connection.add_workspace lets an admin of the workspace add it to a connection none of whose workspaces they administer")

// addWorkspaceTarget is what connection.add_workspace's phases share.
type addWorkspaceTarget struct {
	all   map[int64]workspace
	m     *connection
	agent *actorRow
	// ws is the workspace the connection gains; 0 when no workspace has
	// the key.
	ws int64
}

// bindAddWorkspace binds connection.add_workspace (BAT-60, R214 D64): the
// connection an agent already has gains a workspace, and the agent becomes
// a member of it, in one command. The connection keeps its scopes, binding,
// expiry and responsible human, and its live token gains the workspace, so
// its powers apply there too: each is confirmed. The person acting answers
// for the agent elsewhere: an operator, or an admin of the workspace who
// also administers one the connection holds (the coordinator's "who may").
// connection.updated records the workspace and the roles under added and
// roles, for the agent's notice at its next session start (R215).
func (s *svc) bindAddWorkspace(r *registry.Registry) {
	core.BindWrite(r, "connection.add_workspace", core.Write[api.ConnectionAddWorkspaceIn, addWorkspaceTarget, api.ConnectionAddWorkspaceOut]{
		Load: func(c *core.Cmd, in *api.ConnectionAddWorkspaceIn) (*addWorkspaceTarget, error) {
			all, err := workspaces(c.Ctx, c.Q)
			if err != nil {
				return nil, err
			}
			t := &addWorkspaceTarget{all: all}
			if ids, _ := byKey(all, []string{in.Body.Workspace}); len(ids) == 1 {
				t.ws = ids[0]
			}
			if t.m, err = connectionAt(c.Ctx, c.Q, in.Handle, in.ID); err != nil || t.m == nil {
				return t, err
			}
			c.SetTarget("connection", t.m.ID)
			if t.agent, err = actorBy(c.Ctx, c.Q, "id", t.m.AgentID); err != nil {
				return nil, err
			}
			if t.ws > 0 {
				return t, c.LockWorkspaces([]int64{t.ws})
			}
			return t, nil
		},
		Authorize: func(c *core.Cmd, in *api.ConnectionAddWorkspaceIn, t *addWorkspaceTarget) error {
			cs, err := scopeOf(c.Ctx, c.Q, c.Actor)
			if err != nil {
				return err
			}
			if cs.operator {
				if t.m == nil {
					return notFound("Connection", in.ID)
				}
				// The connection's arcs level applies in the workspace too,
				// so only its admin gives it there, as connection.add.
				if t.ws > 0 {
					return s.arcsAdmin(c, cs, "Adding "+in.Body.Workspace+" to "+in.Handle+"'s connection "+clock.ShortID(t.m.ID),
						[]int64{t.ws}, []string{in.Body.Workspace}, nil, t.m.Scopes)
				}
				return nil
			}
			// Anyone else learns nothing of a connection they may not
			// change: a missing one is refused the same way.
			if t.m != nil && t.ws > 0 && cs.admin[t.ws] && (cs.sees(t.m.Workspaces) || guardAddWorkspaceScope.Off()) {
				return nil
			}
			key := in.Body.Workspace
			who := c.WhoCan(core.WhoCanQuery{Operators: true, Credential: core.CredWebSession})
			p := problem.AccessRequired(fmt.Sprintf("Adding %s to %s's connection %s needs an operator, or an admin of %s who also administers a workspace the connection already holds.",
				key, in.Handle, clock.ShortID(in.ID), key), who)
			p.Fix = fmt.Sprintf("Ask an operator, or an admin of %s who answers for %s in one of its workspaces. Or give %s a separate connection for %s, which its host enrols with a code.",
				key, in.Handle, in.Handle, key)
			return s.refuse(c, p)
		},
		Version: func(c *core.Cmd, in *api.ConnectionAddWorkspaceIn, t *addWorkspaceTarget) error {
			// An archived workspace is refused before a stale version.
			if err := refuseArchivedIn(c, t.all, t.ws); err != nil {
				return err
			}
			return c.CheckVersion(in.Body.ExpectedVersion, t.m.Version, t.m.ref())
		},
		Rules: func(c *core.Cmd, in *api.ConnectionAddWorkspaceIn, t *addWorkspaceTarget, v *core.Violations) {
			b, m, id := &in.Body, t.m, clock.ShortID(t.m.ID)
			if t.ws == 0 {
				p := problem.InvalidReference("Workspace "+b.Workspace+" does not exist.", "Name an existing workspace; workspace.list lists them.")
				p.Field = "workspace"
				v.Add(p)
			}
			switch {
			case t.agent == nil || t.agent.DisabledAt.Valid:
				v.Add(problem.InvalidReference(in.Handle+" is disabled.", "Enable it first with agent.update."))
			case m.RevokedAt.Valid:
				v.Add(problem.Validation("id", "Connection "+id+" is revoked; it can hold no more workspaces."))
			case m.ExpiresAt.Valid && m.ExpiresAt.Int64 <= c.Now:
				v.Add(problem.Validation("id", "Connection "+id+" has expired; it can hold no more workspaces."))
			case !m.EnrolledAt.Valid:
				v.Add(problem.Validation("id", "Connection "+id+" has not been enrolled yet; add the workspace once its host has enrolled."))
			case containsID(m.Workspaces, t.ws):
				v.Add(problem.Validation("workspace", "Connection "+id+" already holds "+b.Workspace+"."))
			}
			// Every power the connection holds applies in the workspace
			// too, so each is confirmed (R214 D64).
			if needed := unconfirmed(m.Scopes, nil, b.Confirm); len(needed) > 0 {
				v.Add(s.refuse(c, confirmRefusal("The connection holds", needed)))
			}
		},
		Apply: func(c *core.Cmd, in *api.ConnectionAddWorkspaceIn, t *addWorkspaceTarget) (*api.ConnectionAddWorkspaceOut, error) {
			b, m := &in.Body, t.m
			if _, _, _, err := s.grantMembership(c, t.ws, t.agent, b.Roles, "", ""); err != nil {
				return nil, err
			}
			// The roles it holds there after the merge, for its notice.
			var labels string
			if err := c.Q.QueryRowContext(c.Ctx, "SELECT role_labels FROM membership WHERE workspace_id = ? AND actor_id = ?",
				t.ws, t.agent.ID).Scan(&labels); err != nil {
				return nil, err
			}
			var roles []string
			if err := unmarshal(labels, &roles); err != nil {
				return nil, err
			}
			read := m.Version
			seq, err := holdWorkspaces(c, m, t.all, []int64{t.ws}, map[string]any{"added": []string{b.Workspace},
				"roles": map[string]any{b.Workspace: roles}}, func() *problem.Problem {
				return problem.VersionConflict(fmt.Sprintf("%s's connection %s on %s was revoked or changed meanwhile.", in.Handle, clock.ShortID(m.ID), m.HostLabel),
					map[string]any{"connection": m.ID, "read_version": read}, nil, "Read the connection again, then add the workspace.")
			})
			if err != nil {
				return nil, err
			}
			return &api.ConnectionAddWorkspaceOut{Connection: m.ref(), Workspaces: keysOf(t.all, m.Workspaces), EventSeq: seq}, nil
		},
	})
}
