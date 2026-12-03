package core

import "sync"

// Feed holds, per stream, the highest committed sequence and a channel that
// is closed and replaced whenever it advances.
type Feed struct {
	mu sync.Mutex
	ws map[int64]*feedHead
}

type feedHead struct {
	head int64
	ch   chan struct{}
}

func newFeed() *Feed { return &Feed{ws: map[int64]*feedHead{}} }

func (f *Feed) get(ws int64) *feedHead {
	h, ok := f.ws[ws]
	if !ok {
		h = &feedHead{ch: make(chan struct{})}
		f.ws[ws] = h
	}
	return h
}

// Advance raises the watermark after a commit and wakes every waiter.
func (f *Feed) Advance(ws, seq int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	h := f.get(ws)
	if seq > h.head {
		h.head = seq
		close(h.ch)
		h.ch = make(chan struct{})
	}
}

// Head returns the watermark.
func (f *Feed) Head(ws int64) int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.get(ws).head
}

// subscribe returns, under one lock, the channel the next advance closes and
// the current watermark.
func (f *Feed) subscribe(ws int64) (<-chan struct{}, int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	h := f.get(ws)
	return h.ch, h.head
}
