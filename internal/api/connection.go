package api

import "baton/internal/workflow"

// PeopleSeeProjects is workflow.PeopleSeeProjects, the sentence the guide at
// /agents and the API's description say once (R457).
const PeopleSeeProjects = workflow.PeopleSeeProjects

// AgentsShapeGuide is workflow.AgentsShapeGuide, the guide at /agents's
// sentence on who makes a project's Shape this (BAT-D32).
const AgentsShapeGuide = workflow.AgentsShapeGuide

// AgentsCoordinatorGuide is workflow.AgentsCoordinatorGuide, the guide at
// /agents's paragraph on what a coordinator may do for people.
const AgentsCoordinatorGuide = workflow.AgentsCoordinatorGuide

// CoordinatorPowerCount is how many coordinator powers there are, for a
// client that says how many of them a workspace has on.
var CoordinatorPowerCount = len(workflow.CoordinatorPowers)

// Connections, enrolment, sessions and tokens (plan section 2, section 4). Each
// of these locks the instance stream; those that end sessions also lock each
// workspace in scope, by ascending id. An enrolment code travels as
// "Authorization: Bearer <code>", as a link does.

// connection.add

// ConnectionAddIn adds a connection for an agent member, the agent named in
// the path. Each power its scopes give (decide, propose, provision) is
// listed in confirm (R95(a)). The reply holds the
// enrolment code and the `baton enroll` command, shown once.
type ConnectionAddIn struct {
	Handle string `path:"handle" lint:"text" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" doc:"The agent, a member of every listed workspace" example:"impl-1"`
	Body   ConnectionAddBody
}

// ConnectionAddBody describes the connection.
type ConnectionAddBody struct {
	IdempotencyKey string   `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once; a keyed replay withholds the code and command"`
	Proposal       string   `json:"proposal,omitempty" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-P[1-9][0-9]{0,17}$" doc:"Approves this proposal: the body must be the one proposed (422 proposal_mismatch)" example:"PA-P7"`
	HostLabel      string   `json:"host_label" lint:"text" minLength:"1" maxLength:"40" pattern:"^[A-Za-z0-9][A-Za-z0-9._-]{0,39}$" doc:"The label baton enroll must be given on that host; never defaulted from its host name" example:"box-b"`
	Workspaces     []string `json:"workspaces" lint:"identifier" minItems:"1" maxItems:"50" uniqueItems:"true" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"Workspace keys; the caller must be an admin of each, or an operator" example:"[\"PA\"]"`
	Scopes         []string `json:"scopes" lint:"identifier" minItems:"1" uniqueItems:"true" enum:"read,write,claim,decide,propose,provision,attach,arcs_propose,arcs,arcs_approve" doc:"The connection's permissions: claim takes and holds claims, which write implies; decide answers decisions, propose proposes admin operations, provision uses a provisioning grant, attach uploads and withdraws attachments and imports a document's pictures, and write implies none of these; arcs_propose proposes focus changes, arcs also edits the focus, and arcs_approve also approves arcs, at most one of the three held" example:"[\"read\",\"write\"]"`
	Confirm        []string `json:"confirm,omitempty" lint:"identifier" uniqueItems:"true" enum:"decide,propose,provision,arcs_propose,arcs,arcs_approve" doc:"Every power scopes gives, each listed to confirm it; one missing gets 422 confirmation_required" example:"[\"decide\"]"`
	AddressBinding string   `json:"address_binding,omitempty" lint:"identifier" enum:"subnet,exact,off" doc:"How session tokens and the two-address rule compare client addresses; subnet (the same /24 or /64) when absent"`
	Responsible    string   `json:"responsible" lint:"text" minLength:"1" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" doc:"A human member who confirms the connection and is told of its refusals" example:"lead"`
	ExpiresInDays  int      `json:"expires_in_days,omitempty" minimum:"1" maximum:"3650" doc:"Days until its connection token expires; never when absent"`
}

// ConnectionAddOut holds the code and command, shown once.
type ConnectionAddOut struct {
	Connection    ConnectionRef `json:"connection"`
	EnrolmentCode string        `json:"enrolment_code" secret:"true" doc:"Shown once: single use, valid 15 minutes, void after 5 failed attempts"`
	EnrollCommand string        `json:"enroll_command" secret:"true" doc:"Shown once: the baton enroll command to run on the host"`
	CodeExpiresAt int64         `json:"code_expires_at"`
	EventSeq      int64         `json:"event_seq"`
}

// ConnectionRef names a connection in an acknowledgement.
type ConnectionRef struct {
	ID      string `json:"id" example:"c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Version int64  `json:"version"`
}

// connection.list

// ConnectionListIn lists connections: those in the caller's administered
// workspaces for an admin, every one for an operator, and for any human the
// connections it is responsible for (responsible=me). A page holds up to
// limit rows or 8 KB, whichever comes first (appendix C2; slice 1 ruling
// R14).
type ConnectionListIn struct {
	Workspace   string `query:"workspace" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"Only connections listing this workspace"`
	Responsible string `query:"responsible" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" doc:"Only connections this human is responsible for; me for the caller"`
	Agent       string `query:"agent" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" doc:"Only this agent's connections"`
	Cursor      string `query:"cursor" maxLength:"512" doc:"The next_cursor of the previous page"`
	Limit       int    `query:"limit" minimum:"1" maximum:"200" default:"20" doc:"At most this many rows; a page also stops at 8 KB, keeping at least one row, and then carries next_cursor"`
}

