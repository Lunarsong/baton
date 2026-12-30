package ticket

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/workflow"
)

// askedOnce counts the statements made of it and answers none.
type askedOnce struct {
	store.Queryer
	n int
}

func (q *askedOnce) QueryContext(context.Context, string, ...any) (*sql.Rows, error) {
	q.n++
	return nil, errors.New("not answered")
}

// TestToDoStatements (BAT-187): a board counts what is still to do on all
// its approved tickets in one statement, and in none when it draws none; a
// ticket in a state that waits for no approval, and a move without asks,
// read nothing for it. A nil store panics when it is read.
func TestToDoStatements(t *testing.T) {
	basic := workflow.Basic()
	cfg := &basic
	ctx := context.Background()
	in := func(states ...string) []*row {
		var out []*row
		for i, s := range states {
			out = append(out, &row{ID: string(rune('a' + i)), Type: "task", State: s})
		}
		return out
	}
	others := append(in("backlog", "in-progress", "in-review", "awaiting-approval", "done"), &row{ID: "p", Type: cfg.ArcType(), State: "approved"})
	if got, err := toDoOf(ctx, nil, 1, cfg, others); err != nil || len(got) != 0 {
		t.Errorf("with no approved ticket drawn: %v, %v; want none", got, err)
	}
	q := &askedOnce{}
	if _, err := toDoOf(ctx, q, 1, cfg, in("approved", "in-review", "approved", "approved")); err == nil || q.n != 1 {
		t.Errorf("three approved tickets take %d statements (%v); want 1", q.n, err)
	}
	sp := &space{Config: *cfg}
	for _, s := range []string{"in-progress", "in-review", "approved", "done"} {
		if who, err := toDoOwnerOf(ctx, nil, 1, sp, &row{ID: "a", Type: "task", State: s}, &core.Actor{Handle: "lead"}); who != "" || err != nil {
			t.Errorf("%s: to_do_owner %q, %v; want none", s, who, err)
		}
	}
	if plan, err := loadAsks(nil, nil, &api.TicketTransitionBody{}); plan != nil || err != nil {
		t.Errorf("a move without asks: %v, %v; want nothing judged", plan, err)
	}
}
