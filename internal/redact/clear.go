package redact

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"sync"
	"time"

	"baton/internal/deps"
	"baton/internal/guard"
	"baton/internal/store"
)

// JobClear is the job that has redacted text cleared from the database's
// own files.
const JobClear = "redaction_clear"

var (
	guardClearOwed = guard.Declare("clear_owed",
		"a redaction counts as cleared from the database's files whatever is still in the log")
	guardClearFailing = guard.Declare("clear_failing",
		"a clear that fails, or whose log a reader keeps, is told to nobody but the log: every page goes on saying that the old text is cleared soon")
	guardClearPassed = guard.Declare("clear_passed",
		"the rest after a clear is measured by the clock as it is set, so one set back by an hour holds the next clear up for that hour")
	guardClearMeanwhile = guard.Declare("clear_meanwhile",
		"a lint rule edited while a clear runs, or while its log is kept, counts as cleared by it, though its old pattern came into the files later")
	guardClearTogether = guard.Declare("clear_together",
		"each redaction is cleared from the database's files at once, so ten of them in a minute stop everybody's saves ten times")
)

// When a clear begins, in the engine's milliseconds: once nobody has
// redacted, or edited a lint rule's pattern, for clearQuiet, or clearLatest
// after the first; and after one, not before clearRest times as long as it
// took, so that saves wait a tenth of the time at most. A clear that failed is tried again after clearAgain, and
// after twice as long at each failure that follows, up to clearFails times.
// A log that a reader has kept for clearKept counts as a failure too.
// What an earlier run of the server left owed waits for clearStart after the
// start, when the whole database file is read and each connection is new: a
// clear beside that is slow, and one that meets its hold is not tried again.
const (
	clearQuiet  = 2_000
	clearLatest = 10_000
	clearRest   = 10
	clearAgain  = 60_000
	clearFails  = 6
	clearKept   = 10 * 60_000
	clearStart  = 60_000
)

// clearer has the old text of redactions cleared from the SQLite database's
// files (store.Clear), several redactions in one clear. redaction.cleared_at
// is null for as long as that is owed, so a crash, a stop or a full disk
// leaves it owed, and the job does it after the next start. It is owed again
// once a lint rule's pattern, which may have held the redacted words, is
// edited (workspace's patternLeft): the old one is then where the old text was.
type clearer struct {
	mu sync.Mutex
	// passed is the engine's time that has passed, in milliseconds, to which
	// a clock set back adds nothing; seen is when it was last counted, and
	// next is when in it the next clear may begin.
	passed, seen, next int64
	// start is when the server started.
	start int64
	// written are the redactions whose old text is out of the file and may
	// be in the log, which a reader kept, since writtenAt in passed.
	written   []reached
	writtenAt int64
	// failed counts the failures in a row, the first of them at first, and
	// since is since when, in the engine's time, clears are said to fail.
	failed       int
	first, since int64
	// said is what the log was last told stands in the way.
	said string
}

func logOf(d deps.Deps) *slog.Logger {
	if d.Logger == nil {
		return slog.Default()
	}
	return d.Logger
}

// jobs are none on PostgreSQL, whose files are its own server's to clear.
func (cl *clearer) jobs(d deps.Deps) []deps.Job {
	if d.Store.Engine != store.SQLite {
		return nil
	}
	return []deps.Job{{Name: JobClear, Every: time.Second, Run: func(ctx context.Context) error { return cl.run(ctx, d) }}}
}

// now is the engine's time, up to which it counts what has passed.
func (cl *clearer) now(d deps.Deps) int64 {
	now := d.Clock.NowMs()
	if now > cl.seen || guardClearPassed.Off() {
		cl.passed += now - cl.seen
	}
	cl.seen = now
	return now
}

