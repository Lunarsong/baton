package identity

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"baton/internal/api"
	"baton/internal/auth"
	"baton/internal/canon"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/workflow"
)

// Provisioning grants (follow-up plan, section 2, rulings 9 and 10; 1c): a
// human admin, on the web, grants a named agent ahead of time a bounded
// right to add connections and agent members, in workspaces whose
// provisioning_grants setting is on (off when absent).
//
// The floor holds (section 4). grant.create and grant.revoke are floor
// operations. The grantee uses a grant through provision.connection_add and
// provision.member_add, which are not connection.add and member.add: each use
// is the grantor's authority narrowed to the grant's ceiling, and is
// rechecked every time: the grantor still an admin of every workspace the
// use touches (an operator for a new agent) and not disabled, and the
// workspaces' switch still on. A use never gives admin access, the
// operator flag, a human, or the propose or provision scope (ruling 9;
// R82c: the schemas leave both out, and a grant stored with propose before
// the fix round still gives none); decide only where the grant names it;
// connections only for the grantee, the agents it made under the grant, and
// the agents the grant names. Only the grantee uses its grant.
//
// Every operation here locks the instance stream; a member use also locks
// its workspace, and a cascading revocation every workspace whose member
// events or sessions it touches, in ascending id order (A4).

// grantPrefix is a grant's id prefix (g_).
const grantPrefix = "g"

// ProvisionedMargin is how long past its grant's expiry a connection made
// under the grant may live (finding r-30): its token expires then at the
// latest, and by default.
const ProvisionedMargin = 90 * 24 * time.Hour

var (
	guardGrantCeiling = guard.Declare("grant_ceiling",
		"a provisioning use may name workspaces, read or write scopes, roles, a new agent or a binding beyond its grant's ceiling")
	guardGrantNoAdmin = guard.Declare("grant_no_admin",
		"a grant may name a human as its grantee or among its agents, and a provisioning use may give a connection to, or make a member of, a human")
	guardGrantDecide = guard.Declare("grant_decide",
		"a provisioning use may give decide though its grant does not name it")
	guardGrantNoChain = guard.Declare("grant_no_chain",
		"an agent other than the grantee uses a grant")
	guardGrantAgents = guard.Declare("grant_agents",
		"a provisioning use may add a connection for, or make a member of, any agent, not only the grantee, the agents it made under the grant and those it names")
	guardGrantorRecheck = guard.Declare("grantor_recheck",
		"a provisioning use is not rechecked at the time of use against its grantor's authority and the workspaces' provisioning_grants switch")
	guardGrantCount = guard.Declare("grant_count",
		"a grant is used past its max_count")
	guardGrantCascade = guard.Declare("grant_cascade",
		"grant.revoke with cascade revokes the grant alone, leaving the connections and members it made")
	guardGrantUses = guard.Declare("grant_uses",
		"grant.get lists none of a grant's uses")
	guardGrantExpiry = guard.Declare("grant_expiry",
		"a grant is used after it expired")
	guardGrantCascadeLater = guard.Declare("grant_cascade_later",
		"grant.revoke with cascade on a grant already revoked without it revokes nothing, so what the grant made can never be undone through it")
	guardGrantCascadeRoles = guard.Declare("grant_cascade_roles",
		"a cascading revoke leaves the roles a grant's use added to a membership the grant did not make")
	guardProvisionExpiry = guard.Declare("provision_expiry",
		"a connection made under a grant never expires by default, and may be given up to ten years, outliving the grant without limit")
	guardHandlesAlike = guard.Declare("handles_alike",
		"a provisioning use tells its grantee whether a handle it may not use names nobody, a human or another agent")
	guardGrantAudit = guard.Declare("grant_audit",
		"audit verify does not check that every connection, membership and agent made under a grant has its grant.used")
)

// grant is a provisioning_grant row. Workspaces are ids, Agents actor
// ids.
type grant struct {
	ID, Grantee, GrantedBy string
	Workspaces             []int64
	Scopes, Roles, Agents  []string
	NewAgents              bool
	Binding                string
	MaxCount, UsedCount    int
	ExpiresAt              int64
	RevokedAt              sql.NullInt64
	RevokedBy, Reason      string
	Version, CreatedAt     int64
}

const grantCols = `id, grantee, granted_by, workspaces, scopes, roles, agents, new_agents, binding, max_count, used_count, expires_at,
	revoked_at, COALESCE(revoked_by, ''), COALESCE(revoke_reason, ''), version, created_at`

func scanGrant(row interface{ Scan(...any) error }) (*grant, error) {
	var g grant
	var ws, scopes, roles, agents string
	var newAgents int64
	if err := row.Scan(&g.ID, &g.Grantee, &g.GrantedBy, &ws, &scopes, &roles, &agents, &newAgents, &g.Binding, &g.MaxCount, &g.UsedCount,
		&g.ExpiresAt, &g.RevokedAt, &g.RevokedBy, &g.Reason, &g.Version, &g.CreatedAt); err != nil {
		return nil, err
	}
	g.NewAgents = newAgents == 1
	for _, f := range []struct {
		s string
		v any
	}{{ws, &g.Workspaces}, {scopes, &g.Scopes}, {roles, &g.Roles}, {agents, &g.Agents}} {
		if err := unmarshal(f.s, f.v); err != nil {
			return nil, fmt.Errorf("grant %s: %w", g.ID, err)
		}
	}
	return &g, nil
}

// grantBy reads a grant by id; nil when there is none.
func grantBy(ctx context.Context, q store.Queryer, id string) (*grant, error) {
	g, err := scanGrant(q.QueryRowContext(ctx, "SELECT "+grantCols+" FROM provisioning_grant WHERE id = ?", id))
	if store.IsNoRows(err) {
		return nil, nil
	}
	return g, err
}

func (g *grant) ref() api.GrantRef { return api.GrantRef{ID: g.ID, Version: g.Version} }

func (g *grant) useRef() api.GrantUseRef {
	return api.GrantUseRef{ID: g.ID, UsedCount: g.UsedCount, MaxCount: g.MaxCount}
}

// expired reports whether the grant's time is up at now (guard
// grant_expiry); expiry is derived on read, never swept.
func (g *grant) expired(now int64) bool { return now >= g.ExpiresAt && !guardGrantExpiry.Off() }

// live reports whether the grant can still be used at now.
func (g *grant) live(now int64) bool {
	return !g.RevokedAt.Valid && now < g.ExpiresAt && g.UsedCount < g.MaxCount
}

// grantVisible reports whether a caller may see a grant: in a session, its
// grantee; on the web, an operator, its grantor, and an admin of any
// workspace it names.
func grantVisible(a *core.Actor, cs *callerScope, g *grant) bool {
	if a.Cred != core.CredWebSession {
		return a.ID == g.Grantee
	}
	return cs.operator || g.GrantedBy == a.ID || cs.sees(g.Workspaces)
}

// configOf reads a workspace's config as stored.
func configOf(ctx context.Context, q store.Queryer, ws int64) (*workflow.Config, error) {
	var raw string
	if err := q.QueryRowContext(ctx, "SELECT config FROM workspace WHERE id = ?", ws).Scan(&raw); err != nil {
		return nil, err
	}
	var cfg workflow.Config
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return nil, fmt.Errorf("workspace %d: config: %w", ws, err)
	}
	return &cfg, nil
}

// switchedOff returns the workspaces among ids whose provisioning_grants
// is off.
func switchedOff(c *core.Cmd, ids []int64) ([]int64, error) {
	var off []int64
	for _, id := range ids {
		cfg, err := configOf(c.Ctx, c.Q, id)
		if err != nil {
			return nil, err
		}
		if !cfg.ProvisioningGrantsOn() {
			off = append(off, id)
		}
	}
	return off, nil
}

