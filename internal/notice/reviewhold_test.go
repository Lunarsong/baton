package notice_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestReviewHoldsOneLine (R482, R106's one-notice cap): a session holding
// several tickets in a review state past the wait hears one hold line per
// reply, the oldest hold's, naming how many more of them to release; the
// reply to its own move of a further ticket into review names the oldest
// too, with the count.
func TestReviewHoldsOneLine(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		hold := func(k string) string {
			return "You still hold " + k + " in in-review: release it (baton call claim.release key=" + k + ")."
		}
		var keys []string
		for n := 1; n <= 3; n++ {
			keys = append(keys, newTicket(t, w.World, n))
		}
		k1, k2, k3 := keys[0], keys[1], keys[2]
		for _, k := range []string{k1, k2} {
			w.ready(k)
			w.agent.Call("claim.take", apitest.P{"key": k}, body{"move_to": "in-progress", "expected_version": 2, "ttl_s": 7200}).WantSuccess(t)
			w.toReview(k)
			w.Clock.Advance(2 * time.Minute)
		}
		w.Clock.Advance(time.Hour)
		w.want("two holds past the wait", 4096, []string{hold(k1) + " Then release 1 more ticket you hold in a review state."})
		w.ready(k3)
		w.agent.Call("claim.take", apitest.P{"key": k3}, body{"move_to": "in-progress", "expected_version": 2, "ttl_s": 7200}).WantSuccess(t)
		if got, _ := noticesOf(t, w.toReview(k3)); !slices.Equal(got, []string{hold(k1) + " Then release 2 more tickets you hold in review states."}) {
			t.Fatalf("the reply to its move of %s into in-review: notices %q; want the oldest hold, %s's, and 2 more", k3, got, k1)
		}
	})
}

// TestReviewHoldNotEarly (R482; fake clock): at once, only the reply to
// the holder's own move made under its claim tells it of the hold. A
// person's move of the held ticket on to another review state, and a claim
// another session of the same actor takes on a ticket the first moved
// there, wait for the workspace's wait. A claim whose lease has run out is
// not told at all: claim.release would answer 409 not_holder.
func TestReviewHoldNotEarly(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		second := w.Agent("impl-1", "host-2", "implementer")
		none := func(what string, got []string) {
			t.Helper()
			for _, n := range got {
				if strings.HasPrefix(n, "You still hold ") {
					t.Fatalf("%s: told %q; want no hold notice", what, n)
				}
			}
		}
		k1, k2 := newTicket(t, w.World, 1), newTicket(t, w.World, 2)
		w.take(k1)
		w.toReview(k1)
		w.Lead().Call("ticket.transition", apitest.P{"key": k1}, body{"expected_version": version(t, w.agent, k1), "to": "awaiting-approval"}).
			WantSuccess(t)
		none("after a person's move into awaiting-approval", w.notices(4096))
		w.take(k2)
		w.toReview(k2)
		w.agent.Call("claim.release", apitest.P{"key": k2}, body{}).WantSuccess(t)
		got, _ := noticesOf(t, second.Call("claim.take", apitest.P{"key": k2}, body{}).WantSuccess(t))
		none("the reply to the second session's claim", got)
		// Past the wait, and past k1's 15-minute lease, unrenewed.
		w.Clock.Advance(61 * time.Minute)
		none("k1's lease run out", w.notices(4096))
	})
}
