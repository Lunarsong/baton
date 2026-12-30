package api

// The patterns and limits several operations share (appendix C1). Struct tags
// must be literals, so each tag repeats its pattern; TestPatternsMatchTags
// checks that every tag uses one of these.
const (
	// PatternKey is an idempotency key (appendix A8).
	PatternKey = `^[A-Za-z0-9._:-]{1,128}$`
	// PatternWorkspace is a workspace key: 2 to 10 capital letters or
	// digits, starting with a letter.
	PatternWorkspace = `^[A-Z][A-Z0-9]{1,9}$`
	// PatternTicket is a ticket key: the workspace key, "-", the number.
	PatternTicket = `^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$`
	// PatternHandle is a person's or an agent's handle: lower-case letters, digits,
	// ".", "_" and "-", starting with a letter or digit, at most 40.
	PatternHandle = `^[a-z0-9][a-z0-9._-]{0,39}$`
	// PatternLabel is a host label or a role label: letters, digits, ".",
	// "_" and "-", starting with a letter or digit, at most 40.
	PatternLabel = `^[A-Za-z0-9][A-Za-z0-9._-]{0,39}$`
	// PatternConnectionID, PatternSessionID and PatternCredentialID are
	// prefixed sortable ids (appendix E): 26 characters of Crockford's
	// base32 after the prefix. A connection's id starts c_, or m_ for one
	// issued with that letter.
	PatternConnectionID = `^(c|m)_[0-9A-HJKMNP-TV-Z]{26}$`
	PatternSessionID    = `^s_[0-9A-HJKMNP-TV-Z]{26}$`
	PatternCredentialID = `^cr_[0-9A-HJKMNP-TV-Z]{26}$`
	// PatternInstallID is a host's install id: 26 characters of
	// Crockford's base32, made once by `baton enroll`.
	PatternInstallID = `^[0-9A-HJKMNP-TV-Z]{26}$`
	// PatternVersion is a client version such as 1.0.3.
	PatternVersion = `^[0-9A-Za-z.+-]{1,40}$`

	// Slice 2a.

	// PatternEntryID is an entry's id (slice 2a plan, section 3).
	PatternEntryID = `^e_[0-9A-HJKMNP-TV-Z]{26}$`
	// PatternRevision is a revision: 7 to 40 hexadecimal characters, as a
	// revision field takes.
	PatternRevision = `^[0-9a-fA-F]{7,40}$`
	// PatternURL is a web address given as evidence or as a finding's
	// resolution: http or https, printable ASCII without spaces (a
	// non-ASCII address is sent percent-encoded); at most 1,000 characters,
	// which maxLength states (slice 2a plan, ruling 10).
	PatternURL = `^https?://[!-~]+$`
	// PatternAddressee is whom a question is addressed to: a member's
	// handle, role:<label>, or any_human.
	PatternAddressee = `^([a-z0-9][a-z0-9._-]{0,39}|role:[A-Za-z0-9][A-Za-z0-9._-]{0,39}|any_human)$`

	// Slice 2b.

	// PatternDecision is a decision key: the workspace key, "-D", the
	// number (ruling R40). No ticket key matches it.
	PatternDecision = `^[A-Z][A-Z0-9]{1,9}-D[1-9][0-9]{0,17}$`
	// PatternOptionKey is a decision option's key: at most 8 letters or
	// digits (appendix C1).
	PatternOptionKey = `^[A-Za-z0-9]{1,8}$`
	// PatternBatchKey is a batch's idempotency key: short enough that each
	// item's, the key plus "#" and its index, stays within 128 characters
	// (ruling R45).
	PatternBatchKey = `^[A-Za-z0-9._:-]{1,125}$`
	// PatternManyKey is the key of a batch of up to 200 items (registry's
	// BatchItemsLimit): the last item's, the key plus "#199", stays within
	// 128 characters.
	PatternManyKey = `^[A-Za-z0-9._:-]{1,124}$`
	// PatternDelegate is whom a decision is delegated to: a member's
	// handle, or role:<label>.
	PatternDelegate = `^([a-z0-9][a-z0-9._-]{0,39}|role:[A-Za-z0-9][A-Za-z0-9._-]{0,39})$`
	// PatternWaitingOn is decision.list's and ticket.list's waiting_on,
	// and owed.list's party: me, actor:<handle> or role:<label>.
	PatternWaitingOn = `^(me|actor:[a-z0-9][a-z0-9._-]{0,39}|role:[A-Za-z0-9][A-Za-z0-9._-]{0,39})$`
	// PatternArcFilter is ticket.list's arc: an arc's key, or none.
	PatternArcFilter = `^(none|[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17})$`
	// PatternItemOwner is an item's owner: a member's handle,
	// role:<label>, or ticket:holder for whoever holds the ticket
	// (ruling 19); PatternItemOwnerFilter is item.list's owner, which
	// also takes me and actor:<handle>.
	PatternItemOwner       = `^([a-z0-9][a-z0-9._-]{0,39}|role:[A-Za-z0-9][A-Za-z0-9._-]{0,39}|ticket:holder)$`
	PatternItemOwnerFilter = `^(me|actor:[a-z0-9][a-z0-9._-]{0,39}|role:[A-Za-z0-9][A-Za-z0-9._-]{0,39}|ticket:holder)$`

	// The slice 2b follow-up.

	// PatternProposal is a proposal key: the workspace key, "-P", the
	// number (follow-up plan, section 2). No ticket or decision key
	// matches it.
	PatternProposal = `^[A-Z][A-Z0-9]{1,9}-P[1-9][0-9]{0,17}$`
	// PatternEnrolmentRequestID and PatternGrantID are an enrolment
	// request's and a grant's ids.
	PatternEnrolmentRequestID = `^er_[0-9A-HJKMNP-TV-Z]{26}$`
	PatternGrantID            = `^g_[0-9A-HJKMNP-TV-Z]{26}$`
	// PatternWorkspaceGrantID is a workspace grant's id, and
	// PatternKeyPrefix what the keys of the workspaces it makes start with.
	PatternWorkspaceGrantID = `^wg_[0-9A-HJKMNP-TV-Z]{26}$`
	PatternKeyPrefix        = `^[A-Z][A-Z0-9]{0,8}$`
	// PatternUserCode is an enrolment request's user code: 8 letters of
	// RFC 8628's 20-consonant alphabet, as XXXX-XXXX, case and hyphen
	// ignored (follow-up plan, ruling 3).
	PatternUserCode = `^[B-DF-HJ-NP-TV-XZb-df-hj-np-tv-xz]{4}-?[B-DF-HJ-NP-TV-XZb-df-hj-np-tv-xz]{4}$`

	// Slice 2c.

	// PatternWaitID, PatternItemID and PatternLinkID are a wait's, an
	// item's and a link's ids (slice 2c plan, section 3).
	PatternWaitID = `^w_[0-9A-HJKMNP-TV-Z]{26}$`
	PatternItemID = `^i_[0-9A-HJKMNP-TV-Z]{26}$`
	PatternLinkID = `^l_[0-9A-HJKMNP-TV-Z]{26}$`
	// PatternLinkRef is link.remove's id: a link's, or parent, which
	// clears the ticket's parent (ruling R149).
	PatternLinkRef = `^(l_[0-9A-HJKMNP-TV-Z]{26}|parent)$`
	// PatternEventCursor is event.list's after: each workspace key and
	// the place to read after (Place), comma-separated, at most 50
	// (appendix A9).
	PatternEventCursor = `^[A-Z][A-Z0-9]{1,9}:[0-9]{1,18}(-[0-9a-f]{8})?(,[A-Z][A-Z0-9]{1,9}:[0-9]{1,18}(-[0-9a-f]{8})?){0,49}$`
	// PatternFragment is an option's place in its look: "#", then
	// letters, digits and "-", "_", ".", ":", "/", "=", "&" or "?", at
	// most 200 characters in all (ruling 33), never an address.
	PatternFragment = `^#[A-Za-z0-9._:/=&?-]{0,199}$`

	// Slice 4.

	// PatternAttachmentID is an attachment's id, and PatternAttachmentRef
	// how a decision's pictures and markdown name one: attachment:at_…
	// (slice 4 plan, section 2; ruling 34).
	PatternAttachmentID  = `^at_[0-9A-HJKMNP-TV-Z]{26}$`
	PatternAttachmentRef = `^attachment:at_[0-9A-HJKMNP-TV-Z]{26}$`
	// PatternName is a name a person chooses for a template's key or a
	// workspace lint rule's id: lower-case letters, digits and "-",
	// starting with a letter, at most 40.
	PatternName = `^[a-z][a-z0-9-]{0,39}$`
	// PatternLintRuleID and PatternLintAllowID are a workspace lint rule's
	// and an allow entry's ids.
	PatternLintRuleID  = `^lr_[0-9A-HJKMNP-TV-Z]{26}$`
	PatternLintAllowID = `^la_[0-9A-HJKMNP-TV-Z]{26}$`
	// PatternLintRuleRef is lint_rule.get's id: a workspace rule's id, or
	// one of Baton's defaults by its rule id.
	PatternLintRuleRef = `^(lr_[0-9A-HJKMNP-TV-Z]{26}|[a-z][a-z0-9-]{0,39})$`
	// PatternFieldPath is a redaction target's field: a dotted path of at
	// most 8 names, each with an optional [index], such as
	// options[1].images[2].caption.
	PatternFieldPath = `^[a-z_][a-z0-9_]{0,39}(\[[0-9]{1,3}\])?(\.[a-z_][a-z0-9_]{0,39}(\[[0-9]{1,3}\])?){0,7}$`
	// PatternVersionNumber is a template version named in a query: 0, a
	// seed's, or a positive number.
	PatternVersionNumber = `^(0|[1-9][0-9]{0,8})$`
	// PatternCheckGroup is a Check line's group id (R403): g, its
	// workspace's number, its situation and its agent's id.
	PatternCheckGroup = `^g[0-9]{1,19}[.][a-z_]{1,32}[.][A-Za-z0-9_]{1,40}$`
	// PatternFinishedID is a Finished row's id (BAT-249): e, its
	// workspace's number, and the sequence number of the event that
	// satisfied its approval wait.
	PatternFinishedID = `^e[0-9]{1,19}[.][0-9]{1,19}$`
	// PatternFingerprint is an error's fingerprint: 16 lower-case hex
	// characters of its signature's SHA-256 (find-step plan, section 4).
	PatternFingerprint = `^[0-9a-f]{16}$`
	// PatternCommit is a commit a ticket's signals name: 7 to 40
	// lower-case hex characters, so one commit is one signal value.
	PatternCommit = `^[0-9a-f]{7,40}$`
	// PatternUnsureTo is the config's assign.unsure_to: a role, or none
	// (BAT-225).
	PatternUnsureTo = `^(role:[A-Za-z0-9][A-Za-z0-9._-]{0,39}|none)$`
)

