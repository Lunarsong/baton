package api

// What waits on a person or an agent (design 7.5 and 10; appendix C5;
// slice 2c plan, sections 0 and 2): the owed lists, by a party and to it,
// and needs.get, the read behind the Dashboard's Waiting on you, with its
// one count. Every row is a summary that names the read returning it
// whole, and acts through its detail. A read spans every workspace the
// caller shares with the party named, whatever the switcher shows.

// The sections of needs.get and owed.list (slice 2c plan, section 0), in
// their order; review is needs.get's alone (R226). The one count sums
// decide, ratify, approve, answer, unblock, review, unacknowledged check
// and the answers to the caller's questions it has not acted on; never fyi.
const (
	SectionDecide  = "decide"
	SectionRatify  = "ratify"
	SectionApprove = "approve"
	SectionAnswer  = "answer"
	SectionUnblock = "unblock"
	SectionReview  = "review"
	SectionCheck   = "check"
	SectionFYI     = "fyi"
	// SectionAsked is You asked, Decide's and Answer's, read alone with
	// needs.get's section=asked: counted only for an answer the caller has
	// not acted on.
	SectionAsked = "asked"
	// SectionFinished is Finished (BAT-249): what agents finished for a
	// person that the person may want to look at, read alone with
	// needs.get's section=finished; never counted.
	SectionFinished = "finished"
	// FinishedMax is how many Finished rows a section=finished read
	// gives, the newest first.
	FinishedMax = 100
	// SectionNews is News (BAT-240): what happened to the caller's own
	// things after the cursor since names, given only with since; never
	// counted.
	SectionNews = "news"
	// NewsRows is how many news rows a read gives, the oldest first.
	NewsRows = 20
	// SinceSession is since's word for every workspace from where the
	// session's digest last read.
	SinceSession = "session"
)

// News's sources beside Check's and FYI's default_applied, moot,
// superseded, overridden, stood and wait_satisfied, and an agent's own
// claim about to lapse, which is Check's.
const (
	NewsAnswered         = "answered"
	NewsDelegated        = "delegated"
	NewsRatified         = "ratified"
	NewsWithdrawn        = "withdrawn"
	NewsReclassified     = "reclassified"
	NewsQuestionAnswered = "question_answered"
	NewsWaitClosed       = "wait_closed"
	NewsWaitCancelled    = "wait_cancelled"
	NewsClaimLost        = "claim_lost"
	CheckClaimLapsing    = "claim_lapsing"
)

// OwedLean is owed_by_me's mark for a ticket the viewer is asked only to
// weigh in on (R406 part 4): a row with lean, under Decide or Approve,
// whose action they may not take.
const OwedLean = "lean"

// The limits of the owed lists and needs.get (slice 2c plan, section 5).
const (
	// OwedRowMax is an owed.list and a Check row's budget, in bytes.
	OwedRowMax = 420
	// AskedRowMax is a You asked question row's budget, in bytes (R250):
	// its question's words keep up to AskedQuestionMax and its answer's
	// up to AskedAnswerMax. It holds the answer's entry id too, 39 bytes
	// that are never cut (R270).
	AskedRowMax      = 640
	AskedQuestionMax = 120
	AskedAnswerMax   = 160
	// NeedsMax is needs.get's budget, in bytes; NeedsCountsMax its counts
	// read's.
	NeedsMax       = 16 * 1024
	NeedsCountsMax = 1024
	// NeedsRows are the rows needs.get shows of each section before its
	// count; FYI shows NeedsFYIRows.
	NeedsRows    = 5
	NeedsFYIRows = 10
	// NeedsWorkspacesMax are the workspaces needs.get names its heads for,
	// before a count.
	NeedsWorkspacesMax = 10
	// CheckDays is how far back Check and FYI read.
	CheckDays = 30
)

// OwedDir is which way owed.list reads: what a party owes (by) or what is
// owed to it (to).
type OwedDir string

// The two directions, and needs.get's own third: what a person may still
// answer or approve that is asked of someone else, never counted (R406's
// quiet line). owed.list's dir takes by and to alone.
const (
	OwedDirBy  OwedDir = "by"
	OwedDirTo  OwedDir = "to"
	OwedDirMay OwedDir = "may"
)

// Party is whom owed.list and the sources behind it read for, resolved
// by the server: an actor, a role, or any human. Workspaces are the
// workspace ids the read covers, those the caller shares with the party.
type Party struct {
	// Kind is actor, role or any_human.
	Kind string `json:"kind" enum:"actor,role,any_human"`
	// Actor is an actor's id, Handle its handle, and Human whether it is
	// a person.
	Actor  string `json:"actor,omitempty"`
	Handle string `json:"handle,omitempty" example:"lead"`
	Human  bool   `json:"human,omitempty"`
	// Role is a role's label.
	Role       string  `json:"role,omitempty" example:"reviewer"`
	Workspaces []int64 `json:"-"`
	// Acting is, for an agent read as its session, the role the session
	// acts in in each workspace, by id: a question to another role the
	// agent holds does not wait on it there. Nil when no session is read,
	// where every role it holds counts.
	Acting map[int64]string `json:"-"`
	// Session is, for an agent read as its session, that session: a
	// question it asked, answered by another session of its agent, is told
	// to it, and to the others once it is gone (entry.ToldSession). Empty
	// for a person, and when no session is read.
	Session string `json:"-"`
	// MovesAt is where entry.Owed puts when the first open question that
	// names no one, in Workspaces, may move on to someone else by time, in
	// ms, and 0 for never. Nil when the reader does not ask.
	MovesAt *int64 `json:"-"`
}

// Why a question that names no one goes to whom it does (OwedRow.Why).
const (
	AskedMentioned   = "mentioned"   // its text mentions them
	AskedCoordinator = "coordinator" // a coordinator of its workspace
	AskedAssigned    = "assigned"    // a person its ticket is assigned to
	AskedResponsible = "responsible" // the person responsible for its asker
	AskedAnyHuman    = "any_human"   // any person but its asker
)

// OwedCursor is owed.list's keyset (slice 2c plan, section 2): the due
// time, nulls last, so the overdue come first; then since as a time; then
// the workspace's key, the sequence and the id, which only break ties.
type OwedCursor struct {
	// DueAt is 0 for a row with no due time, which sorts after every one
	// that has one.
	DueAt     int64
	Since     int64
	Workspace string
	Seq       int64
	ID        string
}

// CheckCursor is Check's and FYI's keyset: the row's time, then its id.
// A Check marker moves to the last acknowledged row's, never past a row
// not shown (P-15); it passes a person's Check line by its newest ticket,
// all of the line at once (R403).
type CheckCursor struct {
	At int64
	ID string
}

