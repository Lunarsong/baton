package doc_test

import (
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

// TestImportRepoPathInside (R362): doc.import refuses a repository path
// that leaves the repository, since version 1's note names it: a `..`
// segment, a leading `/`, a backslash or a colon, as mdref.LocalPath
// refuses them, each 422 doc_invalid on repo_path, storing nothing. A path
// inside, with a name that only holds dots, is taken.
func TestImportRepoPathInside(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		lead := w.Lead()
		imp := func(key, repoPath string) *apitest.Response {
			return lead.Call("doc.import", apitest.P{"ws": apitest.PA}, body{"idempotency_key": key, "title": "Plan",
				"text": "# Plan\nWhy.\n", "repo_path": repoPath})
		}
		for i, bad := range []string{"../outside/notes.md", "docs/../../notes.md", "docs/../notes.md", "..", "docs/..", "/notes.md", `docs\notes.md`, "C:notes.md", "docs/a:b.md"} {
			p := imp(fmt.Sprintf("bad:%d", i), bad).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeDocInvalid)
			if p.Field != "repo_path" || !strings.HasPrefix(p.Detail, "The repository path "+bad+" ") || p.Fix == "" {
				t.Errorf("repo_path %q: field %q, detail %q, fix %q; want repo_path, naming the path as sent, with a fix", bad, p.Field, p.Detail, p.Fix)
			}
		}
		var l api.DocListOut
		lead.Call("doc.list", apitest.P{"ws": apitest.PA}, nil).WantSuccess(t).JSON(t, &l)
		if len(l.Docs) != 0 {
			t.Errorf("a refused repository path stored %+v", l.Docs)
		}
		var ack api.DocAck
		imp("good", "docs/notes..v2/plan.md").WantStatus(t, http.StatusCreated).JSON(t, &ack)
		if v := versions(t, w, ack.Doc); len(v) != 1 || !strings.Contains(v[0].Note, "docs/notes..v2/plan.md") {
			t.Errorf("version 1 %+v, want its note naming docs/notes..v2/plan.md", v)
		}
		w.Check(t)
	})
}
