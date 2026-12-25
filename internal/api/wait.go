package api

// Waits (design 2, 5 and 7.5; appendix A5; slice 2c plan, section 2): why
// a ticket cannot move, and who owes the next step. A wait is of one of
// seven kinds. Decision waits are written by decisions and approval waits
// by the moves into and out of a state that awaits a human; the other five
// are added with wait.add. A wait closes itself with its target (a ticket's
// close, a question's answer, a move out of its state), or by hand (an
// actor or role wait by either party, an external wait by a human).
//
// Every operation on one wait is named under its ticket's key, as an
// entry's are, so each locks or reads the workspace of the key's prefix; a
// wait of another ticket gets the 404 of an unknown id.

// The wait kinds slice 2c adds to the decision wait (appendix A5).
const (
	WaitKindTicket   = "ticket"
	WaitKindQuestion = "question"
	WaitKindApproval = "approval"
	WaitKindActor    = "actor"
	WaitKindRole     = "role"
	WaitKindExternal = "external"
)

// The parties a read names and a wait is owed by (slice 2c plan, section
// 2): me, actor:<handle>, role:<label> and any_human. A stored party names
// an actor by its id (actor:<id>; ruling 20).
const (
	PartyMe       = "me"
	PartyActor    = "actor:"
	PartyRole     = "role:"
	PartyAnyHuman = "any_human"
)

// The limits of waits (appendix C1, C2; slice 2c plan, section 5).
const (
	// WaitTextMax is a wait's reason, and a close's, withdrawal's or
	// cancellation's, in characters.
	WaitTextMax = 200
	// WaitTargetCut is what a row, a board card and the current-state view
	// keep of a wait's target, in characters; WaitConditionCut of an
	// external wait's condition.
	WaitTargetCut    = 40
	WaitConditionCut = 100
	// WaitReasonCut is what the current-state view keeps of a wait's
	// reason, in characters: a wait with a reason and no condition stays
	// within an external wait's row, the view's largest (C1).
	WaitReasonCut = 40
	// WaitRowMax is a wait.list row's budget, in bytes.
	WaitRowMax = 360
	// WaitViewRows are the waits the current-state view lists before its
	// count (appendix C1).
	WaitViewRows = 4
	// AckListMax is how many ids an acknowledgement lists of what a write
	// changed, before its count.
	AckListMax = 5
)

// OwedBy is who owes a wait (appendix A5): the party, and at most five
// actors now able to act on it, by handle. A decision asking several
// (R406) names each in Parties, the party first.
type OwedBy struct {
	Party   string   `json:"party" doc:"A handle, role:<label>, any_human or arcs_approvers" example:"rev-1"`
	Actors  []string `json:"actors,omitempty" doc:"At most five actors now able to act on it, by handle" example:"[\"rev-1\"]"`
	Parties []string `json:"parties,omitempty" doc:"On a decision wait that asks more than one: everyone it asks, party first" example:"[\"lead\",\"role:designer\"]"`
}

// WaitCondition is an external wait's condition (appendix A5): the
// event's reference, its type, and the status that meets it. At most 200
// characters in all, as a wait's reason.
type WaitCondition struct {
	Ref    string `json:"ref" lint:"text" minLength:"1" maxLength:"120" doc:"What the event concerns: a commit, a build or a pull request" example:"9c41e7a"`
	Event  string `json:"event" lint:"text" minLength:"1" maxLength:"40" doc:"The inbound event's type" example:"run.completed"`
	Status string `json:"status,omitempty" lint:"text" maxLength:"40" doc:"The status that meets it; any status when absent" example:"success"`
}

// WaitAck names a wait in an acknowledgement.
type WaitAck struct {
	ID      string `json:"id" example:"w_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	State   string `json:"state" enum:"open,satisfied,cancelled"`
	Version int64  `json:"version"`
}

// Effects lists what a write did to a ticket's waits or items: at most 5
// ids, and the count of them all (slice 2c plan, section 5).
type Effects struct {
	IDs   []string `json:"ids" doc:"At most 5" example:"[\"w_01JA6Z3E4M7Q8R2S5T6V7W8X9Y\"]"`
	Count int      `json:"count"`
}

// wait.add

// WaitAddIn adds a wait to a ticket. Agents must send an idempotency key
// (422 idempotency_key_required).
type WaitAddIn struct {
	Key  string `path:"key" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	Body WaitAddBody
}

