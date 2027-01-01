package api

import "baton/internal/problem"

// Typed entries (design 7.2, 7.3; slice 2a plan, section 2): note, status,
// evidence, handoff, correction, question, answer and finding. An entry's
// body and fields never change (I13, E7); only its state moves. A newer
// status, hand-off or same-key evidence supersedes the older, a correction
// supersedes its target (but never closes an open finding or question), and
// closed or superseded entries collapse to one line saying why. The type
// decision is reserved for the answers of slice 2b: every caller gets 422
// reserved_entry_type.
//
// Entries are read and moved under their ticket's key, so each operation
// locks or reads the workspace of the key's prefix.

// The entry types (slice 2a plan, section 2).
const (
	EntryNote       = "note"
	EntryStatus     = "status"
	EntryEvidence   = "evidence"
	EntryHandoff    = "handoff"
	EntryCorrection = "correction"
	EntryQuestion   = "question"
	EntryAnswer     = "answer"
	EntryFinding    = "finding"
	EntryDecision   = "decision"
	// EntryReview is a review's verdict and body: only review.submit
	// writes one (plan ruling 5), its findings as finding entries.
	EntryReview = "review"
)

// The entry states. A note, status, evidence, hand-off, correction or answer
// is current, superseded or withdrawn; a question open, answered, withdrawn,
// superseded or closed (closed with its ticket, which a reopen of the
// ticket opens again); a finding open, resolved, declined, withdrawn or
// superseded.
const (
	EntryCurrent    = "current"
	EntryOpen       = "open"
	EntryAnswered   = "answered"
	EntryClosed     = "closed"
	EntryResolved   = "resolved"
	EntryDeclined   = "declined"
	EntryWithdrawn  = "withdrawn"
	EntrySuperseded = "superseded"
)

// EntryBodyMax is an entry body's limit: 16,384 bytes of UTF-8 (slice 2a
// plan, ruling 10). A longer body gets 413 too_large.
const EntryBodyMax = 16384

// HandoffFields are a hand-off's own fields (appendix C1): where the work
// stopped, the next steps and the work pointer. The snapshot, the
// current-state view and the top screen show a hand-off only through them,
// never through its body (ruling R35).
type HandoffFields struct {
	// StoppedAt is required of a hand-off: without it, 422
	// required_fields_missing. The schema leaves it optional because
	// EntryFields, which every type shares, embeds it.
	StoppedAt string `json:"stopped_at,omitempty" lint:"text" maxLength:"400" doc:"Where the work stopped: required of a hand-off; at most 400 characters" example:"F3 fixed at 9c41e7a; CI green."`
	// Next lists at most 4 next steps of at most 150 characters each.
	Next []string     `json:"next,omitempty" lint:"text" maxItems:"4" minLength:"1" maxLength:"150" doc:"At most 4 next steps, each at most 150 characters" example:"[\"Reviewer re-checks F3\"]"`
	Work *WorkPointer `json:"work,omitempty" doc:"Where the work is: branch, head and paths; at most 300 bytes in all"`
}

// WorkBytes is a work pointer's limit in bytes: branch, head and paths
// together (appendix C1).
const WorkBytes = 300

// WorkPointer says where the work is: a branch, its head revision and
// repository-relative paths, at most 300 bytes in all (appendix C1).
type WorkPointer struct {
	Branch string   `json:"branch,omitempty" lint:"text" maxLength:"200" example:"fix/checkout-totals"`
	Head   string   `json:"head,omitempty" lint:"text" maxLength:"100" example:"9c41e7a"`
	Paths  []string `json:"paths,omitempty" lint:"text" maxItems:"10" minLength:"1" maxLength:"200" doc:"Repository-relative paths" example:"[\"checkout/totals.go\"]"`
}

