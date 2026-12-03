package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"baton/spike/internal/store"
	"baton/spike/internal/testenv"
)

// One server process serves a database (I22, appendix G2). Two servers
// started at once on a fresh database: exactly one opens it, and the other is
// refused by the instance lock, never by a half-applied migration. Once the
// first closes, a new one opens. Five rounds per engine.
func TestSecondServerRefused(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		ctx := context.Background()
		for round := 0; round < 5; round++ {
			dsn := testenv.DSN(t, eng)
			type opened struct {
				db  *store.DB
				err error
			}
			results := make(chan opened, 2)
			start := make(chan struct{})
			for i := 0; i < 2; i++ {
				go func() {
					<-start
					db, err := store.Open(ctx, store.Options{Engine: eng, DSN: dsn, LockTimeout: time.Second})
					results <- opened{db, err}
				}()
			}
			close(start)
			var winner *store.DB
			for i := 0; i < 2; i++ {
				r := <-results
				switch {
				case r.err == nil && winner == nil:
					winner = r.db
				case r.err == nil:
					r.db.Close()
					t.Fatalf("round %d: both servers opened the database", round)
				case !errors.Is(r.err, store.ErrInstanceLocked):
					t.Fatalf("round %d: refused by something other than the instance lock: %v", round, r.err)
				}
			}
			if winner == nil {
				t.Fatalf("round %d: neither server opened the database", round)
			}
			winner.Close()
			again, err := store.Open(ctx, store.Options{Engine: eng, DSN: dsn, LockTimeout: time.Second})
			if err != nil {
				t.Fatalf("round %d: after the first closed: %v", round, err)
			}
			again.Close()
		}
	})
}
