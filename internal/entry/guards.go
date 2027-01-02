package entry

import "baton/internal/guard"

// The entry package's guards (slice 2a plan, section 7). Each is switched
// off only in a guardtest build, where the test guardcases.txt names must
// then fail.
var (
	guardReservedDecision = guard.Declare("reserved_decision",
		"an entry of type decision is appended, and a decision entry is corrected or moved, by any caller")
	guardCollapseWhy = guard.Declare("collapse_why",
		"a superseded entry stays current in entry.list, with no why naming its superseder")
	guardCorrectionTarget = guard.Declare("correction_target",
		"a correction's target is not checked: it may name another ticket's entry, another workspace's, or none")
	guardCorrectionKeepsOpen = guard.Declare("correction_keeps_open",
		"a correction of an open finding or question closes it, dodging no_open")
	guardEvidenceKey = guard.Declare("evidence_key",
		"same-key evidence does not supersede the older, so two are current")
	guardStatusSupersede = guard.Declare("status_supersede",
		"a newer status entry does not supersede the previous current status")
	guardHandoffSupersede = guard.Declare("handoff_supersede",
		"a newer hand-off does not supersede the previous current hand-off")
	guardAgedCollapse = guard.Declare("aged_collapse",
		"a note or correction older than the last hand-off or 14 days stays current")
	guardPickupPersonAnswers = guard.Declare("pickup_person_answers",
		"a question to an agent sent on to its person, because the agent did not pick it up, is neither in the person's Answer list nor closed by their answer")
	guardQuestionClose = guard.Declare("question_close",
		"any answer closes a question, whoever sends it")
	guardQuestionWait = guard.Declare("question_wait",
		"a question's answer leaves its question waits open, and its withdrawal or supersession leaves them too")
	guardQuestionCloseWithTicket = guard.Declare("question_close_with_ticket",
		"a ticket moved to done or closed keeps its open questions open, still on the Dashboard, and a reopen opens none")
	guardCorrectionKeepsHandoff = guard.Declare("correction_keeps_handoff",
		"a correction of the current hand-off supersedes it, so the ticket has no hand-off: requires_handoff fails again and the view loses the hand-off line")
	guardAddresseeWrites = guard.Declare("addressee_writes",
		"a question may be addressed to a member who cannot answer it, a viewer or a disabled actor, and a blocked refusal names them as able to")
	guardResolveNewer = guard.Declare("resolve_newer",
		"a finding is resolved by naming itself, an older entry or a withdrawn one as what resolved it")
	guardSupersedeSameType = guard.Declare("supersede_same_type",
		"an open finding or question is superseded by any newer entry, even a withdrawn note, closing it without a reason")
	guardAskerSelfAnswer = guard.Declare("asker_self_answer",
		"a question's asker accepts their own reply as its answer, recording it answered where it was withdrawn")
	guardAnsweredByAsked = guard.Declare("answered_by_asked",
		"only a question's asker marks it answered, not the one asked")
	guardAnsweredAnyEntry = guard.Declare("answered_any_entry",
		"only an answer entry to the question marks it answered, not a note or another entry written since")
	guardAnsweredReopen = guard.Declare("answered_reopen",
		"anyone takes an answered question back to open, at any time, not only its asker or, within 10 minutes, whoever marked it answered")
	guardClosedBeforeAuthor = guard.Declare("closed_before_author",
		"a move of an entry already closed is refused not_author for a non-author, naming the author as able, who would be refused transition_not_allowed")
	guardReplyAfterClose = guard.Declare("reply_after_close",
		"an answer to a question already answered tries to close it again, and fails as a server error instead of being recorded as a reply")
	guardEntryAuthority = guard.Declare("entry_authority",
		"anyone may withdraw, supersede or decline another's entry, or accept an answer to another's question")
	guardResolveLink = guard.Declare("resolve_link",
		"a finding is resolved without naming what resolved it")
	guardDeclineReason = guard.Declare("decline_reason",
		"a finding is declined without a reason")
	guardEntryFilters = guard.Declare("entry_filters",
		"entry.list ignores its author_kind and confidence filters")
	guardEntryRowFit = guard.Declare("entry_row_fit",
		"entry.list rows and the current-state view's entry rows are sent whole, whatever their size")
	guardDetailsFilesFirst = guard.Declare("entry_details_files_first",
		"on SQLite a page of entry.list reads its workspace's every event for each of its rows, to see whether a file the entry cites was redacted")
	guardFactsOpenTypes = guard.Declare("entry_facts_open_types",
		"the read of a ticket's open findings and questions walks its every entry")
	guardBodyLimit = guard.Declare("entry_body_limit",
		"an entry body over 16,384 bytes is stored")
	guardMarkHost = guard.Declare("entry_mark_host",
		"an entry body may mark a path on a host that is none of the workspace's live connections'")
	guardReopenAside = guard.Declare("reopen_answer_aside",
		"a question its asker takes back to open shows the answer it let go as a reply in You asked")
)
