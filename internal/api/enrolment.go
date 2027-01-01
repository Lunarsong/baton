package api

// Enrolment requests (follow-up plan, section 2, rulings 1 to 4 and R53,
// R54): a host asks to be let in as a new connection, and a human approves it on the
// web, as a TV is signed in to an account (RFC 8628). The request writes
// one row and one inert credential, the request code, which grants
// nothing: no agent, member, connection or token exists until a human
// with the authority to create them approves, and the connection token is
// minted only when the client picks it up through connection.enroll with its
// request code, from the install id and address that asked. Every
// operation here locks the instance stream.

// EnrolmentWorkspace is one workspace a request asks for, with the role
// the agent would hold there: absent, the workspace's default role.
type EnrolmentWorkspace struct {
	Workspace string `json:"workspace" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"A workspace key; the request never says which exist" example:"PA"`
	Role      string `json:"role,omitempty" lint:"text" maxLength:"40" pattern:"^[A-Za-z0-9][A-Za-z0-9._-]{0,39}$" doc:"The role label the agent would hold there; absent, the workspace's default role (its config's default_role), which the approver sees and may change" example:"coordinator"`
}

// EnrolmentWorkspaceAsked is one workspace on a request's card: the role
// asked for, or none, and then the workspace's default role when the
// reader may approve there, which an approval leaving the role out gives.
type EnrolmentWorkspaceAsked struct {
	Workspace string `json:"workspace" example:"PA"`
	Role      string `json:"role,omitempty" doc:"The role asked for; absent when the request names none" example:"coordinator"`
	// NextAgentAt is sent on the card of a request for a new agent, to an
	// admin of the workspace who doesn't run the server.
	NextAgentAt int64  `json:"next_agent_at,omitempty" doc:"The workspace's admins have made as many new agents as they may: from when you can approve this one here, in UTC milliseconds; an operator can now. Absent when you can now"`
	DefaultRole string `json:"default_role,omitempty" doc:"Sent when the request names no role here: the workspace's default role, which the approval gives unless the approver picks another; absent for a workspace the reader cannot see" example:"implementer"`
}

// enrolment.request

// EnrolmentRequestIn asks for a seat: it takes no credential, as
// auth.login, and is throttled per address prefix before any lock (5
// requests per 10 minutes, 3 pending; 50 pending in all). Handles are not
// checked here, so the reply never tells which exist (ruling R20).
type EnrolmentRequestIn struct {
	Body EnrolmentRequestBody
}

// EnrolmentRequestBody is what the host asks for, as its client claims.
type EnrolmentRequestBody struct {
	InstallID     string `json:"install_id" lint:"identifier" pattern:"^[0-9A-HJKMNP-TV-Z]{26}$" doc:"Made once by baton enroll and kept in the configuration directory; the pickup must come from it" example:"01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	HostLabel     string `json:"host_label" lint:"text" minLength:"1" maxLength:"40" pattern:"^[A-Za-z0-9][A-Za-z0-9._-]{0,39}$" doc:"The device's own claim, shown as such and never editable on approval" example:"box-k"`
	ClientVersion string `json:"client_version" lint:"identifier" pattern:"^[0-9A-Za-z.+-]{1,40}$" example:"1.0.3"`
	// Agent and NewAgent: the agent the connection is for, an existing one
	// or, with new_agent, one the approval creates (ruling R54). Nothing
	// is checked until a human reads the request.
	Agent          string               `json:"agent" lint:"text" minLength:"1" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" doc:"The agent's handle" example:"coord-1"`
	NewAgent       bool                 `json:"new_agent,omitempty" doc:"The approval creates the agent; an approval finding the handle taken is 409 agent_exists"`
	Workspaces     []EnrolmentWorkspace `json:"workspaces" minItems:"1" maxItems:"50" doc:"Each workspace asked for, with the agent's role there" example:"[{\"workspace\":\"PA\",\"role\":\"coordinator\"}]"`
	Scopes         []string             `json:"scopes" lint:"identifier" minItems:"1" uniqueItems:"true" enum:"read,write,claim,decide,propose,provision,attach,arcs_propose,arcs,arcs_approve" doc:"The connection's permissions asked for, of those connection.add gives, with at most one of the arcs permission's levels" example:"[\"read\",\"write\"]"`
	AddressBinding string               `json:"address_binding,omitempty" lint:"identifier" enum:"subnet,exact,off" doc:"subnet when absent; the approval may make it no looser"`
	Note           string               `json:"note,omitempty" lint:"text" maxLength:"300" doc:"Plain text, shown as typed: never rendered as markdown or links"`
	// Proof is the connection token the asking configuration directory
	// holds (R202): checked against the connection the install id names,
	// and never stored, logged or put in an event.
	Proof string `json:"proof,omitempty" lint:"secret" maxLength:"200" doc:"The connection token this configuration directory holds, as proof that the host holds the live connection its install id names. A request claiming such a connection's install id without it is 409 install_id_in_use; only a request with it is offered as an extension of that connection. Checked, never stored"`
}

