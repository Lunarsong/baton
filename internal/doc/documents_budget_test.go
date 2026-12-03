package doc_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestDocSectionTextWhole (R326): a section's text is never cut. A 16 KB
// section of quotes reads whole, though escaping carries the reply past
// 24 KB.
func TestDocSectionTextWhole(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		text := "# Quotes\n" + strings.Repeat(`"`, 16<<10-len("# Quotes\n"))
		ack := create(t, w.Lead(), "quotes", "Quotes", text)
		if r := section(t, w.Lead(), ack.Doc, 1, "1"); r.Text != text {
			t.Errorf("the section reads %d bytes of text, want its %d whole", len(r.Text), len(text))
		}
		w.Check(t)
	})
}

// TestDocNamesMore (R326): a section whose names do not fit 24 KB counts
// the names it left out in names_more.
func TestDocNamesMore(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		var b strings.Builder
		b.WriteString("# Decisions\n")
		n := 0
		for b.Len()+len(fmt.Sprintf("PA-D%d ", n+1)) <= 16<<10 {
			n++
			fmt.Fprintf(&b, "PA-D%d ", n)
		}
		ack := create(t, w.Lead(), "names-more", "Many decisions", b.String())
		r := w.Lead().Call("doc.read", apitest.P{"ws": apitest.PA, "doc": ack.Doc, "section": "1"}, nil).WantSuccess(t)
		var out api.DocReadOut
		r.JSON(t, &out)
		if out.NamesMore == 0 || len(out.Names)+out.NamesMore != n {
			t.Errorf("a section naming %d decisions gives %d names and names_more %d", n, len(out.Names), out.NamesMore)
		}
		if len(r.Body) > 24<<10 {
			t.Errorf("the section reads %d bytes, over 24 KB", len(r.Body))
		}
		w.Check(t)
	})
}

// TestDocHistoryBudget (R326): the diff of two 245 KB versions rewritten
// whole is cut at a section to fit 32 KB, says truncated with the sections
// left out counted, and its fix points to reading the diff a section at a
// time, which section gives.
func TestDocHistoryBudget(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		version := func(word string) string {
			var b strings.Builder
			for i := 0; i < 60; i++ {
				fmt.Fprintf(&b, "## Part %02d\n%s\n", i, strings.Repeat(word+" ", 680))
			}
			return b.String()
		}
		ack := create(t, lead, "history-budget", "Rewritten", version("alpha"))
		save(t, lead, ack.Doc, 1, version("omega"))
		r := lead.Call("doc.history", apitest.P{"ws": apitest.PA, "doc": ack.Doc, "from": "1", "to": "2"}, nil).WantSuccess(t)
		var h api.DocHistoryOut
		r.JSON(t, &h)
		if len(r.Body) > 32<<10 || !h.Truncated || len(h.Diff) == 0 || len(h.Diff)+h.SectionsMore != 60 || !strings.Contains(h.Fix, "section") {
			t.Fatalf("the diff of two 245 KB versions: %d bytes, truncated %v, %d sections and %d more, fix %q; want at most 32 KB, cut, 60 in all",
				len(r.Body), h.Truncated, len(h.Diff), h.SectionsMore, h.Fix)
		}
		var one api.DocHistoryOut
		lead.Call("doc.history", apitest.P{"ws": apitest.PA, "doc": ack.Doc, "from": "1", "to": "2", "section": "h60"}, nil).WantSuccess(t).JSON(t, &one)
		if len(one.Diff) != 1 || one.Diff[0].ID != "h60" || len(one.Diff[0].Words) < 8000 || one.Truncated {
			t.Errorf("section h60's diff: %d sections, truncated %v", len(one.Diff), one.Truncated)
		}
		lead.Call("doc.history", apitest.P{"ws": apitest.PA, "doc": ack.Doc, "section": "h60"}, nil).WantStatus(t, http.StatusBadRequest)
		w.Check(t)
	})
}

// TestSectionRenameNeedsBody (R326): a heading changed at the same place
// keeps its section's id only when at least half its body's words are
// kept; otherwise it is a section removed and one added.
func TestSectionRenameNeedsBody(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		v1 := "# A\nIntro.\n\n## Old\nAlpha beta gamma delta, see PA-D1.\n\n## C\nEnd.\n"
		other := create(t, lead, "rename-other", "Replaced", v1)
		save(t, lead, other.Doc, 1, "# A\nIntro.\n\n## New\nSomething else entirely.\n\n## C\nEnd.\n")
		if got := outline(t, lead, other.Doc, 2); got != "h1 h4 h3" {
			t.Errorf("a delete and an add between two kept sections: ids %q, want h1 h4 h3", got)
		}
		var h api.DocHistoryOut
		lead.Call("doc.history", apitest.P{"ws": apitest.PA, "doc": other.Doc, "from": "1", "to": "2"}, nil).WantSuccess(t).JSON(t, &h)
		changes := map[string]string{}
		for _, c := range h.Diff {
			changes[c.ID] = c.Change
		}
		if changes["h2"] != "removed" || changes["h4"] != "added" || len(changes) != 2 {
			t.Errorf("the diff of a delete and an add: %v, want h2 removed and h4 added", changes)
		}
		if r := section(t, lead, other.Doc, 1, "h2"); len(r.Names) != 1 {
			t.Errorf("version 1's h2 keeps its names: %+v", r.Names)
		}
		same := create(t, lead, "rename-same", "Renamed", v1)
		save(t, lead, same.Doc, 1, "# A\nIntro.\n\n## Renamed\nAlpha beta gamma delta, see PA-D1. And more.\n\n## C\nEnd.\n")
		if got := outline(t, lead, same.Doc, 2); got != "h1 h2 h3" {
			t.Errorf("a rename with its body mostly kept: ids %q, want h1 h2 h3", got)
		}
		w.Check(t)
	})
}
