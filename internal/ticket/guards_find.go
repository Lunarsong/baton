package ticket

import "baton/internal/guard"

// The find step's guards in this package (find-step plan, appendix B):
// the find check, which runs on ticket.create, and the signals' lint on
// ticket.create and ticket.update (sub-lane 1c); the move into duplicate
// (2a); and the fixed_by Check row (2b). guardcases.txt names each
// guard's test.
var (
	guardDupRequireReview = guard.Declare("dup_require_review",
		"an agent's ticket.create files while a strong candidate the refusal listed goes unanswered")
	guardDupNamesStrong = guard.Declare("dup_names_strong",
		"a key the refusal did not list passes the find check in place of a listed strong candidate")
	guardDupRefusalPassable = guard.Declare("dup_refusal_passable",
		"one resend naming the refusal's five listed keys is refused again, or resend_with offers duplicate_of with no open candidate")
	guardDupRefusalOneCut = guard.Declare("dup_refusal_one_cut",
		"a refusal listing one candidate is sent over the envelope, its whys and title whole")
	guardDupRefusalRecorded = guard.Declare("dup_refusal_recorded",
		"a possible_duplicate refusal records no agent_check row after the rollback")
	guardDupLockRescore = guard.Declare("dup_lock_rescore",
		"stage 10 does not re-score the profiles written since as_of_seq, so two filings of one failure a second apart both pass")
	guardDupTiers = guard.Declare("dup_tiers",
		"a possible candidate refuses, or a strong one only warns")
	guardDupWarnRecorded = guard.Declare("dup_warn_recorded",
		"a possible_duplicate warning records no agent_check row")
	guardDupOwnRule = guard.Declare("dup_own_rule",
		"the find check goes through agent_checks, so agent_checks: refuse turns its warnings into refusals")
	guardSignalsLint = guard.Declare("signals_lint",
		"a signature holding a local path is refused with its rule's fix, not one naming --error-file")
	guardDupAddReport = guard.Declare("dup_add_report",
		"duplicate_of files a ticket as well as adding the report to the named one")
	guardAddReportOpenOnly = guard.Declare("add_report_open_only",
		"duplicate_of adds a report to a done or closed ticket")
	guardDupHumans = guard.Declare("dup_humans",
		"a person's ticket.create is refused by the find check")
	guardDupExemptParent = guard.Declare("dup_exempt_parent",
		"the named parent and its children refuse as strong candidates")
	guardUseMarkDuplicate = guard.Declare("use_mark_duplicate",
		"ticket.transition moves a ticket into duplicate without ticket.mark_duplicate's merge")
	guardCheckFixedBy = guard.Declare("check_fixed_by",
		"a fixer reaching done raises no fixed_by Check row for the tickets linked fixed-by it")
)
