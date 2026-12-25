package ticket_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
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

// TestWritesNameStateLabels (BAT-75): a create its first state refuses, an
// automatic filing no move leads to, and a write without the claim name
// the state by its label; a state with none is named by its key, as in a
// workspace made before Basic's states had labels.
func TestWritesNameStateLabels(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		work := w.create(w.lead, apitest.PA, nil)
		w.setState(work, "in-progress")
		write := func(want string) {
			t.Helper()
			p := impl.Call("ticket.update", apitest.P{"key": work}, body{"expected_version": w.version(work), "fields": body{"head_revision": "a1b2c3d"}}).
				WantProblem(t, http.StatusConflict, problem.CodeClaimRequired)
			if p.Detail != work+" is "+want+"; writing its fields needs your session's claim on it." {
				t.Errorf("a write without the claim: %q; want %s named %q", p.Detail, work, want)
			}
		}
		write("In progress")
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
			cfg.Workflow.States[0].RequiredFields = []string{"summary.goal"}
			cfg.Workflow.Transitions = slices.DeleteFunc(cfg.Workflow.Transitions, func(e workflow.Transition) bool {
				return e.To == "ready" && slices.Contains(e.From, "backlog")
			})
		})
		if p := impl.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"title": "Seats for six", "idempotency_key": "labels:1"}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing); !strings.HasPrefix(p.Detail, "Creating a ticket in Backlog needs ") {
			t.Errorf("a create with no goal: %q", p.Detail)
		}
		if _, why := w.autoPreview(w.lead, body{}); why != "transition_not_allowed: no move leads from Backlog to Ready" {
			t.Errorf("an automatic filing no move leads to: %q", why)
		}
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
			for i := range cfg.Workflow.States {
				cfg.Workflow.States[i].Label = ""
			}
		})
		write("in-progress")
	})
}

// TestRefStands (BAT-75): where a ticket stands is said by its state's
// label, and by its key where the state has none.
func TestRefStands(t *testing.T) {
	for label, want := range map[string]string{"Won't fix": "PA-1 is Won't fix, a closed state", "": "PA-1 is wont-fix, a closed state"} {
		r := ticket.Ref{Key: "PA-1", State: "wont-fix", Label: label, Category: workflow.CategoryClosed}
		if got := r.Stands(); got != want {
			t.Errorf("label %q: %q; want %q", label, got, want)
		}
	}
}
