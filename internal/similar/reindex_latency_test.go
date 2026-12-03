package similar_test

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime/pprof"
	"sync"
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

// indexTimer is similar's Finder, timing each re-index of a ticket's
// derived rows, and each entry's evidence, which re-indexes inside
// similar without the Finder.
type indexTimer struct {
	similar.Finder
	mu      sync.Mutex
	on      bool
	d, evid []time.Duration
}

func (f *indexTimer) took(to *[]time.Duration, start time.Time) {
	d := time.Since(start)
	f.mu.Lock()
	if f.on {
		*to = append(*to, d)
	}
	f.mu.Unlock()
}

func (f *indexTimer) Index(c *core.Cmd, ticketID string) error {
	defer f.took(&f.d, time.Now())
	return f.Finder.Index(c, ticketID)
}

func (f *indexTimer) Evidence(c *core.Cmd, ref *ticket.Ref, source api.SignalSource, ranked *ticket.RelatedRanked) ([]api.RelatedRow, error) {
	defer f.took(&f.evid, time.Now())
	return f.Finder.Evidence(c, ref, source, ranked)
}

// lockTimer times one operation's commands inside the write lock: from the
// lock to just before COMMIT, where every phase and re-index runs, and
// from the lock to COMMIT's return.
type lockTimer struct {
	mu           sync.Mutex
	op           string
	gen          int
	at           time.Time
	pendingGen   int
	phases, held []time.Duration
}

func (l *lockTimer) hooks() *core.Hooks {
	return &core.Hooks{
		AfterLock: func(op string) {
			l.mu.Lock()
			l.gen++
			l.at = time.Now()
			l.mu.Unlock()
		},
		AtCommit: func(op string) {
			l.mu.Lock()
			if op == l.op {
				l.phases = append(l.phases, time.Since(l.at))
				l.pendingGen = l.gen
			}
			l.mu.Unlock()
		},
		BeforeAdvance: func(op string) {
			l.mu.Lock()
			// The lock is released before this hook: another command's lock
			// since leaves the span unknown.
			if op == l.op && l.pendingGen == l.gen {
				l.held = append(l.held, time.Since(l.at))
			}
			l.pendingGen = -1
			l.mu.Unlock()
		},
	}
}

func (l *lockTimer) arm(op string) {
	l.mu.Lock()
	l.op, l.phases, l.held, l.pendingGen = op, nil, nil, -1
	l.mu.Unlock()
}

