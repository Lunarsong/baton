package doc_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// commits is a file's history of n commits: commit i adds section i, so
// version n has n sections; commit 1 is the oldest.
func commits(n int) []map[string]any {
	var out []map[string]any
	text := "# Guest checkout\nWhy a guest pays without an account.\n"
	for i := 1; i <= n; i++ {
		if i > 1 {
			text += fmt.Sprintf("\n## Part %d\nWhat part %d holds.\n", i, i)
		}
		out = append(out, map[string]any{"commit": fmt.Sprintf("%07x", 0xa000+i), "at": int64(1760000000000 + int64(i)*86400000),
			"handle": fmt.Sprintf("dev-%d", i%3), "message": fmt.Sprintf("Change %d", i), "text": text})
	}
	return out
}

// stored is one imported version as document_version holds it.
type stored struct {
	Number                       int64
	Text, Hash, Commit, Note, By string
}

func versions(t *testing.T, w *apitest.World, doc string) []stored {
	t.Helper()
	rows, err := w.Store().R.QueryContext(context.Background(), `SELECT v.number, v.text, v.body_hash, COALESCE(v.import_commit, ''),
		COALESCE(v.note, ''), a.handle FROM document_version v JOIN ticket k ON k.id = v.ticket_id JOIN actor a ON a.id = v.saved_by
		WHERE k.number = ? ORDER BY v.number`, strings.TrimPrefix(doc, "PA-"))
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []stored
	for rows.Next() {
		var s stored
		if err := rows.Scan(&s.Number, &s.Text, &s.Hash, &s.Commit, &s.Note, &s.By); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

// TestImportVersionOneAndHistory is section 7's import fact (BAT-D53,
// R201): write-2 imports a file of 9 commits as version 1, its history
// unticked, then another with its history ticked: 9 versions in the
// commits' order, each with its commit, its author's handle, date and
// message as its note, and body_hash the sha256 of its text, read back
// whole (R333). Each document's ticket rebuilds from its events (R324).
func TestImportVersionOneAndHistory(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		agent := w.Agent("write-2", "box-a", "implementer", apitest.WithBinding("off"), apitest.WithScopes("read", "write"))
		var arc api.TicketCreateOut
		w.Lead().Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "import:arc", "title": "Guest checkout"}).
			WantStatus(t, http.StatusCreated).JSON(t, &arc)
		hist := commits(9)
		last := hist[8]["text"].(string)

		var one api.DocAck
		agent.Call("doc.import", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "import:1", "title": "Guest checkout: the design",
			"text": last, "repo_path": "docs/design/guest-checkout.md", "repo_commit": "3be42a0", "about": []string{arc.Ticket.Key}}).
			WantStatus(t, http.StatusCreated).JSON(t, &one)
		if one.Version != 1 {
			t.Fatalf("history unticked: version %d, want 1", one.Version)
		}
		vs := versions(t, w, one.Doc)
		if len(vs) != 1 || vs[0].Text != last || vs[0].Commit != "3be42a0" || vs[0].By != "write-2" ||
			vs[0].Note != "Imported from a repository: docs/design/guest-checkout.md at 3be42a0" {
			t.Errorf("history unticked: %+v", vs)
		}

		var all api.DocAck
		agent.Call("doc.import", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "import:2", "title": "Guest checkout, its history",
			"text": last, "repo_path": "docs/design/guest-checkout.md", "repo_commit": "3be42a0", "history": hist}).
			WantStatus(t, http.StatusCreated).JSON(t, &all)
		if all.Version != 9 {
			t.Fatalf("history ticked: version %d, want 9", all.Version)
		}
		vs = versions(t, w, all.Doc)
		if len(vs) != 9 {
			t.Fatalf("history ticked: %d versions stored, want 9", len(vs))
		}
		for i, v := range vs {
			h := hist[i]
			sum := sha256.Sum256([]byte(v.Text))
			note := fmt.Sprintf("%s, 2025-10-%02d, commit %s: Change %d", h["handle"], 9+i+1, h["commit"], i+1)
			if v.Number != int64(i+1) || v.Text != h["text"] || v.Commit != h["commit"] || v.Hash != hex.EncodeToString(sum[:]) ||
				v.Note != note || v.By != "write-2" {
				t.Errorf("version %d: %+v; want commit %s, note %q, its text and its sha256", i+1, v, h["commit"], note)
			}
		}
		// The history reads newest first, each named by its importer, and
		// each row names its commit (R337).
		hs := history(t, w.Lead(), all.Doc)
		if len(hs.Versions) != 9 || hs.Versions[0].Number != 9 || !strings.Contains(hs.Versions[8].Note, "Change 1") {
			t.Errorf("doc.history: %+v", hs.Versions)
		}
		for i, v := range hs.Versions {
			if want := hist[len(hist)-1-i]["commit"]; v.ImportCommit != want {
				t.Errorf("doc.history's version %d: import_commit %q, want %q", v.Number, v.ImportCommit, want)
			}
		}
		// Each version's sections were split against the one before: the
		// first section keeps its id through all nine.
		if a, b := outline(t, w.Lead(), all.Doc, 1), outline(t, w.Lead(), all.Doc, 9); !strings.HasPrefix(b, a+" ") || a != "h1" {
			t.Errorf("version 1's sections %q, version 9's %q: want version 9's to keep version 1's id first", a, b)
		}
		w.Check(t)
	})
}

