package identity_test

import (
	"context"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/check"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// The provisioning grants' tests (follow-up plan, sections 4 and 7; 1c).
// coord-1, the coordinator, is the grantee: an agent whose connection has the
// provision scope.

// setGrants sets provisioning_grants in a workspace's config, as an admin.
func setGrants(t testing.TB, admin *apitest.Client, ws string, on bool) {
	t.Helper()
	var cfg api.ConfigGetOut
	admin.Call("config.get", apitest.P{"ws": ws}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
	c := cfg.Config
	c.ProvisioningGrants = &on
	admin.Call("config.change", apitest.P{"ws": ws}, body{"expected_version": cfg.ConfigVersion, "config": c}).WantStatus(t, http.StatusOK)
}

// coordinator is coord-1's session, on a connection with the provision scope.
func coordinator(w *apitest.World, scopes ...string) *apitest.Client {
	if len(scopes) == 0 {
		scopes = []string{"read", "write", "provision"}
	}
	return w.Agent("coord-1", "box-c", "coordinator", apitest.WithScopes(scopes...))
}

// grantBody is a grant to coord-1 in PA: read and write, role implementer,
// 10 uses, a day; more replaces or adds fields.
func grantBody(more body) body {
	b := body{"grantee": "coord-1", "workspaces": []string{apitest.PA}, "scopes": []string{"read", "write"}, "roles": []string{"implementer"},
		"max_count": 10, "expires_in_days": 1}
	for k, v := range more {
		b[k] = v
	}
	return b
}

// newGrant creates a grant as admin and returns its id.
func newGrant(t testing.TB, admin *apitest.Client, b body) string {
	t.Helper()
	var out api.GrantCreateOut
	admin.Call("grant.create", nil, b).WantStatus(t, http.StatusCreated).JSON(t, &out)
	return out.Grant.ID
}

var useKeys struct {
	sync.Mutex
	n int
}

func useKey() string {
	useKeys.Lock()
	defer useKeys.Unlock()
	useKeys.n++
	return fmt.Sprintf("PA:use:%d", useKeys.n)
}

// provConnection sends provision.connection_add as c: a connection for agent in
// PA, read and write, unless more says otherwise.
func provConnection(c *apitest.Client, grant, agent, host string, more body) *apitest.Response {
	b := body{"idempotency_key": useKey(), "grant": grant, "agent": agent, "host_label": host, "workspaces": []string{apitest.PA},
		"scopes": []string{"read", "write"}}
	for k, v := range more {
		b[k] = v
	}
	return c.Call("provision.connection_add", nil, b)
}

// provMember sends provision.member_add as c: agent in PA as implementer,
// a new one when fresh.
func provMember(c *apitest.Client, grant, agent string, fresh bool, more body) *apitest.Response {
	b := body{"idempotency_key": useKey(), "grant": grant, "agent": agent, "new_agent": fresh, "workspace": apitest.PA,
		"roles": []string{"implementer"}}
	for k, v := range more {
		b[k] = v
	}
	return c.Call("provision.member_add", nil, b)
}

// limits returns the fields of a grant_exceeded's violations.
func limitFields(p *problem.Problem) []string {
	var out []string
	for _, v := range p.Violations {
		out = append(out, v.Field)
	}
	return out
}

func wantLimits(t testing.TB, r *apitest.Response, fields ...string) *problem.Problem {
	t.Helper()
	p := r.WantProblem(t, http.StatusForbidden, "grant_exceeded")
	if got := strings.Join(limitFields(p), ","); got != strings.Join(fields, ",") {
		t.Errorf("grant_exceeded lists %s, want %s: %+v", got, strings.Join(fields, ","), p.Violations)
	}
	if len(r.Body) > refusalBudget {
		t.Errorf("grant_exceeded: %d bytes, over %d", len(r.Body), refusalBudget)
	}
	return p
}

// TestGrantsOffByDefault (follow-up plan, ruling 10): provisioning_grants
// is off in a workspace whose config does not name it, so grant.create
// there is 403 grants_disabled naming its admins (guard
// grants_default_off); once an admin turns it on, the grant is made.
func TestGrantsOffByDefault(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		coordinator(w)
		p := lead.Call("grant.create", nil, grantBody(nil)).WantProblem(t, http.StatusForbidden, "grants_disabled")
		if p.WhoCan == nil || !slices.Contains(p.WhoCan.Actors, "lead") {
			t.Errorf("who_can %+v", p.WhoCan)
		}
		if n := count(t, w, "provisioning_grant"); n != 0 {
			t.Fatalf("a refused grant made %d rows", n)
		}
		setGrants(t, lead, apitest.PA, true)
		newGrant(t, lead, grantBody(nil))
		w.Check(t)
	})
}

