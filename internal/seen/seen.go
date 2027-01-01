// Package seen is the home of session_seq (slice 2d plan, sections 3 and
// 10, ruling 6; R76), the touch table migration 08200 creates: the last
// sequence number a session's digest and event.read delivered in each
// workspace, so its next digest starts there. A touch table is a
// bookkeeping write outside execute, unversioned and without events: Saw
// coalesces in memory, and Flush writes it every FlushEvery and when the
// server stops, so a lost flush only widens a window. feed, digest, needs and entry
// import this package, and it imports only store.
package seen

import (
	"context"
	"sync"
	"time"

	"baton/internal/store"
)

// FlushEvery is how often session_seq is written, as the touch tables are
// (appendix E2).
const FlushEvery = 30 * time.Second

// endedLookback is how many of an actor's ended sessions, newest ended
// first, Since reads for one that left a mark in the workspace.
const endedLookback = 20

type key struct {
	session string
	ws      int64
}

// marks holds what Saw and SawNotice recorded and Flush has not yet
// written. The server's every store shares it: a mark is written only to
// the store whose session it is.
var marks = struct {
	sync.Mutex
	seq    map[key]int64
	notice map[key]int64
}{seq: map[key]int64{}, notice: map[key]int64{}}

// SawNotice records that session sessionID was delivered its notices from
// workspace ws's events up to seq (slice 3 plan, section 3; ruling 16):
// notice_seq, beside seq on the same row, flushed with it. A mark only
// rises. ws is 0 for the instance's events, which say what a session's
// connection gained.
func SawNotice(sessionID string, ws, seq int64) {
	if sessionID == "" || ws < 0 || seq <= 0 {
		return
	}
	k := key{sessionID, ws}
	marks.Lock()
	if seq > marks.notice[k] {
		marks.notice[k] = seq
	}
	marks.Unlock()
}

// NoticeSince returns where session sessionID's notices in workspace ws
// start: the newer of memory and notice_seq, 0 when it was delivered none.
// Unlike Since it never reads an ended session's mark: a notice is about
// the session's own claims, so a new session has none before it.
func NoticeSince(ctx context.Context, q store.Queryer, sessionID string, ws int64) (int64, error) {
	var stored int64
	err := q.QueryRowContext(ctx, "SELECT notice_seq FROM session_seq WHERE session_id = ? AND workspace_id = ?", sessionID, ws).Scan(&stored)
	if err != nil && !store.IsNoRows(err) {
		return 0, err
	}
	marks.Lock()
	defer marks.Unlock()
	return max(stored, marks.notice[key{sessionID, ws}]), nil
}

// Saw records that session sessionID was delivered workspace ws's events
// up to seq. A mark only rises: a lower seq leaves the higher one.
func Saw(sessionID string, ws, seq int64) {
	if sessionID == "" || ws <= 0 || seq <= 0 {
		return
	}
	k := key{sessionID, ws}
	marks.Lock()
	if seq > marks.seq[k] {
		marks.seq[k] = seq
	}
	marks.Unlock()
}

// Told returns the last sequence number session sessionID was itself
// delivered in workspace ws, 0 when none: unlike Since, never an ended
// session's, which this one did not read.
func Told(ctx context.Context, q store.Queryer, sessionID string, ws int64) (int64, error) {
	var stored int64
	err := q.QueryRowContext(ctx, "SELECT seq FROM session_seq WHERE session_id = ? AND workspace_id = ?", sessionID, ws).Scan(&stored)
	if err != nil && !store.IsNoRows(err) {
		return 0, err
	}
	return max(stored, held(sessionID, ws)), nil
}

func held(sessionID string, ws int64) int64 {
	marks.Lock()
	defer marks.Unlock()
	return marks.seq[key{sessionID, ws}]
}

