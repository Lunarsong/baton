package ticket_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// TestKeyNamesItsWorkspace (R246): a key names its own workspace. In PA,
// which holds PA-1, the key PB-1 is not found, as an unknown key is, and
// never reads PA-1: through loadByKey, which the ticket operations share,
// and ticket.ReadRef, which items, links, waits, entries and files read a
// ticket's key through. A move or a read sent with PB-1, which PB does not
// hold, leaves PA-1 as it was.
func TestKeyNamesItsWorkspace(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		pa := w.create(w.lead, apitest.PA, nil)
		if pa != "PA-1" {
			t.Fatalf("the first ticket of PA is %s", pa)
		}
		ctx, q, ws := context.Background(), w.Store().R, w.WS(apitest.PA)
		notFound := func(err error) bool {
			var p *problem.Problem
			return errors.As(err, &p) && p.Code == problem.CodeNotFound
		}
		if id, err := ticket.LoadByKey(ctx, q, ws, "PB-1"); !notFound(err) {
			t.Errorf("PB-1 read in PA: %q, %v; want not_found", id, err)
		}
		if ref, err := ticket.ReadRef(ctx, q, ws, "PB-1"); !notFound(err) {
			t.Errorf("PB-1's ref in PA: %+v, %v; want not_found", ref, err)
		}
		if id, err := ticket.LoadByKey(ctx, q, ws, "PA-1"); err != nil || id == "" {
			t.Errorf("PA-1 in PA: %q, %v", id, err)
		}

		w.lead.Call("ticket.get", apitest.P{"key": "PB-1"}, nil).WantProblem(t, http.StatusNotFound, problem.CodeNotFound)
		w.lead.Call("ticket.transition", apitest.P{"key": "PB-1"}, body{"idempotency_key": "PB:prefix", "expected_version": 1, "to": "ready"}).
			WantProblem(t, http.StatusNotFound, problem.CodeNotFound)
		if got := w.get(w.lead, pa, nil).Ticket; got.State != "backlog" || got.Version != 1 {
			t.Errorf("PA-1 after PB-1's move: %s at version %d", got.State, got.Version)
		}
	})
}
