package api

import (
	"baton/internal/problem"
	"baton/internal/workflow"
)

// Workspaces, config and members (plan section 2, section 5). workspace.create
// locks the instance stream; the rest lock the workspace named by {ws}.

// workspace.create

// WorkspaceCreateIn creates a workspace with the Basic config and names its
// first admin, who holds role owner (appendix A6).
type WorkspaceCreateIn struct {
	Body WorkspaceCreateBody
}

// WorkspaceCreateBody describes the new workspace.
type WorkspaceCreateBody struct {
	IdempotencyKey string         `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	Proposal       string         `json:"proposal,omitempty" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-P[1-9][0-9]{0,17}$" doc:"Approves this proposal: the body must be the one proposed (422 proposal_mismatch), and admin the approver (403 access_required)" example:"PA-P7"`
	Key            string         `json:"key" lint:"identifier" minLength:"2" maxLength:"10" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"2 to 10 capital letters or digits, starting with a letter; unique, and the prefix of its ticket keys" example:"PA"`
	Name           string         `json:"name" lint:"text" minLength:"1" maxLength:"80" doc:"Free text, without control characters, line breaks, formatting characters or blank letters, which a reader does not see, but for the joiners U+200C and U+200D and the variation selectors" example:"Project A"`
	Admin          string         `json:"admin" lint:"text" minLength:"1" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" doc:"The handle of a human who becomes its first admin, with role owner; in a proposal, the person who will approve it: one who runs this server and is a member of the proposal's workspace" example:"lead"`
	Join           *WorkspaceJoin `json:"join,omitempty" doc:"Only in an agent's proposal: approving it also lets that agent into the workspace, as an agent member with these roles, over the connection it proposes from"`
}

// WorkspaceJoin lets the agent that proposes a workspace into it as it is
// approved: never as its admin, owner or coordinator.
type WorkspaceJoin struct {
	Roles  []string `json:"roles" lint:"text" minItems:"1" maxItems:"5" uniqueItems:"true" minLength:"1" maxLength:"40" pattern:"^[A-Za-z0-9][A-Za-z0-9._-]{0,39}$" doc:"The agent's role labels there; none that is or holds admin, owner, coordinator or operator, whatever its letter case, separators or digits (co-ordinator, 0wner, admin-2)" example:"[\"implementer\"]"`
	Scopes []string `json:"scopes,omitempty" lint:"identifier" uniqueItems:"true" enum:"read,write,claim,decide,propose,provision,attach,arcs_propose,arcs,arcs_approve" doc:"What the agent may do there: what that connection holds. Leave it out of a proposal, and proposal.create fills it in; once the connection holds anything else, the proposal can't be approved" example:"[\"read\",\"write\",\"propose\"]"`
}

// WorkspaceCreateOut acknowledges the new workspace.
type WorkspaceCreateOut struct {
	Workspace WorkspaceRef `json:"workspace"`
	EventSeq  int64        `json:"event_seq" doc:"The sequence number of workspace.created on the instance stream"`
}

// WorkspaceRef names a workspace in an acknowledgement.
type WorkspaceRef struct {
	Key     string `json:"key" example:"PA"`
	Version int64  `json:"version"`
}

// workspace.list

// WorkspaceListIn lists the caller's workspaces, by key; an operator's
// lists all. A page holds up to limit rows or 8 KB, whichever comes first
// (appendix C2; slice 1 ruling R14).
type WorkspaceListIn struct {
	Cursor string `query:"cursor" maxLength:"512" doc:"The next_cursor of the previous page"`
	Limit  int    `query:"limit" minimum:"1" maximum:"200" default:"20" doc:"At most this many rows; a page also stops at 8 KB, keeping at least one row, and then carries next_cursor"`
	// Archived lists the archived workspaces instead (R364): an operator's
	// alone; anyone else's list is then empty.
	Archived bool `query:"archived" doc:"The archived workspaces instead of the live ones; an operator's, in a web session; anyone else's list is then empty"`
}

// WorkspaceListOut is one page, by key.
type WorkspaceListOut struct {
	Workspaces []WorkspaceSummary `json:"workspaces"`
	NextCursor string             `json:"next_cursor,omitempty" doc:"Absent on the last page"`
	Total      int                `json:"total" doc:"Workspaces the caller sees"`
}

