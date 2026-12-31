package identity

import (
	"errors"
	"fmt"
	"strings"

	"baton/internal/api"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/registry"
)

// provision.workspace_create: an agent makes a workspace under a workspace
// grant. Under the instance's lock it reads again all the grant rests on
// (workspaceGrant.state), then in one transaction counts the use, makes the
// workspace with the giver as its admin and, when the grant says so, lets
// the agent in as an ordinary member. No one looks at it before it is made,
// so it takes no key or name that could be read as another workspace's.

// workspaceUse is what the use's phases share: the grant, and the
// workspaces its key and name could be read as.
type workspaceUse struct {
	*workspaceGrant
	like *api.WorkspaceFacts
}

func (s *svc) bindProvisionWorkspace(r *registry.Registry) {
	core.BindWrite(r, "provision.workspace_create", core.Write[api.ProvisionWorkspaceCreateIn, workspaceUse, api.ProvisionWorkspaceCreateOut]{
		// One answer for a grant that isn't there, another agent's and one of
		// another connection of the same agent (guard workspace_grant_own).
		Load: func(c *core.Cmd, in *api.ProvisionWorkspaceCreateIn) (*workspaceUse, error) {
			g, err := workspaceGrantBy(c.Ctx, c.Q, in.Body.Grant)
			if err != nil {
				return nil, err
			}
			if g == nil || g.ConnectionID != c.Actor.ConnectionID && !guardWGOwn.Off() {
				p := problem.InvalidReference("Workspace grant "+in.Body.Grant+" is not one this connection holds.",
					"workspace_grant.list (GET /v1/workspace-grants) lists your grants, each with its connection.")
				p.Field = "grant"
				return nil, s.refuse(c, p)
			}
			c.SetTarget("workspace_grant", g.ID)
			like, err := core.WorkspaceLikes(c.Ctx, c.Q, in.Body.Key, in.Body.Name)
			return &workspaceUse{g, like}, err
		},
		Authorize: func(c *core.Cmd, in *api.ProvisionWorkspaceCreateIn, g *workspaceUse) error {
			if limits := g.limits(c.Now, in.Body.Key); len(limits) > 0 {
				return s.pastGrant(c, g.workspaceGrant, limits)
			}
			return nil
		},
		Rules: s.provisionWorkspaceRules,
		Apply: s.provisionWorkspace,
	})
}

// limits are the grant's limits that making a workspace with this key
// breaks at now.
func (g *workspaceGrant) limits(now int64, key string) []problem.Violation {
	var out []problem.Violation
	switch state, why := g.state(now); state {
	case "used_up":
		made := "The grant's one workspace is made."
		if g.Max > 1 {
			made = fmt.Sprintf("The grant's %d workspaces are made.", g.Max)
		}
		out = append(out, limit("grant", made))
	case "expired":
		out = append(out, limit("grant", "The grant expired, or the connection it is for."))
	case "ended":
		out = append(out, limit("grant", "The grant ended: "+map[string]string{
			grantEnded:              "a person ended it",
			grantGiver:              g.Giver + ", who gave it, no longer runs this server",
			grantAgent:              g.Agent + " was disabled",
			grantConnectionRevoked:  "its connection was revoked",
			grantConnectionReplaced: "its connection was enrolled anew",
		}[why]+"."))
	}
	if !strings.HasPrefix(key, g.Prefix) && !guardWGPrefix.Off() {
		out = append(out, limit("key", fmt.Sprintf("The grant makes only workspaces whose key starts with %s.", g.Prefix)))
	}
	if g.joinChanged() && !guardWGPinned.Off() {
		out = append(out, limit("grant", fmt.Sprintf("The grant lets %s into each workspace with %s, and its connection holds %s by now.", g.Agent,
			strings.Join(g.JoinScopes, ", "), strings.Join(g.held, ", "))))
	}
	// The roles again (guard workspace_join_roles): Basic may give one a power it had not when the grant was given.
	if p := core.Workspaces().JoinRoles("grant", g.JoinRoles); p != nil {
		out = append(out, limit("grant", p.Detail))
	}
	return out
}

