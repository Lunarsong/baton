package similar_test

import (
	"context"
	"database/sql"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/similar"
	"baton/internal/store"
	"baton/internal/testenv"
)

// twoWorlds are two databases in one process, each with its workspace PA
// under one id.
func twoWorlds(t *testing.T, engine store.Engine) (*world, *world) {
	t.Helper()
	x, y := newWorld(t, engine), newWorld(t, engine)
	if x.w.WS(apitest.PA) != y.w.WS(apitest.PA) {
		t.Fatalf("the worlds' PA ids differ (%d, %d); the test needs one id in two databases", x.w.WS(apitest.PA), y.w.WS(apitest.PA))
	}
	return x, y
}

// snapshot is a read transaction on st whose snapshot is taken now.
func snapshot(t *testing.T, st *store.Store) store.Queryer {
	t.Helper()
	var opts *sql.TxOptions
	if st.Engine == store.Postgres {
		opts = &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true}
	}
	tx, err := st.R.BeginTx(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tx.Rollback() })
	var n int64
	if err := tx.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM event").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return tx
}

// retitle changes a ticket's title through ticket.update.
func (x *world) retitle(key, title string) {
	x.t.Helper()
	var g api.TicketGetOut
	x.lead.Call("ticket.get", apitest.P{"key": key}, nil).WantSuccess(x.t).JSON(x.t, &g)
	x.lead.Call("ticket.update", apitest.P{"key": key}, map[string]any{"expected_version": g.Ticket.Version, "title": title}).WantSuccess(x.t)
}

// TestRankExactAtAsOf (R433): a ranking is exact at its as_of_seq. Another
// ranking at a newer head catches the shared postings up between this
// one's catch-up and its scoring; this one still scores its snapshot's.
func TestRankExactAtAsOf(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		k := x.file(apitest.PA, filing{Title: "Receipt PDF misses the footer", Type: "bug", Goal: "The footer prints."})
		x.index()
		ctx, st, ws := context.Background(), x.w.Store(), x.w.WS(apitest.PA)
		old := snapshot(t, st)
		x.retitle(k, "Gift card balance negative after refund")
		x.index()
		in := api.SimilarQuery{Text: "Gift card balance negative after refund"}
		moved := false
		defer similar.SetAfterIndex(func() {
			if !moved {
				moved = true
				if _, _, err := similar.Rank(ctx, st.R, ws, in); err != nil {
					t.Error(err)
				}
			}
		})()
		rows, asOf, err := similar.Rank(ctx, old, ws, in)
		if err != nil {
			t.Fatal(err)
		}
		now, _, err := similar.Rank(ctx, st.R, ws, in)
		if err != nil {
			t.Fatal(err)
		}
		if !moved || len(rows) != 0 || keys(now) != k {
			t.Errorf("at as_of_seq %d, with the postings moved on (%v), the ranking lists %+v; want none, %s's title being another then (now it lists %q)",
				asOf, moved, rows, k, keys(now))
		}
	})
}

// TestRescoreOwnFigures (R433): Rescore finds the held postings by the
// cache's key, so another database's workspace of the same id, used last,
// never lends the re-score its figures.
func TestRescoreOwnFigures(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x, y := twoWorlds(t, engine)
		for i := 0; i < 5; i++ {
			x.file(apitest.PA, filing{Title: "Gift card refund rounding wrong", Type: "bug", Goal: "Refunds round half up."})
		}
		y.file(apitest.PA, filing{Title: "Receipt PDF misses the footer", Type: "bug", Goal: "The footer prints."})
		x.index()
		y.index()
		ctx, st, ws := context.Background(), y.w.Store(), y.w.WS(apitest.PA)
		in := api.SimilarQuery{Text: "Gift card refund rounding"}
		rows, asOf, err := similar.Rank(ctx, st.R, ws, in)
		if err != nil {
			t.Fatal(err)
		}
		n := y.file(apitest.PA, filing{Title: "Gift card refund", Type: "bug", Goal: "The card is credited."})
		if err := similar.Index(&core.Cmd{Ctx: ctx, Q: st.W, WS: ws}, y.ticketID(n)); err != nil {
			t.Fatal(err)
		}
		score := func() int {
			got, err := similar.Rescore(&core.Cmd{Ctx: ctx, Q: st.R, WS: ws}, in, rows, asOf)
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range got {
				if r.Key == n {
					return r.Score
				}
			}
			return 0
		}
		own := score()
		if _, _, err := similar.Rank(ctx, x.w.Store().R, x.w.WS(apitest.PA), in); err != nil {
			t.Fatal(err)
		}
		if other := score(); own == 0 || other != own {
			t.Errorf("Rescore scores %s %d with its own postings held, %d once the other database's were used last; want one score", n, own, other)
		}
	})
}

