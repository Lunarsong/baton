package needs_test

import (
	"net/http"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestNewsOfAnotherSessionsAnswer (BAT-319): the session of an
// agent that asked a question that names no one is told by needs.get when
// another session of the agent answers it, as when a person does: in its
// news, and as an answered row of You asked. The session that answered is
// told nothing of its own answer.
func TestNewsOfAnotherSessionsAnswer(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		two, three := w.impl.SecondSession(t, "implementer"), w.impl.SecondSession(t, "implementer")
		tk := w.ticket(apitest.PA, "Totals on the receipt")
		for _, by := range []*apitest.Client{w.lead, two} {
			var q, a api.EntryAppendOut
			w.impl.Call("entry.append", apitest.P{"key": tk}, body{"idempotency_key": w.key("q"), "type": "question", "body": "Which total?"}).
				WantStatus(t, http.StatusCreated).JSON(t, &q)
			start := here(t, w, apitest.PA)
			by.Call("entry.append", apitest.P{"key": tk}, body{"idempotency_key": w.key("a"), "type": "answer", "body": "The one with tax.",
				"fields": body{"target": q.Entry.ID}}).WantStatus(t, http.StatusCreated).JSON(t, &a)
			if a.Entry.QuestionState != api.EntryAnswered {
				t.Fatalf("answered by %s: the question is %s", by.Handle, a.Entry.QuestionState)
			}
			wantTold(t, "the session that asked, answered by "+by.Handle, news(t, w.impl, start), "question_answered "+tk)
			row := ""
			for _, s := range needs(t, w.impl, nil).Sections {
				for _, r := range s.Asked {
					if r.Object == q.Entry.ID {
						row = r.State
					}
				}
			}
			if row != api.EntryAnswered {
				t.Errorf("answered by %s: You asked of the session that asked has the question as %q", by.Handle, row)
			}
			if by == two {
				wantTold(t, "the session that answered", news(t, two, start))
				wantTold(t, "a third session", news(t, three, start))
			}
		}
	})
}

// TestSiblingAnswerInYouAsked (BAT-319): You asked has the answer of
// another session of the agent for the session that asked alone, whether
// it answered or marked an entry as the answer, and until that session
// writes on the ticket. What the session that asked marked itself, and a
// question to somebody, tell it nothing.
func TestSiblingAnswerInYouAsked(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		two, three := w.impl.SecondSession(t, "implementer"), w.impl.SecondSession(t, "implementer")
		tk := w.ticket(apitest.PA, "Totals on the receipt")
		ask := func(fields body) (q api.EntryAppendOut) {
			b := body{"idempotency_key": w.key("q"), "type": "question", "body": "Which total?"}
			if fields != nil {
				b["fields"] = fields
			}
			w.impl.Call("entry.append", apitest.P{"key": tk}, b).WantStatus(t, http.StatusCreated).JSON(t, &q)
			return q
		}
		add := func(by *apitest.Client, typ string, fields body) string {
			b := body{"idempotency_key": w.key("w"), "type": typ, "body": "The one with tax."}
			if fields != nil {
				b["fields"] = fields
			}
			var out api.EntryAppendOut
			by.Call("entry.append", apitest.P{"key": tk}, b).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Entry.ID
		}
		mark := func(by *apitest.Client, q api.EntryAppendOut, answer string) {
			by.Call("entry.set_state", apitest.P{"key": tk, "id": q.Entry.ID}, body{"idempotency_key": w.key("m"), "expected_version": q.Entry.Version,
				"state": api.EntryAnswered, "answer": answer}).WantStatus(t, http.StatusOK)
		}
		row := func(c *apitest.Client, q api.EntryAppendOut) string {
			for _, s := range needs(t, c, nil).Sections {
				for _, r := range s.Asked {
					if r.Object == q.Entry.ID {
						return r.State
					}
				}
			}
			return ""
		}
		want := func(what string, q api.EntryAppendOut, start string, told bool) {
			t.Helper()
			state, rows := "", []string{}
			if told {
				state, rows = api.EntryAnswered, []string{"question_answered " + tk}
			}
			if got := row(w.impl, q); got != state {
				t.Errorf("%s: You asked of the session that asked has it as %q, want %q", what, got, state)
			}
			wantTold(t, what+", the session that asked", news(t, w.impl, start), rows...)
			for _, c := range []*apitest.Client{two, three} {
				if got := row(c, q); got != "" {
					t.Errorf("%s: You asked of another session of the agent has it as %q", what, got)
				}
				wantTold(t, what+", another session", news(t, c, start))
			}
		}

		q := ask(nil)
		start := here(t, w, apitest.PA)
		add(two, "answer", body{"target": q.Entry.ID})
		want("answered by the second session", q, start, true)
		w.Clock.Advance(time.Minute)
		add(two, "note", nil)
		want("and the second session wrote again", q, start, true)
		add(w.impl, "note", nil)
		if got := row(w.impl, q); got != "" {
			t.Errorf("You asked after the session that asked wrote on the ticket has the question as %q", got)
		}

		q = ask(nil)
		start = here(t, w, apitest.PA)
		mark(two, q, add(three, "status", nil))
		want("marked by the second session with the third's", q, start, true)

		q = ask(nil)
		start = here(t, w, apitest.PA)
		mark(w.impl, q, add(two, "status", nil))
		want("marked by the session that asked", q, start, false)

		q = ask(body{"addressee": apitest.LeadHandle})
		start = here(t, w, apitest.PA)
		add(two, "answer", body{"target": q.Entry.ID})
		wantTold(t, "a question to lead, the second session wrote under it", news(t, w.impl, start))
		mark(two, q, add(w.lead, "status", nil))
		want("a question to lead marked by the second session", q, start, false)

		// A person signed in twice is one asker: their own answer from
		// another sign-in is no news to them.
		pat := w.Human("pat", apitest.Member, apitest.PA)
		pat.Call("entry.append", apitest.P{"key": tk}, body{"idempotency_key": w.key("q"), "type": "question", "body": "Which total?"}).
			WantStatus(t, http.StatusCreated).JSON(t, &q)
		start = here(t, w, apitest.PA)
		add(pat, "answer", body{"target": q.Entry.ID})
		var reset api.PersonResetLinkOut
		w.lead.Call("person.reset_link", apitest.P{"handle": "pat"}, nil).WantStatus(t, http.StatusCreated).JSON(t, &reset)
		const pw = "a-new-password-for-pat"
		again := w.SignedIn(w.Anonymous().WithToken(apitest.LinkToken(reset.ResetLink)).Call("password.link_accept", nil,
			body{"password": pw}).WantSuccess(t), "pat", pw)
		var here string
		again.Call("entry.append", apitest.P{"key": tk}, body{"idempotency_key": w.key("n"), "type": "note", "body": "Here again."}).WantStatus(t, http.StatusCreated)
		if err := w.Store().R.QueryRowContext(t.Context(), "SELECT author_session_id FROM entry WHERE body = 'Here again.'").Scan(&here); err != nil {
			t.Fatal(err)
		}
		w.exec("UPDATE entry SET author_session_id = ? WHERE id = ?", here, q.Entry.ID)
		if here == "" {
			t.Fatal("a person's entry names no sign-in")
		}
		wantTold(t, "a person signed in twice, of their own answer", news(t, again, start))
	})
}
