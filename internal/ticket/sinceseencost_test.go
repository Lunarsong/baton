package ticket_test

import (
	"context"
	"database/sql"
	"fmt"
	"testing"

	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// TestArcSinceSeenReadCost (R410): since_seen costs a person one
// primary-key read with no marker on the arc and two with one, however
// many of its children changed; an agent and a ticket that is no arc cost
// none.
func TestArcSinceSeenReadCost(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		ctx, ws := context.Background(), w.WS(apitest.PA)
		lead := &core.Actor{ID: w.ActorID(apitest.LeadHandle), Handle: apitest.LeadHandle, Kind: core.KindHuman}
		agent := &core.Actor{ID: "a_agent", Handle: "impl-1", Kind: core.KindAgent}
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		arc := w.arcIn("building", "Checkout")
		kid := w.child(arc, "Fix the total")
		reads := func(a *core.Actor, key string) int {
			t.Helper()
			cq := &countedQ{q: w.Store().R}
			if _, _, err := ticket.SinceSeen(ctx, w.Store().R, cq, ws, a, key); err != nil {
				t.Fatal(err)
			}
			return cq.n
		}
		if n := reads(lead, arc); n != 1 {
			t.Errorf("lead with no marker on %s: %d reads; want 1", arc, n)
		}
		seq := w.get(w.lead, arc, nil).ReadSeq
		w.lead.Call("read_marker.set", nil, body{"scope": "ticket", "workspace": apitest.PA, "ticket": arc, "seq": seq}).WantSuccess(t)
		w.create(dev, apitest.PA, body{"title": "Gift card order", "parent": arc})
		if n := reads(lead, arc); n != 2 {
			t.Errorf("lead with a marker on %s, 1 child changed: %d reads; want 2", arc, n)
		}
		for i := range 12 {
			w.create(dev, apitest.PA, body{"title": fmt.Sprintf("Step %d", i), "parent": arc})
		}
		if n := reads(lead, arc); n != 2 {
			t.Errorf("lead with a marker on %s, 13 children changed: %d reads; want 2", arc, n)
		}
		if n := reads(agent, arc); n != 0 {
			t.Errorf("an agent on %s: %d reads; want none", arc, n)
		}
		if n := reads(lead, kid); n != 0 {
			t.Errorf("lead on %s, no arc: %d reads; want none", kid, n)
		}
	})
}

// countedQ counts the statements made through it.
type countedQ struct {
	q store.Queryer
	n int
}

func (c *countedQ) ExecContext(ctx context.Context, s string, a ...any) (sql.Result, error) {
	c.n++
	return c.q.ExecContext(ctx, s, a...)
}

func (c *countedQ) QueryContext(ctx context.Context, s string, a ...any) (*sql.Rows, error) {
	c.n++
	return c.q.QueryContext(ctx, s, a...)
}

func (c *countedQ) QueryRowContext(ctx context.Context, s string, a ...any) *sql.Row {
	c.n++
	return c.q.QueryRowContext(ctx, s, a...)
}