// Since returns where session sessionID's window in workspace ws starts
// (ruling 6; digest.html, "A window of one's own"): the last sequence
// number that session was delivered there, the newer of memory and
// session_seq. A session delivered nothing there yet starts where its
// actor's last ended session that was delivered something there left
// off, and at 0 when none was. It never reads another live session's
// mark, so live sessions never share a window.
func Since(ctx context.Context, q store.Queryer, sessionID, actorID string, ws int64) (int64, error) {
	var stored int64
	err := q.QueryRowContext(ctx, "SELECT seq FROM session_seq WHERE session_id = ? AND workspace_id = ?", sessionID, ws).Scan(&stored)
	if err != nil && !store.IsNoRows(err) {
		return 0, err
	}
	if n := max(stored, held(sessionID, ws)); n > 0 {
		return n, nil
	}
	rows, err := q.QueryContext(ctx, `SELECT s.id, COALESCE(ss.seq, 0) FROM session s
		LEFT JOIN session_seq ss ON ss.session_id = s.id AND ss.workspace_id = ?
		WHERE s.actor_id = ? AND s.id <> ? AND s.ended_at IS NOT NULL
		ORDER BY s.ended_at DESC, s.id DESC LIMIT ?`, ws, actorID, sessionID, endedLookback)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var seq int64
		if err := rows.Scan(&id, &seq); err != nil {
			return 0, err
		}
		if n := max(seq, held(id, ws)); n > 0 {
			return n, nil
		}
	}
	return 0, rows.Err()
}

// Flush writes the marks held in memory to session_seq, keeping the higher
// of each row, in one bookkeeping transaction, and only for sessions st
// holds; on failure the marks go back into memory.
func Flush(ctx context.Context, st *store.Store, now int64) error {
	marks.Lock()
	held, notices := marks.seq, marks.notice
	marks.seq, marks.notice = map[key]int64{}, map[key]int64{}
	marks.Unlock()
	if len(held) == 0 && len(notices) == 0 {
		return nil
	}
	err := bookkeep(ctx, st, func(tx *store.Tx) error {
		for k, seq := range held {
			if _, err := tx.ExecContext(ctx, `INSERT INTO session_seq (session_id, workspace_id, seq, updated_at)
				SELECT CAST(? AS TEXT), CAST(? AS BIGINT), CAST(? AS BIGINT), CAST(? AS BIGINT) WHERE EXISTS (SELECT 1 FROM session WHERE id = ?)
				ON CONFLICT (session_id, workspace_id) DO UPDATE SET seq = excluded.seq, updated_at = excluded.updated_at
				WHERE session_seq.seq < excluded.seq`, k.session, k.ws, seq, now, k.session); err != nil {
				return err
			}
		}
		// A notice mark on a row with no seq yet starts it at 0, which
		// Since reads as delivered nothing.
		for k, seq := range notices {
			if _, err := tx.ExecContext(ctx, `INSERT INTO session_seq (session_id, workspace_id, seq, notice_seq, updated_at)
				SELECT CAST(? AS TEXT), CAST(? AS BIGINT), 0, CAST(? AS BIGINT), CAST(? AS BIGINT) WHERE EXISTS (SELECT 1 FROM session WHERE id = ?)
				ON CONFLICT (session_id, workspace_id) DO UPDATE SET notice_seq = excluded.notice_seq, updated_at = excluded.updated_at
				WHERE session_seq.notice_seq < excluded.notice_seq`, k.session, k.ws, seq, now, k.session); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		for k, seq := range held {
			Saw(k.session, k.ws, seq)
		}
		for k, seq := range notices {
			SawNotice(k.session, k.ws, seq)
		}
	}
	return err
}

// bookkeep runs fn in one short write transaction outside execute, at the
// writer gate like any write (auth.Bookkeep's pattern; seen imports only
// store).
func bookkeep(ctx context.Context, st *store.Store, fn func(tx *store.Tx) error) error {
	release, err := st.AcquireWriter(ctx)
	if err != nil {
		return err
	}
	defer release()
	conn, err := st.W.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}