// ConnectionListOut is one page of connections, by agent, then host label.
type ConnectionListOut struct {
	Connections []ConnectionRow `json:"connections"`
	NextCursor  string          `json:"next_cursor,omitempty" doc:"Absent on the last page"`
	Total       int             `json:"total" doc:"The connections the caller sees, with these filters"`
}

// ConnectionRowMax is a connection.list row's budget, in bytes (R181,
// R182): the widest row at the write limits after every cut its contract
// allows (revoked, all seven permissions and an arcs level, a 10-character
// workspace key, names at their limits), 424 bytes with a two-digit
// version in the size test on both engines (CMA-G7), plus the four bytes
// that take its version to six digits.
const ConnectionRowMax = 428

// ConnectionRow is a connection as connection.list lists it: a summary of at most
// ConnectionRowMax bytes (appendix C2; R181), with how many live sessions
// it has and the latest of them in brief, never every one. connection.get
// returns the connection whole (ConnectionView): its address binding, token
// expiry, where it was last used from, its whole revoke reason and its
// latest session whole. A row whose long values were cut to fit (the
// workspaces beyond the first, the revoke reason, the names), or that left
// out its latest session or last use, says truncated.
type ConnectionRow struct {
	ID                     string        `json:"id" example:"c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Agent                  string        `json:"agent" example:"impl-1"`
	HostLabel              string        `json:"host_label" example:"box-b"`
	Workspaces             []string      `json:"workspaces" example:"[\"PA\"]" doc:"The workspace keys; only the first of them when workspaces_count is sent"`
	WorkspacesCount        int           `json:"workspaces_count,omitempty" doc:"How many workspaces the connection lists, sent when workspaces lists only the first of them"`
	Scopes                 []string      `json:"scopes" example:"[\"read\",\"write\"]"`
	Responsible            string        `json:"responsible" example:"lead"`
	ResponsibleConfirmedAt int64         `json:"responsible_confirmed_at,omitempty" doc:"When the responsible human confirmed it; absent until then"`
	EnrolledAt             int64         `json:"enrolled_at,omitempty" doc:"Absent while waiting for enrolment"`
	CodeExpiresAt          int64         `json:"code_expires_at,omitempty" doc:"While waiting for enrolment: when the code expires"`
	RevokedAt              int64         `json:"revoked_at,omitempty"`
	RevokeReason           string        `json:"revoke_reason,omitempty" doc:"Cut to 40 bytes; connection.get returns it whole"`
	LastUsedAt             int64         `json:"last_used_at,omitempty" doc:"When its connection token was last used; visible to operators and to admins of a workspace the agent shares (appendix A3)"`
	LiveSessions           int           `json:"live_sessions" doc:"How many live sessions the connection has; session.list with connection= and live=true lists them"`
	WaitingPickup          int           `json:"waiting_pickup,omitempty" doc:"Items addressed to the agent in the connection's workspaces that it has not picked up and that are not yet due: questions, assigned tickets and reviews, and decisions with no deadline"`
	OverduePickup          int           `json:"overdue_pickup,omitempty" doc:"Items addressed to the agent in the connection's workspaces that it did not pick up in time and that are still open: sent on to its person, or its person told"`
	LatestSession          *SessionBrief `json:"latest_session,omitempty" doc:"The live session started last, in brief; absent when none is live, or when the row is cut to fit"`
	Version                int64         `json:"version"`
	Truncated              bool          `json:"truncated,omitempty" doc:"Cut to fit 405 bytes; connection.get returns the connection whole"`
}

// SessionBrief names a session in a connection.list row; session.get returns
// it whole.
type SessionBrief struct {
	ID         string `json:"id" example:"s_01JA6Z3E4M7Q8R2S5T6V7W7K2F"`
	StartedAt  int64  `json:"started_at"`
	ListenedAt int64  `json:"listened_at,omitempty" doc:"When the session last listened: held a long-poll, as baton wait does; absent when it never has"`
}

// ConnectionView is one connection whole, as connection.get returns it, with how
// many live sessions it has and the latest of them; session.list with
// connection= and live=true lists every one.
type ConnectionView struct {
	ID                     string       `json:"id" example:"c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Agent                  string       `json:"agent" example:"impl-1"`
	HostLabel              string       `json:"host_label" example:"box-b"`
	Workspaces             []string     `json:"workspaces" example:"[\"PA\"]" doc:"The workspace keys; only the first of them when workspaces_count is sent"`
	WorkspacesCount        int          `json:"workspaces_count,omitempty" doc:"How many workspaces the connection lists, sent when workspaces lists only the first of them"`
	Scopes                 []string     `json:"scopes" example:"[\"read\",\"write\"]"`
	AddressBinding         string       `json:"address_binding" enum:"subnet,exact,off"`
	Responsible            string       `json:"responsible" example:"lead"`
	ResponsibleConfirmedAt int64        `json:"responsible_confirmed_at,omitempty" doc:"When the responsible human confirmed it; absent until then"`
	EnrolledAt             int64        `json:"enrolled_at,omitempty" doc:"Absent while waiting for enrolment"`
	CodeExpiresAt          int64        `json:"code_expires_at,omitempty" doc:"While waiting for enrolment: when the code expires"`
	ExpiresAt              int64        `json:"expires_at,omitempty"`
	RevokedAt              int64        `json:"revoked_at,omitempty"`
	RevokeReason           string       `json:"revoke_reason,omitempty"`
	LastUse                *LastUse     `json:"last_use,omitempty" doc:"Visible to operators and to admins of a workspace the agent shares (appendix A3)"`
	LiveSessions           int          `json:"live_sessions" doc:"How many live sessions the connection has; session.list with connection= and live=true lists them"`
	WaitingPickup          int          `json:"waiting_pickup,omitempty" doc:"Items addressed to the agent in the connection's workspaces that it has not picked up and that are not yet due: questions, assigned tickets and reviews, and decisions with no deadline"`
	OverduePickup          int          `json:"overdue_pickup,omitempty" doc:"Items addressed to the agent in the connection's workspaces that it did not pick up in time and that are still open: sent on to its person, or its person told"`
	LatestSession          *SessionView `json:"latest_session,omitempty" doc:"The live session started last, never every one; absent when none is live"`
	Version                int64        `json:"version"`
}

