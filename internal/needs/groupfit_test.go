package needs

import (
	"fmt"
	"testing"

	"baton/internal/api"
	"baton/internal/core"
)

// TestGroupLineFit (R403): a Check group's line of 40 tickets, at the
// sizes a workspace has, fits its row's budget, keeping its words whole
// and its first tickets' keys, in order; needs.get's group lists the rest.
func TestGroupLineFit(t *testing.T) {
	var keys []string
	for i := range 40 {
		keys = append(keys, fmt.Sprintf("PA-%d", 1200+i))
	}
	r := api.CheckRow{ID: "e3.120345", At: 1791622800000, Source: api.CheckBehind, Workspace: "PA", Actor: "impl-1", Code: api.BehindHandoff,
		Count: 40, Group: "g3.handoff_unmoved.a_01JA6Z3E4M7Q8R2S5T6V7W8X9Y", Tickets: keys, StaleAt: 1791622800000,
		What: "impl-1 handed off 40 tickets that nobody picked up"}
	fitCheck(&r)
	if n := core.EncodedLen(&r); n > RowBudget || r.What != "impl-1 handed off 40 tickets that nobody picked up" || len(r.Tickets) < 5 ||
		r.Tickets[0] != "PA-1200" || r.Tickets[len(r.Tickets)-1] != keys[len(r.Tickets)-1] {
		t.Fatalf("a line of 40 tickets: %d bytes, what %q, %d keys %v", n, r.What, len(r.Tickets), r.Tickets)
	}
	t.Logf("a line of 40 tickets: %d bytes, %d keys kept", core.EncodedLen(&r), len(r.Tickets))
}
