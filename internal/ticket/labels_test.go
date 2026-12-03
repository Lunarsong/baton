package ticket_test

import (
	"net/http"
	"strings"
	"testing"

	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// TestMoveRefusalNamesLabels (BAT-128, R367): ticket.transition's refusal
// names the states by the ticket's own type's labels, and a move to where
// someone moved the ticket a moment ago says so.
func TestMoveRefusalNamesLabels(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Seats for four"})
		move := func(v int64, to string) *apitest.Response {
			return w.lead.Call("ticket.transition", apitest.P{"key": arc}, body{"expected_version": v, "to": to})
		}
		if p := move(1, "building").WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTransitionNotAllowed); p.Detail != arc+" cannot move from Idea to Building." {
			t.Errorf("no edge: %q", p.Detail)
		}
		move(1, "to-shape").WantStatus(t, http.StatusOK)
		// It offers no other state to move to (BAT-153).
		if p := move(2, "to-shape").WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTransitionNotAllowed); p.Detail != "Someone moved "+arc+" to To shape a moment ago, so it is there already." ||
			strings.Contains(p.Fix, "one of the allowed states") {
			t.Errorf("moved a moment ago: %q, fix %q", p.Detail, p.Fix)
		}
		w.Check(t)
	})
}

// TestRefusalsNameStateLabels (BAT-128, R367): every refusal that names a
// state names it by its label: a human-only move, the confirmations only
// a person gives, the fields a move needs, an update or a summary edit
// that would empty a state's required field, and an arc's move beyond an
// agent's arcs access. A move to the state a ticket was created in says
// it is there already, since nobody moved it there.
func TestRefusalsNameStateLabels(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		labels := map[string]string{"backlog": "Backlog", "ready": "Ready", "in-review": "In review", "wont-fix": "Won't fix"}
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
			for i, s := range cfg.Workflow.States {
				cfg.Workflow.States[i].Label = labels[s.Name]
			}
		})
		says := func(r *apitest.Response, status int, code, want string) {
			t.Helper()
			if p := r.WantProblem(t, status, code); !strings.Contains(p.Detail, want) {
				t.Errorf("%s: %q; want it to say %q", code, p.Detail, want)
			}
		}
		move := func(c *apitest.Client, key, to string, b body) *apitest.Response {
			b["to"], b["expected_version"] = to, w.version(key)
			return c.Call("ticket.transition", apitest.P{"key": key}, b)
		}
		impl := w.Agent("impl-1", "box-a", "implementer")
		key := w.create(w.lead, apitest.PA, body{"title": "Seats for four"})
		says(move(w.lead, key, "backlog", body{}), http.StatusUnprocessableEntity, problem.CodeTransitionNotAllowed, key+" is in Backlog already.")
		says(move(impl, key, "wont-fix", body{}), http.StatusForbidden, problem.CodeHumanOnly, "Moving "+key+" to Won't fix ")
		says(move(impl, key, "ready", body{"confirm_wip": true}), http.StatusForbidden, problem.CodeHumanOnly, key+"'s move past Ready's WIP limit")
		says(move(impl, key, "ready", body{"confirm_review": true}), http.StatusForbidden, problem.CodeHumanOnly, key+"'s move to Ready without")
		w.walk(w.lead, key, "ready")
		says(w.lead.Call("summary.update", apitest.P{"key": key}, w.sumBody(key, body{"goal": ""})),
			http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing, key+" is in Ready, which ")

		work := w.create(impl, apitest.PA, nil)
		w.walk(impl, work, "in-progress")
		sum := body{"expected_version": w.summaryVersion(work), "status": "Ready for review."}
		says(w.try(impl, work, "in-review", body{"summary": sum}), http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing,
			"Moving "+work+" to In review needs")
		w.walk(impl, work, "in-review")
		says(w.update(impl, work, body{"expected_version": w.version(work), "fields": body{"head_revision": nil}}),
			http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing, work+" is in In review, which ")

		arc := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Checkout redesign"})
		w.setState(arc, "plan-review")
		edit := w.Agent("coord-1", "box-k", "coordinator", apitest.WithScopes("read", "write", "arcs"))
		says(move(edit, arc, "building", body{}), http.StatusForbidden, problem.CodeArcsPermissionRequired, "Moving "+arc+" to Building")
	})
}
