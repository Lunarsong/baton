package item_test

import (
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestReadyForMeClaimAssigned (R367, R368): an active ticket whose claim
// made impl-1 its assignee stays ready for impl-1 once its hand-off
// releases the claim, as assigned to it, not by its hand-off's role.
func TestReadyForMeClaimAssigned(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.ticket(w.lead, nil)
		w.walk(key, "in-progress")
		w.handoff(w.impl, key, body{"stopped_at": "The migration is written; its test is next.", "release": true}).WantStatus(t, http.StatusCreated)
		var out api.TicketListOut
		w.impl.Call("ticket.list", apitest.P{"ws": apitest.PA, "ready_for": "me"}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
		if len(out.Tickets) != 1 || out.Tickets[0].Key != key || out.Tickets[0].Why != "active, no open wait, assigned to me" {
			t.Fatalf("impl-1's ready_for=me: %+v; want %s alone, active, no open wait, assigned to me", out.Tickets, key)
		}
	})
}
