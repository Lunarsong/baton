package claim_test

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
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
// change, each stop recorded on its claim. A sibling session's takeover of
// a stopped claim that lives is refused. Once the lease ran out the same
// agent's re-claim starts a new run (BAT-311); when that one stops too with
// nothing changed, its next is refused until run_gap has passed since, or
// lead edits the summary, while impl-2's claim renews. Guard cases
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

		// Its lease runs out at minute 130; a re-claim starts a new run, which
		// stops at 255 and runs out at 265. A third is refused until run_gap
		// has passed since.
		for m := 125; m <= 390; m += 5 {
			w.Clock.Advance(5 * time.Minute)
			wantIdle("the busy claim's renewal at minute "+itoa(m), renewOf(a, busy, true), false)
			switch {
			case m == 135:
				take(a, quiet, nil).WantSuccess(t)
			case m > 135 && m <= 255:
				wantIdle("the quiet ticket's second run at minute "+itoa(m), renewOf(a, quiet, false), m == 255)
			case m == 270, m == 380:
				take(a, quiet, nil).WantProblem(t, http.StatusConflict, problem.CodeIdle)
			case m == 390:
				take(a, quiet, nil).WantSuccess(t)
				wantIdle("the quiet ticket's third run", renewOf(a, quiet, false), false)
			}
		}

		// Progress alone keeps the busy claim at most 8 hours.
		for m := 395; m <= 480; m += 5 {
			w.Clock.Advance(5 * time.Minute)
			wantIdle("the busy claim's renewal at minute "+itoa(m), renewOf(a, busy, true), m == 480)
		}
		if s := claimCol[string](t, w, bz.Claim, "idle_stop"); s != "no_change" {
			t.Fatalf("the busy claim's stop: %q", s)
		}
		version := claimCol[int64](t, w, bz.Claim, "version")
		takeover(sibling(t, a), busy, body{"expected_claim_id": bz.Claim, "expected_claim_version": version}).
			WantProblem(t, http.StatusConflict, problem.CodeIdle)
		// Another 8 hours after its lease ran out, and no more: until lead
		// changes the ticket, which impl-2 may claim meanwhile.
		w.Clock.Advance(11 * time.Minute)
		take(a, busy, nil).WantSuccess(t)
		for m := 5; m <= 480; m += 5 {
			w.Clock.Advance(5 * time.Minute)
			wantIdle("the busy ticket's second run at minute "+itoa(m), renewOf(a, busy, true), m == 480)
		}
		w.Clock.Advance(11 * time.Minute)
		take(a, busy, nil).WantProblem(t, http.StatusConflict, problem.CodeIdle)
		var sum api.SummaryGetOut
		lead := w.Lead()
		lead.Call("summary.get", apitest.P{"key": busy}, nil).WantStatus(t, http.StatusOK).JSON(t, &sum)
		lead.Call("summary.update", apitest.P{"key": busy}, body{"expected_version": sum.Summary.Version,
			"goal": "A ticket to claim, measured again."}).WantSuccess(t)
		take(b, busy, nil).WantSuccess(t)
		wantIdle("impl-2's renewal", renewOf(b, busy, false), false)
		b.Call("claim.release", apitest.P{"key": busy}, body{}).WantSuccess(t)
		take(a, busy, nil).WantSuccess(t)
		wantIdle("impl-1's renewal after lead's edit", renewOf(a, busy, false), false)
	})
}

// TestRunAgain (BAT-311): an agent whose claim stopped at the 8-hour limit
// claims the ticket again at once when it has let go of it: handed off,
// each time however often; released with no word, its lease run out, or its
// session ended, once. A second such run with nothing changed on the ticket
// is refused for run_gap, in which another agent may claim it, and the 409
// says until when, and the entry of its own that ends the wait at once.
// Guards: run_again, run_twice.
func TestRunAgain(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		// stop renews c's claim on key with progress to the 8-hour stop.
		stop := func(c *apitest.Client, key string) {
			t.Helper()
			for m := 10; m <= 480; m += 10 {
				w.Clock.Advance(10 * time.Minute)
				out := renew(t, c, body{"tickets": []string{key}, "progress": body{"note": "Waiting for the display."}})
				if stopped := len(out.Failed) == 1 && out.Failed[0].Code == problem.CodeIdle; stopped != (m == 480) {
					t.Fatalf("the renewal at minute %d: %+v", m, out)
				}
			}
		}
		n := 0
		held := func(c *apitest.Client, active bool) string {
			t.Helper()
			n++
			key := newTicket(t, w, n)
			if !active {
				take(c, key, nil).WantSuccess(t)
				return key
			}
			move(t, lead, key, 1, "ready")
			take(c, key, body{"move_to": "in-progress", "expected_version": 2}).WantSuccess(t)
			return key
		}

		handed := w.Agent("impl-1", "host-1", "implementer")
		key := held(handed, true)
		for range 2 { // a session lives 24 hours
			stop(handed, key)
			handed.Call("handoff.write", apitest.P{"key": key}, body{"idempotency_key": key + ":" + itoa(int(w.Clock.NowMs())), "stopped_at": "Waiting for the display.",
				"next": []string{"Take the pictures"}, "release": true}).WantSuccess(t)
			take(handed, key, nil).WantSuccess(t)
		}

		released := w.Agent("impl-2", "host-2", "implementer")
		key = held(released, false)
		release := func() {
			t.Helper()
			released.Call("claim.release", apitest.P{"key": key}, body{}).WantSuccess(t)
		}
		stop(released, key)
		release()
		take(released, key, nil).WantSuccess(t)
		stop(released, key)
		release()
		p := take(released, key, nil).WantProblem(t, http.StatusConflict, problem.CodeIdle)
		until := time.UnixMilli(w.Clock.NowMs()).Add(2*time.Hour+59999*time.Millisecond).UTC().Format("15:04") + " UTC"
		_, command, _ := strings.Cut(p.Fix, "baton call entry.append key="+key+" --body '")
		var add body
		if err := json.Unmarshal([]byte(strings.TrimSuffix(command, "'")), &add); err != nil || !strings.Contains(p.Detail, "until "+until) {
			t.Fatalf("the refusal says %q, fix %q (%v); want until %s, and the entry to add", p.Detail, p.Fix, err, until)
		}
		add["body"] = "The display is taken until 18:00."
		released.Call("entry.append", apitest.P{"key": key}, add).WantSuccess(t)
		take(released, key, nil).WantSuccess(t)
		release()

		// A loop that renews, lets the lease run out and claims again, though
		// Baton tells it to take the quiet ticket back.
		loop, other := w.Agent("impl-3", "host-3", "implementer"), w.Agent("impl-4", "host-4", "implementer")
		key = held(loop, true)
		stop(loop, key)
		w.Clock.Advance(16 * time.Minute)
		take(loop, key, nil).WantSuccess(t)
		stop(loop, key)
		w.Clock.Advance(16 * time.Minute)
		take(loop, key, nil).WantProblem(t, http.StatusConflict, problem.CodeIdle)
		take(other, key, nil).WantSuccess(t)

		ended := w.Agent("impl-5", "host-5", "implementer")
		key = held(ended, true)
		stop(ended, key)
		next := sibling(t, ended)
		ended.Call("session.end", apitest.P{"id": ended.SessionID}, body{"abandon": true}).WantSuccess(t)
		take(next, key, nil).WantSuccess(t)
		w.Check(t)
	})
}

func itoa(n int) string { return strconv.Itoa(n) }
