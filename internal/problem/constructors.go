package problem

import (
	"fmt"
	"strings"
)

// The constructors below fill each code's members. A package that needs a
// different detail or fix sets the field on the result, or calls New.

// Validation is 400 validation_failed for one field.
func Validation(field, detail string) *Problem {
	p := New(CodeValidationFailed, detail, "Correct "+field+" and resend.")
	p.Field = field
	return p
}

// Unauthenticated is 401 unauthenticated: no credential, or one Baton does
// not know.
func Unauthenticated(detail string) *Problem {
	if detail == "" {
		detail = "The credential is missing or unknown."
	}
	return New(CodeUnauthenticated, detail, "")
}

// TokenRevoked is 401 token_revoked: a connection or personal token that was
// revoked or has expired.
func TokenRevoked(detail string) *Problem {
	if detail == "" {
		detail = "The token was revoked."
	}
	return New(CodeTokenRevoked, detail, "")
}

// SessionEnded is 401 session_ended with the session's end_reason
// (connection_revoked, token_revoked, actor_disabled, scopes_narrowed,
// revoked, unseen, expired or ended).
func SessionEnded(sessionID, endReason string) *Problem {
	p := New(CodeSessionEnded, fmt.Sprintf("Session %s has ended (%s).", sessionID, endReason), "")
	return p.With("end_reason", endReason)
}

// ConnectionMismatch is 403 connection_mismatch.
func ConnectionMismatch(detail, fix string, who WhoCan) *Problem {
	p := New(CodeConnectionMismatch, detail, fix)
	p.WhoCan = &who
	return p
}

// WorkspaceNotInSession is 403 workspace_not_in_session (ruling R224): the
// caller is a member of a workspace its connection holds, and its session
// does not act there. acts are the workspaces the session acts in; who is
// the caller on its connection token, which starts the session it needs.
func WorkspaceNotInSession(detail, fix string, acts []string, who WhoCan) *Problem {
	if acts == nil {
		acts = []string{}
	}
	p := New(CodeWorkspaceNotInSession, detail, fix)
	p.WhoCan = &who
	return p.With("session_workspaces", acts)
}

// RoleNotHeld is 403 role_not_held.
func RoleNotHeld(detail string, who WhoCan) *Problem {
	return RoleNotHeldFix(detail, "Act in a role you hold, or ask an admin to add the label", who)
}

// RoleNotHeldFix is 403 role_not_held with its own fix, before who_can's
// names: a session start says whose role and where an admin gives it.
func RoleNotHeldFix(detail, fix string, who WhoCan) *Problem {
	p := New(CodeRoleNotHeld, detail, fixAsk(fix, who))
	p.WhoCan = &who
	return p
}

// ScopeMissing is 403 scope_missing.
func ScopeMissing(scope string, who WhoCan) *Problem {
	p := New(CodeScopeMissing, "The token lacks the "+scope+" scope.", fixAsk("Use a token with the "+scope+" scope", who))
	p.WhoCan = &who
	return p.With("scope", scope)
}

// HumanOnly is 403 human_only: only a human in a web session may do this.
func HumanOnly(detail string, who WhoCan) *Problem {
	p := New(CodeHumanOnly, detail, fixAsk("A human does this in the web UI", who))
	p.WhoCan = &who
	return p
}

// AccessRequired is 403 access_required: the caller's access, or its kind of
// credential, is not enough.
func AccessRequired(detail string, who WhoCan) *Problem {
	fix := "Ask someone named in who_can"
	if who.Credential != "" && len(who.Actors) == 0 {
		fix = "Use a " + strings.ReplaceAll(who.Credential, "_", " ")
	}
	p := New(CodeAccessRequired, detail, fixAsk(fix, who))
	p.WhoCan = &who
	return p
}

// NotAuthor is 403 not_author: an entry move only some may make, such as
// withdrawing another's entry or declining another's finding (slice 2a
// plan, section 2). who names who may.
func NotAuthor(detail string, who WhoCan) *Problem {
	p := New(CodeNotAuthor, detail, fixAsk("Ask someone named in who_can to make the move", who))
	p.WhoCan = &who
	return p
}

// CSRFFailed is 403 csrf_failed: a cookie request without a valid CSRF token,
// or from another origin.
func CSRFFailed(detail string) *Problem {
	p := New(CodeCSRFFailed, detail, "")
	p.WhoCan = &WhoCan{Kind: "human", Credential: "web_session", Actors: []string{}}
	return p
}