// connection.get

// ConnectionGetIn reads one connection whole, as connection.list would list it.
type ConnectionGetIn struct {
	Handle string `path:"handle" lint:"text" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" doc:"The agent the connection is for" example:"impl-1"`
	ID     string `path:"id" lint:"identifier" pattern:"^(c|m)_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The connection's id" example:"c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
}

// ConnectionGetOut is the connection whole, with its latest live session.
type ConnectionGetOut struct {
	Connection ConnectionView `json:"connection"`
}

// connection.reissue_code

// ConnectionReissueCodeIn issues a new enrolment code before enrolment, voiding
// the old one.
type ConnectionReissueCodeIn struct {
	Handle string `path:"handle" lint:"text" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" doc:"The agent the connection is for" example:"impl-1"`
	ID     string `path:"id" lint:"identifier" pattern:"^(c|m)_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The connection's id" example:"c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
}

// ConnectionReissueCodeOut holds the new code and command, shown once.
type ConnectionReissueCodeOut struct {
	Connection    ConnectionRef `json:"connection"`
	EnrolmentCode string        `json:"enrolment_code" secret:"true" doc:"Shown once: single use, valid 15 minutes, void after 5 failed attempts"`
	EnrollCommand string        `json:"enroll_command" secret:"true" doc:"Shown once: the baton enroll command to run on the host"`
	CodeExpiresAt int64         `json:"code_expires_at"`
	EventSeq      int64         `json:"event_seq"`
}

// connection.confirm

// ConnectionConfirmIn is the responsible human confirming a connection.
type ConnectionConfirmIn struct {
	Handle string `path:"handle" lint:"text" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" doc:"The agent the connection is for" example:"impl-1"`
	ID     string `path:"id" lint:"identifier" pattern:"^(c|m)_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The connection's id" example:"c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Body   ConnectionConfirmBody
}

// ConnectionConfirmBody holds the version.
type ConnectionConfirmBody struct {
	IdempotencyKey  string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	ExpectedVersion *int64 `json:"expected_version,omitempty" minimum:"1" doc:"The connection's version as last read; required (428 without it)"`
}

// ConnectionConfirmOut acknowledges the confirmation.
type ConnectionConfirmOut struct {
	Connection ConnectionRef `json:"connection"`
	EventSeq   int64         `json:"event_seq"`
}

// connection.revoke

// ConnectionRevokeIn revokes a connection: its token and sessions end, and their
// long-polls close within 1 s. An admin whose workspaces do not cover all of
// the connection's removes only theirs from it (appendix A3).
type ConnectionRevokeIn struct {
	Handle string `path:"handle" lint:"text" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" doc:"The agent the connection is for" example:"impl-1"`
	ID     string `path:"id" lint:"identifier" pattern:"^(c|m)_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The connection's id" example:"c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Body   ConnectionRevokeBody
}

// ConnectionRevokeBody holds the reason.
type ConnectionRevokeBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	Proposal       string `json:"proposal,omitempty" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-P[1-9][0-9]{0,17}$" doc:"Approves this proposal: the body must be the one proposed (422 proposal_mismatch)" example:"PA-P7"`
	Reason         string `json:"reason" lint:"text" minLength:"1" maxLength:"200" example:"Connection retired"`
}

// ConnectionRevokeOut acknowledges the revocation.
type ConnectionRevokeOut struct {
	Connection    ConnectionRevoked `json:"connection"`
	SessionsEnded int               `json:"sessions_ended"`
	EventSeq      int64             `json:"event_seq"`
}

// ConnectionRevoked says what the revocation did.
type ConnectionRevoked struct {
	ID      string `json:"id" example:"c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Version int64  `json:"version"`
	// Revoked is false when the caller removed only its own workspaces
	// from a connection that lists others.
	Revoked           bool `json:"revoked" doc:"False when only the caller's workspaces were removed from it"`
	WorkspacesRemoved int  `json:"workspaces_removed" doc:"How many of the connection's workspaces were removed"`
}

// connection.update

// ConnectionUpdateIn changes a connection's scopes (follow-up plan, section 2 and
// ruling 8), as an admin of every workspace it lists, on the web. Removing
// any scope ends the connection's live sessions in the same command
// (session.ended, end_reason scopes_narrowed), so none keeps a scope taken
// away (ruling R82d); otherwise a scope added holds in them at once, and
// each is told in its next reply's notices (BAT-D123).
type ConnectionUpdateIn struct {
	Handle string `path:"handle" lint:"text" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" doc:"The agent the connection is for" example:"impl-1"`
	ID     string `path:"id" lint:"identifier" pattern:"^(c|m)_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The connection's id" example:"c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Body   ConnectionUpdateBody
}

// ConnectionUpdateBody holds the version and the new scopes.
type ConnectionUpdateBody struct {
	IdempotencyKey  string   `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	Proposal        string   `json:"proposal,omitempty" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-P[1-9][0-9]{0,17}$" doc:"Approves this proposal: the body must be the one proposed (422 proposal_mismatch)" example:"PA-P7"`
	ExpectedVersion *int64   `json:"expected_version,omitempty" minimum:"1" doc:"The connection's version as last read; required (428 without it)"`
	Scopes          []string `json:"scopes" lint:"identifier" minItems:"1" uniqueItems:"true" enum:"read,write,claim,decide,propose,provision,attach,arcs_propose,arcs,arcs_approve" doc:"The connection's permissions, replacing its own. Removing any ends its live sessions at once; an added one holds in them at once, when none is removed" example:"[\"read\",\"write\",\"decide\"]"`
	Confirm         []string `json:"confirm,omitempty" lint:"identifier" uniqueItems:"true" enum:"decide,propose,provision,arcs_propose,arcs,arcs_approve" doc:"Every power scopes adds to the connection's own, each listed to confirm it; one missing gets 422 confirmation_required" example:"[\"decide\"]"`
}

