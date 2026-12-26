package merge_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// number is the number in a ticket key, PA-12's 12.
func number(key string) string { return key[strings.Index(key, "-")+1:] }

// query runs a one-row query and fails the test on an error.
func (w *world) query(q string, args []any, dest ...any) {
	w.t.Helper()
	if err := w.Store().R.QueryRowContext(context.Background(), q, args...).Scan(dest...); err != nil {
		w.t.Fatalf("%s: %v", q, err)
	}
}

// claims counts ticket key's claims in state.
func (w *world) claims(key, state string) int {
	var n int
	w.query(`SELECT COUNT(*) FROM claim c JOIN ticket t ON t.id = c.ticket_id AND t.workspace_id = c.workspace_id
		WHERE c.workspace_id = ? AND t.number = ? AND c.state = ?`, []any{w.WS(apitest.PA), number(key), state}, &n)
	return n
}

// wait reads wait id's ticket, by key, and its state.
func (w *world) wait(id string) (key, state string) {
	var n int64
	w.query("SELECT t.number, w.state FROM wait w JOIN ticket t ON t.id = w.ticket_id AND t.workspace_id = w.workspace_id WHERE w.id = ?",
		[]any{id}, &n, &state)
	return apitest.PA + "-" + itoa(n), state
}

// item reads item id's ticket, by key.
func (w *world) item(id string) string {
	var n int64
	w.query("SELECT t.number FROM item i JOIN ticket t ON t.id = i.ticket_id AND t.workspace_id = i.workspace_id WHERE i.id = ?", []any{id}, &n)
	return apitest.PA + "-" + itoa(n)
}

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }

// addItem adds an open item to key as the lead and returns its id.
func (w *world) addItem(key, text string) string {
	w.t.Helper()
	var out struct {
		Item struct {
			ID string `json:"id"`
		} `json:"item"`
	}
	w.lead.Call("item.add", apitest.P{"key": key}, body{"idempotency_key": w.key("item"), "text": text}).WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	return out.Item.ID
}

// question asks pat a question on key as c and returns its entry id.
func (w *world) question(c *apitest.Client, key string) string {
	w.t.Helper()
	var q api.EntryAppendOut
	c.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key("question"), "type": "question", "body": "Which total is right?",
		"fields": body{"addressee": "pat"}}).WantStatus(w.t, http.StatusCreated).JSON(w.t, &q)
	return q.Entry.ID
}

// unmerge moves dup from duplicate to ready as c.
func (w *world) unmerge(c *apitest.Client, dup string) *apitest.Response {
	w.t.Helper()
	return c.Call("ticket.transition", apitest.P{"key": dup}, body{"idempotency_key": w.key("unmerge"), "expected_version": w.get(dup).Ticket.Version,
		"to": "ready", "reason": "Not the same failure after all"})
}

// TestMergeReleasesClaim: an agent's merge of the ticket it holds ends
// its claim with the closing move. Guard: close_ends_claim.
func TestMergeReleasesClaim(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.agentsMayMerge()
		of, dup := w.ticket(w.impl), w.ticket(w.impl)
		w.impl.Call("claim.take", apitest.P{"key": dup}, body{}).WantSuccess(t)
		if n := w.claims(dup, "active"); n != 1 {
			t.Fatalf("%s has %d active claims before the merge; want 1", dup, n)
		}
		w.merge(w.impl, dup, of).WantStatus(t, http.StatusOK)
		if n := w.claims(dup, "active"); n != 0 {
			t.Errorf("%s has %d active claims after the merge; want none", dup, n)
		}
		w.Check(t)
	})
}

