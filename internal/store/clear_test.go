package store_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"baton/internal/config"
	"baton/internal/store"
	"baton/internal/testenv"
)

// scrap is an SQLite store with a table of its own, scrap(id, body), whose
// bodies are indexed too, and rows 1 to n. A row's body is its number, then
// text.
func scrap(t *testing.T, n int, text func(i int) string, opt ...func(*store.Options)) *store.Store {
	t.Helper()
	st := testenv.OpenEmpty(t, store.SQLite, opt...)
	_, err := st.W.ExecContext(ctx, "CREATE TABLE scrap (id INTEGER PRIMARY KEY, body TEXT NOT NULL)")
	must(t, err)
	_, err = st.W.ExecContext(ctx, "CREATE INDEX scrap_body ON scrap (body)")
	must(t, err)
	fill(t, st, 1, n, text)
	return st
}

// fill writes rows from to to of scrap in one transaction.
func fill(t *testing.T, st *store.Store, from, to int, text func(i int) string) {
	t.Helper()
	tx, err := st.W.BeginTx(ctx, nil)
	must(t, err)
	defer tx.Rollback()
	for i := from; i <= to; i++ {
		_, err := tx.ExecContext(ctx, "INSERT INTO scrap (id, body) VALUES (?, ?)", i, fmt.Sprintf("%06d %s", i, text(i)))
		must(t, err)
	}
	must(t, tx.Commit())
}

// inFiles are the database's files that hold word: the file itself, its log,
// or both.
func inFiles(t testing.TB, st *store.Store, word string) (in []string) {
	t.Helper()
	for _, p := range []string{st.DSN(), st.DSN() + "-wal"} {
		b, err := os.ReadFile(p)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(err)
		}
		if bytes.Contains(b, []byte(word)) {
			in = append(in, filepath.Base(p))
		}
	}
	return in
}

func text(t testing.TB, st *store.Store, q string) (s string) {
	t.Helper()
	must(t, st.R.QueryRowContext(ctx, q).Scan(&s))
	return s
}

// sound fails the test unless SQLite finds the database whole.
func sound(t testing.TB, st *store.Store) {
	t.Helper()
	if s := text(t, st, "PRAGMA integrity_check"); s != "ok" {
		t.Fatalf("integrity_check: %s", s)
	}
}

func nothing(context.Context, store.Queryer) error { return nil }

// After a clear no byte of the database file or its log holds a text that was
// deleted or written over before it, however the rows moved between pages,
// and every row that is left is as it was (BAT-32). Guards clear_file and
// clear_log.
func TestClearLeavesNoDeletedText(t *testing.T) {
	t.Run(string(store.SQLite), func(t *testing.T) {
		st := scrap(t, 600, func(i int) string { return "Quillfeather " + strings.Repeat("ledger ", i%400) })
		for _, q := range []string{
			"DELETE FROM scrap WHERE id % 3 = 0",
			"UPDATE scrap SET body = substr(body, 1, 6) || ' plain ' || hex(randomblob(700)) WHERE id % 3 = 1",
			"UPDATE scrap SET body = substr(body, 1, 6) || ' short' WHERE id % 3 = 2",
			"PRAGMA wal_checkpoint(TRUNCATE)",
			"UPDATE scrap SET body = body || ' Thistledown' WHERE id = 1",
			"UPDATE scrap SET body = substr(body, 1, 6) || ' last' WHERE id = 1",
		} {
			_, err := st.W.ExecContext(ctx, q)
			must(t, err)
		}
		if n := text(t, st, "SELECT COUNT(*) FROM scrap WHERE body LIKE '%Quillfeather%' OR body LIKE '%Thistledown%'"); n != "0" {
			t.Fatalf("%s rows hold the words still", n)
		}
		if a, b := inFiles(t, st, "Quillfeather"), inFiles(t, st, "Thistledown"); !slices.Contains(a, "baton.db") || !slices.Contains(b, "baton.db-wal") {
			t.Fatalf("before the clear, the files that hold the words are %v and %v: this shows nothing", a, b)
		}
		const all = "SELECT COUNT(*) || ' ' || MIN(id) || ' ' || MAX(id) || ' ' || SUM(id * length(body)) || ' ' || MIN(body) || ' ' || MAX(body) FROM scrap"
		was := text(t, st, all)
		empty, err := st.Clear(ctx, false, nothing)
		must(t, err)
		for _, word := range []string{"Quillfeather", "Thistledown"} {
			if in := inFiles(t, st, word); len(in) > 0 {
				t.Errorf("after the clear %s is in %v", word, in)
			}
		}
		if !empty {
			t.Error("with no reader, the log is not empty")
		}
		if is := text(t, st, all); is != was {
			t.Errorf("the rows are %.120q, and were %.120q", is, was)
		}
		sound(t, st)
	})
}

