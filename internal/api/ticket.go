package api

import (
	"strconv"

	"baton/internal/problem"
	"baton/internal/workflow"
)

// Tickets, transitions, the board and the feed (plan section 2, section 5).
// Writes lock the workspace named by {ws}, or by the ticket key's prefix.

// ticket.create

// TicketCreateIn creates a ticket in the workflow's initial state. Agents
// must send an idempotency key (422 idempotency_key_required).
type TicketCreateIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Body TicketCreateBody
}

// TicketCreateBody describes the ticket.
type TicketCreateBody struct {
	IdempotencyKey string   `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Required from agents: a stable key naming the intent, such as PA:demo:checkout" example:"PA:demo:checkout"`
	Title          string   `json:"title" lint:"text" minLength:"1" maxLength:"200" example:"Checkout flow: wrong total when a discount code and a gift card are combined"`
	Type           string   `json:"type,omitempty" lint:"text" minLength:"1" maxLength:"40" doc:"One of the config's types, or the arc type, which files an arc in the arc workflow's first state" example:"bug"`
	Priority       string   `json:"priority,omitempty" lint:"text" minLength:"1" maxLength:"40" doc:"One of the config's priorities" example:"high"`
	Labels         []string `json:"labels,omitempty" lint:"text" maxItems:"20" uniqueItems:"true" minLength:"1" maxLength:"40" doc:"Each declared in the config (422 invalid_reference otherwise)" example:"[\"checkout\"]"`
	Assignees      []string `json:"assignees,omitempty" lint:"text" maxItems:"10" uniqueItems:"true" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" doc:"Handles of members" example:"[\"impl-1\"]"`
	// Assign auto lets the board pick the assignee (BAT-225).
	Assign string         `json:"assign,omitempty" lint:"identifier" enum:"auto" doc:"auto: the board picks the assignee from the agents who worked on similar tickets, as assignee.suggest does, and assigned says whom and why; name no assignees with it. With no state, the ticket files in its type's first ready state when that state's required fields are met and its creator may make the move there, else in the initial state with the warning auto_not_ready" example:"auto"`
	Fields map[string]any `json:"fields,omitempty" lint:"json" maxProperties:"50" doc:"Ticket fields by name, typed by the config; every string inside is linted. The server's own: an arc's no_gos, at most 10 lines of 120 bytes; from_item, the id of an open plan item of the ticket's arc it is made from (a done or dropped one is reopened first; an arc done or dropped is 422 ticket_closed), which ticket.update moves onto another open step; and an arc's pictures, set by ticket.update once the arc exists"`
	// Summary is the ticket's living summary, which starts at version 1
	// whether or not one is sent (slice 2a plan, section 2).
	Summary *SummaryFields `json:"summary,omitempty" doc:"The ticket's summary: goal, status, next step and notes; it starts at version 1"`
	// Parent is the ticket's parent, of the same workspace; a parent that
	// would close a cycle gets 422 dependency_cycle (I21).
	Parent string `json:"parent,omitempty" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The parent ticket, of the same workspace" example:"PA-3"`
	// Template creates it from a template's active version: its required
	// fields and sections are checked, and the version recorded (slice 4
	// plan, section 2).
	Template string `json:"template,omitempty" lint:"identifier" pattern:"^[a-z][a-z0-9-]{0,39}$" doc:"Create it from this template's active version" example:"bug-report"`
	// Signals, and the three answers to the find check (find-step plan,
	// section 4): add the report to an open ticket instead of filing,
	// link the new one, or say why it differs.
	Signals        *Signals        `json:"signals,omitempty" doc:"Paths, an error's signature and fingerprint, tests and commits: what ticket.similar and the find check match on"`
	DuplicateOf    string          `json:"duplicate_of,omitempty" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"Add this report to that open ticket as a note, with its signals, and file nothing (422 duplicate_of_closed for a done or closed one)" example:"PA-42"`
	RelatesTo      []string        `json:"relates_to,omitempty" lint:"identifier" maxItems:"5" uniqueItems:"true" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"File it and link it relates-to each of these, at most 5" example:"[\"PA-42\"]"`
	NotDuplicateOf *NotDuplicateOf `json:"not_duplicate_of,omitempty" doc:"File it as distinct from these tickets; because is required when a named key is a strong candidate"`
}

// TicketCreateOut acknowledges the new ticket.
type TicketCreateOut struct {
	Ticket TicketRef `json:"ticket"`
	// Waits names the approval wait a ticket created into a state that
	// awaits a human gets.
	Waits *Effects `json:"waits,omitempty" doc:"The waits it opened: an approval wait, created into a state that awaits a human"`
	// Items names the items its template's checklist added, each with
	// what done means (F7).
	Items *Effects `json:"items,omitempty" doc:"The items its template's checklist added"`
	// Warnings never refuse: the ticket and its summary are kept, as
	// summary.update keeps an edit (R390).
	Warnings []problem.Violation `json:"warnings,omitempty" doc:"What was kept but is worth a look: unknown_mention, under each summary field (as summary.notes) whose @handles name no member of the workspace, which stay text; outside_tracker on title, when the title names an issue in another tracker, as ticket.update's; where agent checks say refuse, an agent's is refused 422 outside_tracker; ticket_without_step on fields.from_item, on an agent's ticket under an arc whose plan has open steps, when neither it nor a ticket between it and the arc is on one: it names the open steps, five and a count, and the ticket.update that puts the ticket on one"`
	EventSeq int64               `json:"event_seq"`
	// AddedTo is the open ticket duplicate_of added the report to, which
	// ticket names too, at its version; no ticket was filed (R446).
	AddedTo string `json:"added_to,omitempty" doc:"With duplicate_of: the ticket the report was added to, which ticket names at its unchanged version; no ticket was filed" example:"PA-42"`
	// Assigned is assign auto's pick, or why there is none.
	Assigned *AssignedView `json:"assigned,omitempty" doc:"With assign auto: the pick and why, or why there is none"`
	// AssignRequest is the question asking the assign.unsure_to role to
	// assign it when the board was not sure, or why none was asked.
	AssignRequest *AssignRequestView `json:"assign_request,omitempty" doc:"With assign auto and no sure pick: the question asking the workspace's assign.unsure_to role to assign it, or why none was asked; within 200 bytes"`
}

// TicketRef names a ticket in an acknowledgement.
type TicketRef struct {
	Key     string `json:"key" example:"PA-7"`
	Version int64  `json:"version" example:"1"`
}

// ticket.get

