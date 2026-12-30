package api

// Workspace grants (BAT-4, BAT-D134 A): a person who runs the server, on
// the web, lets one agent, over one connection, make a few workspaces
// before a date. The agent makes each with provision.workspace_create, and
// the giver is its admin. No agent gives, changes or ends a grant, nor
// proposes one. Every operation here but the list locks the instance stream.

const (
	// WorkspaceGrantMost and WorkspaceGrantDays are the most workspaces and
	// the most days a workspace grant allows.
	WorkspaceGrantMost = 5
	WorkspaceGrantDays = 30
	// WorkspaceGrantRowMax is the most bytes of a workspace_grant.list row:
	// it holds the whole grant, since no other read does.
	WorkspaceGrantRowMax = 1400
	// WorkspaceGrantConnections is the most connections workspace_grant.list
	// offers for a grant.
	WorkspaceGrantConnections = 50
)

// workspace_grant.create

// WorkspaceGrantCreateIn lets an agent make workspaces ahead of time.
type WorkspaceGrantCreateIn struct {
	Body WorkspaceGrantCreateBody
}

// WorkspaceGrantCreateBody is what the grant allows.
type WorkspaceGrantCreateBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	// Connection names the agent too: a connection is one agent's.
	Connection    string              `json:"connection" lint:"identifier" pattern:"^c_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The agent's connection that may use the grant, which holds provision; no other connection of that agent may. One live grant for a connection" example:"c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	MaxCount      int                 `json:"max_count" minimum:"1" maximum:"5" doc:"How many workspaces in all" example:"3"`
	ExpiresInDays int                 `json:"expires_in_days" minimum:"1" maximum:"30" doc:"Days until the grant expires" example:"7"`
	KeyPrefix     string              `json:"key_prefix,omitempty" lint:"identifier" maxLength:"9" pattern:"^[A-Z][A-Z0-9]{0,8}$" doc:"What each workspace's key starts with; any key when absent" example:"X"`
	Join          *WorkspaceGrantJoin `json:"join,omitempty" doc:"The agent also joins each workspace it makes, as an agent member with these roles, over this connection; absent, it can't enter them"`
}

// WorkspaceGrantJoin is how the agent joins each workspace it makes: never
// as its admin, owner or coordinator.
type WorkspaceGrantJoin struct {
	Roles  []string `json:"roles" lint:"text" minItems:"1" maxItems:"5" uniqueItems:"true" minLength:"1" maxLength:"40" pattern:"^[A-Za-z0-9][A-Za-z0-9._-]{0,39}$" doc:"The agent's role labels there; none that is or holds admin, owner, coordinator or operator, whatever its letter case, separators or digits (co-ordinator, 0wner, admin-2)" example:"[\"implementer\"]"`
	Scopes []string `json:"scopes,omitempty" lint:"identifier" uniqueItems:"true" enum:"read,write,claim,decide,propose,provision,attach,arcs_propose,arcs,arcs_approve" doc:"What the agent may do there: what the connection holds. Send what you were shown, and the grant is refused if the connection holds anything else by now; once it does, the grant makes nothing" example:"[\"read\",\"write\",\"provision\"]"`
}

// WorkspaceGrantCreateOut acknowledges the grant.
type WorkspaceGrantCreateOut struct {
	Grant     WorkspaceGrantRef `json:"grant"`
	Agent     string            `json:"agent" example:"coord-1"`
	Scopes    []string          `json:"scopes,omitempty" doc:"With join: what the agent may do in each workspace it makes" example:"[\"read\",\"write\",\"provision\"]"`
	ExpiresAt int64             `json:"expires_at"`
	EventSeq  int64             `json:"event_seq"`
}

// WorkspaceGrantRef names a workspace grant in an acknowledgement.
type WorkspaceGrantRef struct {
	ID      string `json:"id" example:"wg_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Version int64  `json:"version"`
}

// workspace_grant.end

// WorkspaceGrantEndIn ends a grant at once. The workspaces made stay.
type WorkspaceGrantEndIn struct {
	ID   string `path:"id" lint:"identifier" pattern:"^wg_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The grant's id" example:"wg_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Body WorkspaceGrantEndBody
}

// WorkspaceGrantEndBody holds the retry's key alone.
type WorkspaceGrantEndBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
}

// WorkspaceGrantEndOut acknowledges the end.
type WorkspaceGrantEndOut struct {
	Grant     WorkspaceGrantRef `json:"grant"`
	UsedCount int               `json:"used_count" doc:"How many workspaces it made, which stay"`
	EventSeq  int64             `json:"event_seq"`
}

// workspace_grant.list

// WorkspaceGrantListIn lists workspace grants: every one for an operator on
// the web, an agent's own for its session, none for anyone else. A page
// holds up to limit rows or 8 KB.
type WorkspaceGrantListIn struct {
	Agent       string `query:"agent" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" doc:"Only this agent's grants, and connections"`
	Connections bool   `query:"connections" doc:"Also the connections a grant may be given to, for an operator on the web: the form's choices"`
	Cursor      string `query:"cursor" maxLength:"512" doc:"The next_cursor of the previous page"`
	Limit       int    `query:"limit" minimum:"1" maximum:"200" default:"20" doc:"At most this many rows; a page also stops at 8 KB, keeping at least one row, and then carries next_cursor"`
}