// OwedRow is one row of owed.list and of needs.get's action sections: at
// most 420 bytes, its fixed fields first and what takes the rest, cut and
// marked; the read it names returns it whole. A You asked question row has
// 640 bytes of its own: the question's words up to 120, the answer's up
// to 160 and its entry, without by, which is the caller. A decision, a question or an
// approval wait shows only in its own section, and the row names the
// waits it stands for, so its cost line stays.
type OwedRow struct {
	Section string `json:"section" enum:"decide,ratify,approve,answer,unblock,review"`
	// Kind says what waits: a decision to answer or finalise, a
	// ratification, an approval wait, an enrolment request, a proposal,
	// a question, a wait of another kind, a ticket's items, or a ticket
	// to review.
	Kind      string `json:"kind" enum:"decision,ratification,approval,enrolment_request,proposal,question,ticket,actor,role,external,items,review" example:"approval"`
	Workspace string `json:"workspace" example:"PA"`
	// Ticket is the ticket it concerns; Object the decision's or
	// proposal's key, the request's or question's id.
	Ticket string `json:"ticket,omitempty" example:"PA-9"`
	Object string `json:"object,omitempty" example:"PA-D7"`
	// Arc is the project or effort the row belongs to (R465, R472), by
	// key; the read's arcs list names it.
	Arc string `json:"arc,omitempty" doc:"The project or effort the row belongs to, by key: its ticket's nearest arc, or the arc itself on an arc's own row; a decision's ticket is the one it blocks or is about. The read's arcs list gives its title and steps" example:"PA-2"`
	// TicketType is the type of a row's ticket, when its subject is one
	// (R465): the web shows the type's label before its state.
	TicketType string `json:"ticket_type,omitempty" doc:"When the row's subject is a ticket: its type, whose label leads the row's state line" example:"task"`
	// Waits are the waits the row stands for, at most 5.
	Waits []string `json:"waits,omitempty" doc:"The waits it stands for, at most 5"`
	// What says what waits, in words; it takes what the fixed fields
	// leave, cut and marked. A question's words come with its own first
	// (R288), so the cut keeps the asker's words.
	What string `json:"what" doc:"What waits, in words; cut to fit, marked truncated. A question's words have its own lines first: outside a fenced block or a > quote, then those blocks" example:"approve: in awaiting-approval"`
	// Correction is the correction whose words What has, Corrected when it
	// was written, and TakenBack when a newer one was withdrawn (BAT-325).
	Correction string `json:"correction,omitempty" doc:"On a question row, when the question was corrected: its newest correction's entry id, whose words what has; object stays the question's, which an answer names; never cut" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Z"`
	Corrected  int64  `json:"corrected,omitempty" doc:"When that correction was written, in UTC milliseconds; since stays when the question was asked"`
	TakenBack  int64  `json:"taken_back,omitempty" doc:"On a question row: when the question's newest correction was withdrawn, in UTC milliseconds; what has the words that hold since, an earlier correction's or the question's own"`
	// Told is when the reader was told of either, by somebody else: New
	// goes by it.
	Told int64 `json:"-"`
	// Cost is C5's cost of delay: what it blocks and when it escalates.
	Cost   string `json:"cost,omitempty" doc:"What waiting costs: blocks PA-42 · escalates Fri 17:00"`
	OwedBy string `json:"owed_by,omitempty" doc:"With dir=to: the party that owes it; on an approval row, in either direction, the party it waits on, never cut in part: for a project's plan or outcome the person who asked for the plan (asked_by then says who asked), or arcs_approvers when it waits on everyone who may approve it; on a review row, role:<label> when it waits on a role the caller acts in, any_human when it waits on any person of the workspace, none when it is assigned to the caller" example:"lead"`
	// AskedBy marks an arc's plan or outcome that waits on the person who
	// asked for the plan (BAT-245).
	AskedBy string `json:"asked_by,omitempty" doc:"On a project's plan or outcome that waits on the person who asked for the plan (owed_by): who asked, by handle, that person or an agent they are responsible for; never cut in part" example:"lead"`
	// Why says why a question that names no one is the reader's to answer.
	Why string `json:"why,omitempty" enum:"mentioned,coordinator,assigned,responsible,any_human" doc:"On a question row whose question names no addressee: why it is in this list. An agent's goes to the members it mentions, else to the workspace's coordinators, else to the ticket's assigned people, the person responsible for the agent or any person; an agent with no live session has it for pickup.question_s after it was asked (30 minutes when absent), then only when it was there since, until it has been gone for a day. A person's goes to the assigned people, else to any person" example:"coordinator"`
	// PassedFrom and PassedAt mark a question an agent did not pick up in
	// time, also sent to its person (R481).
	PassedFrom string `json:"passed_from,omitempty" doc:"On a question row: the agent it asks, when the agent did not pick it up in time and it was also sent to the agent's person; the first answer settles it" example:"impl-1"`
	PassedAt   int64  `json:"passed_at,omitempty" doc:"When the question was also sent to the agent's person, in ms"`
	// Operation and Reason are a proposal row's operation and its
	// proposer's reason, so a reader tells a proposal by its fields. A
	// move proposal's row has no Reason: its What says the move and why.
	Operation string `json:"operation,omitempty" doc:"For a proposal row: the operation it proposes; never cut" example:"focus.change"`
	Reason    string `json:"reason,omitempty" doc:"For a proposal row: why, as its proposer wrote it; cut to fit, marked truncated. Absent on a move proposal's row (ticket.transition), whose what says the move and why" example:"Gift cards ship this week."`
	// Doc links a document's edit to its review, at
	// /w/{ws}/docs/{doc}?proposal={object} on the web.
	Doc     string `json:"doc,omitempty" doc:"For the row of a proposal that edits a document (doc.save): the document's key; never cut" example:"PA-40"`
	OwedTo  string `json:"owed_to,omitempty" doc:"Whom it is owed to, by handle" example:"impl-1"`
	By      string `json:"by,omitempty" doc:"Who asked, or moved the ticket there, by handle" example:"rev-1"`
	Since   int64  `json:"since" doc:"Since when, in UTC milliseconds"`
	DueAt   int64  `json:"due_at,omitempty" doc:"When it falls due, in UTC milliseconds"`
	Overdue bool   `json:"overdue,omitempty"`
	Urgency string `json:"urgency,omitempty" enum:"low,normal,high,urgent"`
	// Count is how many items an items row stands for: "3 items on
	// PA-7", counted once.
	Count int `json:"count,omitempty" doc:"For an items row: how many items it stands for"`
	// Looks counts a decision's looks: "2 mock-ups" (ruling 33; R150).
	Looks int `json:"looks,omitempty" doc:"How many looks a decision has"`
	// DecisionKind is a decision or ratification row's decision kind.
	DecisionKind string `json:"decision_kind,omitempty" doc:"For a decision or ratification row: the decision's kind" example:"product-direction"`
	// MayTake names the agents that may take one of the caller's Decide
	// or Approve rows too, for people (BAT-D55 A).
	MayTake []string `json:"may_take,omitempty" doc:"On a person's own Decide or Approve row (a decision, a ticket's approval or a proposal): the agents, by handle, that may answer or approve it too for people, as the act itself would admit them now: the coordinators the workspace's config names, on an approval only for the approve itself, with every power that move needs on. An agent holding Admin is named only as a coordinator. Absent when none may, and dropped when the row is cut to fit" example:"[\"lead-coord\"]"`
	// State is the state of a row's ticket, when its subject is one (an
	// approval or review row's is the state it waits in; R465), or a You
	// asked question's: open, or answered and waiting on the asker.
	State string `json:"state,omitempty" doc:"When the row's subject is a ticket: the ticket's state, for an approval or review row the state it waits in; for a You asked question: open, or answered and waiting on you" example:"awaiting-approval"`
	// QuestionTicket says a You asked question's ticket carries the label
	// question, as Ask makes one: Accept may close it (R241).
	QuestionTicket bool `json:"question_ticket,omitempty" doc:"For a You asked question: its ticket carries the label question, so Accept may close it"`
	// Answer is an answered You asked question's answer, or an open one's
	// newest reply by someone else (a note, answer, status, evidence,
	// finding or hand-off), which its asker may accept (R306).
	Answer *OwedAnswer `json:"answer,omitempty" doc:"For a You asked question: answered, who answered, when, and the answer's words; open, its newest reply by someone else (a note, answer, status, evidence, finding or hand-off), which Accept marks as its answer (entry.set_state, answer)"`
	// Title is an items row's ticket title, cut to fit.
	Title string `json:"title,omitempty" doc:"For an items row, or a proposal's that moves a ticket: its ticket's title; cut to fit, marked truncated" example:"Gift card codes in the order email"`
	// Latest is, on a question row in the one asked's Waiting on you, the
	// newest entry they wrote on its ticket since the question: what
	// marking it answered names (entry.set_state, answer).
	Latest *OwedLatest `json:"latest,omitempty" doc:"For a question row of the one asked: the newest entry they wrote on its ticket since the question"`
	// Addressees is everyone a decision asks, when it asks more than one
	// (R406): owed_by is then the one that names the caller, or the first.
	Addressees []string `json:"addressees,omitempty" doc:"On a decision row that asks more than one: everyone it asks, the first being its addressee; owed_by then names the one asked of the caller, or the first. Cut to fit before the question, keeping the first and owed_by, and at the last owed_by alone" example:"[\"lead\",\"role:designer\"]"`
	// AddresseesOmitted counts those the row's fit cut from Addressees.
	AddresseesOmitted int `json:"addressees_omitted,omitempty" doc:"How many more it asks than addressees lists, cut to fit; decision.get lists them all"`
	// For says why a Decide or Approve row is the caller's (R406): absent
	// when it is not addressed to them (escalated to them, say), and
	// owed_by names whom it is for.
	For string `json:"for,omitempty" enum:"you,role,person" doc:"On a Decide or Approve row the caller owes: you (asked of the caller, of any person, or delegated to them), role (asked of a role the caller holds, owed_by names it), or person (sent by an agent whose responsible person the caller is, by names it; on a project's plan or outcome, asked for by such an agent, asked_by names it); absent when it is not asked of the caller, and owed_by names whom it is for"`
	// SharedBy and Lean are R406 part 4's: who shared the decision with
	// the caller, and whether the caller is asked to weigh in.
	SharedBy string `json:"shared_by,omitempty" doc:"On a Decide or Approve row: who shared the decision or the approval with the caller (\"for you, shared by lead\", or with lean \"lead asks your view\"), by handle" example:"lead"`
	Lean     bool   `json:"lean,omitempty" doc:"On a Decide or Approve row: the caller is asked to weigh in, not to answer (for an agent: lean, don't answer): lean toward an option with a line on why or toward Other in your own words (decision.lean), or to approve or send back with a line on why (approval.lean), counted until they lean; an answer or the move is refused (403 weigh_in_only)"`
	// New is set only on a read with since.
	New bool `json:"new,omitempty" doc:"With since: the row began after its workspace's cursor, or its question was corrected after it, or that was taken back, by somebody else. A hint for order; a row without it still waits"`
	// Read names the read that returns it whole.
	Read      string `json:"read" doc:"The read that returns it whole" example:"ticket.get"`
	Truncated bool   `json:"truncated,omitempty" doc:"Something was cut; the read named returns it whole"`
}

