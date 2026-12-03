package ticket_test

import (
	"context"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

// pausedColumn files two arcs, one paused and one in Now, a ticket under
// the paused arc walked to in-progress before the pause, and a loose
// ticket in ready; with wip above 0, in-progress's WIP limit is wip.
func (w *world) pausedColumn(wip int) (paused, under, loose string) {
	w.t.Helper()
	if wip > 0 {
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
			cfg.Columns = map[string]workflow.Column{"in-progress": {WIP: wip}}
		})
	}
	paused, inNow := w.arcIn("building", "Search"), w.arcIn("building", "Checkout")
	under = w.child(paused, "Index the titles")
	w.walk(w.lead, under, "in-progress")
	w.changeFocus(body{"now": []body{{"arc": inNow}}, "paused": []body{{"arc": paused}}})
	loose = w.create(w.lead, apitest.PA, nil)
	w.move(w.lead, loose, "ready", nil)
	return paused, under, loose
}

// column is board.get's column for state, read as lead.
func (w *world) column(state string) api.BoardColumn {
	w.t.Helper()
	var b api.BoardGetOut
	w.lead.Call("board.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &b)
	for _, c := range b.Columns {
		if c.State == state {
			return c
		}
	}
	w.t.Fatalf("board.get has no column %s", state)
	return api.BoardColumn{}
}

// TestPausedOutOfColumnCount (arcs plan, sections 0 and 4; BAT-D22; guard
// paused_out_of_wip): a ticket under a paused arc leaves its column's
// count. With in-progress at a WIP limit of 1 held by paused work, a
// loose ticket moves in; the board counts it alone, with one paused, and
// marks the paused card with its arc; a third ticket is then refused, the
// refusal's tickets naming the loose ticket alone, as its count does (R245).
func TestPausedOutOfColumnCount(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		paused, under, loose := w.pausedColumn(1)
		w.move(w.lead, loose, "in-progress", nil)
		col := w.column("in-progress")
		if col.Count != 1 || col.Paused != 1 || len(col.Cards) != 2 {
			t.Errorf("in-progress: count %d, paused %d, %d cards; want 1, 1 and 2", col.Count, col.Paused, len(col.Cards))
		}
		for _, k := range col.Cards {
			arc, held := "", false
			if k.Key == under {
				arc, held = paused, true
			}
			if k.Arc != arc || k.Paused != held {
				t.Errorf("%s's card: arc %q, paused %v; want %q, %v", k.Key, k.Arc, k.Paused, arc, held)
			}
		}
		third := w.create(w.lead, apitest.PA, nil)
		w.move(w.lead, third, "ready", nil)
		r := w.try(w.lead, third, "in-progress", nil)
		r.WantProblem(t, http.StatusConflict, problem.CodeWIPLimitReached)
		var got struct {
			Tickets []string `json:"tickets"`
		}
		r.JSON(t, &got)
		if !slices.Equal(got.Tickets, []string{loose}) {
			t.Errorf("the refusal's tickets %v; want [%s], the paused %s left out as the count leaves it: %s", got.Tickets, loose, under, r.Body)
		}
	})
}

// TestWIPRefusalTicketsBounded (R245): a full column of 13, a paused
// ticket first among them by number, refuses the next move naming the
// first ten unpaused tickets, read with a limit that reaches past the
// paused one, and counting the other 3 under omitted.tickets, within the
// refusal's budget.
func TestWIPRefusalTicketsBounded(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		_, under, loose := w.pausedColumn(13)
		w.move(w.lead, loose, "in-progress", nil)
		keys := []string{loose}
		for len(keys) < 13 {
			k := w.create(w.lead, apitest.PA, nil)
			w.move(w.lead, k, "ready", nil)
			w.move(w.lead, k, "in-progress", nil)
			keys = append(keys, k)
		}
		next := w.create(w.lead, apitest.PA, nil)
		w.move(w.lead, next, "ready", nil)
		r := w.try(w.lead, next, "in-progress", nil)
		wantRefusalFits(t, "a full column", r, http.StatusConflict, problem.CodeWIPLimitReached)
		var got struct {
			Tickets []string       `json:"tickets"`
			Omitted map[string]int `json:"omitted"`
		}
		r.JSON(t, &got)
		if !slices.Equal(got.Tickets, keys[:10]) || got.Omitted["tickets"] != 3 {
			t.Errorf("the refusal's tickets %v, omitted %v; want %v, the paused %s left out, and tickets 3", got.Tickets, got.Omitted, keys[:10], under)
		}
	})
}

// TestUnheldLeavesOutPaused (arcs plan, section 0; R258): ticket.Unheld,
// which Check's stale rows read (R226), leaves out a ticket under a paused
// arc, in progress with no claim, and the paused arc itself, while it
// lists a loose ticket in progress with no claim beside them.
func TestUnheldLeavesOutPaused(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		paused, under, loose := w.pausedColumn(0)
		w.move(w.lead, loose, "in-progress", nil)
		var cfg api.ConfigGetOut
		w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		unheld, err := ticket.Unheld(context.Background(), w.Store().R, w.WS(apitest.PA), &cfg.Config, w.Clock.NowMs())
		if err != nil {
			t.Fatal(err)
		}
		listed := map[string]bool{}
		for _, key := range []string{paused, under, loose} {
			_, n := splitKey(t, key)
			var id string
			if err := w.Store().R.QueryRowContext(context.Background(), "SELECT id FROM ticket WHERE workspace_id = ? AND number = ?",
				w.WS(apitest.PA), n).Scan(&id); err != nil {
				t.Fatal(err)
			}
			_, listed[key] = unheld[id]
		}
		if want := map[string]bool{paused: false, under: false, loose: true}; !maps.Equal(listed, want) {
			t.Errorf("ticket.Unheld lists %v; want only the loose %s, neither %s under the pause nor the paused %s", listed, loose, under, paused)
		}
	})
}

// TestPausedNotFlagged (arcs plan, section 0; R184's ruling 21; guard
// paused_not_flagged): a paused arc raises no alarms. A ticket under a
// paused arc, in progress with no claim, and the paused arc itself, whose
// own work pauses with it, are not unheld on the board or in
// ticket.list's flag=, while a loose ticket beside them is.
func TestPausedNotFlagged(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		paused, under, loose := w.pausedColumn(0)
		w.move(w.lead, loose, "in-progress", nil)
		keys, _ := w.list(w.lead, apitest.PA, url.Values{"flag": {"unheld"}})
		if !slices.Contains(keys, loose) || slices.Contains(keys, under) || slices.Contains(keys, paused) {
			t.Errorf("flag=unheld: %v; want %s and neither %s nor %s", keys, loose, under, paused)
		}
		cards := w.column("in-progress").Cards
		if len(cards) != 2 {
			t.Fatalf("in-progress holds %d cards; want 2", len(cards))
		}
		for _, k := range cards {
			var want []string
			if k.Key == loose {
				want = []string{"unheld"}
			}
			if !slices.Equal(k.ClaimFlags, want) {
				t.Errorf("%s's card flags %v; want %v", k.Key, k.ClaimFlags, want)
			}
		}
	})
}
