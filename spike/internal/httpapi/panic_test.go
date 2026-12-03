package httpapi_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"baton/spike/internal/core"
	"baton/spike/internal/httpapi"
	"baton/spike/internal/store"
	"baton/spike/internal/testenv"
)

// A handler that panics after its client cancelled is still counted as an
// internal error (the soak and the cancellation test fail on any), the write
// it was in rolls back, and the server goes on serving.
func TestPanicAfterCancelIsCounted(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		var armed atomic.Bool
		armed.Store(true)
		svc, err := core.Open(context.Background(), core.Config{Engine: eng, DSN: testenv.DSN(t, eng),
			Hooks: &core.Hooks{BeforeCommit: func(op string) {
				if op == "claim.take" && armed.CompareAndSwap(true, false) {
					time.Sleep(50 * time.Millisecond) // the client cancels meanwhile
					panic("injected fault")
				}
			}}})
		if err != nil {
			t.Fatal(err)
		}
		defer svc.Close()
		ctx := context.Background()
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		must(svc.CreateWorkspace(ctx, 1, "PA"))
		_, err = svc.AddPrincipal(ctx, "impl-1", "agent")
		must(err)
		must(svc.AddMember(ctx, 1, "impl-1", "implementer"))
		_, mt, err := svc.EnrolMachine(ctx, "impl-1", "box-a")
		must(err)
		s, err := svc.StartSession(ctx, mt, map[string]string{"PA": "implementer"})
		must(err)
		r, err := svc.CreateTicket(ctx, s.SessionToken, "PA", core.CreateTicketIn{Title: "t", IdempotencyKey: "PA:panic:1"})
		must(err)
		var tc core.TicketCreated
		must(r.Decode(&tc))

		srv := httptest.NewServer(httpapi.New(svc))
		c := &httpapi.Client{Base: srv.URL, HC: &http.Client{}}
		rctx, cancel := context.WithTimeout(ctx, 10*time.Millisecond)
		res := c.Do(rctx, "POST", "/v1/tickets/"+tc.Ticket.ID+"/claim", s.SessionToken, map[string]any{"ttl_s": 120})
		cancel()
		if !res.Cancelled {
			t.Fatalf("the client was not cancelled: %+v", res)
		}
		deadline := time.Now().Add(2 * time.Second)
		for {
			_, _, internal, _, _, errs := svc.Stats.Snapshot()
			if internal == 1 && strings.Contains(errs[0], "injected fault") {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("the panic was not counted: %d internal errors %v", internal, errs)
			}
			time.Sleep(10 * time.Millisecond)
		}
		res = c.Do(ctx, "POST", "/v1/tickets/"+tc.Ticket.ID+"/claim", s.SessionToken, map[string]any{"ttl_s": 120})
		if res.Status != 200 {
			t.Fatalf("after the panic: %d %s", res.Status, res.Raw)
		}
		srv.Close()
	})
}