// grantsDisabled is 403 grants_disabled for the workspaces whose switch is
// off, naming their admins.
func grantsDisabled(c *core.Cmd, all map[int64]workspace, off []int64, what string) *problem.Problem {
	keys := keysOf(all, off)
	list, _ := core.KeyList(keys, 200)
	who := c.WhoCan(core.WhoCanQuery{Workspace: off[0], Kind: core.KindHuman, Credential: core.CredWebSession, Access: []string{"admin"}})
	p := problem.GrantsDisabled(fmt.Sprintf("%s: provisioning_grants is off in %s.", what, list), who)
	return p
}

// bindingLooser orders the bindings a grant names: exact is tighter than
// subnet.
func bindingLooser(a, b string) bool { return bindingRank[a] > bindingRank[b] }

func (s *svc) bindGrant(r *registry.Registry) {
	core.BindWrite(r, "grant.create", core.Write[api.GrantCreateIn, grantCreateTarget, api.GrantCreateOut]{
		Load:      s.loadGrantCreate,
		Authorize: thenLive(s.authorizeGrantCreate, func(t *grantCreateTarget) (map[int64]workspace, []int64) { return t.all, t.ws }),
		Rules:     s.grantCreateRules,
		Apply:     s.createGrant,
	})
	core.BindRead(r, "grant.list", func(ctx context.Context, c *core.ReadCmd, in *api.GrantListIn) (*api.GrantListOut, error) {
		return s.listGrants(ctx, c, in)
	})
	core.BindRead(r, "grant.get", func(ctx context.Context, c *core.ReadCmd, in *api.GrantGetIn) (*api.GrantGetOut, error) {
		var out *api.GrantGetOut
		err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
			g, err := grantBy(ctx, q, in.ID)
			if err != nil {
				return err
			}
			cs, all, err := s.callerOf(ctx, q, c.Actor)
			if err != nil {
				return err
			}
			if g == nil || !grantVisible(c.Actor, cs, g) {
				return notFound("Grant", in.ID)
			}
			v, err := grantView(ctx, q, all, g)
			if err != nil {
				return err
			}
			out = &api.GrantGetOut{Grant: v}
			return nil
		})
		return out, err
	})
	core.BindWrite(r, "grant.revoke", core.Write[api.GrantRevokeIn, grantRevokeTarget, api.GrantRevokeOut]{
		Load:      s.loadGrantRevoke,
		Authorize: s.authorizeGrantRevoke,
		Apply:     s.revokeGrant,
	})
	core.BindWrite(r, "provision.connection_add", core.Write[api.ProvisionConnectionAddIn, useTarget, api.ProvisionConnectionAddOut]{
		Load: func(c *core.Cmd, in *api.ProvisionConnectionAddIn) (*useTarget, error) {
			return s.loadUse(c, in.Body.Grant, in.Body.Agent, in.Body.Workspaces, false)
		},
		Authorize: func(c *core.Cmd, in *api.ProvisionConnectionAddIn, t *useTarget) error {
			return s.authorizeLiveUse(c, t)
		},
		Rules: s.connectionUseRules,
		Apply: s.provisionConnection,
	})
	core.BindWrite(r, "provision.member_add", core.Write[api.ProvisionMemberAddIn, useTarget, api.ProvisionMemberAddOut]{
		Load: func(c *core.Cmd, in *api.ProvisionMemberAddIn) (*useTarget, error) {
			return s.loadUse(c, in.Body.Grant, in.Body.Agent, []string{in.Body.Workspace}, true)
		},
		Authorize: func(c *core.Cmd, in *api.ProvisionMemberAddIn, t *useTarget) error { return s.authorizeLiveUse(c, t) },
		Rules:     s.memberUseRules,
		Apply:     s.provisionMember,
	})
}

// grant.create

type grantCreateTarget struct {
	all           map[int64]workspace
	ws            []int64
	unknown       []string
	grantee       *actorRow
	agents        []*actorRow
	agentsUnknown []string
}

func (s *svc) loadGrantCreate(c *core.Cmd, in *api.GrantCreateIn) (*grantCreateTarget, error) {
	all, err := workspaces(c.Ctx, c.Q)
	if err != nil {
		return nil, err
	}
	t := &grantCreateTarget{all: all}
	t.ws, t.unknown = byKey(all, in.Body.Workspaces)
	if t.grantee, err = actorBy(c.Ctx, c.Q, "handle", in.Body.Grantee); err != nil {
		return nil, err
	}
	for _, h := range in.Body.Agents {
		p, err := actorBy(c.Ctx, c.Q, "handle", h)
		if err != nil {
			return nil, err
		}
		if p == nil {
			t.agentsUnknown = append(t.agentsUnknown, h)
			continue
		}
		t.agents = append(t.agents, p)
	}
	return t, nil
}

// authorizeGrantCreate is stage 7: an admin of every workspace named, an
// operator for new agents, then each workspace's switch on.
func (s *svc) authorizeGrantCreate(c *core.Cmd, in *api.GrantCreateIn, t *grantCreateTarget) error {
	cs, err := scopeOf(c.Ctx, c.Q, c.Actor)
	if err != nil {
		return err
	}
	if !cs.covers(t.ws) || (!cs.operator && len(t.unknown) > 0) {
		return s.needAll(c, "The grant", in.Body.Workspaces, "Narrow it to the workspaces you administer, or ask an operator.")
	}
	if in.Body.NewAgents && !cs.operator {
		who := c.WhoCan(core.WhoCanQuery{Operators: true, Credential: core.CredWebSession})
		return s.refuse(c, problem.AccessRequired("A grant that may create agents needs an operator, as agent.create does.", who))
	}
	off, err := switchedOff(c, t.ws)
	if err != nil {
		return err
	}
	if len(off) > 0 {
		p := grantsDisabled(c, t.all, off, "The grant")
		p.Fix = "Turn provisioning_grants on in each workspace's config (config.change) first, or leave those workspaces out."
		return s.refuse(c, p)
	}
	// A grant's use gives its roles without an admin choosing the agent, so
	// no grant carries a coordinator role (BAT-D43 B).
	for _, id := range t.ws {
		cfg, err := configOf(c.Ctx, c.Q, id)
		if err != nil {
			return err
		}
		if named := cfg.NamedRoles(in.Body.Roles); len(named) > 0 {
			p := problem.NotProposable(fmt.Sprintf("No grant may carry %s: a coordinator role in %s, which a person gives on the web.",
				strings.Join(named, ", "), keysOf(t.all, []int64{id})[0]))
			p.Field = "body.roles"
			p.Fix = "Leave the coordinator role out of the grant, and give it to the agent with member.update."
			return s.refuse(c, p)
		}
	}
	return nil
}

// grantCreateRules is stage 10: the grantee and the named agents are
// agents (guard grant_no_admin), and every workspace exists.
func (s *svc) grantCreateRules(c *core.Cmd, in *api.GrantCreateIn, t *grantCreateTarget, v *core.Violations) {
	b := in.Body
	switch {
	case t.grantee == nil:
		v.Add(problem.InvalidReference("No agent is called "+b.Grantee+".", "Name an agent."))
	case t.grantee.Kind != core.KindAgent && !guardGrantNoAdmin.Off():
		v.Add(problem.InvalidReference(b.Grantee+" is a person; a grant is for an agent.", "Name an agent."))
	case t.grantee.DisabledAt.Valid:
		v.Add(problem.InvalidReference(b.Grantee+" is disabled.", "Enable it first with agent.update."))
	}
	if len(t.unknown) > 0 {
		list, _ := core.KeyList(t.unknown, 200)
		v.Add(problem.InvalidReference("No workspace is called "+list+".", "Name existing workspace keys."))
	}
	var notAgents []string
	for _, p := range t.agents {
		if (p.Kind != core.KindAgent && !guardGrantNoAdmin.Off()) || p.DisabledAt.Valid {
			notAgents = append(notAgents, p.Handle)
		}
	}
	if bad := append(append([]string(nil), t.agentsUnknown...), notAgents...); len(bad) > 0 {
		list, _ := core.KeyList(bad, 200)
		p := problem.InvalidReference("A grant names only live agents in agents: "+list+" are not.", "Name existing agents, or leave them out.")
		p.Field = "agents"
		v.Add(p)
	}
}

