// Package core is the spike's service layer: the write path of design
// section 1 reduced to what slice 0 must prove (the lock, the clock, events
// and the feed, sessions, claims, versions, idempotency keys and WIP limits).
package core

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"baton/spike/internal/store"
)

// Config configures a Service.
type Config struct {
	Engine store.Engine
	// DSN is a file path for SQLite and a URL for PostgreSQL.
	DSN string
	// LockTimeout bounds the wait for the write lock (design 1.3: 5 s).
	LockTimeout time.Duration
	// WriteTimeout is the server-side limit on a whole write, which runs on a
	// context detached from the caller's.
	WriteTimeout time.Duration
	// SessionTTL is a session's lifetime (design 3: at most 24 hours, the
	// default). The soak shortens it so the reaper's revocation path runs.
	SessionTTL time.Duration
	// Clock is read once per write, after the lock. Defaults to the wall clock.
	Clock Clock
	// NonDurable skips SQLite's fullfsync on macOS (store.Options); for
	// comparison only.
	NonDurable bool
	// Hooks are test-only pause points; nil in normal use.
	Hooks *Hooks
}

// Hooks let tests stop a command at a chosen point to force an interleaving.
type Hooks struct {
	BeforeLock    func(op string) // as a write starts to lock: after identify, validation and the first idempotency lookup
	AfterLock     func(op string) // after the lock statements and the clock read
	AfterRecheck  func(op string) // after the session recheck under the lock
	BeforeCommit  func(op string)
	AtCommit      func(op string) // after the deadline check, just before COMMIT
	BeforeAdvance func(op string) // after COMMIT returned, before the feed's watermark moves
	FeedAfterRead func(ws int64)  // in a long-poll, between the read and the wait
	// ReaperAfterScan runs after the reaper's unlocked scan, before it locks.
	ReaperAfterScan func(claimIDs []string)
}

// Service is one Baton server's write path over one database.
type Service struct {
	cfg   Config
	db    *store.DB
	feed  *Feed
	Stats *Stats
}

// Open opens the database, migrates it and loads the feed watermarks.
func Open(ctx context.Context, cfg Config) (*Service, error) {
	if cfg.LockTimeout <= 0 {
		cfg.LockTimeout = 5 * time.Second
	}
	if cfg.WriteTimeout <= 0 {
		cfg.WriteTimeout = 15 * time.Second
	}
	if cfg.SessionTTL <= 0 || cfg.SessionTTL > 24*time.Hour {
		cfg.SessionTTL = 24 * time.Hour
	}
	if cfg.Clock == nil {
		cfg.Clock = WallClock{}
	}
	db, err := store.Open(ctx, store.Options{Engine: cfg.Engine, DSN: cfg.DSN, LockTimeout: cfg.LockTimeout, NonDurable: cfg.NonDurable})
	if err != nil {
		return nil, err
	}
	s := &Service{cfg: cfg, db: db, feed: newFeed(), Stats: &Stats{}}
	rows, err := db.R.QueryContext(ctx, "SELECT id, event_seq FROM workspace")
	if err != nil {
		db.Close()
		return nil, err
	}
	for rows.Next() {
		var id, seq int64
		if err := rows.Scan(&id, &seq); err != nil {
			rows.Close()
			db.Close()
			return nil, err
		}
		s.feed.Advance(id, seq)
	}
	rows.Close()
	return s, rows.Err()
}

// Close closes the database.
func (s *Service) Close() error { return s.db.Close() }

// DB exposes the store to tests and the soak's checks.
func (s *Service) DB() *store.DB { return s.db }

// DSN returns the database the service opened.
func (s *Service) DSN() string { return s.cfg.DSN }

// Engine returns the engine in use.
func (s *Service) Engine() store.Engine { return s.cfg.Engine }

// FeedHead returns the committed-sequence watermark of a workspace stream.
func (s *Service) FeedHead(ws int64) int64 { return s.feed.Head(ws) }

func (s *Service) hook(f func(string), op string) {
	if f != nil {
		f(op)
	}
}

func (s *Service) hooks() *Hooks {
	if s.cfg.Hooks == nil {
		return &Hooks{}
	}
	return s.cfg.Hooks
}

// Stats collects what the soak reports.
type Stats struct {
	mu        sync.Mutex
	lockWaits []time.Duration
	Commits   int64
	Busy      int64
	TimedOut  int64 // writes refused busy because the server-side time-out passed
	// BusyEarly counts busy refusals given before the lock budget ran out and
	// without the write time-out: outside appendix B's case for busy.
	BusyEarly                 int64
	BusyEarlyErrors           []string
	ConnLost                  int64 // writes refused busy because their connection was lost before COMMIT
	CommitUnknown             int64 // COMMIT itself failed: the outcome is unknown (also counted internal)
	Internal                  int64
	InternalErrors            []string
	ReaperExpired             int64
	ReaperRevokedEndedSession int64
	// CancelledMidWrite counts commands whose caller's context ended while
	// they ran; with writes detached they still finish.
	CancelledMidWrite int64
}

func (st *Stats) addLockWait(d time.Duration) {
	st.mu.Lock()
	st.lockWaits = append(st.lockWaits, d)
	st.mu.Unlock()
}

func (st *Stats) add(f func(*Stats)) {
	st.mu.Lock()
	f(st)
	st.mu.Unlock()
}

// LockWait summarises the lock waits seen so far.
type LockWait struct {
	N                  int
	P50, P90, P99, Max time.Duration
}

func (l LockWait) String() string {
	return fmt.Sprintf("n=%d p50=%s p90=%s p99=%s max=%s", l.N, l.P50, l.P90, l.P99, l.Max)
}

// LockWaits returns the lock-wait percentiles.
func (st *Stats) LockWaits() LockWait { return st.LockWaitsFrom(0) }

func summarise(w []time.Duration) LockWait {
	if len(w) == 0 {
		return LockWait{}
	}
	sort.Slice(w, func(i, j int) bool { return w[i] < w[j] })
	pct := func(p float64) time.Duration { return w[int(p*float64(len(w)-1))] }
	return LockWait{N: len(w), P50: pct(0.50), P90: pct(0.90), P99: pct(0.99), Max: w[len(w)-1]}
}

// Read calls f with the counters, under their lock.
func (st *Stats) Read(f func(*Stats)) { st.add(f) }

// RecordInternal counts an internal error found outside execute, such as a
// handler's panic.
func (st *Stats) RecordInternal(msg string) {
	st.add(func(st *Stats) {
		st.Internal++
		if len(st.InternalErrors) < 50 {
			st.InternalErrors = append(st.InternalErrors, msg)
		}
	})
}

// LockWaitCount returns how many lock waits have been measured.
func (st *Stats) LockWaitCount() int {
	st.mu.Lock()
	defer st.mu.Unlock()
	return len(st.lockWaits)
}

// LockWaitsFrom summarises the lock waits measured after the first i.
func (st *Stats) LockWaitsFrom(i int) LockWait {
	st.mu.Lock()
	w := append([]time.Duration(nil), st.lockWaits[min(i, len(st.lockWaits)):]...)
	st.mu.Unlock()
	return summarise(w)
}

// MidWriteCancels returns CancelledMidWrite.
func (st *Stats) MidWriteCancels() int64 {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.CancelledMidWrite
}

// Snapshot copies the counters.
func (st *Stats) Snapshot() (commits, busy, internal, reaperExpired, reaperRevoked int64, internalErrs []string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.Commits, st.Busy, st.Internal, st.ReaperExpired, st.ReaperRevokedEndedSession, append([]string(nil), st.InternalErrors...)
}
