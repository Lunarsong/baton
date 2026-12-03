package api

// Automatic assignment's types (BAT-225): assignee.suggest's query and
// reply, and the pick ticket.create, a question entry and ticket.get carry.
// The board picks from the agents who worked on similar tickets when it is
// sure; otherwise it says why it did not.

// AssignAuto is the one value of ticket.create's assign and of a
// question's fields.assign: the board picks.
const AssignAuto = "auto"

// The reasons a pick gives (AssignedView.Reason): similar, the board is
// sure from similar tickets; on_ticket, a question's addressee taken from
// its ticket (the claim's holder, the agent that last wrote the summary,
// or the sole assignee); and the reasons there is no pick.
const (
	AssignSimilar   = "similar"
	AssignOnTicket  = "on_ticket"
	AssignNotSure   = "not_sure"
	AssignNoHistory = "no_history"
	AssignNoAgent   = "no_agent"
	AssignBusy      = "busy"
	AssignHumanOnly = "human_only"
)

// The details of no_agent, busy and no_history (AssignedView.Detail): why
// the leading agent was left out, or that nobody worked on the tickets.
const (
	AssignDetailRole     = "role"
	AssignDetailDisabled = "disabled"
	AssignDetailAway     = "away"
	AssignDetailClaims   = "claims"
	AssignDetailOpen     = "open"
	// AssignDetailUnworked is no_history's detail when similar tickets
	// were found but no agent has worked on them.
	AssignDetailUnworked = "unworked"
)

// WarnAutoNotReady is ticket.create's warning when assign auto could not
// file the ticket in its type's first ready state: the pick sees it once it
// is in Ready.
const WarnAutoNotReady = "auto_not_ready"

// AssignSuggestMax is assignee.suggest's reply budget in bytes, and
// AutoAssignedMax the budget of a ticket view's auto_assigned.
const (
	AssignSuggestMax = 600
	AutoAssignedMax  = 200
)

// AssigneeSuggestBody is what assignee.suggest ranks: a new ticket's text,
// signals and type, or an existing ticket (for). Its body is never stored
// or logged.
type AssigneeSuggestBody struct {
	Text    string   `json:"text,omitempty" lint:"text" maxLength:"4096" doc:"Free text, such as a draft title and description; at most 4 KB"`
	Paths   []string `json:"paths,omitempty" lint:"text" maxItems:"20" minLength:"1" maxLength:"200" doc:"Repository-relative paths"`
	Error   string   `json:"error,omitempty" lint:"text" maxLength:"500" doc:"An error signature or its fingerprint, from baton similar --error-file"`
	Tests   []string `json:"tests,omitempty" lint:"text" maxItems:"10" minLength:"1" maxLength:"200" doc:"Top-level test names"`
	Commits []string `json:"commits,omitempty" lint:"identifier" maxItems:"10" pattern:"^[0-9a-f]{7,40}$" doc:"Commits, 7 to 40 hex characters"`
	Labels  []string `json:"labels,omitempty" lint:"text" maxItems:"20" minLength:"1" maxLength:"40" doc:"Labels the config declares"`
	Type    string   `json:"type,omitempty" lint:"text" minLength:"1" maxLength:"40" doc:"The new ticket's type, one of the config's: only agents whose role may start it are picked; the config's default type when absent" example:"bug"`
	For     string   `json:"for,omitempty" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"An existing ticket, for a question on it: its claim's holder, summary writer or sole assignee first, then a pick from its own title, summary and signals" example:"PA-7"`
	// Summary, Fields and Template are a new ticket's draft as
	// ticket.create takes them, which the reply's files_in judges.
	Summary  *SummaryFields `json:"summary,omitempty" doc:"A new ticket's draft summary, as ticket.create takes it: files_in judges the ready state's required summary fields on it"`
	Fields   map[string]any `json:"fields,omitempty" lint:"json" maxProperties:"50" doc:"A new ticket's draft fields, as ticket.create takes them: files_in judges the ready state's required fields and guards on them"`
	Template string         `json:"template,omitempty" lint:"identifier" pattern:"^[a-z][a-z0-9-]{0,39}$" doc:"The template a new ticket's draft is made from: its fields join the config, as ticket.create's do" example:"bug-report"`
}

// AutoFilingWhyMax is the budget in bytes of AutoFiling.Why.
const AutoFilingWhyMax = 160

// AutoFiling is where ticket.create's assign auto would file a new
// ticket's draft for the caller: assignee.suggest's files_in.
type AutoFiling struct {
	State    string `json:"state" doc:"The state assign auto files the draft in: the type's first ready state when its required fields are met and the caller may make the move there, else the initial state" example:"ready"`
	NotReady string `json:"not_ready,omitempty" doc:"In the initial state: the ready state the draft could not enter, as the warning auto_not_ready names it" example:"ready"`
	Why      string `json:"why,omitempty" maxLength:"160" doc:"In the initial state: the guard that keeps the draft out of not_ready, its code first, as the warning auto_not_ready says it; at most 160 bytes" example:"role_not_held: the move needs the role gatekeeper"`
}

