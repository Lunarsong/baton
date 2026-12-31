package auth

import (
	"context"
	"errors"
	"sync"
	"time"

	"baton/internal/guard"
	"baton/internal/store"
)

var guardLastUse = guard.Declare("last_use", "a credential's uses are not recorded, so token.list and connection.list show none")

// Use is a credential's last use: when, from which client address and,
// where the client reported one, which install id (appendix E2).
type Use struct {
	At        int64
	Address   string
	InstallID string
}

// Touches coalesces the touch tables in memory (appendix E2): when each
// session was last seen and when and from where each credential was last
// used. Flush writes them in one transaction, every 30 s and at shutdown;
// the last interval may be lost in a crash. Reads see the newer of memory
// and the table, so token.list and connection.list include uses not yet
// flushed.
type Touches struct {
	mu       sync.Mutex
	seen     map[string]int64
	listened map[string]int64
	use      map[string]Use
}

// NewTouches returns an empty buffer.
func NewTouches() *Touches {
	return &Touches{seen: map[string]int64{}, listened: map[string]int64{}, use: map[string]Use{}}
}

// Seen records that a session was seen at.
func (t *Touches) Seen(session string, at int64) {
	if session == "" {
		return
	}
	t.mu.Lock()
	if at > t.seen[session] {
		t.seen[session] = at
	}
	t.mu.Unlock()
}

// Listened records that a session held a long-poll at: event.read with
// wait, which baton wait makes. It is written with the next flush, never
// per poll.
func (t *Touches) Listened(session string, at int64) {
	if session == "" {
		return
	}
	t.mu.Lock()
	if at > t.listened[session] {
		t.listened[session] = at
	}
	t.mu.Unlock()
}

// Used records a credential's use. An empty install id keeps the one
// recorded before.
func (t *Touches) Used(credential string, u Use) {
	if credential == "" || guardLastUse.Off() {
		return
	}
	t.mu.Lock()
	old, ok := t.use[credential]
	if !ok || u.At >= old.At {
		if u.InstallID == "" {
			u.InstallID = old.InstallID
		}
		t.use[credential] = u
	} else if old.InstallID == "" && u.InstallID != "" {
		old.InstallID = u.InstallID
		t.use[credential] = old
	}
	t.mu.Unlock()
}

// LastSeen returns when a session was last seen: the newer of memory and
// session_seen, or started when neither has it.
func (t *Touches) LastSeen(ctx context.Context, q store.Queryer, session string, started int64) (int64, error) {
	seen, _, err := t.Sighting(ctx, q, session, started)
	return seen, err
}

// Sighting returns, in one read, when a session was last seen (as
// LastSeen) and when it last listened: the newer of memory and
// session_seen, 0 when it never held a long-poll.
func (t *Touches) Sighting(ctx context.Context, q store.Queryer, session string, started int64) (seen, listened int64, err error) {
	t.mu.Lock()
	mem, memListened := t.seen[session], t.listened[session]
	t.mu.Unlock()
	var stored, storedListened int64
	err = q.QueryRowContext(ctx, "SELECT last_seen_at, listened_at FROM session_seen WHERE session_id = ?", session).Scan(&stored, &storedListened)
	if err != nil && !store.IsNoRows(err) {
		return 0, 0, err
	}
	return max(mem, stored, started), max(memListened, storedListened), nil
}

// LastUse returns a credential's last use: the newer of memory and
// credential_use. ok is false when it was never used.
func (t *Touches) LastUse(ctx context.Context, q store.Queryer, credential string) (Use, bool, error) {
	t.mu.Lock()
	mem, inMem := t.use[credential]
	t.mu.Unlock()
	var stored Use
	err := q.QueryRowContext(ctx, "SELECT last_used_at, address, install_id FROM credential_use WHERE credential_id = ?", credential).
		Scan(&stored.At, &stored.Address, &stored.InstallID)
	switch {
	case store.IsNoRows(err):
		return mem, inMem, nil
	case err != nil:
		return Use{}, false, err
	}
	if !inMem || stored.At > mem.At {
		return stored, true, nil
	}
	if mem.InstallID == "" {
		mem.InstallID = stored.InstallID
	}
	return mem, true, nil
}

