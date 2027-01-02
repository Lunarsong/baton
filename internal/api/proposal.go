package api

import (
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/workflow"
)

// Proposals of admin operations (follow-up plan, section 2 and rulings 5
// to 8): an enrolled agent proposes an admin operation, and a human
// approves exactly what was shown, by sending the operation itself on the
// web with "proposal": "PA-P7" and the body as proposed. A proposal writes
// nothing but itself. Its key names its workspace's stream, as a
// decision's does (ruling R40): a workspace operation's proposal lives in
// that workspace; an instance operation's in one of the proposer's
// workspaces (for a connection, one the connection lists).

// The operations an agent may propose (follow-up plan, section 4): the
// admin operations, item.update (BAT-65), and focus.change (arcs plan,
// section 2; R218). A body
// giving admin access or the operator flag is 422 not_proposable.
const ProposableOperations = "agent.create,workspace.create,member.add,member.update,member.remove,connection.add,connection.update,connection.revoke,config.change,template.edit,lint_allow.add,item.update,ticket.transition,focus.change,arcs.move"

// proposal.create

// ProposalCreateIn proposes an admin operation in a workspace.
type ProposalCreateIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The operation's workspace; for an instance operation, one of the proposer's (for a connection, one it lists)" example:"PA"`
	Body ProposalCreateBody
}

// ProposedOperation, ProposedBody and WithoutProposedBody let the lint read
// a proposed body as its operation's own input, each string under its own
// class: a proposed allow entry's pattern is exempt by type as the
// operation's is (appendix D3).
func (in *ProposalCreateIn) ProposedOperation() string { return in.Body.Operation }

func (in *ProposalCreateIn) ProposedBody() map[string]any { return in.Body.Body }

func (in *ProposalCreateIn) WithoutProposedBody() any {
	c := *in
	c.Body.Body = nil
	return &c
}

// InputScope is proposal.create's token scope, read from the operation it
// proposes (registry.ScopedInput; R256): a focus.change proposal needs the
// arcs permission at propose only or above (arcs_propose, which arcs and
// arcs_approve imply), not propose; every other operation needs propose.
func (in *ProposalCreateIn) InputScope(declared registry.Scope) (registry.Scope, string) {
	if need := ProposalScope(in.Body.Operation); need != registry.Propose {
		return need, "proposal.create of " + in.Body.Operation
	}
	return declared, "proposal.create"
}

// ProposalScope is the token scope a proposal of operation op needs: to
// create it, and to withdraw or collect it (R256, R257): arcs_propose for
// focus.change, write for doc.save (design documents, section 2), propose
// for every other operation. internal/proposal's approval table agrees.
func ProposalScope(op string) registry.Scope {
	switch op {
	case "focus.change":
		return registry.ArcsPropose
	case "doc.save":
		return registry.Write
	}
	return registry.Propose
}

// ProposalCreateBody is the operation as the approver will send it.
type ProposalCreateBody struct {
	IdempotencyKey string `json:"idempotency_key" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Required: a stable key naming the intent" example:"PA:propose:workflow-review-state"`
	Operation      string `json:"operation" lint:"identifier" enum:"agent.create,workspace.create,member.add,member.update,member.remove,connection.add,connection.update,connection.revoke,config.change,template.edit,lint_allow.add,item.update,ticket.transition,focus.change,arcs.move" doc:"The operation proposed" example:"config.change"`
	// Params are the operation's path parameters (ws, handle, id); its ws
	// is this proposal's workspace.
	Params map[string]string `json:"params,omitempty" lint:"text" maxProperties:"4" doc:"The operation's path parameters by name: ws, handle, id or key" example:"{\"ws\":\"PA\"}"`
	// Body passes the operation's schema and lint, and config.validate for
	// a config (422 config_invalid).
	Body   map[string]any `json:"body" lint:"json" doc:"The operation's body, without proposal and idempotency_key; every string inside is linted"`
	Reason string         `json:"reason" lint:"text" minLength:"1" maxLength:"1000" doc:"Why, as plain text: at most 1,000 characters" example:"Reviews need their own column."`
}

// ProposalCreateOut acknowledges the proposal (at most 200 bytes).
type ProposalCreateOut struct {
	Proposal ProposalRef `json:"proposal"`
	EventSeq int64       `json:"event_seq"`
}