// WaitAddBody is the wait: its kind and what it waits on, why, and whom it
// is owed to. An identical open wait is returned, recording nothing; a
// ticket wait on a done or closed ticket is made satisfied.
type WaitAddBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Required from agents: a stable key naming the intent" example:"PA-42:wait:ci-9c41e7a"`
	// Kind is decision and approval too, which only their own operations
	// add (422 reserved_wait_kind).
	Kind string `json:"kind" lint:"identifier" enum:"decision,ticket,question,approval,actor,role,external" doc:"ticket, question, actor, role or external; decision and approval waits are added by their own operations" example:"actor"`
	// Target is what the wait waits on, as people name it.
	Target    string         `json:"target,omitempty" lint:"text" maxLength:"40" pattern:"^[A-Za-z0-9][A-Za-z0-9._-]{0,39}$" doc:"A ticket key (ticket), an open, addressed question's entry id (question), a member's handle (actor) or a role label a member holds (role); none for external" example:"rev-1"`
	Condition *WaitCondition `json:"condition,omitempty" doc:"An external wait's condition"`
	Reason    string         `json:"reason,omitempty" lint:"text" maxLength:"200" doc:"Why; at most 200 characters" example:"Needs rev-1's sign-off on the schema"`
	// OwedTo is whom the wait is owed to: the adder when absent.
	OwedTo string `json:"owed_to,omitempty" lint:"text" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" doc:"A member's handle; the adder when absent" example:"impl-1"`
}

// WaitAddOut acknowledges the wait (at most 200 bytes).
type WaitAddOut struct {
	Wait WaitAck `json:"wait"`
	// Existing says an identical open wait was returned, and nothing was
	// recorded.
	Existing bool `json:"existing,omitempty" doc:"An identical open wait was returned; nothing was recorded"`
	// AlreadySatisfied says the target was done or closed already, so the
	// wait was made satisfied by BySeq.
	AlreadySatisfied bool  `json:"already_satisfied,omitempty" doc:"Its condition was met already, so it was made satisfied"`
	BySeq            int64 `json:"by_event_seq,omitempty" doc:"With already_satisfied: the event that met it"`
	EventSeq         int64 `json:"event_seq"`
}

// wait.close

// WaitCloseIn closes an actor, role or external wait by hand: an actor or
// role wait by either party, an external wait by a human (403
// not_wait_party). A kind that closes itself is refused (422
// reserved_wait_kind), naming what closes it.
type WaitCloseIn struct {
	Key  string `path:"key" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	ID   string `path:"id" lint:"identifier" pattern:"^w_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The wait's id" example:"w_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Body WaitCloseBody
}

// WaitCloseBody gives the wait's version, and optionally why.
type WaitCloseBody struct {
	IdempotencyKey  string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	ExpectedVersion *int64 `json:"expected_version,omitempty" minimum:"1" doc:"The wait's version as last read; required (428 without it)" example:"1"`
	Reason          string `json:"reason,omitempty" lint:"text" maxLength:"200" doc:"Why; at most 200 characters"`
}

// WaitCloseOut acknowledges the close (at most 200 bytes).
type WaitCloseOut struct {
	Wait     WaitAck `json:"wait"`
	EventSeq int64   `json:"event_seq"`
}

// wait.withdraw

// WaitWithdrawIn withdraws an open wait its caller added by hand, with a
// reason (403 not_raiser for anyone else).
type WaitWithdrawIn struct {
	Key  string `path:"key" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	ID   string `path:"id" lint:"identifier" pattern:"^w_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The wait's id" example:"w_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Body WaitWithdrawBody
}

// WaitWithdrawBody gives why.
type WaitWithdrawBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	Reason         string `json:"reason" lint:"text" minLength:"1" maxLength:"200" doc:"Why; at most 200 characters" example:"Added on the wrong ticket"`
}

// WaitWithdrawOut acknowledges the withdrawal (at most 200 bytes).
type WaitWithdrawOut struct {
	Wait     WaitAck `json:"wait"`
	EventSeq int64   `json:"event_seq"`
}

// wait.cancel

// WaitCancelIn cancels an open wait of any kind but approval, which only
// the move out of its state closes (422 reserved_wait_kind): a human on
// the web, with a reason.
type WaitCancelIn struct {
	Key  string `path:"key" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	ID   string `path:"id" lint:"identifier" pattern:"^w_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The wait's id" example:"w_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Body WaitCancelBody
}

