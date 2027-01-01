package needs_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
)

// send is c's answer to question q, naming the words read unless "".
func (w asks) send(c *apitest.Client, q, read, text, key string) *apitest.Response {
	f := body{"target": q}
	if read != "" {
		f["as_read"] = read
	}
	return c.Call("entry.append", apitest.P{"key": w.key}, body{"idempotency_key": key, "type": "answer", "body": text, "fields": f})
}

// given is what c reads of the words that entry id was given to, which
// entry.get and the ticket's entries say alike; nil when they are those
// that hold.
func (w asks) given(c *apitest.Client, id string) *api.CorrectionLine {
	w.t.Helper()
	var one struct {
		Entry struct {
			GivenTo *api.CorrectionLine `json:"given_to"`
		} `json:"entry"`
	}
	c.Call("entry.get", apitest.P{"key": w.key, "id": id}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &one)
	var list struct {
		Entries []struct {
			ID      string              `json:"id"`
			GivenTo *api.CorrectionLine `json:"given_to"`
		} `json:"entries"`
	}
	c.CallQuery("entry.list", apitest.P{"key": w.key}, url.Values{"state": {"all"}}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &list)
	for _, e := range list.Entries {
		if e.ID != id {
			continue
		}
		if a, b := jsonText(w.t, one.Entry.GivenTo), jsonText(w.t, e.GivenTo); a != b {
			w.t.Fatalf("entry.get says %s was given to %s, the list to %s", id, a, b)
		}
		return one.Entry.GivenTo
	}
	w.t.Fatalf("the ticket's entries lack %s", id)
	return nil
}

func jsonText(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestAnswerToOldWords (BAT-326; guard answer_given_to): an answer that
// names no words is taken, and says to which it was given once others hold,
// where the asker reads it too.
func TestAnswerToOldWords(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := asks{newWorld(t, engine), ""}
		w.key = w.ticket(apitest.PA, "The monthly report")
		q := w.add(w.lead, "question", "Shall I send it on Tuesday?", body{"addressee": "pat"})
		yes := w.add(w.pat, "answer", "Yes, do.", body{"target": q})
		if g := w.given(w.lead, yes); g != nil {
			t.Fatalf("an answer to the words that hold says it was given to %+v", g)
		}
		fix := w.correct(w.lead, q, "I mean Thursday.")
		if g := w.given(w.lead, yes); g == nil || g.ID != q || g.Excerpt != "Shall I send it on Tuesday?" {
			t.Fatalf("the answer says it was given to %+v; want the question's own words", g)
		}
		// Its line of the question has the words that hold, which an answer without given_to was given to.
		var list api.EntryListOut
		w.lead.CallQuery("entry.list", apitest.P{"key": w.key}, url.Values{"replies": {"true"}, "type": {"answer"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		if len(list.Answering) != 1 || list.Answering[0].Correction == nil || list.Answering[0].Correction.ID != fix || list.Answering[0].Correction.Excerpt != "I mean Thursday." {
			t.Fatalf("what the answer answers: %+v; want the question with its correction %s", list.Answering, fix)
		}
	})
}

// TestNoteAnswersTwo (BAT-326; guard answer_given_to): a note that two
// questions were marked answered with says to which words it was given in the
// row of each that was corrected since, and on the ticket.
func TestNoteAnswersTwo(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := asks{newWorld(t, engine), ""}
		w.key = w.ticket(apitest.PA, "The monthly report")
		var q [2]string
		for i, text := range []string{"Shall I send it on Tuesday?", "And the invoice on Monday?"} {
			q[i] = w.add(w.lead, "question", text, body{"addressee": "pat"})
		}
		note := w.add(w.pat, "note", "Yes to both.", nil)
		for _, id := range q {
			w.pat.Call("entry.set_state", apitest.P{"key": w.key, "id": id}, body{"expected_version": 1, "state": "answered", "answer": note, "as_read": id}).WantStatus(t, http.StatusOK)
		}
		want := func(when string, ticket string, asked ...string) {
			t.Helper()
			if g := w.given(w.lead, note); g == nil || g.Excerpt != ticket {
				t.Errorf("%s: on the ticket, the note was given to %+v; want %q", when, g, ticket)
			}
			for i, text := range asked {
				r, _, _ := w.row(w.lead, api.SectionAsked, q[i])
				got := ""
				if r.Answer != nil && r.Answer.GivenTo != nil {
					got = r.Answer.GivenTo.Text
				}
				if got != text {
					t.Errorf("%s: question %d's answer was given to %q; want %q", when, i+1, got, text)
				}
			}
		}
		fix := w.correct(w.impl, q[1], "And the invoice on Sunday?")
		want("the second corrected", "And the invoice on Monday?", "", "And the invoice on Monday?")
		w.correct(w.impl, q[0], "On Thursday?")
		want("both corrected", "Shall I send it on Tuesday?", "Shall I send it on Tuesday?", "And the invoice on Monday?")
		w.set(w.impl, fix, "withdrawn", nil)
		want("the second's taken back", "Shall I send it on Tuesday?", "Shall I send it on Tuesday?", "")
		// Corrected, the note's row has the words of its correction, written to those that hold; the note itself stays as it was.
		w.correct(w.pat, note, "No, neither.")
		want("the note corrected", "Shall I send it on Tuesday?", "", "")
	})
}

