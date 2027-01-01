package problem

import (
	"fmt"
	"sort"
)

// Every code of slice 1 (plan section 2), slice 2a (slice 2a plan,
// sections 2 and 4), slice 2b (slice 2b plan, section 2), the slice 2b
// follow-up (follow-up plan, section 2; ruling R54) and slice 2c (slice 2c
// plan, section 2). Appendix B
// gives each its status and fix; access_required, csrf_failed,
// config_invalid and last_admin are the coordinator's additions (ruling
// R12), and not_author is slice 2a's (its ruling 6).
const (
	CodeValidationFailed       = "validation_failed"
	CodeUnauthenticated        = "unauthenticated"
	CodeTokenRevoked           = "token_revoked"
	CodeSessionEnded           = "session_ended"
	CodeConnectionMismatch     = "connection_mismatch"
	CodeRoleNotHeld            = "role_not_held"
	CodeScopeMissing           = "scope_missing"
	CodeHumanOnly              = "human_only"
	CodeAccessRequired         = "access_required"
	CodeCSRFFailed             = "csrf_failed"
	CodeNotFound               = "not_found"
	CodeVersionConflict        = "version_conflict"
	CodeQuestionCorrected      = "question_corrected"
	CodeBlocked                = "blocked"
	CodeTooLarge               = "too_large"
	CodeUnsupportedMediaType   = "unsupported_media_type"
	CodeIdempotencyKeyRequired = "idempotency_key_required"
	CodeIdempotencyKeyReused   = "idempotency_key_reused"
	CodeTransitionNotAllowed   = "transition_not_allowed"
	CodeRequiredFieldsMissing  = "required_fields_missing"
	CodeRedactionLint          = "redaction_lint"
	CodeAskAsQuestion          = "ask_as_question"
	CodeAnswerAsNote           = "answer_as_note"
	CodeChoicesAsQuestion      = "choices_as_question"
	CodePicturesNotInDecision  = "pictures_not_in_decision"
	CodeDoneWhenPullRequest    = "done_when_pull_request"
	CodeOutsideTracker         = "outside_tracker"
	// The find step's (find-step plan, appendix G).
	CodePossibleDuplicate     = "possible_duplicate"
	CodeDuplicateOfClosed     = "duplicate_of_closed"
	CodeDuplicateStateMissing = "duplicate_state_missing"
	CodeUseMarkDuplicate      = "use_mark_duplicate"
	CodeMergeKind             = "merge_kind"
	CodeMergeNotAllowed       = "merge_not_allowed"
	CodeOpenQuestionToPerson  = "open_question_to_person"
	CodeMergedSince           = "merged_since"
	CodeAlreadyAsked          = "already_asked"
	CodeInvalidReference      = "invalid_reference"
	CodeConfigInvalid         = "config_invalid"
	CodeLastAdmin             = "last_admin"
	CodeClientTooOld          = "client_too_old"
	CodeVersionRequired       = "version_required"
	CodeRateLimited           = "rate_limited"
	CodeOutcomeUnknown        = "outcome_unknown"
	CodeInternal              = "internal"
	CodeBusy                  = "busy"

	// Slice 2a: entries, the summary and the guards that read them.
	CodeNotAuthor           = "not_author"
	CodeReservedEntryType   = "reserved_entry_type"
	CodeEvidenceRequired    = "evidence_required"
	CodeSummaryEditRequired = "summary_edit_required"
	CodeHandoffRequired     = "handoff_required"
	CodeNotMember           = "not_member"
	CodeNoEligibleAnswerer  = "no_eligible_answerer"
	CodeWIPLimitReached     = "wip_limit_reached"

	// Slice 2b: decision requests, decision waits and authority (appendix
	// B, A6).
	CodeHumanOnlyDecision             = "human_only_decision"
	CodeNotAddressee                  = "not_addressee"
	CodeSelfAnswer                    = "self_answer"
	CodeNotRaiser                     = "not_raiser"
	CodeWeighInOnly                   = "weigh_in_only"
	CodeConfirmAddsNoOne              = "confirm_adds_no_one"
	CodeSupersessionConflict          = "supersession_conflict"
	CodeDecisionClosed                = "decision_closed"
	CodeTicketClosed                  = "ticket_closed"
	CodeWorkspaceArchived             = "workspace_archived"
	CodeTooManyWaits                  = "too_many_waits"
	CodeFieldImmutable                = "field_immutable"
	CodeDeadlineTooSoon               = "deadline_too_soon"
	CodeSupersedesOrUnrelatedRequired = "supersedes_or_unrelated_required"
	CodeReasoningRequired             = "reasoning_required"
	CodeNotDelegable                  = "not_delegable"

	// The slice 2b follow-up: enrolment requests, proposals of admin
	// operations and provisioning grants (follow-up plan, section 2;
	// ruling R54).
	CodeEnrolmentDenied      = "enrolment_denied"
	CodeRequestClosed        = "request_closed"
	CodeNotNarrowing         = "not_narrowing"
	CodeConfirmationRequired = "confirmation_required"
	CodeAgentExists          = "agent_exists"
	CodeNotProposable        = "not_proposable"
	CodeProposalMismatch     = "proposal_mismatch"
	CodeGrantsDisabled       = "grants_disabled"
	CodeGrantExceeded        = "grant_exceeded"
	CodeInstallIDInUse       = "install_id_in_use"

	// Slice 2c: waits of every kind, items, links and the cycle check
	// (slice 2c plan, section 2; appendix A5). approval_no_exit is the
	// design's, a config that leaves an awaits-human state with no
	// human-only edge out.
	CodeNotWaitParty     = "not_wait_party"
	CodeReservedWaitKind = "reserved_wait_kind"
	CodeDependencyCycle  = "dependency_cycle"
	CodeTooManyItems     = "too_many_items"
	CodeTooManyLinks     = "too_many_links"
	CodeNotItemOwner     = "not_item_owner"
	CodeApprovalNoExit   = "approval_no_exit"
)