// TestMergeLease: the merge is a move on the duplicate, so another
// agent's merge of a ticket an agent holds is refused not_holder, and a
// person's goes through. The unmerge needs no claim: the closed ticket
// has none, so any member may unmerge it, an agent too (R413.3). Guard:
// lease_writes.
func TestMergeLease(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.agentsMayMerge()
		impl2 := w.Agent("impl-2", "box-b", "implementer")
		of, dup := w.ticket(w.impl), w.ticket(w.impl)
		w.impl.Call("claim.take", apitest.P{"key": dup}, body{}).WantSuccess(t)
		w.merge(impl2, dup, of).WantProblem(t, http.StatusConflict, problem.CodeNotHolder)
		w.merge(w.lead, dup, of).WantStatus(t, http.StatusOK)
		w.unmerge(impl2, dup).WantStatus(t, http.StatusOK)
		if got := w.get(dup).Ticket.State; got != "ready" {
			t.Errorf("%s is %s after an agent's unmerge; want ready", dup, got)
		}
		w.Check(t)
	})
}

// TestMergeRefusedMidway: a merge refused at step 2, past of's 20 open
// waits, after step 1 retargeted a wait, leaves nothing behind: the
// wait still on the duplicate, its state and version as they were, no
// ticket.merged (R428: the command's rollback; no guard).
func TestMergeRefusedMidway(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		of, dup, other := w.ticket(w.lead), w.ticket(w.lead), w.ticket(w.lead)
		for i := 0; i < 20; i++ {
			w.waitOn(of, w.ticket(w.lead))
		}
		on := w.waitOn(other, dup)
		w.waitOn(dup, w.ticket(w.lead))
		before := w.get(dup).Ticket
		w.merge(w.lead, dup, of).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTooManyWaits)
		if after := w.get(dup).Ticket; after.State != before.State || after.Version != before.Version {
			t.Errorf("%s after the refused merge: %s v%d; want %s v%d", dup, after.State, after.Version, before.State, before.Version)
		}
		if open := w.waits(other, "open"); len(open) != 1 || open[0].ID != on || open[0].Target != dup {
			t.Errorf("%s's open waits after the refused merge: %+v; want %s still on %s", other, open, on, dup)
		}
		var n int
		w.query("SELECT COUNT(*) FROM event WHERE type = 'ticket.merged'", nil, &n)
		if n != 0 {
			t.Errorf("%d ticket.merged events after the refused merge; want none", n)
		}
		w.Check(t)
	})
}

