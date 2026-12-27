package doc_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"unicode"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

type body = map[string]any

func create(t *testing.T, c *apitest.Client, key, title, text string) api.DocAck {
	t.Helper()
	var ack api.DocAck
	c.Call("doc.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": key, "title": title, "text": text}).
		WantStatus(t, http.StatusCreated).JSON(t, &ack)
	return ack
}

func save(t *testing.T, c *apitest.Client, doc string, expected int64, text string) api.DocAck {
	t.Helper()
	var ack api.DocAck
	c.Call("doc.save", apitest.P{"ws": apitest.PA, "doc": doc}, body{"expected_version": expected, "text": text, "note": "an edit"}).
		WantSuccess(t).JSON(t, &ack)
	return ack
}

func history(t *testing.T, c *apitest.Client, doc string) api.DocHistoryOut {
	t.Helper()
	var h api.DocHistoryOut
	c.Call("doc.history", apitest.P{"ws": apitest.PA, "doc": doc}, nil).WantSuccess(t).JSON(t, &h)
	return h
}

func section(t *testing.T, c *apitest.Client, doc string, version int64, sec string) api.DocReadOut {
	t.Helper()
	var r api.DocReadOut
	c.Call("doc.read", apitest.P{"ws": apitest.PA, "doc": doc, "section": sec, "version": fmt.Sprint(version)}, nil).
		WantSuccess(t).JSON(t, &r)
	return r
}

// TestRestoreKeepsVersions (design-docs plan, section 7's restore fact;
// appendix A6): lead restores version 4 as version 8; versions 5 to 7 stay,
// and version 8 is version 4's text, named as its restore.
func TestRestoreKeepsVersions(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		ack := create(t, lead, "restore-1", "Guest checkout: the design", "# Intro\nVersion 1.\n")
		for n := int64(2); n <= 7; n++ {
			save(t, lead, ack.Doc, n-1, fmt.Sprintf("# Intro\nVersion %d.\n", n))
		}
		var r api.DocAck
		lead.Call("doc.restore", apitest.P{"ws": apitest.PA, "doc": ack.Doc}, body{"of": 4, "expected_version": 7}).
			WantSuccess(t).JSON(t, &r)
		if r.Version != 8 {
			t.Fatalf("the restore answered version %d, want 8", r.Version)
		}
		h := history(t, lead, ack.Doc)
		if len(h.Versions) != 8 {
			t.Fatalf("history holds %d versions, want 8", len(h.Versions))
		}
		for i, v := range h.Versions {
			if v.Number != int64(8-i) {
				t.Errorf("history[%d] is version %d, want %d", i, v.Number, 8-i)
			}
		}
		if h.Versions[0].RestoreOf != 4 || h.Versions[0].By != "lead" {
			t.Errorf("version 8: restore_of %d by %q, want 4 by lead", h.Versions[0].RestoreOf, h.Versions[0].By)
		}
		if got := section(t, lead, ack.Doc, 8, "1").Text; got != "# Intro\nVersion 4.\n" {
			t.Errorf("version 8's text %q, want version 4's", got)
		}
		for n := int64(5); n <= 7; n++ {
			if got := section(t, lead, ack.Doc, n, "h1").Text; got != fmt.Sprintf("# Intro\nVersion %d.\n", n) {
				t.Errorf("version %d's text %q", n, got)
			}
		}
		w.Check(t)
	})
}

// TestListQ (R324): doc.list's q matches a document's title and its text,
// in capitals or not, in any alphabet, a letter with two small or two
// capital forms in each of them, never the keys of its stored sections; and
// a document's ticket and its about links rebuild from their events.
func TestListQ(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		var created struct {
			Ticket struct {
				Key string `json:"key"`
			} `json:"ticket"`
		}
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "q-ticket", "title": "Checkout"}).
			WantStatus(t, http.StatusCreated).JSON(t, &created)
		lead.Call("doc.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "q-doc", "title": "Guest flow",
			"text": "# Intro\nOrders without an account.\n", "about": []string{created.Ticket.Key}}).WantStatus(t, http.StatusCreated)
		lead.Call("doc.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "q-letters", "title": "Übersicht für ÉTÉ",
			"text": "# Ziel\nДоставка и Größe, ÄRGER 100%.\n", "about": []string{created.Ticket.Key}}).WantStatus(t, http.StatusCreated)
		lead.Call("doc.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "q-forms", "title": "GRÖẞE",
			"text": "# Städte\nİstanbul, IŞIK, ΣΑΣ, ΟΔΟΣ, οδός, a\\b.\n", "about": []string{created.Ticket.Key}}).WantStatus(t, http.StatusCreated)
		for q, want := range map[string]int{"heading": 0, "start": 0, "guest": 1, "account": 1,
			"Übersicht": 1, "übersicht FÜR": 1, "été": 1, "ДОСТАВКА": 1, "ärger 100%": 1, "GRÖßE": 2, "ubersicht": 0, "ärger_100": 0, "größe%100": 0,
			"GRÖẞE": 2, "İstanbul": 1, "ışık": 1, "σας": 1, "ΟΔΌΣ": 1, "οδοσ": 1, `A\B`: 1,
			capitals(200): 0} {
			var page api.DocListOut
			lead.Call("doc.list", apitest.P{"ws": apitest.PA, "q": q}, nil).WantSuccess(t).JSON(t, &page)
			if len(page.Docs) != want {
				t.Errorf("q=%s finds %d documents, want %d", q, len(page.Docs), want)
			}
		}
		w.Check(t)
	})
}