// ConnectionUpdateOut acknowledges the change.
type ConnectionUpdateOut struct {
	Connection ConnectionRef `json:"connection"`
	// SessionsEnded counts the live sessions a narrowing ended.
	SessionsEnded int   `json:"sessions_ended,omitempty" doc:"The connection's live sessions ended because a scope was removed"`
	EventSeq      int64 `json:"event_seq"`
}

// connection.add_workspace

// ConnectionAddWorkspaceIn gives a connection the agent already has one
// more workspace (BAT-60, R214): the agent becomes an agent member of it
// with the roles given, and the connection and its live token hold it, with
// the connection's own scopes, binding, expiry and responsible human. A
// person does it on the web: an operator, or an admin of the workspace who
// also administers one of the workspaces the connection holds.
type ConnectionAddWorkspaceIn struct {
	Handle string `path:"handle" lint:"text" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" doc:"The agent the connection is for" example:"impl-1"`
	ID     string `path:"id" lint:"identifier" pattern:"^(c|m)_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The connection's id" example:"c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Body   ConnectionAddWorkspaceBody
}

// ConnectionAddWorkspaceBody names the workspace, the agent's roles there
// and the powers the person confirms.
type ConnectionAddWorkspaceBody struct {
	IdempotencyKey  string   `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	ExpectedVersion *int64   `json:"expected_version,omitempty" minimum:"1" doc:"The connection's version as last read; required (428 without it)"`
	Workspace       string   `json:"workspace" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace the connection gains" example:"PB"`
	Roles           []string `json:"roles" lint:"text" minItems:"1" maxItems:"20" uniqueItems:"true" minLength:"1" maxLength:"40" pattern:"^[A-Za-z0-9][A-Za-z0-9._-]{0,39}$" doc:"The agent's role labels in the workspace" example:"[\"implementer\"]"`
	Confirm         []string `json:"confirm,omitempty" lint:"identifier" uniqueItems:"true" enum:"decide,propose,provision,arcs_propose,arcs,arcs_approve" doc:"Every power the connection holds, its arcs level among them, each listed to confirm it applies in the workspace too; one missing gets 422 confirmation_required" example:"[\"decide\"]"`
}

// ConnectionAddWorkspaceOut acknowledges the change: the connection at its
// new version, and the workspaces it now holds.
type ConnectionAddWorkspaceOut struct {
	Connection ConnectionRef `json:"connection"`
	Workspaces []string      `json:"workspaces" doc:"The workspace keys the connection holds now" example:"[\"PA\",\"PB\"]"`
	EventSeq   int64         `json:"event_seq"`
}

// connection.enroll

// ConnectionEnrollIn exchanges an enrolment code (sent as the bearer
// credential) for a connection token bound to the install id. The host label
// must match the one the admin entered (403 connection_mismatch).
type ConnectionEnrollIn struct {
	Body ConnectionEnrollBody
}

