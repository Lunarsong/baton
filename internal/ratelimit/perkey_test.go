package ratelimit_test

import (
	"fmt"
	"testing"
	"time"

	"baton/internal/ratelimit"
)

// TestPerKeyBounded: each key has its own allowance, refilled evenly; a
// refusal names the wait and counts nothing; the keys held never pass the
// bound, a full set dropping the refilled keys first; a limit of zero
// limits nothing.
func TestPerKeyBounded(t *testing.T) {
	p := ratelimit.NewPerKey(2, time.Hour, 3)
	const now = 1_000_000
	for i, want := range []int64{0, 0, 30 * 60_000, 30 * 60_000} {
		if got := p.Take("a", now); got != want {
			t.Fatalf("take %d: wait %d, want %d", i+1, got, want)
		}
	}
	if got := p.Take("b", now); got != 0 {
		t.Fatalf("another key: wait %d", got)
	}
	if got := p.Take("a", now+30*60_000); got != 0 {
		t.Fatalf("half an hour on: wait %d", got)
	}
	for i := range 10 {
		p.Take(fmt.Sprint("k", i), now+31*60_000)
		if n := p.Len(); n > 3 {
			t.Fatalf("%d keys held, past the bound of 3", n)
		}
	}
	// An hour on, every key has refilled: a full set drops them all for a new one.
	p.Take("z", now+3*time.Hour.Milliseconds())
	if n := p.Len(); n != 1 {
		t.Fatalf("%d keys held after a full refill, want 1", n)
	}
	off := ratelimit.NewPerKey(0, time.Hour, 3)
	for range 100 {
		if got := off.Take("a", now); got != 0 {
			t.Fatalf("a limit of zero: wait %d", got)
		}
	}
}