// TicketGetIn reads one ticket: compact by default. view=current adds the
// current-state view (slice 2a plan, section 5).
type TicketGetIn struct {
	Key      string   `path:"key" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	Full     bool     `query:"full" doc:"Every field in full"`
	Fields   []string `query:"fields" maxItems:"50" maxLength:"80" doc:"Only these fields, comma-separated"`
	MaxChars int      `query:"max_chars" minimum:"20" maximum:"16384" doc:"Cut each text value to this many characters, marking the ticket truncated"`
	View     string   `query:"view" enum:"current" doc:"current adds the current-state view: the summary, flags, the last hand-off, open findings and questions, the latest evidence and activity counts, at most 16 KB in all"`
}

// TicketGetOut is the ticket and the moves allowed from its state, and with
// view=current its current-state view.
type TicketGetOut struct {
	Ticket TicketView `json:"ticket"`
	// NextTransitions lists each target, what it needs and which of its
	// guards would pass as pending (plan section 5). With view=current
	// the budget may cut it, counting the rest under
	// current.omitted.next_transitions.
	NextTransitions []workflow.Target `json:"next_transitions"`
	// RestoreTo is where a dropped arc goes back to (BAT-D45 A).
	RestoreTo string `json:"restore_to,omitempty" doc:"On an arc in a closed state (Dropped): the state it was dropped from, or for Plan review and Checking the state before them (Shaping, Building); idea when the drop's event cannot be read. It binds a coordinator's opened move only (reopen on, with the arcs permission): that move out of Dropped may go only there, and next_transitions lists only it, needing no claim; a person, or an agent whose move is not opened, reads every move out. Left out on any other ticket" example:"shaping"`
	AsOfSeq   int64  `json:"as_of_seq" doc:"The workspace's sequence number the read saw"`
	// Current is the current-state view, with view=current only.
	Current *CurrentView `json:"current,omitempty" doc:"The current-state view; with view=current only"`
	// Arc is a child's arc block and Rollup an arc's children in brief
	// (arcs plan, sections 2 and 5). With view=current each is cut first,
	// whole, before the refs too, and counted under current.omitted's one
	// key arc, the parts cut.
	Arc    *SnapshotArc `json:"arc,omitempty" doc:"The nearest arc in brief; with view=current cut first, whole, then the arc's own read has it"`
	Rollup *ArcRollup   `json:"rollup,omitempty" doc:"An arc's children in brief; with view=current cut first, whole"`
	// SinceSeen and ReadSeq are a person's own on an arc (R410): what
	// changed under it past their marker on it (read_marker, scope
	// ticket), and the sequence number to move that marker to.
	SinceSeen *ArcSinceSeen `json:"since_seen,omitempty" doc:"On an arc, for a person with a marker on it (read_marker.set, scope ticket): the arc and its direct children changed since by someone else; left out for an agent and for a person with no marker on the arc"`
	ReadSeq   int64         `json:"read_seq,omitempty" doc:"On an arc, for a person: the workspace's latest sequence number at this read, the seq read_marker.set with scope ticket takes to mark the arc seen; left out for an agent and on any other ticket"`
	// ToDoOwner is who is left with an approver's asks (BAT-187).
	ToDoOwner string `json:"to_do_owner,omitempty" doc:"While the ticket waits for an approval that takes asks (ticket.transition): who they go to, by handle: of its agent assignees the one that held it last, or with no one assigned the agent that held it last; else the first person assigned; else you. With view=current only" example:"impl-1"`
	// PicturesCount is an arc's pictures and its steps' pictures and
	// diagrams, which ticket.pictures reads (BAT-148).
	PicturesCount int `json:"pictures_count,omitempty" doc:"An arc's pictures (fields.pictures) and its steps' pictures and mermaid diagrams, as ticket.pictures reads them; left out at none"`
	// AssigneeResponsible names each agent assignee's responsible humans
	// in this workspace, as the reader sees them now (R367).
	AssigneeResponsible map[string][]string `json:"assignee_responsible,omitempty" doc:"By agent assignee, the responsible humans its live connections to this workspace name, sorted; an assignee with none is left out. With view=current cut with the assignees" example:"{\"impl-1\":[\"lead\"]}"`
	// Approval is the approve move the ticket stands on (BAT-249).
	Approval *TicketApproval `json:"approval,omitempty" doc:"The approval the ticket stands on: its last move out of an approving state along the move that approves (the one labelled approve, or else the one the web's Approve makes), left out before one and once a reject, a send back or a reopen undid it"`
}

// How a ticket was approved.
const (
	ApprovalByPerson = "person"
	ApprovalByAgent  = "agent"
	ApprovalByReview = "review"
)

// TicketApproval is a ticket's approval: by a person's Approve, by an
// agent's where the workflow lets agents make that move, or by a READY
// review where Approve by review is on, and whether the reader may send it
// back now.
type TicketApproval struct {
	By       string            `json:"by" enum:"person,agent,review" doc:"person: a person's Approve; agent: an agent's, where the workflow opens the move to agents or, on a project, the agent holds the arcs permission; review: a READY review approved it as the system, under Approve by review" example:"review"`
	Review   string            `json:"review,omitempty" doc:"For by review: the READY review it passed on" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Reviewer *ApprovalReviewer `json:"reviewer,omitempty" doc:"For by review: the review's author"`
	At       int64             `json:"at" doc:"When it was approved, in UTC milliseconds"`
	SendBack bool              `json:"send_back" doc:"The reader, a person, may send it back to review now: the ticket stands where the approval moved it, and the reader may make the human-only move out to where the approval's reject move leads"`
	// SendBackTo names the state, so no reader picks it from the moves.
	SendBackTo string `json:"send_back_to,omitempty" doc:"With send_back: the state it goes back to, for ticket.transition's to" example:"in-review"`
}

// ApprovalReviewer is the author of the review an approval by review
// passed on.
type ApprovalReviewer struct {
	Handle  string `json:"handle" example:"rev-2"`
	Kind    string `json:"kind" enum:"human,agent" example:"agent"`
	Session string `json:"session,omitempty" doc:"The session it wrote the review in"`
}

// ArcSinceSeen is what changed on an arc and its direct children past a
// person's marker on it (R410), as each ticket's last change counts it: a
// move, an entry, an edit, a summary update, a parent change, an
// assignment (a first claim's among them), a question or a wait; never a
// claim's renewal. A ticket whose last change is the person's own is left
// out.
type ArcSinceSeen struct {
	Count    int      `json:"count" doc:"The arc and its direct children whose last change is past the marker: a move, an entry, an edit, a summary update, a parent change, an assignment (a first claim's among them), a question or a wait, never a claim's renewal. A ticket whose last change is the person's own is not counted"`
	Keys     []string `json:"keys" maxItems:"20" doc:"Their keys, the newest change first: at most 20" example:"[\"PA-8\",\"PA-6\"]"`
	SinceSeq int64    `json:"since_seq" doc:"The marker: the sequence number the person last marked the arc seen at"`
	SinceAt  int64    `json:"since_at" doc:"When the person last marked the arc seen, in UTC milliseconds"`
}

