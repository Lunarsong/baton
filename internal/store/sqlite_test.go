package store_test

import (
	"database/sql"
	"runtime"
	"testing"

	"baton/internal/store"
	"baton/internal/testenv"
)

// The SQLite settings the design relies on, through the Go driver (appendix
// H1 checks 01, 02 and 04; G16): WAL, synchronous=FULL on the writer and the
// readers, fullfsync on macOS, read-only readers, and one writer connection
// whose transactions take the write lock at BEGIN (IMMEDIATE), before their
// first statement, so a second BEGIN IMMEDIATE is refused while one is open.
func TestSQLiteSettingsThroughGoDriver(t *testing.T) {
	// SQLite's settings only; a subtest named for the engine, like every other test.
	t.Run(string(store.SQLite), func(t *testing.T) {
		dsn := testenv.DSN(t, store.SQLite)
		st, err := store.Open(ctx, store.Options{Engine: store.SQLite, DSN: dsn, MapSize: 64 << 20})
		must(t, err)
		defer st.Close()
		if n := st.W.Stats().MaxOpenConnections; n != 1 {
			t.Fatalf("the writer pool allows %d connections, want 1", n)
		}
		conn, err := st.W.Conn(ctx)
		must(t, err)
		tx, err := conn.BeginTx(ctx, nil) // a writer transaction, no statement yet
		must(t, err)
		other, err := sql.Open("sqlite", dsn+"?_txlock=immediate&_pragma=busy_timeout(200)")
		must(t, err)
		defer other.Close()
		otx, err := other.BeginTx(ctx, nil)
		if err == nil {
			otx.Rollback()
		}
		if err == nil || !store.IsBusy(err) {
			t.Fatalf("a writer transaction does not hold the write lock before its first statement (not IMMEDIATE): %v", err)
		}
		must(t, tx.Rollback())
		must(t, conn.Close())
		var mode string
		var syncW, syncR, queryOnly, fullW, fullR, ckptW int
		must(t, st.W.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&mode))
		must(t, st.W.QueryRowContext(ctx, "PRAGMA synchronous").Scan(&syncW))
		must(t, st.R.QueryRowContext(ctx, "PRAGMA synchronous").Scan(&syncR))
		must(t, st.R.QueryRowContext(ctx, "PRAGMA query_only").Scan(&queryOnly))
		must(t, st.W.QueryRowContext(ctx, "PRAGMA fullfsync").Scan(&fullW))
		must(t, st.R.QueryRowContext(ctx, "PRAGMA fullfsync").Scan(&fullR))
		must(t, st.W.QueryRowContext(ctx, "PRAGMA checkpoint_fullfsync").Scan(&ckptW))
		if mode != "wal" || syncW != 2 || syncR != 2 || queryOnly != 1 {
			t.Fatalf("journal_mode=%s synchronous=%d/%d query_only=%d", mode, syncW, syncR, queryOnly)
		}
		if runtime.GOOS == "darwin" && (fullW != 1 || fullR != 1 || ckptW != 1) {
			t.Fatalf("fullfsync=%d/%d checkpoint_fullfsync=%d on macOS, want 1: commits there would not be durable", fullW, fullR, ckptW)
		}
		var mapW, mapR int64
		must(t, st.W.QueryRowContext(ctx, "PRAGMA mmap_size").Scan(&mapW))
		must(t, st.R.QueryRowContext(ctx, "PRAGMA mmap_size").Scan(&mapR))
		if mapW != 0 || mapR != 64<<20 {
			t.Fatalf("mmap_size is %d for the writer and %d for the readers, want 0 and %d", mapW, mapR, 64<<20)
		}
		if _, err := st.R.ExecContext(ctx, "INSERT INTO session_seen VALUES ('s_x', 1)"); err == nil {
			t.Fatal("a reader connection wrote")
		}
		v, err := st.Version(ctx)
		must(t, err)
		t.Logf("engine: %s", v)
	})
}
