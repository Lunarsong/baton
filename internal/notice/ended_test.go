package notice_test

import (
	"testing"
	"time"

	"baton/internal/apitest"
	"baton/internal/claim"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestNoticeClaimExpired (A4, S3; guard notice_claim_lost): a session whose
// lease ran out while it was away is told once, on its next reply, that its
// claim expired, at the lease's end, and that the Basic seed's move back
// to ready took its ticket there.
func TestNoticeClaimExpired(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		k := newTicket(t, w.World, 1)
		w.ready(k)
		w.agent.Call("claim.take", apitest.P{"key": k}, body{"ttl_s": 60, "move_to": "in-progress", "expected_version": 2}).WantSuccess(t)
		w.want("holding the claim", 200, nil)

		w.Clock.Advance(61 * time.Second)
		w.RunJob(t, claim.JobReap)
		w.want("after the reaper", 200, []string{k + ": quiet since 9 Oct 09:01 UTC, goes back to ready at 9 Oct 13:01. Take it: baton call claim.take key=" + k})
		w.want("read again", 200, []string{k + ": quiet since 9 Oct 09:01 UTC, goes back to ready at 9 Oct 13:01. Take it: baton call claim.take key=" + k})
	})
}

// TestNoticeSuperseded (ruling 9; guard notice_superseded): a session is
// told that a decision about a ticket it holds was superseded, naming the
// decision that superseded it; the superseding decision's answer is told
// as any answer about a held ticket is.
func TestNoticeSuperseded(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		k := newTicket(t, w.World, 1)
		w.take(k)
		lead := w.Lead()
		raise := func(n string, extra body) string {
			t.Helper()
			fields := body{"about": []string{k}}
			for f, v := range extra {
				fields[f] = v
			}
			var raised struct{ Decision struct{ Key string } }
			w.coord.Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "notice-superseded-" + n, "kind": "technical",
				"question": "Which rounding applies to the receipt total?", "addressee": "role:owner",
				"options": []any{body{"key": "A", "label": "Half up", "explanation": "Round half up.", "trade_off": "Matches the till"},
					body{"key": "B", "label": "Half even", "explanation": "Round half to even.", "trade_off": "Matches the bank"}},
				"recommendation": body{"option": "A", "reason": "Matches the till."}, "fields": fields}).
				WantSuccess(t).JSON(t, &raised)
			return raised.Decision.Key
		}
		answer := func(key string) {
			t.Helper()
			lead.Call("decision.answer", apitest.P{"key": key}, body{"expected_version": 1, "kind": "option", "option": "A"}).WantSuccess(t)
		}
		d1 := raise("1", nil)
		answer(d1)
		w.want("after the first answer", 200, []string{d1 + " about " + k + " was answered: read it."})

		d2 := raise("2", body{"supersedes": d1})
		answer(d2)
		// Both are told in the order of their events: the answer, then
		// the supersession it caused.
		w.want("after the superseding answer", 200, []string{d2 + " about " + k + " was answered: read it.",
			d1 + " on " + k + " was superseded by " + d2 + ": read it."})
		w.want("read again", 200, nil)
	})
}