// run is the job, each second.
func (cl *clearer) run(ctx context.Context, d deps.Deps) error {
	cl.mu.Lock()
	defer cl.mu.Unlock()
	now := cl.now(d)
	// What is written waits for its log alone, and for no rest but a failure's.
	if cl.passed < cl.next && (len(cl.written) == 0 || cl.failed > 0) {
		return nil
	}
	if len(cl.written) > 0 {
		empty, err := d.Store.EmptyLog(ctx)
		if err != nil {
			return cl.fails(ctx, d, err, 0)
		}
		if !empty {
			if kept := cl.passed - cl.writtenAt; kept >= clearKept && cl.said != "kept" {
				cl.said = "kept"
				cl.failing(d, now-kept)
				logOf(d).Warn("the old text of redactions stays in the database's log for as long as a program reads an earlier state of the database: end that program, such as a backup or baton audit verify", "minutes", kept/60_000)
			}
			return nil
		}
		return cl.cleared(ctx, d)
	}
	o, err := uncleared(ctx, d.Store.R)
	if err != nil || o.n == 0 {
		return err
	}
	if o.first < cl.start && now >= cl.start && now-cl.start < clearStart {
		return nil
	}
	if quiet := now - o.last; quiet >= 0 && quiet < clearQuiet && now-o.first < clearLatest && !guardClearTogether.Off() {
		return nil
	}
	st, err := d.Store.ClearState(ctx, d.Store.R)
	if err != nil {
		return cl.fails(ctx, d, err, 0)
	}
	cl.tell(d, st)
	if st.ByHand || st.Short != nil {
		cl.next = cl.passed + clearAgain
		return nil
	}
	return cl.clear(ctx, d)
}

// tell logs once what stands in a clear's way, or what isn't known of it.
func (cl *clearer) tell(d deps.Deps, st store.ClearState) {
	switch {
	case st.ByHand && cl.said != "by hand":
		cl.said = "by hand"
		logOf(d).Warn("the old text of redactions stays in the database file: clearing it beside people would keep their saves waiting too long; stop the server and run baton redaction clear with its --data")
	case !st.ByHand && st.Short != nil && cl.said != "space":
		cl.said = "space"
		logOf(d).Warn("the old text of redactions stays in the database file until there is room to clear it", "folder", st.Short.Dir, "needs_bytes", st.Short.Need, "free_bytes", st.Short.Free)
	case !st.ByHand && st.Short == nil && st.Unread != nil && cl.said != "unread":
		cl.said = "unread"
		logOf(d).Warn("the old text of redactions is cleared from the database file without knowing whether there is room for that", "err", st.Unread)
	}
}

// fails has a failure tried again later. The second in a row is told until a
// clear succeeds: the first may be mended by the next try, a minute later, and
// nobody should stop the server for it. One cut short because the server stops
// is none.
func (cl *clearer) fails(ctx context.Context, d deps.Deps, err error, took int64) error {
	if ctx.Err() != nil {
		return err
	}
	if cl.failed == 0 {
		cl.first = cl.seen
	} else {
		cl.failing(d, cl.first)
	}
	cl.next = cl.passed + max(clearAgain<<min(cl.failed, clearFails), clearRest*took)
	cl.failed++
	return err
}

// failing has whoever asks told that clears fail, since the first time.
func (cl *clearer) failing(d deps.Deps, since int64) {
	if cl.since == 0 && !guardClearFailing.Off() {
		cl.since = since
		d.Store.SetClearFailing(since)
	}
}

// clear clears all that is owed, beside people.
func (cl *clearer) clear(ctx context.Context, d deps.Deps) error {
	began := time.Now()
	ids, empty, err := clearFiles(ctx, d.Store, false)
	took := time.Since(began).Milliseconds()
	cl.now(d)
	cl.next = cl.passed + clearRest*took
	var short *store.SpaceError
	switch {
	case errors.As(err, &short):
		cl.next = cl.passed + clearAgain
		cl.tell(d, store.ClearState{Short: short})
		return nil
	case errors.Is(err, store.ErrClearStopped):
		cl.next = cl.passed + clearAgain
		cl.tell(d, store.ClearState{ByHand: true})
		return nil
	case err != nil:
		return cl.fails(ctx, d, err, took)
	}
	cl.said, cl.failed = "", 0
	cl.written, cl.writtenAt = ids, cl.passed
	if !empty && !guardClearOwed.Off() {
		logOf(d).Info("the database file is written anew without the redacted text; its log still holds it for a reader of an earlier state", "redactions", len(ids), "ms", took)
		return nil
	}
	logOf(d).Info("the old text of redactions is cleared from the database file", "redactions", len(ids), "ms", took)
	return cl.cleared(ctx, d)
}

