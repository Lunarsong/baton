package main

import (
	"context"
	"testing"

	"baton/internal/app"
	"baton/internal/config"
	"baton/internal/store"
	"baton/internal/testenv"
)

// A round's checks read one snapshot (R190): a write that commits between
// two of their reads does not show in the second, on either engine, so a
// cancelled request the drain missed cannot land between a table's rows and
// its events.
func TestChecksReadOneSnapshot(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		cfg := config.Default()
		cfg.Data = t.TempDir()
		cfg.Listen = "127.0.0.1:0"
		cfg.PublicURL = "http://127.0.0.1:0"
		cfg.NonDurable = true
		if engine == store.Postgres {
			cfg.DatabaseURL = testenv.DSN(t, engine)
		}
		a, err := app.New(ctx, cfg, app.Options{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { a.Close() })
		s := &soak{app: a}
		read := func(q queryer) int64 {
			var n int64
			if err := q.QueryRowContext(ctx, "SELECT last_now FROM instance WHERE id = 1").Scan(&n); err != nil {
				t.Fatal(err)
			}
			return n
		}
		var before int64
		errs := s.snapshot(ctx, func(q queryer) []error {
			before = read(q)
			if _, err := a.Deps.Store.W.ExecContext(ctx, "UPDATE instance SET last_now = last_now + 1 WHERE id = 1"); err != nil {
				t.Fatal(err)
			}
			if after := read(q); after != before {
				t.Errorf("a write committed between two of the checks' reads shows in the second: %d, then %d", before, after)
			}
			return nil
		})
		if len(errs) > 0 {
			t.Fatal(errs)
		}
		if got := read(a.Deps.Store.R); got != before+1 {
			t.Fatalf("after the snapshot the reader reads %d, want %d: the write did not commit", got, before+1)
		}
	})
}
