package api

// Provisioning grants (follow-up plan, section 2 and ruling 10): a human
// admin, on the web, grants a named agent a bounded right to add connections
// and agent members, ahead of time, in workspaces whose
// provisioning_grants setting is on (off when absent). The grantee uses it
// through provision.connection_add and provision.member_add, which are not the
// floor operations connection.add and member.add: each use is the grantor's
// authority narrowed to the grant's ceiling and rechecked every time, and
// never gives admin access, the operator flag, a human, or the provision
// scope. Every operation here locks the instance stream.

// grant.create

// GrantCreateIn grants an agent the right to provision within a ceiling.
type GrantCreateIn struct {
	Body GrantCreateBody
}

// GrantCreateBody is the grant's ceiling.
type GrantCreateBody struct {
	IdempotencyKey string   `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	Grantee        string   `json:"grantee" lint:"text" minLength:"1" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" doc:"The agent that may use the grant" example:"coord-1"`
	Workspaces     []string `json:"workspaces" lint:"identifier" minItems:"1" maxItems:"50" uniqueItems:"true" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"Workspaces the grantor administers, each with provisioning_grants on" example:"[\"PA\"]"`
	// Scopes never include propose or provision (follow-up plan, ruling
	// 9; R82c), and decide and attach only when named here (slice 4 plan,
	// ruling 36).
	Scopes []string `json:"scopes" lint:"identifier" minItems:"1" uniqueItems:"true" enum:"read,write,claim,decide,attach" doc:"The most a provisioned connection may have; never propose or provision" example:"[\"read\",\"write\"]"`
	Roles  []string `json:"roles,omitempty" lint:"text" maxItems:"20" uniqueItems:"true" minLength:"1" maxLength:"40" pattern:"^[A-Za-z0-9][A-Za-z0-9._-]{0,39}$" doc:"Role labels a provisioned member may hold" example:"[\"implementer\"]"`
	// Agents are existing agents the grantee may add connections for, besides
	// itself and the agents it made under the grant.
	Agents    []string `json:"agents,omitempty" lint:"text" maxItems:"20" uniqueItems:"true" minLength:"1" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" doc:"Existing agents it may add connections for, besides itself and those it made" example:"[\"impl-1\"]"`
	NewAgents bool     `json:"new_agents,omitempty" doc:"It may create agents; needs an operator"`
	// Binding is the loosest address binding a provisioned connection may
	// have: subnet when absent; off is never granted.
	Binding       string `json:"binding,omitempty" lint:"identifier" enum:"subnet,exact" doc:"The loosest address binding a provisioned connection may have; subnet when absent"`
	MaxCount      int    `json:"max_count" minimum:"1" maximum:"50" doc:"How many uses in all" example:"2"`
	ExpiresInDays int    `json:"expires_in_days" minimum:"1" maximum:"30" doc:"Days until the grant expires" example:"1"`
}

// GrantCreateOut acknowledges the grant (at most 200 bytes).
type GrantCreateOut struct {
	Grant    GrantRef `json:"grant"`
	EventSeq int64    `json:"event_seq"`
}

// GrantRef names a grant in an acknowledgement.
type GrantRef struct {
	ID      string `json:"id" example:"g_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Version int64  `json:"version"`
}

// grant.list

// GrantListIn lists grants: on the web, the grantor's, those of the
// caller's administered workspaces, or every one for an operator; for a
// session, the grantee's own. A page holds up to limit rows or 8 KB.
type GrantListIn struct {
	Grantee string `query:"grantee" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" doc:"Only this agent's grants"`
	Live    bool   `query:"live" doc:"Only grants neither revoked, expired nor used up"`
	Cursor  string `query:"cursor" maxLength:"512" doc:"The next_cursor of the previous page"`
	Limit   int    `query:"limit" minimum:"1" maximum:"200" default:"20" doc:"At most this many rows; a page also stops at 8 KB, keeping at least one row, and then carries next_cursor"`
}

// GrantListOut is one page, newest first.
type GrantListOut struct {
	Grants     []GrantRow `json:"grants"`
	NextCursor string     `json:"next_cursor,omitempty" doc:"Absent on the last page"`
	Total      int        `json:"total"`
}