// Slice 4's codes (slice 4 plan, section 2 and ruling 15): attachments,
// their store and their withdrawal, the workspace's lint rules, templates
// and redaction.
const (
	CodeGone                 = "gone"
	CodeContentRedacted      = "content_redacted"
	CodeLintRulesChanged     = "lint_rules_changed"
	CodeLintPatternInvalid   = "lint_pattern_invalid"
	CodeTemplateInvalid      = "template_invalid"
	CodeRedactionTooLarge    = "redaction_too_large"
	CodeStorageUnavailable   = "storage_unavailable"
	CodeAttachmentInUse      = "attachment_in_use"
	CodeWithdrawWindowClosed = "withdraw_window_closed"
	CodeQuotaExceeded        = "quota_exceeded"
	CodeStorageFull          = "storage_full"
)

// CodePagesNeedHTTPS refuses a page's link on a server whose public_url is
// plain HTTP other than loopback, where a browser does not say whether a
// page is opened alone in a tab (R404).
const CodePagesNeedHTTPS = "pages_need_https"

// Slice 2d's code (slice 2d plan, section 2; appendix F3): a move whose
// settle_items guard finds the mover's own open items untouched since the
// ticket entered its state.
const CodeItemsUnsettled = "items_unsettled"

// Slice 3's codes (slice 3 plan, section 2): appendix B's claim codes and
// the plan's own four.
const (
	CodeClaimHeld      = "claim_held"
	CodeNotHolder      = "not_holder"
	CodeClaimLost      = "claim_lost"
	CodeClaimExpired   = "claim_expired"
	CodeIdle           = "idle"
	CodeClaimChanged   = "claim_changed"
	CodeClaimRequired  = "claim_required"
	CodeReviewRequired = "review_required"
	CodeParkNeedsWait  = "park_needs_wait"
	CodeTooManyViews   = "too_many_views"
)

// Ruling R224's code (BAT-71): the caller is a member of a workspace its
// connection holds, and its session does not act there.
const CodeWorkspaceNotInSession = "workspace_not_in_session"

// Ruling R305's code: a connection holds as many live sessions as it may.
const CodeTooManySessions = "too_many_sessions"

// The arcs step's codes (arcs plan, section 2; ruling 10).
// arcs_permission_required carries needed: propose, edit, or approve for
// an agent's edit and approve.
const (
	CodeFocusInvalid           = "focus_invalid"
	CodeChildrenOpen           = "children_open"
	CodeArcsPermissionRequired = "arcs_permission_required"
)

