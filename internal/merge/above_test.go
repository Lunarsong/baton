package merge_test

import (
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestMergeDropsWaitAbove (BAT-278; guard wait_above): a ticket that waits on
// a project is merged into a ticket of that project, which would then wait
// for ever: the project cannot be finished while the ticket is open. The
// merge ends the wait, as one the other has already, and moves a wait on
// another project; the unmerge opens it again on the ticket it was on.
func TestMergeDropsWaitAbove(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		project := func() string {
			var out api.TicketCreateOut
			w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("project"), "title": apitest.NextTitle(t),
				"type": "arc"}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Ticket.Key
		}
		mine, other := project(), project()
		of, dup := w.ticket(w.impl), w.ticket(w.impl)
		w.link(of, body{"kind": "child-of", "target": mine})
		above, beside := w.waitOn(dup, mine), w.waitOn(dup, other)

		w.merge(w.lead, dup, of).WantStatus(t, http.StatusOK)
		if on, state := w.wait(above); on != dup || state != "cancelled" {
			t.Errorf("the wait on %s's own project is %s on %s; want it cancelled on %s", of, state, on, dup)
		}
		w.where("the merge", map[string]string{beside: of}, nil)

		w.unmerge(w.lead, dup).WantStatus(t, http.StatusOK)
		w.where("the unmerge", map[string]string{above: dup, beside: dup}, nil)
	})
}
