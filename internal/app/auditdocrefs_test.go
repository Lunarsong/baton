package app_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"baton/internal/apitest"
	"baton/internal/app"
	"baton/internal/doc"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestAuditDocRefsWithoutServer (R485): baton audit verify runs its checks
// without New, so no server has set the doc package's reference hook. A
// document citing an operation that never resolved, in a family that
// exists, which its save kept out of its names (R336), still passes
// doc_refs_match, and the audit leaves no hook behind.
func TestAuditDocRefsWithoutServer(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		w := apitest.New(t, engine)
		w.Lead().Call("doc.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "doc-1", "title": "Guest checkout",
			"text": "# Guest checkout\n\nThe design.\n\n## Flow\n\nReads `ticket.frobnicate`, then `ticket.create`.\n"}).
			WantStatus(t, http.StatusCreated)
		var names []string
		rows, err := w.Store().R.QueryContext(ctx, "SELECT name FROM document_ref WHERE kind = 'operation' ORDER BY name")
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var n string
			if err := rows.Scan(&n); err != nil {
				t.Fatal(err)
			}
			names = append(names, n)
		}
		if rows.Close(); strings.Join(names, " ") != "ticket.create" {
			t.Fatalf("the save indexed operations %v, want only ticket.create", names)
		}

		hook := doc.RefChanges()
		t.Cleanup(func() { doc.UseRefChanges(hook) })
		doc.UseRefChanges(nil)
		r, err := app.AuditVerify(ctx, w.OpenReadOnly(t), w.Config())
		if err != nil {
			t.Fatal(err)
		}
		ran := false
		for _, c := range r.Checks {
			if strings.Contains(c.Name, "(doc_refs_match)") {
				ran = true
				if c.Err != nil {
					t.Errorf("doc_refs_match without a server's hook: %v", c.Err)
				}
			}
		}
		if !ran {
			t.Error("the audit ran no doc_refs_match")
		}
		if doc.RefChanges() != nil {
			t.Error("the audit left its reference hook set")
		}
	})
}
