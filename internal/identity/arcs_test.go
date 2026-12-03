package identity_test

import (
	"net/http"
	"slices"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestArcsPermissionAdminOnly (arcs plan, section 4; guard
// arcs_grant_admin): only an admin of every workspace a connection lists
// gives, changes or removes its arcs level. An operator's reach changes its
// other scopes, and not that.
func TestArcsPermissionAdminOnly(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		ann := w.Human("ann", apitest.Admin, apitest.PB)
		w.Agent("impl-1", "box-a", "implementer", apitest.OnWorkspaces(apitest.PB))
		// lead stays an operator, and is no longer an admin of PB.
		ann.Call("member.update", apitest.P{"ws": apitest.PB, "handle": apitest.LeadHandle},
			body{"expected_version": 1, "access": "member"}).WantStatus(t, http.StatusOK)
		// enrolment.approve: the operator approves a request asking for a
		// level in PB only without the level.
		d := newDevice(94, "box-u")
		ask(t, w, d, askBody(d, "coord-11", true, map[string]string{apitest.PB: "coordinator"}, "read", "write", "arcs"))
		approve(t, lead, d, body{"confirm": append(append([]string(nil), newTicks...), "arcs")}).
			WantProblem(t, http.StatusForbidden, problem.CodeAccessRequired)
		approve(t, lead, d, body{"scopes": []string{"read", "write"}, "confirm": newTicks}).WantStatus(t, http.StatusOK)

		add := func(c *apitest.Client, key string, scopes ...string) *apitest.Response {
			return c.Call("connection.add", apitest.P{"handle": "impl-1"}, body{"idempotency_key": key, "host_label": "box-b",
				"workspaces": []string{apitest.PB}, "scopes": scopes, "confirm": apitest.Powers(scopes), "responsible": "ann"})
		}
		add(lead, "op-arcs", "read", "arcs").WantProblem(t, http.StatusForbidden, problem.CodeAccessRequired)
		var out api.ConnectionAddOut
		add(lead, "op-plain", "read", "write").WantStatus(t, http.StatusCreated).JSON(t, &out)
		version := out.Connection.Version
		update := func(c *apitest.Client, scopes ...string) *apitest.Response {
			return c.Call("connection.update", apitest.P{"handle": "impl-1", "id": out.Connection.ID},
				body{"expected_version": version, "scopes": scopes, "confirm": apitest.Powers(scopes)})
		}
		update(lead, "read", "write", "arcs_approve").WantProblem(t, http.StatusForbidden, problem.CodeAccessRequired)
		var up api.ConnectionUpdateOut
		update(ann, "read", "write", "arcs_approve").WantStatus(t, http.StatusOK).JSON(t, &up)
		version = up.Connection.Version
		update(lead, "read", "write").WantProblem(t, http.StatusForbidden, problem.CodeAccessRequired)
		update(lead, "read", "write", "arcs").WantProblem(t, http.StatusForbidden, problem.CodeAccessRequired)
		update(lead, "read", "arcs_approve").WantStatus(t, http.StatusOK)
	})
}

// TestOperatorLearnsArcsAdmins (R276): an operator outside a workspace,
// refused a connection at an arcs level there, is told whom to ask: each
// refusal's who_can names the workspace's admins, as it does to a member.
// lead, an operator, creates AT for ann, then extends coord-1's connection
// at arcs into AT, and adds one there; each 403 names ann.
func TestOperatorLearnsArcsAdmins(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		w.Human("ann", apitest.Admin, apitest.PA)
		lead.Call("workspace.create", nil, body{"key": "AT", "name": "Atlas", "admin": "ann"}).WantStatus(t, http.StatusCreated)
		a := w.Agent("coord-1", "mac-2", "coordinator", apitest.OnWorkspaces(apitest.PA), apitest.WithScopes("read", "write", "arcs"))
		v, _ := connectionVersion(t, lead, a.ConnectionID)
		named := func(what string, p *problem.Problem) {
			t.Helper()
			if p.WhoCan == nil || !slices.Equal(p.WhoCan.Actors, []string{"ann"}) {
				t.Errorf("%s: who_can %+v, want the actors [ann]", what, p.WhoCan)
			}
		}
		named("connection.add_workspace", addWorkspace(lead, a.ConnectionID, v, "arcs").
			WantProblem(t, http.StatusForbidden, problem.CodeAccessRequired))
		scopes := []string{"read", "arcs"}
		named("connection.add", lead.Call("connection.add", apitest.P{"handle": "coord-1"}, body{"idempotency_key": "op-arcs",
			"host_label": "box-b", "workspaces": []string{"AT"}, "scopes": scopes, "confirm": apitest.Powers(scopes), "responsible": "ann"}).
			WantProblem(t, http.StatusForbidden, problem.CodeAccessRequired))
		w.Check(t)
	})
}