// TicketView is one ticket.
type TicketView struct {
	Key            string         `json:"key" example:"PA-7"`
	Title          string         `json:"title" example:"Checkout flow: wrong total when a discount code and a gift card are combined"`
	Type           string         `json:"type" example:"bug"`
	State          string         `json:"state" example:"backlog"`
	Category       string         `json:"category" enum:"backlog,ready,active,review,done,closed"`
	Priority       string         `json:"priority" example:"high"`
	Labels         []string       `json:"labels" example:"[\"checkout\"]"`
	Assignees      []string       `json:"assignees" example:"[\"impl-1\"]"`
	Fields         map[string]any `json:"fields"`
	Version        int64          `json:"version"`
	StateEnteredAt int64          `json:"state_entered_at"`
	CreatedAt      int64          `json:"created_at"`
	CreatedBy      Actor          `json:"created_by"`
	Changed        Changed        `json:"changed" doc:"The last change: when, its event and its actor"`
	Parent         string         `json:"parent,omitempty" doc:"The parent ticket" example:"PA-3"`
	Truncated      bool           `json:"truncated,omitempty" doc:"Some text was cut; full=true returns it whole"`
	// Signals are whole with full=true; view=current has the error's
	// fingerprint and at most 3 paths, with SignalCounts, within 400
	// bytes. DuplicateOf names the ticket a merged one went into.
	Signals      *Signals      `json:"signals,omitempty" doc:"Its signals: whole with full=true; in view=current the error's fingerprint, none once its signature is redacted, and at most 3 paths, within 400 bytes with signal_counts"`
	SignalCounts *SignalCounts `json:"signal_counts,omitempty" doc:"In view=current: how many paths, tests and commits its signals hold"`
	DuplicateOf  string        `json:"duplicate_of,omitempty" doc:"For a ticket in the duplicate state: the ticket it was merged into" example:"PA-42"`
	// AutoAssigned is assign auto's record, while nobody has changed what
	// it set.
	AutoAssigned *AssignedView `json:"auto_assigned,omitempty" doc:"Filed with assign auto: the pick and why, or why there is none, within 200 bytes; absent once someone changes the assignees, or they no longer match it"`
	// AssignRequest is assign auto's question to the assign.unsure_to
	// role, open or closed, or why none was asked.
	AssignRequest *AssignRequestView `json:"assign_request,omitempty" doc:"Filed with assign auto and no sure pick: the question asking the workspace's assign.unsure_to role to assign it, open until someone is assigned, or why none was asked; within 200 bytes"`
	// SummaryStatus is the summary's status in ticket.get's read without
	// the view, which gives the summary whole (BAT-52).
	SummaryStatus string `json:"summary_status,omitempty" doc:"The summary's status on one line, cut as the fields' texts are and marked truncated; as written with full=true. Left out when the summary has no status, and with view=current, whose current.summary gives the summary; summary.get gives it alone" example:"F3 fixed in 9c41e7a; CI running."`
}

// ticket.list

// TicketListIn lists a workspace's tickets: 20 rows by default, at most
// 200, and at most 8 KB a page (appendix C2; slice 1 ruling R14). With changed_since_seq, rows come in (updated_seq, key) order and
// the first page pins as_of_seq in the cursor: no ticket repeats within one
// scan, and a ticket changed during the scan appears in the next scan, which
// starts from as_of_seq.
type TicketListIn struct {
	WS       string   `path:"ws" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	State    []string `query:"state,explode" maxItems:"20" maxLength:"40" doc:"Only these states, by their names in the workflow; repeatable. One the workspace does not have is refused"`
	Category string   `query:"category" enum:"backlog,ready,active,review,done,closed" doc:"Only states of this category"`
	// Status and CreatedBy are a person's tickets' (BAT-244): open or done
	// by category, and who filed it.
	Status          []string `query:"status,explode" maxItems:"2" enum:"open,done" doc:"open: states of category backlog, ready, active or review; done: done or closed; repeatable, and both mean any"`
	CreatedBy       string   `query:"created_by" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" doc:"Only tickets filed by this handle; me for the caller"`
	Type            string   `query:"type" maxLength:"40" doc:"Only this type"`
	Label           string   `query:"label" maxLength:"40" doc:"Only tickets with this label"`
	Assignee        string   `query:"assignee" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" doc:"Only tickets assigned to this handle; me for the caller"`
	ChangedSinceSeq int64    `query:"changed_since_seq" minimum:"0" doc:"Only tickets changed after this sequence number: an earlier response's as_of_seq or event_seq"`
	Parent          string   `query:"parent" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"Only the children of this ticket" example:"PA-3"`
	// WaitingOn and BlockedOn select by open waits (slice 2c plan,
	// ruling 22): what a party owes, as decision.list's waiting_on; or what waits
	// on a human (design 10.1).
	WaitingOn string `query:"waiting_on" maxLength:"50" pattern:"^(me|actor:[a-z0-9][a-z0-9._-]{0,39}|role:[A-Za-z0-9][A-Za-z0-9._-]{0,39})$" doc:"me, actor:<handle> or role:<label>: tickets with an open wait it owes" example:"me"`
	BlockedOn string `query:"blocked_on" enum:"human" doc:"human: tickets with an open wait only a human can close"`
	// ReadyFor and Behind are the digest's calls for the rest of its ready
	// and behind parts (slice 2d plan, section 2; R170).
	ReadyFor string `query:"ready_for" enum:"me" doc:"me: tickets ready for the caller to take, and the reviews that wait on it"`
	Behind   string `query:"behind" enum:"me" doc:"me: the caller's tickets marked Not moved"`
	// ClaimedBy, Flag and ChangedSince are slice 3's (slice 3 plan,
	// section 2; ruling 11).
	ClaimedBy    string `query:"claimed_by" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" doc:"Only tickets claimed by this handle; me for the caller"`
	Flag         string `query:"flag" enum:"stale,unheld,quiet,stranded,idle,parked" doc:"Only tickets with this flag"`
	ChangedSince string `query:"changed_since" format:"date-time" maxLength:"64" doc:"Only tickets changed at or after this RFC 3339 time, resolved under server time to a sequence number; a future time is refused" example:"2026-11-02T09:00:00Z"`
	// Arc is the arcs step's (arcs plan, section 2); none is for tidying a
	// board (BAT-186).
	Arc string `query:"arc" pattern:"^(none|[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17})$" doc:"Only the tickets whose nearest arc is this one; none: those with no arc above them, arcs themselves left out" example:"PA-20"`
	// With is the Projects page's, which reads every project at once, and a
	// project's own page's, which reads all of its tickets (BAT-293).
	With   string `query:"with" enum:"project,child" doc:"For a page that shows many tickets whole; a page then stops at 64 KB instead of 8. project: each arc's row carries project, what ticket.get reads of it as the caller; send it with type, the workspace's arc type: other rows carry none. child: no row is cut, its created_by has the host label, and it carries child, what else ticket.get reads of a ticket that its project's page shows; send it with parent"`
	Cursor string `query:"cursor" maxLength:"512" doc:"The next_cursor of the previous page"`
	Limit  int    `query:"limit" minimum:"1" maximum:"200" default:"20" doc:"At most this many rows; a page also stops at 8 KB (64 KB when with is sent), keeping at least one row, and then carries next_cursor"`
}