// ProposalRef names a proposal in an acknowledgement.
type ProposalRef struct {
	Key     string `json:"key" example:"PA-P7"`
	Version int64  `json:"version"`
}

// proposal.list

// ProposalListIn lists proposals: on the web, those the caller may
// approve; for a session, its actor's. A page holds up to limit rows
// or 8 KB, whichever comes first (appendix C2).
type ProposalListIn struct {
	Workspace string `query:"workspace" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"Only this workspace's"`
	State     string `query:"state" enum:"pending,approved,denied,withdrawn,expired" doc:"Only proposals in this state; pending when absent"`
	Cursor    string `query:"cursor" maxLength:"512" doc:"The next_cursor of the previous page"`
	Limit     int    `query:"limit" minimum:"1" maximum:"200" default:"20" doc:"At most this many rows; a page also stops at 8 KB, keeping at least one row, and then carries next_cursor"`
	// Archived lists the archived workspaces' proposals instead (R367):
	// an operator's alone; anyone else's list is then empty.
	Archived bool `query:"archived" doc:"The archived workspaces' proposals instead of the live ones'; an operator's, in a web session; anyone else's list is then empty"`
}

// ProposalListOut is one page, soonest expiry first.
type ProposalListOut struct {
	Proposals  []ProposalRow `json:"proposals"`
	NextCursor string        `json:"next_cursor,omitempty" doc:"Absent on the last page"`
	Total      int           `json:"total"`
}

// ProposalRow is a proposal as proposal.list lists it, at most 360 bytes.
type ProposalRow struct {
	Key       string `json:"key" example:"PA-P7"`
	Operation string `json:"operation" example:"config.change"`
	// What is a line saying what it does, cut to fit the row.
	What string `json:"what" doc:"What approving it does, in a line" example:"Add the state review to PA's workflow"`
	// Reason and Title let a row say a move whole (R244): why, and the
	// title of the ticket it moves; each is cut before What.
	Reason string `json:"reason,omitempty" doc:"Why, as the proposer wrote it; cut to fit the row" example:"Reviews need their own column."`
	Title  string `json:"title,omitempty" doc:"For a ticket's move: the ticket's title; cut to fit the row" example:"Login fails on Safari"`
	// Doc links a document's edit to its review, at
	// /w/{ws}/docs/{doc}?proposal={key} on the web.
	Doc      string `json:"doc,omitempty" doc:"For a document's edit (doc.save): the document's key; never cut" example:"PA-40"`
	Proposer string `json:"proposer" doc:"The proposer's handle" example:"coord-1"`
	State    string `json:"state" enum:"pending,approved,denied,withdrawn,expired"`
	Stale    bool   `json:"stale,omitempty" doc:"The object it changes has moved since it was proposed, so approving it applies nothing"`
	// ProposerGone says a pending proposal can no longer be approved: its
	// proposer is disabled, no longer a member of its workspace, or holds
	// no live connection that may propose it (finding r-09; R256).
	ProposerGone bool `json:"proposer_gone,omitempty" doc:"Its proposer is disabled, no longer a member here, or has no live connection that may propose it (with propose; for focus.change, an arcs level; for doc.save, write), so it cannot be approved; deny it"`
	// Redacted says a pending proposal can only be denied: a redaction took
	// words out of its body, so no approval is of what it proposed (BAT-329).
	Redacted bool `json:"redacted,omitempty" doc:"Its body was redacted after it was proposed, so it cannot be approved, though may_approve can be true; deny it"`
	// ApproverGone says no one can approve a pending proposal of a new
	// workspace: the person it names as admin may no longer (BAT-4).
	ApproverGone bool `json:"approver_gone,omitempty" doc:"For workspace.create: the person it names as admin, who alone approves it, no longer runs this server, is disabled or has left the proposal's workspace, so no one can approve it; deny or withdraw it, and propose it again naming another"`
	// MayApprove says the caller may approve a pending proposal, by the
	// rule its approval runs (R281).
	MayApprove bool `json:"may_approve,omitempty" doc:"You may approve it: it is pending and you pass its approval's access rules, an arcs level's change among them; absent otherwise"`
	// LowersFloor says a pending config change, not stale, lowers the
	// human-only floor: an admin approves it alone, on its own page (R444,
	// R445).
	LowersFloor bool  `json:"lowers_floor,omitempty" doc:"A pending config change, not stale, that lowers the human-only floor of the workflow or the arc workflow: an admin approves it alone, on the web, never in a batch; proposal.get lists what it lowers"`
	ProposedAt  int64 `json:"proposed_at"`
	ExpiresAt   int64 `json:"expires_at" doc:"7 days after the proposal"`
	Version     int64 `json:"version"`
	Truncated   bool  `json:"truncated,omitempty" doc:"Cut to fit 360 bytes; proposal.get returns it whole"`
}

