package app_test

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"baton/internal/app"
	"baton/internal/core"
	"baton/internal/merge"
	"baton/internal/similar"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// TestNewRefusesWithoutFindHooks (find-step plan, section 7; R33): app.New
// refuses to start while ticket's finder or merger, or core's refusal
// recorder, is unregistered, naming each missing one, and starts with the
// find-hooks module wiring them.
func TestNewRefusesWithoutFindHooks(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		wire := func() {
			ticket.UseFinder(similar.Finder{})
			ticket.UseMerger(merge.Merger{})
			core.UseRefusalRecorder(ticket.RefusalRecorder(nil))
		}
		t.Cleanup(wire)
		for _, tc := range []struct {
			want  string
			unset func()
		}{
			{"ticket's finder", func() { ticket.UseFinder(nil) }},
			{"ticket's merger", func() { ticket.UseMerger(nil) }},
			{"core's refusal recorder", func() { core.UseRefusalRecorder(nil) }},
		} {
			wire()
			tc.unset()
			a, err := app.New(ctx, serverConfig(t, engine), app.Options{Modules: without(t, "find-hooks"), Logger: logger})
			if err == nil {
				a.Close()
				t.Fatalf("without %s: app.New started", tc.want)
			}
			if !strings.Contains(err.Error(), "no find hooks are registered for "+tc.want) {
				t.Fatalf("without %s: app.New refused for another reason: %v", tc.want, err)
			}
		}
		ticket.UseFinder(nil)
		a, err := app.New(ctx, serverConfig(t, engine), app.Options{Logger: logger})
		if err != nil {
			t.Fatalf("with the find-hooks module: %v", err)
		}
		a.Close()
	})
}