// TicketListOut is one page: up to limit rows or 8 KB (64 KB when with is
// sent), whichever comes first; next_cursor carries on from its last row.
type TicketListOut struct {
	Tickets    []TicketRow `json:"tickets"`
	NextCursor string      `json:"next_cursor,omitempty" doc:"Absent on the last page"`
	Total      int         `json:"total" doc:"Tickets matching the filters"`
	AsOfSeq    int64       `json:"as_of_seq" doc:"The workspace's sequence number the scan reads as of"`
	// ResolvedSeq is changed_since's time resolved (slice 3 plan, ruling 11).
	ResolvedSeq int64 `json:"resolved_seq,omitempty" doc:"With changed_since: the first sequence number at or after its time, or the next one when none is yet; the list holds the tickets changed at or after it"`
}

// TicketRow is one ticket in a list: at most 360 bytes (appendix C2), so
// long text is cut and marked truncated.
type TicketRow struct {
	Key        string   `json:"key" example:"PA-7"`
	Title      string   `json:"title" example:"Checkout flow: wrong total when a discount code and a gift card are combined"`
	Type       string   `json:"type" example:"bug"`
	State      string   `json:"state" example:"ready"`
	Priority   string   `json:"priority" example:"high"`
	Labels     []string `json:"labels,omitempty" example:"[\"checkout\"]"`
	Assignees  []string `json:"assignees,omitempty" example:"[\"impl-1\"]"`
	Version    int64    `json:"version"`
	UpdatedSeq int64    `json:"updated_seq"`
	// Wait is the kind of the ticket's first open wait; OwedByMe the first
	// section the caller would act on it in (slice 2c plan, section 2).
	Wait     string `json:"wait,omitempty" enum:"decision,ticket,question,approval,actor,role,external" doc:"The kind of its first open wait"`
	OwedByMe string `json:"owed_by_me,omitempty" enum:"decide,ratify,approve,answer,unblock,lean" doc:"The first section the caller would act on it in; lean when the caller is asked only to weigh in on it (its approval, or a decision it waits on), not to act"`
	// LeanOn names what a lean is on: the decision's key, or absent for
	// the ticket's approval.
	LeanOn string `json:"lean_on,omitempty" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-D[1-9][0-9]{0,17}$" doc:"With owed_by_me lean: the decision the caller is asked to weigh in on; absent when it is the ticket's approval. Cut whole, after why, from a row over its size, which says truncated" example:"PA-D3"`
	// Why is why the ticket is ready for the caller, the digest's short
	// reason (R179, CB1-G11).
	Why string `json:"why,omitempty" example:"active, no open wait, assigned to me" doc:"Why the ticket is ready for the caller, or, for a review that waits on it, what to do; sent only with ready_for=me"`
	// Holder and Lease are its live claim as short values (R200, CM3-G1);
	// the claim flags are on the card and in ticket.get. A ready row has
	// no holder: its why says the caller's session holds it (ruling 20).
	Holder string `json:"holder,omitempty" enum:"me,other" doc:"Who holds it: the caller's session, or another"`
	Lease  string `json:"lease,omitempty" enum:"not_renewing" doc:"Its holder has missed two renewals"`
	// CreatedBy is the ticket's filer, its handle and kind: the Arcs page
	// lists an agent's ideas apart (BAT-D14; R224), and a person's tickets
	// say "Filed" (BAT-244).
	CreatedBy *Actor `json:"created_by,omitempty" doc:"Who filed it, by handle and kind, as ticket.get's created_by reads it"`
	// Category and UpdatedAt let a list across workspaces read a row's
	// state as Not done or Done, and when it changed (BAT-244).
	Category  string `json:"category,omitempty" enum:"backlog,ready,active,review,done,closed" doc:"Its state's category"`
	UpdatedAt int64  `json:"updated_at,omitempty" doc:"When it last changed, in milliseconds"`
	// StateEnteredAt and StateEnteredBy are when a done or dropped arc
	// entered its state and who moved it there: the Arcs page's Finished
	// recently says who accepted or dropped it (R409). Under with=child
	// every finished ticket's row has them, for its project's Activity
	// (BAT-82).
	StateEnteredAt int64  `json:"state_entered_at,omitempty" doc:"On a done or dropped arc's row, and with with=child on every done or closed ticket's: when it entered its state"`
	StateEnteredBy *Actor `json:"state_entered_by,omitempty" doc:"Beside state_entered_at: who moved it into its state, by handle and kind"`
	// DuplicateOf is a merged ticket's: the ticket it went into.
	DuplicateOf string `json:"duplicate_of,omitempty" doc:"For a ticket in the duplicate state: the ticket it was merged into" example:"PA-42"`
	// Arc, Step and Item say where the ticket stands, so a coordinator
	// tidying a board opens none for it (BAT-186): Arc as a card and a
	// needs.get row name it, Item as item.make_tickets names a ticket's step.
	Arc       string `json:"arc,omitempty" doc:"Its nearest arc's key; absent when no arc is above it. ticket.list alone gives arc, step and item" example:"PA-20"`
	Step      int    `json:"step,omitempty" doc:"The step it was made from, by its place among the open and done steps of arc's plan, from 1, as the project page numbers them; absent when it was made from none, and when item is a step the plan has dropped or another arc's" example:"3"`
	Item      string `json:"item,omitempty" doc:"The step it was made from, by id, its fields.from_item. Cut whole, before the title, from a row over its size that has step, and last from one that has none; the row says truncated" example:"i_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Truncated bool   `json:"truncated,omitempty" doc:"Some text was cut; ticket.get returns it whole"`
	// Project is outside the row's 360 bytes (BAT-293).
	Project *RowProject `json:"project,omitempty" doc:"With with=project, on an arc's row only: what ticket.get reads of it"`
	// Child is outside them too, on a row that is not cut (BAT-293).
	Child *RowChild `json:"child,omitempty" doc:"With with=child: what ticket.get reads of it that a row leaves out"`
}

// RowChild is what each list row carries under with=child (BAT-293), so
// that a project's page asks for no ticket by itself: each part as
// ticket.get answers the caller.
type RowChild struct {
	CreatedAt int64 `json:"created_at" doc:"When it was filed, in UTC milliseconds"`
	// Tickets is a pointer, so that an effort with none says 0.
	Tickets             *int                `json:"tickets,omitempty" doc:"On an arc's row only: how many tickets are directly under it, the sum of its rollup's states"`
	AssigneeResponsible map[string][]string `json:"assignee_responsible,omitempty" doc:"As ticket.get's assignee_responsible: by agent assignee, the responsible humans its live connections to this workspace name" example:"{\"impl-1\":[\"lead\"]}"`
	Fields              map[string]any      `json:"fields,omitempty" doc:"In a closed state: those of its fields the state requires, each cut as ticket.get cuts it"`
}

// RowProject is what an arc's list row carries under with=project
// (BAT-293), so that the Projects page reads every project in one request:
// each part as ticket.get, item.list and snapshot.get answer the caller.
type RowProject struct {
	Title     string        `json:"title,omitempty" doc:"Its title whole, when the row's is cut"`
	Parent    string        `json:"parent,omitempty" doc:"Its parent's key, an arc or not; the row's arc is the nearest arc above it" example:"PA-20"`
	ChangedAt int64         `json:"changed_at,omitempty" doc:"When its last change was recorded, in UTC milliseconds: ticket.get's changed.at"`
	Rollup    *ArcRollup    `json:"rollup,omitempty" doc:"Its children in brief, as ticket.get's rollup"`
	SinceSeen *ArcSinceSeen `json:"since_seen,omitempty" doc:"As ticket.get's since_seen: for a person with a marker on it alone"`
	// ApprovalOwedBy is read in a state its approvers approve only.
	ApprovalOwedBy string   `json:"approval_owed_by,omitempty" doc:"In Plan review or Checking: the party its open approval waits on, a handle or arcs_approvers" example:"lead"`
	Plan           *RowPlan `json:"plan,omitempty" doc:"In Plan review: its plan counted"`
}

// RowPlan is a plan that waits for its approval, counted as the arc's page
// counts it, and its planner.
type RowPlan struct {
	Tickets       int    `json:"tickets" doc:"The tickets directly under the arc that are no arc"`
	Steps         int    `json:"steps" doc:"Its steps, open and done"`
	WithoutTicket int    `json:"without_ticket" doc:"Its open steps no ticket is made from"`
	By            string `json:"by,omitempty" doc:"Who holds the arc, or held it last, by handle" example:"plan-1"`
}

// The list row's short claim values (R200).
const (
	RowHolderMe         = "me"
	RowHolderOther      = "other"
	RowLeaseNotRenewing = "not_renewing"
)

// ticket.update

// TicketUpdateIn changes a ticket's title, type, priority, labels,
// assignees or fields. A token's write to a human-only field gets 403
// human_only; a value that empties a field the current state requires gets
// 422 required_fields_missing.
type TicketUpdateIn struct {
	Key  string `path:"key" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	Body TicketUpdateBody
}

