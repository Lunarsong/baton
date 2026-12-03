// Package watermark holds, per event stream, the highest committed sequence
// number, and lets long-polls wait for it to pass their cursor (appendix A9).
//
// core calls Advance after each COMMIT (stage 13); the feed calls Wait between
// its short read transactions, never inside one. A poller reads seq > after,
// then waits on the watermark, which Wait re-checks under its mutex before
// sleeping, so a commit between the read and the wait is never missed.
package watermark

import (
	"context"
	"sync"
	"time"

	"baton/internal/guard"
)

var feedWake = guard.Declare("feed_wake",
	"Wait skips its check of the watermark against the cursor, so a commit between a poller's read and its wait is missed")

// InstanceStream is the instance's event stream (workspace_id 0): identity
// writes commit there.
const InstanceStream int64 = 0

// RecheckEvery is how often a waiting long-poll rechecks its credential when
// no identity write wakes it first (A3: a revoked credential's long-polls
// close within 1 s).
const RecheckEvery = time.Second

// Hub holds every stream's watermark. The zero value is not usable; call New.
type Hub struct {
	mu      sync.Mutex
	streams map[int64]*head
}

type head struct {
	seq int64
	ch  chan struct{} // closed and replaced on every advance
}

// New returns an empty hub: every stream starts at 0 until advanced.
func New() *Hub { return &Hub{streams: map[int64]*head{}} }

func (h *Hub) get(stream int64) *head {
	s, ok := h.streams[stream]
	if !ok {
		s = &head{ch: make(chan struct{})}
		h.streams[stream] = s
	}
	return s
}

// Advance raises a stream's watermark to seq, if it is higher, and wakes
// every waiter on the stream.
func (h *Hub) Advance(stream, seq int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.get(stream)
	if seq > s.seq {
		s.seq = seq
		close(s.ch)
		s.ch = make(chan struct{})
	}
}

// Head returns a stream's watermark: the highest sequence known committed.
// It moves only after COMMIT returns, so it can lag a row a reader already
// sees; a page's head_seq must never be reported behind its cursor (the
// feed reads the stream's head row then).
func (h *Hub) Head(stream int64) int64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.get(stream).seq
}

// subscribe returns, under one lock, the channel the next advance closes and
// the current watermark.
func (h *Hub) subscribe(stream int64) (<-chan struct{}, int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.get(stream)
	return s.ch, s.seq
}

// Wait blocks until stream's watermark passes after, then returns nil: the
// caller reads again. It returns ctx's error when ctx ends first (a
// long-poll's wait has run out, or its client left).
//
// When recheck is set, Wait calls it before sleeping, again after every
// commit to the instance stream (session ends and revocations commit there),
// and at least every RecheckEvery; when it fails, Wait returns its error, so
// a long-poll whose credential has ended closes promptly.
func (h *Hub) Wait(ctx context.Context, stream, after int64, recheck func() error) error {
	var tick <-chan time.Time
	if recheck != nil {
		t := time.NewTicker(RecheckEvery)
		defer t.Stop()
		tick = t.C
	}
	for {
		var identity <-chan struct{}
		if recheck != nil {
			// Subscribe before the check: an identity write that commits
			// after it closes this channel.
			identity, _ = h.subscribe(InstanceStream)
			if err := recheck(); err != nil {
				return err
			}
		}
		ch, seq := h.subscribe(stream)
		if seq > after && !feedWake.Off() {
			return nil
		}
		select {
		case <-ch:
			if feedWake.Off() {
				return nil
			}
		case <-identity:
		case <-tick:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
