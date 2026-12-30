package entry_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/entry"
	"baton/internal/store"
	"baton/internal/testenv"
)

// replyTo appends c's note that replies to target.
func (w *world) replyTo(c *apitest.Client, key, target, text string) api.EntryRef {
	w.t.Helper()
	return w.add(c, key, body{"type": "note", "body": text, "fields": body{"target": target}})
}

// shape is a page's replies and what they answer, in words: each entry's
// count and its lines, "handle: words", and the lines of what is answered.
func shape(l api.EntryListOut) string {
	line := func(x api.EntryLine) string {
		s := x.Author + ": " + x.Excerpt
		if x.Truncated {
			s += "…"
		}
		if x.State == api.EntryWithdrawn {
			s += "withdrawn"
		}
		if x.Redacted {
			s += "redacted"
		}
		if x.Corrected {
			s += " (corrected)"
		}
		return s
	}
	var out []string
	for _, r := range l.Replies {
		var ls []string
		for _, x := range r.Lines {
			ls = append(ls, line(x))
		}
		out = append(out, fmt.Sprintf("%d [%s]", r.Total, strings.Join(ls, " | ")))
	}
	for _, x := range l.Answering {
		out = append(out, "answers "+line(x))
	}
	return strings.Join(out, "\n")
}

// TestReplyLines (BAT-78): entry.list with replies gives each entry its
// newest three replies, oldest first, and how many it has, and what a
// reply answers: from the whole ticket, whatever the filters leave out. A
// withdrawn reply and a redacted one say so without their words, a cut one
// ends at a word, and a correction is no reply. replies_to lists an entry's
// replies alone. entry.get names them. Without replies the page has neither.
func TestReplyLines(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		key := w.ticket(w.lead, apitest.PA)
		f := w.finding(impl, key, "major", "Only the last **refund** is in the export.")
		q := w.question(impl, key, "lead", "Which day does a refund count on?")
		a := w.answer(w.lead, key, q.ID, "The day the money went back.")
		w.add(impl, key, body{"type": "correction", "body": "Of October.", "fields": body{"target": f.ID}})
		long := "Reproduced with order 1048: the export keeps one refund for each order, and the second pass drops the others without a word about it."
		one := w.replyTo(impl, key, f.ID, long)
		list := func(pairs ...string) api.EntryListOut {
			t.Helper()
			return w.list(w.lead, key, query(append([]string{"state", "all"}, pairs...)...))
		}
		is := func(what, want string, l api.EntryListOut) {
			t.Helper()
			if got := shape(l); got != want {
				t.Errorf("%s:\n%s\nwant\n%s", what, got, want)
			}
		}
		cut := "impl-1: Reproduced with order 1048: the export keeps one refund for each order, and the second pass drops the others without a…"
		asked, found := "answers impl-1: Which day does a refund count on?", "answers impl-1: Only the last **refund** is in the export."
		is("one reply each", "1 [lead: The day the money went back.]\n1 ["+cut+"]\n"+found+"\n"+asked, list("replies", "true"))
		is("questions alone", "1 [lead: The day the money went back.]", list("replies", "true", "type", "question"))
		is("answers alone", asked, list("replies", "true", "type", "answer"))
		if l := list(); l.Replies != nil || l.Answering != nil {
			t.Errorf("a list that asked for no replies has %s", shape(l))
		}

		gone := w.replyTo(w.lead, key, f.ID, "Wrong ticket.")
		w.set(w.lead, key, gone.ID, body{"state": "withdrawn"}).WantStatus(t, http.StatusOK)
		secret := w.replyTo(w.lead, key, f.ID, "Ask Northwind for the file.")
		quote := w.replyTo(w.lead, key, f.ID, "redacted by hand, all of it")
		target := []any{map[string]any{"object": "entry", "id": secret.ID, "field": "body"}}
		var plan api.RedactionPlanOut
		ws := apitest.P{"ws": apitest.PA}
		w.lead.Call("redaction.plan", ws, body{"targets": target}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		w.lead.Call("redaction.apply", ws, body{"targets": target, "reason": "names a client", "as_of_seq": plan.AsOfSeq,
			"idempotency_key": w.key("redact")}).WantSuccess(t)
		is("four replies", "4 [lead: withdrawn | lead: redacted | lead: redacted by hand, all of it]", list("replies", "true", "type", "finding"))

		back := w.replyTo(impl, key, secret.ID, "Which file?")
		l := list("replies", "true", "type", "note", "limit", "1")
		is("a reply to a redacted one", "answers lead: redacted", l)
		if got := ids(l.Entries); len(got) != 1 || got[0] != back.ID || l.NextCursor == "" {
			t.Errorf("the newest note's page: %v, cursor %q; want %s and a cursor", got, l.NextCursor, back.ID)
		}

		for id, want := range map[string][]string{f.ID: {quote.ID, secret.ID, gone.ID, one.ID}, q.ID: {a.ID}, a.ID: {}} {
			if got := ids(list("replies_to", id).Entries); fmt.Sprint(got) != fmt.Sprint(want) {
				t.Errorf("replies_to %s lists %v, want %v", id, got, want)
			}
		}
		if e := w.get(w.lead, key, f.ID); fmt.Sprint(e.Replies) != fmt.Sprint([]string{one.ID, gone.ID, secret.ID, quote.ID}) || len(e.Corrections) != 1 {
			t.Errorf("entry.get: replies %v, corrections %v", e.Replies, e.Corrections)
		}
		// A corrected reply still counts, and says that it is corrected; one
		// superseded by another entry does not.
		w.add(impl, key, body{"type": "correction", "body": "Which file, and which month?", "fields": body{"target": back.ID}})
		old := w.replyTo(w.lead, key, secret.ID, "The first one.")
		w.set(w.lead, key, old.ID, body{"state": "superseded", "superseded_by": w.replyTo(w.lead, key, secret.ID, "The second one.").ID}).WantStatus(t, http.StatusOK)
		if got := shape(list("replies", "true")); !strings.Contains(got, "3 [impl-1: Which file? (corrected) | lead: The first one. | lead: The second one.]") {
			t.Errorf("a corrected and a superseded reply:\n%s", got)
		}
		away := w.note(w.lead, w.ticket(w.lead, apitest.PA), "Another ticket's.")
		if r := w.lead.CallQuery("entry.list", apitest.P{"key": key}, url.Values{"replies_to": {away.ID}}, nil); r.Status != http.StatusBadRequest {
			t.Errorf("replies_to another ticket's entry: %d; want 400", r.Status)
		}
		w.Check(t)
	})
}