// TicketUpdateBody names only what changes.
type TicketUpdateBody struct {
	IdempotencyKey  string         `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	ExpectedVersion *int64         `json:"expected_version,omitempty" minimum:"1" doc:"The ticket's version as last read; required (428 without it)" example:"1"`
	OverRedacted    bool           `json:"over_redacted,omitempty" doc:"Says its writer has seen that a text it replaces was redacted, and that the new text holds none of the redacted words (409 text_redacted without it)"`
	Title           string         `json:"title,omitempty" lint:"text" minLength:"1" maxLength:"200"`
	Type            string         `json:"type,omitempty" lint:"text" minLength:"1" maxLength:"40" doc:"One of the config's types; a change to or from the arc type is refused"`
	Priority        string         `json:"priority,omitempty" lint:"text" minLength:"1" maxLength:"40" doc:"Human-only after creation in the Basic workflow"`
	Labels          *[]string      `json:"labels,omitempty" lint:"text" maxItems:"20" uniqueItems:"true" minLength:"1" maxLength:"40" doc:"Replaces the labels; each declared in the config" example:"[\"checkout\"]"`
	Assignees       *[]string      `json:"assignees,omitempty" lint:"text" maxItems:"10" uniqueItems:"true" maxLength:"40" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" doc:"Replaces the assignees"`
	Signals         *Signals       `json:"signals,omitempty" doc:"Replaces the signals, inside the version; signals need no claim"`
	Fields          map[string]any `json:"fields,omitempty" lint:"json" maxProperties:"50" doc:"Sets each field named; null clears one. An arc's no_gos is set here. from_item moves the ticket onto another open step of its arc, the nearest above it, by the step's id, or null clears it (onto a step of an arc done or dropped, 422 ticket_closed): after rewriting a plan, move its tickets onto the new steps here. Sent alone, from_item needs no claim on the ticket from whoever may edit the arc's steps (a person, an agent the arc's lease lets write it, or, onto a step, an agent item.update lets change that step: its owner or a holder of its role; clearing it with null names no step, so it takes the arc's lease), so a held ticket moves too, its holder told by the event; any other field keeps the ticket's lease. An arc's pictures, what the result will look like: at most 12 of {image: attachment:at_… of an image attached to the arc, caption of at most 60 characters, callouts: at most 9 of {x, y in whole percent 0 to 100 from the top left, label of at most 60 characters}}, set by a person at the arcs permission's edit or an agent with write on the arc. When an arc changes what people see, attach a mock-up of the result here, with callouts where they help"`
}

// TicketUpdateOut acknowledges the change.
type TicketUpdateOut struct {
	Ticket TicketRef `json:"ticket"`
	// Warnings never refuse a person's change (R408).
	Warnings []problem.Violation `json:"warnings,omitempty" doc:"What was kept but is worth a look: outside_tracker on title, when the title names an issue in another tracker (an address with /issues/N, Jira's /browse/KEY-N or Linear's /issue/); where agent checks say refuse, an agent's is refused 422 outside_tracker"`
	EventSeq int64               `json:"event_seq"`
}

// ticket.transition

