package secevent

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/store"
)

var (
	guardRecord   = guard.Declare("sec_events", "the security-event stream drops every refusal it is given")
	guardOverflow = guard.Declare("sec_overflow", "past the bucket cap, refusals are only counted in memory and never written")
)

// Keep is how long a security-event row is kept (appendix A3: 90 days).
const Keep = 90 * 24 * time.Hour

// MaxBuckets bounds the buckets held between flushes, so a flood of
// distinct refusals cannot exhaust memory. Past it, a refusal that would
// open a bucket is counted instead in its minute's overflow bucket for its
// code and rule, which names no credential, handle or address: the counts
// still reach the table, so an operator sees that events were lost, and a
// flood of cheap refusals from forged addresses cannot hide an attack's
// own events without trace. Overflow buckets are few (one per code, rule
// and minute) and are not bounded by MaxBuckets. Dropped counts them.
var MaxBuckets = 100000

// Overflow is the credential column's stand-in in an overflow bucket's key.
const Overflow = "overflow"

// Stream aggregates security events per minute and writes them to the
// security_event table. It implements core.SecEvents.
type Stream struct {
	st    *store.Store
	clock clock.Clock

	mu      sync.Mutex
	buckets map[string]*Bucket
	dropped int64
}

// Bucket is one row of the stream: every refusal of one code, by one
// credential (or for one attempted handle), from one address, in one minute;
// or one sign-in (core.SecSignedIn), by its new credential.
type Bucket struct {
	Minute       int64 // UTC milliseconds at the start of the minute
	CredentialID string
	ActorID      string
	Handle       string // the attempted handle of a failed sign-in
	Address      string
	Code         string
	RuleID       string
	Count        int64
	FirstAt      int64
	LastAt       int64
	// Operation is the operation refused, and Object the key of the
	// ticket, decision or workspace its path named.
	Operation string
	Object    string
	// Overflow marks a bucket that counts the refusals past MaxBuckets.
	Overflow bool
}

// Key is the bucket's unique name: its minute, its credential or attempted
// handle, its address, its code and its rule, then, when the refusal names
// an operation, the operation and its object.
func (b *Bucket) Key() string {
	who := b.CredentialID
	if who == "" && b.Handle != "" {
		who = "handle:" + b.Handle
	}
	if b.Overflow {
		who = Overflow
	}
	parts := []string{strconv.FormatInt(b.Minute, 10), who, b.Address, b.Code, b.RuleID}
	if b.Operation != "" {
		parts = append(parts, b.Operation, b.Object)
	}
	return strings.Join(parts, "|")
}

// New returns an empty stream writing to st, reading the time from clk.
func New(st *store.Store, clk clock.Clock) *Stream {
	if clk == nil {
		clk = clock.Wall{}
	}
	return &Stream{st: st, clock: clk, buckets: map[string]*Bucket{}}
}

// Record counts one refusal in its minute's bucket. It never blocks on the
// database.
func (s *Stream) Record(_ context.Context, e core.SecEvent) {
	if guardRecord.Off() {
		return
	}
	now := s.clock.NowMs()
	b := &Bucket{Minute: now - now%60000, Handle: e.AttemptedHandle, Code: e.Code, RuleID: e.RuleID, Operation: e.Operation, Object: e.Object, FirstAt: now, LastAt: now}
	if e.Addr.IsValid() {
		b.Address = e.Addr.Unmap().String()
	}
	if e.Actor != nil {
		b.CredentialID, b.ActorID = e.Actor.CredentialID, e.Actor.ID
		if b.Handle == "" && b.CredentialID == "" {
			b.Handle = e.Actor.Handle
		}
	}
	k := b.Key()
	s.mu.Lock()
	defer s.mu.Unlock()
	if have, ok := s.buckets[k]; ok {
		have.Count++
		if now > have.LastAt {
			have.LastAt = now
		}
		return
	}
	if len(s.buckets) >= MaxBuckets {
		s.dropped++
		if guardOverflow.Off() {
			return
		}
		o := &Bucket{Minute: b.Minute, Code: b.Code, RuleID: b.RuleID, FirstAt: now, LastAt: now, Overflow: true}
		ok := o.Key()
		if have, ok2 := s.buckets[ok]; ok2 {
			have.Count++
			if now > have.LastAt {
				have.LastAt = now
			}
			return
		}
		o.Count = 1
		s.buckets[ok] = o
		return
	}
	b.Count = 1
	s.buckets[k] = b
}

// Pending returns a copy of the buckets not yet flushed, sorted by key.
func (s *Stream) Pending() []Bucket {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Bucket, 0, len(s.buckets))
	for _, b := range s.buckets {
		out = append(out, *b)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key() < out[j].Key() })
	return out
}

// Dropped returns how many refusals found no bucket of their own since the
// stream began, and were counted in an overflow bucket.
func (s *Stream) Dropped() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.dropped
}

const upsert = `INSERT INTO security_event (id, minute, bucket, credential_id, actor_id, address, code, rule_id, operation, object, count, first_at, last_at)
	VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT (bucket) DO UPDATE SET count = security_event.count + excluded.count,
	first_at = CASE WHEN excluded.first_at < security_event.first_at THEN excluded.first_at ELSE security_event.first_at END,
	last_at = CASE WHEN excluded.last_at > security_event.last_at THEN excluded.last_at ELSE security_event.last_at END`

// Flush writes every pending bucket in one transaction, adding to a row the
// same bucket already has, and deletes rows older than 90 days. On failure
// the buckets are kept for the next flush.
func (s *Stream) Flush(ctx context.Context) error {
	s.mu.Lock()
	pending := s.buckets
	s.buckets = map[string]*Bucket{}
	s.mu.Unlock()
	now := s.clock.NowMs()
	err := bookkeep(ctx, s.st, func(ctx context.Context, tx *store.Tx) error {
		keys := make([]string, 0, len(pending))
		for k := range pending {
			keys = append(keys, k)
		}
		sort.Strings(keys) // a fixed order, so concurrent flushes cannot deadlock on PostgreSQL
		for _, k := range keys {
			b := pending[k]
			if _, err := tx.ExecContext(ctx, upsert, clock.NewID(clock.SecurityEventPrefix), b.Minute, k, b.CredentialID, b.ActorID,
				b.Address, b.Code, b.RuleID, b.Operation, b.Object, b.Count, b.FirstAt, b.LastAt); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, "DELETE FROM security_event WHERE minute < ?", now-Keep.Milliseconds())
		return err
	})
	if err != nil {
		s.mu.Lock()
		for k, b := range pending {
			if have, ok := s.buckets[k]; ok {
				have.Count += b.Count
				if b.FirstAt < have.FirstAt {
					have.FirstAt = b.FirstAt
				}
				if b.LastAt > have.LastAt {
					have.LastAt = b.LastAt
				}
			} else {
				s.buckets[k] = b
			}
		}
		s.mu.Unlock()
	}
	return err
}

// bookkeep runs fn in one short write transaction outside the write path:
// it waits its turn for SQLite's writer like any write, at most 5 s, and
// has 5 s from then.
func bookkeep(ctx context.Context, st *store.Store, fn func(ctx context.Context, tx *store.Tx) error) error {
	if st == nil {
		return errors.New("secevent: no store")
	}
	ctx = context.WithoutCancel(ctx)
	release, _, err := st.AcquireWriterWithin(ctx, 5*time.Second)
	if err != nil {
		return err
	}
	defer release()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := st.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(ctx, tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}
