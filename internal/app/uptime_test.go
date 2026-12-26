package app_test

import (
	"context"
	"io"
	"log/slog"
	"net"
	"slices"
	"testing"
	"time"

	"baton/internal/app"
	"baton/internal/clock"
	"baton/internal/deps"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestServerUptime (BAT-282, BAT-289): a server that starts was away from
// the last command its store holds, or from when it last said that it ran;
// each job it runs knows of a sleep before it, whichever is the first to run
// after it; and the next start knows of all of them.
func TestServerUptime(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx, stop := context.WithTimeout(context.Background(), time.Minute)
		defer stop()
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		cfg, now := serverConfig(t, engine), clock.NewFake(clock.TestEpoch)
		a, err := app.New(ctx, cfg, app.Options{Clock: now, Logger: logger})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := a.Deps.Store.W.ExecContext(ctx, `UPDATE instance SET last_now = ?`, clock.TestEpoch); err != nil {
			t.Fatal(err)
		}
		a.Close()

		now.Advance(8 * time.Hour)
		start, runs, seen := now.NowMs(), 0, make(chan []clock.Away, 1)
		sleeper := deps.Module{Name: "sleeper", Jobs: func(d deps.Deps) []deps.Job {
			return []deps.Job{{Name: "sleep", Every: time.Millisecond, Run: func(context.Context) error {
				switch runs++; runs {
				case 1: // the computer sleeps for a night, two hours after the start
					now.Advance(10 * time.Hour)
				case 2:
					seen <- d.Uptime.Away()
				}
				return nil
			}}}
		}}
		a, err = app.New(ctx, cfg, app.Options{Clock: now, Logger: logger, Modules: append(app.Modules(), sleeper)})
		if err != nil {
			t.Fatal(err)
		}
		first := clock.Away{From: clock.TestEpoch, To: start}
		if got := a.Deps.Uptime.Away(); !slices.Equal(got, []clock.Away{first}) {
			t.Errorf("at its start: away %v, want %v", got, first)
		}
		now.Advance(2 * time.Hour)
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		served := make(chan error, 1)
		go func() { served <- a.Serve(ctx, ln) }()
		select {
		case got := <-seen:
			if want := []clock.Away{first, {From: start + 2*3600_000, To: start + 12*3600_000}}; !slices.Equal(got, want) {
				t.Errorf("the job after a sleep: away %v, want %v", got, want)
			}
		case <-ctx.Done():
			t.Error("the job did not run twice in a minute")
		}
		stop()
		if err := <-served; err != nil {
			t.Error(err)
		}
		a.Close()

		stopped := now.NowMs()
		now.Advance(5 * time.Hour)
		a, err = app.New(context.Background(), cfg, app.Options{Clock: now, Logger: logger})
		if err != nil {
			t.Fatal(err)
		}
		defer a.Close()
		if got, want := a.Deps.Uptime.Away(), []clock.Away{first, {From: start + 2*3600_000, To: stopped + 5*3600_000}}; !slices.Equal(got, want) {
			t.Errorf("at the next start: away %v, want %v", got, want)
		}
	})
}