// TestUnmerge: the unmerge moves back the waits the merge retargeted and
// moved, reopens those it cancelled (one between the two, one identical
// to a wait of's), returns the item still as the merge left it but not the
// one changed since, leaves the questions closed, removes the duplicates
// link and the copied link, returns the child, and lists the rest in a
// note on the duplicate. Guard: dup_reopen.
func TestUnmerge(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		of, dup, other, third, fourth := w.ticket(w.lead), w.ticket(w.lead), w.ticket(w.lead), w.ticket(w.lead), w.ticket(w.lead)
		on := w.waitOn(other, dup)
		own := w.waitOn(dup, third)
		pair := w.waitOn(dup, of)
		w.waitOn(of, fourth)
		same := w.waitOn(dup, fourth)
		kept, changed := w.addItem(dup, "Totals round per line"), w.addItem(dup, "Receipt shows the gift card")
		q := w.question(w.lead, dup)
		child := w.ticket(w.lead)
		w.link(child, body{"kind": "child-of", "target": dup})
		w.link(dup, body{"kind": "relates-to", "target": third})
		var out api.TicketMarkDuplicateOut
		w.merge(w.lead, dup, of).WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.Items != 2 || out.Questions != 1 {
			t.Errorf("the reply: %+v; want 2 items and 1 question", out)
		}
		for id, want := range map[string]string{on: other, own: of, pair: dup, same: dup} {
			if got, _ := w.wait(id); got != want {
				t.Errorf("wait %s is on %s after the merge; want %s", id, got, want)
			}
		}
		if _, st := w.wait(pair); st != "cancelled" {
			t.Errorf("the pair's wait %s is %s after the merge; want cancelled", pair, st)
		}
		if _, st := w.wait(same); st != "cancelled" {
			t.Errorf("the identical wait %s is %s after the merge; want cancelled", same, st)
		}
		var iv struct {
			Item struct {
				Version int64 `json:"version"`
			} `json:"item"`
		}
		w.lead.Call("item.get", apitest.P{"key": of, "id": changed}, nil).WantStatus(t, http.StatusOK).JSON(t, &iv)
		w.lead.Call("item.update", apitest.P{"key": of, "id": changed}, body{"idempotency_key": w.key("item"), "expected_version": iv.Item.Version,
			"fields": body{"text": "Receipt shows the gift card and its balance"}}).WantStatus(t, http.StatusOK)
		w.Check(t)

		w.unmerge(w.lead, dup).WantStatus(t, http.StatusOK)
		if open := w.waits(other, "open"); len(open) != 1 || open[0].ID != on || open[0].Target != dup {
			t.Errorf("%s's open waits after the unmerge: %+v; want %s back on %s", other, open, on, dup)
		}
		for _, id := range []string{own, pair, same} {
			if got, st := w.wait(id); got != dup || st != "open" {
				t.Errorf("wait %s is %s on %s after the unmerge; want open on %s", id, st, got, dup)
			}
		}
		if got := w.item(kept); got != dup {
			t.Errorf("the unchanged item is on %s after the unmerge; want %s", got, dup)
		}
		if got := w.item(changed); got != of {
			t.Errorf("the item changed on %s is on %s after the unmerge; want it left there", of, got)
		}
		var st string
		w.query("SELECT state FROM entry WHERE id = ?", []any{q}, &st)
		if st != "closed" {
			t.Errorf("the merged question is %s after the unmerge; want closed", st)
		}
		dupID, ofID := w.ticketID(dup), w.ticketID(of)
		if n := w.count(`SELECT COUNT(*) FROM link WHERE removed_at IS NULL AND (ticket_id = ? AND kind = 'duplicates' OR ticket_id = ?
			AND kind = 'relates-to')`, dupID, ofID); n != 0 {
			t.Errorf("%d of the duplicates link and the copied link are live after the unmerge; want none", n)
		}
		var parent string
		w.query("SELECT COALESCE(parent_id, '') FROM ticket WHERE id = ?", []any{w.ticketID(child)}, &parent)
		if parent != dupID {
			t.Errorf("%s's parent after the unmerge is %s; want %s back", child, parent, dup)
		}
		if notes := w.notes(dup); len(notes) != 1 || !strings.Contains(notes[0], changed) || !strings.Contains(notes[0], q) ||
			strings.Contains(notes[0], child) || strings.Contains(notes[0], kept) {
			t.Errorf("%s's notes after the unmerge: %q; want one listing the item %s left on %s and the question %s left closed, not the returned %s and %s",
				dup, notes, changed, of, q, child, kept)
		}
		w.Check(t)
	})
}

