package claim_test

import (
	"context"
	"encoding/json"
	"slices"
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

// TestReleaseUnassigns (R483, BAT-251): with release_moves_back on, an
// agent's release that moves its ticket back to ready also drops the agent
// from the assignees when its own claim made it one, in the move's own
// event with a reason that says so, so another agent's ready_for=me lists
// the ticket. An earlier claim of its own counts. An agent a person
// assigned stays, as does one a person removed and assigned again, and a
// co-assignee is kept; a release that moves nothing keeps the assignee.
func TestReleaseUnassigns(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		w.FlowMovesOn(t, apitest.PA)
		a := w.Agent("impl-1", "host-1", "implementer")
		b := w.Agent("impl-2", "host-2", "implementer")
		lead := w.Lead()
		assign := func(key string, who ...string) {
			t.Helper()
			lead.Call("ticket.update", apitest.P{"key": key}, body{"expected_version": stateOf(t, lead, key).Version, "assignees": append([]string{}, who...)}).WantSuccess(t)
		}
		ready := func(n int) string {
			key := newTicket(t, w, n)
			move(t, lead, key, 1, "ready")
			return key
		}
		stop := func(key string) api.ClaimOut {
			t.Helper()
			a.Call("handoff.write", apitest.P{"key": key}, body{"idempotency_key": key + "-ho-" + stateOf(t, a, key).State,
				"stopped_at": "Stopped for the day."}).WantSuccess(t)
			var r api.ClaimOut
			a.Call("claim.release", apitest.P{"key": key}, body{}).WantSuccess(t).JSON(t, &r)
			return r
		}
		after := func(name, key string, r api.ClaimOut, state string, want ...string) {
			t.Helper()
			got := stateOf(t, a, key)
			if got.State != state || strings.Join(got.Assignees, ",") != strings.Join(want, ",") || r.Ticket != got.Version {
				t.Errorf("%s: release %+v, ticket %s in %s assigned %v; want %s assigned %v", name, r, key, got.State, got.Assignees, state, want)
			}
		}

		own := ready(1)
		take(a, own, nil).WantSuccess(t)
		after("its claim assigned it", own, stop(own), "ready")
		var list api.TicketListOut
		b.Call("ticket.list", apitest.P{"ws": apitest.PA, "ready_for": "me"}, nil).WantSuccess(t).JSON(t, &list)
		if !slices.ContainsFunc(list.Tickets, func(i api.TicketRow) bool { return i.Key == own }) {
			t.Errorf("impl-2's ready_for=me after impl-1's release: %+v, want %s", list.Tickets, own)
		}
		var moved struct {
			Reason     string `json:"reason"`
			Unassigned []struct {
				Handle string `json:"handle"`
			} `json:"unassigned"`
		}
		var payload string
		if err := w.Store().R.QueryRowContext(context.Background(), `SELECT payload FROM event WHERE workspace_id = ? AND type = 'ticket.transitioned'
			ORDER BY seq DESC LIMIT 1`, w.WS(apitest.PA)).Scan(&payload); err != nil || json.Unmarshal([]byte(payload), &moved) != nil ||
			len(moved.Unassigned) != 1 || moved.Unassigned[0].Handle != "impl-1" || !strings.Contains(moved.Reason, "impl-1") {
			t.Errorf("the move back's event: %s (%v)", payload, err)
		}

		person := ready(2)
		assign(person, "impl-1")
		take(a, person, nil).WantSuccess(t)
		after("a person assigned it", person, stop(person), "ready", "impl-1")

		readded := ready(3)
		take(a, readded, nil).WantSuccess(t)
		assign(readded)
		assign(readded, "impl-1")
		after("a person assigned it again", readded, stop(readded), "ready", "impl-1")

		shared := ready(4)
		take(a, shared, nil).WantSuccess(t)
		assign(shared, "impl-1", "impl-2")
		after("with a co-assignee", shared, stop(shared), "ready", "impl-2")

		w.EditConfig(t, apitest.PA, func(cfg map[string]any) { cfg["release_moves_back"] = false })
		earlier := ready(5)
		take(a, earlier, nil).WantSuccess(t)
		after("release_moves_back off", earlier, stop(earlier), "in-progress", "impl-1")
		w.EditConfig(t, apitest.PA, func(cfg map[string]any) { cfg["release_moves_back"] = true })
		take(a, earlier, nil).WantSuccess(t)
		after("an earlier claim of its own assigned it", earlier, stop(earlier), "ready")

		// handoff.write with release ends the claim by the same release.
		handed := ready(6)
		take(a, handed, nil).WantSuccess(t)
		a.Call("handoff.write", apitest.P{"key": handed}, body{"idempotency_key": handed + "-ho-release", "stopped_at": "Stopped for the day.",
			"release": true}).WantSuccess(t)
		if got := stateOf(t, a, handed); got.State != "ready" || len(got.Assignees) != 0 {
			t.Errorf("handoff.write with release: %s in %s assigned %v; want ready assigned []", handed, got.State, got.Assignees)
		}

		// Assigned at its creation, by a person: the release keeps it.
		var made api.TicketCreateOut
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "claim-test-created", "title": "Assigned at creation",
			"summary": body{"goal": "A ticket to claim."}, "assignees": []string{"impl-1"}}).WantSuccess(t).JSON(t, &made)
		move(t, lead, made.Ticket.Key, made.Ticket.Version, "ready")
		take(a, made.Ticket.Key, nil).WantSuccess(t)
		after("assigned at its creation", made.Ticket.Key, stop(made.Ticket.Key), "ready", "impl-1")

		// A person's release keeps the person its own claim assigned.
		mine := ready(8)
		take(lead, mine, nil).WantSuccess(t)
		if v := stateOf(t, lead, mine); v.State == "ready" {
			move(t, lead, mine, v.Version, "in-progress")
		}
		lead.Call("handoff.write", apitest.P{"key": mine}, body{"idempotency_key": mine + "-ho", "stopped_at": "Stopped.", "release": true}).WantSuccess(t)
		if got := stateOf(t, lead, mine); got.State != "ready" || len(got.Assignees) != 1 {
			t.Errorf("a person's release: %s in %s assigned %v; want ready, still assigned", mine, got.State, got.Assignees)
		}
		w.Check(t)

		// A redacted change after the claim's assignment may have assigned
		// it again: the release keeps it. (After Check: the redaction is
		// raw, so no redaction.applied names it.)
		hidden := ready(7)
		take(a, hidden, nil).WantSuccess(t)
		lead.Call("ticket.update", apitest.P{"key": hidden}, body{"expected_version": stateOf(t, lead, hidden).Version, "title": "Retitled"}).WantSuccess(t)
		ws := w.WS(apitest.PA)
		if _, err := w.Store().W.ExecContext(context.Background(), `UPDATE event SET redacted = 1, payload = '{"at":1,"reason":"x","redacted_by":"lead"}'
			WHERE workspace_id = ? AND seq = (SELECT MAX(seq) FROM event WHERE workspace_id = ? AND type = 'ticket.updated')`, ws, ws); err != nil {
			t.Fatal(err)
		}
		after("a redacted change after its claim's", hidden, stop(hidden), "ready", "impl-1")
	})
}