// TestGrantCeiling: a use stays within its grant's ceiling (guard
// grant_ceiling): a workspace, a binding looser than the grant's, a role
// or a new agent beyond it is 403 grant_exceeded, one violation per limit
// broken, recorded; within it, the use is made.
func TestGrantCeiling(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		coord := coordinator(w)
		w.Agent("impl-1", "box-a", "implementer", apitest.OnWorkspaces(apitest.PA, apitest.PB))
		setGrants(t, lead, apitest.PA, true)
		setGrants(t, lead, apitest.PB, true)
		g := newGrant(t, lead, grantBody(body{"agents": []string{"impl-1"}, "binding": "exact"}))

		wantLimits(t, provConnection(coord, g, "impl-1", "box-x", body{"workspaces": []string{apitest.PA, apitest.PB}}), "workspaces")
		wantLimits(t, provConnection(coord, g, "impl-1", "box-x", body{"address_binding": "subnet"}), "address_binding")
		wantLimits(t, provConnection(coord, g, "impl-1", "box-x", body{"workspaces": []string{apitest.PB}, "address_binding": "subnet"}),
			"workspaces", "address_binding")
		wantLimits(t, provMember(coord, g, "impl-1", false, body{"roles": []string{"reviewer"}}), "roles")
		wantLimits(t, provMember(coord, g, "impl-9", true, nil), "new_agent")
		if n := count(t, w, "connection WHERE host_label = 'box-x'") + count(t, w, "actor WHERE handle = 'impl-9'"); n != 0 {
			t.Fatalf("a refused use made %d rows", n)
		}
		var out api.ProvisionConnectionAddOut
		r := provConnection(coord, g, "impl-1", "box-x", nil).WantStatus(t, http.StatusCreated)
		r.JSON(t, &out)
		if out.Grant.UsedCount != 1 || out.Grant.MaxCount != 10 || !strings.HasPrefix(out.EnrolmentCode, "bt_e_") || len(r.Body) > secretBudget {
			t.Errorf("provision.connection_add: %s", r.Body)
		}
		if got := one[string](t, w, "SELECT address_binding FROM connection WHERE id = ?", out.Connection.ID); got != "exact" {
			t.Errorf("the connection's binding is %s, want the grant's exact", got)
		}
		if got := one[string](t, w, "SELECT p.handle FROM connection m JOIN actor p ON p.id = m.responsible_human WHERE m.id = ?", out.Connection.ID); got != "lead" {
			t.Errorf("the connection's responsible human is %s, want the grantor", got)
		}
		w.RunJob(t, "secevent.flush")
		if n := count(t, w, "security_event WHERE code = 'grant_exceeded'"); n == 0 {
			t.Errorf("the uses beyond the ceiling were not recorded")
		}
		w.Check(t)
	})
}

// TestGrantNeverAdmin: a grant gives no human anything (guard
// grant_no_admin): a human grantee, or a human among its agents, is 422
// invalid_reference, and a use never names the provision scope (the
// schema leaves it out). What a use makes is an agent with access agent.
func TestGrantNeverAdmin(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		coord := coordinator(w)
		w.Human("dev-1", apitest.Member, apitest.PA)
		setGrants(t, lead, apitest.PA, true)
		lead.Call("grant.create", nil, grantBody(body{"grantee": "dev-1"})).WantProblem(t, http.StatusUnprocessableEntity, "invalid_reference")
		lead.Call("grant.create", nil, grantBody(body{"agents": []string{"dev-1"}})).WantProblem(t, http.StatusUnprocessableEntity, "invalid_reference")
		g := newGrant(t, lead, grantBody(body{"new_agents": true}))
		provConnection(coord, g, "coord-1", "box-p", body{"scopes": []string{"read", "provision"}}).
			WantProblem(t, http.StatusBadRequest, "validation_failed")
		wantLimits(t, provMember(coord, g, "dev-1", false, nil), "agent")
		provMember(coord, g, "impl-4", true, nil).WantStatus(t, http.StatusCreated)
		if got := one[string](t, w, `SELECT m.access FROM membership m JOIN actor p ON p.id = m.actor_id
			WHERE p.handle = 'impl-4'`); got != "agent" {
			t.Errorf("impl-4's access is %s", got)
		}
		if n := count(t, w, "actor WHERE handle = 'impl-4' AND kind = 'agent' AND operator = 0"); n != 1 {
			t.Errorf("impl-4 is not a plain agent")
		}
		w.Check(t)
	})
}

