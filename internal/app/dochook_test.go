package app_test

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"baton/internal/app"
	"baton/internal/doc"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestDocRefHookRequired (design-docs plan, section 4; R33): app.New
// refuses to start while the doc package has no reference hook, and
// starts with the doc-hooks module wiring it. Guard doc_ref_hook.
func TestDocRefHookRequired(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		hook := doc.RefChanges()
		t.Cleanup(func() { doc.UseRefChanges(hook) })
		doc.UseRefChanges(nil)
		a, err := app.New(ctx, serverConfig(t, engine), app.Options{Modules: without(t, "doc-hooks"), Logger: logger})
		if err == nil {
			a.Close()
			t.Fatal("without the doc-hooks module: app.New started")
		}
		if !strings.Contains(err.Error(), "no reference hook is registered with the doc package") {
			t.Fatalf("without the doc-hooks module: app.New refused for another reason: %v", err)
		}
		a, err = app.New(ctx, serverConfig(t, engine), app.Options{Logger: logger})
		if err != nil {
			t.Fatalf("with the doc-hooks module: %v", err)
		}
		a.Close()
		if doc.RefChanges() == nil {
			t.Fatal("the doc-hooks module registered no reference hook")
		}
	})
}