// GrantRow is a grant as grant.list lists it, at most 360 bytes; grant.get
// returns it whole, with its uses.
type GrantRow struct {
	ID              string   `json:"id" example:"g_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Grantee         string   `json:"grantee" example:"coord-1"`
	GrantedBy       string   `json:"granted_by" example:"lead"`
	Workspaces      []string `json:"workspaces" example:"[\"PA\"]" doc:"Only the first of them when workspaces_count is sent"`
	WorkspacesCount int      `json:"workspaces_count,omitempty"`
	UsedCount       int      `json:"used_count"`
	MaxCount        int      `json:"max_count"`
	ExpiresAt       int64    `json:"expires_at"`
	RevokedAt       int64    `json:"revoked_at,omitempty"`
	Version         int64    `json:"version"`
	Truncated       bool     `json:"truncated,omitempty" doc:"Cut to fit 360 bytes; grant.get returns it whole"`
}

// grant.get

// GrantGetIn reads one grant whole, with every use.
type GrantGetIn struct {
	ID string `path:"id" pattern:"^g_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The grant's id" example:"g_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
}

// GrantGetOut is the grant whole.
type GrantGetOut struct {
	Grant GrantView `json:"grant"`
}

// GrantView is one grant: its ceiling, its state and its uses.
type GrantView struct {
	ID         string   `json:"id" example:"g_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Grantee    string   `json:"grantee" example:"coord-1"`
	Workspaces []string `json:"workspaces" example:"[\"PA\"]"`
	Scopes     []string `json:"scopes" example:"[\"read\",\"write\"]"`
	Roles      []string `json:"roles" example:"[\"implementer\"]"`
	Agents     []string `json:"agents" example:"[\"impl-1\"]"`
	NewAgents  bool     `json:"new_agents,omitempty"`
	Binding    string   `json:"binding" enum:"subnet,exact"`
	MaxCount   int      `json:"max_count"`
	UsedCount  int      `json:"used_count"`
	ExpiresAt  int64    `json:"expires_at"`
	// Granted is when, at which event, and by whom: the grantor, who is
	// responsible for what it makes.
	Granted      Changed  `json:"granted"`
	Revoked      *Changed `json:"revoked,omitempty"`
	RevokeReason string   `json:"revoke_reason,omitempty"`
	// LiveMade counts what the grant made that is still in place, which a
	// cascading revoke undoes (finding r-08).
	LiveMade int        `json:"live_made,omitempty" doc:"Connections, members and added roles it made that are still in place; grant.revoke with cascade undoes them, whether or not the grant is still live"`
	Uses     []GrantUse `json:"uses" doc:"Every use, oldest first"`
	Version  int64      `json:"version"`
}

// GrantUse is one use of a grant: what it made, for whom, and when.
type GrantUse struct {
	Operation string `json:"operation" enum:"provision.connection_add,provision.member_add"`
	// Connection is the connection a connection use added; Agent the agent it was
	// for, or the agent a member use added or created.
	Connection string `json:"connection,omitempty" example:"c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	HostLabel  string `json:"host_label,omitempty" example:"box-m"`
	Agent      string `json:"agent" example:"impl-4"`
	Workspace  string `json:"workspace,omitempty" example:"PA"`
	Created    bool   `json:"created,omitempty" doc:"The use created the agent"`
	At         int64  `json:"at"`
	Seq        int64  `json:"seq" doc:"The use's grant.used event in the instance stream"`
}

// grant.revoke

