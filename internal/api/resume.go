package api

import (
	"baton/internal/problem"
	"baton/internal/workflow"
)

// Slice 2d's agent resume (slice 2d plan, sections 2 and 5): the hand-off
// snapshot, the one-command hand-off, settling items, and the session-start
// digest.

// snapshot.get

// SnapshotGetIn reads a ticket's hand-off snapshot within budget bytes.
type SnapshotGetIn struct {
	Key    string `path:"key" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	Budget int    `query:"budget" minimum:"14336" maximum:"65536" default:"16384" doc:"At most this many bytes, from the never-cut set's 14,336 to 65,536"`
	// SinceSeq names what changed since an earlier snapshot (slice 3
	// plan, section 2; F6).
	SinceSeq int64 `query:"since_seq" minimum:"0" doc:"Names what changed since this sequence number: summary, items, waits and decisions, at most 300 bytes"`
}

// Snapshot is F4's flat hand-off snapshot: everything another session needs
// to resume the ticket, within the budget. The never-cut set is never cut;
// the rest is cut in C2's order (evidence, links and next transitions,
// items, questions, findings), each counted under omitted. The caller's
// open items come first in items. ticket.get?view=current serves the same
// builder in 2a's nested shape.
type Snapshot struct {
	AsOfSeq   int64             `json:"as_of_seq" doc:"The workspace's sequence number the read saw"`
	UsedBytes int               `json:"used_bytes" doc:"The response's size in bytes"`
	Budget    int               `json:"budget" doc:"The budget the snapshot was cut to"`
	Ticket    SnapshotTicket    `json:"ticket"`
	Summary   SummaryView       `json:"summary"`
	Claim     SnapshotClaim     `json:"claim"`
	Handoff   *HandoffBrief     `json:"last_handoff,omitempty" doc:"The newest current hand-off, through its own fields only"`
	Waits     *CurrentWaits     `json:"waits,omitempty" doc:"Open waits: at most 4, then a count"`
	Decisions *CurrentDecisions `json:"decisions,omitempty" doc:"Open requests blocking the ticket, then those in force"`
	Items     *CurrentItems     `json:"items,omitempty" doc:"Open items, the caller's first: at most 5, then a count"`
	Questions []EntryRow        `json:"questions" doc:"Open questions, oldest first"`
	Findings  []EntryRow        `json:"findings" doc:"Open findings, most severe first"`
	Evidence  []EntryRow        `json:"evidence" doc:"The current evidence of each key, newest first"`
	Links     *CurrentLinks     `json:"links,omitempty" doc:"The parent, children, what it blocks and its links"`
	// NextTransitions are the moves the caller may make: at most 4
	// targets in 400 bytes.
	NextTransitions []workflow.Target `json:"next_transitions" doc:"The moves the caller may make, what each needs and which guards are pending"`
	Flags           TicketFlags       `json:"flags"`
	Activity        ActivityCounts    `json:"activity"`
	Refs            []AttachmentInfo  `json:"refs,omitempty" doc:"The attachments the shown text and evidence cite"`
	// Arc is a child's arc block, and Rollup an arc's children in brief
	// (arcs plan, section 5): each on the cut side, cut whole.
	Arc     *SnapshotArc     `json:"arc,omitempty" doc:"The nearest arc in brief; cut whole, then the arc's own snapshot has it"`
	Rollup  *ArcRollup       `json:"rollup,omitempty" doc:"An arc's children in brief"`
	Changed *SnapshotChanged `json:"changed,omitempty" doc:"With since_seq: what changed on the ticket after it, at most 300 bytes; cut last, counted under omitted as changed"`
	Omitted map[string]int   `json:"omitted,omitempty" doc:"What the budget cut, counted by part; at the floor, waits.condition and handoff.work count the wait conditions and the work pointer cut to their Latin size"`
}

// SnapshotChanged is what changed on a ticket after snapshot.get's
// since_seq, up to the snapshot's as_of_seq (F6; CM3-G5): whether its
// summary did, then the items, waits and decisions that did, newest change
// first, five ids in all, then a count of the rest. Empty, nothing did.
type SnapshotChanged struct {
	Summary   bool     `json:"summary,omitempty" doc:"The summary changed"`
	Items     []string `json:"items,omitempty" doc:"The items that changed" example:"[\"i_01JA6Z3E4M7Q8R2S5T6V7W8X9Y\"]"`
	Waits     []string `json:"waits,omitempty" doc:"The waits that changed" example:"[\"w_01JA6Z3E4M7Q8R2S5T6V7W8X9Y\"]"`
	Decisions []string `json:"decisions,omitempty" doc:"The decisions that changed" example:"[\"PA-D7\"]"`
	Count     int      `json:"count,omitempty" doc:"Items, waits and decisions that changed past the five listed"`
}

// SnapshotTicket is the ticket as the snapshot shows it: ticket.get's
// ticket without who created it and when, which a resuming session does
// not need and ticket.get returns.
type SnapshotTicket struct {
	Key            string         `json:"key" example:"PA-7"`
	Title          string         `json:"title" example:"Checkout flow: wrong total when a discount code and a gift card are combined"`
	Type           string         `json:"type" example:"bug"`
	State          string         `json:"state" example:"in-progress"`
	Category       string         `json:"category" enum:"backlog,ready,active,review,done,closed"`
	Priority       string         `json:"priority" example:"high"`
	Labels         []string       `json:"labels" example:"[\"checkout\"]"`
	Assignees      []string       `json:"assignees" example:"[\"impl-1\"]"`
	Fields         map[string]any `json:"fields"`
	Version        int64          `json:"version"`
	StateEnteredAt int64          `json:"state_entered_at"`
	Changed        Changed        `json:"changed" doc:"The last change: when, its event and its actor"`
	Parent         string         `json:"parent,omitempty" doc:"The parent ticket" example:"PA-3"`
	Truncated      bool           `json:"truncated,omitempty" doc:"Some text was cut; ticket.get?full=true returns it whole"`
}

// SnapshotClaim is the snapshot's claims block (appendix C1's claims row,
// slice 3 plan, section 5): the live claim and the last ended one, the 3
// newest progress notes across both, the newest work pointer a renewal
// reported, the checkpoint's age and whether a hand-off was written under
// the live claim. It is never cut; at the floor its free text (the notes,
// the work pointer and the end reason) is cut to its Latin size.
type SnapshotClaim struct {
	Active            *ClaimBrief     `json:"active" doc:"The live claim, or null"`
	Last              *ClaimBrief     `json:"last" doc:"The last ended claim, or null"`
	Quiet             *QuietTicket    `json:"quiet,omitempty" doc:"While the ticket is quiet: nobody has held it since its last claim ran out or ended with its session, and what happens next; on a project's, once those hours are over too, while a person has a Check row to look at it, acknowledged or not"`
	Progress          []ClaimProgress `json:"progress,omitempty" doc:"The 3 newest progress notes across both claims, newest first"`
	ProgressCount     int             `json:"progress_count,omitempty" doc:"How many progress notes the live and the last claim reported in all"`
	ClaimsCount       int             `json:"claims_count,omitempty" doc:"How many claims the ticket has had, the live one among them"`
	Work              *WorkPointer    `json:"work,omitempty" doc:"The newest work pointer a renewal reported, at most 200 bytes"`
	CheckpointAgeS    *int64          `json:"checkpoint_age_s,omitempty" doc:"Seconds since the newest hand-off under the live claim, or since it was taken"`
	HandoffSinceClaim bool            `json:"handoff_since_claim,omitempty" doc:"A hand-off was written under the live claim"`
}

// ClaimBrief is one claim in the snapshot: who holds or held it, in which
// session, connection and role, its state, its times and version; the live
// claim's own flags; the ended claim's ender and its reason.
type ClaimBrief struct {
	ID        string `json:"id" example:"c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Actor     string `json:"actor" doc:"The holder's handle" example:"impl-1"`
	HostLabel string `json:"host_label,omitempty" doc:"The holder's connection's host label; empty for a person" example:"box-b"`
	// Responsible is the live claim's alone: the claim line names it.
	Responsible string   `json:"responsible,omitempty" doc:"The live claim's connection's responsible human, as it is now; empty for a person and for the last claim. Cut first, whole, from a block over its reserve" example:"lead"`
	Session     string   `json:"session" doc:"The holder's session"`
	Role        string   `json:"role" doc:"The role the holder acts in" example:"implementer"`
	Human       bool     `json:"human,omitempty" doc:"A person's claim, taken on the web"`
	State       string   `json:"state" enum:"active,released,expired,revoked,taken_over,broken"`
	TakenAt     int64    `json:"taken_at"`
	ProgressAt  int64    `json:"progress_at,omitempty" doc:"The newest renewal with progress"`
	ExpiresAt   int64    `json:"expires_at,omitempty" doc:"When the live claim's lease runs out"`
	LeaseS      int64    `json:"lease_s,omitempty" doc:"The live claim's own lease in seconds, its ttl_s: what the ring and not renewing are judged by"`
	EndedAt     int64    `json:"ended_at,omitempty"`
	Version     int64    `json:"version"`
	Flags       []string `json:"flags,omitempty" doc:"The live claim's flags: idle, checkpoint_behind, forced or resumed" example:"[\"checkpoint_behind\"]"`
	EndedBy     string   `json:"ended_by,omitempty" doc:"The handle that ended it, or system"`
	EndReason   string   `json:"end_reason,omitempty" doc:"A hand-off's id, or the reason cut to 120 characters"`
	Truncated   bool     `json:"truncated,omitempty" doc:"Some text was cut; the claim's events hold it whole"`
}

