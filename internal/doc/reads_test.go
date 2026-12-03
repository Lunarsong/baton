package doc_test

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// The reads the document page needs (R343, B1e).

// threadsOf is doc.comments' answer to c with the query q, and its size.
func threadsOf(t *testing.T, c *apitest.Client, doc string, q apitest.P) (api.DocCommentsOut, int) {
	t.Helper()
	p := apitest.P{"ws": apitest.PA, "doc": doc}
	for k, v := range q {
		p[k] = v
	}
	var out api.DocCommentsOut
	r := c.Call("doc.comments", p, nil).WantSuccess(t)
	r.JSON(t, &out)
	return out, len(r.Body)
}

// shape is each thread as its first comment's id, then "<" and each reply's.
func shape(ts []api.DocThread) []string {
	out := []string{}
	for _, th := range ts {
		s := th.ID
		for _, r := range th.Replies {
			s += "<" + r.ID
		}
		out = append(out, s)
	}
	return out
}

// head is doc.read without section, of version when it is not 0.
func head(t *testing.T, c *apitest.Client, doc string, version int64) api.DocReadOut {
	t.Helper()
	p := apitest.P{"ws": apitest.PA, "doc": doc}
	if version > 0 {
		p["version"] = fmt.Sprint(version)
	}
	var r api.DocReadOut
	c.Call("doc.read", p, nil).WantSuccess(t).JSON(t, &r)
	return r
}

func reply(t *testing.T, c *apitest.Client, doc, sec, to, text string) string {
	t.Helper()
	var out api.DocCommentOut
	c.Call("doc.comment", apitest.P{"ws": apitest.PA, "doc": doc}, body{"section": sec, "body": text, "reply_to": to}).
		WantStatus(t, http.StatusCreated).JSON(t, &out)
	return out.ID
}

// TestDocCommentsThreads (R343): doc.comments lists a document's threads,
// open or resolved, by section, each with its replies under it, and one
// thread named by any of its comments, to a viewer too; a resolved thread
// carries who resolved it and when. doc.read's section lists a resolved
// thread's replies no more, so its open count and its comments agree.
func TestDocCommentsThreads(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		viewer := w.Human("vic", apitest.Viewer, apitest.PA)
		doc := create(t, lead, "threads-read", "Guest checkout: the design", commentsText).Doc
		a := commentOn(t, lead, doc, "h2", "Card first?")
		a1 := reply(t, lead, doc, "h2", a, "Yes, card first.")
		b := commentOn(t, lead, doc, "h2", "And the address?")
		c := commentOn(t, lead, doc, "h1", "Why guests?")
		lead.Call("doc.comment.resolve", apitest.P{"ws": apitest.PA, "doc": doc, "id": a}, body{}).WantSuccess(t)

		r := section(t, lead, doc, 1, "h2")
		var listed []string
		for _, cm := range r.Comments {
			listed = append(listed, cm.ID)
		}
		if r.Section.Comments != 1 || !slices.Equal(listed, []string{b}) {
			t.Errorf("h2 counts %d open threads and lists %v, want 1 and [%s] alone", r.Section.Comments, listed, b)
		}
		resolved, _ := threadsOf(t, viewer, doc, apitest.P{"state": "resolved"})
		if got := shape(resolved.Threads); !slices.Equal(got, []string{a + "<" + a1}) {
			t.Fatalf("resolved threads %v, want [%s<%s]", got, a, a1)
		}
		if th := resolved.Threads[0]; th.ResolvedBy != apitest.LeadHandle || th.ResolvedAt == 0 || th.Section != "h2" || th.Replies[0].ResolvedBy != "" {
			t.Errorf("the resolved thread reads resolved by %q at %d on %q, its reply resolved by %q; want lead, a time, h2 and none",
				th.ResolvedBy, th.ResolvedAt, th.Section, th.Replies[0].ResolvedBy)
		}
		if open, _ := threadsOf(t, viewer, doc, apitest.P{"state": "open"}); !slices.Equal(shape(open.Threads), []string{b, c}) {
			t.Errorf("open threads %v, want [%s %s]", shape(open.Threads), b, c)
		}
		if h2, _ := threadsOf(t, viewer, doc, apitest.P{"section": "h2"}); !slices.Equal(shape(h2.Threads), []string{a + "<" + a1, b}) {
			t.Errorf("h2's threads %v, want [%s<%s %s]", shape(h2.Threads), a, a1, b)
		}
		if one, _ := threadsOf(t, viewer, doc, apitest.P{"thread": a1}); !slices.Equal(shape(one.Threads), []string{a + "<" + a1}) {
			t.Errorf("the thread of %s reads %v, want [%s<%s]", a1, shape(one.Threads), a, a1)
		}
		lead.Call("doc.comment.reopen", apitest.P{"ws": apitest.PA, "doc": doc, "id": a}, body{}).WantSuccess(t)
		if open, _ := threadsOf(t, viewer, doc, apitest.P{"state": "open", "section": "h2"}); len(open.Threads) != 2 || open.Threads[0].ResolvedAt != 0 {
			t.Errorf("after the reopen h2's open threads are %v, want 2, the first unresolved", shape(open.Threads))
		}
		w.Check(t)
	})
}

