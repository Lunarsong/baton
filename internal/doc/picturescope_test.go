package doc_test

import (
	"context"
	"image/color"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestImportPicturesNeedAttach (guard attach_scope, core's): an import that
// sends a picture needs the attach scope, as attachment.upload does. A
// connection with read and write alone is refused before a byte of the
// picture is stored, told that the text alone imports and who may add the
// scope; the text alone imports with write. With attach, the same key
// imports, once: a rerun answers with that import, whatever the
// connection it comes from holds. A picture another document has stored
// is no way around it.
func TestImportPicturesNeedAttach(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		plain := w.Agent("write-2", "box-a", "implementer", apitest.WithBinding("off"), apitest.WithScopes("read", "write"))
		attacher := w.Agent("write-2", "box-b", "implementer", apitest.WithBinding("off"), apitest.WithScopes("read", "write", "attach"))
		count := func(table string) (n int) {
			t.Helper()
			if err := w.Store().R.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM "+table).Scan(&n); err != nil {
				t.Fatal(err)
			}
			return n
		}
		flow := pic{"images/flow.png", pngOf(t, color.RGBA{200, 40, 40, 255})}
		text := "# Checkout\nThe flow:\n\n![flow](images/flow.png)\n"
		with := body{"idempotency_key": "scope:1", "title": "Checkout", "text": text}

		refused := func(what string, b body) {
			t.Helper()
			docs, files, tickets := count("document"), count("attachment"), count("ticket")
			_, before := storedFiles(t, w)
			p := importWith(t, plain, b, flow).WantProblem(t, http.StatusForbidden, problem.CodeScopeMissing)
			if p.Extra["scope"] != "attach" || p.Extra["ask"] == nil || p.WhoCan == nil {
				t.Errorf("%s: %+v, want scope attach, whom to ask and what to say", what, p)
			}
			if !strings.Contains(p.Detail, "attach") || !strings.Contains(p.Fix, "--no-pictures") || !strings.Contains(p.Fix, "Ask "+apitest.LeadHandle) {
				t.Errorf("%s: detail %q, fix %q, want attach named, whom to ask and the text alone", what, p.Detail, p.Fix)
			}
			if d, f, k := count("document"), count("attachment"), count("ticket"); d != docs || f != files || k != tickets {
				t.Errorf("%s: %d documents, %d attachments and %d tickets, want the %d, %d and %d before", what, d, f, k, docs, files, tickets)
			}
			if pending, now := storedFiles(t, w); len(pending) != 0 || len(now) != len(before) {
				t.Errorf("%s: the store holds %v pending and %v, want nothing more than %v", what, pending, now, before)
			}
		}
		refused("a first import", with)
		// Refused at the first picture, before it is read: one no text cites
		// is not what the refusal names.
		importWith(t, plain, with, pic{"images/other.png", flow.data}).WantProblem(t, http.StatusForbidden, problem.CodeScopeMissing)

		// The text alone needs write only, as JSON and as a form with no picture.
		var alone api.DocAck
		plain.Call("doc.import", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "scope:text", "title": "Checkout", "text": text}).
			WantStatus(t, http.StatusCreated).JSON(t, &alone)
		if len(alone.Warnings) != 1 || alone.Warnings[0].Code != "picture_missing" {
			t.Errorf("the text alone: warnings %+v, want the picture named as missing", alone.Warnings)
		}
		importWith(t, plain, body{"idempotency_key": "scope:form", "title": "Checkout", "text": text}).WantStatus(t, http.StatusCreated)

		var first, again api.DocAck
		importWith(t, attacher, with, flow).WantStatus(t, http.StatusCreated).JSON(t, &first)
		if n := len(attached(t, w, first.Doc)); n != 1 {
			t.Fatalf("with attach: %d attachments, want 1", n)
		}
		docs := count("document")
		importWith(t, plain, with, flow).WantStatus(t, http.StatusOK).JSON(t, &again)
		if again.Doc != first.Doc || count("document") != docs {
			t.Errorf("the rerun answered %s with %d documents, want %s and %d", again.Doc, count("document"), first.Doc, docs)
		}

		refused("the stored picture again", body{"idempotency_key": "scope:2", "title": "Checkout", "text": text})
		w.Check(t)
	})
}
