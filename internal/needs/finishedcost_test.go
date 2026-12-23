package needs_test

import (
	"context"
	"fmt"
	"testing"

	"baton/internal/apitest"
	"baton/internal/core"
	needspkg "baton/internal/needs"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestFinishedReadCost: one more act of a coordinator costs Finished three
// statements, the act's ticket key, its workspace and the ticket, and
// judging whether its reader may undo it costs none: it reads the reader's
// membership once a workspace.
func TestFinishedReadCost(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		lc := w.Agent("lead-coord", "box-c", "planner", apitest.WithScopes("read", "write"))
		w.SetConfig(apitest.PA, func(c map[string]any) { c["coordinators"] = body{"agents": []any{"lead-coord"}} })
		lead := &core.Actor{ID: w.ActorID(apitest.LeadHandle), Handle: apitest.LeadHandle, Kind: core.KindHuman, Cred: core.CredWebSession}
		acts := 0
		cost := func(n int) int {
			t.Helper()
			for ; acts < n; acts++ {
				w.move(lc, w.ticket(apitest.PA, fmt.Sprintf("Export fails on day %d", acts)), "wont-fix", body{"fields": body{"wont_fix_reason": "Out of scope."}})
			}
			q := &countingQ{q: w.Store().R}
			rows, err := needspkg.FinishedReads(context.Background(), q, lead, w.Clock.NowMs())
			if err != nil {
				t.Fatal(err)
			}
			if len(rows) != n || rows[0].Undo != "reopen" {
				t.Fatalf("%d acts gave %d rows, the first %+v", n, len(rows), rows[0])
			}
			return q.n
		}
		one, twenty := cost(1), cost(20)
		if more := twenty - one; more != 19*3 {
			t.Errorf("Finished reads %d statements for one act and %d for twenty, %d more; want 3 an act more", one, twenty, more)
		}
	})
}
