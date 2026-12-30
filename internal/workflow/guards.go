package workflow

import "baton/internal/guard"

// The evaluator's guards (plan section 9). Each is switched off only in a
// guardtest build, where the test guardcases.txt names must then fail.
//
// internal/ticket, which calls the evaluator, declares the guards it
// enforces itself at stage 7 and in ticket.update: floor_edge, floor_field,
// allowed_roles, fields_stay_filled and label_declared. A guard name may be
// declared once in a binary, so neither package declares the other's.
var (
	guardEdgeExists = guard.Declare("edge_exists",
		"a move along no workflow edge is evaluated as if an edge without guards allowed it")
	guardRequiredFields = guard.Declare("required_fields",
		"the target state's required ticket fields are not checked")
	guardRequiresReason = guard.Declare("requires_reason",
		"an edge's requires_reason is not checked, so a reopen needs no reason")
	guardNoOpenWaits = guard.Declare("no_open_waits",
		"open waits never stop a move, and no human confirmation is recorded")
	guardNoOpenWaitsKinds = guard.Declare("no_open_waits_kinds",
		"no_open_waits counts decision waits only, so a ticket, question, actor, role or external wait an edge names never stops a move")
	guardNoOpen = guard.Declare("no_open_items",
		"open items never stop a move")
	guardApprovalOwedForward = guard.Declare("approval_owed_forward",
		"who owes an approval wait reads only the human-only edges, so a workspace that opens Approve to agents has its wait owed by the roles of Reject alone")
	guardApprovalNoExit = guard.Declare("approval_no_exit",
		"a config may leave a state that awaits a human with no human-only edge out, so its approval waits are never approved")
	guardItemsUnverified = guard.Declare("items_unverified",
		"no_open.items \"unverified\" counts a done item without evidence, or assumed, as closed")
	guardAskedItems = guard.Declare("asked_items_close",
		"an approved ticket moves to done while what its approver asked for is open, and drops it, where the workflow's edge names no items")
	guardNoOpenFindings = guard.Declare("no_open_findings",
		"open findings of the severities an edge names never stop a move")
	guardNoOpenQuestions = guard.Declare("no_open_questions",
		"open questions never stop a move whose edge names them")
	guardSummaryRequired = guard.Declare("summary_required",
		"a state's required summary fields are not checked, so a ticket enters ready without a goal")
	guardRequiresSummaryEdit = guard.Declare("requires_summary_edit",
		"an agent leaves a state whose edge requires a summary edit without one")
	guardRequiresHandoff = guard.Declare("requires_handoff",
		"an agent leaves a state whose edge requires a hand-off without one")
	guardSettleItems = guard.Declare("settle_items",
		"an agent leaves a state whose edge settles items with its own open items untouched since its newest substantive change")
	guardConfigDefaults = guard.Declare("config_defaults",
		"a config that predates slice 2a reads without severities and grants, so an upgraded workspace never gets their defaults")
	guardAuthorityDefaults = guard.Declare("authority_defaults",
		"a config that predates slice 2b reads with no decision kinds, raise rules, answers_need_web or others_may_answer, so an upgraded workspace has no authority")
	guardGrantsDefaultOff = guard.Declare("grants_default_off",
		"a config that does not name provisioning_grants reads it as on, so admins may grant agents the right to provision in every workspace")
	guardColumnWIP = guard.Declare("column_wip",
		"a move into a column at its WIP limit is allowed")
	guardRequiresClaim = guard.Declare("requires_claim",
		"an agent moves along an edge that requires the claim, or into or out of an active state, without its session's live claim")
	guardReviewByOther = guard.Declare("review_by_other",
		"a move along an edge that requires review_by_other passes with no READY review by an actor (true) or a session (\"session\") that held no claim since the ticket's work began")
	guardValidateBounded = guard.Declare("validate_bounded",
		"Validate searches for a \"did you mean\" for every unknown name, which is quadratic in a large config")
	guardBlankRows = guard.Declare("blank_rows",
		"a table of empty or blank rows counts as filled for a required field")
	guardTargetRoles = guard.Declare("target_roles",
		"a move's targets do not name the edge's allowed_roles, so a mover is told a target needs nothing and then refused")
	guardAllowedRolesLimit = guard.Declare("allowed_roles_limit",
		"Validate accepts an edge naming any number of allowed_roles, so a role refusal has no bound")
	guardVisibleText = guard.Declare("visible_text",
		"a required text made only of invisible characters (U+200B, U+2060, U+FEFF) counts as filled, so a goal, a body or a hand-off shows nothing")
	guardRequiredOneOf = guard.Declare("required_one_of",
		"a state's required_one_of is not checked, so a ticket enters done naming neither its merge nor its result")
	guardOneOfValid = guard.Declare("required_one_of_valid",
		"Validate accepts any required_one_of: an empty set, an unknown field, a field in two sets, or more than 4 sets of 4")
	guardDiffOneOf = guard.Declare("diff_required_one_of",
		"the workflow diff leaves out a change to a state's required_one_of, so a save or a proposal changes the done rule unseen")
	guardOneOfWarning = guard.Declare("required_one_of_warning",
		"a change that tightens an occupied state's required_one_of warns of nothing, so its tickets show fields missing unannounced")
)
