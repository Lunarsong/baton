package app_test

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"baton/internal/app"
	"baton/internal/clock"
	"baton/internal/httpapi"
	"baton/internal/notice"
	"baton/internal/seen"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestNewRefusesWithoutNoticeHooks (slice 3 plan, section 10; B3-G23):
// app.New refuses to start with httpapi's notice reader unset, or with
// notice's marks unset, so no session-token reply goes without its notices
// for want of them; with the notice-hooks module it starts and both are
// set. Guard notice_hooks.
func TestNewRefusesWithoutNoticeHooks(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		reader := httpapi.Notices()
		t.Cleanup(func() {
			httpapi.UseNotices(reader)
			notice.UseMarks(&notice.Marks{Since: seen.NoticeSince, Saw: seen.SawNotice})
		})

		for _, c := range []struct {
			name        string
			reader, set bool
		}{{"neither", false, false}, {"the marks unset", true, false}, {"the reader unset", false, true}} {
			httpapi.UseNotices(nil)
			if c.reader {
				httpapi.UseNotices(reader)
			}
			notice.UseMarks(nil)
			if c.set {
				notice.UseMarks(&notice.Marks{Since: seen.NoticeSince, Saw: seen.SawNotice})
			}
			a, err := app.New(ctx, serverConfig(t, engine), app.Options{Modules: without(t, "notice-hooks"), Logger: logger})
			if err == nil {
				a.Close()
				t.Fatalf("%s: app.New started without the notice hooks", c.name)
			}
			if !strings.Contains(err.Error(), "no notice hooks are registered") {
				t.Fatalf("%s: app.New refused for another reason: %v", c.name, err)
			}
		}

		a, err := app.New(ctx, serverConfig(t, engine), app.Options{Logger: logger})
		if err != nil {
			t.Fatalf("app.New with the notice-hooks module: %v", err)
		}
		defer a.Close()
		if httpapi.Notices() == nil || !notice.MarksSet() {
			t.Fatal("the notice-hooks module's Provide left a notice hook unset")
		}
	})
}

// TestStartRefusesClockBehind (G1; B3-G9): app.New refuses a start whose
// clock is more than 60 s behind the newest command time the database
// holds, naming the flag, and starts with AcceptClockBehind (baton serve's
// --accept-clock-behind). Guard clock_behind.
func TestStartRefusesClockBehind(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		cfg := serverConfig(t, engine)
		a, err := app.New(ctx, cfg, app.Options{Clock: clock.NewFake(clock.TestEpoch), Logger: logger})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := a.Deps.Store.W.ExecContext(ctx, `UPDATE instance SET last_now = ?`, clock.TestEpoch+10*60_000); err != nil {
			t.Fatal(err)
		}
		a.Close()

		a, err = app.New(ctx, cfg, app.Options{Clock: clock.NewFake(clock.TestEpoch), Logger: logger})
		if err == nil {
			a.Close()
			t.Fatal("app.New started with the clock 10 minutes behind the newest event")
		}
		if !strings.Contains(err.Error(), "behind the newest event") || !strings.Contains(err.Error(), "--accept-clock-behind") {
			t.Fatalf("app.New refused for another reason: %v", err)
		}
		a, err = app.New(ctx, cfg, app.Options{Clock: clock.NewFake(clock.TestEpoch), Logger: logger, AcceptClockBehind: true})
		if err != nil {
			t.Fatalf("app.New with AcceptClockBehind: %v", err)
		}
		a.Close()
	})
}
