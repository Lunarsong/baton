package claim_test

import (
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

func stateOf(t *testing.T, c *apitest.Client, key string) api.TicketView {
	t.Helper()
	var tk api.TicketGetOut
	c.Call("ticket.get", apitest.P{"key": key}, nil).WantSuccess(t).JSON(t, &tk)
	return tk.Ticket
}

// TestClaimMovesIntoWork (BAT-D50 B): with claim_moves on, as the Basic
// seed sets it for a new workspace, an agent's claim with no move_to moves a ready ticket to
// in-progress and a backlog one through ready, answering moved_to and the
// moved ticket's version, with no claimed_unmoved warning. A person's
// claim moves nothing. With claim_moves off the claim moves nothing and
// warns claimed_unmoved, as before.
func TestClaimMovesIntoWork(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		w.FlowMovesOn(t, apitest.PA)
		a := w.Agent("impl-1", "host-1", "implementer")
		lead := w.Lead()

		ready := newTicket(t, w, 1)
		move(t, lead, ready, 1, "ready")
		var c api.ClaimOut
		take(a, ready, nil).WantSuccess(t).JSON(t, &c)
		got := stateOf(t, a, ready)
		if got.State != "in-progress" || c.MovedTo != "in-progress" || len(c.Warnings) != 0 || c.Ticket != got.Version {
			t.Fatalf("an agent's claim on a ready ticket: %+v, ticket %+v", c, got)
		}

		backlog := newTicket(t, w, 2)
		var b api.ClaimOut
		take(a, backlog, nil).WantSuccess(t).JSON(t, &b)
		if got := stateOf(t, a, backlog); got.State != "in-progress" || b.MovedTo != "in-progress" || len(b.Warnings) != 0 {
			t.Fatalf("an agent's claim on a backlog ticket: %+v, ticket %+v", b, got)
		}

		person := newTicket(t, w, 3)
		move(t, lead, person, 1, "ready")
		var p api.ClaimOut
		take(lead, person, nil).WantSuccess(t).JSON(t, &p)
		if got := stateOf(t, lead, person); got.State != "ready" || p.MovedTo != "" {
			t.Fatalf("a person's claim: %+v, ticket %+v", p, got)
		}

		w.EditConfig(t, apitest.PA, func(cfg map[string]any) { cfg["claim_moves"] = false })
		off := newTicket(t, w, 4)
		move(t, lead, off, 1, "ready")
		var o api.ClaimOut
		take(a, off, nil).WantSuccess(t).JSON(t, &o)
		if got := stateOf(t, a, off); got.State != "ready" || o.MovedTo != "" || len(o.Warnings) != 1 || o.Warnings[0].Code != api.BehindClaimed {
			t.Fatalf("claim_moves off: %+v, ticket %+v", o, got)
		}
	})
}

// TestClaimMovesRefusedKeepsClaim: a move claim_moves would make that the
// workflow refuses (here the move into ready needs a reason)
// leaves the ticket where it is and keeps the claim, with a claim_moves
// warning naming the refusal.
func TestClaimMovesRefusedKeepsClaim(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		w.FlowMovesOn(t, apitest.PA)
		a := w.Agent("impl-1", "host-1", "implementer")
		w.EditConfig(t, apitest.PA, func(cfg map[string]any) {
			wf := cfg["workflow"].(map[string]any)
			for _, e := range wf["transitions"].([]any) {
				e := e.(map[string]any)
				if e["to"] == "ready" {
					g, _ := e["guards"].(map[string]any)
					if g == nil {
						g = map[string]any{}
						e["guards"] = g
					}
					g["requires_reason"] = true
				}
			}
		})
		key := newTicket(t, w, 1)
		var c api.ClaimOut
		take(a, key, nil).WantSuccess(t).JSON(t, &c)
		got := stateOf(t, a, key)
		if c.Claim == "" || got.State != "backlog" || c.MovedTo != "" || len(c.Warnings) != 1 ||
			c.Warnings[0].Code != api.WarnClaimMoves || !strings.Contains(c.Warnings[0].Detail, "stays in") {
			t.Fatalf("a refused claim move: %+v, ticket %+v", c, got)
		}
		if n := claims(t, w, key, "active"); n != 1 {
			t.Fatalf("the claim after a refused move: %d active, want 1", n)
		}
	})
}

// TestReleaseMovesBack (BAT-D50 B): with release_moves_back on, an
// agent's claim.release from in-progress after its hand-off moves the
// ticket back to ready, answering moved_to; with it off the ticket stays.
func TestReleaseMovesBack(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		w.FlowMovesOn(t, apitest.PA)
		a := w.Agent("impl-1", "host-1", "implementer")
		lead := w.Lead()
		work := func(n int) string {
			key := newTicket(t, w, n)
			move(t, lead, key, 1, "ready")
			take(a, key, nil).WantSuccess(t)
			a.Call("handoff.write", apitest.P{"key": key}, body{"idempotency_key": key + "-ho", "stopped_at": "Stopped for the day."}).WantSuccess(t)
			return key
		}
		on := work(1)
		var r api.ClaimOut
		a.Call("claim.release", apitest.P{"key": on}, body{}).WantSuccess(t).JSON(t, &r)
		if got := stateOf(t, a, on); got.State != "ready" || r.MovedTo != "ready" || r.Ticket != got.Version {
			t.Fatalf("a release with release_moves_back on: %+v, ticket %+v", r, got)
		}
		w.EditConfig(t, apitest.PA, func(cfg map[string]any) { cfg["release_moves_back"] = false })
		off := work(2)
		var o api.ClaimOut
		a.Call("claim.release", apitest.P{"key": off}, body{}).WantSuccess(t).JSON(t, &o)
		if got := stateOf(t, a, off); got.State != "in-progress" || o.MovedTo != "" {
			t.Fatalf("a release with release_moves_back off: %+v, ticket %+v", o, got)
		}
	})
}