// NotFound is 404 not_found. An object outside the caller's scope gets
// exactly this body, from the same lookups, so the two cannot be told apart
// (appendix B). what names the object as the caller named it.
func NotFound(what string) *Problem {
	return New(CodeNotFound, what+" was not found.", "")
}

// VersionConflict is 409 version_conflict: the current object in compact
// form and up to 10 events since the version sent.
func VersionConflict(detail string, current any, since []EventRef, fix string) *Problem {
	p := New(CodeVersionConflict, detail, fix)
	p.Current = current
	if since == nil {
		since = []EventRef{}
	}
	p.EventsSince = since
	return p.With("resolution", "merge")
}

// Blocked is 409 blocked: open waits stop the move.
func Blocked(detail string, waits any) *Problem {
	return New(CodeBlocked, detail, "Wait for these to close; a human may resend with \"confirm_open_waits\": true, which is recorded.").With("waits", waits)
}

// TooLarge is 413 too_large.
func TooLarge(detail string) *Problem { return New(CodeTooLarge, detail, "") }

// UnsupportedMediaType is 415 unsupported_media_type.
func UnsupportedMediaType(detail string) *Problem { return New(CodeUnsupportedMediaType, detail, "") }

// IdempotencyKeyRequired is 422 idempotency_key_required: an agent's create
// without a key.
func IdempotencyKeyRequired(op string) *Problem {
	p := New(CodeIdempotencyKeyRequired, "An agent's "+op+" needs an idempotency_key.", "")
	p.Field = "idempotency_key"
	return p
}

// IdempotencyKeyReused is 422 idempotency_key_reused, naming the original
// operation and target.
func IdempotencyKeyReused(op, target string, seq int64, original any) *Problem {
	p := New(CodeIdempotencyKeyReused,
		fmt.Sprintf("This key was used for %s on %s with a different request (event %d).", op, target, seq), "")
	return p.With("original", map[string]any{"op": op, "target": target, "event_seq": seq, "result": original})
}

// TransitionNotAllowed is 422 transition_not_allowed with the allowed
// targets.
func TransitionNotAllowed(detail, from, to string, allowed any) *Problem {
	p := New(CodeTransitionNotAllowed, detail, "")
	p.Extra = map[string]any{"from": from, "to": to, "allowed": allowed}
	return p
}

// RequiredFieldsMissing is 422 required_fields_missing with every missing
// field and one corrected request.
func RequiredFieldsMissing(detail string, violations []Violation, fixCall *FixCall) *Problem {
	p := New(CodeRequiredFieldsMissing, detail, "")
	p.Violations = violations
	p.FixCall = fixCall
	return p
}

// RedactionLint is 422 redaction_lint: up to 20 matches and the counts per
// rule; nothing was stored (appendix D4).
func RedactionLint(matches any, counts map[string]int) *Problem {
	return New(CodeRedactionLint, "Text matched the redaction lint.", "").With("matches", matches).With("counts", counts)
}

// InvalidReference is 422 invalid_reference.
func InvalidReference(detail, fix string) *Problem { return New(CodeInvalidReference, detail, fix) }

// ConfigInvalid is 422 config_invalid with every problem in the config.
func ConfigInvalid(violations []Violation) *Problem {
	p := New(CodeConfigInvalid, fmt.Sprintf("The config has %d problems.", len(violations)), "")
	if len(violations) == 1 {
		p.Detail = "The config has 1 problem."
	}
	p.Violations = violations
	return p
}

// LastAdmin is 422 last_admin.
func LastAdmin(detail string) *Problem { return New(CodeLastAdmin, detail, "") }

// ClientTooOld is 426 client_too_old.
func ClientTooOld(min, got string) *Problem {
	return New(CodeClientTooOld, fmt.Sprintf("Client version %s is below the server's minimum, %s.", got, min), "").
		With("min_client_version", min)
}

// VersionRequired is 428 version_required.
func VersionRequired() *Problem {
	p := New(CodeVersionRequired, "The update carries no expected_version.", "")
	p.Field = "expected_version"
	return p
}

// RateLimited is 429 rate_limited, retryable after retryAfterMs.
func RateLimited(detail string, retryAfterMs int64) *Problem {
	p := New(CodeRateLimited, detail, "")
	p.Retryable, p.RetryAfterMs = true, retryAfterMs
	return p
}

// OutcomeUnknown is 500 outcome_unknown: COMMIT itself failed. It is
// retryable only when the request carried an idempotency key (ruling R6).
func OutcomeUnknown(op string, keyed bool) *Problem {
	p := New(CodeOutcomeUnknown, op+" may or may not have taken effect: the database did not confirm its commit.", "")
	p.Retryable = keyed
	return p
}