// capitals returns n different letters past ASCII that have a small one.
func capitals(n int) string {
	var out []rune
	for r := rune(unicode.MaxASCII + 1); len(out) < n; r++ {
		if unicode.ToLower(r) != r {
			out = append(out, r)
		}
	}
	return string(out)
}

// TestAgentSaveRefused (appendix A6; R201): an agent creates a document
// directly and becomes its agent, but its doc.save without a proposal is
// refused human_only, and no version is saved.
func TestAgentSaveRefused(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		agent := w.Agent("plan-1", "host-1", "implementer", apitest.WithScopes("read", "write"))
		ack := create(t, agent, "agent-create-1", "An agent's design", "# Intro\nBy an agent.\n")
		var head api.DocReadOut
		agent.Call("doc.read", apitest.P{"ws": apitest.PA, "doc": ack.Doc}, nil).WantSuccess(t).JSON(t, &head)
		if head.Agent != "plan-1" || head.Version != 1 {
			t.Fatalf("the head names agent %q at version %d, want plan-1 at 1", head.Agent, head.Version)
		}
		agent.Call("doc.save", apitest.P{"ws": apitest.PA, "doc": ack.Doc},
			body{"idempotency_key": "agent-save-1", "expected_version": 1, "text": "# Intro\nChanged.\n"}).
			WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		if h := history(t, w.Lead(), ack.Doc); len(h.Versions) != 1 || h.Versions[0].By != "plan-1" {
			t.Errorf("after the refusal, history %+v, want version 1 by plan-1 alone", h.Versions)
		}
		w.Check(t)
	})
}

// TestDocSizes (appendix A3): the outline of 64 sections within 4 KB, a
// 16 KB section within 24 KB, a page of doc.list within 16 KB, a stored
// version within 256 KB at 50 versions of a 20 KB document, and doc.saved
// within 2 KB.
func TestDocSizes(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		var b strings.Builder
		for i := 0; i < 64; i++ {
			fmt.Fprintf(&b, "## Section %02d of the design, with a long heading to fill\nText.\n", i)
		}
		big := create(t, lead, "size-outline", "Sixty-four sections", b.String())
		r := lead.Call("doc.read", apitest.P{"ws": apitest.PA, "doc": big.Doc}, nil).WantSuccess(t)
		if len(r.Body) > 4<<10 {
			t.Errorf("the outline of 64 sections is %d bytes, over 4 KB", len(r.Body))
		}
		one := create(t, lead, "size-section", "One big section", "# Big\n"+strings.Repeat("word ", (16<<10-8)/5))
		r = lead.Call("doc.read", apitest.P{"ws": apitest.PA, "doc": one.Doc, "section": "1"}, nil).WantSuccess(t)
		if len(r.Body) > 24<<10 {
			t.Errorf("a 16 KB section reads %d bytes, over 24 KB", len(r.Body))
		}
		for i := 0; i < 52; i++ {
			create(t, lead, fmt.Sprintf("size-list-%d", i), strings.Repeat("A long title ", 15)[:195],
				"# Intro\n"+strings.Repeat("A first line that runs long. ", 8)+"\n")
		}
		var page api.DocListOut
		r = lead.Call("doc.list", apitest.P{"ws": apitest.PA}, nil).WantSuccess(t)
		r.JSON(t, &page)
		if len(r.Body) > 16<<10 || page.Next == "" {
			t.Errorf("a page of doc.list is %d bytes with %d rows, next %q: want at most 16 KB and a next page", len(r.Body), len(page.Docs), page.Next)
		}
		var text strings.Builder
		for i := 0; i < 10; i++ {
			fmt.Fprintf(&text, "## Part %d\n%s\n", i, strings.Repeat("words ", 2<<10/6))
		}
		doc := create(t, lead, "size-versions", "Twenty KB", text.String())
		for n := int64(2); n <= 50; n++ {
			save(t, lead, doc.Doc, n-1, text.String()+fmt.Sprintf("\nEdit %d.\n", n))
		}
		ctx := context.Background()
		var stored, event int64
		if err := w.Store().R.QueryRowContext(ctx, `SELECT MAX(LENGTH(text) + LENGTH(sections)) FROM document_version`).Scan(&stored); err != nil {
			t.Fatal(err)
		}
		if err := w.Store().R.QueryRowContext(ctx, `SELECT MAX(LENGTH(payload)) FROM event WHERE type = 'doc.saved'`).Scan(&event); err != nil {
			t.Fatal(err)
		}
		if stored > 256<<10 || event > 2<<10 {
			t.Errorf("a stored version is %d bytes at most (256 KB), doc.saved %d (2 KB)", stored, event)
		}
		w.Check(t)
	})
}