// CodeTextRedacted refuses a save that writes over a redaction's marker and
// does not say that its writer has seen it (BAT-318).
const CodeTextRedacted = "text_redacted"

// The design-documents step's codes (design-docs plan, section 2; R316 D,
// R319): own_proposal refuses every session of the agent that proposed a
// document's edit its approval, and doc_not_claimable every claim on a
// document.
const (
	CodeDocInvalid        = "doc_invalid"
	CodeDocSectionUnknown = "doc_section_unknown"
	CodeDocChanged        = "doc_changed"
	CodeDocNotClaimable   = "doc_not_claimable"
	// CodeDocNotMarked refuses Mark as still right on a section that does
	// not need updating (R351).
	CodeDocNotMarked = "doc_not_marked"
	CodeOwnProposal  = "own_proposal"
	CodeOwnWork      = "own_work"
	CodeNotAnAgent   = "not_an_agent"
)

// Info is what appendix B fixes for a code: its status, whether it may be
// retryable, and the fix used when a constructor is given none.
type Info struct {
	Code   string
	Status int
	// MayRetry is true only for busy, rate_limited and lint_rules_changed
	// (slice 4 plan, ruling 5), which are always retryable, and
	// outcome_unknown, which is retryable only when the request carried an
	// idempotency key (ruling R6).
	MayRetry bool
	Fix      string
}

var infos = map[string]Info{}

