package ticket_test

import (
	"net/url"
	"slices"
	"strings"
	"testing"

	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestListByArc (arcs plan, section 2): ticket.list's arc lists the
// tickets whose nearest arc it is: the arc's children, a child's own
// children through a ticket that is no arc, and an arc inside it, whose
// own tickets list under that arc alone; parent lists the children only.
// Paged two at a time, the cursor keeps the filter. A key that is no arc,
// of no ticket or of another workspace lists nothing, as parent does for
// a key it cannot read; with type, the arc's tickets of that type.
func TestListByArc(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc := w.arcIn("building", "Checkout")
		task := w.child(arc, "Totals")
		under := w.child(task, "Discount rounding")
		inner := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Gift cards", "parent": arc})
		innerTask := w.child(inner, "Balance check")
		late := w.child(arc, "Receipts")
		w.create(w.lead, apitest.PA, body{"title": "Loose work"})
		other := w.arcIn("building", "Search")
		w.child(other, "Index")

		want := func(what string, q url.Values, keys ...string) {
			t.Helper()
			got, total := w.list(w.lead, apitest.PA, q)
			if !slices.Equal(got, keys) || total != len(keys) {
				t.Errorf("%s: %v (total %d); want %v", what, got, total, keys)
			}
		}
		want("arc", url.Values{"arc": {arc}}, task, under, inner, late)
		want("arc, two a page", url.Values{"arc": {arc}, "limit": {"2"}}, task, under, inner, late)
		want("the arc inside it", url.Values{"arc": {inner}}, innerTask)
		want("parent", url.Values{"parent": {arc}}, task, inner, late)
		want("arc with type", url.Values{"arc": {arc}, "type": {"arc"}}, inner)
		want("a ticket that is no arc", url.Values{"arc": {task}})
		want("no ticket", url.Values{"arc": {apitest.PA + "-9999"}})
		want("another workspace's key", url.Values{"arc": {apitest.PB + strings.TrimPrefix(arc, apitest.PA)}})
	})
}