// EntryFields are the fields an entry type takes beyond body, confidence
// and evidence (slice 2a plan, section 2's entry types): evidence takes
// evidence_key; handoff stopped_at, next and work; correction and answer
// target; question addressee; finding severity and at. A type given
// another type's field, or missing its own, gets 422
// required_fields_missing naming the field. They travel as one object so
// that a refusal of the whole body stays within its budget (appendix C2).
type EntryFields struct {
	// EvidenceKey is an evidence entry's key: it supersedes the current
	// evidence of the same key (appendix F5).
	EvidenceKey string `json:"evidence_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Evidence: its key; it supersedes the current evidence of the same key" example:"checkout-runs"`
	// HandoffFields are a hand-off's.
	HandoffFields
	// Target is the entry a correction corrects (any of the ticket's but a
	// decision), an answer answers (a question of the ticket) or a note
	// replies to (any of the ticket's, BAT-78).
	Target string `json:"target,omitempty" lint:"identifier" pattern:"^e_[0-9A-HJKMNP-TV-Z]{26}$" doc:"Correction and answer: the entry corrected, or the question answered. Note: the entry it replies to, any of the ticket, whose writer is told; send it whenever a note answers what someone wrote. A reply wakes whoever wrote the entry: none is owed for thanks, or to say it was read" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	// AsRead is the question, or the correction of it, whose words an answer
	// is given to (BAT-326).
	AsRead string `json:"as_read,omitempty" lint:"identifier" pattern:"^e_[0-9A-HJKMNP-TV-Z]{26}$" doc:"Answer: the entry whose words you read and answer: the question's id, or its correction's when it has one. When other words hold, the answer is refused with those (409 question_corrected) and nothing is stored. Without it an answer is taken whatever holds" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	// Addressee is whom a question asks: a member's handle, role:<label>,
	// or any_human.
	Addressee string `json:"addressee,omitempty" lint:"text" pattern:"^([a-z0-9][a-z0-9._-]{0,39}|role:[A-Za-z0-9][A-Za-z0-9._-]{0,39}|any_human)$" doc:"Question: a member's handle, role:<label>, or any_human" example:"lead"`
	// Assign auto lets the board choose a question's addressee (BAT-225);
	// AssignReason is the server's record of why.
	Assign       string `json:"assign,omitempty" lint:"identifier" enum:"auto" doc:"Question: auto, with no addressee, asks the ticket's claim holder, summary writer or sole assignee, else the board's pick from similar tickets; assigned in the reply says whom and why" example:"auto"`
	AssignReason string `json:"assign_reason,omitempty" lint:"identifier" enum:"similar,on_ticket,not_sure,no_history,no_agent,busy,human_only" doc:"Question: set by the server for assign auto, why its addressee was chosen; never sent" example:"on_ticket"`
	// AssignRequest marks the question ticket.create's assign auto asks
	// the workspace's assign.unsure_to role when the board is not sure.
	AssignRequest bool `json:"assign_request,omitempty" doc:"Question: set by the server on the question asking the assign.unsure_to role to assign a ticket the board was not sure of; never sent"`
	// Block says the asker of an assign auto question waits on its answer.
	Block bool `json:"block,omitempty" doc:"Question with assign auto: the asker waits on the answer, so with no fit it goes to any_human, whom a question wait can name"`
	// SortSteps marks the question that asks an agent to put a project's
	// tickets that are on no step of its plan where they belong (BAT-182).
	SortSteps bool `json:"sort_steps,omitempty" doc:"Question on a project, to an agent: it asks the agent to put the project's tickets that are on no step on the steps they belong to; the project's page shows it and its answer. A project has one open at a time"`
	// Severity is a finding's severity, one of the config's severities.
	Severity string `json:"severity,omitempty" lint:"text" minLength:"1" maxLength:"40" doc:"Finding: one of the config's severities" example:"blocker"`
	// At is where a finding is.
	At string `json:"at,omitempty" lint:"text" maxLength:"200" doc:"Finding: where it is, such as a repository-relative path and line; at most 200 characters" example:"checkout/totals.go:88"`
}

// Resolution is what resolved a finding: a web address, a revision or an
// entry of the same ticket; exactly one.
type Resolution struct {
	URL      string `json:"url,omitempty" lint:"text" maxLength:"1000" pattern:"^https?://[!-~]+$" doc:"A web address, such as the change's pull request" example:"https://code.example.org/pulls/88"`
	Revision string `json:"revision,omitempty" lint:"identifier" pattern:"^[0-9a-fA-F]{7,40}$" doc:"A revision: 7 to 40 hexadecimal characters" example:"9c41e7a"`
	Entry    string `json:"entry,omitempty" lint:"identifier" pattern:"^e_[0-9A-HJKMNP-TV-Z]{26}$" doc:"An entry of the same ticket" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
}

// CollapseWhy says why an entry collapsed to one line (slice 2a plan,
// section 2): superseded by a newer status, hand-off or same-key evidence
// or by a move naming its superseder; corrected; resolved, declined,
// withdrawn or answered; a question closed with its ticket (closed); a
// reply to a question that was already closed; or a note or correction
// older than the last hand-off (before_handoff) or than 14 days (aged).
type CollapseWhy struct {
	Reason string `json:"reason" enum:"superseded,corrected,resolved,declined,withdrawn,answered,closed,reply,before_handoff,aged,overridden,reclassified" doc:"Why the entry collapsed; a question's closed when its ticket moved to a done or closed state, Actor making the move; a decision entry's by a later decision (superseded), an override or a reclassification"`
	// By is the entry that collapsed it: its superseder, the correction,
	// the accepted answer, or the hand-off it predates. Absent when no
	// entry did (a move, or age).
	By string `json:"by,omitempty" doc:"The entry that collapsed it" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	// Actor is who moved it, for a collapse a move made: a handle.
	Actor string `json:"actor,omitempty" doc:"Who moved it, by handle" example:"impl-1"`
	// State is, for a question closed with its ticket, the state the
	// ticket's move entered.
	State string `json:"state,omitempty" doc:"For closed: the state the ticket's move entered" example:"done"`
	At    int64  `json:"at" doc:"When it collapsed, in UTC milliseconds"`
}

