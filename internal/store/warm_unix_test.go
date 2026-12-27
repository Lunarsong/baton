//go:build linux || darwin || freebsd

package store_test

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"baton/internal/store"
	"baton/internal/testenv"
)

// lockProbeEnv names the database file whose lock TestLockProbe asks after.
const lockProbeEnv = "BATON_TEST_LOCK_PROBE"

// TestLockProbe is the other process of TestWarmKeepsTheLocks, which runs
// this test binary again: it says who holds SQLite's shared lock on a file.
// A process is never told of its own locks.
func TestLockProbe(t *testing.T) {
	path := os.Getenv(lockProbeEnv)
	if path == "" {
		t.Skip("run by TestWarmKeepsTheLocks")
	}
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	must(t, err)
	defer f.Close()
	// SQLite's shared lock: 510 bytes, two past its pending byte at 1 GB.
	l := unix.Flock_t{Type: unix.F_WRLCK, Whence: 0, Start: 1<<30 + 2, Len: 510}
	must(t, unix.FcntlFlock(f.Fd(), unix.F_GETLK, &l))
	if l.Type == unix.F_UNLCK {
		t.Log("lock: none")
		return
	}
	t.Logf("lock: held by %d", l.Pid)
}

// TestWarmKeepsTheLocks (BAT-293): reading the file into memory leaves the
// process its locks on it, as another process sees them. Without them, a
// program that opens and closes the database beside the server takes itself
// for the last one, and deletes the log the server writes to. Opening the
// file and closing it again, as a plain read of it would, drops them: the
// control that shows the probe tells.
func TestWarmKeepsTheLocks(t *testing.T) {
	t.Run(string(store.SQLite), func(t *testing.T) {
		dsn := testenv.MigratedDSN(t, store.SQLite)
		st, err := store.Open(ctx, store.Options{Engine: store.SQLite, DSN: dsn, MapSize: 64 << 20})
		must(t, err)
		defer st.Close()
		held := func() bool {
			t.Helper()
			cmd := exec.Command(os.Args[0], "-test.run=^TestLockProbe$", "-test.v")
			cmd.Env = append(os.Environ(), lockProbeEnv+"="+dsn)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			by, none := strings.Contains(string(out), "lock: held by"), strings.Contains(string(out), "lock: none")
			if by == none {
				t.Fatalf("the probe said: %s", out)
			}
			return by
		}
		if !held() {
			t.Fatal("the open store holds no lock on its file")
		}
		if _, _, err := st.Warm(ctx, store.WarmLimit); err != nil {
			t.Fatal(err)
		}
		if !held() {
			t.Error("reading the file into memory dropped the store's lock on it")
		}
		_, err = os.ReadFile(dsn)
		must(t, err)
		if held() {
			t.Error("the lock outlived a close of the file: the probe tells nothing")
		}
	})
}