// Patterns lists every pattern above, for TestPatternsMatchTags.
var Patterns = []string{PatternKey, PatternWorkspace, PatternTicket, PatternHandle, PatternLabel,
	PatternSectionID, PatternSectionRef, PatternCommentID, PatternAskID,
	PatternConnectionID, PatternSessionID, PatternCredentialID, PatternInstallID, PatternVersion,
	PatternEntryID, PatternRevision, PatternURL, PatternAddressee,
	PatternDecision, PatternOptionKey, PatternBatchKey, PatternManyKey, PatternDelegate, PatternWaitingOn, PatternArcFilter, PatternItemOwner, PatternItemOwnerFilter,
	PatternProposal, PatternEnrolmentRequestID, PatternGrantID, PatternWorkspaceGrantID, PatternKeyPrefix, PatternUserCode,
	PatternWaitID, PatternItemID, PatternLinkID, PatternLinkRef, PatternEventCursor, PatternFragment,
	PatternAttachmentID, PatternAttachmentRef, PatternName, PatternLintRuleID, PatternLintAllowID, PatternLintRuleRef,
	PatternFieldPath, PatternVersionNumber, PatternDigestSince, PatternClaimID, PatternViewID, PatternDate, PatternArcPlace, PatternCheckGroup, PatternFinishedID,
	PatternFingerprint, PatternCommit, PatternUnsureTo, PatternNeedsSince, PatternEpoch, PatternPlaceMark}

