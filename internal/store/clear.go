package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"baton/internal/guard"
)

var (
	clearFile = guard.Declare("clear_file", "SQLite only: a clear empties the log and leaves the database file as it is, so deleted text stays in the unused part of its pages")
	clearLog  = guard.Declare("clear_log", "SQLite only: a clear leaves the log as it is and says that it is empty, so deleted text stays in it")
	clearWait = guard.Declare("clear_wait", "SQLite only: the time a clear holds the writer counts against the budget of a write that waits for it")
	clearRoom = guard.Declare("clear_room", "SQLite only: a clear begins without the free space it needs")
	clearHold = guard.Declare("clear_hold", "SQLite only: a clear beside people goes on for as long as the database file takes to be written anew")
	clearHand = guard.Declare("clear_by_hand", "SQLite only: a database too large to be cleared beside people, or that took too long once, is cleared beside them all the same")
)

// ClearLimits bound a clear beside people, whose saves wait for it. A clear
// that meets one is left to the person who runs the server, for a time when
// it is stopped (ClearState.ByHand).
type ClearLimits struct {
	// Live is the largest database file cleared, in bytes.
	Live int64
	// Hold is how long the file may take to be written anew: past it the
	// clear is stopped, and nothing has changed. A write that waited all of
	// it, and then its lock budget, is still within the write time-out.
	Hold time.Duration
	// Free gives the space free on a folder's disk; a test's own gives what
	// it likes.
	Free func(dir string) (int64, error)
}

// On a Mac beside other work, a clear of 508 MB took 2.4 s at most. The
// slowest of any size, of 3 GB, took 14 ms for each MB: at that pace a file
// over about 350 MB meets its hold. One that met it went on for up to 3 ms
// for each MB, 1.5 s for 512 MiB. So at worst a save waits the hold of 5 s,
// those 1.5 s, 1 s for the log and its lock budget of 5 s: 12.5 s, which
// leaves 2.5 s of the write time-out of 15 s.
func defaultClearLimits() ClearLimits {
	return ClearLimits{Live: 512 << 20, Hold: 5 * time.Second, Free: freeBytes}
}

// SetClearLimits gives a test's store limits of its own; a zero field keeps
// what stands. No clear may be running.
func (s *Store) SetClearLimits(l ClearLimits) {
	if l.Live != 0 {
		s.clear.Live = l.Live
	}
	if l.Hold != 0 {
		s.clear.Hold = l.Hold
	}
	if l.Free != nil {
		s.clear.Free = l.Free
	}
}

// How long a clear holds the writer for readers of an older state to end, at
// once after it wrote the file, and at each later try.
const (
	logHoldFirst = time.Second
	logHoldAgain = 100 * time.Millisecond
	logPause     = 5 * time.Millisecond
)

// Space is what a clear needs of a folder's disk while it runs, and what is
// free there, in bytes.
type Space struct {
	Dir        string
	Need, Free int64
}

// SpaceError is a clear not begun for want of free space.
type SpaceError struct{ Space }

func (e *SpaceError) Error() string {
	return fmt.Sprintf("clearing the database file needs %d bytes free in %s, and %d are", e.Need, e.Dir, e.Free)
}

// ErrClearStopped is a clear beside people that took longer than its hold.
var ErrClearStopped = errors.New("stopped after its hold, so that saves need not wait longer")

// holdClock counts how long clears have held the writer.
type holdClock struct {
	mu    sync.Mutex
	since time.Time // of the clear that holds it now; zero for none
	total time.Duration
}

func (h *holdClock) start() {
	h.mu.Lock()
	h.since = time.Now()
	h.mu.Unlock()
}

func (h *holdClock) stop() {
	h.mu.Lock()
	h.total += time.Since(h.since)
	h.since = time.Time{}
	h.mu.Unlock()
}

func (h *holdClock) held() time.Duration {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.since.IsZero() {
		return h.total
	}
	return h.total + time.Since(h.since)
}

