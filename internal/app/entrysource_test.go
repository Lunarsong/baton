package app_test

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"baton/internal/app"
	"baton/internal/config"
	"baton/internal/deps"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// TestNewRefusesWithoutEntrySource checks ruling R33's fail-closed start:
// with no entry source registered, app.New refuses to start, so the guards
// that read a ticket's entries (a goal before ready, requires_handoff, no
// open findings or questions) can never pass for want of one; with the
// entry module, whose Provide registers the source, it starts.
func TestNewRefusesWithoutEntrySource(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		old := ticket.Entries()
		t.Cleanup(func() { ticket.UseEntries(old) })

		var without []deps.Module
		for _, m := range app.Modules() {
			if m.Name != "entry" {
				without = append(without, m)
			}
		}
		if len(without) != len(app.Modules())-1 {
			t.Fatalf("app.Modules() has no entry module: %d modules", len(app.Modules()))
		}
		ticket.UseEntries(nil)
		a, err := app.New(ctx, serverConfig(t, engine), app.Options{Modules: without, Logger: logger})
		if err == nil {
			a.Close()
			t.Fatal("app.New started with no entry source registered")
		}
		if !strings.Contains(err.Error(), "no entry source is registered") {
			t.Fatalf("app.New refused for another reason: %v", err)
		}

		ticket.UseEntries(nil)
		a, err = app.New(ctx, serverConfig(t, engine), app.Options{Logger: logger})
		if err != nil {
			t.Fatalf("app.New with the entry module: %v", err)
		}
		defer a.Close()
		if ticket.Entries() == nil {
			t.Fatal("the entry module's Provide registered no entry source")
		}
	})
}

// serverConfig is a server's config on a fresh database of the engine.
func serverConfig(t *testing.T, engine store.Engine) config.Config {
	t.Helper()
	cfg := config.Default()
	cfg.Data = t.TempDir()
	cfg.Listen = "127.0.0.1:0"
	cfg.PublicURL = "http://127.0.0.1:8081"
	cfg.NonDurable = true
	if engine == store.Postgres {
		cfg.DatabaseURL = testenv.DSN(t, engine)
	}
	return cfg
}
