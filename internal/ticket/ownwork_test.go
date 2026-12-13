package ticket_test

import (
	"net/http"
	"testing"
	"time"

	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// TestCoordinatorOwnWorkTicket (D44 B; the L2 rulings): a coordinator's
// approve or send back of a ticket it worked on since the ticket last
// entered a ready state (it held a claim on it, or moved it into review)
// needs own_work: off, 403 own_work; on, the move commits, marked. A
// move back from review to work does not clear the work; a move back to
// ready does.
func TestCoordinatorOwnWorkTicket(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		coord := w.Agent("lead-coord", "box-k", "coordinator", apitest.WithScopes("read", "write"))
		impl := w.Agent("impl-9", "box-m", "builder", apitest.WithScopes("read", "write"))
		name := func(powers map[string]bool) {
			w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
				cfg.Coordinators = &workflow.Coordinators{Agents: []string{"lead-coord"}, Powers: powers}
			})
		}
		heldFrom := func(state string) string {
			key := w.create(w.lead, apitest.PA, body{"type": "task", "title": "Held by the coordinator"})
			w.setState(key, "ready")
			coord.Call("claim.take", apitest.P{"key": key}, body{}).WantSuccess(t)
			coord.Call("claim.release", apitest.P{"key": key}, body{}).WantSuccess(t)
			w.Clock.Advance(time.Minute)
			w.setState(key, state)
			return key
		}

		// Held, then sent back from review to work by another agent.
		held := heldFrom("in-review")
		w.move(impl, held, "in-progress", nil)
		w.setState(held, "awaiting-approval")
		impl.Call("claim.release", apitest.P{"key": held}, body{}).WantSuccess(t)
		// Moved straight into review, with no claim.
		moved := w.create(coord, apitest.PA, body{"type": "task", "title": "Moved into review"})
		w.move(coord, moved, "ready", nil)
		w.move(coord, moved, "in-review", enter("in-review"))
		w.setState(moved, "awaiting-approval")
		// Held, then back to ready: the work before does not count.
		fresh := heldFrom("in-progress")
		w.move(impl, fresh, "ready", nil)
		w.setState(fresh, "awaiting-approval")
		impl.Call("claim.release", apitest.P{"key": fresh}, body{}).WantSuccess(t)

		// needs.get's may_take (ruling 3) reads the approve as the move
		// judges it: review_moves off, no coordinator's; own_work off, not
		// one it worked on.
		name(map[string]bool{workflow.PowerReviewMoves: false})
		if w.mayApprove("lead-coord", "coordinator", fresh) {
			t.Fatalf("review_moves off: lead-coord may approve %s", fresh)
		}
		w.try(coord, fresh, "approved", nil).WantStatus(t, http.StatusForbidden)
		name(map[string]bool{workflow.PowerOwnWork: false})
		if w.mayApprove("lead-coord", "coordinator", held) || w.mayApprove("lead-coord", "coordinator", moved) || !w.mayApprove("lead-coord", "coordinator", fresh) {
			t.Fatalf("own_work off: lead-coord may approve %s %v, %s %v, %s %v; want only %s", held, w.mayApprove("lead-coord", "coordinator", held),
				moved, w.mayApprove("lead-coord", "coordinator", moved), fresh, w.mayApprove("lead-coord", "coordinator", fresh), fresh)
		}
		w.try(coord, held, "approved", nil).WantProblem(t, http.StatusForbidden, problem.CodeOwnWork)
		w.try(coord, held, "in-review", nil).WantProblem(t, http.StatusForbidden, problem.CodeOwnWork)
		w.try(coord, moved, "approved", nil).WantProblem(t, http.StatusForbidden, problem.CodeOwnWork)
		w.move(coord, fresh, "approved", nil)

		name(nil)
		if !w.mayApprove("lead-coord", "coordinator", held) {
			t.Fatalf("own_work on: lead-coord may not approve %s", held)
		}
		// Approve and send back kept for a role lead-coord holds none of: only under pass_roles.
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
			for i, tr := range cfg.Workflow.Transitions {
				if tr.To == "approved" || tr.To == "in-review" {
					cfg.Workflow.Transitions[i].Guards.AllowedRoles = []string{"reviewer"}
				}
			}
		})
		if w.mayApprove("lead-coord", "coordinator", held) {
			t.Fatalf("an approve kept for reviewers, pass_roles off: lead-coord may approve %s", held)
		}
		w.try(coord, held, "approved", nil).WantStatus(t, http.StatusForbidden)
		name(map[string]bool{workflow.PowerPassRoles: true})
		if !w.mayApprove("lead-coord", "coordinator", held) {
			t.Fatalf("pass_roles on: lead-coord may not approve %s", held)
		}
		w.move(coord, held, "approved", nil)
		if e := w.lastEvent(held); e.Payload["as_coordinator"] != true {
			t.Fatalf("%s's approve with own_work on carries no as_coordinator mark: %v", held, e.Payload)
		}
	})
}
