package ticket

import "testing"

// TestStepsRowOrder (R408 part 3): a steps_without_tickets row's id sorts
// by its count as Check compares ids, as strings, so a line acknowledged at
// 9 steps with no ticket comes back at 10.
func TestStepsRowOrder(t *testing.T) {
	a, sp := ticketless{number: 2, at: 1}, &space{ID: 1, Key: "PA"}
	if lo, hi := a.row(sp, "", "", ArcPlanner, 9, false).ID, a.row(sp, "", "", ArcPlanner, 10, false).ID; lo >= hi {
		t.Fatalf("a rise from 9 to 10 steps sorts %q at or after %q, so the acknowledged line stays hidden", lo, hi)
	}
}