// TicketTransitionIn moves a ticket along a workflow edge. Every broken rule
// is reported at once; the top-level code is the first in the order
// transition_not_allowed, required_fields_missing, summary_edit_required,
// handoff_required, blocked (plan section 5; slice 2a plan, section 4).
// Human-only edges need a web session.
type TicketTransitionIn struct {
	Key  string `path:"key" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	Body TicketTransitionBody
}

// TicketTransitionBody names the target and anything the move needs.
type TicketTransitionBody struct {
	IdempotencyKey   string         `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	ExpectedVersion  *int64         `json:"expected_version" nullable:"false" minimum:"1" doc:"The ticket's version as last read; required (428 without it)" example:"2"`
	To               string         `json:"to" lint:"text" minLength:"1" maxLength:"40" doc:"The target state" example:"in-review"`
	Fields           map[string]any `json:"fields,omitempty" lint:"json" maxProperties:"50" doc:"Fields the target state requires, set in the same command: each of its required_fields, and every field of one of its required_one_of sets (Basic's done: merged_revision, or result_ref)"`
	Reason           string         `json:"reason,omitempty" lint:"text" maxLength:"200" doc:"Required on edges with requires_reason, such as reopen"`
	ConfirmOpenWaits bool           `json:"confirm_open_waits,omitempty" doc:"A recorded confirmation to move past open waits: a person's in a web session, a coordinator's while the workspace's pass_waits power is on, or an Admin agent's"`
	// ConfirmWIP is a confirmation, on the record, to move into a column at
	// its WIP limit: a person's on the web, or a coordinator's under
	// pass_wip (design 4.2).
	ConfirmWIP bool `json:"confirm_wip,omitempty" doc:"A recorded confirmation to move into a column at its WIP limit: a person's in a web session, a coordinator's while the workspace's pass_wip power is on, or an Admin agent's"`
	// ConfirmReview is a confirmation to move along an edge that requires
	// review_by_other with no READY review by someone else: a person's on
	// the web, or a coordinator's under pass_review. The move records it
	// and the card says self-reviewed (slice 3 plan, ruling 5).
	ConfirmReview bool `json:"confirm_review,omitempty" doc:"A recorded confirmation to move without a review by someone else: a person's in a web session, a coordinator's while the workspace's pass_review power is on, or an Admin agent's; the card then says self-reviewed"`
	// Summary is a summary edit made in the same command as the move, with
	// the summary's own expected_version: what requires_summary_edit and a
	// required summary field ask for (slice 2a plan, sections 2 and 4).
	Summary *SummaryEdit `json:"summary,omitempty" doc:"A summary edit in the same command, with the summary's own expected_version"`
	// Place is where an arc's plan approval puts it in the focus, written
	// in the same command (arcs plan, section 2).
	Place string `json:"place,omitempty" lint:"identifier" pattern:"^(now:\\d{1,2}|next|later)$" doc:"With an arc's plan approval: its place in the focus, written in the same command: now:<rank> with a rank from 1 to 20, next or later" example:"now:1"`
	// Asks are what the approver still wants of the ticket (BAT-187): each
	// is an open item from the approval on.
	Asks []TicketAsk `json:"asks,omitempty" maxItems:"5" doc:"With an approval that leaves the ticket approved, to be closed later (Basic's awaiting-approval to approved): what is still to do on it, at most 5. Each becomes an open item in the same command, unless the ticket has the same one open, owned by ticket.get's to_do_owner, and the ticket moves to done only once it is done or dropped; on any other move they are refused"`
	// Proposal approves an agent's proposal of a move along a human-only
	// edge (BAT-42): a person sends the move as proposed.
	Proposal string `json:"proposal,omitempty" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-P[1-9][0-9]{0,17}$" doc:"Approves this proposal: the body must be the one proposed (422 proposal_mismatch)" example:"PA-P7"`
}

// TicketAsk is one thing its approver still wants of a ticket: words of
// their own on it, or an entry of theirs there.
type TicketAsk struct {
	Text  string `json:"text,omitempty" lint:"text" maxLength:"2000" doc:"What is still to do; past 200 characters the item's text is their start and its detail the whole. Give either text or entry" example:"Hide the code in the plain-text email too"`
	Entry string `json:"entry,omitempty" lint:"identifier" pattern:"^e_[0-9A-HJKMNP-TV-Z]{26}$" doc:"An entry you wrote on this ticket that says it, neither taken back nor replaced, instead of text: the item takes its words, your own before any they quote" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
}

// ProposalKey and ProposalBody make ticket.transition proposable
// (registry.ProposalInput): an agent refused a move along a human-only
// edge proposes it, for a person to approve (BAT-42, R244).
func (in *TicketTransitionIn) ProposalKey() string { return in.Body.Proposal }

func (in *TicketTransitionIn) ProposalBody() any {
	b := in.Body
	b.Proposal, b.IdempotencyKey = "", ""
	// A proposal carries no confirm (R246): the person approving gives
	// any confirm the move needs, as a normal move does. Nor does it carry
	// asks (BAT-187): they are the approver's own.
	b.ConfirmOpenWaits, b.ConfirmWIP, b.Asks = false, false, nil
	// Nor whether its summary edit is saved over a redaction, which the
	// approver says too.
	if b.Summary != nil && b.Summary.OverRedacted {
		s := *b.Summary
		s.OverRedacted = false
		b.Summary = &s
	}
	return b
}

// TicketTransitionOut acknowledges the move.
type TicketTransitionOut struct {
	Ticket TicketRef `json:"ticket"`
	// Summary is the summary's version after an edit the move carried.
	Summary *SummaryRef `json:"summary,omitempty" doc:"The summary's version, when the move edited it"`
	// PendingGuards lists the guards that passed only because the slice
	// that enforces them has not arrived (plan section 5); the event
	// records them too.
	PendingGuards []string `json:"pending_guards,omitempty" doc:"Guards passed as pending; the event records them"`
	// Waits lists the waits the move opened, satisfied, cancelled or
	// reopened, Items the open items it dropped or restored (slice 2c plan,
	// section 2) or its asks added, and Questions the open questions it closed with the
	// ticket or a reopen opened again. OpenWaits counts the ticket's open
	// waits after a reopen that passes 20.
	Waits     *Effects `json:"waits,omitempty" doc:"The waits it opened, closed or reopened"`
	Items     *Effects `json:"items,omitempty" doc:"The open items it dropped or restored, or its asks added"`
	Questions *Effects `json:"questions,omitempty" doc:"The open questions it closed with the ticket, or a reopen opened again"`
	OpenWaits int      `json:"open_waits,omitempty" doc:"After a reopen that passes 20: the ticket's open waits"`
	// Warnings never refuse: the move and its summary edit are kept, as
	// summary.update keeps an edit (R390). They are sent outside the
	// acknowledgement's budget, which pending_guards is fitted to.
	Warnings []problem.Violation `json:"warnings,omitempty" doc:"What was kept but is worth a look: unknown_mention, under each summary field the move's summary edit changes (as summary.goal) whose @handles name no member of the workspace, which stay text; result_picture_missing, to an agent whose move takes a ticket into review when a look was chosen on it (an answered decision whose options show pictures attached to the ticket) and every image it holds is one that decision or an earlier one cites: attach a picture of the result; on an arc's move into plan review (a state the arcs' approvers approve into an active one): plan_long, past 8 live steps; steps_alike, when 3 or more open steps' Done whens start with the same 4 or more words, quoting them; steps_without_tickets, naming the open steps no ticket is made from by place, five and a count, with how to make one (baton step ticket, or ticket.create with the arc as parent and fields.from_item the step); focus_full, on an arc's reopen when the focus names its most arcs (50): the arc is not placed, and the focus's history says so; wait_loop, on waits, when a reopen or an unmerge has tickets wait on each other for ever through a project, which is finished only when the tickets in it are: each of the loop's steps, the one wait whose end breaks it and the wait.withdraw or wait.cancel by which the caller ends it, or who can when the caller may not, for up to 3 loops, then the waits that close the others, 5 and a count"`
	EventSeq int64               `json:"event_seq"`
	// RelatedOpen lists, on a move into review, done or closed, the open
	// tickets the work may also resolve (find-step plan, section 6).
	RelatedOpen *RelatedOpen `json:"related_open,omitempty" doc:"On a move into review, done or closed: open tickets this work may also resolve, at most 3 and a count; link one fixed-by or relates-to, or dismiss it with similar.dismiss"`
	// ApprovedByReview names the review that approved the ticket in this
	// command, after a move into an approving state (BAT-249).
	ApprovedByReview *ReviewApproval `json:"approved_by_review,omitempty" doc:"Where Approve by review is on, on a move into an approving state that a READY review already written then approved, as the system, in the same command: that review and its author; ticket.version is then the approved ticket's"`
}

// ReviewApproval is the review an approval by review passed on, and its
// author.
type ReviewApproval struct {
	Review   string           `json:"review" doc:"The READY review it passed on" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Reviewer ApprovalReviewer `json:"reviewer" doc:"The review's author"`
}