// EntryRef names an entry in an acknowledgement (at most 200 bytes).
type EntryRef struct {
	ID      string `json:"id" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Type    string `json:"type" example:"evidence"`
	State   string `json:"state" example:"current"`
	Version int64  `json:"version" example:"1"`
	// Number is a finding's number in its ticket: F1, F2 and so on.
	Number string `json:"number,omitempty" doc:"A finding's number in its ticket" example:"F1"`
	// Supersedes names the one entry this one superseded, if any.
	Supersedes string `json:"supersedes,omitempty" doc:"The entry this one superseded" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	// QuestionState is an answer's question's state after it: answered when
	// the answer came from whom the question is addressed to, or open when
	// it was a reply.
	QuestionState string `json:"question_state,omitempty" enum:"open,answered,withdrawn,superseded,closed" doc:"An answer's question's state after it"`
}

// EntryRow is one entry in a list: at most 360 bytes (appendix C2). The
// fixed fields come first; then handles are cut to 20 bytes, and the
// evidence key and a finding's location to 40, and the excerpt takes the
// rest, at least 40 bytes, marked truncated; entry.get returns the entry
// whole.
type EntryRow struct {
	ID          string `json:"id" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Type        string `json:"type" example:"finding"`
	State       string `json:"state" example:"open"`
	Version     int64  `json:"version"`
	Seq         int64  `json:"seq" doc:"The event that appended it"`
	CreatedAt   int64  `json:"created_at" doc:"When it was appended, in UTC milliseconds"`
	Author      string `json:"author" doc:"Its author's handle, cut to 20 bytes" example:"rev-1"`
	AuthorKind  string `json:"author_kind" enum:"human,agent,system"`
	Confidence  string `json:"confidence,omitempty" enum:"verified,inferred,assumed"`
	Number      string `json:"number,omitempty" doc:"A finding's number" example:"F3"`
	Severity    string `json:"severity,omitempty" doc:"A finding's severity" example:"blocker"`
	At          string `json:"at,omitempty" doc:"Where a finding is, cut to 40 bytes" example:"checkout/totals.go:88"`
	EvidenceKey string `json:"evidence_key,omitempty" doc:"An evidence entry's key, cut to 40 bytes" example:"checkout-runs"`
	Target      string `json:"target,omitempty" doc:"The entry a correction or answer points at, or a note replies to"`
	Addressee   string `json:"addressee,omitempty" doc:"A question's addressee, cut to 20 bytes" example:"lead"`
	SortSteps   bool   `json:"sort_steps,omitempty" doc:"A question asking an agent to put the project's tickets that are on no step where they belong"`
	// Decision is a decision entry's decision key (slice 2b).
	Decision string `json:"decision,omitempty" doc:"A decision entry's decision key" example:"PA-D7"`
	// Verdict is a review entry's verdict.
	Verdict string `json:"verdict,omitempty" enum:"READY,NOT-READY" doc:"A review entry's verdict"`
	// Why says why a collapsed entry collapsed; absent on a current entry.
	Why *CollapseWhy `json:"why,omitempty"`
	// Excerpt is the start of the body, a question's with its own words
	// first (R288), or a hand-off's stopped_at.
	Excerpt   string `json:"excerpt" doc:"The body's start, a question's with its own lines first (outside a fenced block or a > quote, then those blocks), or a hand-off's stopped_at"`
	Truncated bool   `json:"truncated,omitempty" doc:"Something was cut; entry.get returns the entry whole"`
	// Joined says an uncut row's excerpt sets lines of its text on one
	// line; a cut row says Truncated instead.
	Joined bool `json:"joined,omitempty" doc:"The excerpt, not cut, sets lines of the text on one line; entry.get returns them as written"`
	// Redacted says a redaction took out words the entry was written with,
	// in its text, fields or evidence, or a file it cites: its version stays
	// as it was, so this is how one who read it whole learns to read it again.
	Redacted bool `json:"redacted,omitempty" doc:"Words of its text, fields or evidence, or a file it cites, were redacted, which leaves its version as it was: if you keep the entry from an earlier read, read it again"`
	// Correction is beside the row's budget: few rows have one.
	Correction *CorrectionLine `json:"correction,omitempty" doc:"A question's newest correction: its words hold now, so answer those; excerpt keeps those it was asked in. An answer given to other words has them in given_to"`
	// GivenTo is beside the row's budget too.
	GivenTo *CorrectionLine `json:"given_to,omitempty" doc:"An answer's, when other words of its question hold now: those it was given to, the question's own or a correction's"`
}

// CorrectionLine is what holds of a question since it was corrected
// (BAT-325): its newest correction that is not withdrawn.
type CorrectionLine struct {
	ID        string `json:"id" doc:"The correction's entry id" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Z"`
	Seq       int64  `json:"seq" doc:"The event that appended it"`
	CreatedAt int64  `json:"created_at" doc:"When it was written, in UTC milliseconds"`
	Author    string `json:"author" doc:"Its author's handle" example:"lead"`
	Excerpt   string `json:"excerpt" doc:"Its text's start, on one line" example:"I mean Thursday: shall I send it then?"`
	Truncated bool   `json:"truncated,omitempty" doc:"The excerpt is cut; entry.get returns the correction whole"`
	TakenBack bool   `json:"taken_back,omitempty" doc:"Of the words an answer was given to: a correction that was taken back since, so excerpt is empty"`
}