// ConnectionEnrollBody identifies the install.
type ConnectionEnrollBody struct {
	InstallID     string `json:"install_id" lint:"identifier" pattern:"^[0-9A-HJKMNP-TV-Z]{26}$" doc:"Made once by baton enroll and kept in the configuration directory" example:"01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	HostLabel     string `json:"host_label" lint:"text" minLength:"1" maxLength:"40" pattern:"^[A-Za-z0-9][A-Za-z0-9._-]{0,39}$" doc:"Must match the label the admin entered" example:"box-b"`
	ClientVersion string `json:"client_version" lint:"identifier" pattern:"^[0-9A-Za-z.+-]{1,40}$" doc:"Below the server's minimum gets 426 client_too_old, before the code is spent" example:"1.0.3"`
	// Replace matters only for a request that extended the connection
	// this install id already holds (BAT-25).
	Replace bool `json:"replace,omitempty" doc:"For an approved request that added its workspaces to the connection this install id already holds: a new connection token for it, the old one revoked. Absent, the host keeps the token it holds and none is sent"`
	// Proof is what replace needs (R202): the connection's current token.
	Proof string `json:"proof,omitempty" lint:"secret" maxLength:"200" doc:"With replace: the connection's current token, as proof that this host holds it; without it, or with another, 409 install_id_in_use. Checked, never stored"`
}

// ConnectionEnrollOut holds the connection token, shown once.
type ConnectionEnrollOut struct {
	Connection      ConnectionEnrolled `json:"connection"`
	ConnectionToken string             `json:"connection_token,omitempty" secret:"true" doc:"Shown once: starts sessions and reads; store it owner-only. Absent only when extended without replace"`
	// Extended says the request added its workspaces to the connection
	// the install id already holds, rather than enrolling a new one.
	Extended bool  `json:"extended,omitempty" doc:"The request added its workspaces and roles to the connection this install id already holds; without replace the host keeps its token"`
	EventSeq int64 `json:"event_seq"`
}

// ConnectionEnrolled describes the enrolled connection. The answer is at most 1
// KB (plan section 9), so it lists the first of the connection's workspaces
// that fit, with workspaces_count; connection.get lists them all.
type ConnectionEnrolled struct {
	ID              string   `json:"id" example:"c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Agent           string   `json:"agent" example:"impl-1"`
	HostLabel       string   `json:"host_label" example:"box-b"`
	Workspaces      []string `json:"workspaces" example:"[\"PA\"]" doc:"The workspace keys; only the first of them when workspaces_count is sent"`
	WorkspacesCount int      `json:"workspaces_count,omitempty" doc:"How many workspaces the connection lists, sent when workspaces lists only the first of them; connection.get lists them all"`
	Responsible     string   `json:"responsible" example:"lead"`
	Version         int64    `json:"version"`
	Truncated       bool     `json:"truncated,omitempty" doc:"Cut to fit the answer; connection.get returns the connection whole"`
}

// session.start

// MaxConnectionSessions is the most live sessions a connection holds at once
// (R305): an agent's working session, a review lane's second session and
// those left to end at their idle limit. One more is refused 422
// too_many_sessions. session.start's summary names it.
const MaxConnectionSessions = 8

// SessionStartIn starts a session: an agent run with a connection token, or a
// human CLI session with a personal token. The session token is bound to
// the client address seen here. It takes no idempotency key, because its
// reply is the session token (appendix A2).
type SessionStartIn struct {
	Body SessionStartBody
}