// WorkspaceGrantListOut is one page: the live grants, newest first, then
// those that ended, expired or were used up in the last 30 days.
type WorkspaceGrantListOut struct {
	Grants     []WorkspaceGrantRow `json:"grants"`
	NextCursor string              `json:"next_cursor,omitempty" doc:"Absent on the last page"`
	Total      int                 `json:"total"`
	// Connections are beside the page's 8 KB.
	Connections      []WorkspaceGrantConnection `json:"connections,omitempty" doc:"With connections: the live connections of active agents that hold provision, by agent, at most 50; name the agent for the rest"`
	ConnectionsTotal int                        `json:"connections_total,omitempty" doc:"With connections: how many there are"`
}

// WorkspaceGrantRow is a workspace grant whole.
type WorkspaceGrantRow struct {
	ID         string   `json:"id" example:"wg_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Agent      string   `json:"agent" example:"coord-1"`
	Connection string   `json:"connection" example:"c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	HostLabel  string   `json:"host_label" example:"box-k"`
	Giver      string   `json:"giver" doc:"The admin of each workspace it makes" example:"lead"`
	State      string   `json:"state" enum:"live,used_up,expired,ended" doc:"Only a live grant makes a workspace"`
	UsedCount  int      `json:"used_count"`
	MaxCount   int      `json:"max_count"`
	KeyPrefix  string   `json:"key_prefix,omitempty" example:"X"`
	JoinRoles  []string `json:"join_roles,omitempty" doc:"What the agent joins each workspace as; absent when it joins none" example:"[\"implementer\"]"`
	JoinScopes []string `json:"join_scopes,omitempty" doc:"What it may do there" example:"[\"read\",\"write\",\"provision\"]"`
	// JoinChanged is a live grant's alone.
	JoinChanged bool                 `json:"join_changed,omitempty" doc:"The connection holds other permissions than join_scopes by now, so the grant makes nothing until it holds those again"`
	Made        []WorkspaceGrantMade `json:"made,omitempty" doc:"The workspaces it made, oldest first"`
	CreatedAt   int64                `json:"created_at"`
	ExpiresAt   int64                `json:"expires_at"`
	EndedAt     int64                `json:"ended_at,omitempty"`
	EndedBy     string               `json:"ended_by,omitempty" doc:"Who ended it, or did what ended it" example:"lead"`
	EndReason   string               `json:"end_reason,omitempty" enum:"ended,giver,agent,connection_revoked,connection_replaced" doc:"ended: a person ended it; giver: its giver no longer runs this server or is disabled; agent: its agent was disabled; connection_revoked and connection_replaced: its connection was revoked, by an admin for a workspace of theirs too, or enrolled anew with another token"`
	Version     int64                `json:"version"`
}

// WorkspaceGrantMade is a workspace a grant made.
type WorkspaceGrantMade struct {
	Workspace string `json:"workspace" example:"XA"`
	At        int64  `json:"at"`
}

// WorkspaceGrantConnection is a connection a grant may be given to.
type WorkspaceGrantConnection struct {
	ID        string   `json:"id" example:"c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Agent     string   `json:"agent" example:"coord-1"`
	HostLabel string   `json:"host_label" example:"box-k"`
	Scopes    []string `json:"scopes" doc:"What the agent may do in each workspace it joins over it" example:"[\"read\",\"write\",\"provision\"]"`
	ExpiresAt int64    `json:"expires_at,omitempty" doc:"When the connection expires, and with it a grant for longer; never when absent"`
	Grant     string   `json:"grant,omitempty" doc:"The live grant it has, which must end before another is given" example:"wg_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
}

// provision.workspace_create

// ProvisionWorkspaceCreateIn makes a workspace under a grant, as the
// session of the grant's connection.
type ProvisionWorkspaceCreateIn struct {
	Body ProvisionWorkspaceCreateBody
}

// ProvisionWorkspaceCreateBody names the grant and the workspace. Its admin
// and what the agent joins it as are the grant's to say.
type ProvisionWorkspaceCreateBody struct {
	IdempotencyKey string `json:"idempotency_key" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Required: only an agent's session calls it" example:"PA:workspace:XA"`
	Grant          string `json:"grant" lint:"identifier" pattern:"^wg_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The grant used" example:"wg_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Key            string `json:"key" lint:"identifier" minLength:"2" maxLength:"10" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"2 to 10 capital letters or digits, starting with a letter, and with the grant's prefix if it has one; one that is used, or that could be taken for another workspace's, is refused" example:"XA"`
	Name           string `json:"name" lint:"text" minLength:"1" maxLength:"80" doc:"As workspace.create's; no other workspace's" example:"Project A2"`
}

// ProvisionWorkspaceCreateOut acknowledges the workspace.
type ProvisionWorkspaceCreateOut struct {
	Workspace WorkspaceRef `json:"workspace"`
	Left      int          `json:"left" doc:"How many more workspaces the grant makes"`
	Joined    bool         `json:"joined,omitempty" doc:"The agent joined it: a session started from now on may name it"`
	EventSeq  int64        `json:"event_seq" doc:"The sequence number of workspace.created on the instance stream"`
}