// OwedLatest is an entry the one asked wrote since a question: its id, its
// type, when, and its words, cut to fit.
type OwedLatest struct {
	Entry string `json:"entry" doc:"The entry's id" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Type  string `json:"type" doc:"Its type" example:"status"`
	At    int64  `json:"at" doc:"When it was written, in UTC milliseconds"`
	Text  string `json:"text,omitempty" doc:"Its words; cut to fit, marked truncated" example:"Done."`
}

// OwedAnswer is the answer to a You asked question: who answered, when
// the question was answered, which read_marker.set's question scope takes
// as at to accept it (so an answer after a reopen counts again), the
// answer's entry, which the row's link opens the ticket at (R270), when
// that entry was written, which may be before the question was marked
// answered with it (what the UI shows), and the answer's words, cut to
// fit; no entry, no written and no words when it was marked answered
// naming no entry. On an open question it is the newest reply by someone
// else: at and written are when the reply was written, and a question
// read marker at at sets it aside (Reopen). Its asker's entry.set_state
// back to open moves that marker to the answer it lets go.
type OwedAnswer struct {
	By      string `json:"by" doc:"Who answered, or on an open question who replied, by handle" example:"impl-2"`
	At      int64  `json:"at" doc:"When the question was answered, in UTC milliseconds: what Accept sends as at; on an open question, when the reply was written, what Reopen sends as at"`
	Entry   string `json:"entry,omitempty" doc:"The answer's entry id, the one the question's resolution names, or an open question's reply; never cut" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Written int64  `json:"written,omitempty" doc:"When the answer's entry was written, in UTC milliseconds; none without an entry"`
	Text    string `json:"text,omitempty" doc:"The answer's words, at most 160 bytes; cut to fit, marked truncated. When it was corrected, its newest correction's" example:"Yes: 214 refunds, in the same file."`
	// Correction is the correction whose words Text has, and Corrected when
	// it was written (BAT-316).
	Correction string `json:"correction,omitempty" doc:"When the answer was corrected: its newest correction's entry id, whose words text has; entry stays the answer's, which Accept and Reopen name; never cut" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Z"`
	Corrected  int64  `json:"corrected,omitempty" doc:"When that correction was written, in UTC milliseconds"`
	// GivenTo is the words it was given to, when others hold now (BAT-326).
	GivenTo *AnswerGivenTo `json:"given_to,omitempty" doc:"When other words of the question hold now: those it was given to"`
}

// AnswerGivenMax is the bytes of AnswerGivenTo's text.
const AnswerGivenMax = 120

