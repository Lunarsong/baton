package ticket

import (
	"encoding/json"
	"strings"
	"testing"

	"baton/internal/api"
)

// TestRowArcFits (BAT-186): a list row's arc, step and item at their
// widest stay within RowBudget beside every other member at its write
// limit. The item goes first, whole, and the title gives way to the arc
// and the step, which are never cut: a row without them says the ticket
// has none. The item of a dropped step, which has no place, stays at a
// long title's cost, and goes only from a row at every write limit.
// Twenty rows as a board writes them stay within PageBudget, each longer
// by its arc, step and item alone; with a longer title each keeps the title
// whole and leaves the item out.
func TestRowArcFits(t *testing.T) {
	x := func(n int) string { return strings.Repeat("x", n) }
	h40, arc, item := x(40), "ABCDEFGHIJ-"+strings.Repeat("9", 18), "i_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"
	widest := func(step int) api.TicketRow {
		return api.TicketRow{Key: "ABCDEFGHIJ-999999", Title: x(200), Type: h40, State: h40, Priority: h40, Labels: []string{h40, h40, h40},
			Assignees: []string{h40, h40}, Version: 999999, UpdatedSeq: 999999999, Wait: "external", OwedByMe: "unblock",
			Holder: api.RowHolderOther, Lease: api.RowLeaseNotRenewing, Arc: arc, Step: step, Item: item}
	}
	for _, step := range []int{50, 0} {
		r := widest(step)
		fitRow(&r)
		n := encodedLen(&r)
		t.Logf("at the write limits, step %d: %d bytes, %d title characters, item %q", step, n, len(r.Title), r.Item)
		if n > RowBudget || r.Arc != arc || r.Step != step || r.Item != "" || !r.Truncated || len(r.Title) < minTitle {
			t.Errorf("a row at the write limits, step %d: %d bytes, arc %q, step %d, item %q, truncated %v, title %q; want at most %d, the arc and the step whole, and at least %d title characters",
				step, n, r.Arc, r.Step, r.Item, r.Truncated, r.Title, RowBudget, minTitle)
		}
	}
	// A ready row, its why at its longest, gives way the same.
	ready := widest(50)
	ready.Wait, ready.Holder = "", ""
	ready.Why = whyHandoffRole + whyRole(h40) + "; Next #50, " + arc
	fitRow(&ready)
	if n := encodedLen(&ready); n > ReadyRowBudget || ready.Arc != arc || ready.Step != 50 || ready.Item != "" || len(ready.Title) < minTitle ||
		len(ready.Why) > WhyBytes || !strings.HasSuffix(ready.Why, arc) {
		t.Errorf("a ready row at the write limits: %d bytes, %+v; want at most %d, the arc, the step and why's place whole, and at least %d title characters", n, ready, ReadyRowBudget, minTitle)
	}
	for _, step := range []int{3, 0} {
		r := api.TicketRow{Key: "PA-186", Title: x(200), Type: "bug", State: "in-progress", Priority: "high", Labels: []string{"checkout", "gift-cards"},
			Assignees: []string{"impl-1"}, Version: 12, UpdatedSeq: 41180, Arc: "PA-20", Step: step, Item: item}
		fitRow(&r)
		if n := encodedLen(&r); n > RowBudget || r.Arc != "PA-20" || r.Step != step || (r.Item == "") != (step > 0) || len(r.Title) < minTitle || !r.Truncated {
			t.Errorf("a long title's row, step %d: %d bytes, %+v; want at most %d, and the item only where no step says its place", step, n, r, RowBudget)
		}
	}
	const title = "Checkout flow: wrong total when a discount code and a gift card are combined"
	page := func(title string, place bool) (rows, size int) {
		out := api.TicketListOut{Total: 200, AsOfSeq: 41207, NextCursor: x(120)}
		for range DefaultLimit {
			r := api.TicketRow{Key: "PA-186", Title: title, Type: "bug", State: "in-progress",
				Priority: "high", Labels: []string{"checkout"}, Assignees: []string{"impl-1"}, Version: 12, UpdatedSeq: 41180, Holder: api.RowHolderOther,
				CreatedBy: &api.Actor{Handle: "plan-1", Kind: "agent"}, Category: "active", UpdatedAt: 1791715443733}
			if place {
				r.Arc, r.Step, r.Item = "PA-20", 3, item
			}
			fitRow(&r)
			if long := place && len(title) > 60; r.Title != title || r.Truncated != long || (place && (r.Item == "") != long) {
				t.Fatalf("a row as a board writes it, %d title characters: %+v; want the title whole, and the item cut from the longer alone", len(title), r)
			}
			out.Tickets = append(out.Tickets, r)
		}
		return len(out.Tickets), encodedLen(&out)
	}
	rows, before := page(title[:60], false)
	_, after := page(title[:60], true)
	_, longBefore := page(title, false)
	_, long := page(title, true)
	t.Logf("with titles of %d characters: %d bytes without, %d with arc and step, the item cut", len(title), longBefore, long)
	if long > PageBudget {
		t.Errorf("a page of %d rows with titles of %d characters is %d bytes; want at most %d", rows, len(title), long, PageBudget)
	}
	t.Logf("a page of %d rows: %d bytes without arc, step and item, %d with; at most %d", rows, before, after, PageBudget)
	if each := len(`,"arc":"PA-20","step":3,"item":""`) + len(item); after-before != rows*each || after > PageBudget {
		t.Errorf("a page of %d rows grows from %d to %d bytes; want %d a row, and at most %d", rows, before, after, each, PageBudget)
	}
}

// TestRowItemGoesClean (BAT-186): a row whose item goes is cut as one that
// never had it: nothing the trial with the item cut stays cut, and the
// title keeps every character that fits. The item of a dropped step stays
// where the rest fits beside it, a short title's row among them.
func TestRowItemGoesClean(t *testing.T) {
	x := func(n int) string { return strings.Repeat("x", n) }
	h40, item := x(40), "i_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"
	row := func(title, step int) api.TicketRow {
		return api.TicketRow{Key: "PA-186", Title: x(title), Type: "bug", State: "in-progress", Priority: "high", Labels: []string{"checkout", "gift-cards"},
			Assignees: []string{"impl-1"}, Version: 12, UpdatedSeq: 41180, Arc: "PA-20", Step: step, Item: item, Holder: api.RowHolderOther,
			CreatedBy: &api.Actor{Handle: h40, Kind: "agent"}, StateEnteredBy: &api.Actor{Handle: h40, Kind: "human"}}
	}
	gone := 0
	for _, step := range []int{0, 3} {
		for title := range 200 {
			r, bare := row(title, step), row(title, step)
			fitRow(&r)
			if r.Item != "" {
				continue
			}
			gone++
			bare.Item, bare.Truncated = "", true
			fitRow(&bare)
			if a, b := mustJSON(t, r), mustJSON(t, bare); a != b {
				t.Fatalf("step %d, a title of %d characters: with its item cut\n%s\nand with none from the start\n%s", step, title, a, b)
			}
		}
	}
	if gone == 0 {
		t.Error("no row lost its item")
	}

	short := api.TicketRow{Key: "PA-186", Title: "Fix the login", Type: h40, State: h40, Priority: h40, Labels: []string{h40, h40, h40}, Assignees: []string{h40, h40},
		Version: 12, UpdatedSeq: 41180, Arc: "PA-20", Item: item}
	fitRow(&short)
	if short.Item != item || short.Title != "Fix the login" || encodedLen(&short) > RowBudget {
		t.Errorf("a short title's row, its step dropped: %d bytes, %+v; want its item and its title kept", encodedLen(&short), short)
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