// While a reader is in a state from before a clear, the log holds the old
// text for it and the clear does not say that it is empty; saves and reads go
// on. Once the reader has ended, EmptyLog finishes the clear. Guard clear_log.
func TestClearWaitsForAReader(t *testing.T) {
	t.Run(string(store.SQLite), func(t *testing.T) {
		st := scrap(t, 50, func(int) string { return "plain" })
		_, err := st.W.ExecContext(ctx, "UPDATE scrap SET body = body || ' Quillfeather' WHERE id = 7")
		must(t, err)
		old, err := st.R.BeginTx(ctx, nil)
		must(t, err)
		defer old.Rollback()
		body := func(q store.Queryer) (s string) {
			t.Helper()
			must(t, q.QueryRowContext(ctx, "SELECT body FROM scrap WHERE id = 7").Scan(&s))
			return s
		}
		if s := body(old); !strings.Contains(s, "Quillfeather") {
			t.Fatalf("row 7 is %q", s)
		}
		_, err = st.W.ExecContext(ctx, "UPDATE scrap SET body = 'gone' WHERE id = 7")
		must(t, err)
		empty, err := st.Clear(ctx, false, nothing)
		must(t, err)
		if in := inFiles(t, st, "Quillfeather"); len(in) == 0 {
			t.Fatal("the files hold the old text for no reader: this shows nothing")
		}
		if empty {
			t.Fatal("the log is said to be empty, and a reader's old text is in the files")
		}
		if s := body(old); !strings.Contains(s, "Quillfeather") {
			t.Fatalf("the reader's own state changed: row 7 is %q", s)
		}
		if s := body(st.R); s != "gone" {
			t.Fatalf("a new reader finds %q", s)
		}
		_, err = st.W.ExecContext(ctx, "INSERT INTO scrap (id, body) VALUES (51, 'meanwhile')")
		must(t, err)
		if empty, err = st.EmptyLog(ctx); err != nil || empty {
			t.Fatalf("EmptyLog beside the reader: %v, %v", empty, err)
		}
		must(t, old.Rollback())
		if empty, err = st.EmptyLog(ctx); err != nil || !empty {
			t.Fatalf("EmptyLog once the reader has ended: %v, %v", empty, err)
		}
		if in := inFiles(t, st, "Quillfeather"); len(in) > 0 {
			t.Fatalf("the old text is still in %v", in)
		}
		if n := text(t, st, "SELECT COUNT(*) FROM scrap"); n != "51" {
			t.Fatalf("%s rows, want 51", n)
		}
		sound(t, st)
	})
}

// A clear begins only with twice the database's size free beside it, and once
// where SQLite makes its temporary copy; short of either it names the folder
// and what is missing, and nothing has changed. Guard clear_room.
func TestClearNeedsRoom(t *testing.T) {
	t.Run(string(store.SQLite), func(t *testing.T) {
		t.Setenv("SQLITE_TMPDIR", t.TempDir()) // on the database's disk, wherever the host keeps its own
		st := scrap(t, 200, func(int) string { return "Quillfeather" })
		_, err := st.W.ExecContext(ctx, "DELETE FROM scrap WHERE id > 3")
		must(t, err)
		is, err := st.ClearState(ctx, st.R)
		must(t, err)
		if is.Size == 0 || is.Short != nil || is.ByHand || len(is.Needs) != 2 || is.Needs[0].Dir != filepath.Dir(st.DSN()) || is.Needs[0].Need != 2*is.Size || is.Needs[1].Need != is.Size {
			t.Fatalf("with room for it: %+v", is)
		}
		// One disk has to hold both.
		disk := is.Needs[0]
		disk.Need += is.Needs[1].Need
		for i, n := range []store.Space{disk, is.Needs[1]} {
			st.SetClearLimits(store.ClearLimits{Free: func(dir string) (int64, error) {
				if dir == n.Dir {
					return n.Need - 1, nil
				}
				return 1 << 40, nil
			}})
			_, err := st.Clear(ctx, i == 1, nothing)
			var short *store.SpaceError
			if !errors.As(err, &short) || short.Space != (store.Space{Dir: n.Dir, Need: n.Need, Free: n.Need - 1}) {
				t.Errorf("with a byte too few in %s: %v", n.Dir, err)
			}
			if len(inFiles(t, st, "000099 Quillfeather")) == 0 {
				t.Error("the clear was refused, and the text is gone")
			}
		}
		st.SetClearLimits(store.ClearLimits{Free: func(string) (int64, error) { return 3 * is.Size, nil }})
		if empty, err := st.Clear(ctx, false, nothing); err != nil || !empty {
			t.Fatalf("with just the room it needs: %v, %v", empty, err)
		}
	})
}