// Internal is 500 internal. core counts every one, and the tests and the
// soak fail on any.
func Internal(detail string) *Problem { return New(CodeInternal, detail, "") }

// Busy is 503 busy: the lock budget or the write time-out ran out before
// COMMIT; nothing changed.
func Busy(detail string) *Problem {
	p := New(CodeBusy, detail, "")
	p.Retryable, p.RetryAfterMs = true, 250
	return p
}

// fixAsk appends "; ask lead" or "; ask lead or ops-1" to a fix.
func fixAsk(fix string, who WhoCan) string {
	if len(who.Actors) == 0 {
		return fix + "."
	}
	names := who.Actors
	if len(names) > 2 {
		names = names[:2]
	}
	return fix + "; ask " + strings.Join(names, " or ") + "."
}

// The constructors of slice 2b's codes (slice 2b plan, section 2; appendix
// B, A6). Each 403 carries who_can.

// HumanOnlyDecision is 403 human_only_decision: an answer of any kind to a
// decision outside the caller's effective authority, an agent's answer to a
// human-only request included. who names who may answer.
func HumanOnlyDecision(detail string, who WhoCan) *Problem {
	p := New(CodeHumanOnlyDecision, detail, fixAsk("Leave it in the queue of someone named in who_can, and add evidence to the ticket if it helps", who))
	p.WhoCan = &who
	return p
}

// NotAddressee is 403 not_addressee: an agent's answer to a decision
// addressed elsewhere. who names the addressee.
func NotAddressee(detail string, who WhoCan) *Problem {
	p := New(CodeNotAddressee, detail, fixAsk("Leave it to whom it is addressed", who))
	p.WhoCan = &who
	return p
}

// SelfAnswer is 403 self_answer: a session of the agent that raised a
// request answering it (appendix A6). who names who may answer.
func SelfAnswer(detail string, who WhoCan) *Problem {
	p := New(CodeSelfAnswer, detail, fixAsk("Leave it to someone named in who_can", who))
	p.WhoCan = &who
	return p
}

// NotRaiser is 403 not_raiser: amending or withdrawing another's request.
func NotRaiser(detail string, who WhoCan) *Problem {
	p := New(CodeNotRaiser, detail, fixAsk("Ask the raiser, or someone named in who_can", who))
	p.WhoCan = &who
	return p
}

// SupersessionConflict is 409 supersession_conflict: another decision
// already superseded this one, or it is marked reclassified; newer names
// that decision, or the reclassification's successor.
func SupersessionConflict(detail, newer string) *Problem {
	return New(CodeSupersessionConflict, detail, "Supersede or answer "+newer+" instead.").With("newer", newer)
}

// AlreadyAsked is 409 already_asked: a question whose like is open already;
// entry names the one that stands.
func AlreadyAsked(detail, entry string) *Problem {
	return New(CodeAlreadyAsked, detail, "").With("entry", entry)
}

// DecisionClosed is 409 decision_closed: a plain answer to a decision
// already answered, defaulted, withdrawn or moot. answer is the effective
// answer, verbatim (cut and marked only to fit the refusal envelope).
func DecisionClosed(detail string, answer any) *Problem {
	p := New(CodeDecisionClosed, detail, "")
	if answer != nil {
		p = p.With("answer", answer)
	}
	return p
}

// TicketClosed is 422 ticket_closed: a wait, claim or block on a done or
// closed ticket.
func TicketClosed(detail string) *Problem { return New(CodeTicketClosed, detail, "") }

// WorkspaceArchived is 409 workspace_archived: a write in an archived
// workspace, a read of one by anyone but an operator, or a session naming
// one (R364). The fix names workspace.restore.
func WorkspaceArchived(key string) *Problem {
	return New(CodeWorkspaceArchived, "The workspace "+key+" is archived.",
		"An operator restores it on Server admin (workspace.restore, POST /v1/workspaces/"+key+"/restore); until then it takes no writes and no sessions, and only operators read it.")
}

// TooManyWaits is 422 too_many_waits: more than 20 open waits on a ticket.
func TooManyWaits(detail string) *Problem { return New(CodeTooManyWaits, detail, "") }

// FieldImmutable is 422 field_immutable: amending supersedes, or loosening a
// decision's kind.
func FieldImmutable(field, detail string) *Problem {
	p := New(CodeFieldImmutable, detail, "")
	p.Field = field
	return p
}

