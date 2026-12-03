package doc_test

import (
	"context"
	"net/http"
	"testing"

	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/doc"
	"baton/internal/store"
	"baton/internal/testenv"
)

// R364 with design documents: an archived workspace's documents take no
// write, a member's doc.list of it is refused while an operator still
// reads it, and the docs line every reply's notices carry
// (doc.DocsLines, read across the agent's workspaces) leaves its sections
// out. Restoring brings each back.
func TestArchivedWorkspaceDocs(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newStaleWorld(t, engine)
		member := w.Human("dev", apitest.Member, apitest.PA)
		d1, d2 := w.raise(), w.raise()
		key := w.create(w.plan, staleText(d1, d2))
		w.answer(d1)
		w.answer(d2)
		lines := &doc.DocsLines{}
		const line = "docs: Baton asks you to update 2 sections in PA (doc.stale)"
		check := func(when string, live bool) {
			t.Helper()
			got, err := lines.Line(core.WithClock(context.Background(), w.Clock), w.Store().R, w.ActorID("plan-1"))
			if err != nil || (got == line) != live {
				t.Errorf("%s: plan-1's notice docs line is %q (%v), want PA's line %v", when, got, err, live)
			}
			wantWrite := map[bool]int{true: http.StatusCreated, false: http.StatusConflict}[live]
			for who, c := range map[string]*apitest.Client{"a member": member, "an operator": w.lead} {
				if r := c.Call("doc.comment", apitest.P{"ws": apitest.PA, "doc": key}, body{"section": "h2", "body": who + " " + when}); r.Status != wantWrite {
					t.Errorf("%s: doc.comment in PA by %s is %d, want %d", when, who, r.Status, wantWrite)
				}
			}
			wantList := map[bool]int{true: http.StatusOK, false: http.StatusConflict}[live]
			if r := member.Call("doc.list", apitest.P{"ws": apitest.PA}, nil); r.Status != wantList {
				t.Errorf("%s: a member's doc.list of PA is %d, want %d", when, r.Status, wantList)
			}
			w.lead.Call("doc.list", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK)
			// doc.prefs names the workspace in its body and is set as the
			// workspace is read: by anyone while it is live, by an operator
			// only while it is archived.
			prefs := body{"workspace": apitest.PA, "comments": "under"}
			if r := member.Call("doc.prefs", nil, prefs); r.Status != wantList {
				t.Errorf("%s: a member's doc.prefs in PA is %d, want %d", when, r.Status, wantList)
			}
			w.lead.Call("doc.prefs", nil, prefs).WantStatus(t, http.StatusOK)
		}
		check("before the archive", true)
		w.lead.Call("workspace.archive", apitest.P{"ws": apitest.PA}, body{}).WantStatus(t, http.StatusOK)
		check("after the archive", false)
		w.lead.Call("workspace.restore", apitest.P{"ws": apitest.PA}, body{}).WantStatus(t, http.StatusOK)
		check("after the restore", true)
		w.Check(t)
	})
}
