package assign

import "baton/internal/guard"

// Automatic assignment's guards in this package (BAT-225): the read and
// the rule. guardcases.txt names each guard's test.
var (
	guardAssignScope = guard.Declare("assign_scope",
		"assignee.suggest reads tickets or members of another workspace")
	guardAssignNotLogged = guard.Declare("assign_not_logged",
		"assignee.suggest's body is stored or logged")
	guardAssignSelfFeed = guard.Declare("assign_self_feed",
		"an agent whose only tie to a ticket is an uncleared automatic pick counts as having worked on it")
	guardAssignEligible = guard.Declare("assign_eligible",
		"assignee.suggest picks an agent that may not start the type, is disabled, away or busy")
	guardAssignSure = guard.Declare("assign_sure",
		"a pick is sure with fewer than 2 similar tickets, under a weight of 1.0, or without a lead of 1.5 times the next agent's")
	guardAssignFit = guard.Declare("assign_fit",
		"assignee.suggest's reply or a ticket's auto_assigned is sent whole, whatever its size")
)
