package claim_test

import (
	"net/http"
	"testing"
	"time"

	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestRunAgainEdges (BAT-311): the edges of the rule that an agent's third
// run on end waits. The ticket stands free for run_gap to the millisecond;
// a claim kept from before runs were, with no run of its own, counts as
// one; what the agent recorded in the second run frees the third; two
// agents that take turns each start a new run. Guard: run_twice.
func TestRunAgainEdges(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a, b := w.Agent("impl-1", "host-1", "implementer"), w.Agent("impl-2", "host-2", "implementer")
		// stop renews c's claim with nothing said to the 2-hour stop.
		stop := func(c *apitest.Client, key string) {
			t.Helper()
			for m := 10; m <= 120; m += 10 {
				w.Clock.Advance(10 * time.Minute)
				out := renew(t, c, body{"tickets": []string{key}})
				if stopped := len(out.Failed) == 1 && out.Failed[0].Code == problem.CodeIdle; stopped != (m == 120) {
					t.Fatalf("the renewal at minute %d: %+v", m, out)
				}
			}
		}
		release := func(c *apitest.Client, key string) {
			t.Helper()
			c.Call("claim.release", apitest.P{"key": key}, body{}).WantSuccess(t)
		}

		key := newTicket(t, w, 1)
		take(a, key, nil).WantSuccess(t)
		// As a claim taken before runs were kept is stored.
		if _, err := w.Store().W.ExecContext(t.Context(), "UPDATE claim SET run_started_at = NULL, run_active_at = NULL"); err != nil {
			t.Fatal(err)
		}
		stop(a, key)
		release(a, key)
		w.Clock.Advance(2 * time.Hour)
		take(a, key, nil).WantSuccess(t) // run_gap after the first to the millisecond: it still follows it
		stop(a, key)
		release(a, key)
		w.Clock.Advance(2 * time.Hour)
		take(a, key, nil).WantProblem(t, http.StatusConflict, problem.CodeIdle)
		w.Clock.Advance(time.Millisecond)
		take(a, key, nil).WantSuccess(t)
		stop(a, key)
		release(a, key)
		take(a, key, nil).WantSuccess(t) // the ticket stood free, so this is the second on end, not the fourth

		// A second run on end in which it recorded what it did is not held
		// against it, though it then stopped as the first did.
		a, b = sibling(t, a), sibling(t, b) // a session lives 24 hours
		worked := newTicket(t, w, 3)
		take(a, worked, nil).WantSuccess(t)
		stop(a, worked)
		release(a, worked)
		take(a, worked, nil).WantSuccess(t)
		w.Clock.Advance(time.Millisecond)
		a.Call("entry.append", apitest.P{"key": worked}, body{"idempotency_key": "found", "type": "evidence", "body": "The display is taken until 18:00.",
			"fields": body{"evidence_key": "found"}}).WantSuccess(t)
		stop(a, worked)
		release(a, worked)
		take(a, worked, nil).WantSuccess(t)

		turns := newTicket(t, w, 2)
		for range 3 {
			for _, c := range []*apitest.Client{a, b} {
				take(c, turns, nil).WantSuccess(t)
				stop(c, turns)
				release(c, turns)
			}
		}
		w.Check(t)
	})
}