// TestMergeUnmergeGuards (R109f): an agent merges and unmerges a
// duplicate held by a decision wait, a ticket wait, an approval wait and a
// wait on of, the first two identical to waits of's, so the merge cancels
// all four; the unmerge reopens all but the approval wait, so the agent is
// still refused blocked on ready to in-progress. Guard: dup_reopen_guard.
func TestMergeUnmergeGuards(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.agentsMayMerge()
		w.setConfig(func(cfg map[string]any) {
			wf := cfg["workflow"].(map[string]any)
			wf["transitions"] = append(wf["transitions"].([]any), map[string]any{"from": []any{"backlog"}, "to": "awaiting-approval"})
		})
		of, dup, third := w.ticket(w.impl), w.ticket(w.impl), w.ticket(w.lead)
		var d api.DecisionRaiseOut
		w.lead.Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("raise"), "kind": "technical", "addressee": "pat",
			"question": "With a discount code and a gift card, which applies first?",
			"options": []any{body{"key": "A", "label": "Discount first", "explanation": "Code, then gift card.", "trade_off": "Matches the terms page"},
				body{"key": "B", "label": "Gift card first", "explanation": "Gift card, then code.", "trade_off": "Simpler"}},
			"recommendation": body{"option": "A", "reason": "Matches the terms; smallest change."},
			"fields":         body{"blocks": []string{dup, of}}}).WantStatus(t, http.StatusCreated).JSON(t, &d)
		w.waitOn(of, third)
		ticketWait := w.waitOn(dup, third)
		pair := w.waitOn(dup, of)
		w.lead.Call("ticket.transition", apitest.P{"key": dup}, body{"idempotency_key": w.key("move"), "expected_version": w.get(dup).Ticket.Version,
			"to": "awaiting-approval"}).WantStatus(t, http.StatusOK)
		approval := w.waits(dup, "open")
		w.merge(w.impl, dup, of).WantStatus(t, http.StatusOK)
		if open := w.waits(dup, "open"); len(open) != 0 {
			t.Errorf("%s's open waits after the merge: %+v; want none", dup, open)
		}
		w.unmerge(w.impl, dup).WantStatus(t, http.StatusOK)
		for _, id := range []string{ticketWait, pair} {
			if got, st := w.wait(id); got != dup || st != "open" {
				t.Errorf("wait %s is %s on %s after the unmerge; want open on %s", id, st, got, dup)
			}
		}
		found := false
		for _, a := range approval {
			if a.Kind == "approval" {
				found = true
				if _, st := w.wait(a.ID); st != "cancelled" {
					t.Errorf("the approval wait %s is %s after the unmerge; want cancelled, never reopened (R428)", a.ID, st)
				}
			}
		}
		if !found {
			t.Errorf("%s's open waits in awaiting-approval: %+v; want an approval wait among them", dup, approval)
		}
		w.impl.ClaimFirst(t, dup, "in-progress")
		w.impl.Call("ticket.transition", apitest.P{"key": dup}, body{"idempotency_key": w.key("move"), "expected_version": w.get(dup).Ticket.Version,
			"to": "in-progress"}).WantProblem(t, http.StatusConflict, problem.CodeBlocked)
		w.Check(t)
	})
}

// TestDuplicateStateMissing: in a workflow with no duplicate state the
// merge is refused duplicate_state_missing, and its prepared config.change
// applies in one step, after which the merge goes through. Guard:
// dup_state_missing.
func TestDuplicateStateMissing(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		of, dup := w.ticket(w.lead), w.ticket(w.lead)
		w.setConfig(func(cfg map[string]any) {
			wf := cfg["workflow"].(map[string]any)
			var states, edges []any
			for _, s := range wf["states"].([]any) {
				if s.(map[string]any)["name"] != workflow.DuplicateState {
					states = append(states, s)
				}
			}
			for _, e := range wf["transitions"].([]any) {
				if from := e.(map[string]any)["from"].([]any); len(from) != 1 || from[0] != workflow.DuplicateState {
					edges = append(edges, e)
				}
			}
			wf["states"], wf["transitions"] = states, edges
		})
		p := w.merge(w.lead, dup, of).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeDuplicateStateMissing)
		if p.FixCall == nil {
			t.Fatal("duplicate_state_missing carries no prepared config.change")
		}
		if b := fmt.Sprint(p.FixCall.Body); !strings.Contains(b, "label:Duplicate name:duplicate") {
			t.Errorf("the prepared config's duplicate state has no label: %s", b)
		}
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, p.FixCall.Body).WantStatus(t, http.StatusOK)
		w.merge(w.lead, dup, of).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}

// TestGoldenSizesMerge: ticket.mark_duplicate's reply, a 29-character key
// on both tickets, an 18-digit version and sequence, and three-digit
// counts (items stop at 50; a ticket's children have no cap), fits the
// 240 bytes its doc states (R428: the merge's reply only; R431).
// Engine-agnostic. Guard: similar_fit, which gates nothing here: the
// reply has no part to cut.
func TestGoldenSizesMerge(t *testing.T) {
	const big = 999999999999999999
	key := "ABCDEFGHIJ-" + strings.Repeat("9", 18)
	size := func(n int) int {
		b, err := json.Marshal(api.TicketMarkDuplicateOut{Ticket: api.TicketRef{Key: key, Version: big}, Of: key, Waits: n, Questions: n,
			Items: min(n, api.ItemsOpenMax), Children: n, EventSeq: big})
		if err != nil {
			t.Fatal(err)
		}
		return len(b)
	}
	if n := size(999); n > 240 {
		t.Errorf("ticket.mark_duplicate's reply with three-digit counts is %d bytes, over 240", n)
	}
	t.Logf("ticket.mark_duplicate's reply: %d bytes with two-digit counts, %d with three", size(99), size(999))
}

