package link

import "baton/internal/guard"

// The find step's guards in this package (find-step plan, appendix B;
// sub-lane 2b). guardcases.txt names each guard's test.
var (
	guardCycleFixedBy = guard.Declare("cycle_fixed_by",
		"a fixed-by link that closes a cycle of fixed-by, duplicates and supersedes is stored")
	guardFixedByReason = guard.Declare("fixed_by_reason",
		"an agent's fixed-by link is stored with no reason")
)
