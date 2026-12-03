package doc_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

const commentsText = "# Intro\nWhy guests check out.\n\n## Payment\nCard first, then the address.\n"

func commentOn(t *testing.T, c *apitest.Client, doc, sec, text string) string {
	t.Helper()
	var out api.DocCommentOut
	c.Call("doc.comment", apitest.P{"ws": apitest.PA, "doc": doc}, body{"section": sec, "body": text}).
		WantStatus(t, http.StatusCreated).JSON(t, &out)
	return out.ID
}

func count(t *testing.T, w *apitest.World, query string, args ...any) int {
	t.Helper()
	var n int
	if err := w.Store().R.QueryRowContext(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestDocCommentChecked (appendix A6; R316 E): an agent's comment that asks
// a person is kept, its ask_as_question recorded in agent_check against the
// document's ticket and in the answer's warnings (R329); a person's is not
// checked; under agent_checks refuse the agent's comment is refused 422
// ask_as_question and nothing is stored. Guard: doc_comment_agent_check.
func TestDocCommentChecked(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		plan := w.Agent("plan-1", "box-p", "planner")
		ack := create(t, lead, "checked", "Guest checkout: the design", commentsText)
		const ask = "The payment step reads well. @lead should the receipt show the old total too?"
		var kept api.DocCommentOut
		plan.Call("doc.comment", apitest.P{"ws": apitest.PA, "doc": ack.Doc}, body{"section": "h2", "body": ask}).
			WantStatus(t, http.StatusCreated).JSON(t, &kept)
		if len(kept.Warnings) != 1 || kept.Warnings[0].Code != problem.CodeAskAsQuestion || kept.Warnings[0].Field != "body" {
			t.Errorf("plan-1's asking comment warns %+v; want ask_as_question on body", kept.Warnings)
		}
		commentOn(t, lead, ack.Doc, "h2", ask)
		checks := `SELECT COUNT(*) FROM agent_check a JOIN ticket t ON t.id = a.ticket_id
			WHERE a.object = 'doc_comment' AND a.code = 'ask_as_question' AND a.actor_id = ? AND t.workspace_id = ? AND t.number = ?`
		number := strings.TrimPrefix(ack.Doc, "PA-")
		if n := count(t, w, checks, w.ActorID("plan-1"), w.WS(apitest.PA), number); n != 1 {
			t.Errorf("plan-1's asking comment recorded %d agent checks on %s, want 1", n, ack.Doc)
		}
		if n := count(t, w, "SELECT COUNT(*) FROM agent_check WHERE actor_id = ?", w.ActorID("lead")); n != 0 {
			t.Errorf("lead's comment recorded %d agent checks, want none: a person is not checked", n)
		}
		var cfg api.ConfigGetOut
		lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		cfg.Config.AgentChecks = "refuse"
		lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": cfg.ConfigVersion, "config": cfg.Config}).WantStatus(t, http.StatusOK)
		plan.Call("doc.comment", apitest.P{"ws": apitest.PA, "doc": ack.Doc}, body{"section": "h2", "body": ask}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeAskAsQuestion)
		if n := count(t, w, "SELECT COUNT(*) FROM document_comment"); n != 2 {
			t.Errorf("%d comments stored after the refusal, want the 2 before it", n)
		}
		commentOn(t, lead, ack.Doc, "h2", ask)
		commentOn(t, plan, ack.Doc, "h2", "The card step now names PA-D1.")
		w.Check(t)
	})
}

