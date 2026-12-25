package notice_test

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestOneBehindNoticePerResponse (R106, R217's B3-G20; guard
// behind_notice): a session holding two tickets marked Not moved is told
// of one, the one longest behind, on every reply while it stays behind,
// read through the hook app sets; once that one is released, the other.
func TestOneBehindNoticePerResponse(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		k1, k2 := newTicket(t, w.World, 1), newTicket(t, w.World, 2)
		// Each held in backlog, outside an active state: claimed_unmoved.
		var h1 api.ClaimOut
		w.agent.Call("claim.take", apitest.P{"key": k1}, body{}).WantSuccess(t).JSON(t, &h1)
		w.Clock.Advance(2 * time.Minute)
		w.agent.Call("claim.take", apitest.P{"key": k2}, body{}).WantSuccess(t)
		first := k1 + ": not moved since you worked on it in backlog: move it, or release it."
		w.want("holding two tickets not moved", 200, []string{first})
		w.want("the next read", 200, []string{first})
		r := w.agent.Call("ticket.get", apitest.P{"key": k2}, nil).WantStatus(t, http.StatusOK)
		if got, _ := noticesOf(t, r); len(got) != 1 || got[0] != first {
			t.Fatalf("a reply to the session token: notices %q; want [%q]", got, first)
		}
		w.agent.Call("claim.release", apitest.P{"key": k1}, body{}).WantSuccess(t)
		w.want("after releasing "+k1, 200, []string{k2 + ": not moved since you worked on it in backlog: move it, or release it."})
	})
}

// TestNoticeItemsChanged (O11 F6, R217's B3-G20; guard
// notice_items_changed): a holder is told, once, that someone else changed
// the items or the summary of a ticket it holds; its own change tells it
// nothing.
func TestNoticeItemsChanged(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		lead := w.Lead()
		k := newTicket(t, w.World, 1)
		lead.Call("ticket.transition", apitest.P{"key": k}, body{"expected_version": 1, "to": "ready"}).WantSuccess(t)
		w.agent.Call("claim.take", apitest.P{"key": k}, body{"move_to": "in-progress", "expected_version": 2}).WantSuccess(t)
		w.want("holding it in progress", 200, nil)

		w.agent.Call("item.add", apitest.P{"key": k}, body{"idempotency_key": "own-item", "text": "Check the receipt total"}).WantSuccess(t)
		w.want("after its own item", 200, nil)

		lead.Call("item.add", apitest.P{"key": k}, body{"text": "Check the refund path"}).WantSuccess(t)
		lead.Call("item.add", apitest.P{"key": k}, body{"text": "Check the gift card path"}).WantSuccess(t)
		w.want("after two items another added", 200, []string{k + ": its items or summary changed at " + w.at("item.added") + " by lead: read its snapshot."})
		w.want("once told", 200, nil)

		var sum api.SummaryGetOut
		lead.Call("summary.get", apitest.P{"key": k}, nil).WantStatus(t, http.StatusOK).JSON(t, &sum)
		lead.Call("summary.update", apitest.P{"key": k}, body{"expected_version": sum.Summary.Version, "goal": "A ticket to claim, with refunds."}).
			WantSuccess(t)
		w.want("after a summary edit", 200, []string{k + ": its items or summary changed at " + w.at("summary.updated") + " by lead: read its snapshot."})
	})
}

// TestBehindNotOnOwnMove (R106; guard behind_own_move): the reply to a
// holder's own move back to ready, which leaves it holding the claim there
// (claimed_unmoved), does not tell it the ticket is not moved: the move
// just happened. The next reply does, while it holds the claim there.
func TestBehindNotOnOwnMove(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		k := newTicket(t, w.World, 1)
		w.take(k)
		w.want("holding it in progress", 200, nil)
		r := w.agent.Call("ticket.transition", apitest.P{"key": k}, body{"expected_version": version(t, w.agent, k), "to": "ready"}).WantSuccess(t)
		if got, _ := noticesOf(t, r); len(got) != 0 {
			t.Errorf("the reply to its own move back to ready: notices %q; want none", got)
		}
		w.want("the next read", 200, []string{k + ": not moved since you worked on it in ready: move it, or release it."})
	})
}

// toReview moves key, held in in-progress, into in-review as its holder,
// and returns the reply.
func (w *world) toReview(key string) *apitest.Response {
	w.t.Helper()
	var sum api.SummaryGetOut
	w.agent.Call("summary.get", apitest.P{"key": key}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &sum)
	w.agent.Call("summary.update", apitest.P{"key": key}, body{"expected_version": sum.Summary.Version, "goal": "A ticket to claim, ready for review."}).
		WantSuccess(w.t)
	return w.agent.Call("ticket.transition", apitest.P{"key": key}, body{"expected_version": version(w.t, w.agent, key), "to": "in-review",
		"fields": body{"head_revision": "a1b2c3d", "verification": []any{body{"check": "unit tests", "result": "pass", "evidence": "run 12"}}}}).
		WantSuccess(w.t)
}