// TestGrantDecideOnlyNamed: a use gives decide only where the grant names
// it (guard grant_decide). Neither a grant nor a use names propose
// (TestGrantNeverGivesPropose).
func TestGrantDecideOnlyNamed(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		coord := coordinator(w)
		setGrants(t, lead, apitest.PA, true)
		g := newGrant(t, lead, grantBody(nil))
		p := wantLimits(t, provConnection(coord, g, "coord-1", "box-d", body{"scopes": []string{"read", "decide"}}), "scopes")
		if !strings.Contains(p.Violations[0].Detail, "decide") {
			t.Errorf("the limit does not name decide: %s", p.Violations[0].Detail)
		}
		named := newGrant(t, lead, grantBody(body{"scopes": []string{"read", "write", "decide"}}))
		var out api.ProvisionConnectionAddOut
		provConnection(coord, named, "coord-1", "box-d", body{"scopes": []string{"read", "decide"}}).WantStatus(t, http.StatusCreated).JSON(t, &out)
		if got := one[string](t, w, "SELECT scopes FROM connection WHERE id = ?", out.Connection.ID); got != `["decide","read"]` {
			t.Errorf("the connection's scopes are %s", got)
		}
		w.Check(t)
	})
}

// TestGrantNeverGivesPropose (follow-up plan, ruling 9; R82c; finding
// r-06): no grant gives propose or provision. grant.create and
// provision.connection_add refuse both in their schemas (400
// validation_failed). Below the schema, the grant rule refuses them too
// (ruling R88): a use sent to core itself, which no HTTP request can
// carry past the enum, asking for propose under a stored grant that names
// it, which no request can create, is 403 grant_exceeded, the scopes limit
// saying propose is never given through a grant, and makes no connection.
// Guard grant_no_admin.
func TestGrantNeverGivesPropose(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		coord := coordinator(w)
		setGrants(t, lead, apitest.PA, true)
		for _, sc := range []string{"propose", "provision"} {
			lead.Call("grant.create", nil, grantBody(body{"scopes": []string{"read", sc}})).WantProblem(t, http.StatusBadRequest, "validation_failed")
		}
		g := newGrant(t, lead, grantBody(nil))
		provConnection(coord, g, "coord-1", "box-d", body{"scopes": []string{"read", "propose"}}).WantProblem(t, http.StatusBadRequest, "validation_failed")
		// A stored grant that names propose, which no request can create.
		if _, err := w.Store().W.ExecContext(context.Background(), `UPDATE provisioning_grant SET scopes = '["propose","read","write"]' WHERE id = ?`, g); err != nil {
			t.Fatal(err)
		}
		r := coord.Call("provision.connection_add", nil, body{"idempotency_key": useKey(), "grant": g, "agent": "coord-1", "host_label": "box-d",
			"workspaces": []string{apitest.PA}, "scopes": []string{"read", "propose"}})
		if r.Status != http.StatusBadRequest {
			t.Fatalf("a use asking for propose: %d %s", r.Status, r.Body)
		}
		// The rule itself: the same use, past the schema.
		for _, sc := range []string{"propose", "provision"} {
			_, err := w.App.Deps.Core.Execute(context.Background(), "provision.connection_add",
				core.CredentialInput{Method: http.MethodPost, Bearer: coord.Secret(), Addr: netip.MustParseAddr(coord.Addr)},
				&api.ProvisionConnectionAddIn{Body: api.ProvisionConnectionAddBody{IdempotencyKey: useKey(), Grant: g, Agent: "coord-1", HostLabel: "box-d",
					Workspaces: []string{apitest.PA}, Scopes: []string{"read", sc}}})
			p := problem.As(err)
			if p == nil || p.Status != http.StatusForbidden || p.Code != problem.CodeGrantExceeded {
				t.Fatalf("a use asking for %s, past the schema: %v", sc, err)
			}
			found := false
			for _, v := range p.Violations {
				found = found || (v.Field == "scopes" && strings.Contains(v.Detail, sc+" is never given through a grant"))
			}
			if !found {
				t.Fatalf("the refusal of %s names no scopes limit: %+v", sc, p.Violations)
			}
		}
		if n := count(t, w, "connection WHERE grant_id = ?", g); n != 0 {
			t.Fatalf("%d connections under the grant", n)
		}
		w.Check(t)
	})
}

