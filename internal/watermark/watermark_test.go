package watermark

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

// The watermark holds no database state, so these tests run once, with no
// engine subtests.

// An advance wakes every waiter on the stream, and only that stream's.
func TestAdvanceWakesEveryWaiter(t *testing.T) {
	h := New()
	h.Advance(1, 5)
	const waiters = 20
	woke := make(chan time.Duration, waiters)
	other := make(chan error, 1)
	var started sync.WaitGroup
	for i := 0; i < waiters; i++ {
		started.Add(1)
		go func() {
			started.Done()
			t0 := time.Now()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := h.Wait(ctx, 1, 5, nil); err != nil {
				t.Errorf("waiter: %v", err)
			}
			woke <- time.Since(t0)
		}()
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()
		other <- h.Wait(ctx, 2, 0, nil)
	}()
	started.Wait()
	time.Sleep(100 * time.Millisecond)
	select {
	case d := <-woke:
		t.Fatalf("a waiter returned after %s, before any advance", d)
	default:
	}
	h.Advance(1, 4) // lower: no change, no wake-up
	time.Sleep(50 * time.Millisecond)
	if len(woke) != 0 {
		t.Fatal("an advance to a lower sequence woke a waiter")
	}
	h.Advance(1, 6)
	for i := 0; i < waiters; i++ {
		select {
		case <-woke:
		case <-time.After(2 * time.Second):
			t.Fatalf("%d of %d waiters woke within 2 s of the advance", i, waiters)
		}
	}
	if err := <-other; !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("a waiter on another stream returned %v, want its own time-out", err)
	}
	if got := h.Head(1); got != 6 {
		t.Fatalf("Head = %d, want 6", got)
	}
	if got := h.Head(3); got != 0 {
		t.Fatalf("an unknown stream's head is %d, want 0", got)
	}
}

// No lost wake-up (A9): a poller reads up to its cursor, a commit advances
// the watermark before the poller starts waiting, and Wait returns at once
// through its re-check under the mutex, not after the time-out.
func TestWaitCommitBetweenReadAndWait(t *testing.T) {
	h := New()
	h.Advance(1, 3)
	after := h.Head(1) // the poller's read found nothing after 3
	h.Advance(1, 4)    // a commit lands before it waits
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	t0 := time.Now()
	if err := h.Wait(ctx, 1, after, nil); err != nil {
		t.Fatalf("after %s: %v; the wake-up was lost", time.Since(t0), err)
	}
	if d := time.Since(t0); d > time.Second {
		t.Fatalf("Wait returned after %s; the commit before it was missed", d)
	}
}

// A long-poll's credential is rechecked before it sleeps, after every commit
// to the instance stream (where session ends and revocations commit), and at
// least every RecheckEvery; a failed recheck ends the wait with its error
// (A3: within 1 s).
func TestWaitRecheckEndsWait(t *testing.T) {
	ended := errors.New("session ended")
	t.Run("before_sleeping", func(t *testing.T) {
		h := New()
		err := h.Wait(context.Background(), 1, 0, func() error { return ended })
		if !errors.Is(err, ended) {
			t.Fatalf("Wait returned %v, want the recheck's error", err)
		}
	})
	t.Run("on_an_instance_commit", func(t *testing.T) {
		h := New()
		var mu sync.Mutex
		live := true
		recheck := func() error {
			mu.Lock()
			defer mu.Unlock()
			if !live {
				return ended
			}
			return nil
		}
		done := make(chan error, 1)
		go func() { done <- h.Wait(context.Background(), 1, 0, recheck) }()
		time.Sleep(100 * time.Millisecond)
		mu.Lock()
		live = false
		mu.Unlock()
		t0 := time.Now()
		h.Advance(InstanceStream, 1) // the session end commits
		select {
		case err := <-done:
			if !errors.Is(err, ended) {
				t.Fatalf("Wait returned %v", err)
			}
			if d := time.Since(t0); d > 200*time.Millisecond {
				t.Fatalf("the poll closed %s after the instance commit", d)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("the poll did not close after the instance commit")
		}
	})
	t.Run("on_the_tick", func(t *testing.T) {
		h := New()
		var mu sync.Mutex
		live := true
		recheck := func() error {
			mu.Lock()
			defer mu.Unlock()
			if !live {
				return ended
			}
			return nil
		}
		done := make(chan error, 1)
		go func() { done <- h.Wait(context.Background(), 1, 0, recheck) }()
		time.Sleep(100 * time.Millisecond)
		mu.Lock()
		live = false // ended without any commit this hub sees
		mu.Unlock()
		select {
		case err := <-done:
			if !errors.Is(err, ended) {
				t.Fatalf("Wait returned %v", err)
			}
		case <-time.After(RecheckEvery + 500*time.Millisecond):
			t.Fatalf("the poll did not close within %s", RecheckEvery+500*time.Millisecond)
		}
	})
	t.Run("caller_leaves", func(t *testing.T) {
		h := New()
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() { done <- h.Wait(ctx, 1, 0, func() error { return nil }) }()
		time.Sleep(50 * time.Millisecond)
		cancel()
		select {
		case err := <-done:
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("Wait returned %v, want the caller's cancellation", err)
			}
		case <-time.After(time.Second):
			t.Fatal("Wait outlived its caller")
		}
	})
}