// proposal.get

// ProposalGetIn reads one proposal: its card, at most 8 KB, or whole with
// full=true.
type ProposalGetIn struct {
	Key  string `path:"key" pattern:"^[A-Z][A-Z0-9]{1,9}-P[1-9][0-9]{0,17}$" doc:"The proposal key" example:"PA-P7"`
	Full bool   `query:"full" doc:"The body and diff whole, and every change in 64 KB, past the card's 8 KB"`
}

// ProposalGetOut is the proposal's card. Never cut: the operation, the
// proposer, what it does and its state. The body to 6 KB, and the changes
// and the diff to 40 each, counted under omitted.
type ProposalGetOut struct {
	Proposal ProposalView `json:"proposal"`
}

// ProposalView is one proposal.
type ProposalView struct {
	Key       string `json:"key" example:"PA-P7"`
	Operation string `json:"operation" example:"config.change"`
	What      string `json:"what" doc:"What approving it does, in a line" example:"Add the state review to PA's workflow"`
	// Title is the title of the ticket a move's proposal moves (R244).
	Title  string            `json:"title,omitempty" doc:"For a ticket's move: the ticket's title" example:"Login fails on Safari"`
	Params map[string]string `json:"params" example:"{\"ws\":\"PA\"}"`
	// Body is the body an approval sends, byte for byte as canonical JSON;
	// BodyHash is its hash with the params (core.ProposalHash).
	Body     any    `json:"body" doc:"The body an approval sends, without proposal and idempotency_key; cut to 6 KB in the card"`
	BodyHash string `json:"body_hash" doc:"SHA-256 of the params and body, hexadecimal"`
	Reason   string `json:"reason" doc:"Plain text, as typed"`
	State    string `json:"state" enum:"pending,approved,denied,withdrawn,expired"`
	// Changes is a config change's changes as its review lists them, against
	// the config in force (BAT-298).
	Changes []workflow.Change `json:"changes,omitempty" doc:"What a config change changes, against the config in force, each state and move by its key, as config.validate lists the same config's changes; at most 40 in the card, and none once it is approved"`
	// Diff is the same changes value by value, a list's entries by position.
	Diff []ConfigDiff `json:"diff,omitempty" doc:"A config change's changed values, each by its path in the config, a list's entries by position, against the config in force, none once it is approved; at most 40 in the card. changes says the same by state and move"`
	// Lowers is each way a pending config change lowers the human-only
	// floor in force, in the floor check's own words (R444); none when
	// stale (R445).
	Lowers []string `json:"lowers,omitempty" doc:"For a pending config change, not stale: each human-only rule it lowers, in plain words naming states by their labels, before and after, as config.validate's floor_lowered warnings say them; an admin approves it alone, on the web" example:"[\"Agents may now move a ticket from Backlog to Won't fix. Only people could before.\"]"`
	// Arcs are an arcs.move proposal's moves, each with its arc's title
	// and states, for the approver's list.
	Arcs []ProposalArc `json:"arcs,omitempty" doc:"For arcs.move: each move in order, with its arc's title, the state it leaves and the state it enters by their labels"`
	// WorkspaceFacts is what a new workspace's approver needs to know of
	// the workspaces that exist: an operator's alone, since it tells which
	// keys are used.
	WorkspaceFacts *WorkspaceFacts `json:"workspace_facts,omitempty" doc:"For a pending workspace.create: whether its key is used, a workspace it could be taken for, and whether its proposer can still join as it says; shown to an operator in a web session alone"`
	// Stale says the object has moved since the proposal: approving it
	// applies nothing (its expected_version is stale).
	Stale bool `json:"stale,omitempty" doc:"The object has moved since; approving it applies nothing"`
	// ProposerGone: see ProposalRow.
	ProposerGone bool `json:"proposer_gone,omitempty" doc:"Its proposer is disabled, no longer a member here, or has no live connection that may propose it (with propose; for focus.change, an arcs level; for doc.save, write), so it cannot be approved; deny it"`
	// Redacted: see ProposalRow.
	Redacted bool `json:"redacted,omitempty" doc:"Its body was redacted after it was proposed, so it cannot be approved, though may_approve can be true; deny it"`
	// ApproverGone: see ProposalRow.
	ApproverGone bool `json:"approver_gone,omitempty" doc:"For workspace.create: the person it names as admin, who alone approves it, no longer runs this server, is disabled or has left the proposal's workspace, so no one can approve it; deny or withdraw it, and propose it again naming another"`
	// MayApprove: see ProposalRow.
	MayApprove bool     `json:"may_approve,omitempty" doc:"You may approve it: it is pending and you pass its approval's access rules, an arcs level's change among them; absent otherwise"`
	Proposed   Changed  `json:"proposed" doc:"When, at which event, and by whom: the proposer's identity as at write time"`
	ExpiresAt  int64    `json:"expires_at"`
	Decided    *Changed `json:"decided,omitempty" doc:"Who approved, denied or withdrew it, and when"`
	DenyReason string   `json:"deny_reason,omitempty"`
	// ResultSeq is the approval's event; CollectedAt when a connection's code
	// was collected.
	ResultSeq   int64            `json:"result_seq,omitempty" doc:"The approval's event, in the operation's stream"`
	CollectedAt int64            `json:"collected_at,omitempty" doc:"When the proposer collected the connection's enrolment code"`
	Omitted     *ProposalOmitted `json:"omitted,omitempty" doc:"What the card left out, counted"`
	Version     int64            `json:"version"`
	Truncated   bool             `json:"truncated,omitempty" doc:"Cut to fit 8 KB; full=true returns it whole"`
}