// ClaimProgress is one progress note a renewal reported.
type ClaimProgress struct {
	At         int64        `json:"at"`
	Claim      string       `json:"claim" doc:"The claim it was reported under"`
	Note       string       `json:"note" doc:"At most 200 characters"`
	QuietUntil int64        `json:"quiet_until,omitempty" doc:"No progress was due before this time, as the renewal said"`
	Truncated  bool         `json:"truncated,omitempty"`
	Work       *WorkPointer `json:"work,omitempty" doc:"Where the work was when the renewal reported the note, if it said"`
}

// Slice 3's claim flags (ruling 21), each a flag of its own on the flags
// line beside R106's "Not moved", never a behind reason.
const (
	FlagStale    = "stale"
	FlagUnheld   = "unheld"
	FlagStranded = "stranded"
	FlagIdle     = "idle"
	FlagParked   = "parked"
	// FlagHandedOff is an unheld ticket's: handed off, released, and
	// waiting to be picked up until someone takes it; after a day it is
	// Not moved · handed off too (R384, R389).
	FlagHandedOff = "handed_off"
	// FlagQuiet is an active ticket's whose claim ran out, or ended with
	// its session, while it waits for a sign of its agent (BAT-D121).
	FlagQuiet = "quiet"
)

// Behind is R106's flag, shown as "Not moved": the ticket was worked on,
// its items settled, a hand-off written or its approval given, and it was
// not moved since.
type Behind struct {
	Reasons []string `json:"reasons" doc:"working_unmoved, items_settled_unmoved, handoff_unmoved, claimed_unmoved (held by an agent in a backlog or ready state; Not moved · claimed, unmoved), items_untouched (items nobody touched under the live claim; Not moved · items untouched), working_unheld (worked on by an agent that has not claimed it), done_unmoved (an agent said it is done) or approved_unmoved (approved over an hour ago and not closed, though an agent may close it)" example:"[\"handoff_unmoved\"]"`
	Since   int64    `json:"since_seq" doc:"The sequence number of the newest such change"`
	By      string   `json:"by,omitempty" doc:"Who made the newest such change, by handle: the agent the notice names (R386); for approved_unmoved, the agent that is to close the ticket" example:"plan-1"`
}