// AcquireWriterWithin is AcquireWriter for at most budget, in which the time
// a clear holds the writer does not count: a save that meets one is served
// after it, however short its budget. It answers that time too, for what
// else the caller bounds by the same budget, and context.DeadlineExceeded
// once the budget is spent. The caller keeps its place in the queue.
func (s *Store) AcquireWriterWithin(ctx context.Context, budget time.Duration) (release func(), cleared time.Duration, err error) {
	if s.gate == nil {
		return func() {}, 0, nil
	}
	start, before := time.Now(), s.holds.held()
	during := func() time.Duration {
		if clearWait.Off() {
			return 0
		}
		return s.holds.held() - before
	}
	// The timer looks again when a clear took some of the time, so that the
	// wait below is one wait and keeps its place.
	spent := make(chan struct{})
	var mu sync.Mutex
	var timer *time.Timer
	var over bool
	mu.Lock()
	timer = time.AfterFunc(budget, func() {
		mu.Lock()
		defer mu.Unlock()
		if left := budget - (time.Since(start) - during()); over {
			return
		} else if left > 0 {
			timer.Reset(max(left, time.Millisecond))
			return
		}
		close(spent)
	})
	mu.Unlock()
	defer func() {
		mu.Lock()
		over = true
		timer.Stop()
		mu.Unlock()
	}()
	select {
	case s.gate <- struct{}{}:
		return func() { <-s.gate }, during(), nil
	case <-ctx.Done():
		return nil, during(), ctx.Err()
	case <-spent:
		return nil, during(), context.DeadlineExceeded
	}
}

// fileSize is an SQLite database's size, pages still in the log included.
func fileSize(ctx context.Context, q Queryer) (int64, error) {
	var pages, page int64
	if err := q.QueryRowContext(ctx, "PRAGMA page_count").Scan(&pages); err != nil {
		return 0, err
	}
	if err := q.QueryRowContext(ctx, "PRAGMA page_size").Scan(&page); err != nil {
		return 0, err
	}
	return pages * page, nil
}

// ClearState is what stands in the way of a clear beside people now:
// nothing, when it has neither Short nor ByHand.
type ClearState struct {
	// Size is the SQLite database's, pages still in the log included; 0 on
	// PostgreSQL.
	Size int64
	// Needs is the free space that a clear takes for a time, by folder, and
	// Short the first of it that is not there; where both folders are on one
	// disk, Short asks the first for the sum.
	Needs []Space
	Short *SpaceError
	// Unread is why the space free in a folder of Needs can't be read. What it
	// needs is then not known to be missing, and stands in no clear's way: one
	// that meets a full disk has changed nothing.
	Unread error
	// ByHand says that it waits for somebody to stop the server and run
	// baton redaction clear: the file is larger than ClearLimits.Live, or a
	// clear was stopped after its hold since this store was opened.
	ByHand bool
	// FailingSince is since when none has succeeded for a reason of its own,
	// in the engine's milliseconds, as SetClearFailing was told; 0 for none.
	FailingSince int64
}

// SetClearFailing notes since when clears beside people fail, for ClearState
// to tell; 0 once one has succeeded. Whoever has the file cleared says it,
// since a clear may be finished only later (EmptyLog).
func (s *Store) SetClearFailing(since int64) { s.clearFailing.Store(since) }

// ClearState reads it through q. A clear needs twice the file's size free
// beside it, for the log that holds the file anew and room to go on, and
// once in the folder where SQLite makes the copy it writes from, which may
// lie on another volume.
func (s *Store) ClearState(ctx context.Context, q Queryer) (ClearState, error) {
	var c ClearState
	if s.Engine != SQLite {
		return c, nil
	}
	var err error
	if c.Size, err = fileSize(ctx, q); err != nil {
		return c, fmt.Errorf("clear: %w", err)
	}
	c.FailingSince = s.clearFailing.Load()
	c.ByHand = !clearHand.Off() && (c.Size > s.clear.Live || s.clearSlow.Load())
	c.Needs = []Space{{Dir: filepath.Dir(s.dsn), Need: 2 * c.Size}, {Dir: sqliteTempDir(), Need: c.Size}}
	for i := range c.Needs {
		n := &c.Needs[i]
		if n.Free, err = s.clear.Free(n.Dir); err != nil {
			n.Free, c.Unread = math.MaxInt64, fmt.Errorf("free space in %s: %w", n.Dir, err)
		}
	}
	// One disk has to hold both.
	data := c.Needs[0]
	if oneVolume(data.Dir, c.Needs[1].Dir) {
		data.Need += c.Needs[1].Need
	}
	for _, n := range []Space{c.Needs[1], data} {
		if n.Free < n.Need {
			c.Short = &SpaceError{n}
		}
	}
	return c, nil
}

// sqliteTempDir is where SQLite makes its temporary files: the first of
// these that is a folder.
func sqliteTempDir() string {
	if runtime.GOOS == "windows" {
		return os.TempDir()
	}
	for _, d := range []string{os.Getenv("SQLITE_TMPDIR"), os.Getenv("TMPDIR"), "/var/tmp", "/usr/tmp", "/tmp"} {
		if fi, err := os.Stat(d); d != "" && err == nil && fi.IsDir() {
			return filepath.Clean(d)
		}
	}
	return "."
}