// TestGrantNoChain: only the grantee uses its grant (guard
// grant_no_chain): another agent, even one the grant names and whose own
// connection has the provision scope, is refused as holding no such grant;
// the grantee's session cannot grant (a floor operation).
func TestGrantNoChain(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		coord := coordinator(w)
		other := w.Agent("impl-1", "box-a", "implementer", apitest.WithScopes("read", "write", "provision"))
		setGrants(t, lead, apitest.PA, true)
		g := newGrant(t, lead, grantBody(body{"agents": []string{"impl-1"}}))
		p := provConnection(other, g, "impl-1", "box-o", nil).WantProblem(t, http.StatusUnprocessableEntity, "invalid_reference")
		if p.Field != "grant" {
			t.Errorf("field %q", p.Field)
		}
		if n := count(t, w, "connection WHERE host_label = 'box-o'"); n != 0 {
			t.Errorf("another agent's use made a connection")
		}
		coord.Call("grant.create", nil, grantBody(body{"grantee": "impl-1"})).WantProblem(t, http.StatusForbidden, "human_only")
		provConnection(coord, g, "impl-1", "box-o", nil).WantStatus(t, http.StatusCreated)
		w.Check(t)
	})
}

// TestGrantNoOtherAgent: a use is for the grantee (connections only), an
// agent it made under the grant, or an agent the grant names (guard
// grant_agents), so a grantee never impersonates another agent through a
// new connection.
func TestGrantNoOtherAgent(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		coord := coordinator(w)
		w.Agent("rev-1", "box-r", "reviewer")
		setGrants(t, lead, apitest.PA, true)
		g := newGrant(t, lead, grantBody(body{"new_agents": true}))
		wantLimits(t, provConnection(coord, g, "rev-1", "box-x", nil), "agent")
		wantLimits(t, provMember(coord, g, "rev-1", false, nil), "agent")
		wantLimits(t, provMember(coord, g, "coord-1", false, nil), "agent")
		provConnection(coord, g, "coord-1", "box-y", nil).WantStatus(t, http.StatusCreated)
		provMember(coord, g, "impl-4", true, nil).WantStatus(t, http.StatusCreated)
		provConnection(coord, g, "impl-4", "box-m", nil).WantStatus(t, http.StatusCreated)
		if n := count(t, w, "connection m JOIN actor p ON p.id = m.agent_id WHERE p.handle = 'rev-1'"); n != 1 {
			t.Errorf("rev-1 has %d connections, want its own 1", n)
		}
		w.Check(t)
	})
}

