package app_test

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"baton/internal/app"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
	"baton/internal/wait"
	"baton/internal/workspace"
)

// TestNewRefusesWithoutWorkflowHooks (slice 2d plan, section 4; R176):
// app.New refuses to start with no awaits-human hook or no remap hook
// registered, so config.change never meets an occupied awaits_human edit
// or a state map with nothing to carry it out; with the workflow-hooks
// module, whose Provide registers both, it starts. Guard workflow_hooks.
func TestNewRefusesWithoutWorkflowHooks(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		t.Cleanup(func() {
			workspace.UseAwaitsHuman(wait.AwaitsHuman)
			workspace.UseRemapper(ticket.Remap)
		})
		for _, tc := range []struct {
			name, want string
			set        func()
		}{
			{"no awaits-human hook", "no awaits-human hook is registered", func() { workspace.UseRemapper(ticket.Remap) }},
			{"no remap hook", "no remap hook is registered", func() { workspace.UseAwaitsHuman(wait.AwaitsHuman) }},
		} {
			workspace.UseAwaitsHuman(nil)
			workspace.UseRemapper(nil)
			tc.set()
			a, err := app.New(ctx, serverConfig(t, engine), app.Options{Modules: without(t, "workflow-hooks"), Logger: logger})
			if err == nil {
				a.Close()
				t.Fatalf("%s: app.New started", tc.name)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("%s: app.New refused for another reason: %v", tc.name, err)
			}
		}

		workspace.UseAwaitsHuman(nil)
		workspace.UseRemapper(nil)
		a, err := app.New(ctx, serverConfig(t, engine), app.Options{Logger: logger})
		if err != nil {
			t.Fatalf("app.New with the workflow-hooks module: %v", err)
		}
		defer a.Close()
		if workspace.AwaitsHumanHook() == nil || workspace.RemapperHook() == nil {
			t.Fatal("the workflow-hooks module's Provide registered no hook")
		}
	})
}
