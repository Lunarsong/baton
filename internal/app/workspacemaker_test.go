package app_test

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"baton/internal/app"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workspace"
)

// TestNewRefusesWithoutWorkspaceMaker: setup.complete makes the first
// workspace through core's workspace maker (R364), so app.New refuses to
// start with none registered; with the workspace-maker module, whose
// Provide registers workspace's, it starts. Guard workspace_maker.
func TestNewRefusesWithoutWorkspaceMaker(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		old := core.Workspaces()
		t.Cleanup(func() { core.UseWorkspaceMaker(old) })

		core.UseWorkspaceMaker(nil)
		a, err := app.New(ctx, serverConfig(t, engine), app.Options{Modules: without(t, "workspace-maker"), Logger: logger})
		if err == nil {
			a.Close()
			t.Fatal("app.New started with no workspace maker registered")
		}
		if !strings.Contains(err.Error(), "no workspace maker is registered") {
			t.Fatalf("app.New refused for another reason: %v", err)
		}

		a, err = app.New(ctx, serverConfig(t, engine), app.Options{Logger: logger})
		if err != nil {
			t.Fatalf("app.New with the workspace-maker module: %v", err)
		}
		defer a.Close()
		if core.Workspaces() == nil {
			t.Fatal("the workspace-maker module's Provide registered no workspace maker")
		}
	})
}

// TestNewRefusesWithoutWorkspaceJoiner: approving a proposed workspace lets
// its proposer in through core's workspace joiner (BAT-4), so app.New
// refuses to start with none registered; with the workspace-maker module,
// whose Provide registers identity's, it starts. Guard workspace_joiner.
func TestNewRefusesWithoutWorkspaceJoiner(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		old := core.Joiner()
		t.Cleanup(func() { core.UseWorkspaceJoiner(old) })

		core.UseWorkspaceJoiner(nil)
		core.UseWorkspaceMaker(workspace.Maker{})
		a, err := app.New(ctx, serverConfig(t, engine), app.Options{Modules: without(t, "workspace-maker"), Logger: logger})
		if err == nil {
			a.Close()
			t.Fatal("app.New started with no workspace joiner registered")
		}
		if !strings.Contains(err.Error(), "no workspace joiner is registered") {
			t.Fatalf("app.New refused for another reason: %v", err)
		}

		a, err = app.New(ctx, serverConfig(t, engine), app.Options{Logger: logger})
		if err != nil {
			t.Fatalf("app.New with the workspace-maker module: %v", err)
		}
		defer a.Close()
		if core.Joiner() == nil {
			t.Fatal("the workspace-maker module's Provide registered no workspace joiner")
		}
	})
}