// TestGrantorRechecked: each use is rechecked against its grantor's
// authority and the workspace's switch at the time of use (guard
// grantor_recheck): once the grantor is no longer an admin there, or is
// disabled, a use is 403 grant_exceeded; once provisioning_grants is off,
// 403 grants_disabled; restored, uses go on.
func TestGrantorRechecked(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		coord := coordinator(w)
		dev := w.Human("dev-1", apitest.Admin, apitest.PA)
		setGrants(t, lead, apitest.PA, true)
		g := newGrant(t, dev, grantBody(nil))
		provConnection(coord, g, "coord-1", "box-1", nil).WantStatus(t, http.StatusCreated)

		devVersion := func() int64 {
			var ml api.MemberListOut
			lead.Call("member.list", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &ml)
			for _, m := range ml.Members {
				if m.Handle == "dev-1" {
					return m.Version
				}
			}
			t.Fatal("dev-1 is not a member of PA")
			return 0
		}
		lead.Call("member.update", apitest.P{"ws": apitest.PA, "handle": "dev-1"}, body{"expected_version": devVersion(), "access": "member"}).
			WantStatus(t, http.StatusOK)
		p := wantLimits(t, provConnection(coord, g, "coord-1", "box-2", nil), "grant")
		if !strings.Contains(p.Violations[0].Detail, "dev-1") || p.WhoCan == nil || !slices.Contains(p.WhoCan.Actors, "dev-1") {
			t.Errorf("the refusal does not name the grantor: %+v", p)
		}
		lead.Call("member.update", apitest.P{"ws": apitest.PA, "handle": "dev-1"}, body{"expected_version": devVersion(), "access": "admin"}).
			WantStatus(t, http.StatusOK)
		provConnection(coord, g, "coord-1", "box-2", nil).WantStatus(t, http.StatusCreated)

		setGrants(t, lead, apitest.PA, false)
		provConnection(coord, g, "coord-1", "box-3", nil).WantProblem(t, http.StatusForbidden, "grants_disabled")
		setGrants(t, lead, apitest.PA, true)

		var pv api.PersonGetOut
		lead.Call("person.get", apitest.P{"handle": "dev-1"}, nil).WantStatus(t, http.StatusOK).JSON(t, &pv)
		lead.Call("person.update", apitest.P{"handle": "dev-1"}, body{"expected_version": pv.Person.Version, "disabled": true}).
			WantStatus(t, http.StatusOK)
		wantLimits(t, provConnection(coord, g, "coord-1", "box-3", nil), "grant")
		if n := count(t, w, "connection WHERE grant_id = ?", g); n != 2 {
			t.Errorf("%d connections under the grant, want 2", n)
		}
		w.Check(t)
	})
}

// TestGrantCountRace: concurrent uses at the limit: of six at once, the
// grant's max_count of 2 are made and the rest refused, and used_count
// never passes max_count (guard grant_count).
func TestGrantCountRace(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		coord := coordinator(w)
		setGrants(t, lead, apitest.PA, true)
		g := newGrant(t, lead, grantBody(body{"max_count": 2}))
		var wg sync.WaitGroup
		statuses := make([]int, 6)
		for i := range statuses {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				statuses[i] = provConnection(coord, g, "coord-1", fmt.Sprintf("box-%d", i), nil).Status
			}(i)
		}
		wg.Wait()
		made := 0
		for _, s := range statuses {
			switch s {
			case http.StatusCreated:
				made++
			case http.StatusForbidden:
			default:
				t.Errorf("a use answered %d", s)
			}
		}
		if made != 2 {
			t.Errorf("%d uses made, want 2: %v", made, statuses)
		}
		if n := one[int](t, w, "SELECT used_count FROM provisioning_grant WHERE id = ?", g); n != 2 {
			t.Errorf("used_count %d", n)
		}
		if n := count(t, w, "connection WHERE grant_id = ?", g); n != 2 {
			t.Errorf("%d connections under the grant", n)
		}
		w.Check(t)
	})
}

// provisioned is a grant whose grantee made an agent and its enrolled
// connection, with a live session.
type provisioned struct {
	grant      string
	connection string
	session    *apitest.Client
}

// provision has coord make agent and its connection host under a new grant
// from admin, then enrols the connection from addr and starts its session.
func provision(t *testing.T, w *apitest.World, admin, coord *apitest.Client, agent, host, addr string) provisioned {
	t.Helper()
	g := newGrant(t, admin, grantBody(body{"new_agents": true, "max_count": 2}))
	provMember(coord, g, agent, true, nil).WantStatus(t, http.StatusCreated)
	var out api.ProvisionConnectionAddOut
	provConnection(coord, g, agent, host, nil).WantStatus(t, http.StatusCreated).JSON(t, &out)
	install := newInstall()
	var enrolled api.ConnectionEnrollOut
	enroll(w, out.EnrolmentCode, addr, install, host).WantStatus(t, http.StatusCreated).JSON(t, &enrolled)
	var started api.SessionStartOut
	w.Token(enrolled.ConnectionToken).From(addr).Call("session.start", nil, body{"acting_roles": implementerInPA, "install_id": install,
		"host_label": host, "client_version": "1.0.0"}).WantStatus(t, http.StatusCreated).JSON(t, &started)
	return provisioned{grant: g, connection: out.Connection.ID, session: w.Token(started.SessionToken).From(addr)}
}

