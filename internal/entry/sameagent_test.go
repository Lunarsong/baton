package entry_test

import (
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestQuestionAnsweredByAgentsOtherSession (BAT-315): two sessions work under
// one agent, and one answers what the other asked naming no one: its answer
// closes the question, which waits on nobody then, and the asker may mark
// another so answered with a status the other session wrote. What the asking
// session writes itself answers nothing, a question that names a person
// waits for that person, and a person's own words answer their question from
// no session. Guard: other_session.
func TestQuestionAnsweredByAgentsOtherSession(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		coord := w.Agent("coord-1", "box-k", "coordinator")
		one := w.Agent("impl-1", "box-a", "implementer")
		two := one.SecondSession(t, "implementer")
		key := w.ticket(w.lead, apitest.PA)
		state := func(id string) string { t.Helper(); return w.get(w.lead, key, id).State }

		q := w.question(one, key, "", "Which currency does the export use?")
		if got := w.waitsOn(q.ID, "coord-1"); got["coord-1"] != api.AskedCoordinator {
			t.Fatalf("before an answer the question waits on %v", got)
		}
		mine := w.answer(one, key, q.ID, "Perhaps the shop's.")
		if s := state(q.ID); s != api.EntryOpen {
			t.Errorf("after an answer from the session that asked, the question is %s", s)
		}
		p := w.set(one, key, q.ID, body{"state": "answered", "answer": mine.ID}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		if p.Field != "answer" || !strings.Contains(p.Fix, "withdraw") {
			t.Errorf("marked with the asking session's own words: field %q, fix %q", p.Field, p.Fix)
		}
		w.answer(two, key, q.ID, "The shop's own, export/money.go:12.")
		if s := state(q.ID); s != api.EntryAnswered {
			t.Errorf("after the other session's answer the question is %s", s)
		}
		if got := w.waitsOn(q.ID, "coord-1", "lead"); len(got) != 0 {
			t.Errorf("answered, it still waits on %v", got)
		}

		// Marked by the asker, or by anyone it asks, with what the other
		// session wrote.
		for _, by := range []*apitest.Client{one, coord} {
			q = w.question(one, key, "", "Which rounding does it use?")
			said := w.add(two, key, body{"type": "status", "body": "It rounds half to even, as the bank does."})
			w.set(by, key, q.ID, body{"state": "answered", "answer": said.ID}).WantStatus(t, http.StatusOK)
		}

		// A question to a person is theirs, whichever session of the agent
		// writes under it.
		q = w.question(one, key, "lead", "May the old export go?")
		said := w.answer(two, key, q.ID, "I think so.")
		if s := state(q.ID); s != api.EntryOpen {
			t.Errorf("a question to lead after the other session's answer: %s", s)
		}
		w.set(one, key, q.ID, body{"state": "answered", "answer": said.ID}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)

		// A person signed in again is the same person.
		pat := w.Human("pat", apitest.Member, apitest.PA)
		q = w.question(pat, key, "", "Do we need the export at all?")
		var reset api.PersonResetLinkOut
		w.lead.Call("person.reset_link", apitest.P{"handle": "pat"}, nil).WantStatus(t, http.StatusCreated).JSON(t, &reset)
		const pw = "a-new-password-for-pat"
		again := w.SignedIn(w.Anonymous().WithToken(apitest.LinkToken(reset.ResetLink)).Call("password.link_accept", nil,
			body{"password": pw}).WantSuccess(t), "pat", pw)
		w.answer(again, key, q.ID, "Yes, finance reads it.")
		if s := state(q.ID); s != api.EntryOpen {
			t.Errorf("a person's question after their own answer from another sign-in: %s", s)
		}
		w.Check(t)
	})
}
