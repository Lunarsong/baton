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
)

// TestNewRefusesWithoutProposalHook (follow-up plan, section 11: "a
// missing hook passes proposals"): app.New refuses to start with no
// proposal hook registered, as it does without an entry, wait or decision
// source, so an approval naming a proposal never meets no check of it;
// with the proposal module, whose Provide registers the hook, it starts.
// Guard proposal_hook.
func TestNewRefusesWithoutProposalHook(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		old := core.Proposals()
		t.Cleanup(func() { core.UseProposals(old) })

		core.UseProposals(nil)
		a, err := app.New(ctx, serverConfig(t, engine), app.Options{Modules: without(t, "proposal"), Logger: logger})
		if err == nil {
			a.Close()
			t.Fatal("app.New started with no proposal hook registered")
		}
		if !strings.Contains(err.Error(), "no proposal hook is registered") {
			t.Fatalf("app.New refused for another reason: %v", err)
		}

		core.UseProposals(nil)
		a, err = app.New(ctx, serverConfig(t, engine), app.Options{Logger: logger})
		if err != nil {
			t.Fatalf("app.New with the proposal module: %v", err)
		}
		defer a.Close()
		if core.Proposals() == nil {
			t.Fatal("the proposal module's Provide registered no proposal hook")
		}
	})
}
