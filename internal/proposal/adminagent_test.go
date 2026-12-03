package proposal_test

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

// giveAdmin gives agent handle Admin in PA, as a person on the web.
func (w *coordWorld) giveAdmin(by *apitest.Client, handle string) *apitest.Response {
	w.t.Helper()
	var m api.MemberGetOut
	w.lead.Call("member.get", apitest.P{"ws": apitest.PA, "handle": handle}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &m)
	return by.Call("member.update", apitest.P{"ws": apitest.PA, "handle": handle},
		body{"idempotency_key": w.key("admin-" + handle), "expected_version": m.Member.Version, "access": "admin"})
}

// connVersion reads connection id's version as lead.
func (w *coordWorld) connVersion(id string) int64 {
	w.t.Helper()
	var cg api.ConnectionGetOut
	w.lead.Call("connection.get", apitest.P{"id": id}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &cg)
	return cg.Connection.Version
}

// TestAdminAgentIsAdmin (BAT-D48 B, BAT-D53; guards admin_agent_gate and
// admin_agent_acts): an agent a person gives Admin on the web, named no
// coordinator, is a full admin of PA by its session and by its connection
// token: it changes the config, after config.validate's floor warnings,
// and gives another agent Admin, which then does admin work in turn. It
// acts for people whatever the switches say, each act marked
// as_coordinator. It is refused, with the floor gate's own refusal, an
// admin operation in a workspace where it holds no Admin, an Operator
// operation and person.* and agent.*.
func TestAdminAgentIsAdmin(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newCoordWorld(t, engine)
		adm := w.lc
		before := adm.Call("config.get", apitest.P{"ws": apitest.PA}, nil)
		before.WantStatus(t, http.StatusOK)
		cfg, v := w.config(apitest.PA)
		adm.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": v, "config": cfg}).
			WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		w.giveAdmin(w.lead, "lead-coord").WantSuccess(t)

		for i, c := range []*apitest.Client{adm, adm.Connection()} {
			cfg, v := w.config(apitest.PA)
			cfg["coordinators"] = body{"agents": []any{"impl-1", "coord-1"}[:i+1], "powers": body{"cancel_wait": true}}
			var val api.ConfigValidateOut
			c.Call("config.validate", apitest.P{"ws": apitest.PA}, body{"config": cfg}).WantStatus(t, http.StatusOK).JSON(t, &val)
			if len(val.Warnings) == 0 || val.Warnings[0].Code != "floor_lowered" {
				t.Fatalf("credential %d: config.validate warns %+v, want floor_lowered first", i, val.Warnings)
			}
			c.Call("config.change", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("adm-cfg"), "expected_version": v, "config": cfg}).
				WantStatus(t, http.StatusOK)
		}

		w.giveAdmin(adm, "impl-1").WantSuccess(t)
		impl := w.impl
		cfg, v = w.config(apitest.PA)
		delete(cfg, "coordinators")
		impl.Call("config.change", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("impl-cfg"), "expected_version": v, "config": cfg}).
			WantStatus(t, http.StatusOK)

		// Its acts for people, with no coordinator named and close off.
		key := w.proposed(w.coord, apitest.PA, "ticket.transition", map[string]string{"key": w.tk}, wontFix(1))
		adm.Call("ticket.transition", w.params(key), w.approval(key)).WantStatus(t, http.StatusOK)
		if s := w.state(key); s != "approved" {
			t.Fatalf("%s is %s after the Admin agent's approval, want approved", key, s)
		}
		if !w.marked("ticket.transitioned") || !w.marked("proposal.approved") {
			t.Fatalf("the Admin agent's approved move or its approval carries no as_coordinator mark")
		}

		for _, c := range []*apitest.Client{adm, adm.Connection()} {
			cfg, v := w.config(apitest.PB)
			c.Call("config.change", apitest.P{"ws": apitest.PB}, body{"expected_version": v, "config": cfg}).
				WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
			c.Call("member.update", apitest.P{"ws": apitest.PB, "handle": "impl-1"}, body{"expected_version": 1, "access": "admin"}).
				WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
			c.Call("workspace.create", nil, body{"key": "PZ", "name": "Zed", "admin": "lead"}).
				WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
			for _, op := range []string{"person.list", "agent.list"} {
				c.Call(op, nil, nil).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
			}
		}
		if got := w.view(); !slices.ContainsFunc(got, func(s api.SessionCoordinating) bool { return s.Workspace == apitest.PA && s.Admin }) {
			t.Fatalf("session.start's coordinating %+v, want PA with admin true", got)
		}
		w.Check(t)
	})
}
