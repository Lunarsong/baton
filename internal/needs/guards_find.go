package needs

import "baton/internal/guard"

// guardCheckFindGrouped is the find step's grouping (find-step plan,
// section 6; sub-lane 2b): merged rows group by agent and fixed_by rows by
// the fixer. guardcases.txt names its test.
var guardCheckFindGrouped = guard.Declare("check_find_grouped",
	"merged and fixed_by Check rows are listed one by one, not grouped by agent and by the fixer")