func init() {
	for _, i := range []Info{
		{CodeValidationFailed, 400, false, "Correct the field and resend."},
		{CodeUnauthenticated, 401, false, "Sign in again, enrol again, or start a new session."},
		{CodeTokenRevoked, 401, false, "The token was revoked: enrol again, or ask for a new token."},
		{CodeSessionEnded, 401, false, "Start a new session."},
		{CodeConnectionMismatch, 403, false, "Enrol this host as a connection, or start a new session after an address change."},
		{CodeRoleNotHeld, 403, false, "Act in a role you hold, or ask an admin to add the label."},
		{CodeScopeMissing, 403, false, "Ask an admin for a token with the scope."},
		{CodeHumanOnly, 403, false, "A human does this in the web UI."},
		{CodeAccessRequired, 403, false, "Ask someone named in who_can, or use the credential it names."},
		{CodeCSRFFailed, 403, false, "Reload the page, which fetches the token again, and resend from the server's own origin."},
		{CodeNotFound, 404, false, "Check the key or id."},
		{CodeVersionConflict, 409, false, "Merge your change into 'current' and resend with its version."},
		{CodeQuestionCorrected, 409, false, "Read the words in 'current', and send the answer that fits them with their id in as_read."},
		{CodeTextRedacted, 409, false, "Read the text again, take the redacted words out of yours, and resend it with \"over_redacted\": true."},
		{CodeBlocked, 409, false, "Wait for the waits to close; a human may confirm and resend."},
		{CodeTooLarge, 413, false, "Send less: split the request or shorten the field."},
		{CodeUnsupportedMediaType, 415, false, "Send JSON with Content-Type: application/json."},
		{CodeIdempotencyKeyRequired, 422, false, "Send a stable idempotency_key naming the ticket and the intent."},
		{CodeIdempotencyKeyReused, 422, false, "Use a new key for a new request, or resend the original request to get its result."},
		{CodeTransitionNotAllowed, 422, false, "Move the ticket to one of the allowed states."},
		{CodeRequiredFieldsMissing, 422, false, "Resend once with every field listed."},
		{CodeRedactionLint, 422, false, "Remove or replace the matched text and resend; nothing was stored."},
		{CodeAskAsQuestion, 422, false, "Ask with the command the refusal gives, a question or a decision, and resend the rest; nothing was stored."},
		{CodeAnswerAsNote, 422, false, "Send the note as the answer, with the command the refusal gives, or, if it answers nothing, as a status, evidence or a finding; nothing was stored."},
		{CodeChoicesAsQuestion, 422, false, "Raise the choice as a decision, with the command the refusal gives; nothing was stored."},
		{CodePicturesNotInDecision, 422, false, "Cite each picture listed in the decision, as the refusal says, and resend; nothing was stored."},
		{CodeDoneWhenPullRequest, 422, false, "Say in Done when what a person outside the work can tell is done, and make each pull request a ticket under the step; nothing was stored."},
		{CodeOutsideTracker, 422, false, "Make the work a Baton ticket, from its arc's step where it has one, and keep another tracker's issue out of titles, steps and Done whens: a summary or a step's detail may give it as context; nothing was stored."},
		{CodePossibleDuplicate, 422, false, "Add your report to the open ticket, link it relates_to, or say why it differs with not_duplicate_of: resend under the same idempotency key with one of resend_with; ticket.similar lists the rest."},
		{CodeDuplicateOfClosed, 422, false, "A done or closed ticket takes no report: link it with relates_to, or say why yours differs with not_duplicate_of."},
		{CodeDuplicateStateMissing, 422, false, "An admin adds the duplicate state with the prepared config.change, on the Config page, or an agent proposes it."},
		{CodeUseMarkDuplicate, 422, false, "Merge with ticket.mark_duplicate, which moves its waits, items and children first."},
		{CodeMergeKind, 422, false, "Arcs and design documents are never merged: link them relates-to instead."},
		{CodeMergeNotAllowed, 403, false, "A person merges it, or an admin turns on similar.agents_may_merge."},
		{CodeOpenQuestionToPerson, 409, false, "Wait for the person to answer the question named, or ask a person to merge."},
		{CodeMergedSince, 409, false, "Unmerge the ticket named first, then this one: unmerges go in the reverse order of the merges."},
		{CodeAlreadyAsked, 409, false, "Nothing to send: the question named asks this already; wait for its answer, or have it withdrawn first."},
		{CodeInvalidReference, 422, false, "Name an existing object in this workspace."},
		{CodeConfigInvalid, 422, false, "Correct every violation listed and resend."},
		{CodeLastAdmin, 422, false, "Make another human an admin of the workspace first."},
		{CodeClientTooOld, 426, false, "Install the current client from the server's /downloads/ page."},
		{CodeVersionRequired, 428, false, "Read the object and resend with its expected_version."},
		{CodeRateLimited, 429, true, "Wait for retry_after_ms, then resend."},
		{CodeOutcomeUnknown, 500, true, "Resend the identical request if it carried an idempotency key; otherwise read the object or the feed before resending."},
		{CodeInternal, 500, false, "This is a bug in Baton: report it with the time of the request."},
		{CodeBusy, 503, true, "Retry the identical request."},

		{CodeNotAuthor, 403, false, "Ask someone named in who_can to make the move."},
		{CodeReservedEntryType, 422, false, "Raise a decision instead; only a later decision or an override supersedes a decision."},
		{CodeEvidenceRequired, 422, false, "Attach a URL or an entry as evidence, or tag it inferred."},
		{CodeSummaryEditRequired, 422, false, "Send a summary edit in the same call."},
		{CodeHandoffRequired, 422, false, "Write a hand-off with handoff.write, which can make the move in the same call."},
		{CodeNotMember, 422, false, "Ask an admin to add the addressee to this workspace."},
		{CodeNoEligibleAnswerer, 422, false, "Ask someone named in who_can to grant the role."},
		{CodeWIPLimitReached, 409, false, "Move a ticket out of the column first."},

		{CodeHumanOnlyDecision, 403, false, "Leave it in the queue of someone named in who_can; add evidence to the ticket if it helps."},
		{CodeNotAddressee, 403, false, "Leave it to whom it is addressed, named in who_can."},
		{CodeSelfAnswer, 403, false, "Leave it to someone named in who_can: no session of the agent that raised a request answers it."},
		{CodeNotRaiser, 403, false, "Ask the raiser, or someone named in who_can."},
		{CodeWeighInOnly, 403, false, "Lean with decision.lean: toward an option with a line on why, or toward Other in your own words; someone named in who_can decides."},
		{CodeConfirmAddsNoOne, 422, false, "Name someone the decision does not ask yet, or share without confirm."},
		{CodeSupersessionConflict, 409, false, "Supersede or answer the newer decision named instead."},
		{CodeDecisionClosed, 409, false, "Nothing to do; the decision is answered."},
		{CodeTicketClosed, 422, false, "A human can reopen the ticket."},
		{CodeWorkspaceArchived, 409, false, "An operator restores the workspace on Server admin (workspace.restore); until then it is read-only, and only operators read it."},
		{CodeTooManyWaits, 422, false, "Split the work under a parent ticket."},
		{CodeFieldImmutable, 422, false, "Withdraw the decision and raise it again."},
		{CodeDeadlineTooSoon, 422, false, "Set a deadline no earlier than the earliest allowed time given."},
		{CodeSupersedesOrUnrelatedRequired, 422, false, "Set supersedes to the decision this one replaces, and unrelated_to to the decisions it leaves in force, or unrelated_to_all: true to leave every other one in force."},
		{CodeReasoningRequired, 422, false, "Resend with reasoning and at least one evidence reference."},
		{CodeNotDelegable, 422, false, "Answer it directly: its kind cannot be delegated."},

		{CodeEnrolmentDenied, 403, false, "Ask someone named in who_can why, then ask again with baton enroll --request."},
		{CodeRequestClosed, 409, false, "Nothing to do with this one: it was decided, withdrawn, collected or has expired; make a new request if one is still needed."},
		{CodeNotNarrowing, 422, false, "Approve what was asked or less: fewer workspaces, roles or scopes, a binding no looser, an earlier expiry."},
		{CodeConfirmationRequired, 422, false, "Type the code the device shows and tick each warning listed, then resend."},
		{CodeAgentExists, 409, false, "Approve it as a connection for the existing agent, or deny it."},
		{CodeNotProposable, 422, false, "Propose an operation the proposable set holds, without admin access or the operator flag; a human does the rest on the web."},
		{CodeProposalMismatch, 422, false, "Send the proposal's body exactly as it was proposed, or deny the proposal."},
		{CodeGrantsDisabled, 403, false, "Ask an admin named in who_can to turn provisioning_grants on and grant the right."},
		{CodeGrantExceeded, 403, false, "Stay within every limit listed, or ask the grantor named in who_can for a wider grant."},
		{CodeInstallIDInUse, 409, false, "Ask from the host's own network, from the configuration directory enrolled as that connection, which sends its token as proof, or from a new one for a new connection."},

		{CodeNotWaitParty, 403, false, "Leave it to a party named in who_can: the one who owes the wait, or the one it is owed to."},
		{CodeReservedWaitKind, 422, false, "Make the move or answer that closes it: a decision wait closes with its answer, an approval wait with the move out of its state."},
		{CodeDependencyCycle, 422, false, "Remove a link of the path given, or cancel the wait that closes it, then resend."},
		{CodeTooManyItems, 422, false, "Close or drop an open item first, or split the work under a parent ticket."},
		{CodeTooManyLinks, 422, false, "Remove a link first."},
		{CodeNotItemOwner, 403, false, "Leave it to its owner, or someone named in who_can."},
		{CodeApprovalNoExit, 422, false, "Give each state that awaits a human a human-only edge out of it."},

		{CodeGone, 410, false, "Nothing to fetch: the file was redacted or withdrawn, as its marker says."},
		{CodeContentRedacted, 422, false, "These bytes were redacted from this workspace; upload another file."},
		{CodeLintRulesChanged, 409, true, "Resend the identical request: the workspace's lint rules changed while the file was checked."},
		{CodeLintPatternInvalid, 422, false, "Send a literal, or an RE2 regular expression that compiles."},
		{CodeTemplateInvalid, 422, false, "Correct every problem listed and resend."},
		{CodeRedactionTooLarge, 422, false, "Split the redaction: at most 50 targets, and what each plan lists, at once."},
		{CodeStorageUnavailable, 503, false, "The file store does not answer; resend once /readyz answers ready."},
		{CodeAttachmentInUse, 409, false, "Ask an admin to redact it: a cited attachment is not withdrawn."},
		{CodeWithdrawWindowClosed, 409, false, "Ask an admin to redact it."},
		{CodeQuotaExceeded, 507, false, "Withdraw or redact attachments, or ask an admin to raise attachments.quota_bytes."},
		{CodeStorageFull, 507, false, "Ask the server's operator to free space where it stores files."},
		{CodePagesNeedHTTPS, 403, false, "Download the page instead. For pages to open here, the server's operator serves Baton over https, with an https public_url."},

		{CodeItemsUnsettled, 422, false, "Settle your open items with item.settle, or with handoff.write's settle, then move."},

		{CodeClaimHeld, 409, false, "Another session holds the ticket; wait for its release, or take it over if you may."},
		{CodeNotHolder, 409, false, "Your session does not hold this claim; claim the ticket first."},
		{CodeClaimLost, 409, false, "Your claim was taken over or broken; read the ticket before claiming it again."},
		{CodeClaimExpired, 409, false, "Your claim's lease ran out; claim the ticket again."},
		{CodeIdle, 409, false, "The claim stopped at its idle limit; hand the ticket off or let the claim end, then claim it again."},
		{CodeClaimChanged, 409, false, "The claim changed since you read it; read it again, then resend with its id and version."},
		{CodeClaimRequired, 409, false, "Claim the ticket with claim.take, with move_to to move it in the same command."},
		{CodeReviewRequired, 422, false, "Someone who did not work on the ticket submits a READY review first."},
		{CodeParkNeedsWait, 422, false, "Add a wait on the ticket before parking it."},
		{CodeTooManyViews, 422, false, "Delete a saved view before saving another."},
		{CodeTooManySessions, 422, false, "End a session you no longer use with baton session end (--name NAME for a named one), then start one again, or replace an agent run's session with baton session start --rotate."},
		{CodeWorkspaceNotInSession, 403, false, "Start a session that also acts in the workspace: baton session start --replace, with a --role WS=ROLE for each workspace."},

		{CodeFocusInvalid, 422, false, "Fix each violation the refusal names, then send the whole focus again."},
		{CodeChildrenOpen, 409, false, "Close or move the open children the refusal lists first."},
		{CodeArcsPermissionRequired, 403, false, "Ask an admin of the workspace for the arcs permission at the level the refusal names."},
		{CodeDocInvalid, 422, false, "Fix each violation the refusal names: a section within 16 KB, at most 64 sections and 256 KB, every heading present, every attachment known."},
		{CodeDocSectionUnknown, 422, false, "Name a section of the document's current version by its id; doc.read lists them in its outline."},
		{CodeDocChanged, 409, false, "The sections the proposal changes were saved meanwhile: read the document again and propose the edit anew."},
		{CodeDocNotClaimable, 409, false, "A document is never claimed: propose an edit with doc.propose."},
		{CodeDocNotMarked, 409, false, "Read the section with doc.read: it has no Needs updating mark to clear."},
		{CodeOwnProposal, 403, false, "Leave it to a person who may write, or another agent at Edit and approve: no agent approves its own edit."},
		{CodeOwnWork, 403, false, "Leave it to a person who may approve it, or turn the workspace's own_work power on: a coordinator approves its own work only while it is on."},
		{CodeNotAnAgent, 403, false, "Name an agent of the workspace: a document's agent, and the one asked for an update, is an agent."},
	} {
		if _, dup := infos[i.Code]; dup {
			panic("problem: duplicate code " + i.Code)
		}
		infos[i.Code] = i
	}
}

// Known reports whether code is one of Baton's codes.
func Known(code string) bool { _, ok := infos[code]; return ok }

// Lookup returns a code's status and default fix.
func Lookup(code string) (Info, bool) { i, ok := infos[code]; return i, ok }

// Codes returns every code, sorted.
func Codes() []string {
	out := make([]string, 0, len(infos))
	for c := range infos {
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}

// New returns a refusal with code's status and, when fix is empty, its
// default fix. It panics on an unknown code: every code a package returns
// must be listed here first.
func New(code, detail, fix string) *Problem {
	i, ok := infos[code]
	if !ok {
		panic(fmt.Sprintf("problem.New: unknown code %q", code))
	}
	if fix == "" {
		fix = i.Fix
	}
	return &Problem{Status: i.Status, Code: code, Detail: detail, Fix: fix}
}
