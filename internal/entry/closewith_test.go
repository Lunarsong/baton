package entry_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/wait"
)

// move moves ticket key to state to as c, which must succeed, with the
// fields the Basic workflow asks of a close and a reopen.
func (w *world) move(c *apitest.Client, key, to string) api.TicketTransitionOut {
	w.t.Helper()
	var tk api.TicketGetOut
	w.lead.Call("ticket.get", apitest.P{"key": key}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &tk)
	b := body{"expected_version": tk.Ticket.Version, "to": to}
	switch to {
	case "wont-fix":
		b["fields"] = body{"wont_fix_reason": "Duplicate of an earlier ticket"}
	case "ready":
		b["reason"] = "Reopened for more work"
	}
	var out api.TicketTransitionOut
	c.Call("ticket.transition", apitest.P{"key": key}, b).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	return out
}

// answerCount is c's needs.get Answer count.
func answerCount(t *testing.T, c *apitest.Client) int {
	t.Helper()
	var out api.NeedsGetOut
	c.CallQuery("needs.get", nil, url.Values{"fields": {"counts"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
	return out.Counts.Answer
}

// TestQuestionsCloseWithTheTicket: a move into a closed state closes the
// ticket's open questions, "closed" with why closed naming who moved it;
// the move's reply lists them; they leave Waiting on you. A reopen opens exactly
// those again, not one withdrawn before, and a second close and reopen do
// the same (R209, BAT-54). Guard: question_close_with_ticket.
func TestQuestionsCloseWithTheTicket(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		key := w.ticket(w.lead, apitest.PA)
		toLead := w.question(impl, key, "lead", "Run the export for October and tell me when it is done.")
		toImpl := w.question(w.lead, key, "impl-1", "What is the exact command?")
		gone := w.question(impl, key, "lead", "Which month first?")
		w.set(impl, key, gone.ID, body{"state": "withdrawn", "expected_version": gone.Version}).WantStatus(t, http.StatusOK)
		if n := answerCount(t, w.lead); n != 1 {
			t.Fatalf("lead's Answer count before the close: %d; want 1", n)
		}
		// Waits on toLead: one from its own ticket, one from another. Both
		// close with the question and reopen with it (R209).
		other := w.ticket(w.lead, apitest.PA)
		waits := map[string]string{}
		for _, tk := range []string{key, other} {
			var ack api.WaitAddOut
			impl.Call("wait.add", apitest.P{"key": tk}, body{"idempotency_key": w.key("qw"), "kind": "question", "target": toLead.ID}).
				WantStatus(t, http.StatusCreated).JSON(t, &ack)
			waits[tk] = ack.Wait.ID
		}
		waitState := func(tk string) api.WaitView {
			t.Helper()
			var out api.WaitGetOut
			w.lead.Call("wait.get", apitest.P{"key": tk, "id": waits[tk]}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			return out.Wait
		}
		waitRow := func(tk string) api.WaitRow {
			t.Helper()
			var out api.WaitListOut
			w.lead.CallQuery("wait.list", apitest.P{"key": tk}, url.Values{"state": {"all"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			for _, r := range out.Waits {
				if r.ID == waits[tk] {
					return r
				}
			}
			t.Fatalf("wait.list of %s: no row %s", tk, waits[tk])
			return api.WaitRow{}
		}

		closed := map[string]int64{}
		for round := 1; round <= 2; round++ {
			out := w.move(w.lead, key, "wont-fix")
			// The waits' ids share the reply's budget, so the questions'
			// ids may be cut; the count stays.
			want := []string{toLead.ID, toImpl.ID}
			if out.Questions == nil || out.Questions.Count != 2 || len(out.Questions.IDs) > 2 ||
				strings.Join(out.Questions.IDs, ",") != strings.Join(want[:len(out.Questions.IDs)], ",") {
				t.Fatalf("round %d, the close's reply: questions %+v; want %s and %s", round, out.Questions, toLead.ID, toImpl.ID)
			}
			// They close oldest first, each by an event of its own.
			var last string
			if err := w.Store().R.QueryRowContext(context.Background(), "SELECT object_id FROM event WHERE type = 'entry.state_set' ORDER BY seq DESC LIMIT 1").Scan(&last); err != nil || last != toImpl.ID {
				t.Errorf("round %d, the last question closed: %s, %v; want the newer, %s", round, last, err, toImpl.ID)
			}
			for _, id := range []string{toLead.ID, toImpl.ID} {
				g := w.get(w.lead, key, id)
				if g.State != api.EntryClosed || g.Why == nil || g.Why.Reason != "closed" || g.Why.Actor != "lead" || g.Why.State != "wont-fix" || g.Reason != "" {
					t.Errorf("round %d, after the close %s: state %s, why %+v, reason %q; want closed by lead's move to wont-fix, no reason", round, id, g.State, g.Why, g.Reason)
				}
			}
			for tk := range waits {
				// It reads as closed with the ticket, never as answered,
				// in wait.get and in wait.list's row (R209).
				v := waitState(tk)
				if v.State == "open" || v.ClosedWhy != wait.ClosedWithTicket || v.ClosesWhen != "" {
					t.Errorf("round %d, after the close, %s's wait on the question: %s, closed_why %q, closes_when %q; want closed, %q", round, tk, v.State, v.ClosedWhy, v.ClosesWhen, wait.ClosedWithTicket)
				}
				if v.Closed == nil || v.Closed.Seq <= closed[tk] {
					t.Fatalf("round %d, %s's wait closed %+v; want this round's close, past %d", round, tk, v.Closed, closed[tk])
				}
				closed[tk] = v.Closed.Seq
				if r := waitRow(tk); r.ClosedWhy != wait.ClosedWithTicket {
					t.Errorf("round %d, after the close, %s's wait.list row: %+v; want closed_why %q", round, tk, r, wait.ClosedWithTicket)
				}
			}
			if l := w.list(w.lead, key, query("state", "closed")); len(l.Entries) != 2 {
				t.Errorf("round %d, entry.list state=closed: %v", round, ids(l.Entries))
			}
			if n := answerCount(t, w.lead); n != 0 {
				t.Errorf("round %d, lead's Answer count after the close: %d; want 0", round, n)
			}

			out = w.move(w.lead, key, "ready")
			if out.Questions == nil || out.Questions.Count != 2 {
				t.Fatalf("round %d, the reopen's reply: questions %+v; want 2", round, out.Questions)
			}
			for _, id := range []string{toLead.ID, toImpl.ID} {
				if g := w.get(w.lead, key, id); g.State != api.EntryOpen || g.Why != nil || g.Closed != nil {
					t.Errorf("round %d, after the reopen %s: state %s, why %+v, closed %+v; want open", round, id, g.State, g.Why, g.Closed)
				}
			}
			for tk := range waits {
				if v := waitState(tk); v.State != "open" || v.ClosedWhy != "" || !strings.Contains(v.ClosesWhen, "answered") {
					t.Errorf("round %d, after the reopen, %s's wait on the question: %s (%s), closed_why %q, closes_when %q; want open again", round, tk, v.State, v.CancelReason, v.ClosedWhy, v.ClosesWhen)
				}
			}
			if g := w.get(w.lead, key, gone.ID); g.State != api.EntryWithdrawn {
				t.Errorf("round %d, the withdrawn question after the reopen: %s", round, g.State)
			}
			if n := answerCount(t, w.lead); n != 1 {
				t.Errorf("round %d, lead's Answer count after the reopen: %d; want 1", round, n)
			}
			// Open again, a question wakes the one it is asked of, but not
			// lead, who opened it.
			for c, want := range map[*apitest.Client][]string{impl: {toImpl.ID}, w.lead: nil} {
				var page api.EventReadOut
				c.CallQuery("event.read", apitest.P{"ws": apitest.PA}, url.Values{"after": {fmt.Sprint(out.EventSeq)}, "addressed_to": {"me"},
					"types": {"entry.state_set"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &page)
				var got []string
				for _, e := range page.Events {
					got = append(got, e.Object)
				}
				if !slices.Equal(got, want) {
					t.Errorf("round %d, after the reopen the addressed read has the questions %v; want %v", round, got, want)
				}
			}
		}
		w.Check(t)
		// An answer closes the waits by their condition: no closed_why.
		w.answer(w.lead, key, toLead.ID, "Done: the October export is in the shared folder.")
		for tk := range waits {
			if v, r := waitState(tk), waitRow(tk); v.State != "satisfied" || v.ClosedWhy != "" || r.ClosedWhy != "" {
				t.Errorf("after the answer, %s's wait: %s, closed_why %q, row %+v; want satisfied by the answer", tk, v.State, v.ClosedWhy, r)
			}
		}
		// The answer's ticket ends at the command's latest event, the
		// wait it satisfied, so the audit holds. Guard: answer_touch_latest.
		w.Check(t)
	})
}