// PatternClaimID and PatternViewID are a claim's and a saved view's ids
// (slice 3 plan, sections 2 and 3).
const (
	PatternClaimID = `^c_[0-9A-HJKMNP-TV-Z]{26}$`
	PatternViewID  = `^v_[0-9A-HJKMNP-TV-Z]{26}$`
)

// PatternDate is a calendar date, YYYY-MM-DD: the focus document's
// release date (arcs plan, section 2).
const PatternDate = `^[0-9]{4}-[0-9]{2}-[0-9]{2}$`

// PatternArcPlace is ticket.transition's place: now with a rank, next or
// later (arcs plan, section 2). One short string, not an object, so that
// ticket.transition's schema refusal still names every field within the
// 1.5 KB envelope (R218); the rank's range, 1 to ArcPlaceRankMax without
// a leading zero, is checked in code with the same refusal.
const PatternArcPlace = `^(now:\d{1,2}|next|later)$`

// ArcPlaceRankMax is the highest rank place's now:<rank> takes, as many
// as Now holds at most (focus.change's now_max).
const ArcPlaceRankMax = 20

// PatternDigestSince is digest.get's since: each workspace's window start,
// as a place (Place), for at most 10 workspaces (slice 2d plan, section 2).
const PatternDigestSince = `^[A-Z][A-Z0-9]{1,9}:[0-9]{1,18}(-[0-9a-f]{8})?(,[A-Z][A-Z0-9]{1,9}:[0-9]{1,18}(-[0-9a-f]{8})?){0,9}$`

