package decision

import "baton/internal/guard"

// The readability step's decision guards (R466, R469; BAT-209).
// guardcases.txt names each one's test.
var (
	guardLeanUnchanged = guard.Declare("decision_lean_unchanged",
		"a decision.lean equal to the caller's current leaning records decision.leaned again and raises the version")
	guardListAbout = guard.Declare("decision_list_about",
		"decision.list's rows name no ticket, and the page lists no tickets and no arcs")
)
