package similar_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime/pprof"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/similar"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// timedFinder is similar's Finder, timing the check's ranking before the
// lock and its re-score under it.
type timedFinder struct {
	similar.Finder
	mu            sync.Mutex
	rank, rescore []time.Duration
}

func (f *timedFinder) took(to *[]time.Duration, start time.Time) {
	d := time.Since(start)
	f.mu.Lock()
	*to = append(*to, d)
	f.mu.Unlock()
}

func (f *timedFinder) Rank(ctx context.Context, q store.Queryer, ws int64, in api.SimilarQuery) ([]api.SimilarRow, int64, error) {
	defer f.took(&f.rank, time.Now())
	return f.Finder.Rank(ctx, q, ws, in)
}

func (f *timedFinder) Rescore(c *core.Cmd, in api.SimilarQuery, rows []api.SimilarRow, asOf int64) ([]api.SimilarRow, error) {
	defer f.took(&f.rescore, time.Now())
	return f.Finder.Rescore(c, in, rows, asOf)
}

// TestFindCheckLatency measures section 8's create rows at 10,000 tickets
// (five scale fixtures from consecutive seeds), through 100 agents'
// ticket.create, each a copy of a filed ticket's title, goal and signals:
// the find check's ranking before the lock (budget 30 ms) and its
// re-score under it (budget 2 ms), at p95. Every other create waits before
// the lock while a person gives the ticket it copies, which the ranking
// lists, a test of its own, so the re-score ranks what changed; the rest
// find nothing written since. The check's two other reads under the lock,
// the named parent's children and the workspace's newest seq, run only
// with a parent named or a strong candidate; they are timed on their own,
// as the check issues them. It runs only with BATON_MEASURE=1, under
// little other load; it records and asserts nothing.
func TestFindCheckLatency(t *testing.T) {
	if os.Getenv("BATON_MEASURE") != "1" {
		t.Skip("set BATON_MEASURE=1 to measure the find check's cost")
	}
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		const n = 10000
		var armed atomic.Bool
		var touch func()
		hooks := &core.Hooks{BeforeLock: func(op string) {
			if op == "ticket.create" && armed.CompareAndSwap(true, false) {
				touch()
			}
		}}
		x := newWorld(t, engine, apitest.WithHooks(hooks))
		var tickets []scaleTicket
		for i := 0; len(tickets) < n; i++ {
			tickets = append(tickets, genScale(scaleSeed+uint64(i), min(scaleTickets, n-len(tickets))).Tickets...)
		}
		keys := make([]string, len(tickets))
		for i, tk := range tickets {
			tk.Assignees = nil
			keys[i] = x.file(apitest.PA, tk.filing)
		}
		ctx, st, ws := context.Background(), x.w.Store(), x.w.WS(apitest.PA)
		if _, err := similar.Rebuild(ctx, st, false); err != nil {
			t.Fatal(err)
		}
		tf := &timedFinder{}
		ticket.UseFinder(tf)
		defer ticket.UseFinder(similar.Finder{})
		impl := x.w.Agent("impl-1", "box-a", "implementer")
		var calls []time.Duration
		statuses := map[int]int{}
		touchFailed := 0
		// BATON_PROFILE_DIR records the creates' CPU profile, by engine.
		if dir := os.Getenv("BATON_PROFILE_DIR"); dir != "" {
			f, err := os.Create(filepath.Join(dir, fmt.Sprintf("findcheck-%s.pprof", engine)))
			if err != nil {
				t.Fatal(err)
			}
			if err := pprof.StartCPUProfile(f); err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			defer pprof.StopCPUProfile()
		}
		for i := 0; i < 100; i++ {
			j := (i * 7919) % len(tickets)
			f := tickets[j].filing
			f.Assignees = nil
			b := f.body()
			b["idempotency_key"] = fmt.Sprintf("latency:%d", i)
			if i%2 == 1 {
				key := keys[j]
				touch = func() {
					var g api.TicketGetOut
					r := x.lead.Call("ticket.get", apitest.P{"key": key}, nil)
					if r.Status != http.StatusOK {
						touchFailed++
						return
					}
					if json.Unmarshal(r.Body, &g) != nil {
						touchFailed++
						return
					}
					tests := append([]string{fmt.Sprintf("TestLatencyTouch%d", i)}, f.Tests...)
					if r := x.lead.Call("ticket.update", apitest.P{"key": key}, map[string]any{"expected_version": g.Ticket.Version,
						"signals": map[string]any{"paths": f.Paths, "tests": tests}}); r.Status != http.StatusOK {
						touchFailed++
					}
				}
				armed.Store(true)
			}
			start := time.Now()
			r := impl.Call("ticket.create", apitest.P{"ws": apitest.PA}, b)
			calls = append(calls, time.Since(start))
			statuses[r.Status]++
		}
		pprof.StopCPUProfile()
		if len(tf.rank) != 100 || len(tf.rescore) != 100 {
			t.Fatalf("timed %d rankings and %d re-scores; want 100 of each", len(tf.rank), len(tf.rescore))
		}
		var still, touched []time.Duration
		for i, d := range tf.rescore {
			if i%2 == 1 {
				touched = append(touched, d)
			} else {
				still = append(still, d)
			}
		}
		// The check's other two reads, as it issues them, on the reader pool.
		var parent, head []time.Duration
		for i := 0; i < 100; i++ {
			id := x.ticketID(keys[(i*104729)%len(keys)])
			start := time.Now()
			rows, err := st.R.QueryContext(ctx, "SELECT number FROM ticket WHERE workspace_id = ? AND parent_id = ?", ws, id)
			if err != nil {
				t.Fatal(err)
			}
			for rows.Next() {
			}
			rows.Close()
			parent = append(parent, time.Since(start))
			var seq int64
			start = time.Now()
			if err := st.R.QueryRowContext(ctx, "SELECT COALESCE(MAX(seq), 0) FROM event WHERE workspace_id = ?", ws).Scan(&seq); err != nil {
				t.Fatal(err)
			}
			head = append(head, time.Since(start))
		}
		t.Logf("find check %s n=%d: before the lock (budget 30 ms) Rank p50 %s p95 %s max %s; under it (budget 2 ms) Rescore, nothing written since, p50 %s p95 %s max %s; "+
			"Rescore, a listed ticket written since, p50 %s p95 %s max %s; parent's children p95 %s; newest seq p95 %s; ticket.create p50 %s p95 %s; statuses %v; touches failed %d",
			engine, n, pct(tf.rank, 50), pct(tf.rank, 95), pct(tf.rank, 100), pct(still, 50), pct(still, 95), pct(still, 100),
			pct(touched, 50), pct(touched, 95), pct(touched, 100), pct(parent, 95), pct(head, 95), pct(calls, 50), pct(calls, 95), statuses, touchFailed)
	})
}