// WaitCancelBody gives the wait's version and why.
type WaitCancelBody struct {
	IdempotencyKey  string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	ExpectedVersion *int64 `json:"expected_version,omitempty" minimum:"1" doc:"The wait's version as last read; required (428 without it)" example:"1"`
	Reason          string `json:"reason" lint:"text" minLength:"1" maxLength:"200" doc:"Why; at most 200 characters" example:"Settled in the review instead"`
}

// WaitCancelOut acknowledges the cancellation (at most 200 bytes).
type WaitCancelOut struct {
	Wait     WaitAck `json:"wait"`
	EventSeq int64   `json:"event_seq"`
}

// wait.get

// WaitGetIn reads one wait whole: the read a cut row names.
type WaitGetIn struct {
	Key string `path:"key" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	ID  string `path:"id" pattern:"^w_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The wait's id" example:"w_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
}

// WaitGetOut is the wait, whole.
type WaitGetOut struct {
	Wait    WaitView `json:"wait"`
	AsOfSeq int64    `json:"as_of_seq" doc:"The workspace's sequence number the read saw"`
}

// WaitView is one wait, whole.
type WaitView struct {
	ID     string `json:"id" example:"w_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Ticket string `json:"ticket" example:"PA-7"`
	Kind   string `json:"kind" enum:"decision,ticket,question,approval,actor,role,external"`
	// Target is what it waits on, as people name it: a decision's or a
	// ticket's key, a question's entry id, a handle, role:<label>, or an
	// approval wait's state.
	Target    string         `json:"target" example:"rev-1"`
	Condition *WaitCondition `json:"condition,omitempty" doc:"An external wait's condition"`
	Reason    string         `json:"reason,omitempty"`
	OwedBy    OwedBy         `json:"owed_by"`
	AskedBy   string         `json:"asked_by,omitempty" doc:"On a project's plan or outcome that waits on the person who asked for the plan: who asked, by handle, that person or an agent they are responsible for" example:"lead"`
	OwedTo    string         `json:"owed_to,omitempty" doc:"Whom it is owed to, by handle" example:"impl-1"`
	State     string         `json:"state" enum:"open,satisfied,cancelled"`
	// ClosesWhen says what closes it, in words ("closes when PA-8 is
	// done"), for a kind that closes itself.
	ClosesWhen string `json:"closes_when,omitempty" doc:"What closes it, for a kind that closes itself" example:"closes when PA-8 is done"`
	// ClosedWhy says how a closed wait closed when its condition did not
	// close it: a question wait whose question closed with its ticket,
	// which a reopen of the ticket opens again. It then has no closes_when.
	ClosedWhy string `json:"closed_why,omitempty" doc:"How a closed wait closed when its condition did not close it" example:"its question closed with the ticket"`
	// Entry is the evidence of a wait closed by entry.append's satisfies.
	Entry          string   `json:"entry,omitempty" doc:"The entry that closed it, sent with satisfies: the result it waited for" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	DueAt          int64    `json:"due_at,omitempty" doc:"When it falls due, in UTC milliseconds"`
	SatisfiedBySeq int64    `json:"satisfied_by_seq,omitempty" doc:"The event that met its condition"`
	CancelReason   string   `json:"cancel_reason,omitempty"`
	Added          Changed  `json:"added" doc:"When it was added, its event and who added it"`
	Closed         *Changed `json:"closed,omitempty" doc:"When it closed, its event and who closed it"`
	Version        int64    `json:"version"`
	// Shared and Leanings are an approval wait's (R406 part 4).
	Shared   []ApprovalShare   `json:"shared,omitempty" doc:"An approval wait's shares, oldest first"`
	Leanings []ApprovalLeaning `json:"leanings,omitempty" doc:"An approval wait's leanings, by name, oldest first; they close with the move"`
}

// wait.list

