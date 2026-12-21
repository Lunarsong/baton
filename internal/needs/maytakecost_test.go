package needs_test

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/apitest"
	"baton/internal/core"
	needspkg "baton/internal/needs"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestMayTakeCost measures what may_take costs lead's needs.get at 200
// rows of its own: 100 decisions, 60 proposals of a Won't fix and 40
// approvals, all in PA. It reads them with no coordinator named, then with
// one, two and four, on the default powers, so every row names each. Each
// phase logs p50, p95 and max over 20 reads after 3 warm-ups: mayTake
// alone, in a read transaction as needs.get calls it, the read of the owed
// rows before it, and needs.get whole beside, and the statements a read
// makes, which no other load on the machine changes. It runs only with
// BATON_MEASURE=1; it asserts nothing but the fixture's rows and that each
// names an agent exactly when a coordinator is named.
func TestMayTakeCost(t *testing.T) {
	if os.Getenv("BATON_MEASURE") != "1" {
		t.Skip("set BATON_MEASURE=1 to measure may_take's cost")
	}
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		want := map[string]int{"decision": 100, "proposal": 60, "approval": 40}
		w := newWorld(t, eng)
		s := &soak{world: w, t: t}
		ctx, st := context.Background(), w.Store()
		var coords []any
		for i := range 4 {
			h := fmt.Sprintf("coord-of-day-%d", i+1)
			w.Agent(h, fmt.Sprintf("box-m%d", i+1), "planner", apitest.WithScopes("read", "write", "decide", "propose"))
			coords = append(coords, h)
		}
		start := time.Now()
		for range want["decision"] {
			w.raise(w.impl, apitest.PA, apitest.LeadHandle, nil)
		}
		for i := range want["proposal"] {
			s.propose(w.coord, w.ticket(apitest.PA, fmt.Sprintf("Old coupon banner %02d", i)))
		}
		for i := range want["approval"] {
			w.awaitingApproval(apitest.PA, fmt.Sprintf("Round invoice totals %02d", i))
		}
		testenv.Analyze(t, st)
		t.Logf("may_take cost %s: fixture %v in %s", eng, want, time.Since(start).Round(time.Millisecond))

		lead := &core.Actor{ID: w.ActorID(apitest.LeadHandle), Handle: apitest.LeadHandle, Kind: core.KindHuman, Cred: core.CredWebSession}
		stmts := map[string]int{}
		read := func() needspkg.MayTakeRead {
			var opts *sql.TxOptions
			if eng == store.Postgres {
				opts = &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true}
			}
			tx, err := st.R.BeginTx(ctx, opts)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()
			got, err := needspkg.MayTakeReads(ctx, counted{tx, stmts}, lead, w.Clock.NowMs())
			if err != nil {
				t.Fatal(err)
			}
			return got
		}
		for _, n := range []int{0, 1, 2, 4} {
			w.editConfig(func(c map[string]any) {
				delete(c, "coordinators")
				if n > 0 {
					c["coordinators"] = body{"agents": coords[:n]}
				}
			})
			var took, owed, whole []time.Duration
			clear(stmts)
			for i := range 23 {
				got := read()
				taken := want
				if n == 0 {
					taken = map[string]int{}
				}
				if !maps.Equal(got.Rows, want) || !maps.Equal(got.Taken, taken) {
					t.Fatalf("%d coordinators: rows %v, naming an agent %v; want %v, %v", n, got.Rows, got.Taken, want, taken)
				}
				t0 := time.Now()
				w.lead.Call("needs.get", nil, nil).WantStatus(t, 200)
				d := time.Since(t0)
				if i >= 3 {
					took, owed, whole = append(took, got.Took), append(owed, got.Owed), append(whole, d)
				}
			}
			all := 0
			for _, c := range stmts {
				all += c
			}
			top := slices.SortedFunc(maps.Keys(stmts), func(a, b string) int { return stmts[b] - stmts[a] })
			t.Logf("may_take cost %s, %d coordinators: %d statements with the owed rows' own", eng, n, all/23)
			for _, q := range top[:min(6, len(top))] {
				t.Logf("  %d of %.150s", stmts[q]/23, strings.Join(strings.Fields(q), " "))
			}
			t.Logf("may_take cost %s, %d coordinators: mayTake p50 %s p95 %s max %s; owed rows p50 %s; needs.get p50 %s p95 %s", eng, n,
				nearestRank(took, 50), nearestRank(took, 95), nearestRank(took, 100), nearestRank(owed, 50), nearestRank(whole, 50), nearestRank(whole, 95))
		}
	})
}

// counted is a read transaction that counts its statements, by text.
type counted struct {
	store.Queryer
	n map[string]int
}

func (c counted) QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	c.n[q]++
	return c.Queryer.QueryContext(ctx, q, args...)
}

func (c counted) QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row {
	c.n[q]++
	return c.Queryer.QueryRowContext(ctx, q, args...)
}
