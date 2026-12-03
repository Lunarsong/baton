package merge

import "baton/internal/guard"

// The merge package's guards (find-step plan, appendix B; sub-lane 2a).
// guardcases.txt names each guard's test.
var (
	guardDupWaitsRetarget = guard.Declare("dup_waits_retarget",
		"a merge satisfies the waits on the duplicate instead of retargeting them")
	guardDupPairWaits = guard.Declare("dup_pair_waits",
		"a merge retargets a wait between the two tickets onto the ticket it goes into, which then waits on itself")
	guardDupWaitsMove = guard.Declare("dup_waits_move",
		"a merge leaves the duplicate's own waits to be cancelled by the close, or moves past the other ticket's 20 open waits")
	guardDupQuestionsClose = guard.Declare("dup_questions_close",
		"a merge leaves the duplicate's open questions out of its note on the other ticket")
	guardDupItems = guard.Declare("dup_items",
		"a merge leaves the duplicate's open items to be dropped by the close")
	guardDupDecisionAbout = guard.Declare("dup_decision_about",
		"a merge leaves the decisions about the duplicate about it")
	guardDupCycle = guard.Declare("dup_cycle",
		"a merge re-parents a child or retargets a wait into a cycle")
	guardDupReopenGuard = guard.Declare("dup_reopen_guard",
		"a merge then an unmerge gets a ticket past the waits that held it")
	guardDupAgentQuestion = guard.Declare("dup_agent_question",
		"an agent merges a duplicate with an open question to a person")
	guardDupReopen = guard.Declare("dup_reopen",
		"the unmerge leaves the moved waits and items on the other ticket")
	guardMergeKind = guard.Declare("merge_kind",
		"an arc or a design document is merged, either way round")
	guardMergeSwitch = guard.Declare("merge_switch",
		"an agent merges where similar.agents_may_merge is off")
	guardDupStateMissing = guard.Declare("dup_state_missing",
		"a merge in a workflow with no duplicate state is refused with no prepared config.change")
	guardCheckMerged = guard.Declare("check_merged",
		"Check shows nothing of an agent's merge or unmerge to the person responsible for it")
	guardDupNoteStep = guard.Declare("dup_note_step",
		"the merge note leaves out the arc's step the duplicate was made from")
)