// AnswerGivenTo is the words of a question that its answer was given to,
// which hold no more.
type AnswerGivenTo struct {
	ID        string `json:"id" doc:"The entry whose words they are: the question's, or a correction's" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Text      string `json:"text,omitempty" doc:"Their start, at most 120 bytes; none when the correction was taken back" example:"Shall I send it on Tuesday?"`
	TakenBack bool   `json:"taken_back,omitempty" doc:"They were a correction's, which was taken back since"`
}

// LabelQuestion is the label of a question ticket Ask makes: Accept on its
// answer may close it (R241).
const LabelQuestion = "question"

// CheckReply is an FYI row's source for an entry by someone else on a
// ticket the person filed (D67), shown for ReplyDays.
const CheckReply = "reply"

// CheckWorkspaceMade is a Check row's source for a workspace an agent made
// under the person's workspace grant (BAT-4); its object is the grant.
const CheckWorkspaceMade = "workspace_made"

// CheckAgentMade is a Check row's source, for each operator, for an agent a
// workspace's admin made for it (BAT-D140 A), until its account is disabled,
// which undoes it; its object is the agent, and by its maker.
const CheckAgentMade = "agent_made"

// CheckMention is an FYI row's source for an entry by someone else that
// mentions the person (BAT-67), shown for ReplyDays (R254).
const CheckMention = "mention"

// CheckReplied is an FYI row's source for a note by someone else that
// replies to an entry the person wrote (BAT-78), or a correction of one or
// of an answer to their question (BAT-316), shown for ReplyDays.
const CheckReplied = "replied"

// FinishedByReview and FinishedByCoordinator are a Finished row's by
// (BAT-D54 C): a ticket an independent review approved, or an act a
// coordinator did in the caller's place, shown to the workspace's admins
// and to the people the act was owed by.
const (
	FinishedByReview      = "review"
	FinishedByCoordinator = "coordinator"
)

// ReplyDays is how far back FYI reads replies and mentions (D71; R241;
// R254).
const ReplyDays = 7

// CheckBehind is a Check row's source for a ticket an agent made Not moved
// a day ago or more (R106).
const CheckBehind = "behind"

// The Check rows of an agent's claims (R226), each to the person its
// connection answers to: a takeover of its claim by force, a session that
// ended holding a ticket nobody holds since, a claim stopped at the 8-hour
// limit, and an active ticket assigned to it that nobody holds, unchanged
// for the workspace's stale_active_s.
const (
	CheckClaimForced   = "claim_forced"
	CheckClaimStranded = "claim_stranded"
	CheckClaimStopped  = "claim_stopped"
	CheckStale         = "stale"
)

// A merged row's code says what the agent did: CheckCodeMerged for a
// merge, CheckCodeUnmerged for an unmerge. A line of one agent's merges
// and unmerges has none.
const (
	CheckCodeMerged   = "merged"
	CheckCodeUnmerged = "unmerged"
)

// CheckStepsWithoutTickets is a Check row's source for an arc past its
// plan's approval and still being built whose open steps have no ticket
// made from them (R408): for the agent that planned or holds it, in its
// own Check, for the person its connection answers to, and for a person
// who planned or holds it themselves, none of them one who may only view the
// workspace. Once its planner can no longer act, its connection revoked or
// its person gone, and nobody holds the arc, it is for the people the arc is
// assigned to, else the one who asked for its plan. One row per
// arc; a person's line comes back when the count of such steps rises.
const CheckStepsWithoutTickets = "steps_without_tickets"

// CheckTicketsClosed is a Check row's source for an arc being built whose
// every ticket is closed, with no open step that has none, so that it can
// move to Checking (BAT-283): for those a steps_without_tickets row is for.
// It goes when the arc moves or a ticket opens; a person's acknowledged
// line comes back once another ticket has closed.
const CheckTicketsClosed = "tickets_closed"

// CheckRow is one row of Check or FYI (slice 2c plan, section 2): at most
// 420 bytes, from the human's own workspaces only. A security event's row
// names the agent's handle, the code, the operation refused, the object
// when it is in one of the human's workspaces, the day and a count, never
// an address, credential or connection id.
type CheckRow struct {
	// ID is the row's id, opaque, which read_marker.set takes to
	// acknowledge through it on the web: an event's, made of its
	// workspace's number and its sequence, a security event's, a stopped
	// claim's, or a stale ticket's number and last change. It holds no
	// name anyone chose. An agent marks its FYI read with fyi.read, by the
	// workspace's head, not by a row's id (R366).
	ID string `json:"id" doc:"The row's id, opaque: what read_marker.set takes to acknowledge through it, for a person on the web; an agent marks its FYI read with fyi.read and the workspace's head from heads" example:"e3.1203"`
	At int64  `json:"at" doc:"When, in UTC milliseconds"`
	// Source says what the row is.
	Source    string `json:"source" enum:"default_applied,delegation_resolved,agent_answer,answered_for_you,human_only_refused,connection_mismatch,grant_used,workspace_made,agent_made,pickup_refused,moot,superseded,overridden,stood,wait_satisfied,item_dropped,behind,claim_forced,claim_stranded,claim_stopped,stale,steps_without_tickets,tickets_closed,merged,fixed_by,not_duplicate,reply,mention,replied,answered,delegated,ratified,withdrawn,reclassified,question_answered,wait_closed,wait_cancelled,claim_lost,claim_lapsing" doc:"What the row is. News alone gives answered, delegated, ratified, withdrawn, reclassified, question_answered, wait_closed, wait_cancelled and claim_lost, on the caller's own decision, question, wait or claim; claim_lost in an agent's Check is a ticket it held until its claim ran out or its session ended, until someone holds it, it moves on or its agent hands it off; claim_lapsing is the session's own claim in the last third of its lease, in Check on a read with since" example:"default_applied"`
	Workspace string `json:"workspace,omitempty" example:"PA"`
	Ticket    string `json:"ticket,omitempty" example:"PA-7"`
	Object    string `json:"object,omitempty" doc:"The decision's key, the wait's or item's id, a reply's or mention's entry, for agent_made the agent, or for fixed_by the fixed-by link, which link.remove takes to say it was not fixed" example:"PA-D7"`
	// Arc and TicketType are the row's project or effort and its ticket's
	// type, as an owed row's (R465).
	Arc        string `json:"arc,omitempty" doc:"The project or effort the row belongs to, by key: its ticket's nearest arc, or the arc itself on an arc's own row. The read's arcs list gives its title and steps" example:"PA-2"`
	TicketType string `json:"ticket_type,omitempty" doc:"When the row's subject is a ticket: its type, whose label leads the row's state line" example:"task"`
	// Title and EntryType are a reply's or a mention's: its ticket's title
	// and the entry's type ("coord-1's note").
	Title     string `json:"title,omitempty" doc:"For a reply or a mention: its ticket's title, and for steps_without_tickets and tickets_closed the arc's; cut to fit, marked truncated, and left out of a step's mention's row that needs the room for the step's words" example:"A print view for invoices"`
	EntryType string `json:"entry_type,omitempty" doc:"For a reply or a mention: the entry's type; doc_comment for a document comment's mention, summary for a summary's, step for a step's detail's (object is the step)" example:"note"`
	// Corrects is a correction's: the type of the entry it corrects, or that
	// the correction it corrects does (BAT-316).
	Corrects string `json:"corrects,omitempty" doc:"For a correction of an entry that was for the caller: that entry's type. The row stands in the entry's place, with the correction's words: source replied for a reply to the caller's entry (note), an answer to its question (answer) or a question it answered (question), mention for an entry that mentions it" example:"answer"`
	// TakenBack is a withdrawn correction's (BAT-325).
	TakenBack bool `json:"taken_back,omitempty" doc:"With corrects: the correction was withdrawn, at at. what, object and entry_type are those of the entry whose words hold since, an earlier correction or the entry itself"`
	// Section is a document comment's mention's (doc.read with the section
	// opens the comment among its open comments, R365) or a summary's (the
	// field that mentions, R376). Step is a step's detail's mention's: the
	// step's words (R393). Link is a mention's page, in an agent's FYI.
	Section string `json:"section,omitempty" doc:"For a document comment's mention: the comment's section, which doc.read section= opens with its open comments; for a summary's: the field that mentions (goal, status, next_step or notes)" example:"h3"`
	Step    string `json:"step,omitempty" doc:"For a step's detail's mention: the step's words, cut to 60 bytes, and shorter when the row needs the room, marked truncated" example:"The receipt reads well"`
	Link    string `json:"link,omitempty" doc:"For a mention in an agent's FYI: its page on the web, the comment's, the entry's or the ticket's; for a step's detail's, the arc's with that step's detail open (#step-<id>)" example:"/w/PA/docs/PA-40#comment-dc_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	// Target is what a satisfied wait waited on, as people name it, or
	// the ticket a merged row's duplicate went into or came out of.
	Target string `json:"target,omitempty" doc:"For superseded in news: the decision that superseded it, by key; for reclassified: the decision that takes its place, by key, none for one that was still open; for a satisfied, closed or cancelled wait: what it waited on, as people name it (a ticket's or decision's key, a handle, role:<label> or an external wait's reference), cut to 40 characters; for merged: the ticket the duplicate went into, or came out of in an unmerge, by key" example:"PA-5"`
	Actor  string `json:"actor,omitempty" doc:"The agent concerned, who answered or acted (none on a lapsed claim or for what the server did by itself, as a default), or who wrote a reply or a mention, by handle; for steps_without_tickets and tickets_closed in a person's Check, the agent that planned or holds the arc, or the person themselves, as when it is assigned to them or they asked for its plan" example:"impl-1"`
	// By, Reason and ProgressAt say who took an agent's claim over by
	// force, why, and when the agent last reported progress before it.
	By         string `json:"by,omitempty" doc:"For claim_forced: who took the claim over; for agent_made: who made the agent; by handle" example:"ops"`
	Reason     string `json:"reason,omitempty" doc:"For claim_forced: the takeover's reason; for withdrawn: why; cut to fit, marked truncated" example:"Needed for today's release."`
	ProgressAt int64  `json:"progress_at,omitempty" doc:"For claim_forced: when the agent last reported progress before it, in UTC milliseconds"`
	// State is the state of a row's ticket, when its subject is one: a
	// reply's or a mention's ticket's (R465), a stranded or stale ticket's,
	// which nobody holds, or the state a behind ticket stands in.
	State string `json:"state,omitempty" doc:"When the row's subject is a ticket: its state; for claim_stranded and stale, the state where nobody is working on it; for behind, the state the ticket stands in; for steps_without_tickets and tickets_closed: the arc's state" example:"in-progress"`
	// SpanS is how long a stale ticket has stood unchanged when its row
	// comes: the workspace's stale_active_s (R233); for a behind ticket,
	// how long it has been behind when the row is read.
	SpanS int64 `json:"span_s,omitempty" doc:"For stale: how long, in seconds, the ticket has stood unchanged, the workspace's stale_active_s; for behind: how long, in seconds, it has been behind" example:"86400"`
	// StaleAt is a behind ticket's stale moment, when it is stale too: its
	// stale row is folded into this one, so a ticket makes one row (R403).
	StaleAt int64 `json:"stale_at,omitempty" doc:"For behind, in a person's Check: when the ticket also went stale, nobody working on it and unchanged for the workspace's stale_active_s, in UTC milliseconds; the ticket has no stale row of its own"`
	// Option and Answer say what a decision's answer or default chose,
	// so a person can confirm what was done for them without opening it.
	Option string `json:"option,omitempty" doc:"For a decision's answer or default: the option chosen, by its key" example:"B"`
	Answer string `json:"answer,omitempty" doc:"For a decision's answer or default: the chosen option's label, or the answer's words, cut to 60 bytes, marked truncated; for delegated: whom to; for reclassified: the kind it now has" example:"Round per line"`
	Code   string `json:"code,omitempty" doc:"A refusal's code, how a claim was lost (in News expired, returned when its ticket then went back to ready, revoked with its session, taken_over, broken, or moved or closed when someone else moved its ticket out of work or closed it; in Check quiet, while the ticket is still in its state, or returned, once it went back to ready), a Not moved ticket's newest reason, a stranded claim's end (session_ended, abandoned or connection_revoked, or lease for one that ran out on a ticket with no way back to ready), a stopped claim's stop (no_change), for merged what the agent did: merged or unmerged (a line of one agent's merges and unmerges has none), or for steps_without_tickets and tickets_closed the part of the agent or person it names: planner (planned the arc) or holder (holds the arc, which another planned), and, where the planner can no longer act and nobody holds the arc, assignee (the arc is assigned to them) or asker (they asked for its plan)" example:"human_only"`
	// Operation is what a refused agent called.
	Operation string `json:"operation,omitempty" doc:"For a refusal: the operation the agent called" example:"connection.get"`
	What      string `json:"what" doc:"What happened, in words; cut to fit, marked truncated. Empty in a person's steps_without_tickets row, whose count says it"`
	// Move is an agent's own behind row's: the move its ticket needs
	// (R382, R384).
	Move string `json:"move,omitempty" doc:"For behind, in an agent's own Check: the move the ticket needs, in a few words, by the states' keys; for claim_lost there: the command that takes the ticket again; for steps_without_tickets: how to give the arc's steps their tickets; for tickets_closed: the move into Checking, or the command that claims the arc and makes it" example:"move it to in-progress"`
	ToDo int    `json:"to_do,omitempty" doc:"For behind, on approved_unmoved: the ticket's open items, what is still to do before it is closed"`
	// Count is how many a row stands for: refused attempts on one day, or
	// a group's tickets.
	Count int `json:"count,omitempty" doc:"How many the row stands for: refused attempts on one day, a group's tickets, or an arc's open steps with no ticket made from them (steps_without_tickets)"`
	// Group is a person's Check line that stands for the Not moved or
	// stale rows of one agent and situation, two or more (R403): its id,
	// which holds no name anyone chose. read_marker.set's group
	// acknowledges this line alone; needs.get's group lists its tickets.
	Group string `json:"group,omitempty" doc:"For a line of a person's Check that stands for two or more rows, Not moved or stale tickets of one agent and situation, one agent's merges and unmerges (merged) or the tickets one done fixer may have fixed (fixed_by, whose target is the fixer): its id, which needs.get's group lists the tickets of, each with its title and state, and read_marker.set's group acknowledges alone; count says how many. A steps_without_tickets row is a line of its own, one per arc, with its own group, which needs.get's group lists as the row itself: acknowledged, it stays so until the count of the arc's steps with no ticket rises; so is a tickets_closed row, until another of the arc's tickets closes" example:"g3.handoff_unmoved.a_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	// Tickets are a group's tickets' keys, in Check's order, as many as fit.
	Tickets []string `json:"tickets,omitempty" doc:"For a group: its tickets' keys, in Check's order, as many as fit, none at the write limits; needs.get's group lists them all"`
	// New is set only on a read with since, never on a news row.
	New       bool   `json:"new,omitempty" doc:"With since, on a Check or FYI row: it began after its workspace's cursor. A hint for order; a row without it still waits"`
	Read      string `json:"read,omitempty" doc:"The read that returns it whole; left out of a person's steps_without_tickets row" example:"decision.get"`
	Truncated bool   `json:"truncated,omitempty"`
	// Of is what Check folds and groups the row by on the server, with or
	// without words; never sent.
	Of CheckOf `json:"-"`
}

// CheckOf is a Not moved or stale row's ticket, by id, its agent, by id,
// and its situation: the Not moved reason, or stale (R403).
type CheckOf struct {
	Ticket, Agent, Situation string
}

// owed.list

// OwedListIn lists what a party owes (dir=by) or what is owed to it
// (dir=to), in the workspaces the caller shares with it: overdue first,
// then the oldest. 20 rows by default, at most 200, and at most 8 KB a
// page.
type OwedListIn struct {
	Dir       string `query:"dir" enum:"by,to" default:"by" doc:"by: what the party owes; to: what is owed to it"`
	Party     string `query:"party" maxLength:"50" pattern:"^(me|actor:[a-z0-9][a-z0-9._-]{0,39}|role:[A-Za-z0-9][A-Za-z0-9._-]{0,39})$" default:"me" doc:"me, actor:<handle> or role:<label>" example:"me"`
	Section   string `query:"section" enum:"decide,ratify,approve,answer,unblock" doc:"Only this section"`
	Workspace string `query:"workspace" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"Only this workspace" example:"PA"`
	Urgency   string `query:"urgency" enum:"low,normal,high,urgent" doc:"Only this urgency"`
	Cursor    string `query:"cursor" maxLength:"512" doc:"The next_cursor of the previous page"`
	Limit     int    `query:"limit" minimum:"1" maximum:"200" default:"20" doc:"At most this many rows; a page also stops at 8 KB, keeping at least one row, and then carries next_cursor"`
}

// OwedListOut is one page.
type OwedListOut struct {
	Party      string    `json:"party" doc:"The party read: a handle or role:<label>" example:"lead"`
	Dir        string    `json:"dir" enum:"by,to"`
	Rows       []OwedRow `json:"rows"`
	NextCursor string    `json:"next_cursor,omitempty" doc:"Absent on the last page"`
	Total      int       `json:"total" doc:"Rows matching the filters"`
}

// needs.get

// NeedsGetIn reads Waiting on you: every section's count and first rows, in one
// read of every workspace the caller is in. section pages one section;
// fields=counts gives the counts alone, for the app bar.
type NeedsGetIn struct {
	Section   string `query:"section" enum:"decide,ratify,approve,answer,unblock,review,check,fyi,asked,finished,news" doc:"Page this section alone, read ahead of the rest; news needs since, and goes on by next_since, not cursor; asked is You asked: answered questions, then open ones, then decisions; finished gives Finished's rows in finished, a person's, with no sections"`
	Fields    string `query:"fields" enum:"counts" doc:"counts: the counts alone, with redactions, at most 1 KB"`
	Workspace string `query:"workspace" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"Only rows of this workspace; the counts never narrow" example:"PA"`
	Urgency   string `query:"urgency" enum:"low,normal,high,urgent" doc:"Only rows of this urgency; the counts never narrow"`
	Cursor    string `query:"cursor" maxLength:"512" doc:"With section: the next_cursor of the previous page"`
	Limit     int    `query:"limit" minimum:"1" maximum:"50" default:"20" doc:"With section: at most this many rows, and on the first page every weigh-in (lean) past them"`
	// Group lists one Check line's tickets (R403): with section=check,
	// the section's rows are the group's, each with its ticket's title.
	Group  string `query:"group" maxLength:"96" pattern:"^g[0-9]{1,19}[.][a-z_]{1,32}[.][A-Za-z0-9_]{1,40}$" doc:"With section=check: list this Check group's tickets instead, oldest first, each with its title and state; a steps_without_tickets or tickets_closed line's group lists its own row; the counts stay the lines'" example:"g3.handoff_unmoved.a_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Others bool   `query:"others" doc:"With section decide or approve: page its quiet line instead, what the caller may still answer or approve that is asked of someone else; never counted, so the section's count is 0 (R406)"`
	// Since and Epoch are News's place (BAT-240): the caller keeps them,
	// and a read moves nothing.
	Since string `query:"since" maxLength:"6200" pattern:"^(session|[A-Z][A-Z0-9]{1,9}:[0-9]{1,18}(-[0-9a-f]{8})?(,[A-Z][A-Z0-9]{1,9}:[0-9]{1,18}(-[0-9a-f]{8})?)*)$" doc:"Adds news, what happened to the caller's own things after this place: the last answer's next_since, each workspace key and the place to read after, as given; or session, from where this session's digest last read, where a workspace the list leaves out starts too. It also marks each waiting row that began since as new, and lists the session's claims about to lapse in check. The read moves nothing: the caller keeps next_since" example:"PA:1131-1a2b3c4d,PB:77-9c0d1e2f"`
	Epoch string `query:"epoch" maxLength:"64" pattern:"^[A-Za-z0-9_-]+$" doc:"With since: the epoch of the answer since came from, so that a server that runs on other data is known"`
}