// TestUnmergeReverseOrder (R437): unmerges go in the reverse order of the
// merges. With dup merged into of and of then into z, dup's unmerge is
// refused merged_since, naming of as the ticket to unmerge first, for an
// agent and a person alike; of's unmerge, then dup's, go through. Keep:
// red before the unmerge checked of's state (the agent's unmerge passed).
func TestUnmergeReverseOrder(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.agentsMayMerge()
		of, dup, z := w.ticket(w.impl), w.ticket(w.impl), w.ticket(w.impl)
		w.merge(w.impl, dup, of).WantStatus(t, http.StatusOK)
		w.merge(w.impl, of, z).WantStatus(t, http.StatusOK)
		for _, c := range []*apitest.Client{w.impl, w.lead} {
			r := w.unmerge(c, dup)
			if r.Status != http.StatusConflict {
				t.Errorf("%s's unmerge while %s is merged into %s: %d %s; want 409 %s", dup, of, z, r.Status, r.Body, problem.CodeMergedSince)
				continue
			}
			p := r.WantProblem(t, http.StatusConflict, problem.CodeMergedSince)
			if !strings.Contains(p.Detail, of) || !strings.Contains(p.Detail, z) || !strings.Contains(p.Fix, "Unmerge "+of) {
				t.Errorf("the refusal: %q, fix %q; want it to name %s, merged into %s, as the ticket to unmerge first", p.Detail, p.Fix, of, z)
			}
		}
		w.unmerge(w.impl, of).WantStatus(t, http.StatusOK)
		w.unmerge(w.impl, dup).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}

// TestUnmergeOnlyToOpen (R437): the unmerge is a move out of duplicate
// into an open state; a move into a closed state, along an edge a config
// draws from duplicate, is refused transition_not_allowed and returns
// nothing. Keep: red before the rule (the move passed and unmerged).
func TestUnmergeOnlyToOpen(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.setConfig(func(cfg map[string]any) {
			wf := cfg["workflow"].(map[string]any)
			wf["transitions"] = append(wf["transitions"].([]any), map[string]any{"from": []any{workflow.DuplicateState}, "to": "wont-fix"})
		})
		of, dup, third := w.ticket(w.lead), w.ticket(w.lead), w.ticket(w.lead)
		own := w.waitOn(dup, third)
		w.merge(w.lead, dup, of).WantStatus(t, http.StatusOK)
		r := w.lead.Call("ticket.transition", apitest.P{"key": dup}, body{"idempotency_key": w.key("move"), "expected_version": w.get(dup).Ticket.Version,
			"to": "wont-fix", "fields": body{"wont_fix_reason": "Not needed"}})
		if r.Status != http.StatusUnprocessableEntity {
			t.Errorf("%s's move from duplicate to wont-fix: %d %s; want 422 %s", dup, r.Status, r.Body, problem.CodeTransitionNotAllowed)
		} else {
			r.WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTransitionNotAllowed)
		}
		if got, st := w.wait(own); got != of || st != "open" {
			t.Errorf("%s's own wait is %s on %s after the move to wont-fix; want it left open on %s", dup, st, got, of)
		}
		w.Check(t)
	})
}

