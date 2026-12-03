package ratelimit_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"baton/internal/apitest"
	"baton/internal/config"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestRateLimitedRefusal: past its credential's writes a minute, a caller's
// next write is 429 rate_limited with Retry-After, before anything is
// written, and passes once the minute's share has refilled (A13).
func TestRateLimitedRefusal(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine, apitest.WithConfig(func(c *config.Config) { c.RateRequests, c.RateWrites = 1000, 3 }))
		lead := w.Lead()
		create := func(title string) *apitest.Response {
			return lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"title": title,
				"summary": map[string]any{"goal": "The total is right."}})
		}
		for _, title := range []string{"One", "Two", "Three"} {
			create(title).WantStatus(t, http.StatusCreated)
		}
		r := create("Four")
		r.WantProblem(t, http.StatusTooManyRequests, "rate_limited")
		if got := r.Header.Get("Retry-After"); got != "20" {
			t.Errorf("Retry-After %q, want 20 (a minute's share of 3 writes)", got)
		}
		var n int
		if err := w.Store().R.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM ticket WHERE title = 'Four'").Scan(&n); err != nil || n != 0 {
			t.Fatalf("the refused write stored %d tickets (%v)", n, err)
		}
		// The refusal joins the security-event stream (plan section 2;
		// guard rate_record), with who was refused and at what.
		create("Five").WantProblem(t, http.StatusTooManyRequests, "rate_limited")
		w.RunJob(t, "secevent.flush")
		var count int
		var actor, op string
		if err := w.Store().R.QueryRowContext(context.Background(), `SELECT COUNT(*), COALESCE(MAX(actor_id), ''), COALESCE(MAX(operation), ''), COALESCE(SUM(count), 0)
			FROM security_event WHERE code = 'rate_limited'`).Scan(&n, &actor, &op, &count); err != nil {
			t.Fatal(err)
		}
		if n != 1 || actor != w.ActorID(apitest.LeadHandle) || op != "ticket.create" || count != 2 {
			t.Fatalf("security events for the two refusals: %d rows, actor %q, operation %q, count %d; want one row of 2 by %q at ticket.create",
				n, actor, op, count, w.ActorID(apitest.LeadHandle))
		}
		// Reads are still within their allowance.
		lead.Call("notification.list", nil, nil).WantStatus(t, http.StatusOK)
		w.Clock.Advance(20 * time.Second)
		create("Four").WantStatus(t, http.StatusCreated)
	})
}