// cleared records that the redactions in cl.written are.
func (cl *clearer) cleared(ctx context.Context, d deps.Deps) error {
	if err := markCleared(ctx, d.Store, d.Clock.NowMs(), cl.written); err != nil {
		return cl.fails(ctx, d, err, 0)
	}
	cl.said, cl.written, cl.failed, cl.since = "", nil, 0, 0
	d.Store.SetClearFailing(0)
	return nil
}

// ErrLogKept says that a clear wrote the database file anew, and that a
// program still reads an earlier state, which the log keeps for it: the old
// text is in the log until that program ends.
var ErrLogKept = errors.New("another program is reading the database, so the old text is still in its log")

// ClearStopped is `baton redaction clear`: with no server running, it clears
// the old text of every redaction that is owed it from the SQLite
// database's files, however long that takes, and answers how many those are.
// Any error leaves them owed.
func ClearStopped(ctx context.Context, st *store.Store, now int64) (int, error) {
	ids, empty, err := clearFiles(ctx, st, true)
	if err != nil {
		return 0, err
	}
	if !empty {
		return 0, ErrLogKept
	}
	return len(ids), markCleared(ctx, st, now, ids)
}

// reached is a redaction whose old text a clear reaches, with the last edit
// of a lint rule that left its words in the files again when the clear took
// the writer, 0 for none.
type reached struct {
	id    string
	again int64
}

// afterClear runs once a clear has given back the writer, before what it
// reached is marked: a test has people write there.
var afterClear = func() {}

// clearFiles is one clear and the redactions it reaches: those committed
// when it took the writer. A redaction made later is not among them.
func clearFiles(ctx context.Context, st *store.Store, alone bool) (ids []reached, empty bool, err error) {
	empty, err = st.Clear(ctx, alone, func(ctx context.Context, q store.Queryer) (err error) {
		ids, err = unclearedNow(ctx, q)
		return err
	})
	afterClear()
	return ids, empty, err
}

// markCleared records that the old text of these redactions is gone from the
// database's files; not of one whose words an edit made since left there.
func markCleared(ctx context.Context, st *store.Store, now int64, done []reached) error {
	release, err := st.AcquireWriter(ctx)
	if err != nil {
		return err
	}
	defer release()
	tx, err := st.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, r := range done {
		if _, err := tx.ExecContext(ctx, `UPDATE redaction SET cleared_at = ?, again_first = NULL, again_seq = NULL
			WHERE cleared_at IS NULL AND id = ? AND (COALESCE(again_seq, 0) = ? OR ?)`, now, r.id, r.again, guardClearMeanwhile.Off()); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// owed is how many redactions are not cleared, and when the first and the
// last of them were made, or left in the files again.
type owed struct{ n, first, last int64 }

func uncleared(ctx context.Context, q store.Queryer) (owed, error) {
	var o owed
	var first, last sql.NullInt64
	err := q.QueryRowContext(ctx, `SELECT COUNT(*), MIN(COALESCE(f.at, r.created_at)), MAX(COALESCE(l.at, r.created_at)) FROM redaction r
		LEFT JOIN event f ON f.workspace_id = r.workspace_id AND f.seq = r.again_first
		LEFT JOIN event l ON l.workspace_id = r.workspace_id AND l.seq = r.again_seq
		WHERE r.cleared_at IS NULL`).Scan(&o.n, &first, &last)
	o.first, o.last = first.Int64, last.Int64
	return o, err
}

func unclearedNow(ctx context.Context, q store.Queryer) ([]reached, error) {
	rows, err := q.QueryContext(ctx, "SELECT id, COALESCE(again_seq, 0) FROM redaction WHERE cleared_at IS NULL")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []reached
	for rows.Next() {
		var r reached
		if err := rows.Scan(&r.id, &r.again); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