// TestDocCommentAskPlain (R393): the ask path reads an agent's comment as
// plain text, as telling does: a handle between backticks names the person
// the sentence asks, not the document's ticket's person.
func TestDocCommentAskPlain(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		w.Human("pat", apitest.Member, apitest.PA)
		plan := w.Agent("plan-1", "box-p", "planner")
		ack := create(t, lead, "plain-ask", "Guest checkout: the design", commentsText)
		var kept api.DocCommentOut
		plan.Call("doc.comment", apitest.P{"ws": apitest.PA, "doc": ack.Doc}, body{"section": "h2", "body": "`@pat`, is the footer yours?"}).
			WantStatus(t, http.StatusCreated).JSON(t, &kept)
		if len(kept.Warnings) != 1 || kept.Warnings[0].Code != problem.CodeAskAsQuestion || !strings.HasPrefix(kept.Warnings[0].Detail, "body asks pat ") {
			t.Errorf("plan-1's comment asking `@pat` warns %+v; want ask_as_question asking pat", kept.Warnings)
		}
	})
}

// TestDocCommentMention (appendix A6; R316 F): a comment's @handle naming a
// member reaches that person's FYI as a mention of the document, opened
// with doc.read; the author's own handle and a handle naming no member
// reach no one, and the one naming no member is unknown_mention in the
// answer's warnings (R329). Guard: doc_mention.
func TestDocCommentMention(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		pat := w.Human("pat", apitest.Member, apitest.PA)
		w.Agent("plan-1", "box-p", "planner")
		w.Human("sam", apitest.Member, apitest.PB) // a member of another workspace only
		ack := create(t, lead, "mention", "Guest checkout: the design", commentsText)
		var out api.DocCommentOut
		pat.Call("doc.comment", apitest.P{"ws": apitest.PA, "doc": ack.Doc},
			body{"section": "h2", "body": "@lead and @plan-1, see the card step. @nobody, @sam and @pat too."}).
			WantStatus(t, http.StatusCreated).JSON(t, &out)
		id := out.ID
		if len(out.Warnings) != 1 || out.Warnings[0].Code != "unknown_mention" || !strings.HasPrefix(out.Warnings[0].Detail, "@nobody, @sam name no member") {
			t.Errorf("pat's comment warns %+v; want unknown_mention naming @nobody and @sam", out.Warnings)
		}
		fyi := func(c *apitest.Client) *api.CheckRow {
			var out api.NeedsGetOut
			c.CallQuery("needs.get", nil, url.Values{"section": {api.SectionFYI}}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			for _, s := range out.Sections {
				for i, r := range s.Checks {
					if r.Object == id {
						return &s.Checks[i]
					}
				}
			}
			return nil
		}
		r := fyi(lead)
		if r == nil || r.Source != api.CheckMention || r.Ticket != ack.Doc || r.Read != "doc.read" || r.Actor != "pat" ||
			!strings.Contains(r.What, "see the card step") || r.Title != "Guest checkout: the design" {
			t.Fatalf("lead's FYI row for pat's comment: %+v; want a mention of %s by pat, read with doc.read", r, ack.Doc)
		}
		if r := fyi(pat); r != nil {
			t.Errorf("pat's own handle reached pat's FYI: %+v", r)
		}
		if n := count(t, w, "SELECT COUNT(*) FROM document_comment_mention WHERE comment_id = ?", id); n != 2 {
			t.Errorf("the comment records %d mentions, want lead and plan-1", n)
		}
		// A comment is plain text, not Markdown: a handle between backticks
		// is a mention, as the comment shows it linked (R390).
		var plain api.DocCommentOut
		lead.Call("doc.comment", apitest.P{"ws": apitest.PA, "doc": ack.Doc}, body{"section": "h2", "body": "Run `@pat wait` first."}).
			WantStatus(t, http.StatusCreated).JSON(t, &plain)
		if n := count(t, w, "SELECT COUNT(*) FROM document_comment_mention WHERE comment_id = ?", plain.ID); n != 1 {
			t.Errorf("a comment naming `@pat` records %d mentions, want pat", n)
		}
		w.Check(t)
	})
}