// EnrolmentRequestOut holds what the device shows and polls with, within 1
// KB (appendix C2: a secret). The request code is shown once and kept only
// in the client's memory.
type EnrolmentRequestOut struct {
	Request  EnrolmentRequestRef `json:"request"`
	UserCode string              `json:"user_code" doc:"8 letters as XXXX-XXXX, which a human types on the approval page" example:"WDJB-MJHT"`
	// VerificationURI is <public_url>/approve; VerificationURIComplete
	// adds the code, which then needs a tick rather than typing.
	VerificationURI         string `json:"verification_uri" example:"https://baton.example.org/approve"`
	VerificationURIComplete string `json:"verification_uri_complete" example:"https://baton.example.org/approve?code=WDJB-MJHT"`
	RequestCode             string `json:"request_code" secret:"true" doc:"Shown once: polls enrolment.status, and once approved is exchanged for the connection token by connection.enroll"`
	ExpiresAt               int64  `json:"expires_at" doc:"10 minutes after the request, by the server's clock"`
	Interval                int    `json:"interval" doc:"Seconds between polls; an early poll adds 5" example:"5"`
	EventSeq                int64  `json:"event_seq"`
}

// EnrolmentRequestRef names a request in an acknowledgement.
type EnrolmentRequestRef struct {
	ID      string `json:"id" example:"er_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Version int64  `json:"version"`
}

// enrolment.status

// EnrolmentStatusIn polls the caller's own request, with its request code
// as the bearer credential, at most once per interval (429 rate_limited,
// the interval then 5 s longer). A denied request answers 403
// enrolment_denied with the reason; an expired one 409 request_closed.
type EnrolmentStatusIn struct{}

// EnrolmentStatusOut is the request's state: at most 200 bytes, pending
// at most 100.
type EnrolmentStatusOut struct {
	State      string `json:"state" enum:"pending,approved" doc:"approved: pick the connection token up with connection.enroll and the same request code"`
	ExpiresAt  int64  `json:"expires_at" doc:"Pending: when the request expires. Approved: the pickup's deadline"`
	Interval   int    `json:"interval,omitempty" doc:"Pending: seconds until the next poll"`
	Connection string `json:"connection,omitempty" doc:"Approved: the connection's id" example:"c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
}

// enrolment.list

// EnrolmentListIn lists the requests the caller could approve, soonest
// expiry first. user_code finds the one pending request with that code
// (case and hyphen ignored); a code that names none is the 404 of an
// unknown request, and 10 misses in one web session back it off (429). A
// page holds up to limit rows or 8 KB, whichever comes first (appendix
// C2).
type EnrolmentListIn struct {
	UserCode string `query:"user_code" pattern:"^[B-DF-HJ-NP-TV-XZb-df-hj-np-tv-xz]{4}-?[B-DF-HJ-NP-TV-XZb-df-hj-np-tv-xz]{4}$" patternDescription:"a device code such as WDJB-MJHT" doc:"Only the pending request with this code" example:"WDJB-MJHT"`
	State    string `query:"state" enum:"pending,approved,denied,expired" doc:"Only requests in this state; pending when absent"`
	Cursor   string `query:"cursor" maxLength:"512" doc:"The next_cursor of the previous page"`
	Limit    int    `query:"limit" minimum:"1" maximum:"200" default:"20" doc:"At most this many rows; a page also stops at 8 KB, keeping at least one row, and then carries next_cursor"`
}

// EnrolmentListOut is one page.
type EnrolmentListOut struct {
	Requests   []EnrolmentRequestRow `json:"requests"`
	NextCursor string                `json:"next_cursor,omitempty" doc:"Absent on the last page"`
	Total      int                   `json:"total"`
}