// NeedsGetOut is Waiting on you: the counts, then each section with its first
// rows, within 16 KB; with fields=counts the counts alone, within 1 KB.
type NeedsGetOut struct {
	Counts   NeedsCounts    `json:"counts"`
	Sections []NeedsSection `json:"sections,omitempty" doc:"Absent with fields=counts"`
	// AnswerWith says how a question under answer is answered, once for
	// them all, as the digest's does (BAT-326).
	AnswerWith string `json:"answer_with,omitempty" doc:"How a question under answer is answered, when one is listed: the operation, its type, its target, the row's object, and as_read, the entry whose words the row has; key is the row's ticket" example:"entry.append type=answer fields.target=<object> fields.as_read=<correction, else object>"`
	// Heads are the workspace heads the read saw, by key, at most 10,
	// then a count.
	Heads     map[string]int64 `json:"heads,omitempty" doc:"Each workspace's head the read saw, at most 10"`
	HeadsMore int              `json:"heads_more,omitempty" doc:"Workspaces read beyond those named"`
	// Unread names the sections a busy server left out (R225): the read
	// gives each later part what is left of the read limit, and one that
	// runs out is not read. An unread section counts 0, so the one count
	// leaves it out.
	Unread []string `json:"unread,omitempty" enum:"decide,ratify,approve,answer,unblock,review,check,fyi,asked,finished,news" doc:"Sections not read in time because the server is busy: each counts 0 and is left out of counts.total; read one again with section="`
	// LookAgainS is for a reader that waits for events: a question that
	// names no one moves on by the clock, with none (BAT-313). It is a
	// length of time, as the reader's clock may differ from the server's.
	// One asked since is not in it, so a reader asks from time to time
	// besides: the bar of every page does, for the counts.
	LookAgainS int64 `json:"look_again_s,omitempty" doc:"Read again after this many seconds, if no event has you read before: a question that names no one may have come to you by then, with no event, as the agent that has it was not there. Absent when none may move on now; one asked later may, so read from time to time besides"`
	// Redactions tells an open page that a redaction took words out since
	// it last read the counts; the bar of every page reads them.
	Redactions int64 `json:"redactions,omitempty" doc:"With fields=counts: how many redactions have been applied in the caller's workspaces, absent while there is none. When it has grown, read again what you show or keep: a redaction took words out of it"`
	// LastRedaction is the newest of them, by the id its redaction.applied
	// names as its object, so a page whose feed brought that event already
	// knows it. The ids only grow.
	LastRedaction string `json:"last_redaction,omitempty" doc:"With fields=counts: the newest of those redactions, by its id, which its redaction.applied event has as object: had you that event, you know of it already. A later redaction's id sorts after an earlier one's" example:"rd_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	// Start is Start here (R464, R469): the one row that stands out.
	Start *NeedsStart `json:"start,omitempty" doc:"Start here: the one action row that stands out, picked from every action section's rows before paging; absent when none stands out, with fields=counts, on a section= or others= read, and when the server is too busy to pick it"`
	// Arcs names each arc the rows name once (R465, R472).
	Arcs []ArcBrief `json:"arcs,omitempty" doc:"Each project or effort the rows and start name by arc, and each effort's parent, once: its title and steps"`
	// Finished is Finished's rows, on a section=finished read alone
	// (BAT-249).
	Finished     []FinishedRow `json:"finished,omitempty" doc:"With section=finished: the caller's Finished rows not dismissed, the newest first, at most 100"`
	FinishedMore int           `json:"finished_more,omitempty" doc:"With section=finished: Finished rows beyond those given"`
	// Epoch to FromHead come only with since, and not with fields=counts
	// (BAT-240). A read whose news was not read in time gives back the
	// since and epoch it was sent.
	Epoch     string   `json:"epoch,omitempty" doc:"With since: names the server's data: made with it, and the same after a restore from a backup of it. Send it as epoch beside next_since"`
	NextSince string   `json:"next_since,omitempty" doc:"With since: send it as since on the next read. It passes only the news this answer gives: a workspace with more news stands at its last row given, and one whose news this read does not show, or did not read in time, stays where it was" example:"PA:1290-5e6f7a8b,PB:91-0a1b2c3d,PC:9-7d6e5f4a"`
	LeftOut   []string `json:"left_out,omitempty" doc:"With since: the workspaces since names that the caller may not read now, or that do not exist, by key; next_since keeps the place of each, so its news goes on from there once the caller may read it"`
	Restarted []string `json:"restarted,omitempty" doc:"With since: the workspaces whose place is not in the server's history, because its data was put back from a backup older than it, or whose epoch is another: each starts where the session's digest last read"`
	FromHead  []string `json:"from_head,omitempty" doc:"With since, for a caller with no session, as a connection token: the workspaces with no cursor that holds, which start at their head, so their earlier news is not given"`
}

// FinishedRow is one of Finished's rows (BAT-249; BAT-D54 C): a ticket
// approved by review whose approval was owed to the caller, while it
// stands on that approval, or an act a coordinator did in the caller's
// place (design section 3). Its id is the event that satisfied the
// approval wait, or the coordinator's event: what finished.dismiss takes.
type FinishedRow struct {
	ID         string            `json:"id" doc:"The row's id, opaque: what finished.dismiss takes" example:"e3.1203"`
	At         int64             `json:"at" doc:"When the review approved it, or the coordinator acted"`
	By         string            `json:"by" enum:"review,coordinator" doc:"review: an independent review approved the ticket; coordinator: a coordinator acted in the caller's place, as actor, act and reason say"`
	Workspace  string            `json:"workspace" example:"PA"`
	Ticket     string            `json:"ticket" doc:"The ticket, by key; on a coordinator's act on a decision or a proposal, the ticket it is on, or empty; on an approved proposal of a move, the ticket the move moved" example:"PA-7"`
	Title      string            `json:"title" doc:"The ticket's title, or the decision's question"`
	State      string            `json:"state" doc:"The ticket's state now, or the decision's; on a proposal on no ticket, the proposal's"`
	Version    int64             `json:"version" doc:"The ticket's version now, for a send back or a reopen"`
	Review     string            `json:"review,omitempty" doc:"The review entry that approved it; absent on a coordinator's act" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Reviewer   *ApprovalReviewer `json:"reviewer,omitempty" doc:"The review's author"`
	SendBack   bool              `json:"send_back" doc:"The caller may send it back to review now, as ticket.get's approval says; false on a coordinator's act"`
	SendBackTo string            `json:"send_back_to,omitempty" doc:"With send_back: the state it goes back to, as ticket.get's approval says" example:"in-review"`
	Reopen     bool              `json:"reopen" doc:"The ticket is done and the caller may reopen it instead, as that move would judge them; false on a coordinator's act, whose undo says"`
	// A coordinator's act (by coordinator) says who, what and why, and
	// its own undo.
	Actor     string   `json:"actor,omitempty" doc:"On a coordinator's act: the coordinator, by handle" example:"lead-coord"`
	Act       string   `json:"act,omitempty" enum:"dropped,wont_fix,moved,proposal_approved,proposal_denied,answered,question_answered,wait_cancelled,wait_closed,claim_broken" doc:"On a coordinator's act: what it did"`
	To        string   `json:"to,omitempty" doc:"On a move (act moved, dropped or wont_fix), or an approved proposal of a move: the state it moved the ticket to"`
	Reason    string   `json:"reason,omitempty" doc:"On a coordinator's act: its reason; on an answer, the option it chose by its key and label, or the text it gave" example:"Option B, Gift card first"`
	What      string   `json:"what,omitempty" doc:"On a coordinator's act: the act in one line, at most 140 characters, as lead-coord dropped PA-9: no budget"`
	Object    string   `json:"object,omitempty" doc:"On an act on a decision or a proposal: its key" example:"PA-D7"`
	Approved  string   `json:"approved,omitempty" doc:"On an approved proposal that moved no ticket by itself: what it approved, in one line, when the caller may read the proposal" example:"Set PA's focus: Now PA-3; Next none; paused none"`
	Read      string   `json:"read,omitempty" enum:"ticket.get,decision.get,proposal.get" doc:"On a coordinator's act: the read that opens it"`
	Undo      string   `json:"undo,omitempty" enum:"restore,reopen,override,ticket" doc:"On a coordinator's act: its undo while what it did still stands and the caller may make it, as that move or answer would judge the caller: restore (a drop, the ticket still in that state; restore_to names where on an arc), reopen (a Won't fix, still there), override (an answer, the decision still answered); on an approved proposal of a move, the move's own; else ticket: open it, with no one-step undo"`
	RestoreTo string   `json:"restore_to,omitempty" doc:"With undo restore on an arc: where Restore takes it, ticket.get's restore_to" example:"shaping"`
	Passed    []string `json:"passed,omitempty" enum:"full_column,open_waits,review" doc:"On a move a coordinator made, or an approved proposal's move: each guard it passed that a person confirms: full_column (a column at its limit), open_waits (the ticket's open waits), review (the review by someone else)"`
}