// AnyUse reports whether a use held in memory, not yet flushed, came from
// an address match accepts: an enrolment request's card asks whether its
// address prefix was seen before (follow-up plan, section 4).
func (t *Touches) AnyUse(match func(address string) bool) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, u := range t.use {
		if u.Address != "" && match(u.Address) {
			return true
		}
	}
	return false
}

// Flush writes what is in memory to the touch tables, keeping the newer of
// each row, in one bookkeeping transaction (appendix E2: unversioned and
// without events). On failure the entries go back into memory.
func (t *Touches) Flush(ctx context.Context, st *store.Store) error {
	t.mu.Lock()
	seen, listened, use := t.seen, t.listened, t.use
	t.seen, t.listened, t.use = map[string]int64{}, map[string]int64{}, map[string]Use{}
	t.mu.Unlock()
	if len(seen) == 0 && len(listened) == 0 && len(use) == 0 {
		return nil
	}
	err := Bookkeep(ctx, st, func(ctx context.Context, tx *store.Tx) error {
		for s, at := range seen {
			if _, err := tx.ExecContext(ctx, `INSERT INTO session_seen (session_id, last_seen_at) VALUES (?, ?)
				ON CONFLICT (session_id) DO UPDATE SET last_seen_at = excluded.last_seen_at
				WHERE session_seen.last_seen_at < excluded.last_seen_at`, s, at); err != nil {
				return err
			}
		}
		for s, at := range listened {
			if _, err := tx.ExecContext(ctx, `INSERT INTO session_seen (session_id, last_seen_at, listened_at) VALUES (?, ?, ?)
				ON CONFLICT (session_id) DO UPDATE SET listened_at = excluded.listened_at
				WHERE session_seen.listened_at < excluded.listened_at`, s, at, at); err != nil {
				return err
			}
		}
		for c, u := range use {
			if _, err := tx.ExecContext(ctx, `INSERT INTO credential_use (credential_id, last_used_at, address, install_id) VALUES (?, ?, ?, ?)
				ON CONFLICT (credential_id) DO UPDATE SET last_used_at = excluded.last_used_at, address = excluded.address,
				install_id = CASE WHEN excluded.install_id <> '' THEN excluded.install_id ELSE credential_use.install_id END
				WHERE credential_use.last_used_at <= excluded.last_used_at`, c, u.At, u.Address, u.InstallID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		for s, at := range seen {
			t.Seen(s, at)
		}
		for s, at := range listened {
			t.Listened(s, at)
		}
		for c, u := range use {
			t.Used(c, u)
		}
	}
	return err
}

// atWriter waits at the writer gate for as long as ctx has left, and answers
// the context for what follows, which ends with ctx or at its moved deadline.
func atWriter(ctx context.Context, st *store.Store) (context.Context, func(), error) {
	end, dated := ctx.Deadline()
	if !dated {
		release, err := st.AcquireWriter(ctx)
		return ctx, release, err
	}
	live, cancel := context.WithCancel(context.WithoutCancel(ctx))
	stop := context.AfterFunc(ctx, func() {
		if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
			cancel()
		}
	})
	release, cleared, err := st.AcquireWriterWithin(live, time.Until(end))
	if err != nil {
		stop()
		cancel()
		return nil, nil, err
	}
	moved, done := context.WithDeadline(live, end.Add(cleared))
	return moved, func() {
		release()
		done()
		stop()
		cancel()
	}, nil
}

// Bookkeep runs fn in one short write transaction outside the write path:
// for the touch tables, a code's failed attempts and the setup link, which
// appendix E2 and plan section 4 keep out of the event stream. On SQLite it
// waits its turn at the writer gate like any write, and as for a save, the
// time a clear of the database file takes of that wait (store.Clear) does not
// count: ctx's deadline, if it has one, moves by it.
func Bookkeep(ctx context.Context, st *store.Store, fn func(ctx context.Context, tx *store.Tx) error) error {
	ctx, release, err := atWriter(ctx, st)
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
	if err := fn(ctx, tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}