// EnrolmentRequestRow is a request as enrolment.list lists it, at most 360
// bytes; enrolment.get returns it whole. The user code is never listed:
// the approver types the one the device shows.
type EnrolmentRequestRow struct {
	ID              string   `json:"id" example:"er_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	State           string   `json:"state" enum:"pending,approved,denied,expired"`
	Agent           string   `json:"agent" example:"coord-1"`
	NewAgent        bool     `json:"new_agent,omitempty"`
	HostLabel       string   `json:"host_label" doc:"The device's claim" example:"box-k"`
	Workspaces      []string `json:"workspaces" example:"[\"PA\"]" doc:"The workspace keys asked for; only the first of them when workspaces_count is sent"`
	WorkspacesCount int      `json:"workspaces_count,omitempty" doc:"How many workspaces were asked for, sent when workspaces lists only the first of them"`
	Scopes          []string `json:"scopes" example:"[\"read\",\"write\"]"`
	RequestedAt     int64    `json:"requested_at"`
	ExpiresAt       int64    `json:"expires_at"`
	Version         int64    `json:"version"`
	Truncated       bool     `json:"truncated,omitempty" doc:"Cut to fit 360 bytes; enrolment.get returns the request whole"`
}

// enrolment.get

// EnrolmentGetIn reads one request whole, with the facts the server
// knows besides the device's claims.
type EnrolmentGetIn struct {
	ID string `path:"id" pattern:"^er_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The request's id" example:"er_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
}

// EnrolmentGetOut is the request's card, at most 4 KB. Never cut: the
// label, the address and its facts, the agent, the roles, the scopes and
// the times; the workspaces to 10 and a count; the note last.
type EnrolmentGetOut struct {
	Request EnrolmentRequestView `json:"request"`
}

// EnrolmentRequestView is one request whole.
type EnrolmentRequestView struct {
	ID    string `json:"id" example:"er_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	State string `json:"state" enum:"pending,approved,pickup_expired,denied,expired" doc:"pickup_expired: approved, but its device did not pick its token up by pickup_by, so the connection exists with no token: reissue its code or revoke it"`
	// Agent, NewAgent and AgentExists say which case applies (ruling R54):
	// "creates coord-1", or "coord-1 already exists; approving adds a
	// connection to it", which needs a tick.
	Agent       string `json:"agent" example:"coord-1"`
	NewAgent    bool   `json:"new_agent,omitempty" doc:"The request asks for a new agent"`
	AgentExists bool   `json:"agent_exists" doc:"An agent with this handle exists in a workspace you administer (for an operator, anywhere); a human's handle never reads as an agent"`
	// AgentUnknown says the viewer, not an operator, may not know: the
	// handle names no agent in a workspace it administers, whether or not
	// one exists elsewhere (finding r-13).
	AgentUnknown bool `json:"agent_unknown,omitempty" doc:"No agent of this handle is in a workspace you administer: whether one exists elsewhere is not shown to you; an operator sees it"`
	// HandleRefused and LooksLike say, before the reader approves a pending
	// request for a new agent, that they can't for its handle, or that an
	// operator has to confirm it.
	HandleRefused bool   `json:"handle_refused,omitempty" doc:"You can only deny this request for a new agent: its handle is taken, reserved or, unless you are an operator, could be taken for another's. Absent when you can approve it: an operator for the workspaces asked for, an admin for one of those they administer"`
	LooksLike     string `json:"looks_like,omitempty" doc:"The handle, of an account you may see, that the new agent's could be taken for; an operator confirms it with like_handle" example:"rev-13"`
	// AgentConnections are the agent's live connections, by host label.
	AgentConnections      []ConnectionBrief         `json:"agent_connections" doc:"The agent's live connections listing a workspace you administer; at most 10, the rest counted"`
	AgentConnectionsCount int                       `json:"agent_connections_count,omitempty" doc:"How many live connections the agent has, its connections elsewhere included, sent when agent_connections lists only some"`
	Extends               *ExtendedConnection       `json:"extends,omitempty" doc:"The agent's live connection enrolled from this install id, which the request proved it holds by sending its token: approving adds the workspaces and roles to it, and its permissions, binding, expiry and responsible human stay as they are; each of decide, propose and provision it holds then applies in the workspaces added, and needs its tick, as does a binding of off"`
	HostLabel             string                    `json:"host_label" doc:"The device's claim, not editable" example:"box-k"`
	LabelInUse            bool                      `json:"label_in_use" doc:"A live connection in a workspace you administer already uses this host label; approving needs a tick"`
	InstallID             string                    `json:"install_id" example:"01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	ClientAddress         string                    `json:"client_address" doc:"Where the request came from, as the server saw it" example:"192.0.2.10"`
	ClientAddressVia      string                    `json:"client_address_via,omitempty" doc:"The address was named in a forwarding header by this local peer, which the server trusts only by default (no --trusted-proxy): any local process could have named it, so it reads as unseen" example:"127.0.0.1"`
	AddressSeen           bool                      `json:"address_seen" doc:"The address's prefix was seen before, by a connection's or session's last use or a recent sign-in; an unseen one needs a tick"`
	ClientVersion         string                    `json:"client_version" example:"1.0.3"`
	Workspaces            []EnrolmentWorkspaceAsked `json:"workspaces" doc:"At most 10, the rest counted"`
	WorkspacesCount       int                       `json:"workspaces_count,omitempty" doc:"How many workspaces were asked for, sent when workspaces lists only the first 10"`
	Scopes                []string                  `json:"scopes" example:"[\"read\",\"write\"]"`
	AddressBinding        string                    `json:"address_binding" enum:"subnet,exact,off"`
	Note                  string                    `json:"note,omitempty" doc:"Plain text, as typed; cut last to fit, marked truncated"`
	RequestedAt           int64                     `json:"requested_at"`
	ExpiresAt             int64                     `json:"expires_at"`
	// Decided is set once a human approved or denied it.
	Decided    *Changed `json:"decided,omitempty" doc:"Who approved or denied it, and when"`
	DenyReason string   `json:"deny_reason,omitempty"`
	// Granted is what the approval gave, which may be narrower than asked.
	Granted *EnrolmentGranted `json:"granted,omitempty"`
	// Connection is the connection the approval added; CollectedAt is when the
	// client picked its token up.
	Connection  string `json:"connection,omitempty" example:"c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	CollectedAt int64  `json:"collected_at,omitempty" doc:"When the client picked the connection token up"`
	// PickupBy is an approved request's deadline for its pickup (finding
	// r-20).
	PickupBy  int64 `json:"pickup_by,omitempty" doc:"Approved: until when the device may pick its token up"`
	Version   int64 `json:"version"`
	Truncated bool  `json:"truncated,omitempty" doc:"The note or a list was cut to fit 4 KB"`
}

// ConnectionBrief names a connection in a request's card.
type ConnectionBrief struct {
	ID        string `json:"id" example:"c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	HostLabel string `json:"host_label" example:"box-a"`
}

