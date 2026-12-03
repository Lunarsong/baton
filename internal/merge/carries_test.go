package merge_test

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

// link adds a link to key as the lead.
func (w *world) link(key string, b body) {
	w.t.Helper()
	b["idempotency_key"] = w.key("link")
	w.lead.Call("link.add", apitest.P{"key": key}, b).WantStatus(w.t, http.StatusCreated)
}

// decide raises a decision about key, asked of pat, and with answer pat
// answers it, so it is in force with its entry on key. It returns its key.
func (w *world) decide(key string, answer bool) string {
	w.t.Helper()
	var raised api.DecisionRaiseOut
	w.lead.Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("raise"), "kind": "technical", "addressee": "pat",
		"question": "With a discount code and a gift card, which applies first?", "fields": body{"about": []string{key}},
		"options": []any{body{"key": "A", "label": "Discount first", "explanation": "Code, then gift card.", "trade_off": "Matches the terms page"},
			body{"key": "B", "label": "Gift card first", "explanation": "Gift card, then code.", "trade_off": "Simpler"}},
		"recommendation": body{"option": "A", "reason": "Matches the terms; smallest change."}}).WantStatus(w.t, http.StatusCreated).JSON(w.t, &raised)
	if answer {
		var d api.DecisionGetOut
		w.lead.Call("decision.get", apitest.P{"key": raised.Decision.Key}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &d)
		w.pat.Call("decision.answer", apitest.P{"key": raised.Decision.Key}, body{"expected_version": d.Decision.Version, "kind": "option",
			"option": "A", "idempotency_key": w.key("answer")}).WantStatus(w.t, http.StatusCreated)
	}
	return raised.Decision.Key
}

// count runs a COUNT query.
func (w *world) count(q string, args ...any) int {
	w.t.Helper()
	var n int
	w.query(q, args, &n)
	return n
}

// ticketID is key's ticket id in PA.
func (w *world) ticketID(key string) string {
	w.t.Helper()
	var id string
	w.query("SELECT id FROM ticket WHERE workspace_id = ? AND number = ?", []any{w.WS(apitest.PA), number(key)}, &id)
	return id
}

// notes are the bodies of key's note entries, oldest first.
func (w *world) notes(key string) []string {
	w.t.Helper()
	rows, err := w.Store().R.QueryContext(context.Background(), "SELECT body FROM entry WHERE ticket_id = ? AND type = 'note' ORDER BY created_seq",
		w.ticketID(key))
	if err != nil {
		w.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var b string
		if err := rows.Scan(&b); err != nil {
			w.t.Fatal(err)
		}
		out = append(out, b)
	}
	return out
}

