package doc_test

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

func outline(t *testing.T, c *apitest.Client, doc string, version int64) string {
	t.Helper()
	var r api.DocReadOut
	c.Call("doc.read", apitest.P{"ws": apitest.PA, "doc": doc, "version": fmt.Sprint(version)}, nil).WantSuccess(t).JSON(t, &r)
	var ids []string
	for _, o := range r.Outline {
		ids = append(ids, o.ID)
	}
	return strings.Join(ids, " ")
}

// TestSectionIdsNeverReused (P2's A): through doc.save and doc.restore, a
// section added after a removal, or after a restore, takes an id no
// version of the document has used.
func TestSectionIdsNeverReused(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		ack := create(t, lead, "ids-1", "Ids", "# A\n\n## B\n\n## C\n")
		save(t, lead, ack.Doc, 1, "# A\n\n## B\n")
		save(t, lead, ack.Doc, 2, "# A\n\n## B\n\n## D\n")
		lead.Call("doc.restore", apitest.P{"ws": apitest.PA, "doc": ack.Doc}, body{"of": 1, "expected_version": 3}).WantSuccess(t)
		save(t, lead, ack.Doc, 4, "# A\n\n## B\n\n## C\n\n## E\n")
		for n, want := range map[int64]string{1: "h1 h2 h3", 2: "h1 h2", 3: "h1 h2 h4", 4: "h1 h2 h3", 5: "h1 h2 h3 h5"} {
			if got := outline(t, lead, ack.Doc, n); got != want {
				t.Errorf("version %d's ids %q, want %q", n, got, want)
			}
		}
		w.Check(t)
	})
}

// TestDocWorkspaceScope: a document read from a workspace the caller is not
// in is a 404, and another workspace's list never shows it.
func TestDocWorkspaceScope(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		ack := create(t, w.Lead(), "scope-1", "Secret plans", "# Intro\nSecret plans.\n")
		out := w.Human("outsider", apitest.Member, apitest.PB)
		for op, p := range map[string]apitest.P{
			"doc.read":    {"ws": apitest.PA, "doc": ack.Doc},
			"doc.history": {"ws": apitest.PA, "doc": ack.Doc},
			"doc.list":    {"ws": apitest.PA},
		} {
			out.Call(op, p, nil).WantStatus(t, http.StatusNotFound)
		}
		out.Call("doc.read", apitest.P{"ws": apitest.PB, "doc": ack.Doc}, nil).WantStatus(t, http.StatusNotFound)
		var page api.DocListOut
		out.Call("doc.list", apitest.P{"ws": apitest.PB}, nil).WantSuccess(t).JSON(t, &page)
		if len(page.Docs) != 0 {
			t.Errorf("PB's doc.list shows %+v, want no document", page.Docs)
		}
		w.Check(t)
	})
}

// TestDocSaveRace: two writes from one version at once, a save beside a
// save and a save beside a restore, run one after the other under the
// workspace's lock: one is saved, the other is a 409 version_conflict, and
// the versions run 1 to current with no gap.
func TestDocSaveRace(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		pat := w.Human("pat", apitest.Member, apitest.PA)
		ack := create(t, lead, "race-1", "Race", "# Intro\nVersion 1.\n")
		p := apitest.P{"ws": apitest.PA, "doc": ack.Doc}
		for cur := int64(1); cur <= 6; cur++ {
			var second func() *apitest.Response
			if cur%2 == 1 {
				second = func() *apitest.Response {
					return pat.Call("doc.save", p, body{"expected_version": cur, "text": fmt.Sprintf("# Intro\nPat %d.\n", cur)})
				}
			} else {
				second = func() *apitest.Response { return pat.Call("doc.restore", p, body{"of": 1, "expected_version": cur}) }
			}
			var got [2]*apitest.Response
			var wg sync.WaitGroup
			wg.Add(2)
			go func() {
				defer wg.Done()
				got[0] = lead.Call("doc.save", p, body{"expected_version": cur, "text": fmt.Sprintf("# Intro\nLead %d.\n", cur)})
			}()
			go func() { defer wg.Done(); got[1] = second() }()
			wg.Wait()
			ok, conflict := 0, 0
			for _, r := range got {
				switch {
				case r.Status == http.StatusOK:
					ok++
				case r.Status == http.StatusConflict && strings.Contains(string(r.Body), problem.CodeVersionConflict):
					conflict++
				}
			}
			if ok != 1 || conflict != 1 {
				t.Fatalf("from version %d: answers %d and %d (%s / %s), want one saved and one version_conflict",
					cur, got[0].Status, got[1].Status, got[0].Body, got[1].Body)
			}
		}
		h := history(t, lead, ack.Doc)
		for i, v := range h.Versions {
			if v.Number != int64(7-i) {
				t.Errorf("history[%d] is version %d, want %d", i, v.Number, 7-i)
			}
		}
		if len(h.Versions) != 7 {
			t.Errorf("history holds %d versions, want 7", len(h.Versions))
		}
		w.Check(t)
	})
}

// TestDocManyNames: a text whose 64 sections each name the same 512
// tickets saves on both engines; the names are looked up once each, never
// one SQL variable per section's mention (SQLite allows 32,766).
func TestDocManyNames(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		var text strings.Builder
		for s := 0; s < 64; s++ {
			fmt.Fprintf(&text, "## S%d\n", s)
			for i := 1; i <= 512; i++ {
				fmt.Fprintf(&text, "PA-%d ", i)
			}
			text.WriteString("\n")
		}
		create(t, w.Lead(), "many-names", "Many names", text.String())
		w.Check(t)
	})
}