// TestEnrolmentArcsLevels (arcs plan, section 2; AC-G4): a request asks for
// at most one arcs level; its approval needs that level's own tick, as
// decide's does, and gives it.
func TestEnrolmentArcsLevels(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		ws := map[string]string{apitest.PA: "coordinator"}
		two := newDevice(91, "box-y")
		p := w.Anonymous().From(two.addr).Call("enrolment.request", nil, askBody(two, "coord-7", true, ws, "read", "arcs", "arcs_approve")).
			WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		if p.Field != "scopes" {
			t.Errorf("two levels: refused on %q, want scopes", p.Field)
		}
		d := newDevice(90, "box-z")
		ask(t, w, d, askBody(d, "coord-8", true, ws, "read", "write", "arcs_approve"))
		p = approve(t, lead, d, body{"confirm": newTicks}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeConfirmationRequired)
		if needed, _ := p.Extra["needed"].([]any); len(needed) != 1 || needed[0] != "arcs_approve" {
			t.Errorf("needed %v, want [arcs_approve]", p.Extra["needed"])
		}
		approve(t, lead, d, body{"confirm": append(append([]string(nil), newTicks...), "arcs_approve")}).WantStatus(t, http.StatusOK)
		if v := card(t, lead, d.out.Request.ID); v.Granted == nil || !slices.Contains(v.Granted.Scopes, "arcs_approve") {
			t.Errorf("granted %+v", v.Granted)
		}
		// The levels are ordered (R220): approving at a lower level than
		// asked narrows; at a higher one, it widens.
		low := newDevice(92, "box-w")
		ask(t, w, low, askBody(low, "coord-9", true, ws, "read", "write", "arcs_approve"))
		approve(t, lead, low, body{"scopes": []string{"read", "write", "arcs"}, "confirm": append(append([]string(nil), newTicks...), "arcs")}).
			WantStatus(t, http.StatusOK)
		if v := card(t, lead, low.out.Request.ID); v.Granted == nil || !slices.Contains(v.Granted.Scopes, "arcs") || slices.Contains(v.Granted.Scopes, "arcs_approve") {
			t.Errorf("approved lower: granted %+v, want arcs", v.Granted)
		}
		high := newDevice(93, "box-v")
		ask(t, w, high, askBody(high, "coord-10", true, ws, "read", "write", "arcs_propose"))
		p = approve(t, lead, high, body{"scopes": []string{"read", "write", "arcs"}, "confirm": append(append([]string(nil), newTicks...), "arcs")}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotNarrowing)
		if p.Field != "scopes" {
			t.Errorf("approved higher: refused on %q, want scopes", p.Field)
		}
	})
}

// TestProposalApprovalArcsAdmin (arcs plan, section 4; R279's A-F3):
// approving a proposal that gives an arcs level runs arcsAdmin against the
// approver. coord-1, at propose, proposes its own connection at arcs in PB;
// lead, an operator who is not PB's admin, is refused; ann, PB's admin,
// approves it.
func TestProposalApprovalArcsAdmin(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		ann := w.Human("ann", apitest.Admin, apitest.PB)
		coord := w.Agent("coord-1", "box-a", "coordinator", apitest.OnWorkspaces(apitest.PB), apitest.WithScopes("read", "write", "propose"))
		ann.Call("member.update", apitest.P{"ws": apitest.PB, "handle": apitest.LeadHandle},
			body{"expected_version": 1, "access": "member"}).WantStatus(t, http.StatusOK)
		proposed := body{"host_label": "box-q", "workspaces": []string{apitest.PB}, "scopes": []string{"read", "arcs"},
			"address_binding": "subnet", "responsible": "ann", "expires_in_days": 30}
		var out api.ProposalCreateOut
		coord.Call("proposal.create", apitest.P{"ws": apitest.PB}, body{"idempotency_key": "PB:propose:arcs", "operation": "connection.add",
			"params": body{"handle": "coord-1"}, "body": proposed, "reason": "coord-1 changes the focus."}).
			WantStatus(t, http.StatusCreated).JSON(t, &out)
		approve := func(c *apitest.Client, key string) *apitest.Response {
			b := body{"idempotency_key": key, "confirm": []string{"arcs"}, "proposal": out.Proposal.Key}
			for k, v := range proposed {
				b[k] = v
			}
			return c.Call("connection.add", apitest.P{"handle": "coord-1"}, b)
		}
		approve(lead, "lead-approve").WantProblem(t, http.StatusForbidden, problem.CodeAccessRequired)
		approve(ann, "ann-approve").WantStatus(t, http.StatusCreated)
	})
}

// TestArcsAdminOfEveryWorkspace (arcs plan, section 4; R279's A-F3; guard
// arcs_grant_admin): arcsAdmin needs an admin of every workspace the
// connection lists. lead, an operator and PA's admin but not PB's, adds a
// connection at arcs on PA and PB, and is refused.
func TestArcsAdminOfEveryWorkspace(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		ann := w.Human("ann", apitest.Admin, apitest.PB)
		w.Agent("impl-1", "box-a", "implementer", apitest.OnWorkspaces(apitest.PA, apitest.PB))
		ann.Call("member.update", apitest.P{"ws": apitest.PB, "handle": apitest.LeadHandle},
			body{"expected_version": 1, "access": "member"}).WantStatus(t, http.StatusOK)
		lead.Call("connection.add", apitest.P{"handle": "impl-1"}, body{"idempotency_key": "two", "host_label": "box-b",
			"workspaces": []string{apitest.PA, apitest.PB}, "scopes": []string{"read", "arcs"}, "confirm": []string{"arcs"}, "responsible": apitest.LeadHandle}).
			WantProblem(t, http.StatusForbidden, problem.CodeAccessRequired)
	})
}