// A clear beside people is stopped after its hold: nothing has changed, saves
// go on, and the next is left to a stopped server, which no hold stops, or to
// one try after a start. A file over the limit is left so from the first.
// Guards clear_hold and clear_by_hand.
func TestClearStoppedAfterItsHold(t *testing.T) {
	t.Run(string(store.SQLite), func(t *testing.T) {
		st := scrap(t, 8000, func(i int) string { return "Quillfeather " + strings.Repeat("ledger ", 250) })
		_, err := st.W.ExecContext(ctx, "DELETE FROM scrap WHERE id % 4 = 0")
		must(t, err)
		sound(t, st) // and a reader's connection stays open, so the log's file does
		st.SetClearLimits(store.ClearLimits{Hold: 20 * time.Millisecond})
		began := time.Now()
		if _, err = st.Clear(ctx, false, nothing); !errors.Is(err, store.ErrClearStopped) {
			t.Fatalf("a clear with a hold of 20 ms took %s: %v", time.Since(began), err)
		}
		t.Logf("stopped after %s", time.Since(began))
		if len(inFiles(t, st, "000400 Quillfeather")) == 0 {
			t.Error("the clear was stopped, and the text is gone")
		}
		if fi, err := os.Stat(st.DSN() + "-wal"); err != nil || fi.Size() != 0 {
			t.Errorf("the log of the stopped clear is left: %+v, %v", fi, err)
		}
		_, err = st.W.ExecContext(ctx, "INSERT INTO scrap (id, body) VALUES (9000, 'after')")
		must(t, err)
		if n := text(t, st, "SELECT COUNT(*) FROM scrap"); n != "6001" {
			t.Fatalf("%s rows, want 6001", n)
		}
		sound(t, st)
		byHand := func(st *store.Store) bool {
			t.Helper()
			c, err := st.ClearState(ctx, st.R)
			must(t, err)
			return c.ByHand
		}
		if !byHand(st) {
			t.Error("the next clear is not left to a stopped server")
		}
		again, err := store.Open(ctx, store.Options{Engine: store.SQLite, DSN: st.DSN(), ReadOnly: true})
		must(t, err)
		defer again.Close()
		if byHand(again) {
			t.Error("a store opened since is not let try once")
		}
		again.SetClearLimits(store.ClearLimits{Live: 1 << 20})
		if !byHand(again) {
			t.Error("a file over the limit is not left to a stopped server")
		}
		if empty, err := st.Clear(ctx, true, nothing); err != nil || !empty {
			t.Fatalf("with no server to wait for it: %v, %v", empty, err)
		}
		if in := inFiles(t, st, "000400 Quillfeather"); len(in) > 0 {
			t.Errorf("the text is in %v", in)
		}
	})
}

// The time a clear holds the writer is outside the budget of a write that
// waits for it: ten writes with less of it than the clear takes are served
// after it, in the order they came. A write that waits for anything else is
// refused once its budget is spent. Guard clear_wait.
func TestWritersWaitForAClear(t *testing.T) {
	t.Run(string(store.SQLite), func(t *testing.T) {
		st := scrap(t, 10, func(int) string { return "plain" })
		const budget = 300 * time.Millisecond
		held, queued := make(chan struct{}), make(chan struct{})
		cleared := make(chan error, 1)
		go func() {
			_, err := st.Clear(ctx, false, func(context.Context, store.Queryer) error {
				close(held)
				<-queued // however long the ten take to come
				time.Sleep(2 * budget)
				return nil
			})
			cleared <- err
		}()
		<-held
		var mu sync.Mutex
		var order []int
		var wg sync.WaitGroup
		for i := range 10 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				release, took, err := st.AcquireWriterWithin(ctx, budget)
				if err != nil {
					t.Errorf("write %d is refused beside a clear: %v", i, err)
					return
				}
				defer release()
				if took < budget {
					t.Errorf("write %d waited for %s of the clear", i, took)
				}
				mu.Lock()
				defer mu.Unlock()
				order = append(order, i)
			}()
			time.Sleep(100 * time.Millisecond)
		}
		close(queued)
		wg.Wait()
		must(t, <-cleared)
		if got := fmt.Sprint(order); got != "[0 1 2 3 4 5 6 7 8 9]" {
			t.Errorf("the writes were served in the order %s", got)
		}

		release, err := st.AcquireWriter(ctx)
		must(t, err)
		defer release()
		began := time.Now()
		_, took, err := st.AcquireWriterWithin(ctx, budget)
		if waited := time.Since(began); !errors.Is(err, context.DeadlineExceeded) || took != 0 || waited < budget || waited > 20*budget {
			t.Errorf("beside a write that does not end: %v after %s, %s of it a clear's", err, waited, took)
		}
	})
}