// WorkspaceSummary is one workspace on the home page: at most 360 bytes
// (appendix C2), so a long name or many long role labels are cut, and the
// row is marked truncated.
type WorkspaceSummary struct {
	Key         string   `json:"key" example:"PA"`
	Name        string   `json:"name" example:"Project A"`
	Access      string   `json:"access,omitempty" enum:"admin,member,viewer,agent" doc:"The caller's access; absent for an operator who is not a member"`
	Roles       []string `json:"roles,omitempty" doc:"The caller's role labels there; only the first of them when roles_count is sent"`
	RolesCount  int      `json:"roles_count,omitempty" doc:"How many role labels the caller holds there, sent when roles lists only the first of them"`
	Admins      []string `json:"admins,omitempty" doc:"Whom to ask there: its admins, by handle, at most five and as many as fit the row. Sent only to an operator who is not a member, in a web session, as a refusal's who_can names them" example:"[\"ada\"]"`
	OpenTickets int      `json:"open_tickets" doc:"Tickets not in a done or closed state"`
	Truncated   bool     `json:"truncated,omitempty" doc:"The name or the role labels were cut to fit the row; workspace.get returns them whole"`
	ArchivedAt  int64    `json:"archived_at,omitempty" doc:"When an operator archived it, in Unix milliseconds; sent only in an archived=true list"`
}

// workspace.archive and workspace.restore

// WorkspaceArchiveIn archives a workspace (R364): it leaves every list,
// its agents' sessions end, and it takes no writes until restored.
type WorkspaceArchiveIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Body WorkspaceArchiveBody
}

// WorkspaceArchiveBody is workspace.archive's body.
type WorkspaceArchiveBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
}

// WorkspaceArchiveOut acknowledges the archive.
type WorkspaceArchiveOut struct {
	Workspace     WorkspaceRef `json:"workspace"`
	ArchivedAt    int64        `json:"archived_at" doc:"When it was archived, in Unix milliseconds"`
	SessionsEnded int          `json:"sessions_ended" doc:"The live sessions acting in it that ended, end_reason workspace_archived"`
	EventSeq      int64        `json:"event_seq" doc:"The sequence number of workspace.archived on the instance stream"`
}

// WorkspaceRestoreIn restores an archived workspace whole (R364).
type WorkspaceRestoreIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Body WorkspaceRestoreBody
}

// WorkspaceRestoreBody is workspace.restore's body.
type WorkspaceRestoreBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
}

// WorkspaceRestoreOut acknowledges the restore.
type WorkspaceRestoreOut struct {
	Workspace WorkspaceRef `json:"workspace"`
	EventSeq  int64        `json:"event_seq" doc:"The sequence number of workspace.restored on the instance stream"`
}

// workspace.get

// WorkspaceGetIn reads one workspace.
type WorkspaceGetIn struct {
	WS string `path:"ws" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
}

// WorkspaceGetOut is the workspace.
type WorkspaceGetOut struct {
	Workspace WorkspaceView `json:"workspace"`
}

// WorkspaceView is a workspace as its members see it.
type WorkspaceView struct {
	Key           string      `json:"key" example:"PA"`
	Name          string      `json:"name" example:"Project A"`
	Version       int64       `json:"version"`
	ConfigVersion int64       `json:"config_version"`
	HeadSeq       int64       `json:"head_seq" doc:"The workspace's latest event sequence number"`
	Membership    *Membership `json:"membership,omitempty" doc:"The caller's own membership, when it has one"`
	CreatedAt     int64       `json:"created_at"`
}

// config.get

// ConfigGetIn reads a workspace's config.
type ConfigGetIn struct {
	WS string `path:"ws" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
}

// ConfigGetOut is the config at its version.
type ConfigGetOut struct {
	Workspace     string          `json:"workspace" example:"PA"`
	ConfigVersion int64           `json:"config_version" doc:"Send it as expected_version to config.change"`
	Config        workflow.Config `json:"config"`
	// ArcWorkflowEffective is read only: config.change takes the config.
	ArcWorkflowEffective workflow.Workflow `json:"arc_workflow_effective" doc:"The arc workflow in force: the config's arc_workflow, or the default arc workflow when it sets none. Read only; config.change takes the config alone"`
	// AgentRulesDefault is read only, as ArcWorkflowEffective is (R408).
	AgentRulesDefault string `json:"agent_rules_default" format:"markdown" doc:"The agent rules a new workspace starts with, how to write an arc's plan among them, which Config's Use the default agent rules fills in to edit before saving. Read only; config.change takes the config alone"`
}