// EntryView is one entry, whole.
type EntryView struct {
	ID         string        `json:"id" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Ticket     string        `json:"ticket" example:"PA-7"`
	Type       string        `json:"type" example:"finding"`
	State      string        `json:"state" example:"open"`
	Version    int64         `json:"version"`
	Body       string        `json:"body" format:"markdown" doc:"The entry's text, as markdown"`
	Confidence string        `json:"confidence,omitempty" enum:"verified,inferred,assumed"`
	Evidence   []EvidenceRef `json:"evidence"`
	// Fields are the type's own fields, as appended.
	Fields EntryFields `json:"fields"`
	// Decision holds a decision entry's own fields (slice 2b): only an
	// answer writes them (I13).
	Decision *DecisionEntryFields `json:"decision,omitempty" doc:"A decision entry's fields: its decision, answer and words"`
	// Verdict is a review entry's verdict: only review.submit writes it.
	Verdict string `json:"verdict,omitempty" enum:"READY,NOT-READY" doc:"A review entry's verdict; its findings are the finding entries whose fields.target names it"`
	// Number is a finding's number in its ticket.
	Number string `json:"number,omitempty" example:"F3"`
	// How it left its current or open state.
	Resolution   *Resolution  `json:"resolution,omitempty"`
	Reason       string       `json:"reason,omitempty" doc:"Why it was declined or withdrawn"`
	SupersededBy string       `json:"superseded_by,omitempty"`
	Why          *CollapseWhy `json:"why,omitempty"`
	// Created is when it was appended, at which event, and by whom: the
	// author's identity as at write time (I4).
	Created Changed  `json:"created"`
	Closed  *Changed `json:"closed,omitempty" doc:"When and by whom it left its current or open state"`
	// Corrections, Answers and Replies are the entries pointing at it.
	Corrections []string `json:"corrections" doc:"Corrections of this entry, oldest first"`
	// Correction is the one whose words hold, of a question.
	Correction *CorrectionLine `json:"correction,omitempty" doc:"A question's newest correction: its words hold now, so answer those; body keeps those it was asked in. An answer given to other words has them in given_to"`
	GivenTo    *CorrectionLine `json:"given_to,omitempty" doc:"An answer's, when other words of its question hold now: those it was given to, the question's own or a correction's"`
	Answers    []string        `json:"answers" doc:"Answers to this question, oldest first"`
	Replies    []string        `json:"replies" doc:"Notes that reply to this entry, oldest first"`
	// Moves are the moves its state allows, and who may make each.
	Moves []EntryMove `json:"moves"`
	// Refs are the attachments its body and evidence cite, as
	// attachment_ref records them (ruling 34), then those of the
	// workspace whose ids its body writes bare (R223.2).
	Refs []AttachmentInfo `json:"refs,omitempty" doc:"The attachments its body and evidence cite, then those whose ids the body writes bare"`
}

// EntryMove is one move an entry's state allows, what it needs, and who may
// make it: resolve (any writer), decline (the finding's author, a human,
// or a role grants.finding_decline names), withdraw (the author), supersede
// (the author or a human), answered (the asker or the one asked, naming an
// entry written since) and, for an answered question, open (its asker, or
// whoever marked it answered within 10 minutes).
type EntryMove struct {
	To     string         `json:"to" enum:"resolved,declined,withdrawn,superseded,answered,open"`
	Needs  []string       `json:"needs" doc:"What the move must send: resolution, reason, superseded_by or answer" example:"[\"resolution\"]"`
	WhoCan problem.WhoCan `json:"who_can"`
}

// entry.append

// EntryAppendIn appends an entry to a ticket. Agents must send an
// idempotency key (422 idempotency_key_required).
type EntryAppendIn struct {
	Key  string `path:"key" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	Body EntryAppendBody
}

// HostMarkFields are the fields that take host marks (R209): the body.
func (EntryAppendIn) HostMarkFields() []string { return []string{"body"} }

