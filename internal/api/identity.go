package api

// Setup and accounts (plan section 2, section 4). Each of these locks the
// instance stream. A setup, invitation or password-reset link travels as
// "Authorization: Bearer <token>": the page reads it from the address's
// fragment, which never reaches a log, and sends it as the credential.

// SignedIn is what a sign-in returns beside its cookie: the person, their
// memberships and the CSRF token that cookie-authenticated writes send as
// X-CSRF-Token. It is at most 1 KB (plan section 9), so the memberships it
// lists are capped, the first in key order that fit, with
// memberships_count saying how many there are; auth.session lists them
// all (appendix C2; slice 1 ruling R14).
type SignedIn struct {
	Person           PersonView   `json:"person"`
	Memberships      []Membership `json:"memberships" doc:"The memberships, by workspace key; only the first of them when memberships_count is sent"`
	MembershipsCount int          `json:"memberships_count,omitempty" doc:"How many memberships the person has, sent when memberships lists only the first of them; auth.session lists them all"`
	Truncated        bool         `json:"truncated,omitempty" doc:"The memberships were cut to fit the answer; auth.session returns them all"`
	Session          SessionInfo  `json:"session"`
	CSRFToken        string       `json:"csrf_token" doc:"Sent as X-CSRF-Token on every cookie-authenticated request other than GET; derived from the session, so auth.session returns the same one"`
	EventSeq         int64        `json:"event_seq" doc:"The sequence number of the session.started event on the instance stream"`
}

// SessionInfo is the signed-in web session.
type SessionInfo struct {
	ID        string `json:"id" example:"s_01JA6Z3E4M7Q8R2S5T6V7W7K2F"`
	StartedAt int64  `json:"started_at"`
	ExpiresAt int64  `json:"expires_at" doc:"The absolute limit: 30 days after sign-in; 12 hours unseen also ends it"`
}

// PersonView is a person as their own account, or an operator, sees them.
// As a person.list row it is at most 360 bytes (appendix C2), so a long
// display name is cut, and the row says truncated; person.get returns it
// whole.
type PersonView struct {
	Handle      string `json:"handle" example:"lead"`
	DisplayName string `json:"display_name" example:"Lead"`
	Operator    bool   `json:"operator"`
	Theme       string `json:"theme" enum:"dark,light"`
	Palette     string `json:"palette" enum:"slate,graphite"`
	Shortcuts   bool   `json:"shortcuts"`
	// NeedsGroup is how the Dashboard groups the person's rows, remembered for
	// the person on every device (R464, R469).
	NeedsGroup string `json:"needs_group" enum:"kind,project" doc:"How the Dashboard groups the rows: kind, its sections (the default), or project"`
	// FoldSteps is which of a project's steps its page folds for the
	// person (BAT-D113): workspace follows each workspace's fold_steps.
	FoldSteps string `json:"fold_steps,omitempty" enum:"workspace,finished,all_but_active" doc:"Which steps a project's page folds for the person: workspace (the default) follows the workspace's fold_steps; finished or all_but_active comes first"`
	Disabled  bool   `json:"disabled,omitempty"`
	// Invitation says whether the person's invitation is still unused:
	// pending while the link is unused and unexpired, expired once the
	// latest one expired unused, and absent once the person has set a
	// password (R102).
	Invitation          string `json:"invitation,omitempty" enum:"pending,expired" doc:"pending while the invitation link is unused and unexpired, expired once the latest one expired unused; absent once the person has set a password"`
	InvitationExpiresAt int64  `json:"invitation_expires_at,omitempty" doc:"When a pending invitation's link expires"`
	Version             int64  `json:"version"`
	Truncated           bool   `json:"truncated,omitempty" doc:"The display name was cut to fit the row; person.get returns it whole"`
}

