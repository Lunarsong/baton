package needs_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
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
		w.correct(w.lead, q, "I mean Thursday.")
		if g := w.given(w.lead, yes); g == nil || g.ID != q || g.Excerpt != "Shall I send it on Tuesday?" {
			t.Fatalf("the answer says it was given to %+v; want the question's own words", g)
		}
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
	})
}

// TestAnswerRacesCorrection (BAT-326): of an answer and a correction sent in
// one moment, either the answer came first and says what it was given to, or
// it is refused.
func TestAnswerRacesCorrection(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := asks{newWorld(t, engine), ""}
		w.key = w.ticket(apitest.PA, "The monthly report")
		for range 12 {
			q := w.add(w.lead, "question", "Shall I send it on Tuesday?", body{"addressee": "pat"})
			var r, fix *apitest.Response
			k := w.world.key("fix")
			var wg sync.WaitGroup
			wg.Add(2)
			go func() { defer wg.Done(); r = w.send(w.pat, q, q, "Yes.", k+":yes") }()
			go func() {
				defer wg.Done()
				fix = w.lead.Call("entry.append", apitest.P{"key": w.key}, body{"idempotency_key": k, "type": "correction", "body": "Thursday.", "fields": body{"target": q}})
			}()
			wg.Wait()
			var yes, no api.EntryAppendOut
			fix.WantStatus(t, http.StatusCreated).JSON(t, &no)
			if r.Status == http.StatusConflict {
				continue
			}
			r.WantStatus(t, http.StatusCreated).JSON(t, &yes)
			if g := w.given(w.lead, yes.Entry.ID); yes.EventSeq > no.EventSeq || g == nil || g.ID != q {
				t.Fatalf("taken at %d, after the correction at %d, given to %+v", yes.EventSeq, no.EventSeq, g)
			}
		}
	})
}