// TestRebuildDropsPostings (R433): Rebuild writes profiles at the head the
// held postings are already at, so no catch-up reads them; it drops the
// postings of each workspace it rebuilds, and the next ranking reads them.
func TestRebuildDropsPostings(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		k := x.file(apitest.PA, filing{Title: "Receipt PDF misses the footer", Type: "bug", Goal: "The footer prints."})
		x.index()
		q := map[string]any{"text": "Gift card balance negative after refund"}
		if out := x.similar(apitest.PA, q); len(out.Rows) != 0 {
			t.Fatalf("before: %+v", out.Rows)
		}
		ctx, st, ws := context.Background(), x.w.Store(), x.w.WS(apitest.PA)
		// A source changed with no event, as a repair leaves it.
		if _, err := st.W.ExecContext(ctx, "UPDATE ticket SET title = ? WHERE workspace_id = ? AND id = ?",
			"Gift card balance negative after refund", ws, x.ticketID(k)); err != nil {
			t.Fatal(err)
		}
		x.index()
		if similar.Held(st, ws) {
			t.Errorf("PA's postings are held after Rebuild")
		}
		if out := x.similar(apitest.PA, q); keys(out.Rows) != k {
			t.Errorf("after Rebuild, ticket.similar lists %q; want %s by its rebuilt title", keys(out.Rows), k)
		}
		if err := similar.Consistent(ctx, st.R, true); err != nil {
			t.Error(err)
		}
	})
}

// TestRestoredPostingsDropped (R433): postings held for a database that is
// then restored (the same first event, so the same key, and another chain
// after it) are dropped by the first ranking whose head reaches their
// mark, which ranks with postings of its own database.
func TestRestoredPostingsDropped(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x, y := twoWorlds(t, engine)
		for _, ti := range []string{"Gift card balance negative after refund", "Gift card refund rounding", "Receipt PDF misses the footer"} {
			x.file(apitest.PA, filing{Title: ti, Type: "bug", Goal: "Customers see the right amounts."})
		}
		var ky []string
		for _, ti := range []string{"Gift card expiry ignored", "Webhook retries flood the queue", "Shipping quote missing for islands", "Invoice PDF misses the logo"} {
			ky = append(ky, y.file(apitest.PA, filing{Title: ti, Type: "bug", Goal: "Customers see the right documents."}))
		}
		x.index()
		y.index()
		q := map[string]any{"text": "gift card balance refund"}
		x.similar(apitest.PA, q)
		ws := x.w.WS(apitest.PA)
		moved := similar.MoveHeld(x.w.Store(), y.w.Store(), ws)
		if moved == nil {
			t.Fatal("the first database's postings are not held")
		}
		out := y.similar(apitest.PA, q)
		if keys(out.Rows) != ky[0] {
			t.Errorf("the restored database lists %q; want %s alone", keys(out.Rows), ky[0])
		}
		if similar.HeldIs(y.w.Store(), ws, moved) {
			t.Errorf("the postings held before the restore are still held")
		}
		if err := similar.Consistent(context.Background(), y.w.Store().R, true); err != nil {
			t.Error(err)
		}
	})
}