// WaitListIn lists a ticket's waits, oldest first: open ones by default.
type WaitListIn struct {
	Key    string `path:"key" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	State  string `query:"state" enum:"open,satisfied,cancelled,all" default:"open" doc:"Only waits in this state; all for every one"`
	Cursor string `query:"cursor" maxLength:"512" doc:"The next_cursor of the previous page"`
	Limit  int    `query:"limit" minimum:"1" maximum:"200" default:"20" doc:"At most this many rows; a page also stops at 8 KB, keeping at least one row, and then carries next_cursor"`
}

// WaitListOut is one page.
type WaitListOut struct {
	Waits      []WaitRow `json:"waits"`
	NextCursor string    `json:"next_cursor,omitempty" doc:"Absent on the last page"`
	Total      int       `json:"total" doc:"Waits matching the filters"`
	AsOfSeq    int64     `json:"as_of_seq" doc:"The workspace's sequence number the read saw"`
}

// WaitRow is one wait in a list: at most 360 bytes, its target and
// reason cut to fit; wait.get returns it whole.
type WaitRow struct {
	ID     string `json:"id" example:"w_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Kind   string `json:"kind" enum:"decision,ticket,question,approval,actor,role,external"`
	Target string `json:"target" doc:"Cut to 40 characters, marked truncated" example:"rev-1"`
	OwedBy string `json:"owed_by" doc:"The party that owes it" example:"rev-1"`
	OwedTo string `json:"owed_to,omitempty" example:"impl-1"`
	State  string `json:"state" enum:"open,satisfied,cancelled"`
	// ClosedWhy is wait.get's: how a closed wait closed when its
	// condition did not close it.
	ClosedWhy string `json:"closed_why,omitempty" doc:"How a closed wait closed when its condition did not close it" example:"its question closed with the ticket"`
	Since     int64  `json:"since" doc:"When it was added, in UTC milliseconds"`
	Version   int64  `json:"version"`
	// Truncated says something was cut; wait.get returns it whole.
	Truncated bool `json:"truncated,omitempty" doc:"Something was cut; wait.get returns it whole"`
}

// The waits block of the current-state view (appendix C1; slice 2c plan,
// section 5): never cut, at most 1,500 bytes.

// CurrentWaits are a ticket's open waits in its current-state view: at
// most four, those the next forward move names first, then the oldest,
// and the count of them all.
type CurrentWaits struct {
	Waits []WaitBrief `json:"waits" doc:"At most 4"`
	Count int         `json:"count" doc:"Open waits in all"`
}

// CurrentApproval is the approval part of ticket.get's current-state view
// (R406 part 4): the ticket's oldest open approval wait, who owes it
// whole, its shares and its leanings, as wait.get gives them, so the
// ticket page draws its approval call from the one read. The view cuts it
// whole before any other part, counted under omitted's approval; wait.get
// then reads it.
type CurrentApproval struct {
	Wait     string            `json:"wait" doc:"The approval wait's id, as the waits block names it" example:"w_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	OwedBy   OwedBy            `json:"owed_by" doc:"Who owes it: the party, those it asks, and at most five actors now able to act on it. A project's plan or outcome names the person who asked for the plan, while another person may approve it too"`
	AskedBy  string            `json:"asked_by,omitempty" doc:"On a project's plan or outcome that waits on the person who asked for the plan: who asked, by handle, that person or an agent they are responsible for" example:"lead"`
	Shared   []ApprovalShare   `json:"shared,omitempty" doc:"Its shares, oldest first"`
	Leanings []ApprovalLeaning `json:"leanings,omitempty" doc:"Its leanings, by name, oldest first; they close with the move"`
}

// WaitBrief is one wait in the current-state view: its target cut to 40
// characters and its condition to 100, why it was added cut to 40, who owes
// it (the party, without its actors) and to whom, and since when; wait.get
// returns it whole.
type WaitBrief struct {
	ID        string         `json:"id" example:"w_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Kind      string         `json:"kind" enum:"decision,ticket,question,approval,actor,role,external"`
	Target    string         `json:"target" example:"rev-1"`
	Condition *WaitCondition `json:"condition,omitempty"`
	// Reason is why it was added, cut to WaitReasonCut characters; an
	// external wait's condition says what it waits for instead.
	Reason    string `json:"reason,omitempty" doc:"Why it was added, cut to 40 characters, marked truncated; an external wait gives its condition instead" example:"confirm the rounding rule for the cap"`
	OwedBy    string `json:"owed_by" example:"rev-1"`
	OwedTo    string `json:"owed_to,omitempty" example:"impl-1"`
	Since     int64  `json:"since"`
	Truncated bool   `json:"truncated,omitempty"`
}

