package api

import "baton/internal/problem"

// The living summary (design 7.1; slice 2a plan, sections 2 and 5): a
// ticket's description, as goal, status, next step and notes, edited in
// place, versioned and bounded (appendix C1), rendered as sanitised
// markdown. Its version is its own, not the ticket's. Writes lock the
// workspace of the ticket key's prefix.

// SummaryFields are the summary fields an edit sets. Each names only what
// changes: a field left out keeps its value, and an empty string empties
// it, unless the ticket's state requires it (422 required_fields_missing).
// A new status leaves the status untagged and without evidence unless
// status_confidence and status_evidence come with it: a tag and its
// evidence describe the status they were sent with. status_confidence
// "none" clears the tag and keeps the status. A verified status needs
// evidence (422 evidence_required).
type SummaryFields struct {
	Goal             *string `json:"goal,omitempty" lint:"text" maxLength:"300" format:"markdown" doc:"What done looks like, as markdown; at most 300 characters" example:"Order totals follow the decided rule for discount codes with gift cards."`
	Status           *string `json:"status,omitempty" lint:"text" maxLength:"600" format:"markdown" doc:"Where the work stands, as markdown; at most 600 characters" example:"F3 fixed in 9c41e7a; CI running."`
	StatusConfidence string  `json:"status_confidence,omitempty" lint:"identifier" enum:"verified,inferred,assumed,none" doc:"The status's confidence tag; verified needs status_evidence; none clears the tag"`
	// StatusEvidence replaces the status's evidence: at most 10 references
	// (slice 2a plan, ruling 10).
	StatusEvidence *[]EvidenceRef `json:"status_evidence,omitempty" maxItems:"10" doc:"The status's evidence: at most 10 web addresses or entries"`
	NextStep       *string        `json:"next_step,omitempty" lint:"text" maxLength:"300" format:"markdown" doc:"The next step, as markdown; at most 300 characters" example:"When CI passes, resolve F3 and move to in-review."`
	Notes          *string        `json:"notes,omitempty" lint:"text" maxLength:"2000" format:"markdown" doc:"Notes, as markdown; at most 2,000 characters"`
}

// SummaryEdit is a summary edit carried by another command (ticket.transition):
// the summary's own expected_version and the fields it changes, applied in
// the same command as the move.
type SummaryEdit struct {
	ExpectedVersion *int64 `json:"expected_version,omitempty" minimum:"1" doc:"The summary's version as last read; required (428 without it)" example:"9"`
	OverRedacted    bool   `json:"over_redacted,omitempty" doc:"Says its writer has seen that a text it replaces was redacted, and that the new text holds none of the redacted words (409 text_redacted without it)"`
	SummaryFields
}

// SummaryView is a ticket's summary.
type SummaryView struct {
	Goal             string        `json:"goal" format:"markdown" example:"Order totals follow the decided rule for discount codes with gift cards."`
	Status           string        `json:"status" format:"markdown" example:"F3 fixed in 9c41e7a; CI running."`
	StatusConfidence string        `json:"status_confidence,omitempty" enum:"verified,inferred,assumed" doc:"The status's confidence tag; absent when untagged"`
	StatusEvidence   []EvidenceRef `json:"status_evidence" doc:"The status's evidence; in the current-state view at most 3, the rest counted under omitted"`
	NextStep         string        `json:"next_step" format:"markdown" example:"When CI passes, resolve F3 and move to in-review."`
	Notes            string        `json:"notes" format:"markdown" doc:"In the current-state view cut to 400 characters, marked truncated"`
	Version          int64         `json:"version" doc:"The summary's own version, which summary.update and a move's summary edit send as expected_version" example:"10"`
	// Edited is the last edit; absent until the first, so a ticket created
	// without a summary shows none.
	Edited *Changed `json:"edited,omitempty" doc:"The last edit: when, its event and its editor; absent until the first"`
	// Behind is set once the summary has not reflected a change for 30
	// minutes (design 7.1; slice 2a plan, ruling 4). The current-state view
	// gives it under flags instead.
	Behind    *SummaryBehind `json:"behind,omitempty" doc:"The summary is behind: a change it does not reflect is 30 minutes old"`
	Truncated bool           `json:"truncated,omitempty" doc:"Notes or evidence were cut; summary.get returns the summary whole"`
}