// R106's reasons built in 2d (R170's words): worked on in a backlog or
// ready state (an agent's entry other than a question, answer or
// decision, or its summary edit; R183), every item settled, or handed off
// more than a day ago in an active state with nobody claiming it since
// (R384); each since the ticket entered its state.
const (
	BehindWorking      = "working_unmoved"
	BehindItemsSettled = "items_settled_unmoved"
	BehindHandoff      = "handoff_unmoved"
	// Slice 3's two (ruling 21): claimed and not moved (R106), and items
	// nobody touched under the live claim (F5).
	BehindClaimed        = "claimed_unmoved"
	BehindItemsUntouched = "items_untouched"
	// BAT-D50 B's two: an agent worked on a ticket it holds no claim on,
	// in a backlog or ready state; an agent's note or hand-off says the
	// work is done and the ticket is still in a backlog, ready or active
	// state.
	BehindUnheld = "working_unheld"
	BehindDone   = "done_unmoved"
	// BehindApproved: approved more than an hour ago and not closed
	// (BAT-269), though an agent may close it.
	BehindApproved = "approved_unmoved"
	// WarnClaimMoves is claim.take's warning that claim_moves could not
	// move the ticket into work, and why.
	WarnClaimMoves = "claim_moves"
)

// handoff.write

// HandoffWriteIn stops work in one command: a hand-off, optionally items
// settled, a summary edit and a move, applied in that order.
type HandoffWriteIn struct {
	Key  string `path:"key" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	Body HandoffWriteBody
}

// HandoffWriteBody is the hand-off (C1's fields and an optional markdown
// body), the items it settles, and the summary edit and move it carries,
// each with its own expected_version. It supersedes the current hand-off.
type HandoffWriteBody struct {
	IdempotencyKey string       `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	StoppedAt      string       `json:"stopped_at" lint:"text" minLength:"1" maxLength:"400" doc:"Where the work stopped; at most 400 characters" example:"F3 fixed at 9c41e7a; CI green."`
	Next           []string     `json:"next,omitempty" lint:"text" maxItems:"4" minLength:"1" maxLength:"150" doc:"At most 4 next steps, each at most 150 characters" example:"[\"Reviewer re-checks F3\"]"`
	Work           *WorkPointer `json:"work,omitempty" doc:"Where the work is: branch, head and paths; at most 300 bytes in all"`
	Body           string       `json:"body,omitempty" lint:"text" format:"markdown" doc:"The hand-off's text, as markdown: at most 16,384 bytes of UTF-8 (413 too_large)"`
	// Settle settles the writer's items first, as item.settle does.
	Settle []ItemSettleEntry `json:"settle,omitempty" maxItems:"50" doc:"Items settled first, as item.settle settles them"`
	// Summary is a summary edit with the summary's own expected_version.
	Summary *SummaryEdit `json:"summary,omitempty" doc:"A summary edit, applied after the hand-off, with the summary's own expected_version"`
	// Transition is the move, last, with the ticket's expected_version.
	Transition *HandoffMove `json:"transition,omitempty" doc:"A move, applied last, with the ticket's own expected_version"`
	// Release and Park end the writer's claim after the move (slice 3
	// plan, section 2; A4, F8).
	Release bool `json:"release,omitempty" doc:"Release the writer's claim after the move"`
	Park    bool `json:"park,omitempty" doc:"Release and park the ticket on its open wait; it is ready again when its last wait closes"`
}