// finished.dismiss

// FinishedDismissIn marks Finished rows read for the caller (BAT-249).
type FinishedDismissIn struct {
	Body FinishedDismissBody
}

// FinishedDismissBody names the rows: ids, or all.
type FinishedDismissBody struct {
	IDs []string `json:"ids,omitempty" maxItems:"100" uniqueItems:"true" pattern:"^e[0-9]{1,19}[.][0-9]{1,19}$" doc:"The rows to dismiss, by id; none with all" example:"[\"e3.1203\"]"`
	All bool     `json:"all,omitempty" doc:"Dismiss every Finished row the caller has now; send no ids"`
}

// said_done.dismiss

// SaidDoneDismissIn is Not done on a said-done Check row (BAT-251).
type SaidDoneDismissIn struct {
	Body SaidDoneDismissBody
}

// SaidDoneDismissBody names the row.
type SaidDoneDismissBody struct {
	ID string `json:"id" pattern:"^e[0-9]{1,19}[.][0-9]{1,19}$" doc:"The said-done row's id (a behind row whose code is done_unmoved): the agent's note that said the work is done" example:"e3.1203"`
}

// SaidDoneDismissOut counts the rows dismissed.
type SaidDoneDismissOut struct {
	Dismissed int `json:"dismissed" doc:"1 when the row was marked read now; 0 when it was already"`
}

