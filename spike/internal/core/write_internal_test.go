package core

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"baton/spike/internal/store"
	"baton/spike/internal/testenv"
)

// After the server-side write time-out nothing was committed (COMMIT never
// starts after the deadline and is never cancelled once started), so every
// error the drivers return then is a retryable 503 busy, not a 500: the
// deadline itself, a SQLite statement interrupted raw (modernc can return
// "interrupted (9)" unwrapped), a connection pgx closed on the deadline, or a
// transaction database/sql rolled back. A failed COMMIT is never "busy": its
// outcome is unknown.
func TestClassifyAfterTimeOut(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, _ store.Engine) {
		interrupted := errors.New("interrupted (9)")
		for _, c := range []struct {
			name     string
			err      error
			timedOut bool
			want     errClass
		}{
			{"the deadline", context.DeadlineExceeded, true, classBusy},
			{"a SQLite statement interrupted raw", interrupted, true, classBusy},
			{"a connection pgx closed on the deadline", driver.ErrBadConn, true, classBusy},
			{"a transaction database/sql rolled back", sql.ErrTxDone, true, classBusy},
			{"a connection lost before COMMIT, in time", driver.ErrBadConn, false, classConnLost},
			{"a failed COMMIT after the deadline", &commitError{errors.New("connection reset")}, true, classCommitUnknown},
			{"a failed COMMIT in time", &commitError{errors.New("connection reset")}, false, classCommitUnknown},
			{"any other error in time", interrupted, false, classInternal},
			{"the caller's cancellation (detach off)", context.Canceled, false, classInternal},
		} {
			if got := classify(c.err, c.timedOut); got != c.want {
				t.Errorf("%s: class %d, want %d", c.name, got, c.want)
			}
		}
	})
}

// Appendix B gives 503 busy only when the lock wait passed its budget; the
// spike adds its write time-out. Any other busy, such as SQLite refusing a
// write at once instead of queueing it, is counted as early, and the tests
// and the soak fail on it.
func TestBusyCause(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, _ store.Engine) {
		const budget = time.Second
		for _, c := range []struct {
			name  string
			fn    func(ctx context.Context) error
			early bool
		}{
			{"the lock budget spent", func(context.Context) error { return errBusyAfter(budget, "waited") }, false},
			{"a refusal after 10 ms", func(context.Context) error { return errBusyAfter(10*time.Millisecond, "refused") }, true},
			{"a database busy error, in time", func(context.Context) error { return &pgconn.PgError{Code: "55P03"} }, true},
			{"the write time-out", func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }, false},
			{"a lock wait cut by the write time-out", func(context.Context) error {
				return lockBusy("op", "the write lock", time.Now().Add(-19*time.Millisecond), true)
			}, false},
			{"a lock wait of 19 ms, no deadline reached", func(context.Context) error {
				return lockBusy("op", "the write lock", time.Now().Add(-19*time.Millisecond), false)
			}, true},
		} {
			s := &Service{cfg: Config{LockTimeout: budget, WriteTimeout: 20 * time.Millisecond}, Stats: &Stats{}}
			err := s.execute(context.Background(), "op", c.fn)
			if p := AsProblem(err); p == nil || p.Code != "busy" {
				t.Errorf("%s: %v, want busy", c.name, err)
			}
			if got := s.Stats.BusyEarly == 1; got != c.early {
				t.Errorf("%s: counted early %v, want %v", c.name, got, c.early)
			}
		}
	})
}