// TestDocCommentThreads: a reply joins its thread's section; an unknown
// section is doc_section_unknown; a thread resolves and reopens once each,
// request_closed the second time; doc.agent.set takes an agent or none and
// refuses a person not_an_agent; doc.prefs keeps a person's choice on the
// membership.
func TestDocCommentThreads(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		w.Agent("plan-1", "box-p", "planner")
		ack := create(t, lead, "threads", "Guest checkout: the design", commentsText)
		root := commentOn(t, lead, ack.Doc, "h2", "Card first?")
		reply := commentOn(t, lead, ack.Doc, "h2", "Yes, card first.")
		var out api.DocCommentOut
		lead.Call("doc.comment", apitest.P{"ws": apitest.PA, "doc": ack.Doc}, body{"section": "h2", "body": "Agreed.", "reply_to": reply}).
			WantStatus(t, http.StatusCreated).JSON(t, &out)
		lead.Call("doc.comment", apitest.P{"ws": apitest.PA, "doc": ack.Doc}, body{"section": "h1", "body": "Elsewhere.", "reply_to": root}).
			WantStatus(t, http.StatusBadRequest)
		lead.Call("doc.comment", apitest.P{"ws": apitest.PA, "doc": ack.Doc}, body{"section": "h9", "body": "Nowhere."}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeDocSectionUnknown)
		path := apitest.P{"ws": apitest.PA, "doc": ack.Doc, "id": root}
		lead.Call("doc.comment.resolve", path, body{}).WantSuccess(t)
		lead.Call("doc.comment.resolve", path, body{}).WantProblem(t, http.StatusConflict, problem.CodeRequestClosed)
		if r := section(t, lead, ack.Doc, 1, "h2"); r.Section.Comments != 1 {
			t.Errorf("h2 has %d open threads after one of two is resolved, want 1", r.Section.Comments)
		}
		lead.Call("doc.comment.reopen", path, body{}).WantSuccess(t)
		lead.Call("doc.comment.reopen", path, body{}).WantProblem(t, http.StatusConflict, problem.CodeRequestClosed)
		// A reply to a resolved thread reopens it (R329).
		lead.Call("doc.comment.resolve", path, body{}).WantSuccess(t)
		lead.Call("doc.comment", apitest.P{"ws": apitest.PA, "doc": ack.Doc}, body{"section": "h2", "body": "One more thing.", "reply_to": root}).
			WantStatus(t, http.StatusCreated)
		if r := section(t, lead, ack.Doc, 1, "h2"); r.Section.Comments != 2 {
			t.Errorf("h2 has %d open threads after a reply to the resolved one, want 2", r.Section.Comments)
		}
		reopened := `SELECT COUNT(*) FROM event WHERE type = 'doc.comment_reopened' AND object_id = ?`
		if n := count(t, w, reopened, root); n != 2 {
			t.Errorf("%d doc.comment_reopened for %s, want 2: reopen's and the reply's", n, root)
		}
		lead.Call("doc.comment.resolve", path, body{}).WantSuccess(t)
		docPath := apitest.P{"ws": apitest.PA, "doc": ack.Doc}
		lead.Call("doc.agent.set", docPath, body{"agent": "lead"}).WantProblem(t, http.StatusForbidden, problem.CodeNotAnAgent)
		var set, again api.DocAck
		lead.Call("doc.agent.set", docPath, body{"agent": "plan-1"}).WantSuccess(t).JSON(t, &set)
		// Naming the agent it has records nothing (R329).
		events := `SELECT COUNT(*) FROM event WHERE type = 'doc.agent_set'`
		lead.Call("doc.agent.set", docPath, body{"agent": "plan-1"}).WantStatus(t, http.StatusOK).JSON(t, &again)
		if n := count(t, w, events); n != 1 || !reflect.DeepEqual(again, set) {
			t.Errorf("naming plan-1 twice: %d doc.agent_set, answers %+v then %+v; want 1 and the same answer", n, set, again)
		}
		var head api.DocReadOut
		lead.Call("doc.read", docPath, nil).WantSuccess(t).JSON(t, &head)
		if head.Agent != "plan-1" {
			t.Errorf("the document's agent reads %q, want plan-1", head.Agent)
		}
		lead.Call("doc.agent.set", docPath, body{}).WantSuccess(t)
		lead.Call("doc.prefs", nil, body{"workspace": apitest.PA, "comments": "under"}).WantSuccess(t)
		if n := count(t, w, "SELECT COUNT(*) FROM membership WHERE actor_id = ? AND doc_comments = 'under'", w.ActorID("lead")); n != 1 {
			t.Errorf("lead's comments view is kept on %d memberships, want 1", n)
		}
		lead.Call("doc.prefs", nil, body{"workspace": "ZZ", "comments": "beside"}).WantStatus(t, http.StatusBadRequest)
		w.Check(t)
	})
}

