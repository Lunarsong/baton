package ticket

import "baton/internal/guard"

// Automatic assignment's guards in this package (BAT-225): assign auto on
// ticket.create and its record. guardcases.txt names each guard's test.
var (
	guardAssignRecheck = guard.Declare("assign_recheck",
		"ticket.create applies a prepared pick that is no longer eligible under the lock")
	guardAssignAlone = guard.Declare("assign_alone",
		"ticket.create takes assign auto together with named assignees")
	guardAssignHumanOnly = guard.Declare("assign_human_only",
		"an agent's assign auto sets assignees that human_only_fields keeps for people")
	guardAssignReady = guard.Declare("assign_ready",
		"assign auto with no state files the ticket in the default state, where its pick is not offered it")
	guardAssignReadyMove = guard.Declare("assign_ready_move",
		"assign auto files the ticket in its ready state through a move its creator may not make there")
	guardAssignClears = guard.Declare("assign_clears",
		"a change of assignees leaves the automatic record showing on the ticket")
	guardAssignRequest = guard.Declare("assign_request",
		"an assign auto the board is not sure of asks nobody to assign the ticket")
	guardAssignRequestCloses = guard.Declare("assign_request_closes",
		"assigning a ticket leaves its request to the assign.unsure_to role open")
	guardAssignRequestHumanOnly = guard.Declare("assign_request_human_only",
		"the request goes to a role only agents hold, though human_only_fields keeps assignees for people")
	guardAssignRequestSelf = guard.Declare("assign_request_self",
		"the creator who alone holds the assign.unsure_to role asks itself to assign its ticket")
	guardAssignRequestHumanOnlyPick = guard.Declare("assign_request_human_only_pick",
		"an agent's assign auto under human_only_fields asks nobody, though a person holds the assign.unsure_to role")
	guardAssignRequestAway = guard.Declare("assign_request_away",
		"an open assign_request leaves out that every holder of its role is an agent with no live session")
)