// TestMergeCarries: a merge cancels the waits between the two tickets,
// moves the duplicate's own wait and open item to the ticket it goes into,
// closes its open question and lists it, with its addressee, in one note
// there; the decisions about it become about the other ticket, one in
// force writing its entry there byte for byte; its child is re-parented,
// its relates-to and external links and signal rows copied, and a
// duplicates link added; and it is refused dependency_cycle where a
// retarget would close a cycle. Guards: dup_pair_waits, dup_waits_move,
// dup_items, dup_questions_close, dup_decision_about, dup_cycle.
func TestMergeCarries(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		of, dup, third := w.ticket(w.lead), w.ticket(w.lead), w.ticket(w.lead)
		pair := w.waitOn(of, dup)
		own := w.waitOn(dup, third)
		it := w.addItem(dup, "Totals round per line")
		q := w.question(w.lead, dup)
		child := w.ticket(w.lead)
		w.link(child, body{"kind": "child-of", "target": dup})
		w.link(dup, body{"kind": "relates-to", "target": third})
		w.link(dup, body{"kind": "external", "url": "https://git.example.org/acme/shop/pull/88"})
		open, held := w.decide(dup, false), w.decide(dup, true)
		if _, err := w.Store().W.ExecContext(context.Background(), `INSERT INTO ticket_signal (workspace_id, ticket_id, kind, value, source, source_id)
			VALUES (?, ?, 'path', 'checkout/totals.go', 'field', 'summary')`, w.WS(apitest.PA), w.ticketID(dup)); err != nil {
			t.Fatal(err)
		}
		var out api.TicketMarkDuplicateOut
		w.merge(w.lead, dup, of).WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.Waits != 2 || out.Items != 1 || out.Questions != 1 || out.Children != 1 {
			t.Errorf("the reply: %+v; want 2 waits, 1 item, 1 question, 1 child", out)
		}
		if _, st := w.wait(pair); st != "cancelled" {
			t.Errorf("the pair's wait %s is %s after the merge; want cancelled", pair, st)
		}
		if got, st := w.wait(own); got != of || st != "open" {
			t.Errorf("%s's own wait is %s on %s after the merge; want open on %s", dup, st, got, of)
		}
		if got := w.item(it); got != of {
			t.Errorf("%s's open item is on %s after the merge; want %s", dup, got, of)
		}
		var st string
		w.query("SELECT state FROM entry WHERE id = ?", []any{q}, &st)
		if st != "closed" {
			t.Errorf("%s's question is %s after the merge; want closed", dup, st)
		}
		if notes := w.notes(of); len(notes) != 1 || !strings.Contains(notes[0], "(/t/"+dup+"#entry-"+q+") to pat") {
			t.Errorf("%s's notes after the merge: %q; want one linking the question %s on %s, to pat", of, notes, q, dup)
		}
		for _, d := range []string{open, held} {
			about := w.count(`SELECT COUNT(*) FROM decision_about a JOIN decision d ON d.workspace_id = a.workspace_id AND d.id = a.decision_id
				WHERE d.workspace_id = ? AND d.number = ? AND a.ticket_id = ?`, w.WS(apitest.PA), strings.TrimPrefix(number(d), "D"), w.ticketID(of))
			if about != 1 {
				t.Errorf("decision %s is about %s %d times after the merge; want once", d, of, about)
			}
		}
		var dupBody, ofBody string
		w.query("SELECT body FROM entry WHERE ticket_id = ? AND type = 'decision' AND state = 'current'", []any{w.ticketID(dup)}, &dupBody)
		w.query("SELECT COALESCE(MAX(body), '') FROM entry WHERE ticket_id = ? AND type = 'decision' AND state = 'current'", []any{w.ticketID(of)}, &ofBody)
		if n := w.count("SELECT COUNT(*) FROM entry WHERE ticket_id = ? AND type = 'decision' AND state = 'current'", w.ticketID(of)); n != 1 || ofBody != dupBody {
			t.Errorf("%s has %d decision entries after the merge, %q; want one, %s's, %q", of, n, ofBody, dup, dupBody)
		}
		var parent string
		w.query("SELECT COALESCE(parent_id, '') FROM ticket WHERE id = ?", []any{w.ticketID(child)}, &parent)
		if parent != w.ticketID(of) {
			t.Errorf("%s's parent after the merge is %s; want %s", child, parent, of)
		}
		ofID := w.ticketID(of)
		if n := w.count("SELECT COUNT(*) FROM link WHERE ticket_id = ? AND kind IN ('relates-to', 'external') AND removed_at IS NULL", ofID); n != 2 {
			t.Errorf("%s has %d relates-to and external links after the merge; want the 2 copied", of, n)
		}
		if n := w.count("SELECT COUNT(*) FROM link WHERE ticket_id = ? AND kind = 'duplicates' AND target_ticket_id = ? AND removed_at IS NULL",
			w.ticketID(dup), ofID); n != 1 {
			t.Errorf("%s has %d duplicates links to %s after the merge; want 1", dup, n, of)
		}
		if n := w.count("SELECT COUNT(*) FROM ticket_signal WHERE ticket_id = ? AND source = ? AND source_id = ?", ofID, api.SignalFromMerge,
			w.ticketID(dup)); n != 1 {
			t.Errorf("%s has %d signal rows from %s after the merge; want 1", of, n, dup)
		}
		w.Check(t)

		// x waits on y; merging y into z, which waits on x, would make x
		// and z wait on each other.
		x, y, z := w.ticket(w.lead), w.ticket(w.lead), w.ticket(w.lead)
		w.waitOn(x, y)
		w.waitOn(z, x)
		w.merge(w.lead, y, z).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeDependencyCycle)
		w.Check(t)
	})
}

// TestMergeDecisionBlocks (R437): a decision about the duplicate and
// blocking it becomes about the ticket it goes into and blocks it. Keep:
// red before (the wait moved, so the decision was not made about of).
func TestMergeDecisionBlocks(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		of, dup := w.ticket(w.lead), w.ticket(w.lead)
		var d api.DecisionRaiseOut
		w.lead.Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("raise"), "kind": "technical", "addressee": "pat",
			"question": "With a discount code and a gift card, which applies first?",
			"options": []any{body{"key": "A", "label": "Discount first", "explanation": "Code, then gift card.", "trade_off": "Matches the terms page"},
				body{"key": "B", "label": "Gift card first", "explanation": "Gift card, then code.", "trade_off": "Simpler"}},
			"recommendation": body{"option": "A", "reason": "Matches the terms; smallest change."},
			"fields":         body{"about": []string{dup}, "blocks": []string{dup}}}).WantStatus(t, http.StatusCreated).JSON(t, &d)
		w.merge(w.lead, dup, of).WantStatus(t, http.StatusOK)
		about := w.count(`SELECT COUNT(*) FROM decision_about a JOIN decision d ON d.workspace_id = a.workspace_id AND d.id = a.decision_id
			WHERE d.workspace_id = ? AND d.number = ? AND a.ticket_id = ?`, w.WS(apitest.PA), strings.TrimPrefix(number(d.Decision.Key), "D"), w.ticketID(of))
		blocks := w.count("SELECT COUNT(*) FROM wait WHERE ticket_id = ? AND kind = 'decision' AND state = 'open'", w.ticketID(of))
		if about != 1 || blocks != 1 {
			t.Errorf("decision %s after the merge: about %s %d times, blocking it with %d open waits; want once each", d.Decision.Key, of, about, blocks)
		}
		w.Check(t)
	})
}

// TestMergeMoveCycle: dup waits on x and x waits on of, so moving dup's
// wait onto of would make of and x wait on each other: the merge is
// refused dependency_cycle by MoveOwn's check. Keep: red with that check
// off (the review's M1).
func TestMergeMoveCycle(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		of, dup, x := w.ticket(w.lead), w.ticket(w.lead), w.ticket(w.lead)
		w.waitOn(dup, x)
		w.waitOn(x, of)
		w.merge(w.lead, dup, of).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeDependencyCycle)
		w.Check(t)
	})
}