// refused fails unless r says that the question was corrected and that the
// words of entry id hold, which begin with words.
func (w asks) refused(when string, r *apitest.Response, id, words string) {
	w.t.Helper()
	var p struct {
		Code, Field, Fix string
		Current          api.CorrectionLine
	}
	r.WantStatus(w.t, http.StatusConflict).JSON(w.t, &p)
	if p.Code != "question_corrected" || p.Current.ID != id || p.Current.Excerpt != words || p.Field == "" || !strings.Contains(p.Fix, id) {
		w.t.Fatalf("%s: refused with %+v; want the words %q of %s", when, p, words, id)
	}
}

// withdraw has the lead take correction id back, at the version it is at.
func (w asks) withdraw(id string) {
	w.t.Helper()
	var out api.EntryGetOut
	w.lead.Call("entry.get", apitest.P{"key": w.key, "id": id}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	w.set(w.lead, id, "withdrawn", body{"expected_version": out.Entry.Version})
}

// TestAnswerNamesWords (BAT-326; guards answer_as_read,
// answer_as_read_other, answer_given_to_back): an answer that names words
// that hold no more is refused with those that do, stores nothing, and goes
// through under the same key once it names them; so does marking an entry as
// the answer.
func TestAnswerNamesWords(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := asks{newWorld(t, engine), ""}
		w.key = w.ticket(apitest.PA, "The monthly report")
		ask := func() string {
			return w.add(w.lead, "question", "Shall I send it on Tuesday?", body{"addressee": "pat"})
		}
		q := ask()
		first := w.correct(w.lead, q, "I mean Thursday.")
		at := w.head()
		w.refused("the question's words", w.send(w.pat, q, q, "Yes.", "k1"), first, "I mean Thursday.")
		if w.head() != at {
			t.Fatal("a refused answer wrote an event")
		}
		second := w.correct(w.lead, first, "I mean Friday.")
		w.refused("a correction's words, corrected", w.send(w.pat, q, first, "Yes.", "k1"), second, "I mean Friday.")
		w.withdraw(second)
		w.refused("words taken back", w.send(w.pat, q, second, "Yes.", "k1"), first, "I mean Thursday.")
		other := w.add(w.lead, "note", "Another entry.", nil)
		var p struct{ Code, Field string }
		w.send(w.pat, q, other, "Yes.", "k1").WantStatus(t, http.StatusUnprocessableEntity).JSON(t, &p)
		if p.Code != "invalid_reference" || p.Field != "fields.as_read" {
			t.Fatalf("an entry that is no correction of it: %+v", p)
		}
		var out api.EntryAppendOut
		w.send(w.pat, q, first, "Yes.", "k1").WantStatus(t, http.StatusCreated).JSON(t, &out)
		yes := out.Entry.ID
		if g := w.given(w.lead, yes); g != nil {
			t.Fatalf("given to the words that hold, it says %+v", g)
		}
		w.Advance(time.Minute)
		w.withdraw(first)
		// Sent once more after that, the answer that was taken stands.
		w.send(w.pat, q, first, "Yes.", "k1").WantStatus(t, http.StatusOK)
		if g := w.given(w.lead, yes); g == nil || g.ID != first || !g.TakenBack || g.Excerpt != "" {
			t.Fatalf("given to words taken back since, it says %+v", g)
		}
		r, _, _ := w.row(w.lead, api.SectionAsked, q)
		if r.Answer == nil || r.Answer.GivenTo == nil || r.Answer.GivenTo.ID != first || !r.Answer.GivenTo.TakenBack || r.Answer.GivenTo.Text != "" {
			t.Fatalf("You asked has the answer as %+v", r.Answer)
		}

		// A question whose every correction was taken back has its own words.
		q = ask()
		first = w.correct(w.lead, q, "I mean Thursday.")
		w.withdraw(first)
		w.refused("only a correction taken back", w.send(w.pat, q, first, "Yes.", "k2"), q, "Shall I send it on Tuesday?")
		w.send(w.pat, q, q, "Yes.", "k2").WantStatus(t, http.StatusCreated)

		// A note marked as the answer, by the words read, and then shown as
		// written to the words that held when it was written.
		q = ask()
		note := w.add(w.pat, "note", "Do.", nil)
		first = w.correct(w.lead, q, "I mean Thursday.")
		mark := func(read string) *apitest.Response {
			return w.pat.Call("entry.set_state", apitest.P{"key": w.key, "id": q}, body{"expected_version": 1, "state": "answered", "answer": note, "as_read": read})
		}
		w.refused("marked by words that hold no more", mark(q), first, "I mean Thursday.")
		mark(first).WantStatus(t, http.StatusOK)
		if g := w.given(w.lead, note); g == nil || g.ID != q {
			t.Fatalf("a note written to words that hold no more says %+v", g)
		}
		if r, _, _ := w.row(w.lead, api.SectionAsked, q); r.Answer == nil || r.Answer.GivenTo == nil || r.Answer.GivenTo.Text != "Shall I send it on Tuesday?" {
			t.Fatalf("You asked has the note as %+v", r.Answer)
		}

		// Redacted words are shown nowhere.
		q = ask()
		first = w.correct(w.lead, q, "I mean the token hunter2.")
		w.redact(first)
		if b := string(w.send(w.pat, q, q, "Yes.", "k3").WantStatus(t, http.StatusConflict).Body); strings.Contains(b, "hunter2") || strings.Contains(b, "Tuesday") {
			t.Fatalf("the refusal has words it must not: %s", b)
		}
	})
}

