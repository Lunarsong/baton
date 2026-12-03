package decision_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"reflect"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// lastEvent reads the newest event of a type in PA: its payload.
func (w *world) lastEvent(typ string) map[string]any {
	w.t.Helper()
	raw := w.text("SELECT payload FROM event WHERE workspace_id = ? AND type = ? ORDER BY seq DESC LIMIT 1", w.WS("PA"), typ)
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		w.t.Fatal(err)
	}
	return m
}

// TestDecisionWaitBlocks: an open decision wait blocks a move whose edge
// names decision waits, created just after the move before it (appendix
// A5): the next move is refused 409 blocked, naming the decision and who
// owes it; an agent cannot confirm past it; a human in a web session can,
// and the move records the waits it passed. Guard no_open_waits.
func TestDecisionWaitBlocks(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket() // in ready: backlog → ready has no no_open_waits
		key := w.raise(w.impl, w.request("technical", "role:reviewer", []string{tk}, nil)).Decision.Key
		p := w.move(w.impl, tk, "in-progress", nil).WantProblem(t, http.StatusConflict, problem.CodeBlocked)
		var waits []workflow.Wait
		extra(t, p, "waits", &waits)
		if len(waits) != 1 || waits[0].Kind != "decision" || waits[0].Target != key {
			t.Fatalf("blocked lists %+v; want the wait on %s", waits, key)
		}
		w.move(w.impl, tk, "in-progress", body{"confirm_open_waits": true}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		if s := w.state(tk); s != "ready" {
			t.Fatalf("%s is %s after refused moves", tk, s)
		}
		w.move(w.lead, tk, "in-progress", body{"confirm_open_waits": true}).WantStatus(t, http.StatusOK)
		moved := w.lastEvent("ticket.transitioned")
		confirmed, _ := moved["confirmed_waits"].([]any)
		if len(confirmed) != 1 || confirmed[0].(map[string]any)["target"] != key {
			t.Fatalf("the move records confirmed_waits %v; want the wait on %s", moved["confirmed_waits"], key)
		}
		// The wait stays open: the decision still blocks the next edge.
		w.move(w.lead, tk, "in-review", body{"fields": body{"head_revision": "9c41e7a",
			"verification": []any{body{"check": "unit", "result": "pass", "evidence": "ci"}}}}).
			WantProblem(t, http.StatusConflict, problem.CodeBlocked)
		w.Check(t)
	})
}

// TestCloseCancelsWaitsAndMoots is I17 (appendix A5, A6): a move into a
// done or closed state cancels the ticket's open waits in the same
// command, each recorded as wait.cancelled ("ticket closed"); a decision
// losing its last open wait so becomes moot, and leaves the queues; a
// decision still blocking another ticket stays open. Guard
// close_cancels_waits.
func TestCloseCancelsWaitsAndMoots(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		t1, t2 := w.ticket(), w.ticket()
		key := w.raise(w.impl, w.request("scope", "role:owner", []string{t1, t2}, nil)).Decision.Key
		w.closeTicket(t1)
		if n := w.count("SELECT COUNT(*) FROM wait w JOIN ticket t ON t.id = w.ticket_id WHERE w.state = 'open' AND t.number = 1"); n != 0 {
			t.Fatalf("%s, closed, has %d open waits", t1, n)
		}
		if got := w.lastEvent("wait.cancelled")["reason"]; got != "ticket closed" {
			t.Fatalf("wait.cancelled's reason is %v", got)
		}
		if v := w.get(w.lead, key); v.State != api.DecisionOpen || v.BlocksCount != 1 || v.Blocks[0] != t2 {
			t.Fatalf("after %s closed, %s is %s blocking %v", t1, key, v.State, v.Blocks)
		}
		w.closeTicket(t2)
		if v := w.get(w.lead, key); v.State != api.DecisionMoot || v.BlocksCount != 0 {
			t.Fatalf("after both closed, %s is %s blocking %v", key, v.State, v.Blocks)
		}
		moot := w.lastEvent("decision.moot")
		if moot["key"] != key {
			t.Fatalf("decision.moot names %v", moot["key"])
		}
		for _, row := range w.list(w.lead, url.Values{"waiting_on": {"me"}}).Decisions {
			if row.Key == key {
				t.Fatalf("the moot %s is still in lead's queue", key)
			}
		}
		w.Check(t)
	})
}