// WorkspaceFacts compares a proposed workspace with every workspace the
// server has, archived ones included.
type WorkspaceFacts struct {
	KeyInUse    bool           `json:"key_in_use" doc:"A workspace has this key, so approving fails: deny it, naming another key"`
	LooksLike   *WorkspaceLike `json:"looks_like,omitempty" doc:"A workspace it could be taken for; absent when there is none, or when its key is used"`
	JoinChanged bool           `json:"join_changed,omitempty" doc:"The connection its proposer would join over holds other scopes than join.scopes by now, was revoked, has expired or was taken out of the proposal's workspace, so approving fails: deny it"`
}

// WorkspaceLike is a workspace a proposed one could be taken for: by its
// key (O for 0, I for 1, S for 5, B for 8 or Z for 2; or in keys of four
// characters or more, one character changed, added or left out), or by its
// name.
type WorkspaceLike struct {
	Key      string `json:"key" example:"P8"`
	Name     string `json:"name" example:"Project 8"`
	SameName bool   `json:"same_name,omitempty" doc:"It has the same name, letter case and spacing aside"`
}

// ProposalOmitted counts what a proposal's card left out (follow-up plan,
// section 5; finding r-32): the changes and the diff's past 40 or past its
// 8 KB, the values cut to 200 characters, and the body's bytes when it was
// left out whole.
type ProposalOmitted struct {
	DiffChanges   int `json:"diff_changes,omitempty" doc:"Changes of the diff left out"`
	Changes       int `json:"changes,omitempty" doc:"Changes left out of changes"`
	DiffValuesCut int `json:"diff_values_cut,omitempty" doc:"Diff values cut to 200 characters"`
	BodyBytes     int `json:"body_bytes,omitempty" doc:"The body's bytes, when the card left it out"`
}

// ConfigDiff is one change of a proposed config: its path, and the value
// before and after (absent when added or removed).
type ConfigDiff struct {
	Path   string `json:"path" example:"workflow.states[3]"`
	Before any    `json:"before,omitempty"`
	After  any    `json:"after,omitempty"`
}

// proposal.withdraw

// ProposalWithdrawIn withdraws a proposal, as its proposer.
type ProposalWithdrawIn struct {
	Key  string `path:"key" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-P[1-9][0-9]{0,17}$" doc:"The proposal key" example:"PA-P7"`
	Body ProposalWithdrawBody
}

