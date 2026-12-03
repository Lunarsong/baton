package core

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"sync/atomic"
	"time"

	"baton/spike/internal/canon"
)

// Clock is the wall clock the service reads after taking the lock.
type Clock interface{ NowMs() int64 }

// WallClock reads the system clock.
type WallClock struct{}

func (WallClock) NowMs() int64 { return time.Now().UnixMilli() }

// FakeClock is a settable clock for tests and the soak.
type FakeClock struct{ ms atomic.Int64 }

// NewFakeClock starts a fake clock at ms.
func NewFakeClock(ms int64) *FakeClock {
	c := &FakeClock{}
	c.ms.Store(ms)
	return c
}

func (c *FakeClock) NowMs() int64            { return c.ms.Load() }
func (c *FakeClock) Set(ms int64)            { c.ms.Store(ms) }
func (c *FakeClock) Advance(d time.Duration) { c.ms.Add(d.Milliseconds()) }

// SpikeEpoch is a fixed start time for fake clocks: 2026-10-09T09:00:00Z.
var SpikeEpoch = time.Date(2026, 10, 9, 9, 0, 0, 0, time.UTC).UnixMilli()

var idSeq atomic.Uint64

// newID returns a sortable, prefixed id: prefix, time in ms, a counter and
// random bits.
func newID(prefix string) string {
	var r [5]byte
	if _, err := rand.Read(r[:]); err != nil {
		panic(err)
	}
	return fmt.Sprintf("%s_%011x%06x%s", prefix, time.Now().UnixMilli(), idSeq.Add(1)&0xffffff, hex.EncodeToString(r[:]))
}

// newToken returns a bt_-prefixed secret and its hash.
func newToken() (token, hash string) {
	var r [32]byte
	if _, err := rand.Read(r[:]); err != nil {
		panic(err)
	}
	token = "bt_" + base64.RawURLEncoding.EncodeToString(r[:])
	return token, tokenHash(token)
}

func tokenHash(token string) string { return canon.SHA256([]byte(token)) }