// TestImportSectionIds: each imported version is split against the one
// before it, above every id an earlier one used, as doc.save splits and
// B3a's doc_section_ids re-splits: a removed section's id never comes back,
// and a section added above keeps the others' ids.
func TestImportSectionIds(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		texts := []string{"# A\nx\n\n# B\ny\n", "# A\nx\n", "# A\nx\n\n# C\nz\n", "# Preface\np\n\n# A\nx\n\n# C\nz\n"}
		var hist []map[string]any
		for i, s := range texts {
			hist = append(hist, map[string]any{"commit": fmt.Sprintf("%07x", 0xb000+i), "at": 1760000000000, "handle": "dev", "message": "m", "text": s})
		}
		var ack api.DocAck
		w.Lead().Call("doc.import", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "ids:1", "title": "Ids", "text": texts[3], "history": hist}).
			WantStatus(t, http.StatusCreated).JSON(t, &ack)
		for n, want := range []string{"h1 h2", "h1", "h1 h3", "h4 h1 h3"} {
			if got := outline(t, w.Lead(), ack.Doc, int64(n+1)); got != want {
				t.Errorf("version %d's sections %q, want %q", n+1, got, want)
			}
		}
		w.Check(t)
	})
}

// TestImportRefusals: what an import refuses, nothing stored by any. A
// version that does not split names its commit; the last commit differs
// from the file; history past 200 commits, a version past 256 KB and a body
// past 1 MB; stage, which the schema does not define (R337).
func TestImportRefusals(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		lead := w.Lead()
		imp := func(key string, b body) *apitest.Response {
			b["idempotency_key"], b["title"] = key, "Refused"
			return lead.Call("doc.import", apitest.P{"ws": apitest.PA}, b)
		}
		hist := commits(3)
		hist[1]["text"] = "# Part\n" + strings.Repeat("word ", 4000)
		p := imp("refuse:1", body{"text": hist[2]["text"], "history": hist}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeDocInvalid)
		if !strings.HasPrefix(p.Field, "history[1].text") || !strings.Contains(p.Detail, "Commit 000a002") {
			t.Errorf("an unsplittable commit: field %q, detail %q; want history[1].text naming 000a002", p.Field, p.Detail)
		}
		hist = commits(3)
		p = imp("refuse:2", body{"text": "# Other\n", "history": hist}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeDocInvalid)
		if p.Field != "text" || !strings.Contains(p.Detail, "000a003") {
			t.Errorf("text past the last commit: field %q, detail %q", p.Field, p.Detail)
		}
		imp("refuse:3", body{"text": "# A\n", "history": commits(201)}).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		imp("refuse:4", body{"text": "# A\n" + strings.Repeat("a", 256<<10)}).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		big := commits(5)
		for _, h := range big {
			h["text"] = "# A\n" + strings.Repeat("words and ", 25000)
		}
		imp("refuse:5", body{"text": big[4]["text"], "history": big}).WantStatus(t, http.StatusRequestEntityTooLarge)
		p = imp("refuse:6", body{"text": "# A\n", "stage": true}).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		if p.Field != "stage" || !strings.Contains(p.Detail, "unexpected property") {
			t.Errorf("stage: field %q, detail %q; want stage, an unexpected property", p.Field, p.Detail)
		}
		var l api.DocListOut
		lead.Call("doc.list", apitest.P{"ws": apitest.PA}, nil).WantSuccess(t).JSON(t, &l)
		if len(l.Docs) != 0 {
			t.Errorf("a refused import stored %+v", l.Docs)
		}
		w.Check(t)
	})
}