// TestGrantCascade: revoking a grant with cascade revokes the connections it
// added and removes the members it added, in the same command (guard
// grant_cascade): the connection's session then gets 401 session_ended, and
// the agent is no member. Without cascade, only the grant is revoked.
func TestGrantCascade(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		coord := coordinator(w)
		setGrants(t, lead, apitest.PA, true)
		p := provision(t, w, lead, coord, "impl-4", "box-m", "10.70.0.10")
		p.session.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK)
		var out api.GrantRevokeOut
		r := lead.Call("grant.revoke", apitest.P{"id": p.grant}, body{"reason": "The setup is done", "cascade": true}).WantStatus(t, http.StatusOK)
		r.JSON(t, &out)
		if out.ConnectionsRevoked != 1 || out.MembersRemoved != 1 || out.SessionsEnded != 1 || len(r.Body) > ackBudget {
			t.Errorf("grant.revoke: %s", r.Body)
		}
		p.session.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantProblem(t, http.StatusUnauthorized, "session_ended")
		if n := count(t, w, "membership m JOIN actor p ON p.id = m.actor_id WHERE p.handle = 'impl-4'"); n != 0 {
			t.Errorf("impl-4 is still a member")
		}
		provConnection(coord, p.grant, "coord-1", "box-z", nil).WantProblem(t, http.StatusForbidden, "grant_exceeded")
		// Again, a repeat changes nothing.
		lead.Call("grant.revoke", apitest.P{"id": p.grant}, body{"reason": "The setup is done", "cascade": true}).WantStatus(t, http.StatusOK)

		// Without cascade, what it made stays.
		q := provision(t, w, lead, coord, "impl-5", "box-n", "10.71.0.10")
		lead.Call("grant.revoke", apitest.P{"id": q.grant}, body{"reason": "The setup is done"}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.ConnectionsRevoked != 0 || out.MembersRemoved != 0 {
			t.Errorf("grant.revoke without cascade: %+v", out)
		}
		q.session.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}

// TestGrantCascadeLater (finding r-08): a grant revoked without cascade
// can still be cascaded later. Its view counts what it made that is still
// in place (live_made); grant.revoke with cascade then revokes its connection
// and removes its member in one command, recorded as grant.cascaded, and
// leaves the grant's own revocation (who, when, why) as it was. A repeat
// with nothing left is terminal. Guard grant_cascade_later.
func TestGrantCascadeLater(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		coord := coordinator(w)
		setGrants(t, lead, apitest.PA, true)
		p := provision(t, w, lead, coord, "impl-4", "box-m", "10.72.0.10")
		var out api.GrantRevokeOut
		lead.Call("grant.revoke", apitest.P{"id": p.grant}, body{"reason": "Stop using it"}).WantStatus(t, http.StatusOK).JSON(t, &out)
		var g api.GrantGetOut
		lead.Call("grant.get", apitest.P{"id": p.grant}, nil).WantStatus(t, http.StatusOK).JSON(t, &g)
		if g.Grant.LiveMade != 2 || g.Grant.Revoked == nil {
			t.Fatalf("after a plain revoke: live_made %d, revoked %v", g.Grant.LiveMade, g.Grant.Revoked)
		}
		out = api.GrantRevokeOut{}
		lead.Call("grant.revoke", apitest.P{"id": p.grant}, body{"reason": "Undo what it made", "cascade": true}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.ConnectionsRevoked != 1 || out.MembersRemoved != 1 || out.SessionsEnded != 1 {
			t.Fatalf("the later cascade: %+v", out)
		}
		p.session.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantProblem(t, http.StatusUnauthorized, "session_ended")
		if n := count(t, w, "event WHERE workspace_id = 0 AND type = 'grant.cascaded' AND object_id = ?", p.grant); n != 1 {
			t.Errorf("%d grant.cascaded", n)
		}
		if got := one[string](t, w, "SELECT revoke_reason FROM provisioning_grant WHERE id = ?", p.grant); got != "Stop using it" {
			t.Errorf("the grant's own reason became %q", got)
		}
		g = api.GrantGetOut{}
		lead.Call("grant.get", apitest.P{"id": p.grant}, nil).WantStatus(t, http.StatusOK).JSON(t, &g)
		if g.Grant.LiveMade != 0 {
			t.Errorf("after the cascade: live_made %d", g.Grant.LiveMade)
		}
		before := count(t, w, "event WHERE workspace_id = 0")
		lead.Call("grant.revoke", apitest.P{"id": p.grant}, body{"reason": "Again", "cascade": true}).WantStatus(t, http.StatusOK)
		if n := count(t, w, "event WHERE workspace_id = 0"); n != before {
			t.Errorf("a repeat recorded %d events", n-before)
		}
		w.Check(t)
	})
}