// SummaryBehind says why a summary is behind (design 7.1; slice 2a plan,
// ruling 4): the first state change, or status, evidence or hand-off
// entry, after its last edit. 30 minutes after it the summary is behind;
// an edit clears it.
type SummaryBehind struct {
	Since int64  `json:"since" doc:"When the first change the summary does not reflect was made, in UTC milliseconds"`
	Cause string `json:"cause" enum:"transition,status,evidence,handoff" doc:"That change: a state change, or a status, evidence or hand-off entry"`
	Seq   int64  `json:"seq" doc:"That change's event"`
}

// summary.get

// SummaryGetIn reads a ticket's summary, whole.
type SummaryGetIn struct {
	Key string `path:"key" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
}

// SummaryGetOut is the summary, whole, with its version, its last editor and
// whether it is behind.
type SummaryGetOut struct {
	Ticket  string      `json:"ticket" example:"PA-7"`
	Summary SummaryView `json:"summary"`
	AsOfSeq int64       `json:"as_of_seq" doc:"The workspace's sequence number the read saw"`
	// Refs are the attachments its text and evidence cite, as
	// attachment_ref records them (ruling 34).
	Refs []AttachmentInfo `json:"refs,omitempty" doc:"The attachments its text and evidence cite"`
}

// summary.update

// SummaryUpdateIn edits a ticket's summary in place. An edit that changes
// nothing records nothing (unchanged). An agent's edit of a ticket in an
// active state records the lease, which slice 3 enforces, as a pending
// guard.
type SummaryUpdateIn struct {
	Key  string `path:"key" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	Body SummaryUpdateBody
}

// SummaryUpdateBody names the summary's version and only what changes.
type SummaryUpdateBody struct {
	IdempotencyKey  string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once" example:"PA-7:summary:f3-fixed"`
	ExpectedVersion *int64 `json:"expected_version,omitempty" minimum:"1" doc:"The summary's version as last read; required (428 without it)" example:"9"`
	OverRedacted    bool   `json:"over_redacted,omitempty" doc:"Says its writer has seen that a text it replaces was redacted, and that the new text holds none of the redacted words (409 text_redacted without it)"`
	SummaryFields
}

// SummaryUpdateOut acknowledges the edit (at most 200 bytes).
type SummaryUpdateOut struct {
	Summary SummaryRef `json:"summary"`
	// PendingGuards lists the guards that passed only because the slice
	// that enforces them has not arrived: lease, on an agent's edit of an
	// active ticket. The event records them too.
	PendingGuards []string `json:"pending_guards,omitempty" doc:"Guards passed as pending; the event records them"`
	// Unchanged says the edit changed nothing, so nothing was recorded and
	// event_seq is 0.
	Unchanged bool `json:"unchanged,omitempty" doc:"Nothing changed, so nothing was recorded"`
	// Warnings never refuse unless the workspace's agent_checks is refuse:
	// ask_as_question, under the field that asks, for an agent's summary
	// that asks a person (R297).
	Warnings []problem.Violation `json:"warnings,omitempty" doc:"What was kept but is worth a look: ask_as_question, under each field that asks a person (an @handle of a person, or you on a person's ticket), gives the command that asks where people answer: a question with its addressee, a decision for choices, a decision with a default and a deadline for unless told otherwise, or an answer to that person's open question; unknown_mention, under each changed field whose @handles name no member of the workspace, which stay text; working_unheld, for an agent's edit on a backlog or ready ticket it holds no claim on, says to claim it if it is working on it, and rides outside the reply budget"`
	EventSeq int64               `json:"event_seq"`
}

// SummaryRef names a summary's version in an acknowledgement.
type SummaryRef struct {
	Version int64 `json:"version" example:"10"`
}