// HandoffMove is handoff.write's move: ticket.transition's body without its
// key, confirmations or summary, which the hand-off carries itself.
type HandoffMove struct {
	ExpectedVersion *int64         `json:"expected_version,omitempty" minimum:"1" doc:"The ticket's version as last read; required (428 without it)" example:"2"`
	To              string         `json:"to" lint:"text" minLength:"1" maxLength:"40" doc:"The target state" example:"in-review"`
	Fields          map[string]any `json:"fields,omitempty" lint:"json" maxProperties:"50" doc:"Fields the target state requires, set in the same command: each of its required_fields, and every field of one of its required_one_of sets (Basic's done: merged_revision, or result_ref)"`
	Reason          string         `json:"reason,omitempty" lint:"text" maxLength:"200" doc:"Required on edges with requires_reason, such as reopen"`
}

// HandoffWriteOut acknowledges the hand-off in at most 200 bytes, its
// warnings outside that, as every reply's.
type HandoffWriteOut struct {
	Ticket   TicketRef   `json:"ticket"`
	Handoff  string      `json:"handoff" doc:"The hand-off entry's id" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Settled  int         `json:"settled,omitempty" doc:"Items settled"`
	Summary  *SummaryRef `json:"summary,omitempty" doc:"The summary's version, when the hand-off edited it"`
	EventSeq int64       `json:"event_seq"`
	// Warnings never refuse: the hand-off, its summary edit, its move and
	// its settle list are kept, as ticket.create's, ticket.transition's and
	// item.settle's are. They are sent outside the acknowledgement's budget.
	Warnings []problem.Violation `json:"warnings,omitempty" doc:"What was kept but is worth a look: unknown_mention, on body or under each summary field the summary edit changes (as summary.notes), names the @handles that name no member of the workspace, which stay text; result_picture_missing, as ticket.transition's, when its transition takes the ticket into review with no picture of the look that was chosen; wait_loop, as ticket.transition's, when its transition reopens the ticket; item_has_tickets on settle[i].to, as item.settle's on items[i].to, names the tickets still made from a step the settle list drops or settles"`
	// RelatedOpen lists the open tickets the work may also resolve
	// (find-step plan, section 6).
	RelatedOpen *RelatedOpen `json:"related_open,omitempty" doc:"Open tickets this work may also resolve, at most 3 and a count; link one fixed-by or relates-to, or dismiss it with similar.dismiss"`
}

// item.settle

// ItemSettleIn settles up to 50 of a ticket's items in one command (F3).
type ItemSettleIn struct {
	Key  string `path:"key" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	Body ItemSettleBody
}

