package needs_test

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// asks is TestCorrected's world for questions: what it writes, a minute
// apart, and what each reader has of it.
type asks struct {
	*world
	key string
}

func (w asks) add(c *apitest.Client, typ, text string, fields body) string {
	w.t.Helper()
	w.Advance(time.Minute)
	b := body{"idempotency_key": w.world.key("q:" + typ), "type": typ, "body": text}
	if fields != nil {
		b["fields"] = fields
	}
	var out api.EntryAppendOut
	c.Call("entry.append", apitest.P{"key": w.key}, b).WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	return out.Entry.ID
}

func (w asks) correct(c *apitest.Client, id, text string) string {
	w.t.Helper()
	return w.add(c, "correction", text, body{"target": id})
}

func (w asks) set(c *apitest.Client, id, state string, more body) {
	w.t.Helper()
	w.Advance(time.Minute)
	b := body{"expected_version": 1, "state": state}
	for k, v := range more {
		b[k] = v
	}
	c.Call("entry.set_state", apitest.P{"key": w.key, "id": id}, b).WantStatus(w.t, http.StatusOK)
}

// row is c's row of question id in section, and how many there are.
func (w asks) row(c *apitest.Client, name, id string) (row api.OwedRow, n, at int) {
	w.t.Helper()
	for i, r := range section(w.t, needs(w.t, c, url.Values{"section": {name}}), name).Rows {
		if r.Object == id {
			row, n, at = r, n+1, i
		}
	}
	return row, n, at
}

// answer fails unless question id stands once in c's Answer, with words,
// corrected and taken back as said.
func (w asks) answer(when string, c *apitest.Client, id, words string, corrected, back bool) {
	w.t.Helper()
	r, n, _ := w.row(c, api.SectionAnswer, id)
	if n != 1 || r.What != words || (r.Corrected > r.Since && r.Correction != "") != corrected || (r.TakenBack > r.Since) != back {
		w.t.Fatalf("%s: %d rows, %+v; want one with %q, corrected %v, taken back %v", when, n, r, words, corrected, back)
	}
}

// fyi fails unless c's FYI has rows alone, but for the newest entry of a
// ticket it filed.
func (w asks) fyi(when string, c *apitest.Client, rows ...string) {
	w.t.Helper()
	got := []string{}
	for _, r := range section(w.t, needs(w.t, c, nil), api.SectionFYI).Checks {
		back := ""
		if r.TakenBack {
			back = " taken back"
		}
		if r.Source != api.CheckReply {
			got = append(got, fmt.Sprintf("%s %s %s%s: %s", r.Source, r.Corrects, r.Actor, back, r.What))
		}
	}
	if fmt.Sprint(got) != fmt.Sprint(append([]string{}, rows...)) {
		w.t.Fatalf("%s: FYI %q; want %q", when, got, rows)
	}
}

func (w asks) head() int64 {
	w.t.Helper()
	return needs(w.t, w.lead, nil).Heads[apitest.PA]
}