// config.validate

// ConfigValidateIn checks a proposed config as config.change would, without
// storing it: a dry run that changes nothing, takes no lock and records no
// event. A config_invalid refusal lists what fits its 1.5 KB and names this
// operation for the rest (appendix C2; slice 1 ruling R14).
type ConfigValidateIn struct {
	WS   string `path:"ws" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Full bool   `query:"full" doc:"Every change, rather than the first 40"`
	Body ConfigValidateBody
}

// ConfigValidateBody is the config to check.
type ConfigValidateBody struct {
	Config workflow.Config `json:"config" doc:"The whole config, as config.change takes it"`
	// StateMap maps each removed state to the kept state its tickets move
	// to, as config.change takes it (slice 2d plan, section 2).
	StateMap workflow.StateMap `json:"state_map,omitempty" maxProperties:"50" doc:"Each removed state to the kept state its tickets move to"`
}

// ConfigValidateOut is every problem config.change would report, at once:
// none when the config is valid. The whole answer is at most a 64 KB page
// (R176): the violations first, never cut below the first that names each
// state, then the changes, the effects and the warnings, each cut counted.
type ConfigValidateOut struct {
	Workspace     string              `json:"workspace" example:"PA"`
	ConfigVersion int64               `json:"config_version" doc:"The stored config's version: send it as expected_version to config.change"`
	Valid         bool                `json:"valid" doc:"config.change would accept the config"`
	Problems      int                 `json:"problems" doc:"How many problems the config has, listed or not"`
	Violations    []problem.Violation `json:"violations" doc:"Every problem, as a config_invalid refusal's violations list them, or as many as the 64 KB page holds, at least one a state"`
	// Changes, Effects and Warnings are the editor's preview (slice 2d
	// plan, section 2): the changes keyed by state key and move, never by
	// array index, what each state's tickets undergo, and what is allowed
	// but worth a look. Each lists what the page holds after the parts
	// before it, and counts the rest.
	Changes      []workflow.Change   `json:"changes" doc:"The changes, keyed by state key and move: at most 40, or with full=true as many as the page holds"`
	ChangesMore  int                 `json:"changes_more,omitempty" doc:"Changes not listed"`
	Effects      []StateEffect       `json:"effects,omitempty" doc:"What each state's tickets undergo"`
	EffectsMore  int                 `json:"effects_more,omitempty" doc:"States' effects not listed"`
	Warnings     []problem.Violation `json:"warnings" doc:"What is allowed but worth a look; never refuses. floor_lowered comes first, one for each way the config lowers the human-only floor (R398): detail says in plain words what agents gain, naming states by their labels, and field names the setting, a move as the changes key it (moves.<from>-><to>) and a state as states.<name>, an arc workflow's under arc_workflow. (arc_workflow.moves.<from>-><to>, arc_workflow.states.<name>, arc_workflow.initial). state_unreachable, dead_end and approve_into_done name a state, wip_below_count its WIP limit, required_fields_added its required fields; shape_move_missing, on agents_may_shape, names the move from idea to to-shape that agents_may_shape opens when it is on and the arc workflow in force has no such move; coordinator_move_added, while coordinators are named, names each people-only move the change adds and the coordinator power it falls under; while coordinators are named, closed_without_exit names each closed state of the ticket workflow with no move out, and restore_move_missing each of the arc workflow's in force (arc_workflow.states.<name>), a dropped project with no Restore, as a coordinator's move into either has no undo"`
	WarningsMore int                 `json:"warnings_more,omitempty" doc:"Warnings not listed"`
}

// config.change

// ConfigChangeIn replaces a workspace's config, whole. Every problem in it
// is reported at once (422 config_invalid).
type ConfigChangeIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Body ConfigChangeBody
}

// ConfigChangeBody is the new config and the version it replaces.
type ConfigChangeBody struct {
	IdempotencyKey  string          `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	Proposal        string          `json:"proposal,omitempty" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-P[1-9][0-9]{0,17}$" doc:"Approves this proposal: the body must be the one proposed (422 proposal_mismatch)" example:"PA-P7"`
	ExpectedVersion *int64          `json:"expected_version,omitempty" minimum:"1" doc:"The config_version as last read; required (428 without it)"`
	Config          workflow.Config `json:"config" lint:"text" doc:"The whole config; every string in it is linted as text. A name it adds or edits, such as a state's key or label, a move's label or a type, holds no character a reader does not see, as a workspace's name (config_invalid, naming the field); one the config in force has in that place stays"`
	// StateMap remaps each ticket in a removed state, in the same command
	// (slice 2d plan, section 2).
	StateMap workflow.StateMap `json:"state_map,omitempty" lint:"text" maxProperties:"50" doc:"Each removed state to the kept state its tickets move to, in the same command"`
}