// SessionStartBody names the acting roles and what the client reports.
type SessionStartBody struct {
	ActingRoles    map[string]string `json:"acting_roles" lint:"text" minProperties:"1" maxProperties:"50" doc:"One role per workspace key, each a label the actor holds there (403 role_not_held)" example:"{\"PA\":\"implementer\"}"`
	InstallID      string            `json:"install_id" lint:"identifier" pattern:"^[0-9A-HJKMNP-TV-Z]{26}$" doc:"With a connection token, must match the enrolled install id (403 connection_mismatch); with a personal token, reported" example:"01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	HostLabel      string            `json:"host_label" lint:"text" minLength:"1" maxLength:"40" pattern:"^[A-Za-z0-9][A-Za-z0-9._-]{0,39}$" doc:"With a connection token, must match the connection record; with a personal token, reported" example:"box-b"`
	ClientVersion  string            `json:"client_version" lint:"identifier" pattern:"^[0-9A-Za-z.+-]{1,40}$" doc:"Below the server's minimum gets 426 client_too_old" example:"1.0.3"`
	Model          string            `json:"model,omitempty" lint:"text" maxLength:"80" doc:"Reported by the client" example:"model-x"`
	Harness        string            `json:"harness,omitempty" lint:"text" maxLength:"80" doc:"Reported by the client" example:"harness-y"`
	HarnessVersion string            `json:"harness_version,omitempty" lint:"text" maxLength:"40" doc:"Reported by the client" example:"1.4"`
}

// SessionStartOut holds the session token, shown once. It is at most 1 KB
// (plan section 9), so the session's longer fields are cut as a
// session.list row's are, and it says truncated; session.get returns the
// session whole.
type SessionStartOut struct {
	Session      SessionView `json:"session"`
	SessionToken string      `json:"session_token" secret:"true" doc:"Shown once: valid at most 24 hours, from this client address (compared under the connection's address binding)"`
	EventSeq     int64       `json:"event_seq"`
	// Digest is the session-start digest, read after the session's
	// command commits; when that read fails, DigestOmitted says so and the
	// session stands (slice 2d plan, section 2).
	Digest        *Digest `json:"digest,omitempty" doc:"The session-start digest: at most 6,144 bytes"`
	DigestOmitted bool    `json:"digest_omitted,omitempty" doc:"The digest could not be read; digest.get reads it"`
	// Notices are the session's notices, within the reply's 1 KB: its fit
	// cuts the acting roles before any notice, then the notices from the
	// end, counted in NoticesMore (R200, CM3-G3). A behind notice's
	// fix_call stays in the digest's behind part.
	Notices     []string `json:"notices,omitempty" doc:"The session's notices"`
	NoticesMore int      `json:"notices_more,omitempty" doc:"Notices left out to fit"`
	// AgentRules are an agent's acting workspaces' agent rules, whole, by
	// workspace key, in a list of their own beside the session's 1 KB
	// part, within AgentRulesBudget bytes (R297, R298).
	AgentRules []SessionAgentRules `json:"agent_rules,omitempty" doc:"An agent's acting workspaces' agent rules, by key: at most 8,192 bytes; a workspace whose rules do not fit says cut, with the read that gives them whole"`
	// ArcGuide is how arcs work, the server's own and the same for every
	// workspace, outside the agent rules' characters, at most 1,024 bytes
	// (R408).
	// Coordinating is the caller's own view (design section 8), beside
	// the session's 1 KB part: each acting workspace that names the agent
	// a coordinator, or where it holds Admin, with the powers on there. A
	// workspace naming no coordinator is left out.
	Coordinating []SessionCoordinating `json:"coordinating,omitempty" doc:"An agent's: each acting workspace that names it a coordinator, or where it holds Admin, with the coordinator powers on there; a workspace naming no coordinator is left out"`
	ArcGuide     string                `json:"arc_guide,omitempty" format:"markdown" doc:"An agent's: how arcs work, as Markdown lines of at most 1,024 bytes: a plan of 3 to 8 outcome steps, a pull request as a ticket under a step, tickets opened while shaping, a step settled on itself with its evidence, a rewritten plan's tickets moved onto its new steps, and that people see an arc as a Project and a smaller arc as an effort. The server's own, beside the agent rules and outside their 2,000 characters"`
}

// SessionCoordinating is one acting workspace of session.start's
// coordinating list: whether it names the agent a coordinator, the powers
// on there, and whether the agent holds Admin there.
type SessionCoordinating struct {
	Workspace         string   `json:"workspace" doc:"The workspace's key" example:"PA"`
	Coordinator       bool     `json:"coordinator" doc:"The workspace's config names the agent a coordinator, by handle or by its acting role"`
	CoordinatorPowers []string `json:"coordinator_powers,omitempty" maxItems:"15" doc:"The coordinator powers on there, by key: what the agent may do for people" example:"[\"close\",\"decisions\"]"`
	Admin             bool     `json:"admin,omitempty" doc:"The agent holds Admin there: a full admin, which the coordinator powers never limit; never an operator, and never another person's sessions or credentials"`
}

// AgentRulesBudget is session.start's agent_rules list budget, in bytes
// (R298).
const AgentRulesBudget = 8192

// SessionAgentRules is one acting workspace's agent rules in
// session.start's answer (R297, R298).
type SessionAgentRules struct {
	Workspace string `json:"workspace" doc:"The workspace's key" example:"PA"`
	Rules     string `json:"rules,omitempty" doc:"The workspace's agent_rules, Markdown, whole"`
	Cut       bool   `json:"cut,omitempty" doc:"The rules did not fit the list's budget; fix names the read that gives them whole"`
	Fix       string `json:"fix,omitempty" doc:"With cut: the read that gives the rules whole"`
	// ApproveByReview is the rules paragraph of Approve by review, while
	// the workspace has it on (BAT-249); never part of agent_rules.
	ApproveByReview string `json:"approve_by_review,omitempty" lint:"text" doc:"While the workspace's Approve by review is on: what an agent's READY review does there and how to review; absent while it is off"`
}

// SessionView is one session whole, as session.get returns it. In
// session.start's answer, which is at most 1 KB (plan section 9), what
// does not fit is cut, in an order fixed by the server (the model, harness
// and harness version to 40 bytes, the acting roles beyond the first by
// key, the names, then what the client reported of itself), and the
// session says truncated (appendix C2; slice 1 ruling R14).
type SessionView struct {
	ID                string            `json:"id" example:"s_01JA6Z3E4M7Q8R2S5T6V7W7K2F"`
	Kind              string            `json:"kind" enum:"agent_run,web,human_cli"`
	Actor             string            `json:"actor" doc:"The handle of the person or agent the session acts for" example:"impl-1"`
	Connection        string            `json:"connection,omitempty" doc:"The connection's id (agent runs)"`
	HostLabel         string            `json:"host_label,omitempty" example:"box-b"`
	HostLabelReported bool              `json:"host_label_reported,omitempty" doc:"The host label was reported by the client (human CLI sessions)"`
	Responsible       string            `json:"responsible,omitempty" example:"lead"`
	ActingRoles       map[string]string `json:"acting_roles" example:"{\"PA\":\"implementer\"}" doc:"The acting role in each workspace; only the first workspaces, by key, when acting_roles_count is sent"`
	ActingRolesCount  int               `json:"acting_roles_count,omitempty" doc:"How many workspaces the session acts in, sent when acting_roles lists only the first of them"`
	StartedAt         int64             `json:"started_at"`
	ExpiresAt         int64             `json:"expires_at"`
	LastSeenAt        int64             `json:"last_seen_at,omitempty" doc:"Including sightings not yet flushed from memory"`
	ListenedAt        int64             `json:"listened_at,omitempty" doc:"When the session last listened: held a long-poll, event.read or event.list with wait, as baton wait does; absent when it never has. Including marks not yet flushed from memory"`
	EndedAt           int64             `json:"ended_at,omitempty"`
	EndReason         string            `json:"end_reason,omitempty" doc:"ended, revoked, connection_revoked, token_revoked, actor_disabled, scopes_narrowed, workspace_archived, unseen or expired"`
	Client            string            `json:"client,omitempty"`
	ClientVersion     string            `json:"client_version,omitempty"`
	Model             string            `json:"model,omitempty"`
	Harness           string            `json:"harness,omitempty"`
	HarnessVersion    string            `json:"harness_version,omitempty"`
	Truncated         bool              `json:"truncated,omitempty" doc:"Cut to fit its budget; session.get returns the session whole"`
}

// session.end

// SessionEndIn ends the caller's own session. A repeat returns the ended
// state.
type SessionEndIn struct {
	ID   string `path:"id" lint:"identifier" pattern:"^s_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The session's id: the caller's own" example:"s_01JA6Z3E4M7Q8R2S5T6V7W7K2F"`
	Body SessionEndBody
}

// SessionEndBody may say why.
type SessionEndBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	Reason         string `json:"reason,omitempty" lint:"text" maxLength:"200"`
	// Abandon ends a session that holds a claim on an active ticket with
	// no hand-off under it, leaving the ticket stranded (slice 3 plan,
	// section 2).
	Abandon bool `json:"abandon,omitempty" doc:"End the session though it holds a claim on an active ticket with no hand-off under it: the claim is revoked as abandoned and the ticket stranded"`
}

// SessionEndOut acknowledges the end.
type SessionEndOut struct {
	Session  SessionEnded `json:"session"`
	EventSeq int64        `json:"event_seq"`
}

// session.list

// SessionListIn lists sessions: a session token sees its own actor's,
// an admin in a web session those of the members of its workspaces. A page
// holds up to limit rows or 8 KB, whichever comes first (appendix C2;
// slice 1 ruling R14).
type SessionListIn struct {
	Live       bool   `query:"live" doc:"Only sessions that have not ended"`
	Connection string `query:"connection" pattern:"^(c|m)_[0-9A-HJKMNP-TV-Z]{26}$" doc:"Only this connection's"`
	Workspace  string `query:"workspace" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"Only sessions acting in this workspace"`
	Cursor     string `query:"cursor" maxLength:"512" doc:"The next_cursor of the previous page"`
	Limit      int    `query:"limit" minimum:"1" maximum:"200" default:"20" doc:"At most this many rows; a page also stops at 8 KB, keeping at least one row, and then carries next_cursor"`
}

// SessionListOut is one page, newest first.
type SessionListOut struct {
	Sessions   []SessionRow `json:"sessions"`
	NextCursor string       `json:"next_cursor,omitempty" doc:"Absent on the last page"`
	Total      int          `json:"total"`
}

// SessionRow is a session as session.list lists it: a summary of at most
// 360 bytes (appendix C2; slice 1 ruling R14). session.get returns the
// session whole (SessionView), with its connection, responsible human, expiry
// and what the client reported of itself. A row whose long values were
// cut to fit (the model and harness to 40 bytes, the acting roles beyond
// the first by key, the names), or that left out the model and harness,
// says truncated.
type SessionRow struct {
	ID               string            `json:"id" example:"s_01JA6Z3E4M7Q8R2S5T6V7W7K2F"`
	Kind             string            `json:"kind" enum:"agent_run,web,human_cli"`
	Actor            string            `json:"actor" doc:"The handle of the person or agent the session acts for" example:"impl-1"`
	HostLabel        string            `json:"host_label,omitempty" example:"box-b"`
	ActingRoles      map[string]string `json:"acting_roles" example:"{\"PA\":\"implementer\"}" doc:"The acting role in each workspace; only the first workspaces, by key, when acting_roles_count is sent"`
	ActingRolesCount int               `json:"acting_roles_count,omitempty" doc:"How many workspaces the session acts in, sent when acting_roles lists only the first of them"`
	StartedAt        int64             `json:"started_at"`
	LastSeenAt       int64             `json:"last_seen_at,omitempty" doc:"Including sightings not yet flushed from memory"`
	ListenedAt       int64             `json:"listened_at,omitempty" doc:"When the session last listened: held a long-poll, as baton wait does; absent when it never has"`
	EndedAt          int64             `json:"ended_at,omitempty"`
	EndReason        string            `json:"end_reason,omitempty" doc:"ended, revoked, connection_revoked, token_revoked, actor_disabled, scopes_narrowed, workspace_archived, unseen or expired"`
	Model            string            `json:"model,omitempty" doc:"Cut to 40 bytes; session.get returns it whole"`
	Harness          string            `json:"harness,omitempty" doc:"Cut to 40 bytes; session.get returns it whole"`
	Truncated        bool              `json:"truncated,omitempty" doc:"Cut to fit 360 bytes; session.get returns the session whole"`
}

// session.get

// SessionGetIn reads one session whole, as session.list would list it.
type SessionGetIn struct {
	ID string `path:"id" lint:"identifier" pattern:"^s_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The session's id" example:"s_01JA6Z3E4M7Q8R2S5T6V7W7K2F"`
}

// SessionGetOut is the session, uncut.
type SessionGetOut struct {
	Session SessionDetail `json:"session"`
}

// SessionDetail is a session as session.get returns it: SessionView whole,
// with the permissions behind it (ruling R178). A person reads them on any
// session it may read, an agent on its own session only. A web session,
// which no permission limits, carries neither.
type SessionDetail struct {
	SessionView
	// Scopes are the permissions the session's connection holds now; for a
	// person's CLI session, which has no connection, its personal token's.
	Scopes []string `json:"scopes,omitempty" doc:"The permissions the session's connection holds now (a person's CLI session: its personal token's); absent for a web session, and on another session an agent reads" example:"[\"decide\",\"read\",\"write\"]"`
	// SessionScopes are the permissions the session holds, sent only when
	// they differ from Scopes: connection.update gives a live session what
	// it adds, so a session holds less only until its connection's next.
	SessionScopes []string `json:"session_scopes,omitempty" doc:"The permissions this session holds, sent only when they differ from scopes" example:"[\"read\",\"write\"]"`
	// OtherWorkspaces are the workspaces the session's connection holds
	// that the session does not act in (ruling R224).
	OtherWorkspaces []string `json:"other_workspaces,omitempty" doc:"The workspaces the session's connection holds and the session does not act in, by key: a session acts only in those it named, and baton session start --replace with a --role WS=ROLE adds one. Absent when there are none, for a session with no connection, and on another session an agent reads" example:"[\"PB\"]"`
}

// session.revoke

// SessionRevokeIn ends a session: an operator's, an admin's of every
// workspace it acts in, or a human's own. An admin of only some gets 403
// access_required, whose fix names member.remove or connection.revoke.
type SessionRevokeIn struct {
	ID   string `path:"id" lint:"identifier" pattern:"^s_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The session's id" example:"s_01JA6Z3E4M7Q8R2S5T6V7W7K2F"`
	Body SessionRevokeBody
}

// SessionRevokeBody holds the reason.
type SessionRevokeBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	Reason         string `json:"reason" lint:"text" minLength:"1" maxLength:"200" example:"Left running after the demo"`
}

// SessionRevokeOut acknowledges the revocation.
type SessionRevokeOut struct {
	Session  SessionEnded `json:"session"`
	EventSeq int64        `json:"event_seq"`
}

// token.create

// TokenCreateIn creates a personal token for some of the caller's own
// workspaces. It only starts human CLI sessions, which never pass the
// human-only floor.
type TokenCreateIn struct {
	Body TokenCreateBody
}

// TokenCreateBody describes the token.
type TokenCreateBody struct {
	IdempotencyKey string   `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once; a keyed replay withholds the token"`
	Label          string   `json:"label" lint:"text" minLength:"1" maxLength:"80" example:"laptop CLI"`
	Workspaces     []string `json:"workspaces" lint:"identifier" minItems:"1" maxItems:"50" uniqueItems:"true" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"Keys of workspaces the caller belongs to" example:"[\"PA\"]"`
	Scopes         []string `json:"scopes" lint:"identifier" minItems:"1" uniqueItems:"true" enum:"read,write,decide,attach" doc:"The token's scopes: decide answers decisions where answers_need_web is off; attach uploads and withdraws attachments and imports a document's pictures" example:"[\"read\",\"write\"]"`
	ExpiresInDays  int      `json:"expires_in_days" minimum:"1" maximum:"365" doc:"At most a year" example:"30"`
}