// GrantRevokeIn revokes a grant: its grantor, an admin of every workspace
// it names, or an operator, on the web. With cascade, the connections it
// added are revoked and the members it added removed, in the same
// command.
type GrantRevokeIn struct {
	ID   string `path:"id" lint:"identifier" pattern:"^g_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The grant's id" example:"g_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Body GrantRevokeBody
}

// GrantRevokeBody holds the reason and whether to revoke what it made.
type GrantRevokeBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	Reason         string `json:"reason" lint:"text" minLength:"1" maxLength:"200" example:"The setup is done"`
	Cascade        bool   `json:"cascade,omitempty" doc:"Also undo what it made: revoke its connections, remove the members it added, and take back the roles it added to other members. On a grant revoked already, this alone is done, recorded as grant.cascaded"`
}

// GrantRevokeOut acknowledges the revocation.
type GrantRevokeOut struct {
	Grant              GrantRef `json:"grant"`
	ConnectionsRevoked int      `json:"connections_revoked"`
	MembersRemoved     int      `json:"members_removed"`
	RolesRemoved       int      `json:"roles_removed" doc:"Roles a use of the grant added to members it did not make, taken back"`
	SessionsEnded      int      `json:"sessions_ended"`
	EventSeq           int64    `json:"event_seq"`
}

// provision.connection_add

// ProvisionConnectionAddIn adds a connection under a grant, as its grantee's
// session with the provision scope: connection.add's body within the
// ceiling, for the grantee, an agent it made under the grant, or an agent
// the grant names. The grantor is the connection's responsible human.
type ProvisionConnectionAddIn struct {
	Body ProvisionConnectionAddBody
}

// ProvisionConnectionAddBody is connection.add's body, with the grant.
type ProvisionConnectionAddBody struct {
	IdempotencyKey string   `json:"idempotency_key" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Required: only an agent's session calls it; a keyed replay withholds the code and command" example:"PA:provision:box-m"`
	Grant          string   `json:"grant" lint:"identifier" pattern:"^g_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The grant used" example:"g_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Agent          string   `json:"agent" lint:"text" minLength:"1" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" doc:"The grantee, an agent it made under the grant, or one the grant names" example:"impl-4"`
	HostLabel      string   `json:"host_label" lint:"text" minLength:"1" maxLength:"40" pattern:"^[A-Za-z0-9][A-Za-z0-9._-]{0,39}$" doc:"The label baton enroll must be given on that host" example:"box-m"`
	Workspaces     []string `json:"workspaces" lint:"identifier" minItems:"1" maxItems:"50" uniqueItems:"true" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"Within the grant's workspaces" example:"[\"PA\"]"`
	Scopes         []string `json:"scopes" lint:"identifier" minItems:"1" uniqueItems:"true" enum:"read,write,claim,decide,attach" doc:"Within the grant's scopes; never propose or provision" example:"[\"read\",\"write\"]"`
	AddressBinding string   `json:"address_binding,omitempty" lint:"identifier" enum:"subnet,exact" doc:"No looser than the grant's binding; the grant's when absent"`
	ExpiresInDays  int      `json:"expires_in_days,omitempty" minimum:"1" maximum:"3650" doc:"Days until its connection token expires: at the latest 90 days after the grant expires, which is also the default"`
}

// ProvisionConnectionAddOut holds the code and command, shown once to the
// caller (at most 1 KB), and the grant's use.
type ProvisionConnectionAddOut struct {
	Connection    ConnectionRef `json:"connection"`
	EnrolmentCode string        `json:"enrolment_code" secret:"true" doc:"Shown once: single use, valid 15 minutes, void after 5 failed attempts"`
	EnrollCommand string        `json:"enroll_command" secret:"true" doc:"Shown once: the baton enroll command to run on the host"`
	CodeExpiresAt int64         `json:"code_expires_at"`
	Grant         GrantUseRef   `json:"grant"`
	EventSeq      int64         `json:"event_seq"`
}

// GrantUseRef is a grant's count after a use.
type GrantUseRef struct {
	ID        string `json:"id" example:"g_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	UsedCount int    `json:"used_count"`
	MaxCount  int    `json:"max_count"`
}

// provision.member_add

// ProvisionMemberAddIn adds an agent member under a grant: a new agent,
// when the grant allows new agents, or one the grant names; access agent,
// with roles within the ceiling.
type ProvisionMemberAddIn struct {
	Body ProvisionMemberAddBody
}

// ProvisionMemberAddBody names the agent, the workspace and the roles.
type ProvisionMemberAddBody struct {
	IdempotencyKey string   `json:"idempotency_key" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Required: only an agent's session calls it" example:"PA:provision:impl-4"`
	Grant          string   `json:"grant" lint:"identifier" pattern:"^g_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The grant used" example:"g_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Agent          string   `json:"agent" lint:"text" minLength:"1" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" doc:"A new agent's handle, or an agent the grant names" example:"impl-4"`
	NewAgent       bool     `json:"new_agent,omitempty" doc:"Create the agent; the grant must allow new agents"`
	Workspace      string   `json:"workspace" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"One of the grant's workspaces" example:"PA"`
	Roles          []string `json:"roles,omitempty" lint:"text" maxItems:"20" uniqueItems:"true" minLength:"1" maxLength:"40" pattern:"^[A-Za-z0-9][A-Za-z0-9._-]{0,39}$" doc:"Within the grant's roles" example:"[\"implementer\"]"`
}

// ProvisionMemberAddOut acknowledges the member (at most 200 bytes): at
// the write limits the member's handle is cut to fit, marked truncated;
// the request named it whole.
type ProvisionMemberAddOut struct {
	Member       MemberRef   `json:"member"`
	AgentCreated bool        `json:"agent_created,omitempty"`
	Grant        GrantUseRef `json:"grant"`
	EventSeq     int64       `json:"event_seq"`
	Truncated    bool        `json:"truncated,omitempty" doc:"The member's handle was cut to fit 200 bytes; it is the one the request named"`
}