func (s *svc) createGrant(c *core.Cmd, in *api.GrantCreateIn, t *grantCreateTarget) (*api.GrantCreateOut, error) {
	b := in.Body
	g := &grant{ID: newID(grantPrefix), Grantee: t.grantee.ID, GrantedBy: c.Actor.ID, Workspaces: t.ws, NewAgents: b.NewAgents,
		Binding: b.Binding, MaxCount: b.MaxCount, ExpiresAt: c.Now + int64(b.ExpiresInDays)*24*time.Hour.Milliseconds(), Version: 1,
		CreatedAt: c.Now}
	if g.Binding == "" {
		g.Binding = auth.BindSubnet
	}
	g.Scopes = sortedCopy(b.Scopes)
	g.Roles = sortedCopy(b.Roles)
	agentHandles := []string{}
	for _, p := range t.agents {
		g.Agents = append(g.Agents, p.ID)
		agentHandles = append(agentHandles, p.Handle)
	}
	sort.Strings(g.Agents)
	sort.Strings(agentHandles)
	if _, err := c.Tx.ExecContext(c.Ctx, `INSERT INTO provisioning_grant (id, grantee, granted_by, workspaces, scopes, roles, agents, new_agents,
		binding, max_count, expires_at, created_at, created_by, updated_at, updated_by) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		g.ID, g.Grantee, g.GrantedBy, jsonText(g.Workspaces), jsonText(g.Scopes), jsonText(g.Roles), jsonText(nonNilList(g.Agents)),
		boolInt(g.NewAgents), g.Binding, g.MaxCount, g.ExpiresAt, c.Now, by(c), c.Now, by(c)); err != nil {
		return nil, err
	}
	seq, err := c.Emit(core.EventIn{Stream: core.Instance, Type: "grant.created", ObjectType: "grant", ObjectID: g.ID, VersionAfter: 1,
		Payload: map[string]any{"grant": g.ID, "grantee": g.Grantee, "workspaces": keysOf(t.all, g.Workspaces), "scopes": g.Scopes,
			"roles": g.Roles, "agents": agentHandles, "new_agents": g.NewAgents, "binding": g.Binding, "max_count": g.MaxCount,
			"expires_at": g.ExpiresAt}})
	if err != nil {
		return nil, err
	}
	return &api.GrantCreateOut{Grant: g.ref(), EventSeq: seq}, nil
}

func sortedCopy(l []string) []string {
	out := append([]string{}, l...)
	sort.Strings(out)
	return out
}

// Uses: provision.connection_add and provision.member_add.

// useTarget is what a use's phases share.
type useTarget struct {
	g       *grant
	grantor *actorRow
	cs      *callerScope // the grantor's
	all     map[int64]workspace
	ws      []int64
	unknown []string
	keys    []string
	agent   *actorRow
	handle  string // the agent's handle as the use names it
	made    bool   // the agent was made under this grant
	member  bool
}

// loadUse loads the grant the grantee names, which only its grantee may
// use (guard grant_no_chain): any other caller gets the refusal of a
// grant it does not hold. A member use locks its workspace.
func (s *svc) loadUse(c *core.Cmd, id, agent string, keys []string, member bool) (*useTarget, error) {
	g, err := grantBy(c.Ctx, c.Q, id)
	if err != nil {
		return nil, err
	}
	if g == nil || (g.Grantee != c.Actor.ID && !guardGrantNoChain.Off()) {
		p := problem.InvalidReference("Grant "+id+" is not one you hold.", "grant.list (GET /v1/grants) lists your grants.")
		p.Field = "grant"
		return nil, s.refuse(c, p)
	}
	c.SetTarget("grant", g.ID)
	t := &useTarget{g: g, keys: keys, member: member, handle: agent}
	if t.all, err = workspaces(c.Ctx, c.Q); err != nil {
		return nil, err
	}
	t.ws, t.unknown = byKey(t.all, keys)
	if member && len(t.ws) > 0 {
		if err := c.LockWorkspaces(t.ws); err != nil {
			return nil, err
		}
	}
	if t.grantor, err = actorBy(c.Ctx, c.Q, "id", g.GrantedBy); err != nil {
		return nil, err
	}
	if t.grantor == nil {
		return nil, fmt.Errorf("grant %s: no grantor %s", g.ID, g.GrantedBy)
	}
	if t.cs, err = scopeOf(c.Ctx, c.Q, &core.Actor{ID: t.grantor.ID, Operator: t.grantor.Operator}); err != nil {
		return nil, err
	}
	if t.agent, err = actorBy(c.Ctx, c.Q, "handle", agent); err != nil {
		return nil, err
	}
	if t.agent != nil {
		var made sql.NullString
		if err := c.Q.QueryRowContext(c.Ctx, "SELECT grant_id FROM actor WHERE id = ?", t.agent.ID).Scan(&made); err != nil {
			return nil, err
		}
		t.made = made.String == g.ID
	}
	return t, nil
}

// authorizeLiveUse is authorizeUse, then nothing provisioned into an
// archived workspace (R364).
func (s *svc) authorizeLiveUse(c *core.Cmd, t *useTarget) error {
	if err := s.authorizeUse(c, t); err != nil {
		return err
	}
	return refuseArchivedIn(c, t.all, t.ws...)
}

// authorizeUse is stage 7: the workspaces the use touches must still have
// their switch on (guard grantor_recheck).
func (s *svc) authorizeUse(c *core.Cmd, t *useTarget) error {
	if guardGrantorRecheck.Off() {
		return nil
	}
	off, err := switchedOff(c, t.ws)
	if err != nil {
		return err
	}
	if len(off) > 0 {
		p := grantsDisabled(c, t.all, off, "Grant "+clock.ShortID(t.g.ID))
		return s.refuse(c, p)
	}
	return nil
}

// limit is one limit a use breaks.
func limit(field, detail string) problem.Violation {
	return problem.Violation{Code: problem.CodeGrantExceeded, Field: field, Detail: detail}
}

// commonLimits are the limits every use checks: the grant revoked,
// expired or used up, and its grantor's authority now (guard
// grantor_recheck): not disabled, still an admin of every workspace the
// use touches (or an operator), and an operator to create an agent.
func (t *useTarget) commonLimits(now int64, newAgent bool) []problem.Violation {
	var out []problem.Violation
	g := t.g
	if g.RevokedAt.Valid {
		out = append(out, limit("grant", "The grant was revoked."))
	}
	if g.expired(now) {
		out = append(out, limit("grant", fmt.Sprintf("The grant expired %s ago.", time.Duration(now-g.ExpiresAt)*time.Millisecond)))
	}
	if g.UsedCount >= g.MaxCount && !guardGrantCount.Off() {
		out = append(out, limit("max_count", fmt.Sprintf("The grant's %d uses are used up.", g.MaxCount)))
	}
	if !guardGrantorRecheck.Off() {
		switch {
		case t.grantor.DisabledAt.Valid:
			out = append(out, limit("grant", "The grant's grantor is disabled, so it gives no authority."))
		default:
			var not []string
			for _, id := range t.ws {
				if !t.cs.operator && !t.cs.admin[id] && containsID(g.Workspaces, id) {
					not = append(not, t.all[id].Key)
				}
			}
			if len(not) > 0 {
				list, _ := core.KeyList(not, 120)
				out = append(out, limit("grant", fmt.Sprintf("The grantor %s is no longer an admin of %s.", t.grantor.Handle, list)))
			}
			if newAgent && !t.cs.operator {
				out = append(out, limit("new_agent", fmt.Sprintf("The grantor %s is no longer an operator, so the grant creates no agent.", t.grantor.Handle)))
			}
		}
	}
	return out
}

// workspaceLimits are the use's workspaces outside the grant (guard
// grant_ceiling).
func (t *useTarget) workspaceLimits() []problem.Violation {
	if guardGrantCeiling.Off() {
		return nil
	}
	var out []string
	for _, k := range t.keys {
		id, ok := keyID(t.all, k)
		if !ok || !containsID(t.g.Workspaces, id) {
			out = append(out, k)
		}
	}
	if len(out) == 0 {
		return nil
	}
	list, _ := core.KeyList(out, 120)
	return []problem.Violation{limit("workspaces", fmt.Sprintf("%s %s outside the grant's workspaces (%s).", list, isAre(len(out)),
		strings.Join(keysOf(t.all, t.g.Workspaces), ", ")))}
}

// agentLimits are the limits on whom a use is for: an agent, never a human
// (guard grant_no_admin); and, for an existing agent, the grantee itself
// (connections only), one it made under the grant, or one the grant names
// (guard grant_agents).
func (t *useTarget) agentLimits(self bool) []problem.Violation {
	a := t.agent
	whom := "the grantee, the agents it made under the grant, and the agents the grant names"
	if !self {
		whom = "the agents the grant made and the agents it names"
	}
	// One refusal for a handle the grant does not cover, whether it names
	// an agent, a human or nobody, so a use tells nothing of which
	// handles exist (finding r-24).
	none := []problem.Violation{limit("agent", fmt.Sprintf("%s is none of %s.", t.handle, whom))}
	if a == nil {
		if guardGrantAgents.Off() || guardHandlesAlike.Off() {
			return nil
		}
		return none
	}
	if a.Kind != core.KindAgent && !guardGrantNoAdmin.Off() {
		if guardHandlesAlike.Off() {
			return []problem.Violation{limit("agent", a.Handle+" is a person; a grant provisions agents only.")}
		}
		return none
	}
	if guardGrantAgents.Off() || t.made || contains(t.g.Agents, a.ID) || (self && a.ID == t.g.Grantee) {
		return nil
	}
	return none
}

// exceeded is 403 grant_exceeded listing every limit broken, recorded in
// the security-event stream, with who_can naming the grantor.
func (s *svc) exceeded(c *core.Cmd, t *useTarget, limits []problem.Violation) *problem.Problem {
	who := problem.WhoCan{Kind: core.KindHuman, Credential: core.CredWebSession, Actors: []string{}}
	if t.grantor != nil {
		who.Actors = []string{t.grantor.Handle}
	}
	detail := limits[0].Detail
	if len(limits) > 1 {
		detail = fmt.Sprintf("This use of grant %s breaks %d of its limits, each listed in violations.", clock.ShortID(t.g.ID), len(limits))
	}
	return s.refuse(c, problem.GrantExceeded(detail, limits, who))
}

func (s *svc) connectionUseRules(c *core.Cmd, in *api.ProvisionConnectionAddIn, t *useTarget, v *core.Violations) {
	b, g := in.Body, t.g
	limits := t.commonLimits(c.Now, false)
	limits = append(limits, t.workspaceLimits()...)
	var beyond, unnamed, never []string
	for _, sc := range b.Scopes {
		switch {
		case sc == registry.Provision.String() || sc == registry.Propose.String():
			// Never through a grant, even a stored one that names propose,
			// which no request can create (ruling 9; R82c).
			if !guardGrantNoAdmin.Off() {
				never = append(never, sc)
			}
		case contains(g.Scopes, sc):
		case sc == registry.Decide.String():
			if !guardGrantDecide.Off() {
				unnamed = append(unnamed, sc)
			}
		default:
			if !guardGrantCeiling.Off() {
				beyond = append(beyond, sc)
			}
		}
	}
	if len(beyond) > 0 {
		limits = append(limits, limit("scopes", fmt.Sprintf("%s %s beyond the grant's scopes (%s).", strings.Join(beyond, ", "), isAre(len(beyond)),
			strings.Join(g.Scopes, ", "))))
	}
	if len(unnamed) > 0 {
		limits = append(limits, limit("scopes", fmt.Sprintf("%s %s given only where the grant names %s; it names %s.", strings.Join(unnamed, " and "),
			isAre(len(unnamed)), pronoun(len(unnamed)), strings.Join(g.Scopes, ", "))))
	}
	if len(never) > 0 {
		limits = append(limits, limit("scopes", fmt.Sprintf("%s %s never given through a grant; a human gives %s on the web.", strings.Join(never, " and "),
			isAre(len(never)), pronoun(len(never)))))
	}
	if days := b.ExpiresInDays; days > 0 && c.Now+int64(days)*24*time.Hour.Milliseconds() > provisionedCap(g) && !guardProvisionExpiry.Off() {
		limits = append(limits, limit("expires_in_days", fmt.Sprintf("A connection made under the grant expires at the latest %d days after the grant does, %s; %d days is later.",
			int(ProvisionedMargin.Hours()/24), time.UnixMilli(provisionedCap(g)).UTC().Format("2006-01-02"), days)))
	}
	if bnd := bindingOr2(b.AddressBinding, g.Binding); bindingLooser(bnd, g.Binding) && !guardGrantCeiling.Off() {
		limits = append(limits, limit("address_binding", fmt.Sprintf("The binding %s is looser than the grant's %s.", bnd, g.Binding)))
	}
	limits = append(limits, t.agentLimits(true)...)
	if len(limits) > 0 {
		v.Add(s.exceeded(c, t, limits))
		return
	}
	// Then the references, as connection.add's.
	a := t.agent
	switch {
	case a == nil:
		v.Add(problem.InvalidReference("No agent is called "+b.Agent+".", "Add it first with provision.member_add, if the grant allows new agents."))
		return
	case a.Kind != core.KindAgent:
		v.Add(problem.InvalidReference(b.Agent+" is a person; a connection belongs to an agent.", "Name an agent."))
		return
	case a.DisabledAt.Valid:
		v.Add(problem.InvalidReference(b.Agent+" is disabled.", "Ask a human to enable it."))
		return
	}
	var notMember []string
	for _, id := range t.ws {
		if accessIn(c, id, a.ID) != "agent" {
			notMember = append(notMember, t.all[id].Key)
		}
	}
	if len(notMember) > 0 {
		list, _ := core.KeyList(notMember, 200)
		p := problem.InvalidReference(fmt.Sprintf("%s is not an agent member of %s.", b.Agent, list),
			"Add it first with provision.member_add, in each workspace.")
		p.Field = "agent"
		v.Add(p)
	}
}

func bindingOr2(b, or string) string {
	if b == "" {
		return or
	}
	return b
}

func isAre(n int) string {
	if n == 1 {
		return "is"
	}
	return "are"
}

func pronoun(n int) string {
	if n == 1 {
		return "it"
	}
	return "them"
}

// keyID is a workspace key's id.
func keyID(all map[int64]workspace, key string) (int64, bool) {
	for id, w := range all {
		if w.Key == key {
			return id, true
		}
	}
	return 0, false
}

// provisionConnection adds the connection, as connection.add does, made by the
// grantee under the grant, the grantor responsible; issues its code to
// the caller; and records the use.
func (s *svc) provisionConnection(c *core.Cmd, in *api.ProvisionConnectionAddIn, t *useTarget) (*api.ProvisionConnectionAddOut, error) {
	b := in.Body
	m := &connection{ID: newID(clock.ConnectionPrefix), AgentID: t.agent.ID, HostLabel: b.HostLabel, Binding: bindingOr2(b.AddressBinding, t.g.Binding),
		Workspaces: t.ws, Scopes: sortedCopy(b.Scopes), Responsible: t.grantor.ID, Version: 1}
	if b.ExpiresInDays > 0 {
		m.ExpiresAt = sql.NullInt64{Int64: c.Now + int64(b.ExpiresInDays)*24*time.Hour.Milliseconds(), Valid: true}
	} else if !guardProvisionExpiry.Off() {
		// Never "never": a connection made under a grant outlives it by the
		// margin at most (finding r-30).
		m.ExpiresAt = sql.NullInt64{Int64: provisionedCap(t.g), Valid: true}
	}
	if err := s.insertConnection(c, m, t.g.ID, ""); err != nil {
		return nil, err
	}
	if _, err := c.Emit(core.EventIn{Stream: core.Instance, Type: "connection.added", ObjectType: "connection", ObjectID: m.ID, VersionAfter: 1,
		Payload: map[string]any{"connection": m.ID, "agent": t.agent.ID, "host_label": m.HostLabel, "workspaces": keysOf(t.all, m.Workspaces),
			"scopes": m.Scopes, "address_binding": m.Binding, "responsible": t.grantor.ID, "grant": t.g.ID}}); err != nil {
		return nil, err
	}
	code, expires, _, err := s.issueCode(c, m)
	if err != nil {
		return nil, err
	}
	seq, err := s.useGrant(c, t, map[string]any{"operation": "provision.connection_add", "connection": m.ID, "host_label": m.HostLabel,
		"agent": t.agent.ID})
	if err != nil {
		return nil, err
	}
	return &api.ProvisionConnectionAddOut{Connection: m.ref(), EnrolmentCode: code, EnrollCommand: s.enrollCommand(code, m.HostLabel),
		CodeExpiresAt: expires, Grant: t.g.useRef(), EventSeq: seq}, nil
}

func (s *svc) memberUseRules(c *core.Cmd, in *api.ProvisionMemberAddIn, t *useTarget, v *core.Violations) {
	b, g := in.Body, t.g
	limits := t.commonLimits(c.Now, b.NewAgent)
	limits = append(limits, t.workspaceLimits()...)
	if !guardGrantCeiling.Off() {
		var beyond []string
		for _, r := range b.Roles {
			if !contains(g.Roles, r) {
				beyond = append(beyond, r)
			}
		}
		if len(beyond) > 0 {
			list, _ := core.KeyList(beyond, 160)
			limits = append(limits, limit("roles", fmt.Sprintf("%s %s beyond the grant's roles (%s).", list, isAre(len(beyond)),
				strings.Join(nonNilList(g.Roles), ", "))))
		}
		if b.NewAgent && !g.NewAgents {
			limits = append(limits, limit("new_agent", "The grant creates no agents."))
		}
	}
	if !b.NewAgent {
		limits = append(limits, t.agentLimits(false)...)
	}
	if len(limits) > 0 {
		v.Add(s.exceeded(c, t, limits))
		return
	}
	a := t.agent
	switch {
	case b.NewAgent && a != nil:
		// Creating needs a free handle, so a taken one is refused, but not
		// said to be whose (finding r-24).
		p := problem.InvalidReference("The handle "+b.Agent+" cannot be used for a new agent.", "Choose another handle for the new agent.")
		p.Field = "agent"
		v.Add(p)
	case b.NewAgent && reservedHandles[b.Agent]:
		p := problem.InvalidReference(fmt.Sprintf("The handle %q is reserved.", b.Agent), "Choose another handle for the new agent.")
		p.Field = "agent"
		v.Add(p)
	case !b.NewAgent && a == nil:
		p := problem.InvalidReference("No agent is called "+b.Agent+".", "Send new_agent true to create it, if the grant allows new agents.")
		p.Field = "agent"
		v.Add(p)
	case !b.NewAgent && a.DisabledAt.Valid:
		v.Add(problem.InvalidReference(b.Agent+" is disabled.", "Ask a human to enable it."))
	case len(t.ws) == 0:
		v.Add(problem.InvalidReference("No workspace is called "+b.Workspace+".", ""))
	case a != nil:
		var access, labels string
		err := c.Q.QueryRowContext(c.Ctx, "SELECT access, role_labels FROM membership WHERE workspace_id = ? AND actor_id = ?", t.ws[0], a.ID).
			Scan(&access, &labels)
		switch {
		case store.IsNoRows(err):
		case err != nil:
			v.Add(problem.Internal("provision.member_add: " + err.Error()))
		case access != "agent":
			v.Add(problem.InvalidReference(fmt.Sprintf("%s is a member of %s with access %s.", a.Handle, b.Workspace, access), ""))
		default:
			var have []string
			_ = unmarshal(labels, &have)
			n := len(have)
			for _, r := range b.Roles {
				if !contains(have, r) {
					n++
				}
			}
			if n > maxRoleLabels {
				v.Add(problem.InvalidReference(fmt.Sprintf("%s would hold %d role labels in %s, over %d.", a.Handle, n, b.Workspace, maxRoleLabels), ""))
			}
		}
	}
}

// provisionMember adds the agent member, creating the agent first when the
// use asks for a new one, made under the grant, and records the use.
func (s *svc) provisionMember(c *core.Cmd, in *api.ProvisionMemberAddIn, t *useTarget) (*api.ProvisionMemberAddOut, error) {
	b := in.Body
	out := &api.ProvisionMemberAddOut{}
	a := t.agent
	if b.NewAgent {
		p, err := s.createActor(c, core.KindAgent, b.Agent, "", false, "")
		if err != nil {
			return nil, err
		}
		if _, err := c.Tx.ExecContext(c.Ctx, "UPDATE actor SET grant_id = ? WHERE id = ?", t.g.ID, p.ID); err != nil {
			return nil, err
		}
		pl := createdPayload(p)
		pl["grant"] = t.g.ID
		if _, err := c.Emit(core.EventIn{Stream: core.Instance, Type: "agent.created", ObjectType: "agent", ObjectID: p.ID,
			VersionAfter: p.Version, Payload: pl}); err != nil {
			return nil, err
		}
		a, out.AgentCreated = p, true
	}
	roles := sortedCopy(b.Roles)
	madeNow, _, rolesAdded, err := s.grantMembership(c, t.ws[0], a, roles, t.g.ID, "")
	if err != nil {
		return nil, err
	}
	var version int64
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT version FROM membership WHERE workspace_id = ? AND actor_id = ?", t.ws[0], a.ID).
		Scan(&version); err != nil {
		return nil, err
	}
	use := map[string]any{"operation": "provision.member_add", "agent": a.ID, "workspace": b.Workspace, "created": out.AgentCreated}
	// Roles added to a membership the grant did not make are recorded, so
	// a cascade takes back exactly those (finding r-07).
	if !madeNow && len(rolesAdded) > 0 {
		use["roles_added"] = rolesAdded
	}
	seq, err := s.useGrant(c, t, use)
	if err != nil {
		return nil, err
	}
	out.Member = api.MemberRef{Workspace: b.Workspace, Handle: a.Handle, Version: version}
	out.Grant, out.EventSeq = t.g.useRef(), seq
	fitMemberAck(out)
	return out, nil
}

// ackBudget is a write's acknowledgement's budget (appendix C2; follow-up
// plan, section 5): 200 bytes.
const ackBudget = 200

// fitMemberAck cuts provision.member_add's acknowledgement to ackBudget:
// at the write limits (a 40-character handle, a new agent, a large
// event_seq) only the member's handle can give way, marked truncated.
func fitMemberAck(out *api.ProvisionMemberAddOut) {
	if guardFollowupFit.Off() {
		return
	}
	size := func() int { return core.EncodedLen(out) }
	core.Fit(size, ackBudget, &out.Truncated, func() {
		full := out.Member.Handle
		for n := len(full); n > 0 && size() > ackBudget; n-- {
			out.Member.Handle, _ = core.CutText(full, n)
		}
	})
}

// useGrant counts a use, once under the lock and never past max_count
// (guard grant_count), and records grant.used with what it made.
func (s *svc) useGrant(c *core.Cmd, t *useTarget, payload map[string]any) (int64, error) {
	g := t.g
	cond := " AND used_count < max_count"
	if guardGrantCount.Off() {
		cond = ""
	}
	res, err := c.Tx.ExecContext(c.Ctx, `UPDATE provisioning_grant SET used_count = used_count + 1, version = version + 1, updated_at = ?,
		updated_by = ? WHERE id = ? AND revoked_at IS NULL`+cond, c.Now, by(c), g.ID)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return 0, s.exceeded(c, t, []problem.Violation{limit("max_count", fmt.Sprintf("The grant's %d uses are used up.", g.MaxCount))})
	}
	g.UsedCount++
	g.Version++
	payload["grant"] = g.ID
	payload["used_count"] = g.UsedCount
	return c.Emit(core.EventIn{Stream: core.Instance, Type: "grant.used", ObjectType: "grant", ObjectID: g.ID, VersionAfter: g.Version,
		Payload: payload})
}

// grant.revoke

type grantRevokeTarget struct {
	g        *grant
	all      map[int64]workspace
	cs       *callerScope
	left     *grantLeft
	sessions map[string][]*session
}

// grantMember is a membership a grant made.
type grantMember struct {
	ws                    int64
	actor, handle, access string
	roles                 []string
	version               int64
}

// grantRoles are role labels a use of a grant added to a membership the
// grant did not make (finding r-07), still held there: what a cascade
// takes back.
type grantRoles struct {
	member grantMember
	roles  []string
}

// grantLeft is what a grant made that is still in place, which a
// cascading revocation undoes: live connections, memberships it made, and
// roles it added to memberships it did not make.
type grantLeft struct {
	connections []*connection
	members     []grantMember
	roles       []grantRoles
}

func (l *grantLeft) count() int { return len(l.connections) + len(l.members) + len(l.roles) }

// usedPayload is the part of grant.used a cascade reads.
type usedPayload struct {
	Operation  string   `json:"operation"`
	Agent      string   `json:"agent"`
	Workspace  string   `json:"workspace"`
	RolesAdded []string `json:"roles_added"`
}

// leftOf reads what a grant made that is still in place.
func leftOf(ctx context.Context, q store.Queryer, all map[int64]workspace, g *grant) (*grantLeft, error) {
	l := &grantLeft{}
	rows, err := q.QueryContext(ctx, "SELECT "+connectionCols+" FROM connection WHERE grant_id = ? AND revoked_at IS NULL ORDER BY id", g.ID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		m, err := scanConnection(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		l.connections = append(l.connections, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	scanMember := func(r interface{ Scan(...any) error }) (grantMember, error) {
		var gm grantMember
		var labels string
		if err := r.Scan(&gm.ws, &gm.actor, &gm.handle, &gm.access, &labels, &gm.version); err != nil {
			return gm, err
		}
		return gm, unmarshal(labels, &gm.roles)
	}
	const memberCols = `SELECT m.workspace_id, m.actor_id, p.handle, m.access, m.role_labels, m.version
		FROM membership m JOIN actor p ON p.id = m.actor_id`
	mrows, err := q.QueryContext(ctx, memberCols+` WHERE m.grant_id = ? ORDER BY m.workspace_id, m.actor_id`, g.ID)
	if err != nil {
		return nil, err
	}
	for mrows.Next() {
		gm, err := scanMember(mrows)
		if err != nil {
			mrows.Close()
			return nil, err
		}
		l.members = append(l.members, gm)
	}
	mrows.Close()
	if err := mrows.Err(); err != nil {
		return nil, err
	}
	if guardGrantCascadeRoles.Off() {
		return l, nil
	}
	// The roles its member uses added to memberships it did not make, from
	// their grant.used events, where they are still held.
	urows, err := q.QueryContext(ctx, `SELECT payload FROM event WHERE workspace_id = 0 AND type || '' = 'grant.used' AND object_id = ?
		AND payload LIKE '%"roles_added":%' ORDER BY seq`, g.ID)
	if err != nil {
		return nil, err
	}
	var added []usedPayload
	for urows.Next() {
		var raw string
		if err := urows.Scan(&raw); err != nil {
			urows.Close()
			return nil, err
		}
		var u usedPayload
		if err := json.Unmarshal([]byte(raw), &u); err != nil {
			urows.Close()
			return nil, fmt.Errorf("grant %s: grant.used: %w", g.ID, err)
		}
		added = append(added, u)
	}
	urows.Close()
	if err := urows.Err(); err != nil {
		return nil, err
	}
	byMember := map[[2]string]int{}
	for _, u := range added {
		ws, ok := keyID(all, u.Workspace)
		if !ok {
			continue
		}
		gm, err := scanMember(q.QueryRowContext(ctx, memberCols+` WHERE m.workspace_id = ? AND m.actor_id = ? AND (m.grant_id IS NULL OR m.grant_id <> ?)`,
			ws, u.Agent, g.ID))
		if store.IsNoRows(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		k := [2]string{u.Workspace, u.Agent}
		i, seen := byMember[k]
		if !seen {
			i = len(l.roles)
			byMember[k] = i
			l.roles = append(l.roles, grantRoles{member: gm})
		}
		for _, r := range u.RolesAdded {
			if contains(gm.roles, r) && !contains(l.roles[i].roles, r) {
				l.roles[i].roles = append(l.roles[i].roles, r)
			}
		}
	}
	kept := l.roles[:0]
	for _, gr := range l.roles {
		if len(gr.roles) > 0 {
			kept = append(kept, gr)
		}
	}
	l.roles = kept
	return l, nil
}

func (s *svc) loadGrantRevoke(c *core.Cmd, in *api.GrantRevokeIn) (*grantRevokeTarget, error) {
	g, err := grantBy(c.Ctx, c.Q, in.ID)
	if err != nil {
		return nil, err
	}
	cs, all, err := s.callerOf(c.Ctx, c.Q, c.Actor)
	if err != nil {
		return nil, err
	}
	if g == nil || !grantVisible(c.Actor, cs, g) {
		return nil, notFound("Grant", in.ID)
	}
	c.SetTarget("grant", g.ID)
	t := &grantRevokeTarget{g: g, all: all, cs: cs, left: &grantLeft{}, sessions: map[string][]*session{}}
	// A grant revoked already is terminal, unless the revocation cascades
	// now: what it made is undone then, whenever it is asked (guard
	// grant_cascade_later; finding r-08).
	if !in.Body.Cascade || guardGrantCascade.Off() || g.RevokedAt.Valid && guardGrantCascadeLater.Off() {
		return t, nil
	}
	// What the cascade revokes and removes, and the workspaces it locks:
	// those its connections' live sessions act in, and those of its members
	// and of the roles it added.
	if t.left, err = leftOf(c.Ctx, c.Q, all, g); err != nil {
		return nil, err
	}
	var live []*session
	for _, m := range t.left.connections {
		ss, err := sessionsWhere(c.Ctx, c.Q, "connection_id = ? AND ended_at IS NULL", m.ID)
		if err != nil {
			return nil, err
		}
		t.sessions[m.ID] = ss
		live = append(live, ss...)
	}
	var extra []int64
	for _, gm := range t.left.members {
		extra = append(extra, gm.ws)
	}
	for _, gr := range t.left.roles {
		extra = append(extra, gr.member.ws)
	}
	return t, lockFor(c, live, extra...)
}

// authorizeGrantRevoke is stage 7: the grantor, an admin of every
// workspace the grant names, or an operator.
func (s *svc) authorizeGrantRevoke(c *core.Cmd, in *api.GrantRevokeIn, t *grantRevokeTarget) error {
	if t.g.GrantedBy == c.Actor.ID || t.cs.operator || t.cs.covers(t.g.Workspaces) {
		return nil
	}
	who := c.WhoCan(core.WhoCanQuery{Operators: true, Credential: core.CredWebSession})
	hs, err := handles(c.Ctx, c.Q, t.g.GrantedBy)
	if err != nil {
		return err
	}
	if h := hs[t.g.GrantedBy]; h != "" && !contains(who.Actors, h) {
		who.Actors = append([]string{h}, who.Actors...)
	}
	return s.refuse(c, problem.AccessRequired(fmt.Sprintf("Grant %s spans %s; revoking it needs its grantor, an admin of every one of them, or an operator.",
		clock.ShortID(t.g.ID), strings.Join(keysOf(t.all, t.g.Workspaces), ", ")), who))
}

// revokeGrant revokes a grant, and with cascade undoes what it made: its
// live connections revoked (their sessions ended), the memberships it made
// removed, and the roles it added to other memberships taken back. A grant
// revoked already records grant.cascaded instead, its own fields
// unchanged; with nothing left to undo, a repeat returns the revoked state.
func (s *svc) revokeGrant(c *core.Cmd, in *api.GrantRevokeIn, t *grantRevokeTarget) (*api.GrantRevokeOut, error) {
	g := t.g
	if g.RevokedAt.Valid && t.left.count() == 0 {
		return &api.GrantRevokeOut{Grant: g.ref()}, nil // terminal: a repeat returns the revoked state
	}
	out := &api.GrantRevokeOut{}
	reason := in.Body.Reason
	var revoked []string
	for _, m := range t.left.connections {
		r, err := s.revokeConnection(c, &revokeTarget{m: m, full: true, remove: m.Workspaces, sessions: t.sessions[m.ID]}, reason)
		if err != nil {
			return nil, err
		}
		out.ConnectionsRevoked++
		out.SessionsEnded += r.SessionsEnded
		revoked = append(revoked, m.ID)
	}
	for _, gm := range t.left.members {
		if err := removeMember(c, gm, reason); err != nil {
			return nil, err
		}
		out.MembersRemoved++
	}
	for _, gr := range t.left.roles {
		if err := removeRoles(c, gr, g.ID, reason); err != nil {
			return nil, err
		}
		out.RolesRemoved += len(gr.roles)
	}
	payload := map[string]any{"grant": g.ID, "reason": reason, "cascade": in.Body.Cascade, "connections_revoked": nonNilList(revoked),
		"members_removed": out.MembersRemoved, "roles_removed": out.RolesRemoved, "sessions_ended": out.SessionsEnded}
	typ := "grant.revoked"
	if g.RevokedAt.Valid {
		// Revoked already: the grant's own fields stay as they are.
		typ = "grant.cascaded"
		if _, err := c.Tx.ExecContext(c.Ctx, `UPDATE provisioning_grant SET version = version + 1, updated_at = ?, updated_by = ? WHERE id = ?`,
			c.Now, by(c), g.ID); err != nil {
			return nil, err
		}
	} else if _, err := c.Tx.ExecContext(c.Ctx, `UPDATE provisioning_grant SET revoked_at = ?, revoked_by = ?, revoke_reason = ?, version = version + 1,
		updated_at = ?, updated_by = ? WHERE id = ? AND revoked_at IS NULL`, c.Now, by(c), reason, c.Now, by(c), g.ID); err != nil {
		return nil, err
	}
	g.Version++
	seq, err := c.Emit(core.EventIn{Stream: core.Instance, Type: typ, ObjectType: "grant", ObjectID: g.ID, VersionAfter: g.Version, Payload: payload})
	if err != nil {
		return nil, err
	}
	out.Grant, out.EventSeq = g.ref(), seq
	return out, nil
}

// removeMember removes a membership a grant made, recording member.removed
// on its workspace's stream in the shape the workspace package records and
// replays (workspace.MemberRemoved). The command holds the workspace's
// lock.
func removeMember(c *core.Cmd, gm grantMember, reason string) error {
	if _, err := c.Emit(core.EventIn{Stream: gm.ws, Type: "member.removed", ObjectType: "member", ObjectID: gm.actor,
		VersionAfter: gm.version + 1, Payload: map[string]any{"member": gm.actor, "handle": gm.handle, "reason": reason,
			"was": map[string]any{"access": gm.access, "roles": nonNilList(gm.roles)}}}); err != nil {
		return err
	}
	if _, err := c.Tx.ExecContext(c.Ctx, "DELETE FROM membership WHERE workspace_id = ? AND actor_id = ? AND version = ?", gm.ws, gm.actor, gm.version); err != nil {
		return err
	}
	return dropCoordinator(c, gm.ws, gm.handle)
}

// dropCoordinator takes a removed member's handle out of its workspace's
// coordinators setting, at a config version of its own, recording
// config.changed on the workspace's stream in the shape the workspace
// package records and replays (workspace.ConfigChanged), as member.remove
// does (workflow.Config.WithoutAgent). The command holds the workspace's
// lock.
func dropCoordinator(c *core.Cmd, ws int64, handle string) error {
	var key, raw string
	var version int64
	if err := c.Tx.QueryRowContext(c.Ctx, "SELECT key, config, config_version FROM workspace WHERE id = ?", ws).Scan(&key, &raw, &version); err != nil {
		return err
	}
	var cfg workflow.Config
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return fmt.Errorf("workspace %s: config: %w", key, err)
	}
	next, named := cfg.WithoutAgent(handle)
	if !named {
		return nil
	}
	next = workflow.Normalise(next)
	stored, err := canon.Marshal(next)
	if err != nil {
		return fmt.Errorf("workspace %s: config: %w", key, err)
	}
	if _, err := c.Emit(core.EventIn{Stream: ws, Type: "config.changed", ObjectType: "config", ObjectID: key, VersionAfter: version + 1,
		Payload: map[string]any{"config_version": version + 1, "config": next}}); err != nil {
		return err
	}
	_, err = c.Tx.ExecContext(c.Ctx, `UPDATE workspace SET config = ?, config_version = ?, version = version + 1, updated_at = ?, updated_by = ?
		WHERE id = ? AND config_version = ?`, string(stored), version+1, c.Now, by(c), ws, version)
	return err
}

// removeRoles takes back the roles a grant's use added to a membership the
// grant did not make, recording member.updated naming the grant on the
// workspace's stream, in the shape the workspace package records and
// replays. The command holds the workspace's lock.
func removeRoles(c *core.Cmd, gr grantRoles, grantID, reason string) error {
	gm := gr.member
	next := []string{}
	for _, r := range gm.roles {
		if !contains(gr.roles, r) {
			next = append(next, r)
		}
	}
	if _, err := c.Emit(core.EventIn{Stream: gm.ws, Type: "member.updated", ObjectType: "member", ObjectID: gm.actor,
		VersionAfter: gm.version + 1, Payload: map[string]any{"member": gm.actor, "handle": gm.handle, "access": gm.access, "roles": next,
			"was": map[string]any{"access": gm.access, "roles": nonNilList(gm.roles)}, "grant": grantID, "roles_removed": gr.roles,
			"reason": reason}}); err != nil {
		return err
	}
	_, err := c.Tx.ExecContext(c.Ctx, `UPDATE membership SET role_labels = ?, version = version + 1, updated_at = ?, updated_by = ?
		WHERE workspace_id = ? AND actor_id = ? AND version = ?`, jsonText(next), c.Now, by(c), gm.ws, gm.actor, gm.version)
	return err
}

// provisionedCap is the latest a connection made under the grant may expire.
func provisionedCap(g *grant) int64 { return g.ExpiresAt + ProvisionedMargin.Milliseconds() }

// grant.list and grant.get

// listGrants lists the grants the caller may see, newest first.
func (s *svc) listGrants(ctx context.Context, c *core.ReadCmd, in *api.GrantListIn) (*api.GrantListOut, error) {
	out := &api.GrantListOut{Grants: []api.GrantRow{}}
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		*out = api.GrantListOut{Grants: []api.GrantRow{}}
		cs, all, err := s.callerOf(ctx, q, c.Actor)
		if err != nil {
			return err
		}
		query, args := "SELECT "+grantCols+" FROM provisioning_grant", []any{}
		if in.Grantee != "" {
			p, err := actorBy(ctx, q, "handle", in.Grantee)
			if err != nil {
				return err
			}
			if p == nil {
				return nil
			}
			query, args = query+" WHERE grantee = ?", append(args, p.ID)
		}
		rows, err := q.QueryContext(ctx, query+" ORDER BY created_at DESC, id DESC", args...)
		if err != nil {
			return err
		}
		var list []*grant
		for rows.Next() {
			g, err := scanGrant(rows)
			if err != nil {
				rows.Close()
				return err
			}
			if grantVisible(c.Actor, cs, g) && (!in.Live || g.live(c.Now)) {
				list = append(list, g)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		out.Total = len(list)
		start := 0
		if in.Cursor != "" {
			at, id, ok := parseCursor(in.Cursor)
			if !ok {
				return problem.Validation("cursor", "The cursor is not one grant.list gave.")
			}
			start = len(list)
			for i, g := range list {
				if g.CreatedAt < at || g.CreatedAt == at && g.ID < id {
					start = i
					break
				}
			}
		}
		limit := in.Limit
		if limit <= 0 {
			limit = 20
		}
		list = list[start:]
		more := len(list) > limit
		if more {
			list = list[:limit]
		}
		var ids []string
		for _, g := range list {
			ids = append(ids, g.Grantee, g.GrantedBy)
		}
		hs, err := handles(ctx, q, ids...)
		if err != nil {
			return err
		}
		page := make([]api.GrantRow, 0, len(list))
		for _, g := range list {
			page = append(page, grantRow(g, all, hs))
		}
		fitPage(len(page), func(k int) {
			out.Grants, out.NextCursor = page[:k], ""
			if k < len(page) || more {
				last := list[k-1]
				out.NextCursor = strconv.FormatInt(last.CreatedAt, 10) + "." + last.ID
			}
		}, func() int { return core.EncodedLen(out) })
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// grantRow is a grant as grant.list lists it, cut to core.RowBudget: its
// workspaces to the first that fit, at least one, counted.
func grantRow(g *grant, all map[int64]workspace, hs map[string]string) api.GrantRow {
	r := api.GrantRow{ID: g.ID, Grantee: hs[g.Grantee], GrantedBy: hs[g.GrantedBy], Workspaces: keysOf(all, g.Workspaces), UsedCount: g.UsedCount,
		MaxCount: g.MaxCount, ExpiresAt: g.ExpiresAt, RevokedAt: g.RevokedAt.Int64, Version: g.Version}
	if guardFollowupFit.Off() {
		return r
	}
	size := func() int { return core.EncodedLen(&r) }
	core.Fit(size, core.RowBudget, &r.Truncated,
		func() { keepList(&r.Workspaces, &r.WorkspacesCount, 1, core.RowBudget, size) },
		func() {
			core.Cut(&r.Grantee, core.NameBytes)
			core.Cut(&r.GrantedBy, core.NameBytes)
		})
	return r
}

// grantView is a grant whole: its ceiling, when and by whom it was granted
// and revoked, and every use, from its grant.used events (guard
// grant_uses).
func grantView(ctx context.Context, q store.Queryer, all map[int64]workspace, g *grant) (api.GrantView, error) {
	hs, err := handles(ctx, q, append([]string{g.Grantee, g.GrantedBy}, g.Agents...)...)
	if err != nil {
		return api.GrantView{}, err
	}
	v := api.GrantView{ID: g.ID, Grantee: hs[g.Grantee], Workspaces: keysOf(all, g.Workspaces), Scopes: nonNilList(g.Scopes),
		Roles: nonNilList(g.Roles), Agents: []string{}, NewAgents: g.NewAgents, Binding: g.Binding, MaxCount: g.MaxCount, UsedCount: g.UsedCount,
		ExpiresAt: g.ExpiresAt, RevokeReason: g.Reason, Uses: []api.GrantUse{}, Version: g.Version}
	for _, id := range g.Agents {
		v.Agents = append(v.Agents, hs[id])
	}
	left, err := leftOf(ctx, q, all, g)
	if err != nil {
		return v, err
	}
	v.LiveMade = left.count()
	rows, err := q.QueryContext(ctx, `SELECT seq, at, type, actor, payload FROM event WHERE workspace_id = 0 AND object_type = 'grant' AND object_id = ?
		ORDER BY seq`, g.ID)
	if err != nil {
		return v, err
	}
	type use struct {
		at, seq int64
		p       map[string]any
	}
	var uses []use
	for rows.Next() {
		var seq, at int64
		var typ, actor, payload string
		if err := rows.Scan(&seq, &at, &typ, &actor, &payload); err != nil {
			rows.Close()
			return v, err
		}
		switch typ {
		case "grant.created", "grant.revoked":
			var a api.Actor
			if err := json.Unmarshal([]byte(actor), &a); err != nil {
				rows.Close()
				return v, fmt.Errorf("grant %s: %s's actor: %w", g.ID, typ, err)
			}
			ch := api.Changed{At: at, Seq: seq, By: a}
			if typ == "grant.created" {
				v.Granted = ch
			} else {
				v.Revoked = &ch
			}
		case "grant.used":
			var p map[string]any
			if err := json.Unmarshal([]byte(payload), &p); err != nil {
				rows.Close()
				return v, fmt.Errorf("grant %s: grant.used: %w", g.ID, err)
			}
			uses = append(uses, use{at: at, seq: seq, p: p})
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return v, err
	}
	if guardGrantUses.Off() {
		return v, nil
	}
	str := func(p map[string]any, k string) string { s, _ := p[k].(string); return s }
	var agents []string
	for _, u := range uses {
		agents = append(agents, str(u.p, "agent"))
	}
	ah, err := handles(ctx, q, agents...)
	if err != nil {
		return v, err
	}
	for _, u := range uses {
		created, _ := u.p["created"].(bool)
		v.Uses = append(v.Uses, api.GrantUse{Operation: str(u.p, "operation"), Connection: str(u.p, "connection"), HostLabel: str(u.p, "host_label"),
			Agent: ah[str(u.p, "agent")], Workspace: str(u.p, "workspace"), Created: created, At: u.at, Seq: u.seq})
	}
	return v, nil
}
