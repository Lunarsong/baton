package app_test

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"baton/internal/app"
	"baton/internal/identity"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestNewRefusesWithoutDigest (slice 2d plan, section 4): app.New refuses
// to start with no digest registered, so session.start never answers
// digest_omitted for want of one; with the digest module, whose Provide
// registers it, it starts. Guard digest_hook.
func TestNewRefusesWithoutDigest(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		built := identity.DigestHook()
		t.Cleanup(func() { identity.UseDigest(built) })

		identity.UseDigest(nil)
		a, err := app.New(ctx, serverConfig(t, engine), app.Options{Modules: without(t, "digest"), Logger: logger})
		if err == nil {
			a.Close()
			t.Fatal("app.New started with no digest registered")
		}
		if !strings.Contains(err.Error(), "no digest is registered") {
			t.Fatalf("app.New refused for another reason: %v", err)
		}

		a, err = app.New(ctx, serverConfig(t, engine), app.Options{Logger: logger})
		if err != nil {
			t.Fatalf("app.New with the digest module: %v", err)
		}
		defer a.Close()
		if identity.DigestHook() == nil {
			t.Fatal("the digest module's Provide registered no digest")
		}
	})
}