// ConfigChangeOut acknowledges the change.
type ConfigChangeOut struct {
	Workspace     string `json:"workspace" example:"PA"`
	ConfigVersion int64  `json:"config_version"`
	// WaitsAdded counts the approval waits turning awaits_human on for an
	// occupied state added, one per ticket in it (slice 2c plan, ruling
	// 28).
	WaitsAdded int `json:"waits_added,omitempty" doc:"Approval waits added, one per ticket in a state turned to await a human"`
	// WaitsCancelled and Remapped count what a state map and an
	// awaits_human turned off did (slice 2d plan, section 2).
	WaitsCancelled int   `json:"waits_cancelled,omitempty" doc:"Approval waits cancelled"`
	Remapped       int   `json:"remapped,omitempty" doc:"Tickets moved from a removed state"`
	EventSeq       int64 `json:"event_seq"`
}

// member.list

// MemberListIn lists a workspace's members, by handle. A page holds up to
// limit rows or 8 KB, whichever comes first (appendix C2; slice 1 ruling
// R14).
type MemberListIn struct {
	WS     string `path:"ws" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Cursor string `query:"cursor" maxLength:"512" doc:"The next_cursor of the previous page"`
	Limit  int    `query:"limit" minimum:"1" maximum:"200" default:"20" doc:"At most this many rows; a page also stops at 8 KB, keeping at least one row, and then carries next_cursor"`
}

// MemberListOut is one page, by handle.
type MemberListOut struct {
	Workspace  string       `json:"workspace" example:"PA"`
	Members    []MemberView `json:"members"`
	NextCursor string       `json:"next_cursor,omitempty" doc:"Absent on the last page"`
	Total      int          `json:"total" doc:"The workspace's members"`
}

// MemberView is one member. As a member.list row it is at most 360 bytes
// (appendix C2), so a long display name or many long role labels are cut,
// and the row is marked truncated; member.get returns it whole.
type MemberView struct {
	Handle      string   `json:"handle" example:"impl-1"`
	Kind        string   `json:"kind" enum:"human,agent"`
	DisplayName string   `json:"display_name"`
	Access      string   `json:"access" enum:"admin,member,viewer,agent"`
	Arcs        string   `json:"arcs,omitempty" enum:"propose,edit" doc:"A person's arcs permission: propose (propose only) or edit, an admin's edit; absent for none and for an agent, whose level is its connection's"`
	Roles       []string `json:"roles" example:"[\"implementer\"]" doc:"The role labels held; only the first of them when roles_count is sent"`
	RolesCount  int      `json:"roles_count,omitempty" doc:"How many role labels the member holds, sent when roles lists only the first of them"`
	Version     int64    `json:"version" doc:"Send it as expected_version to member.update and member.remove"`
	Truncated   bool     `json:"truncated,omitempty" doc:"The display name or the role labels were cut to fit the row; member.get returns them whole"`
	Disabled    bool     `json:"disabled,omitempty" doc:"True when the member's account is disabled; absent otherwise"`
	// LiveConnection is member.get's alone, and an agent's.
	LiveConnection *bool `json:"live_connection,omitempty" doc:"member.get of an agent: whether it has a live connection to this workspace, one confirmed by a person who may write here, enrolled, not revoked and not expired. Absent for a person, and from every other reply"`
}

// member.get

// MemberGetIn reads one member, whole.
type MemberGetIn struct {
	WS     string `path:"ws" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Handle string `path:"handle" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" example:"impl-1"`
}

// MemberGetOut is the member, with every role label and the whole display
// name, and whether an agent has a live connection.
type MemberGetOut struct {
	Workspace string     `json:"workspace" example:"PA"`
	Member    MemberView `json:"member"`
}

// member.add

// MemberAddIn adds a person or an agent to a workspace with an access level and
// free role labels.
type MemberAddIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Body MemberAddBody
}

