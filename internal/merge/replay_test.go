package merge_test

import (
	"context"
	"net/http"
	"testing"

	"baton/internal/item"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/wait"
)

// TestMergeMarkReplayed: the wait and item replays rebuild a merge's marks
// (R443): a wait's holder mark, moved_from and moved_seq, from wait.moved,
// its target mark, retargeted_from and retargeted_seq, from
// wait.retargeted, and an item's one mark from item.moved, so a row whose
// mark its events do not give is reported. Keep: red before each replay
// compared each mark's columns.
func TestMergeMarkReplayed(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		of, dup, third, x := w.ticket(w.lead), w.ticket(w.lead), w.ticket(w.lead), w.ticket(w.lead)
		own := w.waitOn(dup, third)
		on := w.waitOn(x, dup)
		it := w.addItem(dup, "Totals round per line")
		w.merge(w.lead, dup, of).WantStatus(t, http.StatusOK)
		ctx := context.Background()
		for _, r := range []struct {
			table, id, column string
			replay            func(context.Context, store.Queryer) error
		}{{"wait", own, "moved_seq", wait.Replay}, {"wait", on, "retargeted_seq", wait.Replay}, {"item", it, "moved_seq", item.Replay}} {
			if err := r.replay(ctx, w.Store().R); err != nil {
				t.Fatalf("the %s replay after the merge: %v", r.table, err)
			}
			for _, by := range []string{" + 1", " - 1"} {
				if _, err := w.Store().W.ExecContext(ctx, "UPDATE "+r.table+" SET "+r.column+" = "+r.column+by+" WHERE id = ?", r.id); err != nil {
					t.Fatal(err)
				}
				if err := r.replay(ctx, w.Store().R); by == " + 1" && err == nil {
					t.Errorf("the %s replay passes %s with a %s its events do not give", r.table, r.id, r.column)
				}
			}
		}
	})
}
