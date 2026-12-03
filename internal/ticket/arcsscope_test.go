package ticket_test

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

// TestConnectionArcsLevels (arcs plan, section 2 and ruling 6): a
// connection holds at most one of the arcs permission's three levels, each
// a power its confirm lists (R95(a)); connection.update changes it, and
// session.get shows it on the agent's own session.
func TestConnectionArcsLevels(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.Agent("impl-1", "host-1", "implementer")
		with := func(b body, confirm []string) body {
			if confirm != nil {
				b["confirm"] = confirm
			}
			return b
		}
		add := func(key string, scopes, confirm []string) *apitest.Response {
			return w.lead.Call("connection.add", apitest.P{"handle": "impl-1"}, with(body{"idempotency_key": key, "host_label": "box-a",
				"workspaces": []string{apitest.PA}, "scopes": scopes, "responsible": "lead"}, confirm))
		}
		for _, level := range []string{"arcs_propose", "arcs", "arcs_approve"} {
			add("bare-"+level, []string{"read", "write", level}, nil).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeConfirmationRequired)
			add("arcs-"+level, []string{"read", "write", level}, []string{level}).WantStatus(t, http.StatusCreated)
		}
		p := add("two", []string{"read", "arcs", "arcs_approve"}, []string{"arcs", "arcs_approve"}).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		if p.Field != "scopes" {
			t.Errorf("two levels: refused on %q, want scopes", p.Field)
		}

		var out api.ConnectionAddOut
		add("none", []string{"read", "write"}, nil).WantStatus(t, http.StatusCreated).JSON(t, &out)
		update := func(scopes, confirm []string) *apitest.Response {
			return w.lead.Call("connection.update", apitest.P{"handle": "impl-1", "id": out.Connection.ID},
				with(body{"expected_version": out.Connection.Version, "scopes": scopes}, confirm))
		}
		p = update([]string{"read", "write", "arcs_propose", "arcs"}, []string{"arcs_propose", "arcs"}).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		if p.Field != "scopes" {
			t.Errorf("update to two levels: refused on %q, want scopes", p.Field)
		}
		update([]string{"read", "write", "arcs_approve"}, nil).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeConfirmationRequired)
		update([]string{"read", "write", "arcs_approve"}, []string{"arcs_approve"}).WantStatus(t, http.StatusOK)

		coord := w.Agent("coord-1", "box-k", "coordinator", apitest.WithScopes("read", "write", "arcs_approve"))
		var s api.SessionGetOut
		coord.Call("session.get", apitest.P{"id": coord.SessionID}, nil).WantStatus(t, http.StatusOK).JSON(t, &s)
		if !slices.Contains(s.Session.Scopes, "arcs_approve") {
			t.Errorf("session.get's scopes: %v, want arcs_approve among them", s.Session.Scopes)
		}
	})
}