// ItemSettleBody lists the items and what becomes of each.
type ItemSettleBody struct {
	IdempotencyKey string            `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	Items          []ItemSettleEntry `json:"items" minItems:"1" maxItems:"50" doc:"At most 50 items, each settled once"`
}

// ItemSettleEntry settles one item: keep re-owns it to the settler's acting
// role; done and dropped close it; moved drops it here and adds it on the
// named ticket, naming this one as its source.
type ItemSettleEntry struct {
	ID       string        `json:"id" lint:"identifier" pattern:"^i_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The item's id" example:"i_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	To       string        `json:"to" lint:"identifier" enum:"keep,done,dropped,moved" doc:"keep, done, dropped or moved"`
	Reason   string        `json:"reason,omitempty" lint:"text" maxLength:"200" doc:"Why; required to drop or move; at most 200 characters"`
	Evidence []EvidenceRef `json:"evidence,omitempty" maxItems:"10" doc:"At most 10 web addresses or entries"`
	Ticket   string        `json:"ticket,omitempty" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket a moved item goes to, in the same workspace" example:"PA-9"`
}

// ItemSettleOut acknowledges the settling with counts, within 200 bytes
// (CM2D-G2), its warnings outside that, as every reply's. A moved item's
// new id is read from the ticket it moved to, whose item names it as
// source_item.
type ItemSettleOut struct {
	Ticket   TicketRef `json:"ticket"`
	Settled  int       `json:"settled" doc:"Items settled" example:"3"`
	Moved    int       `json:"moved" doc:"Of those, items moved to another ticket" example:"1"`
	EventSeq int64     `json:"event_seq"`
	// Warnings never refuse, as item.update's (R405).
	Warnings []problem.Violation `json:"warnings,omitempty" doc:"What was kept but is worth a look: item_has_tickets on items[i].to, one for each arc's step the command drops or moves (or settles done with them open) that tickets still name in fields.from_item, as item.update's on state: it names them, five and a count, and how to move each onto an open step"`
}

// digest.get

// DigestGetIn reads the caller's session-start digest. since overrides each
// named workspace's window.
type DigestGetIn struct {
	Since string `query:"since" maxLength:"390" pattern:"^[A-Z][A-Z0-9]{1,9}:[0-9]{1,18}(-[0-9a-f]{8})?(,[A-Z][A-Z0-9]{1,9}:[0-9]{1,18}(-[0-9a-f]{8})?){0,9}$" doc:"Each workspace's window start, as KEY:seq, comma-separated; a mark after the number, as next_after has, is taken and not checked" example:"PA:1088"`
}

