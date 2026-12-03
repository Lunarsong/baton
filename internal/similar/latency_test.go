package similar_test

import (
	"context"
	"os"
	"slices"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/similar"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestSimilarLatency measures section 8's latency, once the ranker has
// landed: ticket.similar's p95 at 2,000 and 10,000 tickets (budget 50 ms
// at 10,000), the ranking alone, the first-start build and the postings'
// size. It runs only with BATON_MEASURE=1, under little other load; it records
// and asserts nothing. 10,000 tickets are five scale fixtures of 2,000
// from consecutive seeds.
func TestSimilarLatency(t *testing.T) {
	if os.Getenv("BATON_MEASURE") != "1" {
		t.Skip("set BATON_MEASURE=1 to measure the ranker's latency")
	}
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		for _, n := range []int{2000, 10000} {
			x := newWorld(t, engine)
			var tickets []scaleTicket
			for i := 0; len(tickets) < n; i++ {
				tickets = append(tickets, genScale(scaleSeed+uint64(i), min(scaleTickets, n-len(tickets))).Tickets...)
			}
			start := time.Now()
			keys := make([]string, len(tickets))
			for i, tk := range tickets {
				tk.Assignees = nil
				keys[i] = x.file(apitest.PA, tk.filing)
			}
			filed := time.Since(start)
			ctx, st, ws := context.Background(), x.w.Store(), x.w.WS(apitest.PA)
			start = time.Now()
			if _, err := similar.Rebuild(ctx, st, false); err != nil {
				t.Fatal(err)
			}
			rebuilt := time.Since(start)
			first := tickets[0].filing
			start = time.Now()
			x.similar(apitest.PA, map[string]any{"text": first.Title + "\n" + first.Goal, "paths": first.Paths})
			cold := time.Since(start)
			var call, rank []time.Duration
			for i := 0; i < 100; i++ {
				tk := tickets[(i*7919)%len(tickets)].filing
				q := api.SimilarQuery{Text: tk.Title + "\n" + tk.Goal, Paths: tk.Paths, Tests: tk.Tests}
				if i%2 == 1 {
					q = api.SimilarQuery{For: keys[(i*104729)%len(keys)]}
				}
				body := map[string]any{"text": q.Text, "paths": q.Paths, "tests": q.Tests, "for": q.For}
				for k, v := range body {
					if v == "" || v == nil || (k != "text" && k != "for" && len(v.([]string)) == 0) {
						delete(body, k)
					}
				}
				start = time.Now()
				x.similar(apitest.PA, body)
				call = append(call, time.Since(start))
				start = time.Now()
				if _, _, err := similar.Rank(ctx, st.R, ws, q); err != nil {
					t.Fatal(err)
				}
				rank = append(rank, time.Since(start))
			}
			t.Logf("latency %s n=%d: filed in %s; Rebuild %s; cold ticket.similar %s; ticket.similar p50 %s p95 %s max %s; Rank p50 %s p95 %s; postings %d bytes",
				engine, n, filed.Round(time.Millisecond), rebuilt.Round(time.Millisecond), cold.Round(time.Millisecond),
				pct(call, 50), pct(call, 95), pct(call, 100), pct(rank, 50), pct(rank, 95), similar.HeldBytes(st, ws))
		}
	})
}

// pct is the p-th percentile of ds, by nearest rank.
func pct(ds []time.Duration, p int) time.Duration {
	s := slices.Clone(ds)
	slices.Sort(s)
	i := (p*len(s)+99)/100 - 1
	return s[max(0, min(i, len(s)-1))].Round(10 * time.Microsecond)
}