// TestUnmergeNoteQuestions (R437): the unmerge's note lists the questions
// its own merge closed, found by that merge's events, not those an earlier
// merge into the same ticket closed. Keep: red before (the second note
// listed both).
func TestUnmergeNoteQuestions(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		of, dup := w.ticket(w.lead), w.ticket(w.lead)
		first := w.question(w.lead, dup)
		w.merge(w.lead, dup, of).WantStatus(t, http.StatusOK)
		w.unmerge(w.lead, dup).WantStatus(t, http.StatusOK)
		second := w.question(w.lead, dup)
		w.merge(w.lead, dup, of).WantStatus(t, http.StatusOK)
		w.unmerge(w.lead, dup).WantStatus(t, http.StatusOK)
		notes := w.notes(dup)
		if len(notes) != 2 || !strings.Contains(notes[1], second) || strings.Contains(notes[1], first) {
			t.Errorf("%s's notes after two merges and unmerges: %q; want the second naming %s and not %s", dup, notes, second, first)
		}
		w.Check(t)
	})
}

// TestUnmergeChangedWaitStays (plan section 5): a moved question wait that
// closes and reopens with its question's ticket after the merge is open
// again but changed since, so the unmerge leaves it on of and its note
// names it. Keep: red with the unmerge's "unchanged since" filter off
// (the review's M2).
func TestUnmergeChangedWaitStays(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		of, dup, t2 := w.ticket(w.lead), w.ticket(w.lead), w.ticket(w.lead)
		q2 := w.question(w.lead, t2)
		var wo api.WaitAddOut
		w.lead.Call("wait.add", apitest.P{"key": dup}, body{"idempotency_key": w.key("wait"), "kind": "question", "target": q2}).
			WantStatus(t, http.StatusCreated).JSON(t, &wo)
		w.merge(w.lead, dup, of).WantStatus(t, http.StatusOK)
		w.lead.Call("ticket.transition", apitest.P{"key": t2}, body{"idempotency_key": w.key("move"), "expected_version": w.get(t2).Ticket.Version,
			"to": "wont-fix", "fields": body{"wont_fix_reason": "Not needed"}}).WantStatus(t, http.StatusOK)
		w.lead.Call("ticket.transition", apitest.P{"key": t2}, body{"idempotency_key": w.key("move"), "expected_version": w.get(t2).Ticket.Version,
			"to": "ready", "reason": "Needed after all"}).WantStatus(t, http.StatusOK)
		if on, st := w.wait(wo.Wait.ID); on != of || st != "open" {
			t.Errorf("the moved question wait is %s on %s before the unmerge; want open on %s", st, on, of)
		}
		w.unmerge(w.lead, dup).WantStatus(t, http.StatusOK)
		on, st := w.wait(wo.Wait.ID)
		if notes := w.notes(dup); on != of || st != "open" || len(notes) != 1 || !strings.Contains(notes[0], wo.Wait.ID) {
			t.Errorf("the changed wait is %s on %s after the unmerge, notes %q; want it left open on %s and named in the note", st, on, notes, of)
		}
		w.Check(t)
	})
}

// TestUnmergeReopensSatisfiedWait (R455): a wait the merge retargeted onto
// of, which of's close then satisfied, opens again on the duplicate with
// the unmerge, whose wait.reopened reaches the waiter's people, here its
// assignee pat; the note does not list it. Guard: dup_reopen.
func TestUnmergeReopensSatisfiedWait(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		of, dup, other := w.ticket(w.lead), w.ticket(w.lead), w.ticket(w.lead)
		w.lead.Call("ticket.update", apitest.P{"key": other}, body{"idempotency_key": w.key("assign"), "expected_version": w.get(other).Ticket.Version,
			"assignees": []string{"pat"}}).WantSuccess(t)
		on := w.waitOn(other, dup)
		w.merge(w.lead, dup, of).WantStatus(t, http.StatusOK)
		w.lead.Call("ticket.transition", apitest.P{"key": of}, body{"idempotency_key": w.key("move"), "expected_version": w.get(of).Ticket.Version,
			"to": "wont-fix", "fields": body{"wont_fix_reason": "Not needed"}}).WantStatus(t, http.StatusOK)
		if _, st := w.wait(on); st != "satisfied" {
			t.Fatalf("the retargeted wait %s is %s after %s's close; want satisfied", on, st, of)
		}
		w.unmerge(w.lead, dup).WantStatus(t, http.StatusOK)
		if open := w.waits(other, "open"); len(open) != 1 || open[0].ID != on || open[0].Target != dup {
			t.Errorf("%s's open waits after the unmerge: %+v; want %s open on %s again", other, open, on, dup)
		}
		if n := w.count(`SELECT COUNT(*) FROM event e JOIN event_audience a ON a.workspace_id = e.workspace_id AND a.seq = e.seq
			WHERE e.workspace_id = ? AND e.object_id = ? AND e.type = 'wait.reopened' AND a.party = ?`,
			w.WS(apitest.PA), on, "actor:"+w.ActorID("pat")); n != 1 {
			t.Errorf("pat, assigned %s, is in %d wait.reopened audiences of %s; want the unmerge's", other, n, on)
		}
		if notes := w.notes(dup); len(notes) != 1 || strings.Contains(notes[0], on) {
			t.Errorf("%s's notes after the unmerge: %q; want one, not naming the returned wait %s", dup, notes, on)
		}
		w.Check(t)
	})
}