// board.get

// BoardGetIn reads a workspace's board.
type BoardGetIn struct {
	WS string `path:"ws" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
}

// BoardGetOut is the board: the workflow's states in config order, each
// with its cards. Done and closed tickets leave it 7 days after entering
// their state.
type BoardGetOut struct {
	Workspace     string        `json:"workspace" example:"PA"`
	ConfigVersion int64         `json:"config_version" doc:"The config the columns come from"`
	Columns       []BoardColumn `json:"columns"`
	AsOfSeq       int64         `json:"as_of_seq" doc:"Follow the feed from here for live updates"`
	// Agents is the Agents strip: the agents holding claims here, at most
	// AgentRows, then AgentsCount counts them all.
	Agents      []BoardAgent `json:"agents,omitempty" doc:"The agents holding claims, at most 20"`
	AgentsCount int          `json:"agents_count,omitempty" doc:"How many agents hold claims, when more than are listed"`
	// ClaimsHeld counts the workspace's live claims as its claim limit
	// counts them, agents' only: the Limits and timings tab's "held now".
	ClaimsHeld int `json:"claims_held,omitempty" doc:"The workspace's live agents' claims, as its claim limit counts them (a person's claim is never counted); absent when none"`
	// Arcs names each arc the cards name once (R465): a card's effort
	// line reads its title and steps.
	Arcs []ArcBrief `json:"arcs,omitempty" doc:"Each project or effort the cards name by arc, and each effort's parent, once: its title and steps"`
}

// BoardColumn is one state.
type BoardColumn struct {
	State    string `json:"state" example:"in-progress"`
	Category string `json:"category" enum:"backlog,ready,active,review,done,closed"`
	Count    int    `json:"count" doc:"Cards in the column"`
	// WIP is the column's work-in-progress limit, counting tickets moving
	// in (design 4.2): shown ("3/6"), and from slice 2a a move into a full
	// column is refused (409 wip_limit_reached; ruling R34).
	WIP int `json:"wip,omitempty" doc:"The column's WIP limit, counting tickets moving in"`
	// ForYou counts the column's cards the viewer owes: "6 for you"
	// (slice 2c plan, ruling 18).
	ForYou int `json:"for_you,omitempty" doc:"How many of its cards the viewer owes"`
	// Paused counts its cards under a paused arc, which its count leaves
	// out (arcs plan, section 2; BAT-D22).
	Paused int    `json:"paused,omitempty" doc:"Cards under a paused arc, outside the column's count"`
	Cards  []Card `json:"cards"`
}

// Card is one ticket on the board.
type Card struct {
	Key       string   `json:"key" example:"PA-7"`
	Title     string   `json:"title" example:"Checkout flow: wrong total when a discount code and a gift card are combined"`
	Type      string   `json:"type" example:"bug"`
	Priority  string   `json:"priority" example:"high"`
	Labels    []string `json:"labels,omitempty" example:"[\"checkout\"]"`
	Assignees []string `json:"assignees,omitempty" example:"[\"impl-1\"]"`
	Version   int64    `json:"version"`
	Changed   Changed  `json:"changed" doc:"\"changed 4 min ago by impl-1 on box-b\""`
	// SummaryBehind marks a ticket whose summary has not reflected a
	// change for 30 minutes (design 7.1; slice 2a plan, ruling 4).
	SummaryBehind bool `json:"summary_behind,omitempty" doc:"The summary is behind"`
	// Behind is R106's flag as the card shows it, "Not moved", by its
	// newest reason; FieldsMissing marks a ticket whose state requires a
	// field that is empty, as a remap leaves it (R174, CM2D-G4).
	Behind        string `json:"behind,omitempty" doc:"Not moved: the newest reason's code, as the view's flags.behind lists them" example:"handoff_unmoved"`
	BehindBy      string `json:"behind_by,omitempty" doc:"Who made the newest such change, by handle, as the view's flags.behind.by" example:"plan-1"`
	FieldsMissing bool   `json:"fields_missing,omitempty" doc:"Fields its state requires are empty; the view's flags name them"`
	// ToDo is what is left on an approved ticket (BAT-187).
	ToDo int `json:"to_do,omitempty" doc:"On a ticket that was approved and is not closed: its open items, what is still to do before it is closed"`
	// Wait is its first open wait in words, and OwedByMe the action the
	// viewer owes on it, which the card shows as For you in the wait's
	// place (slice 2c plan, ruling 18).
	Wait     *CardWait `json:"wait,omitempty" doc:"Its first open wait, in words"`
	OwedByMe string    `json:"owed_by_me,omitempty" enum:"decide,ratify,approve,answer,unblock,lean" doc:"The action the viewer owes on it; lean when they are asked only to weigh in on it (its approval, or a decision it waits on): a leaning, not the action"`
	// LeanOn names what a lean is on, so the For you chip opens it: the
	// decision's card, or the ticket for its approval.
	LeanOn string `json:"lean_on,omitempty" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-D[1-9][0-9]{0,17}$" doc:"With owed_by_me lean: the decision the viewer is asked to weigh in on, whose card For you opens; absent when it is the ticket's approval, and For you opens the ticket. Cut whole from a card over its size, which says truncated" example:"PA-D3"`
	// Arc is the card's nearest arc, and Paused marks it under a paused
	// arc (arcs plan, section 2; BAT-D22).
	Arc    string `json:"arc,omitempty" doc:"Its nearest arc's key" example:"PA-20"`
	Paused bool   `json:"paused,omitempty" doc:"Under a paused arc"`
	// Holder is its live claim's holder line with the lease ring
	// (board-3.html); ClaimFlags are ruling 21's flags, each a badge of
	// its own beside "Not moved"; IdleSince and StaleSince date the idle
	// and stale badges; SelfReviewed marks a confirm past review_by_other
	// (ruling 5). Typed to the contract's measured shape (R200, CM3-G9).
	Holder       *CardHolder  `json:"holder,omitempty" doc:"Who holds it, and its lease"`
	ClaimFlags   []string     `json:"claim_flags,omitempty" doc:"stale, unheld, quiet, stranded, idle or parked; quiet: its claim ran out or ended with its session, and it waits for a sign of its agent (quiet); handed_off beside unheld: handed off and waiting to be picked up, until someone takes it; after a day it is Not moved · handed off too" example:"[\"stale\"]"`
	IdleSince    int64        `json:"idle_since,omitempty" doc:"When its holder went idle"`
	StaleSince   int64        `json:"stale_since,omitempty" doc:"When it went stale"`
	Quiet        *QuietTicket `json:"quiet,omitempty" doc:"With the quiet flag: since when, and what happens next"`
	SelfReviewed bool         `json:"self_reviewed,omitempty" doc:"Confirmed past review_by_other by a person"`
	// DuplicateOf is a merged ticket's: the ticket it went into.
	DuplicateOf string `json:"duplicate_of,omitempty" doc:"For a ticket in the duplicate state: the ticket it was merged into" example:"PA-42"`
	Truncated   bool   `json:"truncated,omitempty" doc:"Something was cut or left out to fit; ticket.get returns the ticket whole"`
	TitleWhole  bool   `json:"title_whole,omitempty" doc:"With truncated: the title is whole, and what was cut is something else"`
}

