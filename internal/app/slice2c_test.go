package app_test

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"baton/internal/app"
	"baton/internal/deps"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
	"baton/internal/wait"
)

// TestNewRefusesWithoutItemSource: as ruling R33 for entries, app.New
// refuses to start with no item source registered (slice 2c plan, section
// 4), so no_open items and the dropping of a closing ticket's items (F1)
// never pass for want of one; with the item module, whose Provide
// registers the source, it starts. Guard item_source.
func TestNewRefusesWithoutItemSource(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		old := ticket.Items()
		t.Cleanup(func() { ticket.UseItems(old) })

		ticket.UseItems(nil)
		a, err := app.New(ctx, serverConfig(t, engine), app.Options{Modules: without(t, "item"), Logger: logger})
		if err == nil {
			a.Close()
			t.Fatal("app.New started with no item source registered")
		}
		if !strings.Contains(err.Error(), "no item source is registered") {
			t.Fatalf("app.New refused for another reason: %v", err)
		}

		ticket.UseItems(nil)
		a, err = app.New(ctx, serverConfig(t, engine), app.Options{Logger: logger})
		if err != nil {
			t.Fatalf("app.New with the item module: %v", err)
		}
		defer a.Close()
		if ticket.Items() == nil {
			t.Fatal("the item module's Provide registered no item source")
		}
	})
}

// TestNewRefusesWithoutOwedSource: app.New refuses to start with no owed
// source registered (slice 2c plan, section 4), so board.get and
// ticket.list never leave out what the viewer owes for want of one; with
// the needs module it starts. Guard owed_source.
func TestNewRefusesWithoutOwedSource(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		old := ticket.Owed()
		t.Cleanup(func() { ticket.UseOwed(old) })

		ticket.UseOwed(nil)
		a, err := app.New(ctx, serverConfig(t, engine), app.Options{Modules: without(t, "needs"), Logger: logger})
		if err == nil {
			a.Close()
			t.Fatal("app.New started with no owed source registered")
		}
		if !strings.Contains(err.Error(), "no owed source is registered") {
			t.Fatalf("app.New refused for another reason: %v", err)
		}

		ticket.UseOwed(nil)
		a, err = app.New(ctx, serverConfig(t, engine), app.Options{Logger: logger})
		if err != nil {
			t.Fatalf("app.New with the needs module: %v", err)
		}
		defer a.Close()
		if ticket.Owed() == nil {
			t.Fatal("the needs module's Provide registered no owed source")
		}
	})
}

// TestNewRefusesWithoutWaitKinds: app.New refuses to start while a kind in
// wait.Kinds has no reader of who owes it or no target resolver (slice 2c
// plan, section 4), so no wait is added unchecked or owed by no one; with
// every module, it starts. Guard wait_kinds_resolvable.
func TestNewRefusesWithoutWaitKinds(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		var mods []deps.Module
		for _, m := range app.Modules() {
			if m.Name == "entry" {
				provide := m.Provide
				m.Provide = func(d *deps.Deps) {
					provide(d)
					wait.OwedFor(wait.KindQuestion, nil)
				}
			}
			mods = append(mods, m)
		}
		a, err := app.New(ctx, serverConfig(t, engine), app.Options{Modules: mods, Logger: logger})
		if err == nil {
			a.Close()
			t.Fatal("app.New started with no reader of who owes a question wait")
		}
		if !strings.Contains(err.Error(), "question (who owes it)") {
			t.Fatalf("app.New refused for another reason: %v", err)
		}
		a, err = app.New(ctx, serverConfig(t, engine), app.Options{Logger: logger})
		if err != nil {
			t.Fatalf("app.New with every module: %v", err)
		}
		defer a.Close()
		if missing := wait.Resolvable(); len(missing) > 0 {
			t.Fatalf("the modules leave %v unregistered", missing)
		}
	})
}

// TestNewRefusesWithoutLinkSource: app.New refuses to start with no link
// source registered, so the current-state view never leaves out a ticket's
// links line for want of one; with the link module it starts. Guard
// link_source.
func TestNewRefusesWithoutLinkSource(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		old := ticket.Links()
		t.Cleanup(func() { ticket.UseLinks(old) })
		ticket.UseLinks(nil)
		a, err := app.New(ctx, serverConfig(t, engine), app.Options{Modules: without(t, "link"), Logger: logger})
		if err == nil {
			a.Close()
			t.Fatal("app.New started with no link source registered")
		}
		if !strings.Contains(err.Error(), "no link source is registered") {
			t.Fatalf("app.New refused for another reason: %v", err)
		}
		ticket.UseLinks(nil)
		a, err = app.New(ctx, serverConfig(t, engine), app.Options{Logger: logger})
		if err != nil {
			t.Fatalf("app.New with the link module: %v", err)
		}
		defer a.Close()
	})
}