// TestReindexLatency measures R462's cost at 10,000 tickets (five scale
// fixtures from consecutive seeds): a ticket's profile is built from every
// current entry, so entry.append, review.submit, a summary edit and the
// merge re-index their tickets inside the lock (budget: at most 2 ms more
// there, plan section 8). Each runs 100 times on tickets of its own: a
// plain note, a NOT-READY review, a goal edit, and ticket.mark_duplicate
// of one ticket into another; and 100 notes in a row on one ticket, whose
// profile grows with each. It records, per operation, the time inside the
// lock to just before COMMIT and to COMMIT's return, the re-indexes' own
// time and count, and the whole call. It runs only with BATON_MEASURE=1,
// under little other load; it records and asserts nothing.
func TestReindexLatency(t *testing.T) {
	if os.Getenv("BATON_MEASURE") != "1" {
		t.Skip("set BATON_MEASURE=1 to measure re-indexing's cost")
	}
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		const n, runs = 10000, 100
		lt := &lockTimer{pendingGen: -1}
		x := newWorld(t, engine, apitest.WithHooks(lt.hooks()))
		var tickets []scaleTicket
		for i := 0; len(tickets) < n; i++ {
			tickets = append(tickets, genScale(scaleSeed+uint64(i), min(scaleTickets, n-len(tickets))).Tickets...)
		}
		keys := make([]string, len(tickets))
		for i, tk := range tickets {
			tk.Assignees = nil
			keys[i] = x.file(apitest.PA, tk.filing)
		}
		if _, err := similar.Rebuild(context.Background(), x.w.Store(), false); err != nil {
			t.Fatal(err)
		}
		it := &indexTimer{}
		ticket.UseFinder(it)
		defer ticket.UseFinder(similar.Finder{})
		impl := x.w.Agent("impl-1", "box-a", "implementer")
		// pick gives the i-th ticket of a group: 7919 is prime to 10,000, so
		// the first 600 picks are distinct tickets.
		pick := func(group, i int) string { return keys[((group*runs+i)*7919)%len(keys)] }
		version := func(key string) int64 {
			var g api.TicketGetOut
			x.lead.Call("ticket.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &g)
			return g.Ticket.Version
		}
		measure := func(name, op string, setup func(i int) func() *apitest.Response, want int) {
			lt.arm(op)
			it.mu.Lock()
			it.on, it.d, it.evid = false, nil, nil
			it.mu.Unlock()
			var calls []time.Duration
			// BATON_PROFILE_DIR records the merge group's CPU profile, by
			// engine (its runs and their version reads).
			if dir := os.Getenv("BATON_PROFILE_DIR"); dir != "" && op == "ticket.mark_duplicate" {
				f, err := os.Create(filepath.Join(dir, fmt.Sprintf("reindex-merge-%s.pprof", engine)))
				if err != nil {
					t.Fatal(err)
				}
				if err := pprof.StartCPUProfile(f); err != nil {
					t.Fatal(err)
				}
				defer func() { pprof.StopCPUProfile(); f.Close() }()
			}
			for i := 0; i < runs; i++ {
				call := setup(i)
				it.mu.Lock()
				it.on = true
				it.mu.Unlock()
				start := time.Now()
				r := call()
				calls = append(calls, time.Since(start))
				it.mu.Lock()
				it.on = false
				it.mu.Unlock()
				r.WantStatus(t, want)
			}
			lt.mu.Lock()
			phases, held := lt.phases, lt.held
			lt.op = ""
			lt.mu.Unlock()
			// Before every entry indexed, a plain note re-indexed nothing.
			p := func(ds []time.Duration, n int) time.Duration {
				if len(ds) == 0 {
					return 0
				}
				return pct(ds, n)
			}
			t.Logf("reindex %s n=%d %s: inside the lock to COMMIT p50 %s p95 %s max %s (%d); to COMMIT's return p95 %s (%d); "+
				"re-index p50 %s p95 %s max %s (%d calls); an entry's evidence p50 %s p95 %s (%d calls); whole call p50 %s p95 %s",
				engine, n, name, p(phases, 50), p(phases, 95), p(phases, 100), len(phases), p(held, 95), len(held),
				p(it.d, 50), p(it.d, 95), p(it.d, 100), len(it.d), p(it.evid, 50), p(it.evid, 95), len(it.evid), p(calls, 50), p(calls, 95))
		}
		measure("entry.append (a plain note)", "entry.append", func(i int) func() *apitest.Response {
			key := pick(0, i)
			return func() *apitest.Response {
				return x.lead.Call("entry.append", apitest.P{"key": key}, map[string]any{"idempotency_key": fmt.Sprintf("reindex:note:%d", i),
					"type": "note", "body": fmt.Sprintf("Seen again on order %d after the nightly refund run; the total is a cent out.", 40000+i)})
			}
		}, http.StatusCreated)
		measure("review.submit (NOT-READY)", "review.submit", func(i int) func() *apitest.Response {
			key := pick(1, i)
			return func() *apitest.Response {
				return impl.Call("review.submit", apitest.P{"key": key}, map[string]any{"idempotency_key": fmt.Sprintf("reindex:review:%d", i),
					"verdict": "NOT-READY", "body": "Partial refunds still round the other way from the receipt."})
			}
		}, http.StatusOK)
		measure("summary.update (the goal)", "summary.update", func(i int) func() *apitest.Response {
			key := pick(2, i)
			var s api.SummaryGetOut
			x.lead.Call("summary.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &s)
			return func() *apitest.Response {
				return x.lead.Call("summary.update", apitest.P{"key": key}, map[string]any{"expected_version": s.Summary.Version,
					"goal": fmt.Sprintf("Partial refunds round the way the receipt does (case %d).", i)})
			}
		}, http.StatusOK)
		measure("ticket.mark_duplicate (the merge)", "ticket.mark_duplicate", func(i int) func() *apitest.Response {
			dup, of := pick(3, i), pick(4, i)
			v := version(dup)
			return func() *apitest.Response {
				return x.lead.Call("ticket.mark_duplicate", apitest.P{"key": dup}, map[string]any{"idempotency_key": fmt.Sprintf("reindex:merge:%d", i),
					"expected_version": v, "of": of, "reason": "Same failure as " + of})
			}
		}, http.StatusOK)
		busy := pick(5, 0)
		measure("entry.append (100 notes in a row on one ticket)", "entry.append", func(i int) func() *apitest.Response {
			return func() *apitest.Response {
				return x.lead.Call("entry.append", apitest.P{"key": busy}, map[string]any{"idempotency_key": fmt.Sprintf("reindex:busy:%d", i),
					"type": "note", "body": fmt.Sprintf("Run %d: the refund total drifts by a cent again, now on the gift card path.", i)})
			}
		}, http.StatusCreated)
	})
}