// ExtendedConnection is the connection a request's approval adds to.
type ExtendedConnection struct {
	ID        string   `json:"id" example:"c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	HostLabel string   `json:"host_label" example:"box-a"`
	Scopes    []string `json:"scopes" doc:"The connection's permissions, which apply in the workspaces the approval adds" example:"[\"read\",\"write\",\"decide\"]"`
	// AddressBinding is the connection's, which applies in the workspaces
	// added; off needs the binding_off tick (R202 F2).
	AddressBinding string `json:"address_binding" enum:"subnet,exact,off" doc:"The connection's address binding, which applies in the workspaces the approval adds; off needs the binding_off tick" example:"subnet"`
}

// EnrolmentGranted is what an approval gave.
type EnrolmentGranted struct {
	Workspaces     []EnrolmentWorkspace `json:"workspaces"`
	Scopes         []string             `json:"scopes"`
	AddressBinding string               `json:"address_binding" enum:"subnet,exact,off"`
	ExpiresAt      int64                `json:"expires_at,omitempty" doc:"When the connection token expires; never when absent"`
	Responsible    string               `json:"responsible" example:"lead"`
	Extended       bool                 `json:"extended,omitempty" doc:"The approval added the workspaces and roles to the connection already enrolled from the request's install id; the scopes, binding, expiry and responsible human are that connection's"`
}

// enrolment.approve

// EnrolmentApproveIn approves a request as one command in the approver's
// name: agent.create for a new agent (an operator's, or for one workspace
// a person's who administers it), member.add or a role per workspace and connection.add (an admin's of every workspace), the
// request code becoming the connection's code. Only a human's web session
// approves (the floor), with the authority of what it creates.
type EnrolmentApproveIn struct {
	ID   string `path:"id" lint:"identifier" pattern:"^er_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The request's id" example:"er_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Body EnrolmentApproveBody
}