// Digest is the session-start digest (C3), at most 6,144 bytes. The header
// and the flow paragraph come first and the client warning last, none cut. The parts run in
// R170's order: answers, claims, behind, owed, my open items, ready. Each
// list part shows up to 5 rows, then a count and the call that lists the
// rest; over budget it is cut from the end, each part keeping its first
// row, count and call. On the cut side, cut before them in this order:
// may_also_resolve's rows (up to 3, its count kept), the focus line and
// the docs line.
type Digest struct {
	Header DigestHeader `json:"header"`
	// Flow is how tickets move, an agent's, never cut (BAT-D50 B).
	Flow     string        `json:"flow,omitempty" doc:"An agent's: how tickets move, in one short paragraph built from each workspace's workflow and its claim_moves and release_moves_back: claim before you work, notes never move a ticket, move into review when done, hand off and release when you stop; a workspace whose paragraph differs from the first one's is named before its own. Never cut" example:"Claim a ticket before you work on it: claim.take moves it from Backlog through Ready into In progress."`
	Answers  DigestAnswers `json:"answers" doc:"Answers to my requests, decisions waiting on me, decisions superseded on my tickets"`
	PassedOn DigestPart    `json:"passed_on" doc:"Passed on while I was away: my items not picked up in time, each sent on to my person or my person told, and the items sent on to me; the newest first; the rest through inbox.list"`
	Claims   DigestPart    `json:"claims" doc:"The tickets I lost when my claim ran out or my session ended, until someone holds them or they move on: why is quiet (it is still in its state; claim.take takes it again) or returned (back in ready; claim.take with the row's move_to, and its ticket_version as expected_version, takes it on), all of them in needs.get's Check, or held (another took it since my window's start: nothing to take); the claims someone took or broke since then, newest first, each with who ended it and why; then the live claims my other sessions hold, each resumed with claim.takeover, resume true and the row's claim and claim_version; the rest through ticket.list claimed_by=me"`
	Behind   DigestPart    `json:"behind" doc:"My tickets marked Not moved; the rest through ticket.list behind=me"`
	Owed     DigestPart    `json:"owed" doc:"What I owe: first the open questions that wait on me, to me or to the role I act in, oldest first, each with who asked, when, its first words, its entry and entry.get, and answered as answer_with says; then waits, items, the proposals I may approve and the reviews that wait on me, each review saying what to do"`
	// AnswerWith says how a question under owed is answered, once for them
	// all (BAT-53).
	AnswerWith string `json:"answer_with,omitempty" doc:"How I answer a question under owed or for_people, when there is one: the operation, its type, its target, the row's entry, and as_read, the entry whose words the row has; key is the row's ticket" example:"entry.append type=answer fields.target=<entry> fields.as_read=<correction, else entry>"`
	// ForPeople is the questions to any person that a coordinator may
	// answer for people, apart from what it owes (BAT-53).
	ForPeople   *DigestPart `json:"for_people,omitempty" doc:"The open questions to any_human that I may answer for people, as a coordinator or holding Admin, oldest first, each as a question under owed; not mine to owe, so owed neither lists nor counts them, and absent when there is none. Its rows and owed's questions are at most 5 together, mine first; the rest through needs.get section=answer"`
	MyOpenItems DigestPart  `json:"my_open_items" doc:"My open items; the rest, a ticket's in one row, through owed.list section=unblock"`
	ReadyForMe  DigestPart  `json:"ready_for_me" doc:"Tickets ready for me, each with why and what blocks it, and the reviews that wait on me, each saying what to do; the rest through ticket.list ready_for=me"`
	Warning     string      `json:"warning,omitempty" doc:"A warning for the client, such as an upgrade"`
	// Focus is the focus in one line, on the cut side (arcs plan, section
	// 2): arcs by key, a count past five.
	Focus string `json:"focus,omitempty" doc:"The focus in one line, at most 200 bytes" example:"Release 1.4: PA-20, PA-10 now; PA-30 paused"`
	// Docs is the sections Baton and people ask me to update, in one line
	// on the cut side (design-docs plan, section 5).
	Docs string `json:"docs,omitempty" doc:"The document sections I am asked to update, in one line of at most 80 bytes" example:"docs: Baton asks you to update 2 sections in PA (doc.stale)"`
	// Coordinators is the day's acts coordinators did for people, by
	// workspace, in one line on the cut side (design section 3).
	Coordinators string `json:"coordinators,omitempty" doc:"How many acts coordinators did for people today, since midnight UTC, in each of my workspaces where they did any, in one line of at most 200 bytes" example:"coordinators acted for people today: PA 3, PB 1"`
	// Mentions is what in FYI mentions me, unread: document comments
	// unanswered (R365), entries and summaries' fields (R376), steps'
	// details (R390). An agent clears them with fyi.read (R366), a person
	// with read_marker.set's fyi marker on the web.
	Mentions DigestPart `json:"mentions" doc:"What mentions me that I have not read, the newest first: document comments I have not answered, each with its section and doc.read; entries, each with entry.get; summaries' fields, each with the field and summary.get; steps' details, each with the step and item.get; the rest, with their links, through needs.get section=fyi; an agent marks them read with fyi.read, a person with read_marker.set on the web"`
	// MayAlsoResolve is the related open tickets my replies listed that I
	// have not answered (find-step plan, section 6; R447), on the cut side:
	// cut first, its rows whole.
	MayAlsoResolve DigestPart `json:"may_also_resolve" doc:"The open tickets my hand-offs, pull-request or commit links and moves listed as related that I have not answered, the newest first, at most 3: each with its title and the ticket of mine that may also fix it; I answer one by linking the two tickets or with similar.dismiss. Cut first when the digest is over its budget, its count kept"`
	UsedBytes      int        `json:"used_bytes" doc:"The digest's size in bytes"`
}