// told fails unless the events after after that are addressed to c say whys.
func (w asks) told(when string, c *apitest.Client, after int64, whys ...string) {
	w.t.Helper()
	var out api.EventReadOut
	c.CallQuery("event.read", apitest.P{"ws": apitest.PA}, url.Values{"after": {fmt.Sprint(after)}, "addressed_to": {"me"}}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	got := []string{}
	for _, e := range out.Events {
		got = append(got, e.Why)
	}
	if fmt.Sprint(got) != fmt.Sprint(append([]string{}, whys...)) {
		w.t.Fatalf("%s: told %q; want %q", when, got, whys)
	}
}

// TestCorrectedQuestion (BAT-325): a corrected question is told once to
// whoever has it to answer: the one it names, also when it mentions them, a
// role, or whom one that names no one goes to; never to whoever corrected
// it. Its row in Answer keeps its place and its time and has the new words,
// new since the reader last looked, and FYI has no row beside it. The asker's You asked has them
// too. Once it is answered, whoever answered it is told, the writer of the
// entry it was marked answered with, and it stays answered. Guards
// corrected_question, corrected_question_audience, corrected_question_once
// and corrected_why.
func TestCorrectedQuestion(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := asks{newWorld(t, engine), ""}
		w.key = w.ticket(apitest.PA, "The monthly report")
		q := w.add(w.lead, "question", "Shall I send it on Tuesday?", body{"addressee": "pat"})
		later := w.add(w.lead, "question", "@pat to whom?", body{"addressee": "pat"})
		w.answer("asked", w.pat, q, "Shall I send it on Tuesday?", false, false)
		was, _, _ := w.row(w.pat, api.SectionAnswer, q)
		since := here(t, w.world, apitest.PA)

		at := w.head()
		first := w.correct(w.lead, q, "I mean Thursday.")
		w.told("a corrected question", w.pat, at, "a correction of a question to you")
		w.told("whoever corrected it", w.lead, at)
		w.told("somebody else", w.impl, at)
		w.answer("corrected", w.pat, q, "I mean Thursday.", true, false)
		w.fyi("corrected", w.pat)
		if r, _, i := w.row(w.pat, api.SectionAnswer, q); r.Since != was.Since || i != 0 {
			t.Fatalf("the corrected question moved: place %d, since %d; want 0, %d", i, r.Since, was.Since)
		}
		for _, r := range section(t, news(t, w.pat, since), api.SectionAnswer).Rows {
			if r.New != (r.Object == q) {
				t.Fatalf("new since the correction: %+v; want the corrected question alone", r)
			}
		}
		if r, n, _ := w.row(w.lead, api.SectionAsked, q); n != 1 || r.What != "I mean Thursday." || r.Correction != first {
			t.Fatalf("You asked %+v; want the asker's own correction", r)
		}
		at = w.head()
		w.correct(w.lead, first, "I mean Friday.")
		w.told("its correction corrected", w.pat, at, "a correction of a question to you")
		w.answer("corrected twice", w.pat, q, "I mean Friday.", true, false)

		// It mentions pat as well: Answer has it, and no other section.
		w.correct(w.lead, later, "@pat to the auditors?")
		w.answer("one that mentions them", w.pat, later, "@pat to the auditors?", true, false)
		w.fyi("one that mentions them", w.pat)

		// To a role, to any person, and to no one, which goes to the
		// coordinator an agent asks.
		role := w.add(w.lead, "question", "Net or gross?", body{"addressee": "role:implementer"})
		at = w.head()
		w.correct(w.lead, role, "Net or gross of tax?")
		w.told("to a role", w.impl, at, "a correction of a question to you")
		w.answer("to a role", w.impl, role, "Net or gross of tax?", true, false)
		w.fyi("to a role", w.impl)
		anyone := w.add(w.impl, "question", "May I?", body{"addressee": "any_human"})
		at = w.head()
		w.correct(w.impl, anyone, "May I delete it?")
		w.told("to any person", w.pat, at, "a correction of a question to you")
		w.answer("to any person", w.pat, anyone, "May I delete it?", true, false)
		none := w.add(w.impl, "question", "Which branch?", nil)
		at = w.head()
		w.correct(w.impl, none, "Which branch of the two?")
		w.told("to no one", w.coord, at, "a correction of a question to you")
		w.answer("to no one", w.coord, none, "Which branch of the two?", true, false)
		w.fyi("to no one", w.coord)

		// Answered: pat, who answered, and the writer of the entry the asker
		// marked it answered with.
		w.add(w.pat, "answer", "Yes, on Friday.", body{"target": q})
		at = w.head()
		w.correct(w.lead, q, "I mean the Monday after.")
		w.told("an answered question", w.pat, at, "a correction of a question you answered")
		w.fyi("an answered question", w.pat, "replied question lead: I mean the Monday after.")
		var got api.EntryGetOut
		w.lead.Call("entry.get", apitest.P{"key": w.key, "id": q}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if got.Entry.State != api.EntryAnswered {
			t.Fatalf("the answered question is %s; want its answer to stand", got.Entry.State)
		}
		note := w.add(w.impl, "note", "It is net.", nil)
		w.set(w.lead, role, "answered", body{"answer": note})
		at = w.head()
		w.correct(w.lead, role, "Net of discounts?")
		w.told("one marked answered", w.impl, at, "a correction of a question you answered")
		w.fyi("one marked answered", w.impl, "replied question lead: Net of discounts?")
	})
}