// TestReviewHoldNotice (R482; guard review_hold_notice; fake clock): a
// holder that moves its ticket into a review state and keeps the claim is
// told so, with the release, on the reply to its move; not on the replies
// after it, until half the workspace's idle limit (an hour under A4's) has
// passed since the move, and then on each reply while it holds the claim.
// Released, it hears nothing more.
func TestReviewHoldNotice(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		k := newTicket(t, w.World, 1)
		w.ready(k)
		// A two-hour lease, so the claim outlives the hour unrenewed.
		w.agent.Call("claim.take", apitest.P{"key": k}, body{"move_to": "in-progress", "expected_version": 2, "ttl_s": 7200}).WantSuccess(t)
		hold := "You still hold " + k + " in in-review: release it (baton call claim.release key=" + k + ")."
		if got, _ := noticesOf(t, w.toReview(k)); !slices.Equal(got, []string{hold}) {
			t.Fatalf("the reply to its own move into in-review: notices %q; want [%q]", got, hold)
		}
		w.want("the next read", 200, nil)
		w.Clock.Advance(59 * time.Minute)
		w.want("59 minutes after the move", 200, nil)
		w.Clock.Advance(time.Minute)
		w.want("an hour after the move", 200, []string{hold})
		w.want("the read after that", 200, []string{hold})
		w.agent.Call("claim.release", apitest.P{"key": k}, body{}).WantSuccess(t)
		w.want("released", 200, nil)
	})
}

// TestBehindNotForLapsedHold (R106, R482): a held ticket whose lease has
// run out, its claim not yet reaped, is not told "move it, or release it":
// claim.release would answer 409. The live hold behind it is told instead.
func TestBehindNotForLapsedHold(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		k1, k2 := newTicket(t, w.World, 1), newTicket(t, w.World, 2)
		// Both held in backlog: k1 on the default 15-minute lease, worked on
		// there (working_unmoved, which a lapse does not end), k2 on two hours.
		w.agent.Call("claim.take", apitest.P{"key": k1}, body{}).WantSuccess(t)
		var sum api.SummaryGetOut
		w.agent.Call("summary.get", apitest.P{"key": k1}, nil).WantStatus(t, http.StatusOK).JSON(t, &sum)
		w.agent.Call("summary.update", apitest.P{"key": k1}, body{"expected_version": sum.Summary.Version, "goal": "Worked on in backlog."}).
			WantSuccess(t)
		w.Clock.Advance(time.Minute)
		w.agent.Call("claim.take", apitest.P{"key": k2}, body{"ttl_s": 7200}).WantSuccess(t)
		w.want("both held", 200, []string{k1 + ": not moved since you worked on it in backlog: move it, or release it."})
		// Read with no call between, so nothing reaps k1's claim first.
		w.Clock.Advance(15 * time.Minute)
		w.want("k1's lease run out", 200, []string{k2 + ": not moved since you worked on it in backlog: move it, or release it."})
	})
}

// TestBehindOnAnothersMove (R106; guard behind_own_move): a person's move of
// a held ticket from backlog to ready keeps the claim, and the holder's next
// reply says it is not moved: only the holder's own move is passed by.
func TestBehindOnAnothersMove(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		k := newTicket(t, w.World, 1)
		w.agent.Call("claim.take", apitest.P{"key": k}, body{}).WantSuccess(t)
		w.want("holding it in backlog", 200, []string{k + ": not moved since you worked on it in backlog: move it, or release it."})
		w.Lead().Call("ticket.transition", apitest.P{"key": k}, body{"expected_version": version(t, w.agent, k), "to": "ready"}).WantSuccess(t)
		w.want("after a person's move to ready", 200, []string{k + ": not moved since you worked on it in ready: move it, or release it."})
	})
}

// TestApprovedHoldNotice (BAT-269; fake clock): a holder whose ticket was
// approved over an hour ago is told once that it still holds the claim
// (R482), never that the ticket was not moved since it was worked on. With
// its items settled since, it is told of that beside the hold.
func TestApprovedHoldNotice(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		lead := w.Lead()
		k := newTicket(t, w.World, 1)
		w.ready(k)
		w.agent.Call("claim.take", apitest.P{"key": k}, body{"move_to": "in-progress", "expected_version": 2, "ttl_s": 7200}).WantSuccess(t)
		w.toReview(k)
		for _, to := range []string{"awaiting-approval", "approved"} {
			lead.Call("ticket.transition", apitest.P{"key": k}, body{"expected_version": version(t, lead, k), "to": to}).WantSuccess(t)
		}
		w.Clock.Advance(61 * time.Minute)
		hold := "You still hold " + k + " in approved: release it (baton call claim.release key=" + k + ")."
		w.want("an hour after the approval", 200, []string{hold})
		var added api.ItemAddOut
		w.agent.Call("item.add", apitest.P{"key": k}, body{"idempotency_key": "late-item", "text": "Check the receipt total"}).WantSuccess(t).JSON(t, &added)
		w.agent.Call("item.update", apitest.P{"key": k, "id": added.Item.ID}, body{"expected_version": added.Item.Version, "state": "done"}).WantSuccess(t)
		w.want("its items settled since", 200, []string{hold, k + ": not moved since you worked on it in approved: move it, or release it."})
	})
}