// EntryAppendBody is the entry: its type, body, confidence tag and
// evidence, and under fields the type's own fields (EntryFields).
type EntryAppendBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Required from agents: a stable key naming the ticket and the intent" example:"PA-7:evidence:ci-8812"`
	// Types decision and review pass the schema so that every caller gets
	// 422 reserved_entry_type, not a schema refusal.
	Type string `json:"type" lint:"identifier" enum:"note,status,evidence,handoff,correction,question,answer,finding,decision,review" doc:"The entry's type; decision and review are reserved (422 reserved_entry_type)" example:"evidence"`
	// Body is at most EntryBodyMax bytes of UTF-8, counted by the server
	// (413 too_large), so a body in any script meets the same limit.
	Body       string        `json:"body,omitempty" lint:"text" format:"markdown" doc:"The entry's text, as markdown: at most 16,384 bytes of UTF-8 (413 too_large); every type but handoff needs one" example:"50 of 50 combined-code checkout runs total correctly."`
	Confidence string        `json:"confidence,omitempty" lint:"identifier" enum:"verified,inferred,assumed" doc:"A confidence tag; verified needs evidence (422 evidence_required)"`
	Evidence   []EvidenceRef `json:"evidence,omitempty" maxItems:"10" doc:"At most 10 web addresses or entries of this ticket"`
	Fields     *EntryFields  `json:"fields,omitempty" doc:"The type's own fields: evidence_key; stopped_at, next and work; target; addressee; severity and at"`
	// Template appends it from a template's active version: its required
	// fields and sections are checked, and the version recorded (slice 4
	// plan, section 2).
	Template string `json:"template,omitempty" lint:"identifier" pattern:"^[a-z][a-z0-9-]{0,39}$" doc:"Append it from this template's active version" example:"hand-off"`
	// Satisfies are the waits the entry is the result of, closed in its
	// command under wait.close's rules (BAT-49). It carries no version: the
	// awaited party says that what the wait waited for is here.
	Satisfies []string `json:"satisfies,omitempty" lint:"identifier" maxItems:"10" pattern:"^w_[0-9A-HJKMNP-TV-Z]{26}$" doc:"Open waits of this ticket that this entry is the result of, by id: each closes in the same command, with the entry as its evidence. For whoever wait.close lets close them: a wait on you or on a role you hold, or one owed to you (403 not_wait_party); a kind that closes itself is refused (422 reserved_wait_kind). Leave it out while the result is not here yet" example:"[\"w_01JA6Z3E4M7Q8R2S5T6V7W8X9Y\"]"`
}

// EntryAppendOut acknowledges the new entry (at most 200 bytes with the
// waits it closed, and each path it marks and its warnings).
type EntryAppendOut struct {
	Entry    EntryRef `json:"entry"`
	EventSeq int64    `json:"event_seq"`
	Waits    *Effects `json:"waits,omitempty" doc:"The waits it closed, named in satisfies: their count, and as many ids as the reply has room for, at most 5"`
	// Marks are the paths its body marks, as stored (R209, BAT-29).
	Marks []HostMark `json:"marks,omitempty" doc:"Each path the body marks on a host, as stored; home names the variable a home folder's account name was written as"`
	// Warnings never refuse: an agent's note on a ticket where a question
	// to it is open is kept, with question_open naming the newest such
	// question and how to answer it (R209); bare_attachment names the
	// attachment ids its body writes bare, with the line that cites the
	// first (R223.2).
	Warnings []problem.Violation `json:"warnings,omitempty" doc:"What was kept but is worth a look: question_open, for an agent's note where a question to it is open, names the question and how to answer it; question_corrected, on fields.as_read, for an answer without it whose question was corrected after the last event its session was sent, has the words that hold; wait_open, for an agent's entry sent without satisfies on a ticket with an open wait on it or on the role it acts as, names those waits and why, the satisfies to send with the result, and the wait.close that closes each now; bare_attachment names the attachment ids the body writes bare, each file of the workspace shown as a small chip and an id of no file as text, with the line that cites the first picture; unknown_mention names the body's @handles that name no member of the workspace, which stay text; reply_unheard, on fields.target, for a note or an answer that replies to someone who is not a member now, says that it tells them nothing; choices_as_question, on body, for an agent's question that offers a person choices, gives the decision.raise that asks it in Decide and the call that withdraws the question; working_unheld, for an agent's note or hand-off on a backlog or ready ticket it holds no claim on, says to claim it if it is working on it (none for a reply to others: an answer, a correction, a note that replies to, mentions or asks someone or sits under another's open question, or an entry of someone a wait on the ticket is on or that satisfies one; none for the agent's lone first write in the ticket's first hour, nor on a ticket it filed that no one has claimed); done_unmoved, for an agent's note or hand-off that says the work is done on a ticket not yet in review, names the move to review. These two ride outside the reply budget"`
	// RelatedOpen lists, for a hand-off, the open tickets the work may
	// also resolve (find-step plan, section 6).
	RelatedOpen *RelatedOpen `json:"related_open,omitempty" doc:"For a hand-off: open tickets this work may also resolve, at most 3 and a count; link one fixed-by or relates-to, or dismiss it with similar.dismiss"`
	// WentTo says whom an agent's question that names no one went to.
	WentTo string `json:"went_to,omitempty" doc:"For an agent's question with no addressee, in a sentence: whom it went to (those it mentions, else the workspace's coordinators, else the ticket's assigned person, the person responsible for the agent or any person), and how to ask a person" example:"It names no one in fields.addressee, so it went to coord-1, as coordinator. To ask a person, name them there, or any_human."`
	// Assigned is a question's assign auto: whom it went to and why.
	Assigned *AssignedView `json:"assigned,omitempty" doc:"For a question sent with assign auto: whom it was addressed to and why, or why it is unaddressed"`
}