// TestPendingGuardsSlice2b: no_open_waits is real for decision waits
// (slice 2b plan, section 4), so a move past no decision wait records
// exactly the ledger's guards, none since slice 3, and no_open_waits is
// never among them.
func TestPendingGuardsSlice2b(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		if want := []string{}; !reflect.DeepEqual(workflow.PendingGuards, want) {
			t.Fatalf("the pending ledger is %v; want %v", workflow.PendingGuards, want)
		}
		tk := w.ticket()
		// A decision raised and answered: no wait is left, and the move
		// records the ledger's guards, no_open_waits not among them.
		key := w.raise(w.impl, w.request("technical", "role:reviewer", []string{tk}, nil)).Decision.Key
		w.answered(w.rev, key, body{"kind": "option", "option": "A"})
		var out api.TicketTransitionOut
		w.move(w.impl, tk, "in-progress", nil).WantStatus(t, http.StatusOK).JSON(t, &out)
		if len(out.PendingGuards) != 0 {
			t.Fatalf("pending_guards %v; want none", out.PendingGuards)
		}
		recorded := w.lastEvent("ticket.transitioned")["pending_guards"]
		if b, _ := json.Marshal(recorded); string(b) != `[]` {
			t.Fatalf("the event records pending_guards %s", b)
		}
		var got api.TicketGetOut
		w.impl.Call("ticket.get", apitest.P{"key": tk}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		for _, n := range got.NextTransitions {
			for _, p := range n.Pending {
				if p == "no_open_waits" {
					t.Fatalf("next_transitions lists no_open_waits as pending: %+v", n)
				}
			}
		}
		w.Check(t)
	})
}

// TestBlockedNamesWhoMayAct (appendix A5; review r-12): a 409 blocked
// names, as owing a decision wait, those who may give what is owed: for an
// answer whose blocking ratification is pending, the ratifier, not the
// agent that already answered; for a request whose addressed role's agents
// the kind does not admit, the humans who may answer it, not those agents.
// Guard owed_by_acts.
func TestBlockedNamesWhoMayAct(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.blockingRatification()
		owed := func(tk string) map[string]any {
			t.Helper()
			p := w.move(w.impl, tk, "in-progress", nil).WantProblem(t, http.StatusConflict, problem.CodeBlocked)
			var waits []workflow.Wait
			extra(t, p, "waits", &waits)
			if len(waits) != 1 {
				t.Fatalf("%s's move lists %+v", tk, waits)
			}
			by, _ := waits[0].OwedBy.(map[string]any)
			return by
		}
		actors := func(by map[string]any) []string {
			var out []string
			for _, p := range by["actors"].([]any) {
				out = append(out, p.(string))
			}
			return out
		}

		t1 := w.ticket()
		d1 := w.raise(w.impl, w.request("technical", "role:reviewer", []string{t1}, body{"requires_ratification": true})).Decision.Key
		if by := owed(t1); by["party"] != "role:reviewer" || !reflect.DeepEqual(actors(by), []string{"rev-1"}) {
			t.Fatalf("before the answer: owed by %v; want role:reviewer, rev-1", by)
		}
		w.answered(w.rev, d1, body{"kind": "option", "option": "A"})
		if by := owed(t1); by["party"] != "lead" || !reflect.DeepEqual(actors(by), []string{"lead"}) {
			t.Fatalf("waiting on lead's ratification: owed by %v; want lead", by)
		}

		t2 := w.ticket()
		w.raise(w.impl, w.request("process", "role:reviewer", []string{t2}, nil))
		if by := owed(t2); by["party"] != "role:reviewer" || !reflect.DeepEqual(actors(by), []string{"lead"}) {
			t.Fatalf("a process request to role reviewer: owed by %v; want lead, never rev-1", by)
		}
		w.Check(t)
	})
}
