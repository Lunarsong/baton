package ticket_test

import (
	"net/http"
	"testing"

	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestWaitOnDroppedArcClosed (the coordinator's ruling on ReadRef; guard
// ref_reads_own_workflow): wait.add on a dropped arc is refused
// ticket_closed, Dropped being closed in the arc workflow and unknown to
// the ticket workflow.
func TestWaitOnDroppedArcClosed(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.Human("dev-1", apitest.Member, apitest.PA)
		arc := w.arcIn("dropped", "Checkout redesign")
		w.lead.Call("wait.add", apitest.P{"key": arc}, body{"idempotency_key": "dropped-wait", "kind": "actor", "target": "dev-1"}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTicketClosed)
	})
}