// TestAnswerUntold (BAT-326; guard answer_as_read_untold): an answer that
// names no words says so where its session was sent the question's event and
// not yet the correction's.
func TestAnswerUntold(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := asks{newWorld(t, engine), ""}
		w.key = w.ticket(apitest.PA, "The monthly report")
		warned := func(when, q, text string, want bool) {
			t.Helper()
			var out api.EntryAppendOut
			w.send(w.impl, q, "", "Yes.", w.world.key("yes")).WantStatus(t, http.StatusCreated).JSON(t, &out)
			got := false
			for _, v := range out.Warnings {
				got = got || v.Code == "question_corrected" && strings.Contains(v.Detail, text)
			}
			if got != want {
				t.Fatalf("%s: warned %v, want %v: %+v", when, got, want, out.Warnings)
			}
		}
		read := func() {
			t.Helper()
			w.impl.CallQuery("event.read", apitest.P{"ws": apitest.PA}, url.Values{"after": {"0"}, "limit": {"200"}}, nil).WantStatus(t, http.StatusOK)
		}
		ask := func() string {
			return w.add(w.lead, "question", "Shall I send it on Tuesday?", body{"addressee": "impl-1"})
		}
		q := ask()
		w.correct(w.lead, q, "I mean Thursday.")
		warned("sent neither", q, "Thursday", false)
		q = ask()
		read()
		w.correct(w.lead, q, "I mean Thursday.")
		warned("sent the question alone", q, "Thursday", true)
		q = ask()
		read()
		w.correct(w.lead, q, "I mean Thursday.")
		read()
		warned("sent both", q, "Thursday", false)
		q = ask()
		read()
		w.correct(w.impl, q, "I mean Thursday.")
		warned("corrected by the one who answers", q, "Thursday", false)
	})
}