// DigestHeader holds each workspace's window: as_of_seq and since for at
// most 10 workspaces, then a count of the rest; and a claims line for each
// of those windows. Neither is cut.
type DigestHeader struct {
	Workspaces []DigestWindow     `json:"workspaces"`
	More       int                `json:"more,omitempty" doc:"Workspaces past the first 10"`
	Claims     []DigestClaimsLine `json:"claims,omitempty" doc:"A claims line for each window: the claims I hold against my limit and my role's"`
}

// DigestClaimsLine is one workspace's claims: the live claims the actor
// holds there, every session of it together, against its own limit, and
// those held in its session's acting role against the role's. A limit
// absent or 0 is none.
type DigestClaimsLine struct {
	Workspace string `json:"workspace" example:"PA"`
	Held      int    `json:"held" doc:"My live claims in the workspace"`
	Limit     int    `json:"limit,omitempty" doc:"My limit, when the workspace sets one"`
	Role      string `json:"role,omitempty" doc:"My session's acting role" example:"implementer"`
	RoleHeld  int    `json:"role_held,omitempty" doc:"The live claims held in that role"`
	RoleLimit int    `json:"role_limit,omitempty" doc:"The role's limit, when the workspace sets one"`
}

// DigestWindow is one workspace's window.
type DigestWindow struct {
	Workspace string `json:"workspace" example:"PA"`
	Since     int64  `json:"since" doc:"The window's start: the last sequence number this session was given"`
	AsOfSeq   int64  `json:"as_of_seq" doc:"The workspace's sequence number the digest saw"`
}

// DigestAnswers is the first part's three lists.
type DigestAnswers struct {
	Answered   DigestPart `json:"answered" doc:"Answers to my requests"`
	Waiting    DigestPart `json:"waiting" doc:"Decisions waiting on me"`
	Superseded DigestPart `json:"superseded" doc:"Decisions superseded on my tickets, and decisions about them"`
}

// DigestPart is one list part: up to 5 rows, the count of them all, and the
// call that lists the rest.
type DigestPart struct {
	Rows  []DigestRow `json:"rows" doc:"At most 5 rows"`
	Count int         `json:"count" doc:"Rows in all"`
	Call  string      `json:"call,omitempty" doc:"The call that lists them all; ticket.list takes ws too, once for each of my workspaces" example:"ticket.list ready_for=me"`
}