// AgentView is an agent as an operator, or an admin of a workspace it is
// in, sees it. As an agent.list row it is at most 360 bytes (appendix C2),
// so a long display name is cut, and the row says truncated; agent.get
// returns it whole.
type AgentView struct {
	Handle      string `json:"handle" example:"impl-1"`
	DisplayName string `json:"display_name" example:"Implementer 1"`
	Disabled    bool   `json:"disabled,omitempty"`
	Version     int64  `json:"version"`
	Truncated   bool   `json:"truncated,omitempty" doc:"The display name was cut to fit the row; agent.get returns it whole"`
	// MadeBy and MadeFor are who answers for the agent.
	MadeBy  string `json:"made_by,omitempty" doc:"Who made the agent, by handle, told to an operator and to an admin of made_for: they answer for it. An agent's handle is one that made it under a grant" example:"pat"`
	MadeFor string `json:"made_for,omitempty" doc:"The workspace it was made for, by key, told to an operator and to that workspace's admins; absent for one made for none or for several, or before Baton kept it" example:"PA"`
	// Hosts and Workspaces are agent.list's, so that a picker reads one
	// list (BAT-60).
	Hosts           []string `json:"hosts,omitempty" doc:"agent.list: the host labels of its live connections the caller sees (an operator every one, an admin those holding a workspace they administer); only the first that fit when hosts_count is sent" example:"[\"box-a\"]"`
	HostsCount      int      `json:"hosts_count,omitempty" doc:"How many host labels hosts would list, sent when it lists only the first that fit"`
	Workspaces      []string `json:"workspaces,omitempty" doc:"agent.list: the workspaces it is a member of that the caller may see (an operator every one, anyone else those they belong to); only the first that fit when workspaces_count is sent" example:"[\"PA\"]"`
	WorkspacesCount int      `json:"workspaces_count,omitempty" doc:"How many workspaces workspaces would list, sent when it lists only the first that fit"`
	InWorkspace     *bool    `json:"in_workspace,omitempty" doc:"agent.list with in: whether the agent is a member of that workspace, whatever workspaces lists"`
}

// setup.complete

// SetupCompleteIn creates the first operator with the setup link (sent as
// the bearer credential) and signs them in.
type SetupCompleteIn struct {
	Body SetupCompleteBody
}

// SetupCompleteBody is the first operator's account and the first
// workspace, which the operator administers (R364).
type SetupCompleteBody struct {
	Handle        string `json:"handle" lint:"text" minLength:"1" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" doc:"The operator's handle" example:"lead"`
	DisplayName   string `json:"display_name,omitempty" lint:"text" maxLength:"80" doc:"Defaults to the handle" example:"Lead"`
	Password      string `json:"password" lint:"secret" minLength:"12" maxLength:"256" doc:"12 to 256 characters, never equal to the handle"`
	WorkspaceKey  string `json:"workspace_key" lint:"identifier" minLength:"2" maxLength:"10" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The first workspace's key: 2 to 10 capital letters or digits, starting with a letter; unique, and the prefix of its ticket keys" example:"PA"`
	WorkspaceName string `json:"workspace_name" lint:"text" minLength:"1" maxLength:"80" doc:"The first workspace's name: free text" example:"Project A"`
}

// SetupCompleteOut sets the web session cookie.
type SetupCompleteOut struct {
	SetCookie string `header:"Set-Cookie" doc:"The web session cookie: HttpOnly, SameSite=Lax"`
	Body      SignedIn
}

// auth.login

// AuthLoginIn signs a human in. A wrong handle or password gets the same
// 401; failures are throttled per account and per client address.
type AuthLoginIn struct {
	Body AuthLoginBody
}

// AuthLoginBody is a handle and password.
type AuthLoginBody struct {
	Handle   string `json:"handle" lint:"text" minLength:"1" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" example:"lead"`
	Password string `json:"password" lint:"secret" minLength:"1" maxLength:"256"`
}

// AuthLoginOut sets the web session cookie.
type AuthLoginOut struct {
	SetCookie string `header:"Set-Cookie" doc:"The web session cookie: HttpOnly, SameSite=Lax"`
	Body      SignedIn
}

// auth.logout

// AuthLogoutIn ends the caller's web session.
type AuthLogoutIn struct{}

// AuthLogoutOut clears the cookie.
type AuthLogoutOut struct {
	SetCookie string `header:"Set-Cookie" doc:"Clears the web session cookie"`
	Body      AuthLogoutReply
}

// AuthLogoutReply acknowledges a sign-out.
type AuthLogoutReply struct {
	Session  SessionEnded `json:"session"`
	EventSeq int64        `json:"event_seq"`
}

// auth.session

// AuthSessionIn reads the caller's web session.
type AuthSessionIn struct{}

// AuthSessionOut is the signed-in person, their operator flag, memberships,
// theme, palette, shortcuts and the Dashboard's grouping, and the CSRF
// token. The token is computed from the cookie on every call, so a reload
// or a second tab gets the same one.
type AuthSessionOut struct {
	Person      PersonView   `json:"person"`
	Memberships []Membership `json:"memberships"`
	Session     SessionInfo  `json:"session"`
	CSRFToken   string       `json:"csrf_token" doc:"Sent as X-CSRF-Token on every cookie-authenticated request other than GET"`
}

