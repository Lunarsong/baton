package apitest_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/pickup"
	"baton/internal/store"
	"baton/internal/testenv"
)

// sweptWorld is a real world where pick-up has told the lead of a
// question ana asked impl-1 on a ticket, returning the world and the
// ticket's key.
func sweptWorld(t *testing.T, engine store.Engine) (*apitest.World, string) {
	t.Helper()
	w := apitest.NewReal(t, engine)
	w.Agent("impl-1", "box-a", "implementer")
	ana := w.Human("ana", apitest.Member, apitest.PA)
	w.RunJob(t, pickup.JobName)
	var out api.TicketCreateOut
	w.Lead().Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "seq:ticket", "title": "Receipt total"}).
		WantStatus(t, http.StatusCreated).JSON(t, &out)
	ana.Call("entry.append", apitest.P{"key": out.Ticket.Key}, map[string]any{"idempotency_key": "seq:ask", "type": "question",
		"body": "Which total does the receipt show?", "fields": map[string]any{"addressee": "impl-1"}}).WantStatus(t, http.StatusCreated)
	w.Clock.Idle(31 * time.Minute)
	w.RunJob(t, pickup.JobName)
	var told int
	if err := w.Store().R.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM event WHERE workspace_id = ? AND type = ?",
		w.WS(apitest.PA), pickup.EventTold).Scan(&told); err != nil || told != 1 {
		t.Fatalf("the sweep wrote %d pickup.told (%v), want 1", told, err)
	}
	return w, out.Ticket.Key
}

// TestAuditVerifyAfterPickupSweep: the audit's world, after a pick-up
// sweep has told a person of a question, verifies: the pickup.told names
// the ticket but does not change it, so the ticket's updated_seq stays
// where it was.
func TestAuditVerifyAfterPickupSweep(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w, _ := sweptWorld(t, engine)
		r := auditVerify(t, w)
		for _, c := range r.Checks {
			if c.Err != nil {
				t.Errorf("%s: %v", c.Name, c.Err)
			}
		}
		if !r.OK() {
			t.Fatal("the world after a pick-up sweep does not verify")
		}
	})
}
