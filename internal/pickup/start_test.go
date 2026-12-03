package pickup_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestNoBacklogFlood: pick-up covers only the items that came after its
// first sweep in a workspace: the questions, assigned tickets and
// decisions from before it never get a record, nobody is told of them,
// and pickup.take refuses the old question; a question asked after it
// gets its record.
func TestNoBacklogFlood(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := unswept(t, engine)
		old := x.ask(x.ana, "impl-1")
		x.ready("impl-1")
		x.raise(nil)
		x.sweepAfter(time.Minute)
		if it := x.inbox(x.impl)[old]; it.Object != "" {
			t.Fatalf("impl-1's inbox lists the old question: %+v", it)
		}
		x.impl.Call("pickup.take", apitest.P{"ws": apitest.PA}, body{"object": old}).WantStatus(t, http.StatusUnprocessableEntity)
		x.sweepAfter(3 * time.Hour)
		var n int
		if err := x.w.Store().R.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM pickup").Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Fatalf("%d pick-up records for items from before the first sweep; want none", n)
		}
		if got := x.bell(x.w.Lead()); len(got) != 0 {
			t.Fatalf("the lead's bell has rows for old items: %v", got)
		}
		id := x.ask(x.ana, "impl-1")
		x.sweepAfter(31 * time.Minute)
		if it := x.inbox(x.w.Lead())[id]; it.State != api.PickupTold {
			t.Fatalf("a question after the first sweep is %+v in the lead's inbox; want told", it)
		}
	})
}