// me.update

// MeUpdateIn changes the caller's display name, theme, palette, shortcuts,
// the Dashboard's grouping or which steps fold.
type MeUpdateIn struct {
	Body MeUpdateBody
}

// MeUpdateBody names only what changes.
type MeUpdateBody struct {
	IdempotencyKey  string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once (appendix A8)"`
	ExpectedVersion *int64 `json:"expected_version,omitempty" minimum:"1" doc:"The person's version as last read; required (428 without it)"`
	DisplayName     string `json:"display_name,omitempty" lint:"text" minLength:"1" maxLength:"80" example:"Lead"`
	Theme           string `json:"theme,omitempty" lint:"identifier" enum:"dark,light"`
	Palette         string `json:"palette,omitempty" lint:"identifier" enum:"slate,graphite"`
	Shortcuts       *bool  `json:"shortcuts,omitempty"`
	NeedsGroup      string `json:"needs_group,omitempty" lint:"identifier" enum:"kind,project" doc:"How the Dashboard groups the rows: kind or project"`
	FoldSteps       string `json:"fold_steps,omitempty" lint:"identifier" enum:"workspace,finished,all_but_active" doc:"Which steps a project's page folds: workspace follows the workspace's fold_steps; finished or all_but_active comes first"`
}

// MeUpdateOut acknowledges the change.
type MeUpdateOut struct {
	Person   PersonRef `json:"person"`
	EventSeq int64     `json:"event_seq"`
}

// me.password_change

// MePasswordChangeIn changes the caller's password. It needs the current
// one, and ends the human's other web sessions.
type MePasswordChangeIn struct {
	Body MePasswordChangeBody
}

// MePasswordChangeBody holds the current and the new password.
type MePasswordChangeBody struct {
	CurrentPassword string `json:"current_password" lint:"secret" minLength:"1" maxLength:"256"`
	NewPassword     string `json:"new_password" lint:"secret" minLength:"12" maxLength:"256" doc:"12 to 256 characters, never equal to the handle"`
}

// MePasswordChangeOut acknowledges the change.
type MePasswordChangeOut struct {
	Person        PersonRef `json:"person"`
	SessionsEnded int       `json:"sessions_ended" doc:"The human's other web sessions, now ended"`
	EventSeq      int64     `json:"event_seq"`
}

// person.create

// PersonCreateIn creates a person's account, which gets a 24-hour
// invitation link shown once.
type PersonCreateIn struct {
	Body PersonCreateBody
}

// PersonCreateBody describes the new person.
type PersonCreateBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once; a keyed replay withholds the invitation link"`
	Handle         string `json:"handle" lint:"text" minLength:"1" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" doc:"Unique among people and agents; \"me\" and \"system\" are reserved" example:"dev-1"`
	DisplayName    string `json:"display_name,omitempty" lint:"text" maxLength:"80" doc:"Defaults to the handle"`
	Operator       bool   `json:"operator,omitempty" doc:"May administer the instance's accounts, connections and workspaces"`
}

// PersonCreateOut acknowledges the new person, with the invitation link,
// shown once.
type PersonCreateOut struct {
	Person              PersonCreated `json:"person"`
	InvitationLink      string        `json:"invitation_link,omitempty" secret:"true" doc:"Shown once: <public_url>/invite#<token>&handle=<handle>, valid 24 hours; person.reset_link issues a new one"`
	InvitationExpiresAt int64         `json:"invitation_expires_at,omitempty"`
	EventSeq            int64         `json:"event_seq"`
}

// PersonCreated names the new person.
type PersonCreated struct {
	Handle  string `json:"handle" example:"dev-1"`
	Version int64  `json:"version"`
}

// person.list

// PersonListIn lists people, by handle: every one for an operator, those in
// the caller's workspaces for an admin. A page holds up to limit rows or
// 8 KB, whichever comes first (appendix C2; slice 1 ruling R14).
type PersonListIn struct {
	Workspace string `query:"workspace" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"Only members of this workspace"`
	Cursor    string `query:"cursor" maxLength:"512" doc:"The next_cursor of the previous page"`
	Limit     int    `query:"limit" minimum:"1" maximum:"200" default:"20" doc:"At most this many rows; a page also stops at 8 KB, keeping at least one row, and then carries next_cursor"`
}

