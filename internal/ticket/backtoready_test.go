package ticket_test

import (
	"net/http"
	"testing"

	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestAgentBackToReady (BAT-247): the Basic seed's in-progress → ready,
// "back to ready", is open to any member and needs nothing, so an agent
// that claimed a ticket lists the move and makes it itself with
// ticket.transition.
func TestAgentBackToReady(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		key := w.create(impl, apitest.PA, nil)
		w.move(impl, key, "ready", nil)
		impl.Call("claim.take", apitest.P{"key": key}, body{"move_to": "in-progress", "expected_version": w.version(key)}).
			WantStatus(t, http.StatusOK)

		listed := false
		for _, n := range w.get(impl, key, nil).NextTransitions {
			if n.To == "ready" {
				listed = n.Label == "back to ready" && !n.HumanOnly && len(n.Needs) == 0
			}
		}
		if !listed {
			t.Errorf("impl-1's next moves lack back to ready, open and needing nothing: %s", jsonOf(t, w.get(impl, key, nil).NextTransitions))
		}
		w.move(impl, key, "ready", nil)
		if st := w.get(impl, key, nil).Ticket.State; st != "ready" {
			t.Errorf("the ticket is in %s, want ready", st)
		}
	})
}