// TestAnswerRacesCorrection (BAT-326; guard answer_as_read): an answer and a
// correction in one moment, in both orders, each held so by the engine's
// pause points. The correction commits once the answer's command has read and
// checked all that it does before the write's lock: the answer, which finds
// it under the lock, is refused. Or the answer has the lock when the
// correction comes: that waits until the answer is stored, which then says to
// which words it was given.
func TestAnswerRacesCorrection(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		var beforeLock, underLock func()
		once := func(f *func()) func(string) {
			return func(op string) {
				if do := *f; op == "entry.append" && do != nil {
					*f = nil
					do()
				}
			}
		}
		w := asks{newWorld(t, engine, apitest.WithHooks(&core.Hooks{BeforeLock: once(&beforeLock), AfterRecheck: once(&underLock)})), ""}
		w.key = w.ticket(apitest.PA, "The monthly report")
		correct := func(q string) *apitest.Response {
			return w.lead.Call("entry.append", apitest.P{"key": w.key}, body{"idempotency_key": w.world.key("fix"), "type": "correction", "body": "Thursday.", "fields": body{"target": q}})
		}

		q := w.add(w.lead, "question", "Shall I send it on Tuesday?", body{"addressee": "pat"})
		var fix api.EntryAppendOut
		beforeLock = func() { correct(q).WantStatus(t, http.StatusCreated).JSON(t, &fix) }
		r := w.send(w.pat, q, q, "Yes.", "late")
		if fix.Entry.ID == "" {
			t.Fatal("the correction did not come before the answer's lock")
		}
		w.refused("corrected before the lock", r, fix.Entry.ID, "Thursday.")

		q = w.add(w.lead, "question", "Shall I send it on Tuesday?", body{"addressee": "pat"})
		waits, done := make(chan struct{}), make(chan *apitest.Response, 1)
		underLock = func() {
			beforeLock = func() { close(waits) }
			go func() { done <- correct(q) }()
			<-waits
		}
		var yes api.EntryAppendOut
		w.send(w.pat, q, q, "Yes.", "first").WantStatus(t, http.StatusCreated).JSON(t, &yes)
		(<-done).WantStatus(t, http.StatusCreated).JSON(t, &fix)
		if g := w.given(w.lead, yes.Entry.ID); fix.EventSeq <= yes.EventSeq || g == nil || g.ID != q {
			t.Fatalf("the answer that had the lock is event %d, the correction that waited %d; given to %+v, want %s", yes.EventSeq, fix.EventSeq, g, q)
		}
	})
}

