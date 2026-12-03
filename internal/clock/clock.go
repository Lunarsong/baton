// Package clock holds the time sources the write path reads, Baton's sortable
// ids and its secret tokens.
//
// Times are UTC milliseconds (appendix E). The write path reads the clock once
// per command, after the lock (design 1.3); tests and the soak use Fake.
package clock

import (
	"sync/atomic"
	"time"
)

// Clock is the wall clock the write path reads after taking the lock.
type Clock interface{ NowMs() int64 }

// Wall reads the system clock.
type Wall struct{}

// NowMs returns the system time in UTC milliseconds.
func (Wall) NowMs() int64 { return time.Now().UnixMilli() }

// Fake is a settable clock for tests and the soak. It is safe for concurrent
// use.
type Fake struct{ ms atomic.Int64 }

// NewFake starts a fake clock at ms.
func NewFake(ms int64) *Fake {
	c := &Fake{}
	c.ms.Store(ms)
	return c
}

// NowMs returns the fake time.
func (c *Fake) NowMs() int64 { return c.ms.Load() }

// Set moves the fake clock to ms, forwards or backwards.
func (c *Fake) Set(ms int64) { c.ms.Store(ms) }

// Advance moves the fake clock by d, which may be negative.
func (c *Fake) Advance(d time.Duration) { c.ms.Add(d.Milliseconds()) }

// TestEpoch is a fixed start time for fake clocks: 2026-10-09T09:00:00Z.
var TestEpoch = time.Date(2026, 10, 9, 9, 0, 0, 0, time.UTC).UnixMilli()