// PatternNeedsSince is needs.get's since: session, or each workspace's
// place in its events (Place; BAT-240); PatternEpoch is the server's
// epoch, as an answer gave it.
const (
	PatternNeedsSince = `^(session|[A-Z][A-Z0-9]{1,9}:[0-9]{1,18}(-[0-9a-f]{8})?(,[A-Z][A-Z0-9]{1,9}:[0-9]{1,18}(-[0-9a-f]{8})?)*)$`
	PatternEpoch      = `^[A-Za-z0-9_-]+$`
	// PatternPlaceMark is event.read's mark: a place's (Place).
	PatternPlaceMark = `^[0-9a-f]{8}$`
)

// Confidence tags (design 7.8; slice 2a plan, ruling 11): a verified tag
// needs evidence (I19, 422 evidence_required).
const (
	ConfidenceVerified = "verified"
	ConfidenceInferred = "inferred"
	ConfidenceAssumed  = "assumed"
	// ConfidenceNone, sent as a summary edit's status_confidence, clears
	// the status's tag; no stored tag is ever "none".
	ConfidenceNone = "none"
)

// EvidenceRef is one piece of evidence: a web address, an entry of the
// same ticket, or an attachment of the same workspace. Exactly one of url,
// entry and attachment is given; an entry that is unknown, or another
// ticket's, and an attachment that is unknown, another workspace's,
// redacted or withdrawn, get 422 invalid_reference.
type EvidenceRef struct {
	URL string `json:"url,omitempty" lint:"text" maxLength:"1000" pattern:"^https?://[!-~]+$" doc:"A web address: http or https, at most 1,000 characters" example:"https://ci.example.org/runs/8812"`
	// URLKind says what the address is, when it is one of the kinds a link
	// can be (design 2).
	URLKind string `json:"url_kind,omitempty" lint:"identifier" enum:"pull_request,commit,branch,build,ci_run" doc:"What the address is: pull_request, commit, branch, build or ci_run"`
	Entry   string `json:"entry,omitempty" lint:"identifier" pattern:"^e_[0-9A-HJKMNP-TV-Z]{26}$" doc:"An entry of the same ticket" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	// Attachment is an attachment of the same workspace (slice 4 plan,
	// section 2), which satisfies a verified tag as a web address or an
	// entry does (I19).
	Attachment string `json:"attachment,omitempty" lint:"identifier" pattern:"^at_[0-9A-HJKMNP-TV-Z]{26}$" doc:"An attachment of the same workspace" example:"at_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
}