// FinishedDismissOut counts the rows dismissed.
type FinishedDismissOut struct {
	Dismissed int `json:"dismissed" doc:"Rows marked read now; a row already dismissed counts 0"`
}

// NeedsStart is Start here (R464, R469): one row, never a list, shown only
// when it stands out. The pick reads every action section's rows before
// paging: the most overdue first, then urgent before high, then one that
// holds up someone's work (it blocks a ticket; the agent with a live claim
// on a ticket it blocks waits on it), then the oldest, in
// needs.get's own order. Whatever why says, a row that blocks a ticket
// names it and the agent waiting on it.
type NeedsStart struct {
	Why     string  `json:"why" enum:"overdue,urgency,holds" doc:"Why it stands out, the first of: overdue, its urgency (urgent or high), or it holds up someone's work"`
	Holds   string  `json:"holds,omitempty" doc:"When the row blocks a ticket, whatever why says: that ticket, by key; the one the agent waiting claims, when one does" example:"PA-6"`
	Waiting string  `json:"waiting,omitempty" doc:"When the row blocks a ticket, whatever why says: the agent that waits on it, by handle, which holds a live claim on a ticket the row blocks" example:"impl-1"`
	Row     OwedRow `json:"row" doc:"The row, as its section lists it"`
}

// NeedsCounts are needs.get's counts: the one count and its breakdown.
type NeedsCounts struct {
	// Total is the one count: decide, ratify, approve, answer, unblock,
	// review, unacknowledged check and answers, in every workspace.
	Total   int `json:"total" doc:"The one count: decide, ratify, approve, answer, unblock, review, unacknowledged check and answers"`
	Decide  int `json:"decide"`
	Ratify  int `json:"ratify"`
	Approve int `json:"approve"`
	Answer  int `json:"answer"`
	Unblock int `json:"unblock"`
	// Review counts the tickets in a review state that wait on the
	// caller (R226).
	Review int `json:"review" doc:"Tickets in a review state that wait on the caller"`
	Check  int `json:"check"`
	// FYI and Asked are shown, never counted.
	FYI   int `json:"fyi" doc:"Never counted"`
	Asked int `json:"asked" doc:"Decisions and open questions the caller asked of someone else: never counted"`
	// Finished counts a person's Finished rows they have not dismissed
	// (BAT-249): never counted in total.
	Finished int `json:"finished" doc:"Finished rows the caller, a person, has not dismissed: tickets approved by review whose approval was owed to them, in the last 30 days; never counted. An agent's is 0"`
	// Answers are You asked's answers to the caller's questions, counted
	// until it accepts one, replies after it or reopens the question
	// (D66 B; R241). An agent's are listed and never counted (R243).
	Answers int `json:"answers" doc:"Answers to a person's questions it has not accepted, replied to or reopened: counted. An agent's answers are listed in You asked, never counted: 0"`
	// Requests counts Approve's enrolment requests and proposals, which
	// Team's Waiting for you and Decide's batch take.
	Requests int `json:"requests" doc:"Of approve: enrolment requests and proposals"`
}