// HostMark is a path a writer marked as a path on a host (R209, BAT-29),
// [PATH](host:LABEL), as its entry stores it.
type HostMark struct {
	Path  string   `json:"path" doc:"The path as stored: a home folder's account name is written as its home variable" example:"%USERPROFILE%\\Dev\\tools\\clean-captures.ps1"`
	Host  string   `json:"host" doc:"The host label of the connection it is a path on" example:"win-1"`
	Home  string   `json:"home,omitempty" enum:"%USERPROFILE%,$HOME" doc:"The variable the account name was written as; absent when the path is outside a home folder"`
	Rules []string `json:"rules" doc:"The path rules it passed by its mark"`
}

// entry.list

// EntryListIn lists a ticket's entries, newest first: 20 rows by default, at
// most 200, and at most 8 KB a page (appendix C2).
type EntryListIn struct {
	Key  string   `path:"key" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	Type []string `query:"type,explode" maxItems:"10" enum:"note,status,evidence,handoff,correction,question,answer,finding,decision,review" doc:"Only these types; repeatable"`
	// State is current (the default: what has not collapsed, open findings
	// and questions included), collapsed, all, or one stored state.
	State       string `query:"state" enum:"current,collapsed,all,open,answered,resolved,declined,withdrawn,superseded,overridden,reclassified,closed" default:"current" doc:"current (the default), collapsed, all, or one state"`
	AuthorKind  string `query:"author_kind" enum:"human,agent" doc:"Only entries by humans, or by agents"`
	Confidence  string `query:"confidence" enum:"verified,inferred,assumed" doc:"Only entries with this tag"`
	EvidenceKey string `query:"evidence_key" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Only evidence of this key"`
	Since       string `query:"since" pattern:"^e_[0-9A-HJKMNP-TV-Z]{26}$" doc:"Only entries written after this entry of the ticket, such as those that may mark a question answered" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	SortSteps   bool   `query:"sort_steps" doc:"Only questions marked fields.sort_steps"`
	RepliesTo   string `query:"replies_to" pattern:"^e_[0-9A-HJKMNP-TV-Z]{26}$" doc:"Only replies to this entry of the ticket: its answers, and the notes whose fields.target names it" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Replies     bool   `query:"replies" doc:"Also give, for the page's entries, their newest replies on a line each (replies), and the entries that the page's own replies answer (answering); a page then holds fewer rows in its 8 KB"`
	Cursor      string `query:"cursor" maxLength:"512" doc:"The next_cursor of the previous page"`
	Limit       int    `query:"limit" minimum:"1" maximum:"200" default:"20" doc:"At most this many rows; a page also stops at 8 KB, keeping at least one row, and then carries next_cursor"`
}

// ReplyLinesMax is how many of an entry's replies entry.list gives a line,
// the newest.
const ReplyLinesMax = 3

// EntryLine is a reply, or the entry a reply answers, on one line: who
// wrote it, its first words and when.
type EntryLine struct {
	ID         string          `json:"id" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Type       string          `json:"type" example:"note"`
	State      string          `json:"state" example:"current"`
	Seq        int64           `json:"seq" doc:"The event that appended it"`
	CreatedAt  int64           `json:"created_at" doc:"When it was appended, in UTC milliseconds"`
	Author     string          `json:"author" doc:"Its author's handle" example:"impl-1"`
	AuthorKind string          `json:"author_kind" enum:"human,agent,system"`
	Excerpt    string          `json:"excerpt,omitempty" doc:"Its first words, as an entry's row has them, cut at the end of a word; absent when it is withdrawn or redacted" example:"Reproduced with order 1048: the export keeps one refund for each order."`
	Truncated  bool            `json:"truncated,omitempty" doc:"The excerpt is cut"`
	Redacted   bool            `json:"redacted,omitempty" doc:"Its text is redacted"`
	Corrected  bool            `json:"corrected,omitempty" doc:"A correction took its place; the excerpt is what it said before"`
	GivenTo    *CorrectionLine `json:"given_to,omitempty" doc:"An answer's, when other words of its question hold now: those it was given to"`
	Correction *CorrectionLine `json:"correction,omitempty" doc:"A question's newest correction: its words hold now, and an answer to it without given_to was given to them"`
}

// EntryReplies are an entry's replies in brief: how many there are, and the
// newest of them.
type EntryReplies struct {
	Entry string      `json:"entry" doc:"The entry they reply to" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Total int         `json:"total" doc:"How many replies it has, withdrawn ones too"`
	Lines []EntryLine `json:"lines" doc:"The newest of them, at most 3, oldest first; replies_to lists them all"`
}