// PersonListOut is one page.
type PersonListOut struct {
	People     []PersonView `json:"people"`
	NextCursor string       `json:"next_cursor,omitempty" doc:"Absent on the last page"`
	Total      int          `json:"total"`
}

// person.get

// PersonGetIn reads one person whole, as person.list would list them: any
// for an operator, those in the caller's workspaces for an admin.
type PersonGetIn struct {
	Handle string `path:"handle" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" example:"dev-1"`
}

// PersonGetOut is the person, with their whole display name.
type PersonGetOut struct {
	Person PersonView `json:"person"`
}

// person.update

// PersonUpdateIn changes a person's display name, operator flag or
// disabled state. Disabling ends their sessions and revokes their tokens
// in the same command.
type PersonUpdateIn struct {
	Handle string `path:"handle" lint:"text" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" example:"dev-1"`
	Body   PersonUpdateBody
}

// PersonUpdateBody names only what changes.
type PersonUpdateBody struct {
	IdempotencyKey  string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	ExpectedVersion *int64 `json:"expected_version,omitempty" minimum:"1" doc:"The person's version as last read; required (428 without it)"`
	DisplayName     string `json:"display_name,omitempty" lint:"text" minLength:"1" maxLength:"80"`
	Operator        *bool  `json:"operator,omitempty"`
	Disabled        *bool  `json:"disabled,omitempty" doc:"Disabling ends the person's sessions and revokes their tokens"`
}

// PersonUpdateOut acknowledges the change.
type PersonUpdateOut struct {
	Person        PersonUpdated `json:"person"`
	SessionsEnded int           `json:"sessions_ended,omitempty"`
	EventSeq      int64         `json:"event_seq"`
}

// PersonUpdated names the changed person.
type PersonUpdated struct {
	Handle   string `json:"handle"`
	Version  int64  `json:"version"`
	Disabled bool   `json:"disabled,omitempty"`
}

// person.reset_link

// PersonResetLinkIn issues a single-use password-reset link, valid 24
// hours, and voids the person's earlier invitation and reset links.
type PersonResetLinkIn struct {
	Handle string `path:"handle" lint:"text" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" example:"dev-1"`
}

// PersonResetLinkOut holds the link, shown once.
type PersonResetLinkOut struct {
	Person             string `json:"person" doc:"The person's handle"`
	ResetLink          string `json:"reset_link" secret:"true" doc:"Shown once: <public_url>/reset#<token>&handle=<handle>, valid 24 hours"`
	ResetLinkExpiresAt int64  `json:"reset_link_expires_at"`
	EventSeq           int64  `json:"event_seq"`
}

// agent.create

// AgentCreateIn creates an agent: an operator any, a workspace's admin one
// for that workspace, a member of it from the same write. It is proposable
// without a workspace: an agent may propose it, and an operator approves it
// by sending it with "proposal".
type AgentCreateIn struct {
	Body AgentCreateBody
}

// AgentCreateBody describes the new agent.
type AgentCreateBody struct {
	IdempotencyKey string   `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	Proposal       string   `json:"proposal,omitempty" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-P[1-9][0-9]{0,17}$" doc:"Approves this proposal: the body must be the one proposed (422 proposal_mismatch)" example:"PA-P7"`
	Handle         string   `json:"handle" lint:"text" minLength:"1" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" doc:"Unique among people and agents; \"me\" and \"system\" are reserved. One that could be taken for another's (l, i and 1 read alike, as do o and 0, and -, _ and . are read over, but for a dot between two digits) is refused to an admin, 400 naming it in like when they may see it, and an operator confirms it; one in use is refused with taken true" example:"impl-1"`
	DisplayName    string   `json:"display_name,omitempty" lint:"text" maxLength:"80" doc:"Defaults to the handle"`
	Workspace      string   `json:"workspace,omitempty" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace it is made for, by key: the agent is a member there, with access agent, from the same write. A person who doesn't run the server must name one they administer, whose admins together make 10 agents in 30 days (403 access_required with limit and next_at past that; an operator's own don't count). No proposal names one" example:"PA"`
	Roles          []string `json:"roles,omitempty" lint:"text" maxItems:"20" uniqueItems:"true" minLength:"1" maxLength:"40" pattern:"^[A-Za-z0-9][A-Za-z0-9._-]{0,39}$" doc:"Its role labels in workspace, as member.add takes them" example:"[\"implementer\"]"`
	Confirm        []string `json:"confirm,omitempty" lint:"identifier" uniqueItems:"true" enum:"like_handle" doc:"An operator's tick: the handle could be taken for the one the refusal names in like, and the agent is made all the same"`
}