// TestTakenBack (BAT-325): the withdrawal of a correction whose words held
// is told once to whoever was told of it, of a question, a reply, an answer
// and a mention alike, and every list has the words that hold now: the
// correction before, or the entry's own. The withdrawal of one whose words
// a newer one had replaced is told to nobody. The words of a redacted
// correction are nowhere, and those before it do not come back. Guards
// taken_back_audience, taken_back_fyi, taken_back_newest and
// corrected_question.
func TestTakenBack(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := asks{newWorld(t, engine), ""}
		w.key = w.ticket(apitest.PA, "The monthly report")
		q := w.add(w.lead, "question", "Shall I send it on Tuesday?", body{"addressee": "pat"})
		first := w.correct(w.lead, q, "I mean Thursday.")
		second := w.correct(w.lead, first, "I mean Friday.")
		since := here(t, w.world, apitest.PA)
		at := w.head()
		w.set(w.lead, second, "withdrawn", nil)
		w.told("a question's", w.pat, at, "a correction of a question to you was taken back")
		w.told("its writer", w.lead, at)
		w.answer("the correction before holds", w.pat, q, "I mean Thursday.", true, true)
		if r := section(t, news(t, w.pat, since), api.SectionAnswer).Rows; len(r) != 1 || !r[0].New {
			t.Fatalf("Answer since the withdrawal %+v; want its question as new", r)
		}
		other := w.add(w.lead, "question", "To whom?", body{"addressee": "pat"})
		w.set(w.lead, w.correct(w.lead, other, "To which of them?"), "withdrawn", nil)
		w.answer("the question's own words hold", w.pat, other, "To whom?", false, true)
		w.fyi("questions in Answer", w.pat)

		// A reply, an answer and a mention.
		mine := w.add(w.impl, "note", "The export drops refunds.", nil)
		reply := w.add(w.lead, "note", "Delete the old rows first.", body{"target": mine})
		fix := w.correct(w.lead, reply, "Do not delete them.")
		w.fyi("a corrected reply", w.impl, "replied note lead: Do not delete them.")
		w.impl.Call("fyi.read", apitest.P{"ws": apitest.PA}, body{"seq": w.head()}).WantStatus(t, http.StatusOK)
		at = w.head()
		w.set(w.lead, fix, "withdrawn", nil)
		w.told("a reply's", w.impl, at, "a correction of a reply to you was taken back")
		w.fyi("a reply's", w.impl, "replied note lead taken back: Delete the old rows first.")
		w.impl.Call("fyi.read", apitest.P{"ws": apitest.PA}, body{"seq": w.head()}).WantStatus(t, http.StatusOK)
		w.fyi("read", w.impl)
		asked := w.add(w.impl, "question", "Which day?", body{"addressee": "pat"})
		fix = w.correct(w.pat, w.add(w.pat, "answer", "The day of the order.", body{"target": asked}), "The day it was paid.")
		at = w.head()
		w.set(w.pat, fix, "withdrawn", nil)
		w.told("an answer's", w.impl, at, "a correction of an answer to you was taken back")
		w.fyi("an answer's", w.impl, "replied answer pat taken back: The day of the order.")
		named := w.add(w.lead, "note", "@coord-1 merge it.", nil)
		older, newer := w.correct(w.lead, named, "Do not merge it."), w.correct(w.lead, named, "Merge it on Monday.")
		at = w.head()
		w.set(w.lead, older, "withdrawn", nil)
		w.told("one replaced already", w.coord, at)
		w.fyi("one replaced already", w.coord, "mention note lead: Merge it on Monday.")
		at = w.head()
		w.set(w.lead, newer, "withdrawn", nil)
		w.told("a mention's", w.coord, at, "a correction of a note that mentions you was taken back")
		w.fyi("a mention's", w.coord, "mention note lead taken back: @coord-1 merge it.")

		// Redacted: neither its words nor the ones before stand as what holds.
		w.redact(w.correct(w.lead, other, "Zephyrquartz is the token."))
		r, _, _ := w.row(w.pat, api.SectionAnswer, other)
		if strings.Contains(r.What, "Zephyrquartz") || strings.Contains(r.What, "To whom?") || !strings.Contains(r.What, "redacted") || r.Corrected == 0 {
			t.Fatalf("a redacted correction's question %+v; want what says it was redacted", r)
		}
	})
}

// redact redacts the words of entry id.
func (w asks) redact(id string) {
	w.t.Helper()
	targets := []any{body{"object": "entry", "id": id, "field": "body"}}
	var plan api.RedactionPlanOut
	w.lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": targets}).WantStatus(w.t, http.StatusOK).JSON(w.t, &plan)
	w.lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": targets, "reason": "a token", "as_of_seq": plan.AsOfSeq,
		"idempotency_key": w.world.key("redact")}).WantStatus(w.t, http.StatusCreated)
}