// TestDocCommentsPages (appendix A3): doc.comments' pages hold whole
// threads within 24 KB; a thread too long to fit alone has its replies cut,
// counted in replies_more, and thread pages through them.
func TestDocCommentsPages(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		doc := create(t, lead, "threads-pages", "Guest checkout: the design", commentsText).Doc
		long := strings.Repeat("words ", 500)
		var made []string
		for i := 0; i < 10; i++ {
			made = append(made, commentOn(t, lead, doc, "h1", fmt.Sprintf("%d %s", i, long)))
		}
		root := made[0]
		for i := 0; i < 10; i++ {
			reply(t, lead, doc, "h1", root, fmt.Sprintf("re %d %s", i, long))
		}
		var seen []string
		replies, more, pages := 0, 0, 0
		for cursor := ""; ; pages++ {
			q := apitest.P{}
			if cursor != "" {
				q["cursor"] = cursor
			}
			page, n := threadsOf(t, lead, doc, q)
			if n > 24<<10 || len(page.Threads) == 0 {
				t.Fatalf("page %d is %d bytes with %d threads, want some within 24 KB", pages, n, len(page.Threads))
			}
			for _, th := range page.Threads {
				seen = append(seen, th.ID)
				if th.ID == root {
					replies, more = len(th.Replies), th.RepliesMore
				}
			}
			if cursor = page.Next; cursor == "" || pages > 20 {
				break
			}
		}
		if !slices.Equal(seen, made) || pages < 2 || replies == 0 || more == 0 || replies+more != 10 {
			t.Errorf("pages list %d threads in %d pages, the root with %d replies and %d more; want all 10 in pages, its replies cut",
				len(seen), pages+1, replies, more)
		}
		total := 0
		for cursor, n := "", 0; ; n++ {
			q := apitest.P{"thread": root}
			if cursor != "" {
				q["cursor"] = cursor
			}
			page, size := threadsOf(t, lead, doc, q)
			if size > 24<<10 || len(page.Threads) != 1 {
				t.Fatalf("the thread's page %d is %d bytes with %d threads, want one within 24 KB", n, size, len(page.Threads))
			}
			total += len(page.Threads[0].Replies)
			if cursor = page.Next; cursor == "" || n > 20 {
				break
			}
		}
		if total != 10 {
			t.Errorf("the thread's pages hold %d replies, want 10", total)
		}
		w.Check(t)
	})
}

// TestDocReadSavedBy (R343): doc.read's head carries who saved the version
// read and when.
func TestDocReadSavedBy(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newStaleWorld(t, engine)
		doc := w.create(w.plan, "# Intro\n\nWhy.\n")
		save(t, w.lead, doc, 1, "# Intro\n\nWhy guests.\n")
		if h := head(t, w.lead, doc, 0); h.Version != 2 || h.SavedBy != apitest.LeadHandle || h.SavedAt == 0 {
			t.Errorf("the head reads version %d saved by %q at %d, want 2 by lead at a time", h.Version, h.SavedBy, h.SavedAt)
		}
		if h := head(t, w.lead, doc, 1); h.SavedBy != "plan-1" || h.SavedAt == 0 {
			t.Errorf("version 1 reads saved by %q at %d, want plan-1 at a time", h.SavedBy, h.SavedAt)
		}
		w.Check(t)
	})
}

