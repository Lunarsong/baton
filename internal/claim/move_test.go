package claim_test

import (
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestPersonMoveEndsClaim (ticket-3.html, a move on a held ticket): a
// person's move of a ticket an agent holds, out of the active states,
// releases the holder's claim with end reason moved, and its claim.released
// names the holder's session and the state, so the holder can be told
// (move_ends_claim); the holder's next renewal is refused. A person's move
// of a ticket the person holds keeps the claim.
func TestPersonMoveEndsClaim(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a := w.Agent("impl-1", "host-1", "implementer")
		lead := w.Lead()
		toReview := func(key string) {
			t.Helper()
			var sum api.SummaryGetOut
			lead.Call("summary.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &sum)
			lead.Call("summary.update", apitest.P{"key": key}, body{"expected_version": sum.Summary.Version,
				"goal": "A ticket to claim, ready for review."}).WantSuccess(t)
			var tk api.TicketGetOut
			lead.Call("ticket.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &tk)
			lead.Call("ticket.transition", apitest.P{"key": key}, body{"expected_version": tk.Ticket.Version, "to": "in-review",
				"fields": body{"head_revision": "a1b2c3d", "verification": []any{body{"check": "unit tests", "result": "pass", "evidence": "run 12"}}}}).
				WantSuccess(t)
		}

		key := newTicket(t, w, 1)
		move(t, lead, key, 1, "ready")
		var c api.ClaimOut
		take(a, key, body{"move_to": "in-progress", "expected_version": 2}).WantSuccess(t).JSON(t, &c)
		toReview(key)
		n, p := events(t, w, c.Claim, "claim.released")
		if n != 1 || p["moved_to"] != "in-review" || p["session"] != a.SessionID || claims(t, w, key, "active") != 0 {
			t.Fatalf("a held ticket a person moved to review: %d claim.released (%v), %d active", n, p, claims(t, w, key, "active"))
		}
		if r := claimCol[string](t, w, c.Claim, "end_reason"); r != "moved" {
			t.Fatalf("the claim a person's move ended: end reason %q", r)
		}
		if out := renew(t, a, body{"tickets": []string{key}}); len(out.Renewed) != 0 || len(out.Failed) != 1 ||
			out.Failed[0].Code == "" || claims(t, w, key, "active") != 0 {
			t.Fatalf("the holder's renewal after a person's move: %+v, %d active", out, claims(t, w, key, "active"))
		}

		key2 := newTicket(t, w, 2)
		move(t, lead, key2, 1, "ready")
		var c2 api.ClaimOut
		take(lead, key2, body{"move_to": "in-progress", "expected_version": 2}).WantSuccess(t).JSON(t, &c2)
		toReview(key2)
		if claims(t, w, key2, "active") != 1 {
			t.Fatalf("a person's move of a ticket the person holds: %d active", claims(t, w, key2, "active"))
		}
	})
}
