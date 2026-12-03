package app_test

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"baton/internal/app"
	"baton/internal/attach"
	"baton/internal/blobstore"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/textstore"
)

// redactsColumn is a test's redactor for one column.
type redactsColumn string

func (r redactsColumn) Covers(c textstore.Column) bool { return c.Name() == string(r) }

func (redactsColumn) Redact(*core.Cmd, textstore.Column, textstore.Target, string) (textstore.Change, error) {
	return textstore.Change{}, nil
}

// TestNewRefusesWithoutRedactorStoreOrResolver (slice 4 plan, section 4's
// fail-closed start): app.New refuses to start with no blob store, with
// no attachment-reference resolver, or with a registered text column no
// redactor covers, so neither a file nor a reference to one is kept where
// a redaction cannot reach it; with the attach module and a redactor for
// every column, it starts. Guard redactor_required.
func TestNewRefusesWithoutRedactorStoreOrResolver(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		oldStore, oldRefs := attach.Store(), core.AttachmentResolver()
		t.Cleanup(textstore.Saved())
		t.Cleanup(func() { attach.UseStore(oldStore); core.UseAttachmentRefs(oldRefs) })
		refuses := func(why string, opts app.Options) {
			t.Helper()
			opts.Logger = logger
			a, err := app.New(ctx, serverConfig(t, engine), opts)
			if err == nil {
				a.Close()
				t.Fatalf("app.New started though %s", why)
			}
			if !strings.Contains(err.Error(), why) {
				t.Fatalf("app.New refused for another reason than %q: %v", why, err)
			}
		}

		attach.UseStore(nil)
		core.UseAttachmentRefs(nil)
		refuses("no blob store is registered", app.Options{Modules: without(t, "attach")})
		attach.UseStore(blobstore.Disk(t.TempDir()))
		refuses("no attachment-reference resolver is registered", app.Options{Modules: without(t, "attach")})

		col := textstore.Column{Object: "test", Table: "test_text", Column: "words"}
		textstore.Register(col)
		refuses("no redactor covers test_text.words", app.Options{})
		textstore.UseRedactor(redactsColumn(col.Name()))

		attach.UseStore(nil)
		core.UseAttachmentRefs(nil)
		a, err := app.New(ctx, serverConfig(t, engine), app.Options{Logger: logger})
		if err != nil {
			t.Fatalf("app.New with the attach module and a redactor for every column: %v", err)
		}
		defer a.Close()
		if attach.Store() == nil || core.AttachmentResolver() == nil {
			t.Fatal("the attach module's Provide registered no blob store or no resolver")
		}
	})
}
