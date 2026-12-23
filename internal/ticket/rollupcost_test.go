package ticket_test

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"os"
	"slices"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// rollupReads counts the statements an arc's rollup makes.
type rollupReads struct {
	store.Queryer
	n *int
}

func (c rollupReads) QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	*c.n++
	return c.Queryer.QueryContext(ctx, q, args...)
}

func (c rollupReads) QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row {
	*c.n++
	return c.Queryer.QueryRowContext(ctx, q, args...)
}

// blockedArc makes an arc in building with n tickets, each held by a
// decision asked of dev-1 and every second one by one asked of lead too,
// at every urgency in turn.
func (w *world) blockedArc(title string, n int) string {
	w.t.Helper()
	arc := w.arcIn("building", title)
	urgencies := []string{"low", "normal", "high", "normal", "urgent"}
	for i := range n {
		kid := w.child(arc, fmt.Sprintf("%s, part %03d", title, i))
		w.holding(kid, "dev-1", urgencies[i%len(urgencies)], nil)
		if i%2 == 1 {
			w.holding(kid, "lead", urgencies[(i+2)%len(urgencies)], nil)
		}
	}
	return arc
}

// readRollup reads arc's rollup as lead, and says how many statements it
// took and how long.
func (w *world) readRollup(arc string) (*api.ArcRollup, int, time.Duration) {
	w.t.Helper()
	lead := &core.Actor{ID: w.ActorID(apitest.LeadHandle), Handle: apitest.LeadHandle, Kind: core.KindHuman, Cred: core.CredWebSession}
	n, q := 0, w.Store().R
	start := time.Now()
	got, err := ticket.ArcRollup(context.Background(), q, rollupReads{q, &n}, w.WS(apitest.PA), w.Clock.NowMs(), lead, arc)
	took := time.Since(start)
	if err != nil {
		w.t.Fatal(err)
	}
	return got, n, took
}

// TestRollupStatements: an arc's rollup makes as many statements with
// twelve blocked tickets as with two, whoever their decisions ask.
func TestRollupStatements(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.Human("dev-1", apitest.Member, apitest.PA)
		few, many := w.blockedArc("Checkout redesign", 2), w.blockedArc("Refunds redesign", 12)
		_, a, _ := w.readRollup(few)
		got, b, _ := w.readRollup(many)
		if len(got.Blocked)+got.BlockedCount != 12 {
			t.Fatalf("rollup %+v; want 12 blocked", got)
		}
		if a != b {
			t.Errorf("%d statements with 2 blocked tickets, %d with 12; want the same", a, b)
		}
	})
}

// TestRollupCost measures an arc's rollup, and ticket.get of the arc, with
// 6 blocked tickets held by 9 decisions and with 200 held by 300. It runs
// only with BATON_MEASURE=1; it asserts nothing but the fixture. A
// guardtest build with rollup_reader_decision off measures it without the
// reads of what is the reader's.
func TestRollupCost(t *testing.T) {
	if os.Getenv("BATON_MEASURE") != "1" {
		t.Skip("set BATON_MEASURE=1 to measure an arc's rollup at 200 blocked tickets")
	}
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.Human("dev-1", apitest.Member, apitest.PA)
		sizes := []int{6, 200}
		var arcs []string
		for _, n := range sizes {
			arcs = append(arcs, w.blockedArc(fmt.Sprintf("Checkout redesign %d", n), n))
		}
		testenv.Analyze(t, w.Store())
		ms := func(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }
		for j, n := range sizes {
			var alone, whole []float64
			stmts := 0
			for i := range 43 {
				got, made, took := w.readRollup(arcs[j])
				if len(got.Blocked)+got.BlockedCount != n {
					t.Fatalf("rollup %+v; want %d blocked", got, n)
				}
				t0 := time.Now()
				w.lead.Call("ticket.get", apitest.P{"key": arcs[j]}, nil).WantStatus(t, http.StatusOK)
				if i >= 3 {
					alone, whole = append(alone, ms(took)), append(whole, ms(time.Since(t0)))
				}
				stmts = made
			}
			slices.Sort(alone)
			slices.Sort(whole)
			t.Logf("%s: %d blocked tickets, %d decisions: the rollup %d statements; median %.1f ms, least %.1f; ticket.get median %.1f ms, least %.1f",
				engine, n, n+n/2, stmts, alone[len(alone)/2], alone[0], whole[len(whole)/2], whole[0])
		}
	})
}
