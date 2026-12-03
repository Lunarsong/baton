package app_test

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"baton/internal/app"
	"baton/internal/claim"
	"baton/internal/digest"
	"baton/internal/focus"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// TestArcHookRequired (arcs plan, sections 2, 4 and 5; R33; R221 G12;
// R227's B1-G18; CMA-G1; CMA-G6; BAT-D22): app.New refuses to start while
// the claim package has no arc limits registered, the ticket package no
// focus placer, no ready filter, no arc place or no paused work, or the
// digest package no focus line, and starts with the arc-hooks module
// wiring all six.
func TestArcHookRequired(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		hooks := []struct {
			name, want string
			use        func(on bool)
		}{
			{"the arc limits", "no arc limits are registered", func(on bool) {
				claim.UseArcLimits(nil)
				if on {
					claim.UseArcLimits(focus.ClaimCheck)
				}
			}},
			{"the focus placer", "no focus placer is registered", func(on bool) {
				ticket.UsePlacer(nil)
				if on {
					ticket.UsePlacer(focus.PlaceArc)
				}
			}},
			{"the ready filter", "no focus ready filter is registered", func(on bool) {
				ticket.UseReadyFilter(nil)
				if on {
					ticket.UseReadyFilter(focus.ReadyFilter)
				}
			}},
			{"the arc place", "no focus arc place is registered", func(on bool) {
				ticket.UseArcPlace(nil)
				if on {
					ticket.UseArcPlace(focus.ArcPlace)
				}
			}},
			{"the paused work", "no focus paused work is registered", func(on bool) {
				ticket.UseHeldBy(nil)
				if on {
					ticket.UseHeldBy(focus.HeldBy)
				}
			}},
			{"the focus line", "no focus line is registered", func(on bool) {
				digest.UseFocusLine(nil)
				if on {
					digest.UseFocusLine(focus.DigestLine)
				}
			}},
		}
		wire := func(off int) {
			for i, h := range hooks {
				h.use(i != off)
			}
		}
		t.Cleanup(func() { wire(-1) })
		for i, c := range hooks {
			wire(i)
			a, err := app.New(ctx, serverConfig(t, engine), app.Options{Modules: without(t, "arc-hooks"), Logger: logger})
			if err == nil {
				a.Close()
				t.Fatalf("without %s: app.New started", c.name)
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Fatalf("without %s: app.New refused for another reason: %v", c.name, err)
			}
		}
		for _, h := range hooks {
			h.use(false)
		}
		a, err := app.New(ctx, serverConfig(t, engine), app.Options{Logger: logger})
		if err != nil {
			t.Fatalf("with the arc-hooks module: %v", err)
		}
		a.Close()
		if claim.ArcLimits() == nil || ticket.ArcPlacer() == nil || ticket.ArcReadyFilter() == nil || ticket.ArcPlaceHook() == nil ||
			ticket.HeldByHook() == nil {
			t.Fatal("the arc-hooks module registered no arc limits, no focus placer, no ready filter, no arc place or no paused work")
		}
	})
}