// EnrolmentApproveBody narrows what was asked, never widening it (422
// not_narrowing), and confirms what the approver saw (422
// confirmation_required). A schema refusal names user_code's and extends'
// form in words (patternDescription), so a refusal of every field at once
// fits the 1.5 KB envelope with none left out (slice 1 ruling R14).
type EnrolmentApproveBody struct {
	IdempotencyKey  string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	ExpectedVersion *int64 `json:"expected_version,omitempty" minimum:"1" doc:"The request's version as last read; required (428 without it)"`
	// UserCode is the code the device shows, typed by the approver; a
	// code the page was opened with needs the user_code_prefilled tick
	// instead (ruling R53).
	UserCode string `json:"user_code,omitempty" lint:"identifier" pattern:"^[B-DF-HJ-NP-TV-XZb-df-hj-np-tv-xz]{4}-?[B-DF-HJ-NP-TV-XZb-df-hj-np-tv-xz]{4}$" patternDescription:"a device code such as WDJB-MJHT" doc:"The code the device shows, typed; case and hyphen ignored" example:"WDJB-MJHT"`
	// Extends is the connection the card showed the approval extending
	// (BAT-25), so an approval never does what the card did not show.
	Extends string `json:"extends,omitempty" lint:"identifier" pattern:"^(c|m)_[0-9A-HJKMNP-TV-Z]{26}$" patternDescription:"a connection id" doc:"The connection the card's extends named, absent when it named none; 409 version_conflict when the request now extends another connection or none" example:"c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	// Confirm ticks each warning the card showed (follow-up plan, ruling
	// 4; R82e for propose and provision; the arcs plan, section 2, for the
	// arcs permission's levels). user_code_prefilled is the approver's own
	// record that the code came with the page's link: the server cannot
	// know where a code came from, so it never asks for that tick, and only
	// keeps it in enrolment.approved (finding r-33).
	Confirm        []string             `json:"confirm,omitempty" lint:"identifier" uniqueItems:"true" enum:"user_code_prefilled,new_address,label_in_use,new_agent,like_handle,existing_agent,binding_off,decide,propose,provision,arcs_propose,arcs,arcs_approve" doc:"A tick for each warning shown: a new address, a label in use, a new or an existing agent, a new agent's handle that could be taken for looks_like's (an operator's tick), binding off, and each of decide, propose, provision, arcs_propose, arcs and arcs_approve granted. user_code_prefilled is recorded but never required: the server cannot know where a code came from"`
	Workspaces     []EnrolmentWorkspace `json:"workspaces,omitempty" maxItems:"50" doc:"Those asked for, or fewer, each with the role asked for or another; all asked for when absent"`
	Scopes         []string             `json:"scopes,omitempty" lint:"identifier" uniqueItems:"true" enum:"read,write,claim,decide,propose,provision,attach,arcs_propose,arcs,arcs_approve" doc:"Those asked for, or fewer; decide, propose, provision and an arcs level start unticked on the card, and each needs its tick; attach, which is no power, needs none"`
	AddressBinding string               `json:"address_binding,omitempty" lint:"identifier" enum:"subnet,exact,off" doc:"No looser than asked; as asked when absent"`
	ExpiresInDays  int                  `json:"expires_in_days,omitempty" minimum:"1" maximum:"3650" doc:"Days until the connection token expires; never when absent"`
	Responsible    string               `json:"responsible,omitempty" lint:"text" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" doc:"A human member responsible for the connection; the approver when absent" example:"lead"`
}

// EnrolmentApproveOut acknowledges the approval, at most 200 bytes. It
// names the connection and counts what it made; it carries no secret.
type EnrolmentApproveOut struct {
	Request        EnrolmentRequestRef `json:"request"`
	Connection     ConnectionRef       `json:"connection"`
	AgentCreated   bool                `json:"agent_created,omitempty"`
	Extended       bool                `json:"extended,omitempty" doc:"The workspaces were added to the connection already enrolled from the request's install id"`
	MembersAdded   int                 `json:"members_added"`
	MembersUpdated int                 `json:"members_updated"`
	EventSeq       int64               `json:"event_seq"`
}

// enrolment.deny

// EnrolmentDenyIn denies a request, with a reason the polling client
// reads (403 enrolment_denied).
type EnrolmentDenyIn struct {
	ID   string `path:"id" lint:"identifier" pattern:"^er_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The request's id" example:"er_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Body EnrolmentDenyBody
}

// EnrolmentDenyBody holds the reason.
type EnrolmentDenyBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	Reason         string `json:"reason" lint:"text" minLength:"1" maxLength:"300" doc:"Plain text the requesting client is shown" example:"Not one of ours"`
}

// EnrolmentDenyOut acknowledges the denial.
type EnrolmentDenyOut struct {
	Request  EnrolmentRequestRef `json:"request"`
	EventSeq int64               `json:"event_seq"`
}