// DeadlineTooSoon is 422 deadline_too_soon, giving the earliest allowed
// deadline (UTC milliseconds).
func DeadlineTooSoon(detail string, earliest int64) *Problem {
	return New(CodeDeadlineTooSoon, detail, "").With("earliest", earliest)
}

// SupersedesOrUnrelatedRequired is 422 supersedes_or_unrelated_required: a
// request blocking a ticket that carries an answered human-backed decision.
func SupersedesOrUnrelatedRequired(detail string, inForce []string) *Problem {
	return New(CodeSupersedesOrUnrelatedRequired, detail, "").With("in_force", inForce)
}

// ReasoningRequired is 422 reasoning_required: a final answer without
// reasoning or evidence; missing names which.
func ReasoningRequired(detail string, missing []string) *Problem {
	return New(CodeReasoningRequired, detail, "").With("missing", missing)
}

// NotDelegable is 422 not_delegable: delegate on a kind that cannot be
// delegated.
func NotDelegable(detail string) *Problem { return New(CodeNotDelegable, detail, "") }

// The constructors of the slice 2b follow-up's codes (follow-up plan,
// section 2; ruling R54). Each 403 carries who_can.

// EnrolmentDenied is 403 enrolment_denied: an enrolment request a human
// denied, with the reason they gave. who names who could approve another.
func EnrolmentDenied(detail, reason string, who WhoCan) *Problem {
	p := New(CodeEnrolmentDenied, detail, fixAsk("Ask someone named in who_can why, then ask again with baton enroll --request", who))
	p.WhoCan = &who
	return p.With("reason", reason)
}

// RequestClosed is 409 request_closed: an enrolment request or a proposal
// no longer open (approved, denied, withdrawn, collected or expired); state
// says which.
func RequestClosed(detail, state string) *Problem {
	return New(CodeRequestClosed, detail, "").With("state", state)
}

// NotNarrowing is 422 not_narrowing: an approval that gives more than was
// asked; field names what widens it.
func NotNarrowing(field, detail string) *Problem {
	p := New(CodeNotNarrowing, detail, "")
	p.Field = field
	return p
}

// ConfirmationRequired is 422 confirmation_required: an approval without
// the typed code, or without a tick for each warning; needed lists them
// (user_code, new_address, label_in_use, new_agent, existing_agent,
// binding_off, decide).
func ConfirmationRequired(detail string, needed []string) *Problem {
	return New(CodeConfirmationRequired, detail, "").With("needed", needed)
}

// AgentExists is 409 agent_exists: an approval creating an agent whose
// handle is taken (ruling R54).
func AgentExists(detail, handle string) *Problem {
	return New(CodeAgentExists, detail, "").With("handle", handle)
}

// NotProposable is 422 not_proposable: a proposal of an operation outside
// the proposable set, or a body giving admin access or the operator flag.
func NotProposable(detail string) *Problem { return New(CodeNotProposable, detail, "") }

// ProposalMismatch is 422 proposal_mismatch: an approval whose body is not
// the one proposed; proposal names the proposal.
func ProposalMismatch(detail, proposal string) *Problem {
	return New(CodeProposalMismatch, detail, "").With("proposal", proposal)
}

// GrantsDisabled is 403 grants_disabled: a workspace with
// provisioning_grants off. who names the admins who can turn it on.
func GrantsDisabled(detail string, who WhoCan) *Problem {
	p := New(CodeGrantsDisabled, detail, fixAsk("Ask an admin named in who_can to turn provisioning_grants on and grant the right", who))
	p.WhoCan = &who
	return p
}

// InstallIDInUse is 409 install_id_in_use: an enrolment request, or a
// pickup taking a new token, that claims the install id of a live
// connection without proof that the host holds that connection's token
// (R202).
func InstallIDInUse(detail, fix string) *Problem { return New(CodeInstallIDInUse, detail, fix) }

// GrantExceeded is 403 grant_exceeded: a use of a provisioning grant
// beyond its ceiling, one violation per limit broken. who names the
// grantor.
func GrantExceeded(detail string, limits []Violation, who WhoCan) *Problem {
	p := New(CodeGrantExceeded, detail, fixAsk("Stay within every limit listed, or ask the grantor for a wider grant", who))
	p.WhoCan = &who
	p.Violations = limits
	return p
}

// The constructors of slice 2c's codes (slice 2c plan, section 2). Each 403
// carries who_can.

// NotWaitParty is 403 not_wait_party: closing an actor or role wait one is
// not party to, or an external wait as an agent. who names the parties.
func NotWaitParty(detail string, who WhoCan) *Problem {
	p := New(CodeNotWaitParty, detail, fixAsk("Leave it to a party named in who_can", who))
	p.WhoCan = &who
	return p
}