// CardWait is a board card's first open wait, in words: its kind and
// target, the target cut to 40 characters (slice 2c plan, ruling 18).
type CardWait struct {
	Kind      string `json:"kind" enum:"decision,ticket,question,approval,actor,role,external"`
	Target    string `json:"target" doc:"Cut to 40 characters, marked truncated" example:"rev-1"`
	Truncated bool   `json:"truncated,omitempty"`
	// Open counts the ticket's open waits, which say whether it has one.
	Open int `json:"-"`
}

// approval.share

// ApprovalShareIn shares a ticket's open approval (R406 part 4) with
// people and roles: to approve, each one who may already make the move
// coming to owe it, or to weigh in, each leaning to approve or send back
// with a line on why while whoever owes it makes the move.
type ApprovalShareIn struct {
	Key  string `path:"key" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	Body ApprovalShareBody
}

// ApprovalShareBody names whom, and at which level.
type ApprovalShareBody struct {
	IdempotencyKey string   `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	To             []string `json:"to" lint:"identifier" minItems:"1" maxItems:"10" uniqueItems:"true" pattern:"^([a-z0-9][a-z0-9._-]{0,39}|role:[A-Za-z0-9][A-Za-z0-9._-]{0,39})$" doc:"People and roles to share it with: a person's handle or role:<label>" example:"[\"role:designer\"]"`
	Level          string   `json:"level" lint:"identifier" enum:"approve,weigh_in" doc:"approve: each comes to owe the approval, and must already be able to make the move (its allowed_roles, a person); weigh_in: each leans to approve or send back with a line on why (approval.lean), may not make the move (403 weigh_in_only), and whoever owes it decides" example:"weigh_in"`
}

// ApprovalShareOut acknowledges a share: who owes the approval and who
// weighs in after it, and whom it added.
type ApprovalShareOut struct {
	Ticket   string   `json:"ticket" example:"PA-7"`
	Wait     string   `json:"wait" doc:"The approval wait's id" example:"w_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	OwedBy   []string `json:"owed_by" doc:"Every party that owes it after the share" example:"[\"lead\",\"pat\"]"`
	WeighsIn []string `json:"weighs_in" doc:"Everyone asked to weigh in after the share" example:"[\"role:designer\"]"`
	Added    []string `json:"added" doc:"Those the share added; one who owes it already, or already weighs in, is left out" example:"[\"role:designer\"]"`
	EventSeq int64    `json:"event_seq,omitempty" doc:"The share's event; absent when it added no one"`
}

// approval.lean

// ApprovalLeanIn records the caller's leaning on a ticket's open approval
// they are asked to weigh in on (R406 part 4).
type ApprovalLeanIn struct {
	Key  string `path:"key" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	Body ApprovalLeanBody
}

// ApprovalLeanBody is the leaning: one per person, replaced until the
// move is made.
type ApprovalLeanBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	Lean           string `json:"lean" lint:"identifier" enum:"approve,send_back" doc:"Approve, or send back" example:"approve"`
	Line           string `json:"line,omitempty" lint:"text" maxLength:"200" doc:"Why, in a line of at most 200 characters; whoever approves sees it with the caller's name" example:"The totals match the decided rule."`
}

// ApprovalLeanOut acknowledges a leaning.
type ApprovalLeanOut struct {
	Ticket   string `json:"ticket" example:"PA-7"`
	Lean     string `json:"lean" enum:"approve,send_back" example:"approve"`
	Replaced string `json:"replaced,omitempty" enum:"approve,send_back" doc:"The leaning before, when this replaces one" example:"send_back"`
	// Unchanged says the leaning equals the caller's current one (BAT-209).
	Unchanged bool  `json:"unchanged,omitempty" doc:"The lean and line equal the caller's current leaning: nothing recorded"`
	EventSeq  int64 `json:"event_seq"`
}

// ApprovalShare is one share of an approval: with whom, at which level, by
// whom and when.
type ApprovalShare struct {
	To    string `json:"to" doc:"A person's handle or role:<label>" example:"role:designer"`
	Level string `json:"level" enum:"approve,weigh_in"`
	By    string `json:"by" doc:"Who shared it, by handle" example:"lead"`
	At    int64  `json:"at"`
}

// ApprovalLeaning is one person's leaning on an approval.
type ApprovalLeaning struct {
	By   string `json:"by" doc:"Who leans, by handle" example:"priya"`
	Lean string `json:"lean" enum:"approve,send_back" example:"approve"`
	Line string `json:"line,omitempty" example:"The totals match the decided rule."`
	At   int64  `json:"at"`
}
