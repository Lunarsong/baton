package proposal_test

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// TestArcMoveWhoCanAtEdit (BAT-141): an arc move's proposal that needs the
// arcs permission at edit, a plan sent back, names in who_can only people
// at edit, as may_approve does. coord-1 proposes sending two plans back
// while the edge is human-only: the first while it names reviewer, the
// second once it names no role. Once the edge is neither, arcs-1, an
// agent at edit and approve, may make the move itself but not approve a
// proposal: the floor refuses it, and its who_can names qa-2, at edit,
// never qa-1, below it, though both hold reviewer. The arcs reach Plan
// review by a write to the ticket table, so the store's checks, which
// rebuild a ticket from its events, are not run.
func TestArcMoveWhoCanAtEdit(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		sendBack := func(humanOnly bool, roles []string) {
			cfg, v := w.config(apitest.PA)
			wf := workflow.ArcWorkflowSeed()
			for i := range wf.Transitions {
				if wf.Transitions[i].To == "shaping" && slices.Contains(wf.Transitions[i].From, "plan-review") {
					wf.Transitions[i].Guards.HumanOnly, wf.Transitions[i].Guards.AllowedRoles = humanOnly, roles
				}
			}
			cfg["arc_workflow"] = wf
			w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("cfg"), "expected_version": v, "config": cfg}).
				WantStatus(t, http.StatusOK)
		}
		arc := func(name, title string) string {
			var out api.TicketCreateOut
			w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key(name), "type": "arc", "title": title}).
				WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Ticket.Key
		}
		w.HumanWithRoles("qa-1", apitest.Member, []string{"reviewer"}, apitest.PA)
		w.HumanWithRoles("qa-2", apitest.Member, []string{"reviewer"}, apitest.PA)
		a1, a2 := arc("arc1", "Seats for four"), arc("arc2", "Cache the tax table")
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE ticket SET state = 'plan-review' WHERE workspace_id = ? AND type = 'arc'",
			w.WS(apitest.PA)); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE membership SET arcs = 'edit' WHERE workspace_id = ? AND actor_id = ?",
			w.WS(apitest.PA), w.ActorID("qa-2")); err != nil {
			t.Fatal(err)
		}
		sendBack(true, []string{"reviewer"})
		withRoles := w.proposed(w.coord, apitest.PA, "ticket.transition", map[string]string{"key": a1}, body{"to": "shaping", "expected_version": 1, "reason": "The plan leaves out refunds."})
		sendBack(true, nil)
		noRoles := w.proposed(w.coord, apitest.PA, "ticket.transition", map[string]string{"key": a2}, body{"to": "shaping", "expected_version": 1, "reason": "The plan leaves out refunds."})
		sendBack(false, nil)
		arcs := w.Agent("arcs-1", "box-z", "coordinator", apitest.WithScopes("read", "write", "arcs_approve"))
		for _, key := range []string{withRoles, noRoles} {
			p := arcs.Call("ticket.transition", w.params(key), w.approval(key)).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
			if p.WhoCan == nil || !slices.Contains(p.WhoCan.Actors, "qa-2") || slices.Contains(p.WhoCan.Actors, "qa-1") {
				t.Errorf("arcs-1's approval of %s: who_can %+v; want qa-2, at edit, and never qa-1, below it", key, p.WhoCan)
			}
		}
	})
}
