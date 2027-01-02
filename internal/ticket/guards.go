package ticket

import "baton/internal/guard"

// The ticket package's guards (plan section 9). Each is switched off only in
// a guardtest build, where the named test must then fail; guardcases.txt
// lists the cases. The workflow evaluator's guards (the edge, required
// fields, the reason, waits and the pending ledger) are declared by
// internal/workflow, which this package calls.
var (
	guardFloorEdge = guard.Declare("floor_edge",
		"a human-only edge is not checked at stage 7, so a token makes the move")
	guardFloorField = guard.Declare("floor_field",
		"human-only attributes and fields (priority after creation, writable_by human) accept token writes")
	guardAllowedRoles = guard.Declare("allowed_roles",
		"an edge's allowed_roles is not checked, so any role makes the move")
	guardFieldsStayFilled = guard.Declare("fields_stay_filled",
		"ticket.update may empty a field the current state requires")
	guardLabelDeclared = guard.Declare("label_declared",
		"a ticket write may name a label the workspace config does not declare")
	guardLabelQuestion = guard.Declare("label_question",
		"the built-in label question is refused where the workspace config does not declare it")
	guardScanPin = guard.Declare("scan_pin",
		"a changed_since_seq scan does not pin as_of_seq, so a ticket changed during the scan repeats in it")
	guardSinceNear = guard.Declare("changed_since_near",
		"the first event since a time is looked for from the workspace's first event on")
	guardNotesByClaim = guard.Declare("claim_notes_by_claim",
		"on SQLite, a claim's notes are looked for among the workspace's every event")
	guardChangedSinceTime = guard.Declare("changed_since_time",
		"changed_since lists the tickets changed after its resolved sequence, so a ticket changed at the time given is left out")
	guardChangedSinceFuture = guard.Declare("changed_since_future",
		"a changed_since time after the server's is accepted, listing nothing, where it should be refused")
	guardBoardLeavesArcs = guard.Declare("board_leaves_arcs",
		"arcs appear on the board among the tickets")
	guardRefOwnWorkflow = guard.Declare("ref_reads_own_workflow",
		"a ticket reference judges an arc's state by the ticket workflow, so a dropped arc reads as open and takes a wait")
	guardChildrenOpen = guard.Declare("children_open",
		"an arc moves into Checking, or Done, while its children are open")
	guardArcApprovalUnclaimed = guard.Declare("arc_approval_unclaimed",
		"an arc's approval needs the approver's claim on the arc, so an agent at edit and approve is refused while the arc's planner holds it")
	guardAgentsShapeSwitch = guard.Declare("agents_shape_switch",
		"an agent at the arcs permission's edit level moves an arc from Idea to To shape where agents_may_shape is off")
	guardAgentsShapeLevel = guard.Declare("agents_shape_level",
		"where agents_may_shape is on, an agent below the arcs permission's edit level moves an arc from Idea to To shape")
	guardAgentsShapeMoveOnly = guard.Declare("agents_shape_move_only",
		"where agents_may_shape is on, an agent at edit makes any human-only move of an arc, not only Idea to To shape")
	guardArcsAgentApprove = guard.Declare("arcs_agent_approve",
		"an arc's approvals and human-only moves take anyone who may move it, whatever their arcs permission")
	guardApprovePlaceAtomic = guard.Declare("approve_place_atomic",
		"a plan's approval whose place the focus refuses still moves the arc, with the focus left as it was")
	guardReopenPlace = guard.Declare("reopen_place",
		"a reopened arc returns to Building wherever the focus had it, not at the top of Next")
	guardRowCreator = guard.Declare("row_creator",
		"a ticket.list row other than an arc's carries no created_by")
	guardCreatedByFilter = guard.Declare("created_by_filter",
		"ticket.list's created_by= is ignored, so it lists every ticket whoever filed it")
	guardStateKnown = guard.Declare("state_known",
		"ticket.list state= of a state the workspace does not have lists nothing, as if no ticket were in it")
	guardStatusCategory = guard.Declare("status_category",
		"ticket.list's status= is ignored, so open and done list tickets of every category")
	guardRestorePlace = guard.Declare("restore_place",
		"a project restored into Building lands nowhere, not in Next")
	guardRestoreTarget = guard.Declare("restore_target",
		"a coordinator's opened move out of Dropped may go to any state its edges allow, not only restore_to")
	guardClaimOpenedClosed = guard.Declare("claim_opened_closed",
		"a coordinator's opened move needs no claim out of any state, not only out of a done or closed one")
	guardArcFinisher = guard.Declare("arc_row_finisher",
		"a done or dropped arc's list row carries neither when it entered its state nor who moved it there")
	guardChildFinisher = guard.Declare("child_row_finisher",
		"a finished ticket's row under with=child says neither when it was finished nor by whom, so its project's page cannot tell")
	guardBoardHide = guard.Declare("board_hide",
		"done and closed tickets stay on the board however long ago they entered their state")
	guardRowFit = guard.Declare("row_fit",
		"list rows and board cards are sent whole, whatever their size")
	guardRefusalFit = guard.Declare("refusal_fit",
		"a ticket write's refusal is sent whole, whatever its size")
	guardAckFit = guard.Declare("ack_fit",
		"a transition's acknowledgement lists every pending guard, whatever its size")
	guardInitialRequired = guard.Declare("initial_required",
		"ticket.create skips the required fields of the workflow's initial state")
	guardFitKeepsViolations = guard.Declare("fit_keeps_violations",
		"a refusal over its budget drops violations before the fix_call's body, so it lists one missing field of many")
	guardFitNamesRest = guard.Declare("fit_names_rest",
		"a refusal that leaves violations out points to config.get for a move's missing fields, which lists what a state requires, not what the ticket misses")
	guardAssigneePointer = guard.Declare("assignee_pointer",
		"a ticket refusal that leaves out assignee violations names config.get for them, which lists no members")

	// Slice 2a (slice 2a plan, sections 2, 4, 5 and 7).
	guardEntriesBump = guard.Declare("entries_bump_ticket",
		"an entry's event leaves its ticket's updated_seq alone, so a changed_since_seq scan misses the ticket")
	guardSummaryStaysFilled = guard.Declare("summary_stays_filled",
		"summary.update may empty a summary field the ticket's state requires")
	guardTransitionSummary = guard.Declare("transition_summary",
		"a move's summary edit is not applied in the same command, so the move passes its summary guards and the summary stays as it was")
	guardSummaryBehind = guard.Declare("summary_behind",
		"a state change or a status, evidence or hand-off entry never marks the summary behind, and an edit never clears it")
	guardEntrySourceClosed = guard.Declare("entry_source_closed",
		"a move judged without an entry source passes the guards that read a ticket's entries, as if it had none")
	guardViewFit = guard.Declare("view_fit",
		"ticket.get?view=current is sent whole, whatever its size")
	guardSnapshotBudget = guard.Declare("snapshot_budget",
		"snapshot.get is sent whole, whatever its budget")
	guardSnapshotLatin = guard.Declare("snapshot_latin_cut",
		"at the floor the snapshot keeps a wait's condition and the work pointer at their size in any script, so slice 3's claims no longer fit beside the parts no cut reaches")
	guardItemsMineFirst = guard.Declare("items_mine_first",
		"the current-state view and the hand-off snapshot list a ticket's open items by position, the reader's not first")
	guardSnapshotHandoff = guard.Declare("snapshot_handoff",
		"the hand-off snapshot leaves out the last hand-off, so the next session cannot see where the work stopped or the move it names")
	guardSnapshotVersions = guard.Declare("snapshot_versions",
		"the hand-off snapshot leaves out the ticket's and the summary's versions, so a write made from it alone is refused")
	guardSnapshotOthers = guard.Declare("snapshot_others_items",
		"the holder's snapshot does not mark the open items someone else owns, so the holder may take them for its own (F5)")
	guardSnapshotSince = guard.Declare("snapshot_since",
		"snapshot.get ignores since_seq, so a resuming session is not told what changed on the ticket since its last snapshot (F6)")
	guardSummaryTagFields = guard.Declare("summary_tag_fields",
		"a state's required summary.status_confidence or summary.status_evidence never reads as filled, so no ticket enters the state, and summary.update may clear them there")
	guardFitWhoCan = guard.Declare("fit_who_can",
		"a refusal over its budget keeps every role and actor its who_can names, so a blocked refusal with many granted roles passes 1.5 KB")
	guardBlockedNamesWriters = guard.Declare("blocked_names_writers",
		"a blocked refusal's who_can names the open questions' addressees and askers even when they can no longer write, a viewer or a disabled person or agent")
	guardWIPConfirmFloor = guard.Declare("wip_confirm_floor",
		"confirm_wip is not checked at stage 7, so an agent's or a token's move asks to pass a column's WIP limit and is not told only a human may")
	guardWIPConfirmRecorded = guard.Declare("wip_confirm_recorded",
		"a human's move past a column's WIP limit leaves no record of the limit it passed")
	guardWhitespaceEdit = guard.Declare("whitespace_edit",
		"a summary edit that changes only white space or invisible characters records a revision and counts as a summary edit, so it satisfies requires_summary_edit")
	guardFromItemArc = guard.Declare("from_item_arc",
		"a ticket's fields.from_item may name a step of another arc than the nearest one above it, at creation and on ticket.update")
	guardFromItemOpen = guard.Declare("from_item_open",
		"a ticket may be made from a done or dropped step, which then counts a ticket open under it")
	guardFromItemArcClosed = guard.Declare("from_item_arc_closed",
		"a ticket may be made from, or moved onto, a step of a done or dropped arc")
	guardStepLease = guard.Declare("step_lease",
		"a write of fields.from_item alone keeps the ticket's lease, so the arc's holder may not move a ticket another agent holds between the arc's steps")
	guardStepOwner = guard.Declare("step_owner",
		"a step's owner, or a holder of its role, may not move a ticket another agent holds onto it without the arc's claim")
	guardMakeTicketsOnce = guard.Declare("make_tickets_once",
		"item.make_tickets makes a ticket from a step that already has one, so a second call makes them again")
)