// TokenCreateOut holds the token, shown once.
type TokenCreateOut struct {
	Token         TokenView `json:"token"`
	PersonalToken string    `json:"personal_token" secret:"true" doc:"Shown once: use it with baton session start --token-file"`
	EventSeq      int64     `json:"event_seq"`
}

// TokenView is one personal token, without its secret. As a token.list row
// it is at most 360 bytes (appendix C2): a long label is cut, then the
// workspaces beyond the first, and the row says truncated; token.get
// returns it whole.
type TokenView struct {
	ID              string   `json:"id" example:"cr_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Label           string   `json:"label" example:"laptop CLI"`
	Workspaces      []string `json:"workspaces" example:"[\"PA\"]" doc:"The workspace keys; only the first of them when workspaces_count is sent"`
	WorkspacesCount int      `json:"workspaces_count,omitempty" doc:"How many workspaces the token covers, sent when workspaces lists only the first of them"`
	Scopes          []string `json:"scopes" example:"[\"read\",\"write\"]"`
	IssuedAt        int64    `json:"issued_at"`
	ExpiresAt       int64    `json:"expires_at"`
	RevokedAt       int64    `json:"revoked_at,omitempty"`
	LastUse         *LastUse `json:"last_use,omitempty" doc:"Including uses not yet flushed from memory"`
	Truncated       bool     `json:"truncated,omitempty" doc:"Cut to fit 360 bytes; token.get returns the token whole"`
}

// token.list

// TokenListIn lists the caller's personal tokens, newest first. A page
// holds up to limit rows or 8 KB, whichever comes first (appendix C2;
// slice 1 ruling R14).
type TokenListIn struct {
	Cursor string `query:"cursor" maxLength:"512" doc:"The next_cursor of the previous page"`
	Limit  int    `query:"limit" minimum:"1" maximum:"200" default:"20" doc:"At most this many rows; a page also stops at 8 KB, keeping at least one row, and then carries next_cursor"`
}

// TokenListOut is one page, newest first.
type TokenListOut struct {
	Tokens     []TokenView `json:"tokens"`
	NextCursor string      `json:"next_cursor,omitempty" doc:"Absent on the last page"`
	Total      int         `json:"total" doc:"The caller's personal tokens"`
}

// token.get

// TokenGetIn reads one of the caller's personal tokens whole.
type TokenGetIn struct {
	ID string `path:"id" lint:"identifier" pattern:"^cr_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The token's id" example:"cr_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
}

// TokenGetOut is the token, uncut and without its secret.
type TokenGetOut struct {
	Token TokenView `json:"token"`
}

// token.revoke

// TokenRevokeIn revokes a personal token and ends its CLI sessions: the
// owner's, or an operator's.
type TokenRevokeIn struct {
	ID   string `path:"id" lint:"identifier" pattern:"^cr_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The token's id" example:"cr_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Body TokenRevokeBody
}

// TokenRevokeBody may say why.
type TokenRevokeBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	Reason         string `json:"reason,omitempty" lint:"text" maxLength:"200"`
}

// TokenRevokeOut acknowledges the revocation.
type TokenRevokeOut struct {
	Token         TokenRevoked `json:"token"`
	SessionsEnded int          `json:"sessions_ended"`
	EventSeq      int64        `json:"event_seq"`
}

// TokenRevoked names the revoked token.
type TokenRevoked struct {
	ID      string `json:"id" example:"cr_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Revoked bool   `json:"revoked"`
}
