package entry

import "baton/internal/guard"

// Automatic assignment's guards in this package (BAT-225): a question's
// assign auto. guardcases.txt names each guard's test.
var (
	guardAssignAddressee = guard.Declare("assign_addressee",
		"a question takes assign auto together with an addressee")
	guardAssignWait = guard.Declare("assign_wait",
		"a blocking question with assign auto and no fit is left unaddressed, so its wait is refused")
	guardAssignBeforeChoices = guard.Declare("assign_before_choices",
		"an agent's assign auto question is resolved after the choices check, so a person it reaches is offered choices")
)