// TestDocAboutStates (R343): each key of the head's About carries its
// state, a ticket's, an arc's and a decision's, as their own reads give it.
func TestDocAboutStates(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newStaleWorld(t, engine)
		tk := w.ticket("Receipts")
		var arc api.TicketCreateOut
		// The arc's title is 89 bytes, its 80th byte inside an "é": the
		// head cuts it at the rune before, to 79 bytes.
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("arc"), "type": "arc",
			"title": "Receipts " + strings.Repeat("é", 40)}).
			WantStatus(t, http.StatusCreated).JSON(t, &arc)
		d := w.raise()
		w.move(tk, "wont-fix", body{"fields": body{"wont_fix_reason": "Not needed."}})
		var ack api.DocAck
		w.lead.Call("doc.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("doc"), "title": "Guest checkout",
			"text": "# Flow\n\nAs " + d + " says.\n", "about": []string{arc.Ticket.Key, tk}}).WantStatus(t, http.StatusCreated).JSON(t, &ack)
		want := map[string]string{}
		for _, k := range []string{tk, arc.Ticket.Key} {
			var got api.TicketGetOut
			w.lead.Call("ticket.get", apitest.P{"key": k}, nil).WantSuccess(t).JSON(t, &got)
			want[k] = got.Ticket.State
		}
		var dg api.DecisionGetOut
		w.lead.Call("decision.get", apitest.P{"key": d}, nil).WantSuccess(t).JSON(t, &dg)
		want[d] = dg.Decision.State
		for _, h := range []api.DocReadOut{head(t, w.lead, ack.Doc, 0), section(t, w.lead, ack.Doc, 1, "h1")} {
			if fmt.Sprint(h.States) != fmt.Sprint(want) || want[tk] != "wont-fix" {
				t.Errorf("About's states %v, want %v", h.States, want)
			}
			if titles := map[string]string{arc.Ticket.Key: "Receipts " + strings.Repeat("é", 35)}; fmt.Sprint(h.Titles) != fmt.Sprint(titles) {
				t.Errorf("About's titles %v, want %v: the arc's alone", h.Titles, titles)
			}
		}
		w.Check(t)
	})
}

// TestDocNeedsUpdatingSays (R343): a section's Needs updating in doc.read
// says what changed, in doc.stale's words, and that Baton asked the
// document's agent; a document with no agent asks no one.
func TestDocNeedsUpdatingSays(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newStaleWorld(t, engine)
		tk := w.ticket("Receipts")
		d := w.raise()
		text := "# Guest checkout\n\nThe design.\n\n## Flow\n\nAs " + d + " says.\n\n## Receipt\n\nAs " + tk + " says.\n"
		doc := w.create(w.plan, text)
		mine := w.create(w.lead, text)
		w.answer(d)
		w.move(tk, "wont-fix", body{"fields": body{"wont_fix_reason": "Not needed."}})
		w.Advance(time.Minute)
		movedAt := w.Clock.NowMs()
		w.move(tk, "ready", body{"reason": "Needed after all."})
		// A ticket moved names who moved it, when, and the move's seq.
		if nu := section(t, w.lead, doc, 1, "h3").NeedsUpdating; nu == nil || len(nu.Changed) != 1 || nu.Changed[0].By != apitest.LeadHandle ||
			nu.Changed[0].At != movedAt || nu.Changed[0].Seq != w.lastSeq("ticket.transitioned") || nu.Through != nu.Changed[0].Seq {
			t.Errorf("h3 needs updating %+v, want %s reopened by lead at %d, the last move's seq %d", nu, tk, movedAt, w.lastSeq("ticket.transitioned"))
		}
		says := func(doc, sec string) string {
			nu := section(t, w.lead, doc, 1, sec).NeedsUpdating
			if nu == nil {
				return "none"
			}
			var changed []string
			for _, c := range nu.Changed {
				changed = append(changed, "{"+c.Kind+" "+c.Name+" "+c.Change+"}")
			}
			return fmt.Sprintf("%v asked %q", changed, nu.Asked)
		}
		for _, c := range []struct{ doc, sec, want string }{
			{doc, "h1", "none"},
			{doc, "h2", fmt.Sprintf("[{decision %s answered}] asked %q", d, "plan-1")},
			{doc, "h3", fmt.Sprintf("[{ticket %s reopened}] asked %q", tk, "plan-1")},
			{mine, "h2", fmt.Sprintf("[{decision %s answered}] asked %q", d, "")},
		} {
			if got := says(c.doc, c.sec); got != c.want {
				t.Errorf("%s's %s needs updating: %s, want %s", c.doc, c.sec, got, c.want)
			}
		}
		var st api.DocStaleOut
		w.lead.Call("doc.stale", apitest.P{"ws": apitest.PA}, nil).WantSuccess(t).JSON(t, &st)
		var said []string
		for _, s := range st.Sections {
			said = append(said, s.Changed...)
		}
		if !slices.Contains(said, d+" answered") || !slices.Contains(said, tk+" reopened") {
			t.Errorf("doc.stale says %v, want %s answered and %s reopened", said, d, tk)
		}
		// The agent's edits of h2 wait for review: h2's Needs updating
		// names the latest, as the design's box says "plan-1's edit PA-P14
		// waits for review"; h3, which they leave alone, names none, though
		// the agent's edit of another document's h3 waits too.
		other := w.create(w.plan, text)
		propose := func(doc, sec, from, to string) string {
			var p api.DocProposeOut
			w.plan.Call("doc.propose", apitest.P{"ws": apitest.PA, "doc": doc}, body{"idempotency_key": w.key("propose"), "read": 1,
				"sections": []string{sec}, "text": strings.Replace(text, from, to, 1),
				"reason": "Guests get a receipt."}).WantStatus(t, http.StatusCreated).JSON(t, &p)
			return p.Proposal
		}
		older := propose(doc, "h2", "As "+d+" says.", "Email, as "+d+" says.")
		propose(other, "h3", "As "+tk+" says.", "Email, as "+tk+" says.")
		latest := propose(doc, "h2", "As "+d+" says.", "Print, as "+d+" says.")
		for _, c := range []struct{ sec, want string }{{"h2", latest}, {"h3", ""}} {
			s := section(t, w.lead, doc, 1, c.sec)
			if s.NeedsUpdating == nil || s.NeedsUpdating.Proposal != c.want || latest == older {
				t.Errorf("%s's %s needs updating %+v with plan-1's %q and %q waiting, want the proposal %q", doc, c.sec, s.NeedsUpdating, older, latest, c.want)
			}
		}
		w.Check(t)
	})
}

