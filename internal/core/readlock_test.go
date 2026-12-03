package core

import (
	"bytes"
	"context"
	"database/sql"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestReadErrLocks: a read that runs out of time, or waits on a lock that
// another session holds, answers 503 busy, retryable and uncounted, and the
// log keeps it at Warn with the driver's code: SQLite's SQLITE_BUSY,
// PostgreSQL's lock_not_available (55P03) and statement_timeout (57014),
// or the read limit's own deadline. A lock the read's own connection holds
// (SQLite's SQLITE_LOCKED) is no busy host but a bug: it stays a counted
// 500 internal, so the stage fixtures and the soak fail on it, as they do
// on a write's early busy.
func TestReadErrLocks(t *testing.T) {
	busy, locked := sqliteLockErrors(t)
	for _, c := range []struct {
		name string
		err  error
		code string // the code the log keeps; "" for a counted 500
	}{
		{"another connection's lock (SQLITE_BUSY)", busy, "SQLITE_BUSY"},
		{"lock_not_available", &pgconn.PgError{Code: "55P03"}, "55P03"},
		{"statement_timeout", &pgconn.PgError{Code: "57014"}, "57014"},
		{"the read limit", context.DeadlineExceeded, "deadline"},
		{"a backend the server ended (57P01), a lost connection", &pgconn.PgError{Code: "57P01"}, "57P01"},
		{"its own connection's lock (SQLITE_LOCKED)", locked, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			var logs bytes.Buffer
			e := &Engine{cfg: Config{ReadTimeout: time.Second, Logger: slog.New(slog.NewTextHandler(&logs, nil))}, Stats: &Stats{}}
			p := problem.As(e.readErr("entry.list", context.Background(), nil, c.err))
			if c.code == "" {
				if p == nil || p.Code != problem.CodeInternal || e.Stats.Internal != 1 {
					t.Errorf("%v: %+v, %d internal errors counted; want one counted 500 internal", c.err, p, e.Stats.Internal)
				}
				return
			}
			if p == nil || p.Code != problem.CodeBusy || p.Status != 503 || !p.Retryable {
				t.Errorf("%v: %+v; want 503 busy, retryable", c.err, p)
			}
			if e.Stats.Internal != 0 {
				t.Errorf("%d internal errors counted, want 0", e.Stats.Internal)
			}
			if l := logs.String(); !strings.Contains(l, "level=WARN") || !strings.Contains(l, "code="+c.code) {
				t.Errorf("the log %q does not keep the driver's code %s at Warn", l, c.code)
			}
		})
	}
}

// TestPartSelfLockFails: a later part (Part) that waited on another
// session's lock has run out and is left out, but one that meets a lock its
// own connection holds (SQLITE_LOCKED) fails the read, as readErr counts it.
func TestPartSelfLockFails(t *testing.T) {
	busy, locked := sqliteLockErrors(t)
	e := &Engine{cfg: Config{ReadTimeout: time.Second}, st: testenv.Open(t, store.SQLite), Stats: &Stats{}}
	for _, met := range []error{busy, locked} {
		c := &ReadCmd{e: e}
		var read bool
		err := c.Read(context.Background(), func(ctx context.Context, q store.Queryer) (err error) {
			read, err = c.Part(ctx, q, func(context.Context, store.Queryer) error { return met })
			return err
		})
		if fails := met == locked; (err != nil) != fails || read != fails {
			t.Errorf("a part that met %v: the part read %v, the read's error %v; want the read to fail on SQLITE_LOCKED alone", met, read, err)
		}
	}
}

// sqliteLockErrors returns two errors a SQLite driver gives: SQLITE_BUSY,
// from a write lock another connection holds, and SQLITE_LOCKED, from a
// table a pending statement of the same connection holds.
func sqliteLockErrors(t *testing.T) (busy, locked error) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "locks.db")+"?_pragma=busy_timeout(0)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	for _, q := range []string{"CREATE TABLE t (x INTEGER)", "INSERT INTO t VALUES (1), (2)", "BEGIN IMMEDIATE"} {
		if _, err := a.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if _, busy = b.ExecContext(ctx, "BEGIN IMMEDIATE"); busy == nil {
		t.Fatal("a second writer began while the first held the write lock")
	}
	rows, err := a.QueryContext(ctx, "SELECT x FROM t")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	rows.Next()
	if _, locked = a.ExecContext(ctx, "DROP TABLE t"); locked == nil {
		t.Fatal("a table was dropped under its own pending read")
	}
	t.Logf("SQLite gave %q and %q", busy, locked)
	return busy, locked
}
