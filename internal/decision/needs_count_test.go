package decision_test

import (
	"context"
	"database/sql"
	"strings"
	"sync/atomic"
	"testing"

	"baton/internal/api"
	"baton/internal/decision"
	"baton/internal/store"
	"baton/internal/testenv"
)

// rowReads is a store.Queryer that counts the statements that read
// decision rows.
type rowReads struct {
	q store.Queryer
	n atomic.Int64
}

func (c *rowReads) count(query string) {
	if strings.Contains(query, "decision d") {
		c.n.Add(1)
	}
}

func (c *rowReads) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	c.count(query)
	return c.q.ExecContext(ctx, query, args...)
}

func (c *rowReads) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	c.count(query)
	return c.q.QueryContext(ctx, query, args...)
}

func (c *rowReads) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	c.count(query)
	return c.q.QueryRowContext(ctx, query, args...)
}

// TestCheckReadsDecisionsOnce: the Check source reads the decisions its
// events name in one statement, not one per decision (R212 item 3), and
// gives the rows it gave before.
func TestCheckReadsDecisionsOnce(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		const n = 6
		for range n {
			// lead's agent answers lead's question: an agent_answer row for lead.
			key := w.raise(w.lead, w.request("technical", "impl-1", nil, nil)).Decision.Key
			w.answered(w.impl, key, body{"kind": "option", "option": "A"})
		}
		ctx := context.Background()
		lead := w.ActorID("lead")
		ws := []int64{w.WS("PA")}
		plain, err := decision.Check(ctx, w.Store().R, lead, ws, api.CheckCursor{})
		if err != nil {
			t.Fatal(err)
		}
		c := &rowReads{q: w.Store().R}
		counted, err := decision.Check(ctx, c, lead, ws, api.CheckCursor{})
		if err != nil {
			t.Fatal(err)
		}
		if got := c.n.Load(); got != 1 {
			t.Errorf("decision.Check read decision rows in %d statements over %d answered decisions, want 1", got, n)
		}
		if len(plain) == 0 || jsonOf(t, counted) != jsonOf(t, plain) {
			t.Errorf("Check's rows: %s, then %s; want the same rows, at least one", jsonOf(t, plain), jsonOf(t, counted))
		}
	})
}

// stmtReads is a store.Queryer that counts the statements holding each of
// its marks.
type stmtReads struct {
	q     store.Queryer
	marks []string
	n     map[string]int
}

func (c *stmtReads) count(query string) {
	for _, m := range c.marks {
		if strings.Contains(query, m) {
			c.n[m]++
		}
	}
}

func (c *stmtReads) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	c.count(query)
	return c.q.ExecContext(ctx, query, args...)
}

func (c *stmtReads) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	c.count(query)
	return c.q.QueryContext(ctx, query, args...)
}

func (c *stmtReads) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	c.count(query)
	return c.q.QueryRowContext(ctx, query, args...)
}

// TestAskedOfReadsBatched: needs.get's You asked reads its rows' raiser
// and their open waits in one statement each, not one per row, and reads no
// decision's looks again (R225, the coordinator's ruling on part 4). Its
// rows are those decision.Owed's per-row reads give: no waits, some, and
// more than the five a row names.
func TestAskedOfReadsBatched(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		const n = 6
		for i := range n {
			var blocks []string
			for range i % 3 * 3 {
				blocks = append(blocks, w.ticket())
			}
			w.raise(w.lead, w.request("technical", "impl-1", blocks, nil))
		}
		w.raise(w.impl, w.request("technical", "lead", []string{w.ticket()}, nil)) // not lead's to ask
		ctx := context.Background()
		p := api.Party{Kind: "actor", Actor: w.ActorID("lead"), Handle: "lead", Human: true, Workspaces: []int64{w.WS("PA")}}
		plain, err := decision.Owed(ctx, w.Store().R, p, api.OwedDirTo, api.OwedCursor{}, 0)
		if err != nil {
			t.Fatal(err)
		}
		c := &stmtReads{q: w.Store().R, marks: []string{"FROM actor", "FROM wait w", "SELECT looks"}, n: map[string]int{}}
		asked, err := decision.AskedOf(ctx, c, p)
		if err != nil {
			t.Fatal(err)
		}
		if c.n["FROM actor"] > 1 || c.n["FROM wait w"] != 1 || c.n["SELECT looks"] != 0 {
			t.Errorf("You asked read %v over %d rows in one workspace; want at most one actor read, one wait read and no looks read", c.n, n)
		}
		if len(asked) != n || jsonOf(t, asked) != jsonOf(t, plain) {
			t.Errorf("You asked: %s; want Owed's %d rows, %s", jsonOf(t, asked), n, jsonOf(t, plain))
		}
	})
}