// Clear makes what was deleted before it gone from the SQLite database's
// files: VACUUM writes the file anew from the rows that are left, and the
// log is then emptied to nothing.
//
// It holds the writer for all of it. A save that comes meanwhile waits, and
// the wait does not count against its budget (AcquireWriterWithin); reads go
// on. before runs first, under the writer: what it reads of committed work,
// the clear reaches. It answers whether the log is empty. It is not while a
// reader is in a state from before, as a backup may be for minutes: the old
// text is then still in the files, and EmptyLog finishes the clear later.
//
// alone says that no server is running, so that nobody waits: the clear then
// takes as long as it takes. Otherwise it is stopped after its hold
// (ClearLimits), and no other is begun beside people by this store
// (ClearState.ByHand). A clear that is stopped, by its hold or by ctx, or that
// meets a full disk, has changed nothing.
func (s *Store) Clear(ctx context.Context, alone bool, before func(ctx context.Context, q Queryer) error) (empty bool, err error) {
	if s.Engine != SQLite {
		return false, errors.New("clear: not an SQLite database")
	}
	release, err := s.AcquireWriter(ctx)
	if err != nil {
		return false, err
	}
	defer release()
	s.holds.start()
	defer s.holds.stop()
	conn, err := s.W.Conn(ctx)
	if err != nil {
		return false, fmt.Errorf("clear: %w", err)
	}
	defer conn.Close()
	if err := before(ctx, conn); err != nil {
		return false, fmt.Errorf("clear: %w", err)
	}
	if !clearRoom.Off() {
		if c, err := s.ClearState(ctx, conn); err != nil {
			return false, err
		} else if c.Short != nil {
			return false, c.Short
		}
	}
	if !clearFile.Off() {
		vctx := ctx
		if !alone && !clearHold.Off() {
			var cancel context.CancelFunc
			vctx, cancel = context.WithTimeout(ctx, s.clear.Hold)
			defer cancel()
		}
		if _, err := conn.ExecContext(vctx, "VACUUM"); err != nil {
			// What it had written of the new file is in the log, unused:
			// emptying the log gives the space back.
			_, _ = s.emptyLog(ctx, 0)
			if vctx.Err() != nil && ctx.Err() == nil {
				s.clearSlow.Store(true)
				return false, fmt.Errorf("clear: %w", ErrClearStopped)
			}
			return false, fmt.Errorf("clear: %w", err)
		}
	}
	return s.emptyLog(ctx, logHoldFirst)
}

// EmptyLog finishes a clear whose log a reader kept: it answers whether the
// log is empty now. It holds the writer for a moment.
func (s *Store) EmptyLog(ctx context.Context) (empty bool, err error) {
	release, err := s.AcquireWriter(ctx)
	if err != nil {
		return false, err
	}
	defer release()
	s.holds.start()
	defer s.holds.stop()
	return s.emptyLog(ctx, logHoldAgain)
}

// fileCut says whether the database's file ends where the database does. On
// Windows a file that a reader maps cannot be made smaller, and what lies
// past the database's end is from before the clear.
func (s *Store) fileCut(ctx context.Context, q Queryer) (bool, error) {
	size, err := fileSize(ctx, q)
	if err != nil {
		return false, fmt.Errorf("clear: %w", err)
	}
	fi, err := os.Stat(s.dsn)
	return err == nil && fi.Size() <= size, err
}

// emptyLog moves the log into the database file and cuts it to nothing, with
// the writer held. SQLite does so only at a moment when no reader is in the
// log. With no writer, those that begin once the log is in the file read the
// file alone, so it asks again until the earlier ones have ended, for at
// most hold.
//
// It asks through a connection of its own that waits for no lock: with the
// writer's 5 s, SQLite would hold every save for that long at each try.
func (s *Store) emptyLog(ctx context.Context, hold time.Duration) (bool, error) {
	if clearLog.Off() {
		return true, nil
	}
	db, err := sql.Open("sqlite", sqliteDSN(s.dsn, "immediate", 0, false, s.nonDurable, 0))
	if err != nil {
		return false, fmt.Errorf("clear: %w", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	for end := time.Now().Add(hold); ; {
		var busy, inLog, moved int64
		if err := db.QueryRowContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)").Scan(&busy, &inLog, &moved); err != nil && !IsBusy(err) {
			return false, fmt.Errorf("clear: the log: %w", err)
		} else if err == nil && busy == 0 {
			return s.fileCut(ctx, db)
		}
		if !time.Now().Before(end) {
			return false, nil
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(logPause):
		}
	}
}
