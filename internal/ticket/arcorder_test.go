package ticket_test

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// readyRows is c's ready_for=me in PA as listed, read in pages of limit
// rows (0 for the default), following each page's cursor.
func (w *world) readyRows(c *apitest.Client, limit int) []api.TicketRow {
	w.t.Helper()
	var rows []api.TicketRow
	q := url.Values{"ready_for": {"me"}}
	if limit > 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
	for range 100 {
		var out api.TicketListOut
		c.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, q, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
		rows = append(rows, out.Tickets...)
		if out.NextCursor == "" {
			return rows
		}
		q.Set("cursor", out.NextCursor)
	}
	w.t.Fatal("ready_for=me pages without end")
	return nil
}

// whyOf is each row's key and why, in the list's order, of the keys in
// want; the rest are left out.
func whyOf(rows []api.TicketRow, want ...string) []string {
	var out []string
	for _, r := range rows {
		if slices.Contains(want, r.Key) {
			out = append(out, r.Key+": "+r.Why)
		}
	}
	return out
}

// TestReadyInFocusOrder (arcs plan, section 2's ticket.list row; R206's
// CMA-G4): once a focus is set, ready_for=me lists each group in focus
// order, Now's rows by rank with loose work first in its slot, then Next's
// planner work, then Later's, and each row's why names its place. Pages
// of one row follow the same order, across places and groups; the
// digest's ready part reads it in the same order. Before a focus is set,
// the list is in key order and no why names a place.
func TestReadyInFocusOrder(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		first, second := w.arcIn("building", "Checkout"), w.arcIn("building", "Search")
		ready := func(key string) string { w.setState(key, "ready"); return key }
		// Filed in key order against focus order.
		underSecond := ready(w.child(second, "Index the titles"))
		loose := ready(w.create(w.lead, apitest.PA, body{"title": "Loose work"}))
		underFirst := ready(w.child(first, "Fix the total"))
		active := w.child(second, "Rank the results")
		w.setState(active, "in-progress")
		shapeLater := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Exports"})
		w.move(w.lead, shapeLater, "to-shape", nil)
		shapeNext := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Refunds"})
		w.move(w.lead, shapeNext, "to-shape", nil)
		impl := w.Agent("impl-1", "box-k", "implementer", apitest.WithScopes("read", "write"))
		work := []string{underSecond, loose, underFirst}
		before := whyOf(w.readyRows(impl, 0), work...)
		if len(before) != 3 || !strings.HasPrefix(before[0], underSecond+": ") || !strings.HasPrefix(before[2], underFirst+": ") ||
			strings.Contains(strings.Join(before, "|"), "; Now") {
			t.Errorf("before a focus, ready_for=me %q; want key order and no place", before)
		}

		w.changeFocus(body{"now": []body{{"arc": first}, {"arc": second}}, "next": []body{{"arc": shapeNext}}, "loose_at": 1})
		want := []string{underFirst + ": ready, unassigned, role implementer; Now #1, " + first,
			loose + ": ready, unassigned, role implementer; Now #2, loose work",
			underSecond + ": ready, unassigned, role implementer; Now #2, " + second}
		for _, limit := range []int{0, 1} {
			if got := whyOf(w.readyRows(impl, limit), work...); !slices.Equal(got, want) {
				t.Errorf("an agent's ready_for=me in pages of %d:\n%q\nwant\n%q", limit, got, want)
			}
		}
		var d api.Digest
		impl.Call("digest.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
		var digest []string
		for _, r := range d.ReadyForMe.Rows {
			if slices.Contains(work, r.Ticket) {
				digest = append(digest, r.Ticket+": "+r.Why)
			}
		}
		if !slices.Equal(digest, want) {
			t.Errorf("the digest's ready part %q; want %q", digest, want)
		}

		// Work in hand leads, in focus order too, across pages of one.
		w.update(w.lead, active, body{"assignees": []any{"impl-1"}}).WantStatus(t, http.StatusOK)
		rows := w.readyRows(impl, 1)
		if len(rows) == 0 || rows[0].Key != active || !strings.HasSuffix(rows[0].Why, "; Now #2, "+second) {
			t.Errorf("with %s active and assigned, ready_for=me starts %q; want it first, at Now #2", active, whyOf(rows, active))
		}

		plan := w.Agent("plan-1", "box-p", "coordinator", apitest.WithScopes("read", "write", "arcs_propose"))
		wantPlan := []string{shapeNext + ": ready, unassigned, role coordinator; Next #1, " + shapeNext,
			shapeLater + ": ready, unassigned, role coordinator; Later, " + shapeLater}
		if got := whyOf(w.readyRows(plan, 1), shapeLater, shapeNext); !slices.Equal(got, wantPlan) {
			t.Errorf("a planner's ready_for=me:\n%q\nwant Next's arc, then the arc no focus lists:\n%q", got, wantPlan)
		}

		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		if got := whyOf(w.readyRows(dev, 0), work...); len(got) != 3 || !strings.HasSuffix(got[0], "; Now #1, "+first) ||
			!strings.HasSuffix(got[2], "; Now #2, "+second) {
			t.Errorf("a person's ready_for=me %q; want focus order, each row with its place", got)
		}
	})
}

// validateMoves is focus.validate's leaving_ready and joining_ready for
// b, -1 for one omitted.
func (w *world) validateMoves(b body) (leaving, joining int) {
	w.t.Helper()
	var v api.FocusValidateOut
	w.lead.Call("focus.validate", apitest.P{"ws": apitest.PA}, b).WantStatus(w.t, http.StatusOK).JSON(w.t, &v)
	leaving, joining = -1, -1
	if v.Effects.LeavingReady != nil {
		leaving = *v.Effects.LeavingReady
	}
	if v.Effects.JoiningReady != nil {
		joining = *v.Effects.JoiningReady
	}
	return leaving, joining
}

// TestValidateReadyMoves (arcs plan, section 2's focus.validate row):
// focus.validate counts the unheld work that would leave and join agents'
// ready lists, as ReadyFilter judges it. Before any focus, nothing is held
// back, so only leaving counts; swapping Now and Next moves one ticket
// each way, the held ticket staying in its holder's list; a change with
// problems counts neither.
func TestValidateReadyMoves(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		first, second := w.arcIn("building", "Checkout"), w.arcIn("building", "Search")
		ready := func(key string) string { w.setState(key, "ready"); return key }
		ready(w.child(first, "Fix the total"))
		held := ready(w.child(first, "Round the tax"))
		ready(w.child(second, "Index the titles"))
		ready(w.create(w.lead, apitest.PA, body{"title": "Loose work"}))
		swap := body{"now": []body{{"arc": second}}, "next": []body{{"arc": first}}}
		set := body{"now": []body{{"arc": first}}, "next": []body{{"arc": second}}}
		if l, j := w.validateMoves(set); l != 1 || j != 0 {
			t.Errorf("before any focus: leaving %d, joining %d; want 1 (Next's) and 0", l, j)
		}
		w.changeFocus(set)
		impl := w.Agent("impl-1", "box-k", "implementer", apitest.WithScopes("read", "write"))
		impl.Call("claim.take", apitest.P{"key": held}, body{}).WantSuccess(t)
		if l, j := w.validateMoves(swap); l != 1 || j != 1 {
			t.Errorf("swapping Now and Next: leaving %d, joining %d; want 1 each, the held ticket left out", l, j)
		}
		if l, j := w.validateMoves(body{"now": []body{{"arc": first}, {"arc": first}}}); l != -1 || j != -1 {
			t.Errorf("a change with problems: leaving %d, joining %d; want both omitted", l, j)
		}
	})
}