// TestWarningsNameWords (BAT-326): what an agent's note is told of an open
// question gives the command, or the fields, that answer it with the words it
// has beside it named; where the question was corrected and the words are not
// there, the command names none and says to read them. The asker's own row
// says to which words the newest reply was given.
func TestWarningsNameWords(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := asks{newWorld(t, engine), ""}
		w.key = w.ticket(apitest.PA, "The monthly report")
		warning := func(code, text string) string {
			t.Helper()
			var out api.EntryAppendOut
			w.impl.Call("entry.append", apitest.P{"key": w.key}, body{"idempotency_key": w.world.key("note"), "type": "note", "body": text}).
				WantStatus(t, http.StatusCreated).JSON(t, &out)
			for _, v := range out.Warnings {
				if v.Code == code {
					return v.Detail
				}
			}
			t.Fatalf("no %s in %+v", code, out.Warnings)
			return ""
		}
		has := func(when, got string, want ...string) {
			t.Helper()
			for _, s := range want {
				if !strings.Contains(got, s) {
					t.Errorf("%s: %q lacks %q", when, got, s)
				}
			}
		}
		const note, asks = "It is ready.", "@lead shall I send it to the shop as well, or only to the bank?"
		q := w.add(w.lead, "question", "Shall I send it on Tuesday?", body{"addressee": "pat"})
		has("as asked", warning("answer_as_note", note), `"as_read":"`+q+`"`, "Tuesday")
		has("as asked, by an ask that replies", warning("ask_as_question", asks), q)
		given := func(when, want string) {
			t.Helper()
			r, _, _ := w.row(w.lead, api.SectionAsked, q)
			if r.Answer == nil || r.Answer.By != "impl-1" {
				t.Fatalf("%s: the asker's row has no reply of impl-1: %+v", when, r.Answer)
			}
			got := ""
			if r.Answer.GivenTo != nil {
				got = r.Answer.GivenTo.Text
			}
			if got != want {
				t.Errorf("%s: the newest reply was given to %q, want %q", when, got, want)
			}
		}
		given("as asked", "")
		fix := w.correct(w.pat, q, "On Thursday?")
		given("corrected since", "Shall I send it on Tuesday?")
		has("corrected", warning("answer_as_note", note), `"as_read":"`+fix+`"`, "Thursday")
		given("written after the correction", "")
		// An ask in a summary gives the command itself. It shows no words of its question: once that was ever corrected,
		// the writer says which it read.
		n := 0
		inNotes := func() string {
			t.Helper()
			n++ // notes that do not change are not looked at
			var g, out struct {
				Summary  struct{ Version int64 }
				Warnings []struct{ Code, Detail string }
			}
			w.impl.Call("summary.get", apitest.P{"key": w.key}, nil).WantStatus(t, http.StatusOK).JSON(t, &g)
			w.impl.Call("summary.update", apitest.P{"key": w.key}, body{"expected_version": g.Summary.Version, "notes": fmt.Sprintf("Part %d. %s", n, asks)}).WantSuccess(t).JSON(t, &out)
			for _, v := range out.Warnings {
				if v.Code == "ask_as_question" {
					return v.Detail
				}
			}
			t.Fatalf("no ask_as_question in %+v", out.Warnings)
			return ""
		}
		unsaid := func(when string) {
			t.Helper()
			got := inNotes()
			has(when, got, `"target":"`+q+`"`, "The question has had a correction: read it, and name the entry whose words you answer in fields.as_read.")
			if strings.Contains(got, `"as_read"`) {
				t.Errorf("%s: %q names words that its writer may not have read", when, got)
			}
		}
		unsaid("corrected, by an ask in the summary")
		w.set(w.pat, fix, "withdrawn", nil)
		unsaid("taken back, by an ask in the summary")
		q = w.add(w.lead, "question", "Shall I send it on Friday?", body{"addressee": "pat"})
		has("never corrected, by an ask in the summary", inNotes(), `"target":"`+q+`"`, `"as_read":"`+q+`"`)
		mineQ := w.add(w.coord, "question", "Which bank?", body{"addressee": "impl-1"})
		has("to the agent", warning("question_open", note), "fields.target "+mineQ+" and fields.as_read "+mineQ)
		fix = w.correct(w.coord, mineQ, "Which shop?")
		has("to the agent, corrected", warning("question_open", note), "fields.target "+mineQ+" and fields.as_read "+fix, "Which shop?")
	})
}
