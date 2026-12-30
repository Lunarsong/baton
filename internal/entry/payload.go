package entry

import (
	"baton/internal/api"
	"baton/internal/template"
)

// The payloads of the entry events (appendix A10). Each event's object is
// the entry by its id (object_type "entry", object_id "e_…") and its
// ticket_ids name the entry's ticket; the payload carries the ticket's key
// too. Together the payloads rebuild every entry row, which the
// rows-against-events check does (check.go), and an entry's body and fields
// are byte-identical to its entry.appended payload's (E7's insert-only
// check, in internal/check).

// appendedPayload is entry.appended: the whole entry as appended (its body
// and fields never change, I13), the one entry it superseded, and an
// answer's question's state after it.
type appendedPayload struct {
	Ticket     string            `json:"ticket"`
	Type       string            `json:"type"`
	Body       string            `json:"body"`
	Fields     api.EntryFields   `json:"fields"`
	Confidence string            `json:"confidence,omitempty"`
	Evidence   []api.EvidenceRef `json:"evidence"`
	State      string            `json:"state"`
	Number     string            `json:"number,omitempty"`
	// Supersedes names the entry this one superseded: the previous current
	// status or hand-off, the current evidence of the same key, or a
	// correction's target.
	Supersedes string `json:"supersedes,omitempty"`
	// QuestionState is an answer's question's state after it: answered
	// when the answer closed it, else as it was.
	QuestionState string `json:"question_state,omitempty"`
	// Marks are the paths its body marks on a host, as stored, each with
	// its host and the path rules it passed (R209, BAT-29); lint_mark.list
	// reads them.
	Marks []api.HostMark `json:"marks,omitempty"`
	// Mentions are the handles of the members its body mentions (BAT-67),
	// in order: its event is addressed to them.
	Mentions []string `json:"mentions,omitempty"`
	// GoesTo are the handles of the coordinators a question that names no
	// one went to when it was asked (unnamed): its event is addressed to
	// them.
	GoesTo []string `json:"goes_to,omitempty"`
	// AsCoordinator marks an answer a coordinator gave for people, which
	// closed a question asked of any_human under the questions power.
	AsCoordinator bool `json:"as_coordinator,omitempty"`
	// Ref names the template version it was appended from (slice 4 plan,
	// section 2).
	template.Ref
}

// stateSetPayload is entry.state_set: the move, and what it needed.
type stateSetPayload struct {
	Ticket       string          `json:"ticket"`
	From         string          `json:"from"`
	To           string          `json:"to"`
	Resolution   *api.Resolution `json:"resolution,omitempty"`
	Reason       string          `json:"reason,omitempty"`
	SupersededBy string          `json:"superseded_by,omitempty"`
	Answer       string          `json:"answer,omitempty"`
	// ClosedSeq is, for a question closed with its ticket, the event of
	// the ticket's move (R209). It is a record: a reopen finds the
	// questions it opens by the seq of their closing event's row
	// (CloseQuestions), since a redaction may make this payload the marker.
	ClosedSeq int64 `json:"closed_seq,omitempty"`
	// GoesTo are, for a question that names no one open again, the
	// coordinators it goes to then, as entry.appended's.
	GoesTo []string `json:"goes_to,omitempty"`
	// AsCoordinator marks a question a coordinator marked answered for
	// people: one asked of any_human, under the questions power.
	AsCoordinator bool `json:"as_coordinator,omitempty"`
}
