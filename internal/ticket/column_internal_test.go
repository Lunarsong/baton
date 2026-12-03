package ticket

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"

	"baton/internal/problem"
)

// TestColumnTicketsFit (R245): a wip_limit_reached refusal past
// RefusalBudget loses tickets from its list's end, keeping one, each
// counted under omitted.tickets beside the column's rest it counted
// already; and merged with an items_unsettled refusal, both counts stay.
func TestColumnTicketsFit(t *testing.T) {
	keys := make([]string, maxColumnKeys)
	for i := range keys {
		keys[i] = strings.Repeat("K", 10) + "-" + strconv.Itoa(9999990+i)
	}
	wip := func() *problem.Problem {
		return problem.New(problem.CodeWIPLimitReached, "Moving it would pass the column's limit.", "Move a ticket out first.").
			With("tickets", keys).With("omitted", map[string]int{"tickets": 5})
	}
	t.Run("budget", func(t *testing.T) {
		p := wip()
		p.Detail = strings.Repeat("d", RefusalBudget-refusalSize(p)+3*len(keys[0]))
		got := fitRefusal(p, nil, nil)
		list, _ := got.Extra["tickets"].([]string)
		omitted, _ := got.Extra["omitted"].(map[string]int)
		if n := refusalSize(got); n > RefusalBudget {
			t.Errorf("the refusal is %d bytes; the budget is %d", n, RefusalBudget)
		}
		if len(list) == 0 || len(list) == len(keys) || !slices.Equal(list, keys[:len(list)]) || omitted["tickets"] != 5+len(keys)-len(list) {
			t.Errorf("tickets %d of %d, omitted %v; want the first few kept, the rest counted beside the 5", len(list), len(keys), omitted)
		}
	})
	t.Run("merged", func(t *testing.T) {
		items := problem.New(problem.CodeItemsUnsettled, "Two items are unsettled.", "Settle them.").
			With("items", []string{"i1"}).With("omitted", map[string]int{"items": 2})
		got := merge([]*problem.Problem{items, wip()})
		want := map[string]int{"items": 2, "tickets": 5}
		if omitted, _ := got.Extra["omitted"].(map[string]int); !maps.Equal(omitted, want) {
			t.Errorf("merged omitted %v; want %v", got.Extra["omitted"], want)
		}
	})
}