// TestDocReadLayout (R335; BAT-D47): doc.read's head carries the reader's
// comment layout as doc.prefs kept it on their membership, with or without
// a section: beside for one person, under for another, and absent for one
// who never chose.
func TestDocReadLayout(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		pat := w.Human("pat", apitest.Member, apitest.PA)
		kim := w.Human("kim", apitest.Member, apitest.PA)
		ack := create(t, lead, "layout", "Guest checkout: the design", commentsText)
		lead.Call("doc.prefs", nil, body{"workspace": apitest.PA, "comments": "beside"}).WantSuccess(t)
		pat.Call("doc.prefs", nil, body{"workspace": apitest.PA, "comments": "under"}).WantSuccess(t)
		for _, c := range []struct {
			who        *apitest.Client
			name, want string
		}{{lead, "lead", "beside"}, {pat, "pat", "under"}, {kim, "kim", ""}} {
			for _, sec := range []string{"", "h2"} {
				path := apitest.P{"ws": apitest.PA, "doc": ack.Doc}
				if sec != "" {
					path["section"] = sec
				}
				var head api.DocReadOut
				r := c.who.Call("doc.read", path, nil).WantSuccess(t)
				r.JSON(t, &head)
				if head.CommentLayout != c.want || c.want == "" && strings.Contains(string(r.Body), "comment_layout") {
					t.Errorf("%s reads %s (section %q) with comment_layout %q, want %q", c.name, ack.Doc, sec, head.CommentLayout, c.want)
				}
			}
		}
		w.Check(t)
	})
}

// TestDocVersionDamaged (R335): a version reads as redacted only when its
// text is redaction's marker. Its text changed any other way in the
// database is a damaged version: doc.read answers 500 internal naming it,
// and doc_versions_chain reports it, as it does not the marker.
func TestDocVersionDamaged(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		ack := create(t, lead, "damaged", "Guest checkout: the design", commentsText)
		path := apitest.P{"ws": apitest.PA, "doc": ack.Doc, "section": "h1"}
		ctx := context.Background()
		set := func(text string) {
			t.Helper()
			if _, err := w.Store().W.ExecContext(ctx, `UPDATE document_version SET text = ?
				WHERE ticket_id = (SELECT id FROM ticket WHERE workspace_id = (SELECT id FROM workspace WHERE key = ?) AND number = ?)`,
				text, apitest.PA, strings.TrimPrefix(ack.Doc, "PA-")); err != nil {
				t.Fatal(err)
			}
		}
		chain := func() error {
			t.Helper()
			for _, c := range w.App.Checks() {
				if strings.HasSuffix(c.Name, "(doc_versions_chain)") {
					return c.Run(ctx, w.Store().R)
				}
			}
			t.Fatal("no doc_versions_chain check")
			return nil
		}
		set("redacted by lead, 8 Nov: a code name")
		var read api.DocReadOut
		lead.Call("doc.read", path, nil).WantSuccess(t).JSON(t, &read)
		if read.Text != "redacted by lead, 8 Nov: a code name" {
			t.Errorf("the redacted version's first section reads %q, want the marker", read.Text)
		}
		if err := chain(); err != nil {
			t.Errorf("doc_versions_chain on a redacted version: %v, want none", err)
		}
		on := ""
		if engine == store.Postgres {
			on = " ON document_version"
		}
		if _, err := w.Store().W.ExecContext(ctx, "DROP TRIGGER document_version_no_update"+on); err != nil {
			t.Fatal(err)
		}
		set("# Intro\nWhy guests check in.\n\n## Payment\nCard first, then the address.\n")
		if err := chain(); err == nil || !strings.Contains(err.Error(), "version 1: damaged") {
			t.Errorf("doc_versions_chain on a damaged version: %v, want version 1 damaged", err)
		}
		w.AllowInternal()
		r := lead.Call("doc.read", path, nil)
		r.WantProblem(t, http.StatusInternalServerError, "internal")
		if want := ack.Doc + " version 1"; !strings.Contains(string(r.Body), want) {
			t.Errorf("the damaged version's 500 reads %s, want it naming %q", r.Body, want)
		}
	})
}

