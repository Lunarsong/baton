package notice_test

import (
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

func version(t *testing.T, c *apitest.Client, key string) int64 {
	t.Helper()
	var tk api.TicketGetOut
	c.Call("ticket.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &tk)
	return tk.Ticket.Version
}

// TestNoticeClaimMoved (R210, B1-G32; guard notice_claim_moved): a session
// is told when a person's move or close of its ticket ended its claim.
func TestNoticeClaimMoved(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		lead := w.Lead()
		k1, k2 := newTicket(t, w.World, 1), newTicket(t, w.World, 2)
		lead.Call("ticket.transition", apitest.P{"key": k1}, body{"expected_version": 1, "to": "ready"}).WantSuccess(t)
		w.agent.Call("claim.take", apitest.P{"key": k1}, body{"move_to": "in-progress", "expected_version": 2}).WantSuccess(t)
		w.take(k2)
		w.want("while holding", 200, nil)
		var sum api.SummaryGetOut
		lead.Call("summary.get", apitest.P{"key": k1}, nil).WantStatus(t, http.StatusOK).JSON(t, &sum)
		lead.Call("summary.update", apitest.P{"key": k1}, body{"expected_version": sum.Summary.Version, "goal": "A ticket to claim, ready for review."}).
			WantSuccess(t)
		lead.Call("ticket.transition", apitest.P{"key": k1}, body{"expected_version": version(t, lead, k1), "to": "in-review",
			"fields": body{"head_revision": "a1b2c3d", "verification": []any{body{"check": "unit tests", "result": "pass", "evidence": "run 12"}}}}).
			WantSuccess(t)
		w.want("after a person's move", 200, []string{k1 + " moved to in-review at " + w.at("claim.released") + " by lead, ending your claim: read its snapshot."})
		lead.Call("ticket.transition", apitest.P{"key": k2}, body{"expected_version": version(t, lead, k2), "to": "wont-fix",
			"fields": body{"wont_fix_reason": "Not needed."}}).WantSuccess(t)
		w.want("after a person's close", 200, []string{k2 + " closed at " + w.at("claim.released") + " by lead, ending your claim: read its snapshot."})
		w.want("once told", 200, nil)
	})
}

// TestNoticeUnblocked (R210, B1-G37; guard notice_unblocked): the actor
// whose claim parked a ticket is told when its last wait closes.
func TestNoticeUnblocked(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		parked, target := newTicket(t, w.World, 1), newTicket(t, w.World, 2)
		// Held in backlog, parked with no hand-off.
		w.agent.Call("claim.take", apitest.P{"key": parked}, body{}).WantSuccess(t)
		w.agent.Call("wait.add", apitest.P{"key": parked}, body{"idempotency_key": "notice-wait", "kind": "ticket", "target": target}).WantSuccess(t)
		w.agent.Call("claim.release", apitest.P{"key": parked}, body{"park": true}).WantSuccess(t)
		w.want("while parked", 200, nil)
		w.Lead().Call("ticket.transition", apitest.P{"key": target}, body{"expected_version": version(t, w.Lead(), target), "to": "wont-fix",
			"fields": body{"wont_fix_reason": "Not needed."}}).WantSuccess(t)
		w.want("after the last wait closed", 200, []string{parked + ", which you parked, is unblocked at " + w.at("ticket.unblocked") + ": claim it to resume."})
		w.want("once told", 200, nil)
	})
}