// TestGrantCascadeRoles (finding r-07): a member use that adds a role to
// an agent already a member (a membership the grant did not make) records
// it in grant.used as roles_added; a cascading revoke takes back exactly
// that role, recorded as member.updated naming the grant, and leaves the
// roles the agent held before. audit verify checks the roles a use added.
// Guard grant_cascade_roles.
func TestGrantCascadeRoles(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		coord := coordinator(w)
		w.Agent("impl-1", "box-a", "implementer")
		setGrants(t, lead, apitest.PA, true)
		g := newGrant(t, lead, grantBody(body{"agents": []string{"impl-1"}, "roles": []string{"implementer", "reviewer"}}))
		provMember(coord, g, "impl-1", false, body{"roles": []string{"implementer", "reviewer"}}).WantStatus(t, http.StatusCreated)
		used := one[string](t, w, "SELECT payload FROM event WHERE workspace_id = 0 AND type = 'grant.used' AND object_id = ?", g)
		if !strings.Contains(used, `"roles_added":["reviewer"]`) {
			t.Errorf("grant.used %s", used)
		}
		var out api.GrantRevokeOut
		lead.Call("grant.revoke", apitest.P{"id": g}, body{"reason": "Undo it all", "cascade": true}).WantStatus(t, http.StatusOK).JSON(t, &out)
		roles := one[string](t, w, `SELECT m.role_labels FROM membership m JOIN actor p ON p.id = m.actor_id
			WHERE p.handle = 'impl-1' AND m.workspace_id = ?`, w.WS(apitest.PA))
		if out.RolesRemoved != 1 || out.MembersRemoved != 0 || roles != `["implementer"]` {
			t.Fatalf("after the cascade: %+v; impl-1's roles in PA: %s", out, roles)
		}
		ev := one[string](t, w, "SELECT payload FROM event WHERE workspace_id = ? AND type = 'member.updated' ORDER BY seq DESC LIMIT 1", w.WS(apitest.PA))
		if !strings.Contains(ev, `"grant":"`+g+`"`) || !strings.Contains(ev, `"roles_removed":["reviewer"]`) {
			t.Errorf("member.updated %s", ev)
		}
		w.Check(t)
	})
}

// TestGrantUsesListed: a grant lists every use, oldest first: what it
// made, for whom, where and when (guard grant_uses); its grantor, an admin
// of its workspace and its grantee's session see it, others do not.
func TestGrantUsesListed(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		coord := coordinator(w)
		setGrants(t, lead, apitest.PA, true)
		g := newGrant(t, lead, grantBody(body{"new_agents": true}))
		provMember(coord, g, "impl-4", true, nil).WantStatus(t, http.StatusCreated)
		var m api.ProvisionConnectionAddOut
		provConnection(coord, g, "impl-4", "box-m", nil).WantStatus(t, http.StatusCreated).JSON(t, &m)
		var out api.GrantGetOut
		lead.Call("grant.get", apitest.P{"id": g}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
		u := out.Grant.Uses
		if out.Grant.UsedCount != 2 || len(u) != 2 || u[0].Operation != "provision.member_add" || u[0].Agent != "impl-4" || !u[0].Created ||
			u[0].Workspace != apitest.PA || u[1].Operation != "provision.connection_add" || u[1].Connection != m.Connection.ID || u[1].HostLabel != "box-m" ||
			u[1].Agent != "impl-4" || u[0].Seq >= u[1].Seq || out.Grant.Granted.By.Handle != "lead" {
			t.Errorf("grant.get: %+v", out.Grant)
		}
		coord.Call("grant.get", apitest.P{"id": g}, nil).WantStatus(t, http.StatusOK)
		var list api.GrantListOut
		coord.Call("grant.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		if list.Total != 1 || list.Grants[0].UsedCount != 2 || list.Grants[0].GrantedBy != "lead" || list.Grants[0].Grantee != "coord-1" {
			t.Errorf("the grantee's grant.list: %+v", list)
		}
		other := w.Agent("rev-1", "box-r", "reviewer")
		other.Call("grant.get", apitest.P{"id": g}, nil).WantProblem(t, http.StatusNotFound, "not_found")
		pbAdmin := w.Human("dev-2", apitest.Admin, apitest.PB)
		pbAdmin.Call("grant.get", apitest.P{"id": g}, nil).WantProblem(t, http.StatusNotFound, "not_found")
		paAdmin := w.Human("dev-1", apitest.Admin, apitest.PA)
		paAdmin.Call("grant.get", apitest.P{"id": g}, nil).WantStatus(t, http.StatusOK)
		lead.CallQuery("grant.list", nil, url.Values{"live": {"true"}, "grantee": {"coord-1"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		if list.Total != 1 {
			t.Errorf("live grants of coord-1: %d", list.Total)
		}
		w.Check(t)
	})
}

// TestProvisionScope: a use needs the provision scope, which no other
// scope implies (follow-up plan, ruling 9; guard provision_scope).
func TestProvisionScope(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		coord := coordinator(w, "read", "write")
		setGrants(t, lead, apitest.PA, true)
		g := newGrant(t, lead, grantBody(nil))
		provConnection(coord, g, "coord-1", "box-s", nil).WantProblem(t, http.StatusForbidden, "scope_missing")
		provMember(coord, g, "coord-1", false, nil).WantProblem(t, http.StatusForbidden, "scope_missing")
		if n := count(t, w, "connection WHERE grant_id = ?", g); n != 0 {
			t.Errorf("a use without the scope made %d connections", n)
		}
	})
}