// ReservedWaitKind is 422 reserved_wait_kind: adding a decision or approval
// wait by hand, closing a kind that closes itself, or cancelling an
// approval wait. fix names what closes it ("closes when PA-8 is done",
// "make the move").
func ReservedWaitKind(detail, fix string) *Problem { return New(CodeReservedWaitKind, detail, fix) }

// DependencyCycle is 422 dependency_cycle: a wait, parent or link that would
// close a cycle (I21). path is the cycle's keys, at most 20, and more counts
// the rest; fixCall, when given, cancels the wait that closes it.
func DependencyCycle(detail string, path []string, more int, fixCall *FixCall) *Problem {
	p := New(CodeDependencyCycle, detail, "").With("path", path)
	if more > 0 {
		p = p.With("path_more", more)
	}
	p.FixCall = fixCall
	return p
}

// TooManyItems is 422 too_many_items: more than 50 open items on a ticket.
func TooManyItems(detail string) *Problem { return New(CodeTooManyItems, detail, "") }

// TooManyLinks is 422 too_many_links: more than 50 live links on a ticket.
func TooManyLinks(detail string) *Problem { return New(CodeTooManyLinks, detail, "") }

// NotItemOwner is 403 not_item_owner: ticking or changing another's item.
// who names its owner and the humans who may.
func NotItemOwner(detail string, who WhoCan) *Problem {
	p := New(CodeNotItemOwner, detail, fixAsk("Leave it to its owner, or someone named in who_can", who))
	p.WhoCan = &who
	return p
}

// ApprovalNoExit is 422 approval_no_exit: a config that leaves a state that
// awaits a human with no human-only edge out; states names them.
func ApprovalNoExit(detail string, states []string) *Problem {
	return New(CodeApprovalNoExit, detail, "").With("states", states)
}

// The constructors of slice 4's codes (slice 4 plan, section 2 and ruling
// 15).

// Gone is 410 gone: an attachment that was redacted or withdrawn. detail
// says which, by whom and when.
func Gone(detail string) *Problem { return New(CodeGone, detail, "") }

// ContentRedacted is 422 content_redacted: an upload of bytes whose hash
// was redacted in the workspace.
func ContentRedacted(detail string) *Problem { return New(CodeContentRedacted, detail, "") }

// LintRulesChanged is 409 lint_rules_changed, always retryable (ruling 5):
// the workspace's lint rules moved while an attachment was checked outside
// the lock.
func LintRulesChanged(detail string) *Problem {
	p := New(CodeLintRulesChanged, detail, "")
	p.Retryable = true
	return p
}

// LintPatternInvalid is 422 lint_pattern_invalid: a rule's or an allow
// entry's pattern that is no literal and no RE2 expression that compiles.
func LintPatternInvalid(detail string) *Problem { return New(CodeLintPatternInvalid, detail, "") }

// TemplateInvalid is 422 template_invalid: a template version whose
// fields or sections break a rule, each listed in violations.
func TemplateInvalid(detail string, violations []Violation) *Problem {
	p := New(CodeTemplateInvalid, detail, "")
	p.Violations = violations
	return p
}

// RedactionTooLarge is 422 redaction_too_large: more targets, or more rows
// and events, than one redaction takes.
func RedactionTooLarge(detail string) *Problem { return New(CodeRedactionTooLarge, detail, "") }

// StorageUnavailable is 503 storage_unavailable: the file store does not
// answer.
func StorageUnavailable(detail string) *Problem { return New(CodeStorageUnavailable, detail, "") }

// AttachmentInUse is 409 attachment_in_use: withdrawing an attachment that
// text, a decision or an answer cites; places names where.
func AttachmentInUse(detail string, places []string) *Problem {
	return New(CodeAttachmentInUse, detail, "").With("places", places)
}

// WithdrawWindowClosed is 409 withdraw_window_closed: withdrawing an
// upload more than 24 hours old.
func WithdrawWindowClosed(detail string) *Problem { return New(CodeWithdrawWindowClosed, detail, "") }

// QuotaExceeded is 507 quota_exceeded: an upload that would take the
// workspace's stored bytes past attachments.quota_bytes.
func QuotaExceeded(detail string) *Problem { return New(CodeQuotaExceeded, detail, "") }

// StorageFull is 507 storage_full: an upload that would leave the disk
// store's volume under storage.min_free_bytes.
func StorageFull(detail string) *Problem { return New(CodeStorageFull, detail, "") }