// TestDocCommentSizes (appendix A3; R326), with comment counts: the
// outline of 64 sections of 120-character headings, under a 195-character
// title and 20 arcs, within 4 KB; a section with 10 comments reads them
// all, and a 16 KB section's comments fill what is left of 24 KB; a page
// of doc.list, each row measured with its 20 arcs, within 16 KB with a
// next page.
func TestDocCommentSizes(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		ws := apitest.P{"ws": apitest.PA}
		var arcs []string
		for i := 0; i < 20; i++ {
			var out api.TicketCreateOut
			lead.Call("ticket.create", ws, body{"idempotency_key": fmt.Sprintf("arc-%d", i), "type": "arc", "title": fmt.Sprintf("Arc %d", i)}).
				WantStatus(t, http.StatusCreated).JSON(t, &out)
			arcs = append(arcs, out.Ticket.Key)
		}
		title := strings.Repeat("A long title ", 15)[:195]
		var b strings.Builder
		for i := 0; i < 64; i++ {
			fmt.Fprintf(&b, "## %s\nText.\n", (fmt.Sprintf("Section %02d ", i) + strings.Repeat("heading ", 15))[:120])
		}
		// The fullest head: the title, 20 arcs, and an agent and a saver
		// with the longest handles a name may have (40 characters).
		agent, saver := "agent-"+strings.Repeat("x", 34), "saver-"+strings.Repeat("x", 34)
		w.Agent(agent, "box-a", "coordinator", apitest.WithScopes("read", "write"))
		var big api.DocAck
		lead.Call("doc.create", ws, body{"idempotency_key": "outline", "title": title, "text": b.String(), "about": arcs}).
			WantStatus(t, http.StatusCreated).JSON(t, &big)
		for i := 1; i <= 64; i++ {
			n := 1
			if i == 1 {
				n = 10
			}
			for j := 0; j < n; j++ {
				commentOn(t, lead, big.Doc, fmt.Sprintf("h%d", i), "A comment.")
			}
		}
		// R333: the outline fits 4 KB, and past it drops in its order: the
		// arcs' titles, About's states, linked, the decisions, the other
		// names (counted in names_more), the counts, the flags, then the
		// last sections. Where it stops depends on the handles in the head,
		// so this checks the order, not the stop.
		fits := func(who string) api.DocReadOut {
			t.Helper()
			var o api.DocReadOut
			r := lead.Call("doc.read", apitest.P{"ws": apitest.PA, "doc": big.Doc}, nil).WantSuccess(t)
			r.JSON(t, &o)
			if len(r.Body) > 4<<10 || len(o.Outline) != 64 || o.SectionsMore != 0 {
				t.Fatalf("saved by %s: the outline is %d bytes with %d sections, %d left out: want all 64 within 4 KB",
					who, len(r.Body), len(o.Outline), o.SectionsMore)
			}
			kept := []bool{o.Titles != nil, o.States != nil, len(o.Arcs) == 20, o.Outline[0].Comments == 10}
			for i := 1; i < len(kept); i++ {
				if kept[i-1] && !kept[i] {
					t.Errorf("saved by %s: the outline keeps titles, states, arcs, counts %v: a part kept after a later one dropped", who, kept)
				}
			}
			if (len(o.Arcs) == 20) != (o.NamesMore == 0) || (o.Arcs == nil) != (o.NamesMore == 20) {
				t.Errorf("saved by %s: the outline has %d arcs and %d names left out, want 20 and 0, or none and 20", who, len(o.Arcs), o.NamesMore)
			}
			t.Logf("saved by %s: the outline is %d bytes, headings cut to %d characters, keeping titles, states, arcs, counts %v",
				who, len(r.Body), len([]rune(o.Outline[0].Heading)), kept)
			return o
		}
		fits(apitest.LeadHandle)
		lead.Call("doc.agent.set", apitest.P{"ws": apitest.PA, "doc": big.Doc}, body{"agent": agent}).WantSuccess(t)
		lead.Call("doc.prefs", nil, body{"workspace": apitest.PA, "comments": "beside"}).WantSuccess(t)
		w.Human(saver, apitest.Member, apitest.PA).Call("doc.save", apitest.P{"ws": apitest.PA, "doc": big.Doc},
			body{"expected_version": 1, "text": b.String() + "More.\n", "note": "A longer last section."}).WantSuccess(t)
		if o := fits(saver); o.SavedBy != saver || o.Agent != agent || o.CommentLayout != "beside" {
			t.Errorf("the fullest head reads saved by %q, agent %q, layout %q; want %q, %q and beside", o.SavedBy, o.Agent, o.CommentLayout, saver, agent)
		}
		one := create(t, lead, "talk-big", "Big talk", "# Talk\n"+strings.Repeat("word ", (16<<10-8)/5))
		short := create(t, lead, "talk-short", "Short talk", "# Talk\nShort.\n")
		long := strings.Repeat("comment ", 125)
		for j := 0; j < 10; j++ {
			commentOn(t, lead, one.Doc, "h1", long)
			commentOn(t, lead, short.Doc, "h1", long)
		}
		r := lead.Call("doc.read", apitest.P{"ws": apitest.PA, "doc": short.Doc, "section": "h1"}, nil).WantSuccess(t)
		var sec api.DocReadOut
		r.JSON(t, &sec)
		if len(sec.Comments) != 10 || len(r.Body) > 24<<10 {
			t.Errorf("a section with 10 comments reads %d of them in %d bytes; want all 10 within 24 KB", len(sec.Comments), len(r.Body))
		}
		r = lead.Call("doc.read", apitest.P{"ws": apitest.PA, "doc": one.Doc, "section": "h1"}, nil).WantSuccess(t)
		sec = api.DocReadOut{}
		r.JSON(t, &sec)
		if len(sec.Comments) == 0 || len(sec.Comments) == 10 || len(r.Body) > 24<<10 {
			t.Errorf("a 16 KB section with 10 comments reads %d of them in %d bytes; want some, within 24 KB", len(sec.Comments), len(r.Body))
		}
		for i := 0; i < 30; i++ {
			var d api.DocAck
			lead.Call("doc.create", ws, body{"idempotency_key": fmt.Sprintf("list-%d", i), "title": title, "about": arcs,
				"text": "# Intro\n" + strings.Repeat("A first line that runs long. ", 8) + "\n"}).WantStatus(t, http.StatusCreated).JSON(t, &d)
			commentOn(t, lead, d.Doc, "h1", "Open.")
		}
		var page api.DocListOut
		r = lead.Call("doc.list", ws, nil).WantSuccess(t)
		r.JSON(t, &page)
		if len(r.Body) > 16<<10 || page.Next == "" || len(page.Docs[0].Arcs) != 20 || page.Docs[0].Comments != 1 {
			t.Errorf("a page of doc.list is %d bytes with %d rows, next %q: want rows with 20 arcs and a count within 16 KB, and a next page",
				len(r.Body), len(page.Docs), page.Next)
		}
		t.Logf("a page of doc.list is %d bytes with %d rows", len(r.Body), len(page.Docs))
		w.Check(t)
	})
}