// TestGrantExpires: a grant is used until it expires, by the server's
// clock (guard grant_expiry); then a use is 403 grant_exceeded, and it no
// longer lists as live.
func TestGrantExpires(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		coord := coordinator(w)
		setGrants(t, lead, apitest.PA, true)
		g := newGrant(t, lead, grantBody(nil))
		provConnection(coord, g, "coord-1", "box-1", nil).WantStatus(t, http.StatusCreated)
		w.Clock.Advance(24*time.Hour - time.Minute)
		coord = startSession(t, w, coord, map[string]string{apitest.PA: "coordinator"})
		provConnection(coord, g, "coord-1", "box-2", nil).WantStatus(t, http.StatusCreated)
		w.Clock.Advance(time.Minute)
		p := wantLimits(t, provConnection(coord, g, "coord-1", "box-3", nil), "grant")
		if !strings.Contains(p.Violations[0].Detail, "expired") {
			t.Errorf("the limit does not say the grant expired: %s", p.Violations[0].Detail)
		}
		var list api.GrantListOut
		lead.CallQuery("grant.list", nil, url.Values{"live": {"true"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		if list.Total != 0 {
			t.Errorf("an expired grant lists as live")
		}
		w.Check(t)
	})
}

// TestAuditVerifyGrantRows: audit verify checks that every connection,
// membership and agent made under a grant has the grant.used that made it
// (guard grant_audit): the checks hold on what uses made, and fail on rows
// marked with the grant behind the operations' back.
func TestAuditVerifyGrantRows(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		coord := coordinator(w)
		a := w.Agent("impl-1", "box-a", "implementer")
		setGrants(t, lead, apitest.PA, true)
		p := provision(t, w, lead, coord, "impl-4", "box-m", "10.70.0.10")
		var checks []check.Check
		for _, m := range w.App.Modules {
			if m.Name == "identity" {
				checks = m.Checks
			}
		}
		ctx := context.Background()
		for _, c := range checks {
			if err := c.Run(ctx, w.Store().R); err != nil {
				t.Fatalf("check %q fails on what uses made: %v", c.Name, err)
			}
		}
		exec(t, w, "UPDATE connection SET grant_id = ? WHERE id = ?", p.grant, a.ConnectionID)
		exec(t, w, "UPDATE membership SET grant_id = ? WHERE actor_id = ?", p.grant, w.ActorID("impl-1"))
		exec(t, w, "UPDATE actor SET grant_id = ? WHERE id = ?", p.grant, w.ActorID("impl-1"))
		want := map[string]bool{
			"a connection made under a grant without its grant.used": true,
			"a membership made under a grant without its grant.used": true,
			"an agent made under a grant without its grant.used":     true,
		}
		for _, c := range checks {
			if want[c.Name] && c.Run(ctx, w.Store().R) == nil {
				t.Errorf("check %q passes a row marked behind the operations' back", c.Name)
			}
			delete(want, c.Name)
		}
		for name := range want {
			t.Errorf("no check %q", name)
		}
	})
}