// QuietTicket says, of a ticket nobody has held since its claim ran out or
// ended with its session (the quiet claim flag; BAT-D121), who was on it,
// since when, and what happens when the workspace's quiet hours end.
type QuietTicket struct {
	Since        int64  `json:"since" doc:"Since when there is no sign of whoever held it last: the latest of the claim's end, its holder's own entry or item on the ticket, the close of its last wait and its entry into its state"`
	Until        int64  `json:"until" doc:"When its hours end: the workspace's timings.quiet_hours after since, and no sooner than an hour, or those hours when they are fewer, after the server came back from a stop or its computer from a sleep; past, on a project's own claims alone, while it stays and asks has a Check row to look at it, acknowledged or not"`
	BackTo       string `json:"back_to,omitempty" doc:"The ready state it goes back to then; none for a ticket that stays, its claim ended with its session or its workflow with no way back" example:"ready"`
	Actor        string `json:"actor" doc:"The handle of whoever held it last" example:"impl-1"`
	SessionEnded bool   `json:"session_ended,omitempty" doc:"Its claim ended with its session; else it ran out"`
	Asks         string `json:"asks,omitempty" doc:"With no back_to: the person who is asked in Check to look at it then, who answers for its agent; none when nobody is, as for a person's own ticket" example:"lead"`
}

// CardHolder is a card's holder line: "impl-1 · box-b", and the lease
// ring, which needs the lease's length beside its end, "not renewing" once
// the holder has missed two renewals, and when the hold began, so that a
// page saying how long each card is held asks for no card's snapshot.
type CardHolder struct {
	Actor       string `json:"actor" example:"impl-1"`
	HostLabel   string `json:"host_label,omitempty" doc:"The holder's connection's host label; empty for a person" example:"box-b"`
	Responsible string `json:"responsible,omitempty" doc:"The holder's connection's responsible human, as it is now; empty for a person. Cut first, whole, from a card over its budget" example:"lead"`
	Human       bool   `json:"human,omitempty" doc:"A person's claim, taken on the web"`
	TakenAt     int64  `json:"taken_at,omitempty" doc:"When the hold began: the start of its live claim, which a renewal does not move, as snapshot.get's claim.active.taken_at has it. Always there but on a card that would pass its budget with it, which leaves it out first, whole, and is not marked truncated for that: snapshot.get has it"`
	ExpiresAt   int64  `json:"expires_at"`
	LeaseS      int64  `json:"lease_s" doc:"The lease's length in seconds"`
	NotRenewing bool   `json:"not_renewing,omitempty" doc:"Its holder has missed two renewals"`
}

// BoardAgent is one chip of the board's Agents strip (R102): an agent
// holding claims in the workspace, how many with its limit, and when it
// was last seen, within AgentRowBudget. Counts above 999 read "999+"
// (R200, CM3-G2).
type BoardAgent struct {
	Actor      string `json:"actor" example:"impl-1"`
	HostLabel  string `json:"host_label,omitempty" example:"box-b"`
	Claims     string `json:"claims" doc:"How many claims it holds; 999+ above 999" example:"2"`
	Limit      string `json:"limit,omitempty" doc:"Its claim limit, absent when it has none; 999+ above 999" example:"2"`
	LastSeenAt int64  `json:"last_seen_at,omitempty"`
	Truncated  bool   `json:"truncated,omitempty"`
}

// AgentRowBudget is a BoardAgent's budget in bytes, and AgentRows how
// many the board lists before a count (plan section 5).
const (
	AgentRowBudget = 160
	AgentRows      = 20
)

// CountText is a count as the Agents strip says it: "999+" above 999.
func CountText(n int) string {
	if n > 999 {
		return "999+"
	}
	return strconv.Itoa(n)
}