// DigestRow is one row, at most 160 bytes.
type DigestRow struct {
	Ticket   string `json:"ticket,omitempty" example:"PA-42"`
	Decision string `json:"decision,omitempty" example:"PA-D7"`
	Proposal string `json:"proposal,omitempty" example:"PA-P7" doc:"A proposal it may approve, under owed"`
	Item     string `json:"item,omitempty" example:"i_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Comment  string `json:"comment,omitempty" example:"dc_01JA6Z3E4M7Q8R2S5T6V7W8X9Y" doc:"A document comment that mentions me, under mentions; ticket is its document"`
	Entry    string `json:"entry,omitempty" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y" doc:"An open question I answer, under owed or for_people, or an entry that mentions me, under mentions; ticket is its ticket"`
	// Correction is the correction whose words Text has (BAT-326).
	Correction string `json:"correction,omitempty" doc:"With an open question that was corrected: its newest correction's entry id, whose words text has; the answer's fields.target stays entry, and its fields.as_read is this" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Z"`
	Section    string `json:"section,omitempty" example:"h3" doc:"Under mentions: a comment's section, or the summary's field that mentions me (goal, status, next_step or notes)"`
	Read       string `json:"read,omitempty" example:"doc.read" doc:"The call that opens it: entry.get with the entry, for a question under owed or for_people; under mentions, doc.read with the section, entry.get with the entry, summary.get with the ticket, or item.get with the item"`
	Text       string `json:"text" doc:"What it is, cut to fit; a question's starts with who asked it and when, in UTC: the time today, else the day"`
	Why        string `json:"why,omitempty" doc:"Why it is ready, or why it is listed; a question's under owed is answer, then the role it is to"`
	By         string `json:"by,omitempty" example:"plan-1" doc:"Under behind, for working_unmoved: the agent that worked on it; for handoff_unmoved: the agent that handed it off; by handle"`
	State      string `json:"state,omitempty" example:"Backlog" doc:"Under behind, for working_unmoved, working_unheld and done_unmoved: the state it stands in, by its label"`
	Blocks     string `json:"blocks,omitempty" doc:"What blocks it"`
	// Move is a behind row's: the move its ticket needs (R382, R384).
	Move string `json:"move,omitempty" doc:"For a behind row: the move it needs, in a few words, by the states' keys" example:"move it to in-progress"`
	// Claim and ClaimVersion are a claim another session of mine holds,
	// which claim.takeover names to resume it.
	Claim        string `json:"claim,omitempty" example:"c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y" doc:"Under claims, a claim my other session holds: claim.takeover's expected_claim_id"`
	ClaimVersion int64  `json:"claim_version,omitempty" doc:"With claim, its version: claim.takeover's expected_claim_version"`
	Seq          int64  `json:"seq,omitempty"`
	// MoveTo and TicketVersion take again a ticket I lost that went back to
	// ready, and move it on.
	MoveTo        string `json:"move_to,omitempty" doc:"Under claims, for a ticket I lost that went back to ready (why returned): claim.take's move_to" example:"in-progress"`
	TicketVersion int64  `json:"ticket_version,omitempty" doc:"With why returned, the ticket's version: claim.take's expected_version"`
}

// Remapped is one ticket a config change moved from a removed state
// (ticket.state_remapped).
type Remapped struct {
	Ticket         string   `json:"ticket" example:"PA-7"`
	From           string   `json:"from"`
	To             string   `json:"to"`
	Version        int64    `json:"version"`
	FieldsMissing  []string `json:"fields_missing,omitempty"`
	WaitsAdded     []string `json:"waits_added,omitempty"`
	WaitsCancelled []string `json:"waits_cancelled,omitempty"`
	OverWIP        bool     `json:"over_wip,omitempty"`
}

// StateEffect is what a proposed config does to one state's tickets
// (config.validate's effects): counts and at most 20 ticket keys.
type StateEffect struct {
	State          string   `json:"state" example:"in-review"`
	Remapped       int      `json:"remapped,omitempty" doc:"Tickets moved to the mapped state"`
	RemapTo        string   `json:"remap_to,omitempty"`
	WaitsAdded     int      `json:"waits_added,omitempty"`
	WaitsCancelled int      `json:"waits_cancelled,omitempty"`
	OverWIP        bool     `json:"over_wip,omitempty" doc:"The column will be past its WIP limit"`
	FieldsMissing  int      `json:"fields_missing,omitempty" doc:"Tickets that will show fields missing"`
	Tickets        []string `json:"tickets,omitempty" maxItems:"20" doc:"At most 20 of the tickets"`
}
