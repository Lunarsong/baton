package app_test

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"baton/internal/app"
	"baton/internal/claim"
	"baton/internal/core"
	"baton/internal/identity"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
	"baton/internal/wait"
)

// TestNewRefusesWithoutClaimHooks (slice 3 plan, section 4; R33): app.New
// refuses to start while any of the claim package's six hooks is
// unregistered, naming each missing one, and starts with the claim-hooks
// module wiring them.
func TestNewRefusesWithoutClaimHooks(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		wire := func() {
			ticket.UseClaims(claim.Source{})
			identity.UseClaimEnder(claim.EndForSessions)
			identity.UseUnhanded(claim.Unhanded)
			core.UseAudience("claim", claim.Audience)
			wait.UseHolder(claim.HolderOf)
			wait.OnLastClosed(claim.Unblocked)
		}
		t.Cleanup(wire)
		for _, tc := range []struct {
			want  string
			unset func()
		}{
			{"ticket's claim source", func() { ticket.UseClaims(nil) }},
			{"identity's claim ender", func() { identity.UseClaimEnder(nil) }},
			{"identity's reader of unhanded claims", func() { identity.UseUnhanded(nil) }},
			{"the holder's audience", func() { core.UseAudience("claim", nil) }},
			{"wait's holder resolver", func() { wait.UseHolder(nil) }},
			{"wait's last-close hook", func() { wait.OnLastClosed(nil) }},
		} {
			wire()
			tc.unset()
			a, err := app.New(ctx, serverConfig(t, engine), app.Options{Modules: without(t, "claim-hooks"), Logger: logger})
			if err == nil {
				a.Close()
				t.Fatalf("without %s: app.New started", tc.want)
			}
			if !strings.Contains(err.Error(), "no claim hooks are registered for "+tc.want) {
				t.Fatalf("without %s: app.New refused for another reason: %v", tc.want, err)
			}
		}
		ticket.UseClaims(nil)
		a, err := app.New(ctx, serverConfig(t, engine), app.Options{Logger: logger})
		if err != nil {
			t.Fatalf("with the claim-hooks module: %v", err)
		}
		a.Close()
	})
}
