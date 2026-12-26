package feed_test

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/feed"
	"baton/internal/store"
	"baton/internal/testenv"
)

// countingQ counts the statements run through it.
type countingQ struct {
	q store.Queryer
	n int
}

func (c *countingQ) ExecContext(ctx context.Context, s string, a ...any) (sql.Result, error) {
	c.n++
	return c.q.ExecContext(ctx, s, a...)
}

func (c *countingQ) QueryContext(ctx context.Context, s string, a ...any) (*sql.Rows, error) {
	c.n++
	return c.q.QueryContext(ctx, s, a...)
}

func (c *countingQ) QueryRowContext(ctx context.Context, s string, a ...any) *sql.Row {
	c.n++
	return c.q.QueryRowContext(ctx, s, a...)
}

// TestPlaceCost (BAT-285): checking the places a read names costs nothing
// for those at their workspace's head, for bare ones and for those past it,
// and one statement for all the marked ones behind it, however many. Both
// reads check by it: event.list's workspaces together, event.read's one.
func TestPlaceCost(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		keys := []string{"PA", "PB"}
		for _, ws := range keys {
			f.lead.create(ws, "Cart")
			f.lead.create(ws, "Checkout")
		}
		cost := func(after ...string) (int, []string) {
			t.Helper()
			q := &countingQ{q: f.st.R}
			cut, err := feed.StartList(ctx, q, &core.Actor{ID: f.lead.actorID, Kind: core.KindHuman, Cred: core.CredWebSession}, &api.EventListIn{After: strings.Join(after, ",")})
			f.must(err)
			return q.n, cut
		}
		at := func(back int64) (out []string) {
			for _, ws := range keys {
				out = append(out, f.place(ws, f.head(ws)-back))
			}
			return out
		}
		bare := make([]string, len(keys))
		past := make([]string, len(keys))
		for i, ws := range keys {
			bare[i], past[i] = fmt.Sprintf("%s:%d", ws, f.head(ws)-1), fmt.Sprintf("%s:%d-0badc0de", ws, f.head(ws)+5)
		}
		base, _ := cost(at(0)...)
		for _, tc := range []struct {
			name  string
			after []string
			more  int
			cut   int
		}{
			{"no place", nil, 0, 0}, {"bare, behind the head", bare, 0, 0}, {"past the head", past, 0, 2},
			{"one marked behind the head", append(at(1)[:1], at(0)[1:]...), 1, 0}, {"both marked behind the head", at(1), 1, 0},
		} {
			if n, cut := cost(tc.after...); n != base+tc.more || len(cut) != tc.cut {
				t.Errorf("%s: %d statements, restarted %v; want %d, %d of them", tc.name, n, cut, base+tc.more, tc.cut)
			}
		}
	})
}