// TestUnmergeReopensAProjectsWait (R455; guard wait_own_workflow): the same
// when the waiting ticket is a project, open by its own workflow.
func TestUnmergeReopensAProjectsWait(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		of, dup, project := w.ticket(w.lead), w.ticket(w.lead), w.ticket(w.lead)
		on := w.waitOn(project, dup)
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE ticket SET type = 'arc', state = 'building' WHERE id = ?", w.ticketID(project)); err != nil {
			t.Fatal(err)
		}
		w.merge(w.lead, dup, of).WantStatus(t, http.StatusOK)
		w.lead.Call("ticket.transition", apitest.P{"key": of}, body{"idempotency_key": w.key("move"), "expected_version": w.get(of).Ticket.Version,
			"to": "wont-fix", "fields": body{"wont_fix_reason": "Not needed"}}).WantStatus(t, http.StatusOK)
		w.unmerge(w.lead, dup).WantStatus(t, http.StatusOK)
		if open := w.waits(project, "open"); len(open) != 1 || open[0].ID != on || open[0].Target != dup {
			t.Errorf("the project's open waits after the unmerge: %+v; want %s open on %s again", open, on, dup)
		}
	})
}

// TestUnmergeAfterKeyChange (R455): the unmerge finds the ticket the
// duplicate went into by the merge event's ticket ids, so a workspace key
// changed between the merge and the unmerge does not lose it. No API
// changes a key; the test changes it in the store.
func TestUnmergeAfterKeyChange(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		of, dup, other := w.ticket(w.lead), w.ticket(w.lead), w.ticket(w.lead)
		on := w.waitOn(other, dup)
		dupID := w.ticketID(dup)
		w.merge(w.lead, dup, of).WantStatus(t, http.StatusOK)
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE workspace SET key = ? WHERE key = ?", "RK", apitest.PA); err != nil {
			t.Fatal(err)
		}
		renamed := "RK-" + number(dup)
		w.lead.Call("ticket.transition", apitest.P{"key": renamed}, body{"idempotency_key": w.key("unmerge"), "expected_version": w.get(renamed).Ticket.Version,
			"to": "ready", "reason": "Not the same failure after all"}).WantStatus(t, http.StatusOK)
		var target, state string
		w.query("SELECT target, state FROM wait WHERE id = ?", []any{on}, &target, &state)
		if target != dupID || state != "open" {
			t.Errorf("wait %s is %s on %s after the unmerge; want open on %s (%s)", on, state, target, renamed, dupID)
		}
	})
}