// MemberAddBody names the person or agent and its access.
type MemberAddBody struct {
	IdempotencyKey string   `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	Proposal       string   `json:"proposal,omitempty" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-P[1-9][0-9]{0,17}$" doc:"Approves this proposal: the body must be the one proposed (422 proposal_mismatch)" example:"PA-P7"`
	Handle         string   `json:"handle" lint:"text" minLength:"1" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" doc:"An existing person or agent; an unknown one gets 422 invalid_reference" example:"impl-1"`
	Access         string   `json:"access" lint:"identifier" enum:"admin,member,viewer,agent" doc:"Humans are admin, member or viewer; agents are agent, or admin, which only an admin gives (a person on the web, or an agent holding Admin there), never a proposal"`
	Roles          []string `json:"roles,omitempty" lint:"text" maxItems:"20" uniqueItems:"true" minLength:"1" maxLength:"40" pattern:"^[A-Za-z0-9][A-Za-z0-9._-]{0,39}$" doc:"Free role labels" example:"[\"implementer\"]"`
}

// MemberAddOut acknowledges the membership.
type MemberAddOut struct {
	Member   MemberRef `json:"member"`
	EventSeq int64     `json:"event_seq"`
}

// MemberRef names a membership in an acknowledgement.
type MemberRef struct {
	Workspace string `json:"workspace" example:"PA"`
	Handle    string `json:"handle" example:"impl-1"`
	Version   int64  `json:"version"`
}

// member.update

// MemberUpdateIn changes a member's access or role labels. A change that
// would leave the workspace with no human admin gets 422 last_admin.
type MemberUpdateIn struct {
	WS     string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Handle string `path:"handle" lint:"text" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" example:"impl-1"`
	Body   MemberUpdateBody
}

// MemberUpdateBody names only what changes.
type MemberUpdateBody struct {
	IdempotencyKey  string    `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	Proposal        string    `json:"proposal,omitempty" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-P[1-9][0-9]{0,17}$" doc:"Approves this proposal: the body must be the one proposed (422 proposal_mismatch)" example:"PA-P7"`
	ExpectedVersion *int64    `json:"expected_version,omitempty" minimum:"1" doc:"The membership's version as last read; required (428 without it)"`
	Access          string    `json:"access,omitempty" lint:"identifier" enum:"admin,member,viewer,agent" doc:"A human's is admin, member or viewer; an agent's agent, or admin, which only an admin gives (a person on the web, or an agent holding Admin there), never a proposal"`
	Roles           *[]string `json:"roles,omitempty" lint:"text" maxItems:"20" uniqueItems:"true" minLength:"1" maxLength:"40" pattern:"^[A-Za-z0-9][A-Za-z0-9._-]{0,39}$" doc:"Replaces the role labels; [] removes them all"`
	// Arcs is a person's level of the arcs permission (arcs plan, ruling
	// 6; BAT-D40): an admin gives or removes it, and admins hold edit.
	Arcs string `json:"arcs,omitempty" lint:"identifier" enum:"none,propose,edit" doc:"A person's arcs permission: none, propose (propose only) or edit"`
}

// MemberUpdateOut acknowledges the change.
type MemberUpdateOut struct {
	Member   MemberRef `json:"member"`
	EventSeq int64     `json:"event_seq"`
}

// member.remove

// MemberRemoveIn removes a member from a workspace. Its sessions keep no
// acting role there, so their next write there is refused.
type MemberRemoveIn struct {
	WS     string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Handle string `path:"handle" lint:"text" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" example:"impl-1"`
	Body   MemberRemoveBody
}

// MemberRemoveBody holds the version and an optional reason.
type MemberRemoveBody struct {
	IdempotencyKey  string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	Proposal        string `json:"proposal,omitempty" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-P[1-9][0-9]{0,17}$" doc:"Approves this proposal: the body must be the one proposed (422 proposal_mismatch)" example:"PA-P7"`
	ExpectedVersion *int64 `json:"expected_version,omitempty" minimum:"1" doc:"The membership's version as last read; required (428 without it)"`
	Reason          string `json:"reason,omitempty" lint:"text" maxLength:"200"`
}

// MemberRemoveOut acknowledges the removal.
type MemberRemoveOut struct {
	Member   MemberRemoved `json:"member"`
	EventSeq int64         `json:"event_seq"`
}

// MemberRemoved names the removed membership.
type MemberRemoved struct {
	Workspace string `json:"workspace" example:"PA"`
	Handle    string `json:"handle" example:"impl-1"`
	Removed   bool   `json:"removed"`
}
