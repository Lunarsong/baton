package notice_test

import (
	"testing"
	"time"

	"baton/internal/apitest"
	"baton/internal/claim"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestNoticeClaimExpired (A4, S3): a session whose lease ran out while it was
// away is told on its next replies that its ticket is quiet, by the lapse
// itself or by the line of its lost tickets (TestLostTold), and never twice
// in one reply. One whose ticket waits on a person has not lost it: it is
// told once, by the lapse alone (guard notice_claim_lost).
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

		k2 := newTicket(t, w.World, 2)
		w.ready(k2)
		w.agent.Call("claim.take", apitest.P{"key": k2}, body{"ttl_s": 60, "move_to": "in-progress", "expected_version": 2}).WantSuccess(t)
		var q struct{ Entry struct{ ID string } }
		w.agent.Call("entry.append", apitest.P{"key": k2}, body{"idempotency_key": "notice-ask", "type": "question", "body": "Which total is right?",
			"fields": body{"addressee": apitest.LeadHandle}}).WantSuccess(t).JSON(t, &q)
		w.agent.Call("wait.add", apitest.P{"key": k2}, body{"idempotency_key": "notice-ask-wait", "kind": "question", "target": q.Entry.ID}).WantSuccess(t)
		w.Clock.Advance(61 * time.Second)
		w.RunJob(t, claim.JobReap)
		quiet := k + ": quiet since 9 Oct 09:01 UTC, goes back to ready at 9 Oct 13:01. Take it: baton call claim.take key=" + k
		w.want("waiting on lead", 400, []string{k2 + ": your claim lapsed at " + w.at("claim.expired") + " with no renewal: claim it again if you are still on it, or leave it.", quiet})
		w.want("read again, waiting on lead", 400, []string{quiet})
	})
}

// TestNoticeClaimReturned (BAT-239): an agent whose quiet ticket went back
// to ready is told how to take it back, and of one that another agent took
// since, who holds it. Of one that was closed since it is told once that it
// went back, and when.
func TestNoticeClaimReturned(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		k, taken, closed := newTicket(t, w.World, 1), newTicket(t, w.World, 2), newTicket(t, w.World, 3)
		for _, x := range []string{k, taken, closed} {
			w.ready(x)
			w.agent.Call("claim.take", apitest.P{"key": x}, body{"ttl_s": 60, "move_to": "in-progress", "expected_version": 2}).WantSuccess(t)
		}
		w.Clock.Advance(61 * time.Second)
		w.RunJob(t, claim.JobReap)
		w.Clock.Advance(4 * time.Hour)
		w.RunJob(t, claim.JobReap)
		w.coord.Call("claim.take", apitest.P{"key": taken}, body{}).WantSuccess(t)
		back := k + ": you lost it: back in ready, quiet since 9 Oct 09:01 UTC. Take it: baton call claim.take key=" + k + ` --body '{"expected_version":5,"move_to":"in-progress"}'`
		held := taken + ": you lost it, and coord-1 holds it since 9 Oct 13:01 UTC: nothing to take"
		went := closed + " went back to ready at " + w.at("claim.returned") + ": read its snapshot."
		w.Lead().Call("ticket.transition", apitest.P{"key": closed}, body{"expected_version": 5, "to": "wont-fix", "fields": body{"wont_fix_reason": "Covered by another."}}).WantSuccess(t)
		w.want("after their hours", 600, []string{back, held, went})
		w.want("read again", 600, []string{back})
	})
}

// TestNoticeClaimReturnedWhen: the line of a ticket that went back stands
// where its return does among the others, not where its lapse did.
func TestNoticeClaimReturnedWhen(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		k, later := newTicket(t, w.World, 1), newTicket(t, w.World, 2)
		for x, ttl := range map[string]int{k: 60, later: 120} {
			w.ready(x)
			w.agent.Call("claim.take", apitest.P{"key": x}, body{"ttl_s": ttl, "move_to": "in-progress", "expected_version": 2}).WantSuccess(t)
		}
		w.Clock.Advance(61 * time.Second)
		w.RunJob(t, claim.JobReap)
		w.Clock.Advance(60 * time.Second)
		w.RunJob(t, claim.JobReap)
		w.coord.Call("claim.take", apitest.P{"key": later}, body{}).WantSuccess(t)
		w.Clock.Advance(4 * time.Hour)
		w.RunJob(t, claim.JobReap)
		w.want("one went back after the other lapsed", 600, []string{
			later + ": your claim lapsed at 09:02 with no renewal: claim it again if you are still on it, or leave it.",
			k + ": you lost it: back in ready, quiet since 9 Oct 09:01 UTC. Take it: baton call claim.take key=" + k + ` --body '{"expected_version":5,"move_to":"in-progress"}'`})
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