// AgentCreateOut acknowledges the new agent.
type AgentCreateOut struct {
	Agent    AgentCreated `json:"agent"`
	EventSeq int64        `json:"event_seq"`
}

// AgentCreated names the new agent.
type AgentCreated struct {
	Handle  string `json:"handle" example:"impl-1"`
	Version int64  `json:"version"`
}

// agent.list

// AgentListIn lists agents, by handle: every one for an operator, those in
// the caller's workspaces for an admin. A page holds up to limit rows or
// 8 KB, whichever comes first (appendix C2; slice 1 ruling R14).
type AgentListIn struct {
	Workspace string `query:"workspace" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"Only members of this workspace"`
	Q         string `query:"q" maxLength:"40" doc:"Only agents whose handle, or the host label of a live connection the caller sees, contains this text, ignoring case; refused when more than 500 live connections' host labels contain it"`
	In        string `query:"in" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"Say in each row's in_workspace whether the agent is a member of this workspace, which the caller administers (or any, for an operator)"`
	Cursor    string `query:"cursor" maxLength:"512" doc:"The next_cursor of the previous page"`
	Limit     int    `query:"limit" minimum:"1" maximum:"200" default:"20" doc:"At most this many rows; a page also stops at 8 KB, keeping at least one row, and then carries next_cursor"`
}

// AgentListOut is one page.
type AgentListOut struct {
	Agents     []AgentView `json:"agents"`
	NextCursor string      `json:"next_cursor,omitempty" doc:"Absent on the last page"`
	Total      int         `json:"total"`
}

// agent.get

// AgentGetIn reads one agent whole, as agent.list would list it: any for
// an operator, those in the caller's workspaces for an admin.
type AgentGetIn struct {
	Handle string `path:"handle" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" example:"impl-1"`
}

// AgentGetOut is the agent, with its whole display name.
type AgentGetOut struct {
	Agent AgentView `json:"agent"`
}

// agent.update

// AgentUpdateIn changes an agent's display name or disabled state.
// Disabling ends its sessions and revokes its tokens in the same command.
type AgentUpdateIn struct {
	Handle string `path:"handle" lint:"text" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" example:"impl-1"`
	Body   AgentUpdateBody
}

// AgentUpdateBody names only what changes.
type AgentUpdateBody struct {
	IdempotencyKey  string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	ExpectedVersion *int64 `json:"expected_version,omitempty" minimum:"1" doc:"The agent's version as last read; required (428 without it)"`
	DisplayName     string `json:"display_name,omitempty" lint:"text" minLength:"1" maxLength:"80"`
	Disabled        *bool  `json:"disabled,omitempty" doc:"Disabling ends the agent's sessions and revokes its tokens"`
}

// AgentUpdateOut acknowledges the change.
type AgentUpdateOut struct {
	Agent         AgentUpdated `json:"agent"`
	SessionsEnded int          `json:"sessions_ended,omitempty"`
	EventSeq      int64        `json:"event_seq"`
}

// AgentUpdated names the changed agent.
type AgentUpdated struct {
	Handle   string `json:"handle"`
	Version  int64  `json:"version"`
	Disabled bool   `json:"disabled,omitempty"`
}

// password.link_accept

// PasswordLinkAcceptIn sets a password from an invitation or reset link
// (sent as the bearer credential), then signs in.
type PasswordLinkAcceptIn struct {
	Body PasswordLinkAcceptBody
}

// PasswordLinkAcceptBody is the new password.
type PasswordLinkAcceptBody struct {
	Password    string `json:"password" lint:"secret" minLength:"12" maxLength:"256" doc:"12 to 256 characters, never equal to the handle"`
	DisplayName string `json:"display_name,omitempty" lint:"text" maxLength:"80" doc:"Sets the display name too, when accepting an invitation"`
	// EndTokens, with a reset link, also revokes the account's personal
	// tokens and ends the CLI sessions they started: a reset after a
	// suspected compromise leaves no stolen token working.
	EndTokens bool `json:"end_tokens,omitempty" doc:"With a reset link: also revoke the account's personal tokens, ending the CLI sessions they started"`
}

// PasswordLinkAcceptOut sets the web session cookie.
type PasswordLinkAcceptOut struct {
	SetCookie string `header:"Set-Cookie" doc:"The web session cookie: HttpOnly, SameSite=Lax"`
	Body      SignedIn
}