// EntryListOut is one page: up to limit rows or 8 KB, whichever comes
// first; next_cursor carries on from its last row.
type EntryListOut struct {
	Ticket     string     `json:"ticket" example:"PA-7"`
	Entries    []EntryRow `json:"entries"`
	NextCursor string     `json:"next_cursor,omitempty" doc:"Absent on the last page"`
	Total      int        `json:"total" doc:"Entries matching the filters"`
	AsOfSeq    int64      `json:"as_of_seq" doc:"The workspace's sequence number the read saw"`
	// Refs are the attachments the page's excerpts and evidence cite, and
	// those whose ids the excerpts write bare (R223.2).
	Refs []AttachmentInfo `json:"refs,omitempty" doc:"The attachments the page's entries cite, or name by a bare id"`
	// Replies and Answering come with replies=true: the replies to the
	// page's entries, and what its own replies answer, whichever page
	// those are on and whatever the filters leave out.
	Replies   []EntryReplies `json:"replies,omitempty" doc:"With replies=true: each of the page's entries that has replies, with the newest of them"`
	Answering []EntryLine    `json:"answering,omitempty" doc:"With replies=true: each entry that a reply on the page answers"`
}

// entry.get

// EntryGetIn reads one entry, whole.
type EntryGetIn struct {
	Key string `path:"key" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	ID  string `path:"id" pattern:"^e_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The entry's id" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
}

// EntryGetOut is the entry, whole: with why it collapsed, the corrections,
// answers and replies pointing at it, and who may move it.
type EntryGetOut struct {
	Entry   EntryView `json:"entry"`
	AsOfSeq int64     `json:"as_of_seq" doc:"The workspace's sequence number the read saw"`
}

// entry.set_state

// EntrySetStateIn moves an entry's state. Its body and fields never change
// (I13); a decision entry never moves (422 reserved_entry_type).
type EntrySetStateIn struct {
	Key  string `path:"key" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	ID   string `path:"id" lint:"identifier" pattern:"^e_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The entry's id" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Body EntrySetStateBody
}

// EntrySetStateBody names the entry's version, the new state and what that
// move needs: resolved a resolution, declined a reason, superseded the
// newer entry of the ticket that supersedes it, and answered the entry
// that answered the question. withdrawn takes an optional reason; open,
// which takes an answered question back, takes nothing.
type EntrySetStateBody struct {
	IdempotencyKey  string      `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	ExpectedVersion *int64      `json:"expected_version,omitempty" minimum:"1" doc:"The entry's version as last read; required (428 without it)" example:"1"`
	State           string      `json:"state" lint:"identifier" enum:"resolved,declined,withdrawn,superseded,answered,open" doc:"The new state; open takes an answered question back, by its asker or, within 10 minutes, whoever marked it answered; withdrawing a correction makes the entry it took the place of current again, unless another correction of it, or a newer status or evidence of its key, holds" example:"resolved"`
	Resolution      *Resolution `json:"resolution,omitempty" doc:"To resolved: what resolved the finding"`
	Reason          string      `json:"reason,omitempty" lint:"text" maxLength:"200" doc:"To declined: why; to withdrawn, optionally; at most 200 characters"`
	SupersededBy    string      `json:"superseded_by,omitempty" lint:"identifier" pattern:"^e_[0-9A-HJKMNP-TV-Z]{26}$" doc:"To superseded: the newer entry of the ticket that supersedes it" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Answer          string      `json:"answer,omitempty" lint:"identifier" pattern:"^e_[0-9A-HJKMNP-TV-Z]{26}$" doc:"To answered: the entry that answered the question, any entry of the ticket written since it by anyone but its asker, and for an agent's question that names no one by another session of that agent" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	AsRead          string      `json:"as_read,omitempty" lint:"identifier" pattern:"^e_[0-9A-HJKMNP-TV-Z]{26}$" doc:"To answered: the entry whose words you read, the question's id or its correction's; when other words hold, the move is refused with those (409 question_corrected)" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
}

// EntrySetStateOut acknowledges the move (at most 200 bytes).
type EntrySetStateOut struct {
	Entry    EntryRef            `json:"entry"`
	EventSeq int64               `json:"event_seq"`
	Warnings []problem.Violation `json:"warnings,omitempty" doc:"question_corrected, to answered without as_read: the question was corrected after the last event the session was sent, with the words that hold"`
}

// The current-state view's entry parts (ticket.get?view=current; slice 2a
// plan, section 5), which the entry package gives the ticket package
// through ticket.EntrySource.

// CurrentEntries are the parts of a ticket's current-state view that come
// from its entries: the last hand-off, the open findings and questions, the
// latest evidence per key, and the activity counts. The ticket package cuts
// the lists to the view's budget.
type CurrentEntries struct {
	// LastHandoff is the newest current hand-off, through its own fields
	// only (ruling R35); absent when there is none.
	LastHandoff *HandoffBrief `json:"last_handoff,omitempty"`
	// OpenFindings are by severity, most severe first, then oldest first.
	OpenFindings []EntryRow `json:"open_findings"`
	// OpenQuestions are oldest first.
	OpenQuestions []EntryRow `json:"open_questions"`
	// LatestEvidence is the current evidence of each key, newest first.
	LatestEvidence []EntryRow     `json:"latest_evidence"`
	Activity       ActivityCounts `json:"activity"`
	// EntryCounts are what the activity's chips and At a glance count, in
	// the read the page already makes: never cut, at most 250 bytes. The
	// snapshot leaves them out.
	EntryCounts EntryCounts `json:"entry_counts"`
}