// TestDocLinkedDecisions (R343; R316 I): the head lists the decisions whose
// looks name the document or a section of it by its address, with their
// question and state, and no decision whose look names another document.
func TestDocLinkedDecisions(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newStaleWorld(t, engine)
		doc := w.create(w.lead, "# Intro\n\nWhy.\n\n## Flow\n\nCard first.\n")
		raise := func(question, url string) string {
			var out api.DecisionRaiseOut
			w.plan.Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("raise"), "kind": "technical",
				"addressee": apitest.LeadHandle, "question": question,
				"options": []any{body{"key": "A", "label": "Email", "explanation": "Sent by email.", "trade_off": "Needs an address"},
					body{"key": "B", "label": "Page", "explanation": "Shown on the page.", "trade_off": "Lost on close"}},
				"recommendation": body{"option": "A", "reason": "Guests keep it."},
				"fields":         body{"looks": []any{body{"url": url, "label": "The flow", "kind": "design"}}}}).
				WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Decision.Key
		}
		at := "https://baton.example.org/w/" + apitest.PA + "/docs/"
		onSection := raise("Which receipt does a guest get?", at+doc+"#h2")
		w.raise()
		raise("Another document's question?", at+doc+"0")
		whole := raise("Does the flow hold?", at+doc)
		w.answer(whole)
		// Linked here's section (R351): a look's #section, when the version
		// read has it; a comment's address or a section gone names none.
		gone := raise("Which section is gone?", at+doc+"#h9")
		comment := raise("Which comment?", at+doc+"#comment-dc_01J0000000000000000000000")
		var got []string
		for _, l := range head(t, w.lead, doc, 0).Linked {
			got = append(got, l.Key+" "+l.State+" "+l.Question+" ["+l.Section+"]")
		}
		want := []string{onSection + " open Which receipt does a guest get? [h2]", whole + " answered Does the flow hold? []",
			gone + " open Which section is gone? []", comment + " open Which comment? []"}
		if !slices.Equal(got, want) {
			t.Errorf("the head links %q, want %q", got, want)
		}
		w.Check(t)
	})
}