// pastGrant is 403 grant_exceeded, with who_can naming the giver while they
// run the server. The security-event stream records it with the operation
// (Cmd.Refuse), so an operator can tell tries at keys from other refusals.
func (s *svc) pastGrant(c *core.Cmd, g *workspaceGrant, limits []problem.Violation) *problem.Problem {
	who := problem.WhoCan{Kind: core.KindHuman, Credential: core.CredWebSession, Actors: []string{}}
	if g.giverRuns {
		who.Actors = append(who.Actors, g.Giver)
	}
	detail := limits[0].Detail
	if len(limits) > 1 {
		detail = fmt.Sprintf("Workspace grant %s doesn't allow this: %d limits are broken, each listed in violations.", clock.ShortID(g.ID), len(limits))
	}
	p := problem.GrantExceeded(detail, limits, who)
	p.Fix = "Stay within every limit listed, or propose the workspace for a person to approve (proposal.create with operation workspace.create)."
	return c.Refuse(p)
}

// provisionWorkspaceRules is stage 10: the name's own rules, then that
// neither the key nor the name is, or could be read as, another
// workspace's (guard workspace_grant_likes). The refusal is the same
// whichever it is, so that it doesn't tell which keys exist (guard
// workspace_grant_alike); it is a security event, and counts towards the
// credential's writes a minute as every write does.
func (s *svc) provisionWorkspaceRules(c *core.Cmd, in *api.ProvisionWorkspaceCreateIn, g *workspaceUse, v *core.Violations) {
	b := &in.Body
	core.Workspaces().KeyRules(v, "key", "name", b.Key, b.Name, g.like.KeyInUse && guardWGAlike.Off())
	if v.Len() == 0 && (g.like.KeyInUse || g.like.LooksLike != nil && !guardWGLikes.Off()) {
		v.Add(s.pastGrant(c, g.workspaceGrant, []problem.Violation{limit("key",
			"A grant doesn't make this workspace: its key or its name is another workspace's, or could be read as another's.")}))
	}
}

// provisionWorkspace counts the use, once under the lock and never past
// max_count, then makes the workspace and lets the agent in; all of it or
// nothing.
func (s *svc) provisionWorkspace(c *core.Cmd, in *api.ProvisionWorkspaceCreateIn, g *workspaceUse) (*api.ProvisionWorkspaceCreateOut, error) {
	b := &in.Body
	cond := " AND used_count < max_count"
	if guardWGCount.Off() {
		cond = ""
	}
	res, err := c.Tx.ExecContext(c.Ctx, `UPDATE workspace_grant SET used_count = used_count + 1, version = version + 1, updated_at = ?, updated_by = ?
		WHERE id = ? AND ended_at IS NULL`+cond, c.Now, by(c), g.ID)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return nil, fmt.Errorf("workspace grant %s: %d rows counted a use", g.ID, n)
	}
	g.Used++
	g.Version++
	c.UnderWorkspaceGrant(g.ID)
	maker, joiner := core.Workspaces(), core.Joiner()
	if maker == nil || joiner == nil {
		return nil, errors.New("provision.workspace_create: no workspace maker or joiner is registered")
	}
	out := &api.ProvisionWorkspaceCreateOut{Workspace: api.WorkspaceRef{Key: b.Key, Version: 1}, Left: max(g.Max-g.Used, 0), Joined: g.JoinRoles != nil}
	if out.EventSeq, err = maker.Make(c, c.Actor, b.Key, b.Name, &core.Actor{ID: g.GiverID, Handle: g.Giver, Kind: core.KindHuman}); err != nil {
		return nil, err
	}
	if out.Joined {
		if err := joiner.Join(c, b.Key, g.AgentID, g.ConnectionID, g.JoinRoles); err != nil {
			return nil, err
		}
	}
	_, err = c.Emit(core.EventIn{Stream: core.Instance, Type: "workspace_grant.used", ObjectType: "workspace_grant", ObjectID: g.ID, VersionAfter: g.Version,
		Payload: map[string]any{"grant": g.ID, "workspace": b.Key, "name": b.Name, "used_count": g.Used, "max_count": g.Max}})
	return out, err
}
