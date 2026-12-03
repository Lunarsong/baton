package httpapi_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// A handler that panics after its client cancelled is still counted as an
// internal error (the tests and the soak fail on any), the write it was in
// rolls back, and the server goes on serving. A panic while the client is
// there is answered 500 internal (ported from the spike).
func TestPanicAfterCancelIsCounted(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		var armed atomic.Int32
		// started closes once the handler is in the write; the client
		// cancels then, and the handler panics once the client has left.
		started, left := make(chan struct{}), make(chan struct{})
		w := newWorld(t, engine, withHooks(&core.Hooks{BeforeCommit: func(op string) {
			if op != "ticket.create" {
				return
			}
			switch armed.Swap(0) {
			case 1:
				close(started)
				<-left
				panic("injected fault after the client left")
			case 2:
				panic("injected fault")
			}
		}}))
		w.allowInternal = true
		armed.Store(1)
		ctx, cancel := context.WithCancel(bg)
		got := make(chan resp, 1)
		go func() { got <- w.create("PA", req{bearer: sessImpl, ctx: ctx}, "Checkout flow", "PA:panic:1") }()
		select {
		case <-started:
		case <-time.After(30 * time.Second):
			t.Fatal("the handler never reached the write")
		}
		cancel()
		r := <-got
		close(left)
		if r.err == nil || !errors.Is(r.err, context.Canceled) {
			t.Fatalf("the client was not cancelled: %d %s %v", r.status, r.body, r.err)
		}
		deadline := time.Now().Add(5 * time.Second)
		for {
			n, _, msgs := w.core.Stats.Failures()
			if n == 1 && strings.Contains(msgs[0], "injected fault after the client left") {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("the panic was not counted: %d internal errors %v", n, msgs)
			}
			time.Sleep(10 * time.Millisecond)
		}
		if n := w.count("SELECT COUNT(*) FROM ticket"); n != 0 {
			t.Fatalf("the panicked write left %d tickets", n)
		}

		armed.Store(2)
		w.create("PA", req{bearer: sessImpl}, "Checkout flow", "PA:panic:2").want(t, 500, problem.CodeInternal)
		if n, _, _ := w.core.Stats.Failures(); n != 2 {
			t.Errorf("%d internal errors counted, want 2", n)
		}

		// The server goes on serving; the first key never committed.
		r = w.create("PA", req{bearer: sessImpl}, "Checkout flow", "PA:panic:1").want(t, 201, "")
		if key := ticketKey(t, r); key != "PA-1" {
			t.Errorf("after the panics the ticket is %s", key)
		}
		w.do(req{method: http.MethodGet, path: "/v1/tickets/PA-1", bearer: sessImpl}).want(t, 200, "")
	})
}