// AssigneeSuggestIn is assignee.suggest's request.
type AssigneeSuggestIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Body AssigneeSuggestBody
}

// AssignedView is a pick and why: assignee.suggest's reply, ticket.create's
// and a question's assigned, and a ticket view's auto_assigned.
type AssignedView struct {
	To      string   `json:"to,omitempty" doc:"The pick: an agent's handle, or for a question a member's handle, role:<label> or any_human; absent when there is none" example:"impl-2"`
	Sure    bool     `json:"sure" doc:"True when the board is sure: the pick worked on at least 2 similar tickets, with a lead of 1.5 times the next agent's"`
	Reason  string   `json:"reason" enum:"similar,on_ticket,not_sure,no_history,no_agent,busy,human_only" doc:"similar or on_ticket with a pick; otherwise why there is none: not_sure, no_history (no agent has worked on a similar ticket), no_agent (none who did can take it), busy, or human_only (an admin made assignees a person's choice)" example:"similar"`
	Detail  string   `json:"detail,omitempty" enum:"role,disabled,away,claims,open,unworked" doc:"For no_agent: role (it may not start this type), disabled or away (no session in 7 days); for busy: claims (at its claim limit) or open (5 open assigned tickets); for no_history: unworked (similar tickets, but no agent has worked on them), absent when there were no similar tickets" example:"away"`
	Best    string   `json:"best,omitempty" doc:"With no pick: the agent that led" example:"impl-1"`
	Tickets []string `json:"tickets,omitempty" maxItems:"3" doc:"Up to 3 similar tickets the pick, or best, worked on, most similar first" example:"[\"PA-1\",\"PA-3\"]"`
	N       int      `json:"n" doc:"How many similar tickets the pick, or best, worked on" example:"3"`
}

// AssigneeSuggestOut is assignee.suggest's reply, within AssignSuggestMax.
type AssigneeSuggestOut struct {
	AssignedView
	AsOfSeq int64       `json:"as_of_seq" doc:"The workspace's sequence the pick is exact at"`
	FilesIn *AutoFiling `json:"files_in,omitempty" doc:"For a new ticket's draft (no for): where ticket.create with assign auto would file it for the caller, by the create's own check on the draft's type, fields, summary and template; where state names are long enough to pass the reply's budget, its why and then its not_ready are cut, ending in an ellipsis, or left out, and its state stays whole"`
}

// Why ticket.create's assign auto asked nobody to assign a ticket the
// board was not sure of (AssignRequestView.Unasked): the workspace's
// assign.unsure_to is none; no member who can write holds its role; an
// admin has made assignees a person's choice and every holder is an agent;
// or the creator is the only holder who could set the assignee (a member
// who can write; a person, when human_only_fields names assignees).
const (
	UnaskedNone      = "none"
	UnaskedNoHolder  = "no_holder"
	UnaskedHumanOnly = "human_only"
	UnaskedSelf      = "self"
)

// AssignRequestMax is the budget in bytes of ticket.create's and a ticket
// view's assign_request.
const AssignRequestMax = 200

// AssignRequestView is the question ticket.create's assign auto asks the
// workspace's assign.unsure_to role when the board is not sure (not_sure,
// busy, no_agent or no_history) or when it picks nobody for an agent's
// ticket under human_only_fields (human_only), or why it asked none.
type AssignRequestView struct {
	Entry       string `json:"entry,omitempty" doc:"The question asking the role to assign the ticket; absent when none was asked" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	To          string `json:"to,omitempty" doc:"Whom it asks: role:<label>, the workspace's assign.unsure_to; absent when that is none" example:"role:coordinator"`
	State       string `json:"state,omitempty" enum:"open,answered,withdrawn,closed,superseded" doc:"The question's state: open until someone is assigned, which withdraws it" example:"open"`
	Reason      string `json:"reason,omitempty" doc:"Once withdrawn: who was assigned and by whom, as assigned to impl-1 by plan-1" example:"assigned to impl-1 by plan-1"`
	HoldersAway bool   `json:"holders_away,omitempty" doc:"While the question is open: true when every member who can write and holds the role is an agent with no live session acting in the workspace, so it waits for the first of them to start one; read when the view is" example:"true"`
	Unasked     string `json:"unasked,omitempty" enum:"none,no_holder,human_only,self" doc:"Why none was asked: none (assign.unsure_to is none), no_holder (no member who can write holds the role), human_only (an admin has made assignees a person's choice, and every holder of the role is an agent), or self (the creator is the only holder of the role who could set the assignee: a member who can write, and a person when human_only_fields names assignees)" example:"no_holder"`
}
