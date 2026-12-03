package similar_test

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"sync"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/similar"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestRelatedLatency measures section 8's related_open cost at 10,000
// tickets (five scale fixtures from consecutive seeds), its budget 5 ms
// inside the command's lock (R448): 100 commit links, each on a ticket
// with paths, through link.add. It records the ranking before the lock,
// the rescore with similar.related_shown inside it, related_open's whole
// time (the two) and link.add's, and how many rows the replies list. It
// runs only with BATON_MEASURE=1, under little other load; it records and
// asserts nothing.
func TestRelatedLatency(t *testing.T) {
	if os.Getenv("BATON_MEASURE") != "1" {
		t.Skip("set BATON_MEASURE=1 to measure related_open's cost")
	}
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		const n = 10000
		x := newWorld(t, engine)
		var tickets []scaleTicket
		for i := 0; len(tickets) < n; i++ {
			tickets = append(tickets, genScale(scaleSeed+uint64(i), min(scaleTickets, n-len(tickets))).Tickets...)
		}
		var withPaths []string
		for _, tk := range tickets {
			tk.Assignees = nil
			k := x.file(apitest.PA, tk.filing)
			if len(tk.Paths) > 0 {
				withPaths = append(withPaths, k)
			}
		}
		if _, err := similar.Rebuild(context.Background(), x.w.Store(), false); err != nil {
			t.Fatal(err)
		}
		var mu sync.Mutex
		parts := map[string][]time.Duration{}
		defer similar.SetRelatedTook(func(part string, d time.Duration) {
			mu.Lock()
			parts[part] = append(parts[part], d)
			mu.Unlock()
		})()
		impl := x.w.Agent("impl-1", "box-a", "implementer")
		var calls []time.Duration
		listed, empty := 0, 0
		for i := 0; i < 100; i++ {
			key := withPaths[(i*7919)%len(withPaths)]
			start := time.Now()
			var out api.LinkAddOut
			impl.Call("link.add", apitest.P{"key": key}, map[string]any{"idempotency_key": fmt.Sprintf("latency:%d", i), "kind": "external",
				"url": fmt.Sprintf("https://git.example.org/acme/shop/commit/%040x", i+1), "url_kind": "commit"}).
				WantStatus(t, http.StatusCreated).JSON(t, &out)
			calls = append(calls, time.Since(start))
			if out.RelatedOpen == nil {
				empty++
			} else {
				listed += len(out.RelatedOpen.Rows) + out.RelatedOpen.More
			}
		}
		rank, lock := parts[similar.RelatedRanking], parts[similar.RelatedInLock]
		if len(rank) != 100 || len(lock) != 100 {
			t.Fatalf("timed %d rankings and %d rescores; want 100 of each", len(rank), len(lock))
		}
		whole := make([]time.Duration, len(rank))
		for i := range rank {
			whole[i] = rank[i] + lock[i]
		}
		t.Logf("related_open %s n=%d: %d tickets with paths; inside the lock (budget 5 ms) p50 %s p95 %s max %s; the ranking before it p50 %s p95 %s max %s; "+
			"related_open whole p50 %s p95 %s max %s; link.add p50 %s p95 %s; %d rows ranked in all, %d of 100 with none",
			engine, n, len(withPaths), pct(lock, 50), pct(lock, 95), pct(lock, 100), pct(rank, 50), pct(rank, 95), pct(rank, 100),
			pct(whole, 50), pct(whole, 95), pct(whole, 100), pct(calls, 50), pct(calls, 95), listed, empty)
	})
}