// TestReplyLinesFitThePage (BAT-78): with replies a page still ends at 8 KB,
// in the widest letters, holds fewer rows, and its cursor leads through
// every entry once. It takes as many statements as a page without them,
// with no reply, a few and many.
func TestReplyLinesFitThePage(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		key := w.ticket(w.lead, apitest.PA)
		wide := strings.Repeat("\U0001F9FE", 300)
		first := w.note(w.lead, key, wide)
		cost := func(replies bool) int {
			t.Helper()
			q := &countingQ{q: w.Store().R}
			if err := entry.ListThrough(context.Background(), q, w.WS(apitest.PA), &api.EntryListIn{Key: key, State: "all", Replies: replies}, w.Clock.NowMs()); err != nil {
				t.Fatal(err)
			}
			return q.n
		}
		plain, none := cost(false), cost(true)
		for range 5 {
			w.replyTo(impl, key, first.ID, wide)
		}
		few := cost(true)
		last := first.ID
		for range 40 {
			last = w.replyTo(impl, key, last, wide).ID
		}
		many := cost(true)
		t.Logf("%s: %d statements without replies, %d with none, %d with 5, %d with 45", engine, plain, none, few, many)
		if none != plain || few != plain || many != plain {
			t.Errorf("a page takes %d statements, with replies %d, %d and %d; want no more", plain, none, few, many)
		}
		seen, pages, cursor := map[string]bool{}, 0, ""
		for {
			v := url.Values{"state": {"all"}, "replies": {"true"}}
			if cursor != "" {
				v.Set("cursor", cursor)
			}
			r := w.lead.CallQuery("entry.list", apitest.P{"key": key}, v, nil)
			var l api.EntryListOut
			r.WantStatus(t, http.StatusOK).JSON(t, &l)
			if n := len(strings.TrimSpace(string(r.Body))); n > core.PageBudget {
				t.Fatalf("a page of %d rows with %d entries' replies is %d bytes, over %d", len(l.Entries), len(l.Replies), n, core.PageBudget)
			}
			for _, id := range ids(l.Entries) {
				if seen[id] {
					t.Errorf("%s is on two pages", id)
				}
				seen[id] = true
			}
			for _, x := range l.Answering {
				if n := len(x.Excerpt); n > 260 {
					t.Errorf("a line's words are %d bytes", n)
				}
			}
			pages, cursor = pages+1, l.NextCursor
			if cursor == "" {
				break
			}
		}
		if len(seen) != 46 || pages < 4 {
			t.Errorf("%d pages held %d entries; want all 46, on more pages than without replies", pages, len(seen))
		}
	})
}