// EntryCounts count a ticket's entries by type, in every state (as
// entry.list's total with state=all), and its questions answered (state
// answered).
type EntryCounts struct {
	ByType   map[string]int `json:"by_type" doc:"Every entry, in any state, by its type; a type with none is left out"`
	Answered int            `json:"answered" doc:"The questions answered"`
}

// HandoffBrief is the last hand-off as the current-state view shows it: its
// id, when and by whom, and its own bounded fields, never its body.
type HandoffBrief struct {
	ID        string `json:"id" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	CreatedAt int64  `json:"created_at" doc:"When it was appended, in UTC milliseconds"`
	By        Actor  `json:"by" doc:"Who wrote it: compact"`
	HandoffFields
}

// ActivityCounts count a ticket's entries: all of them, those current, and
// those collapsed by reason (CollapseWhy's reasons).
type ActivityCounts struct {
	Total     int            `json:"total"`
	Current   int            `json:"current"`
	Collapsed map[string]int `json:"collapsed" doc:"Collapsed entries, by why they collapsed"`
}

// CurrentView is ticket.get's current-state view (view=current): the 2a
// part of the hand-off snapshot (design 10.3), completed in slice 2d. With
// the ticket it is at most 16 KB (appendix C2). Never cut: the summary
// (notes cut to 400 characters, at most 3 evidence references), the last
// hand-off, the flags and the activity counts. Cut in this order, each
// counted under omitted: ticket.get's approval part, evidence, next
// transitions, open questions, open findings.
type CurrentView struct {
	// Summary's behind is given under flags instead.
	Summary SummaryView `json:"summary"`
	Flags   TicketFlags `json:"flags"`
	CurrentEntries
	// Omitted counts what the budget cut, by part: approval,
	// latest_evidence, next_transitions, open_questions, open_findings,
	// summary.status_evidence.
	Omitted   map[string]int `json:"omitted,omitempty" doc:"What the budget cut, counted by part"`
	UsedBytes int            `json:"used_bytes" doc:"The response's size in bytes"`
	// Decisions is the decisions block (slice 2b plan, section 5): never
	// cut, from the decision package through ticket.DecisionSource.
	Decisions *CurrentDecisions `json:"decisions,omitempty" doc:"Open requests blocking the ticket, then those in force"`
	// Waits is the waits block (appendix C1; slice 2c plan, section 5):
	// never cut, from the wait package through ticket.WaitSource.
	Waits *CurrentWaits `json:"waits,omitempty" doc:"Open waits: at most 4, then a count"`
	// Approval is ticket.get's alone, never the snapshot's: the oldest open
	// approval wait's shares and leanings (R406 part 4), cut whole first.
	Approval *CurrentApproval `json:"approval,omitempty" doc:"ticket.get's alone: the oldest open approval wait, who owes it whole, its shares and its leanings, as wait.get gives them; absent when there is none or the budget cut it (omitted's approval)"`
	// Items and Links are cut in C2's order, counted under omitted: items
	// from the item package through ticket.ItemSource, then the links line.
	Items *CurrentItems `json:"items,omitempty" doc:"Open items: at most 5, then a count"`
	Links *CurrentLinks `json:"links,omitempty" doc:"The parent, children, what it blocks and its links"`
	// Refs are the attachments the view's text and evidence cite, as
	// attachment_ref records them (ruling 34).
	Refs []AttachmentInfo `json:"refs,omitempty" doc:"The attachments its text and evidence cite"`
}

// TicketFlags are the current-state view's flags (slice 2a plan, section
// 5).
type TicketFlags struct {
	SummaryBehind *SummaryBehind `json:"summary_behind,omitempty" doc:"The summary is behind"`
	// FieldsMissing names the fields the ticket's state requires that are
	// empty, such as summary.goal on a ticket that reached ready before
	// slice 2a ("fields missing for its state", ruling R31).
	FieldsMissing []string `json:"fields_missing,omitempty" doc:"Fields its state requires that are empty" example:"[\"summary.goal\"]"`
	// Behind is R106's flag, shown as "Not moved" (slice 2d plan, ruling
	// 13).
	Behind *Behind `json:"behind,omitempty" doc:"Not moved: worked on, items settled, handed off or approved, and not moved since"`
	// Claim are slice 3's flags of their own (ruling 21): stale, unheld,
	// stranded, idle and parked.
	Claim []string `json:"claim,omitempty" doc:"stale, unheld, stranded, idle or parked" example:"[\"unheld\"]"`
	// ReviewUnheld are the roles a review waits on that no member able to
	// submit it holds (BAT-167): the review reaches no one until an admin
	// gives one of them to someone who can.
	ReviewUnheld []string `json:"review_unheld,omitempty" doc:"In a review state whose review edges name roles: those roles, when no member who could submit the review holds any of them (a person above viewer, or an agent whose live connection lists the workspace and holds write, not disabled, and not one who wrote or held the ticket since its work began, but an agent where a review by another session is enough); at most 3, the rest counted in omitted" example:"[\"reviewer\"]"`
}