// TestAboutLinksMade (R337): doc.create and doc.import, each about the
// ticket PA-1, both leave a link from the new document to PA-1, made by
// newDocument for both.
func TestAboutLinksMade(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		lead := w.Lead()
		var tk api.TicketCreateOut
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "about:t", "title": "Guest checkout"}).
			WantStatus(t, http.StatusCreated).JSON(t, &tk)
		var made, imported api.DocAck
		lead.Call("doc.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "about:c", "title": "Made", "text": "# Made\n",
			"about": []string{tk.Ticket.Key}}).WantStatus(t, http.StatusCreated).JSON(t, &made)
		lead.Call("doc.import", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "about:i", "title": "Imported", "text": "# Imported\n",
			"about": []string{tk.Ticket.Key}}).WantStatus(t, http.StatusCreated).JSON(t, &imported)
		for _, doc := range []string{made.Doc, imported.Doc} {
			var n int
			if err := w.Store().R.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM link l JOIN ticket d ON d.id = l.ticket_id
				JOIN ticket a ON a.id = l.target_ticket_id WHERE d.workspace_id = ? AND d.number = ? AND a.number = ?`, w.WS(apitest.PA),
				strings.TrimPrefix(doc, apitest.PA+"-"), strings.TrimPrefix(tk.Ticket.Key, apitest.PA+"-")).Scan(&n); err != nil {
				t.Fatal(err)
			}
			if n != 1 {
				t.Errorf("%s holds %d links to %s, want 1", doc, n, tk.Ticket.Key)
			}
		}
		w.Check(t)
	})
}

// TestExportRoundTrip: doc.export gives the current version's plain
// markdown, and importing it into a new document gives the same text and
// the same sections.
func TestExportRoundTrip(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		lead := w.Lead()
		ack := create(t, lead, "rt:1", "Round trip", "# Intro\nWhy.\n\n## How\nLike `doc.read` says.\n")
		ack = save(t, lead, ack.Doc, 1, "# Intro\nWhy, now.\n\n## How\nLike `doc.read` says.\n\n## Later\nWhat waits.\n")
		var ex api.DocExportOut
		lead.Call("doc.export", apitest.P{"ws": apitest.PA, "doc": ack.Doc}, nil).WantSuccess(t).JSON(t, &ex)
		if ex.Text != "# Intro\nWhy, now.\n\n## How\nLike `doc.read` says.\n\n## Later\nWhat waits.\n" || len(ex.Pictures) != 0 {
			t.Fatalf("export: %+v", ex)
		}
		var back api.DocAck
		lead.Call("doc.import", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "rt:2", "title": "Round trip, again", "text": ex.Text}).
			WantStatus(t, http.StatusCreated).JSON(t, &back)
		var again api.DocExportOut
		lead.Call("doc.export", apitest.P{"ws": apitest.PA, "doc": back.Doc}, nil).WantSuccess(t).JSON(t, &again)
		if again.Text != ex.Text {
			t.Errorf("the round trip's text %q, want %q", again.Text, ex.Text)
		}
		headings := func(doc string) (hs []string) {
			var r api.DocReadOut
			lead.Call("doc.read", apitest.P{"ws": apitest.PA, "doc": doc}, nil).WantSuccess(t).JSON(t, &r)
			for _, s := range r.Outline {
				hs = append(hs, fmt.Sprintf("%d %s %s", s.Level, s.ID, s.Heading))
			}
			return hs
		}
		if a, b := headings(ack.Doc), headings(back.Doc); strings.Join(a, "|") != strings.Join(b, "|") || len(a) != 3 {
			t.Errorf("sections %v after the round trip, want %v", b, a)
		}
		w.Check(t)
	})
}
