package auth_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"baton/internal/auth"
	"baton/internal/store"
	"baton/internal/testenv"
)

// Bookkeeping that waits for a clear of the database file is done after it,
// with what was left of its caller's time when the clear began. Behind a
// write that does not end it is given up at the caller's deadline, and a
// caller that ends sooner ends the wait.
func TestBookkeepWaitsForAClear(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := t.Context()
		st := testenv.OpenEmpty(t, engine)
		if _, err := st.W.ExecContext(ctx, "CREATE TABLE kept (n BIGINT)"); err != nil {
			t.Fatal(err)
		}
		keep := func(ctx context.Context) error {
			return auth.Bookkeep(ctx, st, func(ctx context.Context, tx *store.Tx) error {
				_, err := tx.ExecContext(ctx, "INSERT INTO kept (n) VALUES (1)")
				return err
			})
		}
		kept := func(want int) {
			t.Helper()
			var n int
			if err := st.R.QueryRowContext(ctx, "SELECT COUNT(*) FROM kept").Scan(&n); err != nil || n != want {
				t.Errorf("%d rows are kept, want %d: %v", n, want, err)
			}
		}
		if err := keep(ctx); err != nil {
			t.Fatal(err)
		}
		if engine != store.SQLite { // no clear, and no gate to wait at
			dated, cancel := context.WithTimeout(ctx, time.Minute)
			defer cancel()
			if err := keep(dated); err != nil {
				t.Fatal(err)
			}
			kept(2)
			return
		}
		const own, hold = 500 * time.Millisecond, 1500 * time.Millisecond
		held, cleared := make(chan struct{}), make(chan error, 1)
		go func() {
			_, err := st.Clear(ctx, false, func(context.Context, store.Queryer) error {
				close(held)
				time.Sleep(hold)
				return nil
			})
			cleared <- err
		}()
		<-held
		dated, cancel := context.WithTimeout(ctx, own)
		defer cancel()
		if err := keep(dated); err != nil {
			t.Errorf("beside a clear: %v", err)
		}
		if err := <-cleared; err != nil {
			t.Fatal(err)
		}
		kept(2)

		release, err := st.AcquireWriter(ctx)
		if err != nil {
			t.Fatal(err)
		}
		dated, cancel = context.WithTimeout(ctx, own)
		defer cancel()
		if err := keep(dated); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("behind a write that does not end: %v", err)
		}
		dated, cancel = context.WithTimeout(ctx, time.Hour)
		time.AfterFunc(own/10, cancel)
		if err := keep(dated); !errors.Is(err, context.Canceled) {
			t.Errorf("once its caller has ended: %v", err)
		}
		release()
		kept(2)
	})
}
