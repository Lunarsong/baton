package wait

import "baton/internal/guard"

// BAT-209 on an approval: a leaning equal to the person's current one is
// not recorded again. guardcases.txt names its test.
var guardApprovalLeanUnchanged = guard.Declare("approval_lean_unchanged",
	"an approval.lean equal to the caller's current leaning records approval.leaned again")