// NeedsSection is one section of needs.get: its count, its first rows, and
// how to page the rest.
type NeedsSection struct {
	Section string `json:"section" enum:"decide,ratify,approve,answer,unblock,review,check,fyi,asked,news"`
	Count   int    `json:"count"`
	// Rows are an action section's; Checks are Check's and FYI's. A
	// weigh-in never waits behind more (R427).
	Rows   []OwedRow  `json:"rows,omitempty" doc:"An action section's first rows, then every weigh-in (lean) past them, so more counts only the rest; with section, a page after a cursor leaves out the weigh-ins the first page carried"`
	Checks []CheckRow `json:"checks,omitempty" doc:"Check's, FYI's and News's rows; News's are the oldest first, at most 20 or limit"`
	// Asked are You asked: on Decide the decisions the caller raised and
	// addressed to someone else, never counted (ruling 30); on Answer its
	// questions to others, answered ones first, counted until it acts.
	Asked []OwedRow `json:"asked,omitempty" doc:"Decide and Answer only: what the caller asked of someone else; an answer waiting on the caller is counted"`
	// Elsewhere counts Check's rows from workspaces the caller is not in,
	// with no key and no text (P-03).
	Elsewhere int `json:"elsewhere,omitempty" doc:"Check only: rows from workspaces the caller is not in"`
	// Others and OthersOf are Decide's and Approve's quiet line (R406):
	// what the caller may still answer or approve that is asked of someone
	// else, never counted, and whom.
	Others     int      `json:"others,omitempty" doc:"Decide and Approve only: decisions the caller may still answer, or approvals and proposals it may still give, that are asked of someone else; never counted. None for decisions while the workspace's others_may_answer is off"`
	OthersOf   []string `json:"others_of,omitempty" doc:"Whom the others are asked of or wait on, by handle or role:<label>, most first, at most 4: a fourth says there are more than three" example:"lead"`
	More       int      `json:"more" doc:"Rows beyond those shown"`
	NextCursor string   `json:"next_cursor,omitempty" doc:"With section: the next page"`
}

// read_marker.set

// ReadMarkerSetIn moves one of the caller's read markers forward (appendix
// C3, E2): bookkeeping, written outside a command and recording no event,
// from the web only.
type ReadMarkerSetIn struct {
	Body ReadMarkerSetBody
}

// ReadMarkerSetBody names the marker and where it moves to: a sequence
// number, or for check, and for notify with no workspace (the bell's
// sign-in rows), the last row's time and id. A marker never moves back.
type ReadMarkerSetBody struct {
	Scope     string `json:"scope" enum:"workspace,ticket,fyi,check,notify,question" doc:"workspace, ticket, fyi, check, notify, or question: accepting the answer to one of the caller's questions"`
	Workspace string `json:"workspace,omitempty" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace; none for check, and none for notify's marker of the sign-in rows" example:"PA"`
	Ticket    string `json:"ticket,omitempty" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"For scope ticket: the ticket" example:"PA-7"`
	Entry     string `json:"entry,omitempty" pattern:"^e_[0-9A-HJKMNP-TV-Z]{26}$" doc:"For scope question: the caller's question" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Seq       int64  `json:"seq,omitempty" minimum:"0" doc:"The sequence number read to, for a marker with a workspace but question's"`
	At        int64  `json:"at,omitempty" minimum:"0" doc:"For check, and notify with no workspace: the last row's time; for question: the answer.at of the answer accepted"`
	ID        string `json:"id,omitempty" maxLength:"64" doc:"For check, and notify with no workspace: the last row's id" example:"e3.1203"`
	// Group acknowledges one Check line alone (R403): the group's own
	// marker, by its at and id, which leaves Check's cursor and the other
	// lines where they stand.
	Group string `json:"group,omitempty" maxLength:"96" pattern:"^g[0-9]{1,19}[.][a-z_]{1,32}[.][A-Za-z0-9_]{1,40}$" doc:"For check: acknowledge this group's line alone, with its at and id; the other lines stay" example:"g3.handoff_unmoved.a_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
}

// ReadMarkerSetOut is the marker as it now stands.
type ReadMarkerSetOut struct {
	Scope       string `json:"scope" enum:"workspace,ticket,fyi,check,notify,question"`
	Seq         int64  `json:"seq,omitempty"`
	PreviousSeq int64  `json:"previous_seq,omitempty" doc:"Where it stood, for show again"`
	At          int64  `json:"at,omitempty"`
	ID          string `json:"id,omitempty"`
	// Moved is false when the marker stood at or past the place given.
	Moved bool `json:"moved" doc:"false when it stood at or past the place given: a marker never moves back"`
}

// fyi.read

// FyiReadIn marks the calling agent's own FYI read up to a sequence number
// of the workspace (R366): its FYI marker there, which read_marker.set
// moves for a person on the web, moves forward, and its mention rows at or
// below it clear.
type FyiReadIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Body FyiReadBody
}

// FyiReadBody names how far the agent read.
type FyiReadBody struct {
	Seq            int64  `json:"seq" minimum:"1" doc:"The workspace's sequence number read to, at most its head: needs.get's heads gives the head the read saw" example:"1203"`
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
}

// FyiReadOut is the agent's FYI marker as it now stands, and the event
// that recorded the move.
type FyiReadOut struct {
	Workspace   string `json:"workspace" example:"PA"`
	Seq         int64  `json:"seq" doc:"Where the marker stands"`
	PreviousSeq int64  `json:"previous_seq,omitempty" doc:"Where it stood before this move"`
	// Moved is false when the marker stood at or past the seq given: then
	// nothing is recorded.
	Moved    bool  `json:"moved" doc:"false when it stood at or past the seq given: it never moves back, and nothing is recorded"`
	EventSeq int64 `json:"event_seq,omitempty" doc:"The fyi.read event that recorded the move; none when it did not move"`
}
