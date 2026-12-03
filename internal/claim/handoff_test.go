package claim_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// handoffs counts key's hand-off entries.
func handoffs(t *testing.T, w *apitest.World, key string) int {
	t.Helper()
	var n int
	if err := w.Store().R.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM entry e JOIN ticket t ON t.id = e.ticket_id
		AND t.workspace_id = e.workspace_id WHERE e.workspace_id = ? AND t.number = ? AND e.type = 'handoff'`,
		w.WS(apitest.PA), key[strings.Index(key, "-")+1:]).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestHandoffRelease (A4): handoff.write's release ends the writer's claim
// after its move, the hand-off it writes being the one under the claim, so
// an active ticket needs no earlier one (handoff_release); park needs an
// open wait and ends the claim parked; a writer without the claim is
// refused, and the refused command writes nothing; and a move that closes
// the ticket ends the claim itself, the release asking no more of it.
func TestHandoffRelease(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a := w.Agent("impl-1", "host-1", "implementer")
		other := w.Agent("impl-2", "host-2", "implementer")
		lead := w.Lead()
		held := func(n int, c *apitest.Client) (string, api.ClaimOut) {
			t.Helper()
			key := newTicket(t, w, n)
			move(t, lead, key, 1, "ready")
			var out api.ClaimOut
			take(c, key, body{"move_to": "in-progress", "expected_version": 2}).WantSuccess(t).JSON(t, &out)
			return key, out
		}
		write := func(c *apitest.Client, key, idem string, extra body) *apitest.Response {
			b := body{"idempotency_key": idem, "stopped_at": "Tests written; the fix is next."}
			for k, v := range extra {
				b[k] = v
			}
			return c.Call("handoff.write", apitest.P{"key": key}, b)
		}
		version := func(key string) int64 {
			t.Helper()
			var tk api.TicketGetOut
			lead.Call("ticket.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &tk)
			return tk.Ticket.Version
		}

		// No move: the ticket stays active and the claim ends, released.
		k1, c1 := held(1, a)
		write(a, k1, "ho-1", body{"release": true}).WantSuccess(t)
		if n, p := events(t, w, c1.Claim, "claim.released"); n != 1 || p["parked"] != nil || claims(t, w, k1, "active") != 0 {
			t.Errorf("release with no move: %d claim.released (%v), %d active", n, p, claims(t, w, k1, "active"))
		}

		// A move to review: the ticket moves, then the claim ends.
		k2, c2 := held(2, a)
		var sum api.SummaryGetOut
		lead.Call("summary.get", apitest.P{"key": k2}, nil).WantStatus(t, http.StatusOK).JSON(t, &sum)
		lead.Call("summary.update", apitest.P{"key": k2}, body{"expected_version": sum.Summary.Version,
			"goal": "A ticket to hand off, ready for review."}).WantSuccess(t)
		write(a, k2, "ho-2", body{"release": true, "transition": body{"expected_version": version(k2), "to": "in-review",
			"fields": body{"head_revision": "a1b2c3d", "verification": []any{body{"check": "unit tests", "result": "pass", "evidence": "run 12"}}}}}).
			WantSuccess(t)
		var tk api.TicketGetOut
		lead.Call("ticket.get", apitest.P{"key": k2}, nil).WantStatus(t, http.StatusOK).JSON(t, &tk)
		if n, _ := events(t, w, c2.Claim, "claim.released"); n != 1 || tk.Ticket.State != "in-review" || claims(t, w, k2, "active") != 0 {
			t.Errorf("release with a move: %d claim.released, state %s, %d active", n, tk.Ticket.State, claims(t, w, k2, "active"))
		}

		// Park without an open wait, and release by another agent: refused,
		// the claim kept and no hand-off written.
		k3, c3 := held(3, a)
		write(a, k3, "ho-3", body{"park": true}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeParkNeedsWait)
		write(other, k3, "ho-3b", body{"release": true}).WantProblem(t, http.StatusConflict, problem.CodeNotHolder)
		if claims(t, w, k3, "active") != 1 || handoffs(t, w, k3) != 0 {
			t.Errorf("refused releases: %d active, %d hand-offs", claims(t, w, k3, "active"), handoffs(t, w, k3))
		}
		// Park with an open wait: the claim ends parked.
		a.Call("wait.add", apitest.P{"key": k3}, body{"idempotency_key": "wait-3", "kind": "ticket", "target": k1}).WantSuccess(t)
		write(a, k3, "ho-3c", body{"park": true}).WantSuccess(t)
		if n, p := events(t, w, c3.Claim, "claim.released"); n != 1 || p["parked"] != true || claims(t, w, k3, "active") != 0 {
			t.Errorf("park with an open wait: %d claim.released (%v), %d active", n, p, claims(t, w, k3, "active"))
		}

		// A person's move to a closed state ends the claim as a close does.
		k4, c4 := held(4, lead)
		write(lead, k4, "ho-4", body{"release": true, "transition": body{"expected_version": version(k4), "to": "wont-fix",
			"fields": body{"wont_fix_reason": "Duplicate of another ticket."}}}).WantSuccess(t)
		if n, p := events(t, w, c4.Claim, "claim.released"); n != 1 || p["ticket_closed"] != true || claims(t, w, k4, "active") != 0 {
			t.Errorf("release with a close: %d claim.released (%v), %d active", n, p, claims(t, w, k4, "active"))
		}
	})
}
