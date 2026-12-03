package claim_test

import (
	"net/http"
	"strconv"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestIdleRules is appendix A4's fake-clock script. Claims on tickets idle
// for 9 hours renew; the one renewed with no progress stops at the idle
// limit and the one renewed with progress at 8 hours with no substantive
// change, each stop recorded on its claim. After the 2-hour stop the same
// agent's re-claim continues the stopped run and is refused until run_gap
// has passed. After the 8-hour stop a sibling session's takeover and a
// re-claim once the lease ran out are refused; impl-2's claim renews; impl-1
// stays refused a day later, until lead edits the summary. Guard cases
// turn off each limit and the run's continuation.
func TestIdleRules(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		quiet, busy := newTicket(t, w, 1), newTicket(t, w, 2)
		w.Clock.Advance(9 * time.Hour)
		a := w.Agent("impl-1", "host-1", "implementer")
		b := w.Agent("impl-2", "host-2", "implementer")
		var q, bz api.ClaimOut
		take(a, quiet, nil).WantSuccess(t).JSON(t, &q)
		take(a, busy, nil).WantSuccess(t).JSON(t, &bz)

		renewOf := func(c *apitest.Client, key string, progress bool) api.ClaimRenewOut {
			b := body{"tickets": []string{key}}
			if progress {
				b["progress"] = body{"note": "Still measuring."}
			}
			return renew(t, c, b)
		}
		wantIdle := func(what string, got api.ClaimRenewOut, idle bool) {
			t.Helper()
			stopped := len(got.Failed) == 1 && got.Failed[0].Code == problem.CodeIdle
			if stopped != idle || (!idle && len(got.Renewed) != 1) {
				t.Fatalf("%s: %+v, want idle %v", what, got, idle)
			}
		}

		// Five-minute renewals: the quiet claim with none, the busy one with
		// progress. The quiet one stops at 2 hours.
		for m := 5; m <= 120; m += 5 {
			w.Clock.Advance(5 * time.Minute)
			wantIdle("the busy claim's renewal at minute "+itoa(m), renewOf(a, busy, true), false)
			wantIdle("the quiet claim's renewal at minute "+itoa(m), renewOf(a, quiet, false), m == 120)
		}
		if s := claimCol[string](t, w, q.Claim, "idle_stop"); s != "no_progress" {
			t.Fatalf("the quiet claim's stop: %q", s)
		}
		wantIdle("a renewal of the stopped quiet claim with progress", renewOf(a, quiet, true), true)

		// Its lease runs out at minute 130; a re-claim continues the stopped
		// run until run_gap has passed since.
		for m := 125; m <= 255; m += 5 {
			w.Clock.Advance(5 * time.Minute)
			wantIdle("the busy claim's renewal at minute "+itoa(m), renewOf(a, busy, true), false)
			switch m {
			case 135:
				take(a, quiet, nil).WantProblem(t, http.StatusConflict, problem.CodeIdle)
			case 255:
				take(a, quiet, nil).WantSuccess(t)
				wantIdle("the quiet ticket's new run", renewOf(a, quiet, false), false)
			}
		}

		// Progress alone keeps the busy claim at most 8 hours.
		for m := 260; m <= 480; m += 5 {
			w.Clock.Advance(5 * time.Minute)
			wantIdle("the busy claim's renewal at minute "+itoa(m), renewOf(a, busy, true), m == 480)
		}
		if s := claimCol[string](t, w, bz.Claim, "idle_stop"); s != "no_change" {
			t.Fatalf("the busy claim's stop: %q", s)
		}
		version := claimCol[int64](t, w, bz.Claim, "version")
		takeover(sibling(t, a), busy, body{"expected_claim_id": bz.Claim, "expected_claim_version": version}).
			WantProblem(t, http.StatusConflict, problem.CodeIdle)
		w.Clock.Advance(11 * time.Minute)
		take(a, busy, nil).WantProblem(t, http.StatusConflict, problem.CodeIdle)
		take(b, busy, nil).WantSuccess(t)
		wantIdle("impl-2's renewal", renewOf(b, busy, false), false)

		// A day later impl-1 is still refused, until someone else changes
		// the ticket.
		w.Clock.Advance(24 * time.Hour)
		a = sibling(t, a)
		take(a, busy, nil).WantProblem(t, http.StatusConflict, problem.CodeIdle)
		var sum api.SummaryGetOut
		lead := w.Lead()
		lead.Call("summary.get", apitest.P{"key": busy}, nil).WantStatus(t, http.StatusOK).JSON(t, &sum)
		lead.Call("summary.update", apitest.P{"key": busy}, body{"expected_version": sum.Summary.Version,
			"goal": "A ticket to claim, measured again."}).WantSuccess(t)
		take(a, busy, nil).WantSuccess(t)
		wantIdle("impl-1's renewal after lead's edit", renewOf(a, busy, false), false)
	})
}

func itoa(n int) string { return strconv.Itoa(n) }
