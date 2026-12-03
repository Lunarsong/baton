package ticket_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// TestNearestArc (arcs plan, ruling 8): a ticket's nearest arc is the
// first ticket of the arc type up its parent links, computed on read; an
// arc's own is the arc above it; a ticket under no arc has none; a key of
// no ticket is not found. ArcTree, read once, gives the same answers in
// memory (R232), and holds the arcs and the tickets with children. The arc
// type is set in the rows here, so a parent that is no arc sits between.
func TestNearestArc(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		top := w.create(w.lead, apitest.PA, nil)
		mid := w.create(w.lead, apitest.PA, body{"parent": top})
		leaf := w.create(w.lead, apitest.PA, body{"parent": mid})
		loose := w.create(w.lead, apitest.PA, nil)
		ctx, db := context.Background(), w.Store()
		var ws int64
		if err := db.R.QueryRowContext(ctx, "SELECT id FROM workspace WHERE key = ?", apitest.PA).Scan(&ws); err != nil {
			t.Fatal(err)
		}
		arc := func(key string) {
			t.Helper()
			_, n := splitKey(t, key)
			if _, err := db.W.ExecContext(ctx, "UPDATE ticket SET type = 'arc' WHERE workspace_id = ? AND number = ?", ws, n); err != nil {
				t.Fatal(err)
			}
		}
		want := func(step, key, nearest string) {
			t.Helper()
			got, err := ticket.NearestArc(ctx, db.R, ws, key)
			if err != nil || got != nearest {
				t.Errorf("%s: NearestArc(%s) = %q, %v; want %q", step, key, got, err, nearest)
			}
			// R232: the tree, read once, walks the same links in memory,
			// through a parent that is no arc too.
			tree, err := ticket.ReadArcTree(ctx, db.R, ws, "arc")
			if err != nil {
				t.Fatal(err)
			}
			var parent sql.NullString
			_, n := splitKey(t, key)
			if err := db.R.QueryRowContext(ctx, "SELECT parent_id FROM ticket WHERE workspace_id = ? AND number = ?", ws, n).Scan(&parent); err != nil {
				t.Fatal(err)
			}
			if got := tree.Above(parent.String); got != nearest {
				t.Errorf("%s: the tree's Above(%s's parent) = %q; want %q", step, key, got, nearest)
			}
			if got, ok := tree.Nearest(key); ok != (key == top || key == mid) || ok && got != nearest {
				t.Errorf("%s: the tree's Nearest(%s) = %q, %v; want %q, %v", step, key, got, ok, nearest, key == top || key == mid)
			}
		}
		want("no arc", leaf, "")
		arc(top)
		want("two up", leaf, top)
		want("one up", mid, top)
		want("an arc at the top", top, "")
		want("loose", loose, "")
		arc(mid)
		want("the nearest of two", leaf, mid)
		want("an arc in an arc", mid, top)
		var p *problem.Problem
		if _, err := ticket.NearestArc(ctx, db.R, ws, apitest.PA+"-999"); !errors.As(err, &p) || p.Code != problem.CodeNotFound {
			t.Errorf("unknown key: %v, want not_found", err)
		}
		if _, err := ticket.NearestArc(ctx, db.R, ws, "QA-1"); !errors.As(err, &p) || p.Code != problem.CodeNotFound {
			t.Errorf("another workspace's key: %v, want not_found", err)
		}
	})
}