// TestUnmergeReopensClosedOwnWait (R458): the duplicate's own wait, which
// the merge moved onto of and of's close then cancelled ("ticket closed"),
// opens again with the unmerge and moves back to the duplicate, its mark
// cleared; the note does not list it. When of, reopened since, waits on
// the same ticket again, the wait stays cancelled on of and the note lists
// it. Guard: dup_reopen.
func TestUnmergeReopensClosedOwnWait(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		move := func(key string, to body) {
			to["idempotency_key"], to["expected_version"] = w.key("move"), w.get(key).Ticket.Version
			w.lead.Call("ticket.transition", apitest.P{"key": key}, to).WantStatus(t, http.StatusOK)
		}
		closed := func() body { return body{"to": "wont-fix", "fields": body{"wont_fix_reason": "Not needed"}} }
		of, dup, other := w.ticket(w.lead), w.ticket(w.lead), w.ticket(w.lead)
		own := w.waitOn(dup, other)
		w.merge(w.lead, dup, of).WantStatus(t, http.StatusOK)
		move(of, closed())
		if key, st := w.wait(own); key != of || st != "cancelled" {
			t.Fatalf("%s's own wait %s is %s on %s after %s's close; want cancelled on %s", dup, own, st, key, of, of)
		}
		w.unmerge(w.lead, dup).WantStatus(t, http.StatusOK)
		if open := w.waits(dup, "open"); len(open) != 1 || open[0].ID != own || open[0].Target != other {
			t.Errorf("%s's open waits after the unmerge: %+v; want %s open on %s again", dup, open, own, other)
		}
		if n := w.count("SELECT COUNT(*) FROM wait WHERE id = ? AND moved_from IS NULL AND moved_seq IS NULL", own); n != 1 {
			t.Errorf("wait %s keeps the merge's mark after the unmerge returned it", own)
		}
		if n := w.count("SELECT COUNT(*) FROM event WHERE workspace_id = ? AND object_id = ? AND type = 'wait.reopened'", w.WS(apitest.PA), own); n != 1 {
			t.Errorf("wait %s has %d wait.reopened events; want the unmerge's", own, n)
		}
		if notes := w.notes(dup); len(notes) != 1 || strings.Contains(notes[0], own) {
			t.Errorf("%s's notes after the unmerge: %q; want one, not naming the returned wait %s", dup, notes, own)
		}
		of2, dup2 := w.ticket(w.lead), w.ticket(w.lead)
		kept := w.waitOn(dup2, other)
		w.merge(w.lead, dup2, of2).WantStatus(t, http.StatusOK)
		move(of2, closed())
		move(of2, body{"to": "ready", "reason": "Needed after all"})
		w.waitOn(of2, other)
		w.unmerge(w.lead, dup2).WantStatus(t, http.StatusOK)
		if key, st := w.wait(kept); key != of2 || st != "cancelled" {
			t.Errorf("%s's own wait %s is %s on %s after the unmerge, with %s waiting on %s again; want cancelled on %s", dup2, kept, st, key, of2, other, of2)
		}
		if notes := w.notes(dup2); len(notes) != 1 || !strings.Contains(notes[0], kept) {
			t.Errorf("%s's notes after the unmerge: %q; want one naming the wait %s left on %s", dup2, notes, kept, of2)
		}
		w.Check(t)
	})
}

// TestMergedSinceCurrentKey (R458): merged_since names the ticket of went
// into by its current key, so a workspace key changed since the merges
// reads as it is now. No API changes a key; the test changes it in the
// store.
func TestMergedSinceCurrentKey(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		of, dup, z := w.ticket(w.lead), w.ticket(w.lead), w.ticket(w.lead)
		w.merge(w.lead, dup, of).WantStatus(t, http.StatusOK)
		w.merge(w.lead, of, z).WantStatus(t, http.StatusOK)
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE workspace SET key = ? WHERE key = ?", "RK", apitest.PA); err != nil {
			t.Fatal(err)
		}
		renamed := "RK-" + number(dup)
		p := w.lead.Call("ticket.transition", apitest.P{"key": renamed}, body{"idempotency_key": w.key("unmerge"), "expected_version": w.get(renamed).Ticket.Version,
			"to": "ready", "reason": "Not the same failure after all"}).WantProblem(t, http.StatusConflict, problem.CodeMergedSince)
		if want := "merged into RK-" + number(z); !strings.Contains(p.Detail, want) || strings.Contains(p.Detail, apitest.PA+"-") {
			t.Errorf("the refusal: %q; want it to say %q, every key as it is now", p.Detail, want)
		}
	})
}
