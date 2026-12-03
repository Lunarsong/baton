package ticket_test

import (
	"context"
	"net/http"
	"testing"

	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// TestAgentShapesWhereOn (BAT-D32, the owner's answer: "We want to allow
// agents make the moves"; guards agents_shape_switch, agents_shape_level
// and agents_shape_move_only): while the workspace's agents_may_shape is
// off, Shape this (Idea to To shape) is a person's and an agent at edit is
// refused human_only. With it on, an agent whose connection holds the
// arcs permission at edit, or edit and approve, makes the move itself,
// recorded as its own with its session; one at propose only is still
// refused, and every other human-only move of an arc stays a person's.
// A person's token from the CLI is no agent and is still refused.
func TestAgentShapesWhereOn(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		edit := w.Agent("coord-1", "box-k", "coordinator", apitest.WithScopes("read", "write", "arcs"))
		approve := w.Agent("coord-2", "box-l", "coordinator", apitest.WithScopes("read", "write", "arcs_approve"))
		below := w.Agent("coord-3", "box-m", "coordinator", apitest.WithScopes("read", "write", "propose", "arcs_propose"))
		cli := w.humanCLI("dev-1", apitest.PA)
		first := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Checkout redesign"})
		second := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Seats for four"})

		v := w.version(first)
		w.try(edit, first, "to-shape", nil).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		w.wantUnchanged(first, v)

		on := true
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) { cfg.AgentsMayShape = &on })
		w.try(below, first, "to-shape", nil).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		w.try(cli, first, "to-shape", nil).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		w.move(edit, first, "to-shape", nil)
		es := w.events(first)
		last := es[len(es)-1]
		var session string
		if err := w.Store().R.QueryRowContext(context.Background(), "SELECT actor_session_id FROM event WHERE workspace_id = ? AND seq = ?",
			w.WS(apitest.PA), last.Seq).Scan(&session); err != nil {
			t.Fatal(err)
		}
		if last.Type != "ticket.transitioned" || last.Actor["handle"] != edit.Handle || session != edit.SessionID {
			t.Errorf("the move's event: %s by %v in session %q; want ticket.transitioned by %s in %s", last.Type, last.Actor, session, edit.Handle, edit.SessionID)
		}
		if got := w.get(w.lead, first, nil).Ticket; got.State != "to-shape" || got.Changed.By.Handle != edit.Handle {
			t.Errorf("%s: state %s, changed by %+v; want to-shape by %s", first, got.State, got.Changed.By, edit.Handle)
		}
		w.move(approve, second, "to-shape", nil)

		// Every other human-only move of an arc stays a person's.
		third := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Old games"})
		w.try(approve, third, "dropped", body{"reason": "Nobody plays them."}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		w.setState(second, "plan-review")
		w.try(approve, second, "shaping", body{"reason": "Refunds are missing."}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
	})
}