// ScopeOnLoad marks proposal.withdraw's token scope as its proposal's
// create's (registry.LoadScopedInput; R257): the handler checks
// ProposalScope of the proposal's operation once it has read it.
func (*ProposalWithdrawIn) ScopeOnLoad() {}

// ProposalWithdrawBody holds the version and an optional reason.
type ProposalWithdrawBody struct {
	IdempotencyKey  string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	ExpectedVersion *int64 `json:"expected_version,omitempty" minimum:"1" doc:"The proposal's version as last read; required (428 without it)"`
	Reason          string `json:"reason,omitempty" lint:"text" maxLength:"300"`
}

// ProposalWithdrawOut acknowledges the withdrawal.
type ProposalWithdrawOut struct {
	Proposal ProposalRef `json:"proposal"`
	EventSeq int64       `json:"event_seq"`
}

// proposal.deny

// ProposalDenyIn denies a proposal, as a human on the web who could
// approve it, with a reason.
type ProposalDenyIn struct {
	Key  string `path:"key" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-P[1-9][0-9]{0,17}$" doc:"The proposal key" example:"PA-P7"`
	Body ProposalDenyBody
}

// ProposalDenyBody holds the reason.
type ProposalDenyBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	Reason         string `json:"reason" lint:"text" minLength:"1" maxLength:"300" example:"Not before the release"`
}

// ProposalDenyOut acknowledges the denial.
type ProposalDenyOut struct {
	Proposal ProposalRef `json:"proposal"`
	EventSeq int64       `json:"event_seq"`
}

// proposal.collect

// ProposalCollectIn collects an approved connection.add proposal's enrolment
// code, once, within an hour of the approval, as the proposer's session:
// the approver never sees it (follow-up plan, ruling 7).
type ProposalCollectIn struct {
	Key  string `path:"key" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-P[1-9][0-9]{0,17}$" doc:"The proposal key" example:"PA-P7"`
	Body ProposalCollectBody
}

// ScopeOnLoad marks proposal.collect's token scope as its proposal's
// create's (registry.LoadScopedInput; R257): the handler checks
// ProposalScope of the proposal's operation once it has read it.
func (*ProposalCollectIn) ScopeOnLoad() {}

// ProposalCollectBody may carry a key; a keyed replay withholds the code.
type ProposalCollectBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once; a keyed replay withholds the code and command"`
}

// ProposalCollectOut holds the code and command, shown once (at most 1 KB).
type ProposalCollectOut struct {
	Connection    ConnectionRef `json:"connection"`
	EnrolmentCode string        `json:"enrolment_code" secret:"true" doc:"Shown once: single use, valid 15 minutes, void after 5 failed attempts"`
	EnrollCommand string        `json:"enroll_command" secret:"true" doc:"Shown once: the baton enroll command to run on the host"`
	CodeExpiresAt int64         `json:"code_expires_at"`
	EventSeq      int64         `json:"event_seq"`
}

// The approval of a proposal is the proposed operation itself, with the
// "proposal" member (registry.Spec.Proposable): each proposable input
// implements core.ProposalInput below, its ProposalBody leaving out the
// proposal and idempotency_key members, which the proposal's hash does not
// cover.

func (in *AgentCreateIn) ProposalKey() string { return in.Body.Proposal }

// ProposalBody leaves out confirm, as connection.add's does.
func (in *AgentCreateIn) ProposalBody() any {
	b := in.Body
	b.Proposal, b.IdempotencyKey, b.Confirm = "", "", nil
	return b
}

// NotProposable refuses an agent.create for a workspace: only a person
// makes the account and its membership in one write. An agent proposes the
// account, then member.add.
func (in *AgentCreateIn) NotProposable() *problem.Problem {
	if in.Body.Workspace == "" && len(in.Body.Roles) == 0 {
		return nil
	}
	p := problem.NotProposable("A proposal of agent.create makes an account alone, in no workspace; propose member.add for the workspace.")
	p.Field = "body.workspace"
	return p
}

func (in *WorkspaceCreateIn) ProposalKey() string { return in.Body.Proposal }

func (in *WorkspaceCreateIn) ProposalBody() any {
	b := in.Body
	b.Proposal, b.IdempotencyKey = "", ""
	return b
}

