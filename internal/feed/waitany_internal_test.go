package feed

import (
	"context"
	"errors"
	"runtime"
	"testing"
	"time"

	"baton/internal/watermark"
)

// TestWaitAnyIdentityAfterRecheck: a revocation committed on the instance
// stream just after waitAny's recheck wakes it at once, not at the next
// tick. One processor keeps the identity goroutine from running until the
// loop waits, after the commit, which is where a head read inside the
// goroutine missed it.
func TestWaitAnyIdentityAfterRecheck(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	hub := watermark.New()
	seen := errors.New("the revocation is seen")
	rechecks := 0
	recheck := func() error {
		rechecks++
		if rechecks == 1 {
			// The recheck read the credential live; the revocation commits
			// just after it.
			hub.Advance(watermark.InstanceStream, hub.Head(watermark.InstanceStream)+1)
			return nil
		}
		return seen
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	start := time.Now()
	if err := waitAny(ctx, hub, nil, recheck, time.Minute); !errors.Is(err, seen) {
		t.Fatalf("waitAny returned %v after %s; want the second recheck's error at once", err, time.Since(start).Round(time.Millisecond))
	}
}
