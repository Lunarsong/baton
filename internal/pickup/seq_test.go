package pickup_test

import (
	"context"
	"testing"
	"time"

	"baton/internal/apitest"
	"baton/internal/pickup"
	"baton/internal/store"
	"baton/internal/testenv"
)

// lastOf is the seq of the workspace's last event of type typ, and the
// ticket's updated_seq.
func (x *world) lastOf(typ string) (event, updated int64) {
	x.t.Helper()
	ctx, q, ws := context.Background(), x.w.Store().R, x.w.WS(apitest.PA)
	if err := q.QueryRowContext(ctx, "SELECT COALESCE(MAX(seq), 0) FROM event WHERE workspace_id = ? AND type = ?", ws, typ).
		Scan(&event); err != nil {
		x.t.Fatal(err)
	}
	if err := q.QueryRowContext(ctx, `SELECT t.updated_seq FROM ticket t JOIN workspace w ON w.id = t.workspace_id
		WHERE t.workspace_id = ? AND w.key || '-' || CAST(t.number AS TEXT) = ?`, ws, x.key).Scan(&updated); err != nil {
		x.t.Fatal(err)
	}
	return event, updated
}

// TestPickupEventsLeaveUpdatedSeq: pickup.told, pickup.taken and
// pickup.passed name the ticket but do not change it, as a claim's events
// do not, so each leaves the ticket's updated_seq where it was, and the
// audit then passes.
func TestPickupEventsLeaveUpdatedSeq(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		x.ask(x.ana, "impl-1")
		_, was := x.lastOf(pickup.EventTold)
		x.sweepAfter(31 * time.Minute)
		if ev, up := x.lastOf(pickup.EventTold); ev <= was || up != was {
			t.Fatalf("after pickup.told at seq %d, the ticket's updated_seq is %d, want %d", ev, up, was)
		}
		x.w.Audit(t)

		// A fresh world, since impl-1's session ended while it waited.
		x = newWorld(t, engine)
		x.w.SetPickup(t, apitest.PA, body{"question_s": 600, "take_max_s": 1200})
		id := x.ask(x.ana, "impl-1")
		_, was = x.lastOf(pickup.EventTaken)
		x.impl.Call("pickup.take", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "seq-take", "object": id, "eta_s": 600}).
			WantSuccess(t)
		if ev, up := x.lastOf(pickup.EventTaken); ev <= was || up != was {
			t.Fatalf("after pickup.taken at seq %d, the ticket's updated_seq is %d, want %d", ev, up, was)
		}
		x.sweepAfter(11 * time.Minute)
		if ev, up := x.lastOf(pickup.EventPassed); ev <= was || up != was {
			t.Fatalf("after pickup.passed at seq %d, the ticket's updated_seq is %d, want %d", ev, up, was)
		}
		x.w.Audit(t)
	})
}
