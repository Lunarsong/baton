package store_test

import (
	"context"
	"os"
	"testing"

	"baton/internal/store"
	"baton/internal/testenv"
)

// TestWarmReadsTheFile (BAT-293, guard file_warm): a start reads the SQLite
// database file once, every byte of it up to its limit and none past it, and
// nothing once its context has ended. On PostgreSQL it reads nothing.
func TestWarmReadsTheFile(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		dsn := testenv.MigratedDSN(t, eng)
		st, err := store.Open(ctx, store.Options{Engine: eng, DSN: dsn, MapSize: 64 << 20})
		must(t, err)
		defer st.Close()
		read, size, err := st.Warm(ctx, store.WarmLimit)
		must(t, err)
		if eng != store.SQLite {
			if read != 0 || size != 0 {
				t.Fatalf("read %d of %d bytes on %s, want none", read, size, eng)
			}
			return
		}
		_, err = st.W.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)")
		must(t, err)
		fi, err := os.Stat(dsn)
		must(t, err)
		if read != fi.Size() || size != fi.Size() {
			t.Fatalf("read %d of %d bytes, want all %d", read, size, fi.Size())
		}
		const limit = 100 << 10
		if read, size, err = st.Warm(ctx, limit); err != nil || read != limit || size != fi.Size() {
			t.Fatalf("with a limit of %d: read %d of %d bytes, %v", limit, read, size, err)
		}
		ended, end := context.WithCancel(ctx)
		end()
		if read, _, err = st.Warm(ended, store.WarmLimit); err == nil || read != 0 {
			t.Fatalf("after its context ended: read %d bytes, %v", read, err)
		}
	})
}