// The files are said to be empty of old text only once the database's file
// ends where the database does: past it, as on Windows, where a mapped file
// cannot be made smaller, lies what was there before.
func TestLogEmptyButFileLonger(t *testing.T) {
	t.Run(string(store.SQLite), func(t *testing.T) {
		st := scrap(t, 200, func(int) string { return "plain" })
		if empty, err := st.Clear(ctx, false, nothing); err != nil || !empty {
			t.Fatalf("the clear: %v, %v", empty, err)
		}
		fi, err := os.Stat(st.DSN())
		must(t, err)
		must(t, os.Truncate(st.DSN(), fi.Size()+4096))
		if empty, err := st.EmptyLog(ctx); err != nil || empty {
			t.Errorf("with a page past the database's end: %v, %v, want false", empty, err)
		}
		if empty, err := st.Clear(ctx, false, nothing); err != nil || !empty {
			t.Errorf("once the file is cut to the database: %v, %v", empty, err)
		}
	})
}

// A save that waits for the longest clear there is beside people, and then
// for all of its lock budget, still has two seconds of the write time-out.
// One stopped at its hold was seen to go on for up to 3 ms for each MB.
func TestLongestClearLeavesASaveTime(t *testing.T) {
	cfg, l := config.Default(), store.DefaultClearLimits()
	goesOn := time.Duration(l.Live>>20) * 3 * time.Millisecond
	waits := l.Hold + goesOn + store.LogHoldFirst + cfg.LockTimeout
	if left := cfg.WriteTimeout - waits; left < 2*time.Second {
		t.Errorf("a save may wait %s, which leaves %s of its %s", waits, left, cfg.WriteTimeout)
	}
}

// Reads through the memory map go on beside clears that make the file
// smaller, each from one state of the database. A page read past the file's
// end would end the process (SIGBUS), so this is a test of its own.
func TestMappedReadsBesideClears(t *testing.T) {
	t.Run(string(store.SQLite), func(t *testing.T) {
		const keep, more, rounds = 200, 2000, 25
		body := func(i int) string { return strings.Repeat(fmt.Sprintf("ledger %d ", i), 200) }
		st := scrap(t, keep, body, func(o *store.Options) { o.MapSize = 1 << 30 })
		st.SetClearLimits(store.ClearLimits{Hold: 5 * time.Minute}) // a busy computer may take longer than people should wait
		size := func() int64 {
			fi, err := os.Stat(st.DSN())
			must(t, err)
			return fi.Size()
		}
		var stop atomic.Bool
		var reads atomic.Int64
		var wg sync.WaitGroup
		defer func() {
			stop.Store(true)
			wg.Wait()
		}()
		for range 6 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for !stop.Load() {
					tx, err := st.R.BeginTx(ctx, nil)
					if err != nil {
						t.Error(err)
						return
					}
					var n, sum, byIndex int64
					err = tx.QueryRowContext(ctx, "SELECT COUNT(*), SUM(length(body)) FROM scrap NOT INDEXED").Scan(&n, &sum)
					if err == nil {
						err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM scrap INDEXED BY scrap_body WHERE body >= ''").Scan(&byIndex)
					}
					tx.Rollback()
					if err != nil || n != byIndex || n != keep && n != keep+more {
						t.Errorf("%d rows, %d by the index: %v", n, byIndex, err)
						return
					}
					reads.Add(1)
				}
			}()
		}
		_, err := st.Clear(ctx, false, nothing)
		must(t, err)
		small := size()
		for r := range rounds {
			fill(t, st, keep+1, keep+more, body)
			// The rows reach the file once every reader has gone on to them.
			large, end := size(), time.Now().Add(10*time.Second)
			for ; large < 3*small && time.Now().Before(end); large = size() {
				_, err := st.W.ExecContext(ctx, "PRAGMA wal_checkpoint(PASSIVE)")
				must(t, err)
			}
			_, err := st.W.ExecContext(ctx, "DELETE FROM scrap WHERE id > ?", keep)
			must(t, err)
			empty, err := st.Clear(ctx, false, nothing)
			must(t, err)
			for !empty {
				empty, err = st.EmptyLog(ctx)
				must(t, err)
			}
			if small = size(); small*3 > large {
				t.Errorf("round %d: the file is %d bytes and was %d: this shows nothing", r, small, large)
			}
		}
		stop.Store(true)
		wg.Wait()
		t.Logf("%d reads beside %d clears", reads.Load(), rounds)
		if reads.Load() < rounds {
			t.Error("too few reads to show anything")
		}
		sound(t, st)
	})
}