// Actor is who made a change, as its event recorded them at write time
// (design 3, I4): later renames of a handle or a host label never change it.
// A compact actor (a version conflict's events_since, the feed's compact
// events) keeps handle, kind, credential, role, host_label and session.
type Actor struct {
	// ID is the person's or agent's id.
	ID     string `json:"id,omitempty" doc:"The person's or agent's id" example:"a_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Handle string `json:"handle,omitempty" doc:"The actor's handle at write time" example:"impl-1"`
	Kind   string `json:"kind,omitempty" enum:"human,agent,system" doc:"human, agent or system"`
	// Credential is the credential kind: web_session, session_token,
	// connection_token, personal_token, setup_link, invitation,
	// password_reset, enrolment_code, system or seed.
	Credential   string `json:"credential,omitempty" doc:"The credential kind, such as web_session or session_token" example:"session_token"`
	CredentialID string `json:"credential_id,omitempty" doc:"The credential's id"`
	Connection   string `json:"connection,omitempty" doc:"The connection's id"`
	HostLabel    string `json:"host_label,omitempty" doc:"The connection's host label at write time" example:"box-b"`
	// HostLabelReported marks a host label the client reported rather than
	// one an admin enrolled: a human CLI session's ("lead via token on
	// box-d").
	HostLabelReported bool   `json:"host_label_reported,omitempty" doc:"The host label was reported by the client, not enrolled"`
	Session           string `json:"session,omitempty" doc:"The session's id" example:"s_01JA6Z3E4M7Q8R2S5T6V7W7K2F"`
	Role              string `json:"role,omitempty" doc:"The acting role in the event's workspace" example:"implementer"`
	// Roles are a human's role labels in the event's workspace at write
	// time: humans act with all their labels.
	Roles          []string `json:"roles,omitempty" doc:"A human's role labels in the event's workspace at write time" example:"[\"owner\"]"`
	Responsible    string   `json:"responsible,omitempty" doc:"The connection's responsible human" example:"lead"`
	Client         string   `json:"client,omitempty" doc:"The client, as it reported itself" example:"cli"`
	Model          string   `json:"model,omitempty" doc:"The model, as the client reported it"`
	Harness        string   `json:"harness,omitempty" doc:"The harness, as the client reported it"`
	HarnessVersion string   `json:"harness_version,omitempty" doc:"The harness version, as the client reported it"`
}

// Changed is the last change to an object: when, at which event, and by
// whom ("changed 4 min ago by impl-1 on box-b").
type Changed struct {
	At  int64 `json:"at" doc:"When, in UTC milliseconds"`
	Seq int64 `json:"seq" doc:"The event's sequence number in its workspace"`
	By  Actor `json:"by"`
}

// LastUse is when and from where a credential was last used, including uses
// not yet flushed from memory (appendix E2).
type LastUse struct {
	At        int64  `json:"at" doc:"When, in UTC milliseconds"`
	Address   string `json:"address,omitempty" doc:"The client address" example:"192.0.2.10"`
	InstallID string `json:"install_id,omitempty" doc:"The install id the client reported"`
}

// Membership is a person's or an agent's place in one workspace.
type Membership struct {
	Workspace string   `json:"workspace" doc:"The workspace key" example:"PA"`
	Name      string   `json:"name,omitempty" doc:"The workspace name" example:"Project A"`
	Access    string   `json:"access" enum:"admin,member,viewer,agent" doc:"admin, member, viewer or agent"`
	Arcs      string   `json:"arcs,omitempty" enum:"propose,edit" doc:"In auth.session, auth.login and workspace.get: the person's arcs permission there, propose (propose only) or edit, an admin's edit; absent for none"`
	Roles     []string `json:"roles" doc:"The role labels held there" example:"[\"owner\"]"`
}

// PersonRef names a person in an acknowledgement.
type PersonRef struct {
	Handle  string `json:"handle" example:"lead"`
	Version int64  `json:"version"`
}

// SessionEnded is a session that ended, in an acknowledgement.
type SessionEnded struct {
	ID string `json:"id" example:"s_01JA6Z3E4M7Q8R2S5T6V7W7K2F"`
	// EndReason is ended, revoked, connection_revoked, token_revoked,
	// actor_disabled, scopes_narrowed, unseen or expired (plan section
	// 4; ruling R82d).
	EndReason string `json:"end_reason" doc:"Why the session ended" example:"ended"`
}
