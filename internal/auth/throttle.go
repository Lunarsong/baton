package auth

import (
	"sync"
	"time"

	"baton/internal/guard"
)

var (
	guardLoginThrottle = guard.Declare("login_throttle", "failed sign-ins and enrolments are never throttled")
	guardKnownAddress  = guard.Declare("login_known_address", "an account's back-off refuses a sign-in from an address that signed in to it before")
)

// Throttle is an exponential back-off per key (plan section 4): after Free
// failures each further failure doubles the wait, from Base up to Max.
// Login is throttled per account and per client address, and enrolment per
// client address. State is in memory, which is enough with one server per
// database (I22).
type Throttle struct {
	Free      int
	Base, Max time.Duration

	mu sync.Mutex
	m  map[string]*throttleEntry
}

type throttleEntry struct {
	failures int
	until    int64 // no attempt before this time (UTC ms)
	last     int64 // the last failure
}

// NewThrottle returns plan section 4's back-off: 5 free failures, then 1 s
// doubling to 15 minutes.
func NewThrottle() *Throttle {
	return &Throttle{Free: 5, Base: time.Second, Max: 15 * time.Minute, m: map[string]*throttleEntry{}}
}

// forgetAfter is how long after its last failure a key starts afresh.
const forgetAfter = time.Hour

// Wait returns how many milliseconds key must still wait at now, or 0.
func (t *Throttle) Wait(key string, now int64) int64 {
	if guardLoginThrottle.Off() {
		return 0
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	e, ok := t.m[key]
	if !ok || e.until <= now {
		return 0
	}
	return e.until - now
}

// Fail records a failure for key at now.
func (t *Throttle) Fail(key string, now int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.m) > 50000 {
		t.prune(now)
	}
	e, ok := t.m[key]
	if !ok || now-e.last > forgetAfter.Milliseconds() {
		e = &throttleEntry{}
		t.m[key] = e
	}
	e.failures++
	e.last = now
	if over := e.failures - t.Free; over > 0 {
		wait := t.Base
		for i := 1; i < over && wait < t.Max; i++ {
			wait *= 2
		}
		if wait > t.Max {
			wait = t.Max
		}
		e.until = now + wait.Milliseconds()
	}
}

// Reset forgets key's failures: a successful sign-in.
func (t *Throttle) Reset(key string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.m, key)
}

func (t *Throttle) prune(now int64) {
	for k, e := range t.m {
		if now-e.last > forgetAfter.Milliseconds() && e.until <= now {
			delete(t.m, k)
		}
	}
}

// KnownAddresses remembers, per account, the client addresses (as
// ThrottleKey gives them) that signed in to it successfully, so that the
// account's back-off, which anyone who knows the handle can start from
// anywhere, does not lock its owner out of their usual address. The
// per-address back-off still applies to those addresses. State is in
// memory, like the throttles'.
type KnownAddresses struct {
	mu sync.Mutex
	m  map[string][]string
}

// MaxKnownAddresses is how many addresses an account keeps, newest first.
const MaxKnownAddresses = 8

// NewKnownAddresses returns an empty list.
func NewKnownAddresses() *KnownAddresses { return &KnownAddresses{m: map[string][]string{}} }

// Add records a successful sign-in to account from addr.
func (k *KnownAddresses) Add(account, addr string) {
	if addr == "" {
		return
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if len(k.m) > 50000 {
		k.m = map[string][]string{}
	}
	list := []string{addr}
	for _, a := range k.m[account] {
		if a != addr && len(list) < MaxKnownAddresses {
			list = append(list, a)
		}
	}
	k.m[account] = list
}

// Known reports whether addr signed in to account before.
func (k *KnownAddresses) Known(account, addr string) bool {
	if addr == "" || guardKnownAddress.Off() {
		return false
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	for _, a := range k.m[account] {
		if a == addr {
			return true
		}
	}
	return false
}