func (in *MemberAddIn) ProposalKey() string { return in.Body.Proposal }

func (in *MemberAddIn) ProposalBody() any {
	b := in.Body
	b.Proposal, b.IdempotencyKey = "", ""
	return b
}

// NotProposable refuses a member.add no proposal may carry (R380): admin
// access, or a person as a member, since an agent proposes agent members
// only. It reads the body alone, so a proposal tells nothing of which
// handles exist or are human (finding r-24). proposal.create refuses with
// it, and a human-only refusal offers no proposal for such a body.
func (in *MemberAddIn) NotProposable() *problem.Problem {
	switch {
	case in.Body.Access == "admin":
		return problem.NotProposable("No proposal may give admin access; an admin adds an admin directly.")
	case in.Body.Access != "agent":
		p := problem.NotProposable("A member.add proposal adds an agent member only (access agent); an admin adds a human directly.")
		p.Field = "body.access"
		return p
	}
	return nil
}

func (in *MemberUpdateIn) ProposalKey() string { return in.Body.Proposal }

// NotProposable refuses a member.update no proposal may carry, one to
// admin access (R380), as MemberAddIn's does.
func (in *MemberUpdateIn) NotProposable() *problem.Problem {
	if in.Body.Access == "admin" {
		return problem.NotProposable("No proposal may give admin access; an admin makes an admin directly.")
	}
	return nil
}

func (in *MemberUpdateIn) ProposalBody() any {
	b := in.Body
	b.Proposal, b.IdempotencyKey = "", ""
	return b
}

func (in *MemberRemoveIn) ProposalKey() string { return in.Body.Proposal }

func (in *MemberRemoveIn) ProposalBody() any {
	b := in.Body
	b.Proposal, b.IdempotencyKey = "", ""
	return b
}

func (in *ConnectionAddIn) ProposalKey() string { return in.Body.Proposal }

// ProposalBody leaves out confirm too: the approver confirms the powers
// on approval (R95(a)), so a proposal's body and hash never hold it.
func (in *ConnectionAddIn) ProposalBody() any {
	b := in.Body
	b.Proposal, b.IdempotencyKey, b.Confirm = "", "", nil
	return b
}

func (in *ConnectionUpdateIn) ProposalKey() string { return in.Body.Proposal }

// ProposalBody leaves out confirm, as connection.add's does.
func (in *ConnectionUpdateIn) ProposalBody() any {
	b := in.Body
	b.Proposal, b.IdempotencyKey, b.Confirm = "", "", nil
	return b
}

func (in *ConnectionRevokeIn) ProposalKey() string { return in.Body.Proposal }

func (in *ConnectionRevokeIn) ProposalBody() any {
	b := in.Body
	b.Proposal, b.IdempotencyKey = "", ""
	return b
}

func (in *ConfigChangeIn) ProposalKey() string { return in.Body.Proposal }

func (in *ConfigChangeIn) ProposalBody() any {
	b := in.Body
	b.Proposal, b.IdempotencyKey = "", ""
	return b
}

// ProposalArc is one move of an arcs.move proposal, as its approver reads
// it.
type ProposalArc struct {
	Key   string `json:"key" example:"PA-7"`
	Title string `json:"title" doc:"The arc's title, cut to 120 characters; empty for a key the workspace holds no longer" example:"Seats for four"`
	From  string `json:"from,omitempty" doc:"The state the arc stands in, by its label; once approved, the state it stood in when approved; absent while pending once it has moved since" example:"Idea"`
	To    string `json:"to" doc:"The state the move enters, by its label" example:"To shape"`
	Moved bool   `json:"moved,omitempty" doc:"While the proposal is pending: the arc has moved since the version the move expects, so approving applies nothing to it. Absent once decided; outcome says what an approval did"`
	// Outcome, Code and Detail are what the approval did of the move.
	Outcome string `json:"outcome,omitempty" enum:"made,skipped,refused" doc:"Once approved: made, skipped (its approver unticked it) or refused (code and detail say why)" example:"made"`
	Code    string `json:"code,omitempty" doc:"For a refused move: the code ticket.transition would have answered alone" example:"version_conflict"`
	Detail  string `json:"detail,omitempty" doc:"For a refused move: why, cut to 200 characters"`
}
