package api

import "baton/internal/problem"

// arcs.move

// ArcsMoveIn moves up to 50 arcs of a workspace in one command, each as
// ticket.transition would move it alone: its own version, guards and
// rules, with the caller's own authority. A move refused alone is named in
// the reply with its reason, and the rest apply; when none applies the
// command is refused whole. An agent proposes it with proposal.create,
// for a person to approve, where a move along a human-only edge is not its
// own to make (BAT-D32).
type ArcsMoveIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Body ArcsMoveBody
}

// ProposalKey and ProposalBody make arcs.move proposable
// (registry.ProposalInput). skip is the approver's own input, left out of
// the hash as a connection's confirm is: an approval sends the moves as
// proposed and names in skip the moves it leaves out, so unticking only
// narrows what applies.
func (in *ArcsMoveIn) ProposalKey() string { return in.Body.Proposal }

func (in *ArcsMoveIn) ProposalBody() any {
	b := in.Body
	b.Proposal, b.IdempotencyKey, b.Skip = "", "", nil
	return b
}

// ArcsMoveBody is the moves, in the order they are made.
type ArcsMoveBody struct {
	IdempotencyKey string    `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	Moves          []ArcMove `json:"moves" minItems:"1" maxItems:"50" doc:"The moves, each an arc of this workspace named once, made in this order"`
	// Skip is an approval's: the keys of the proposed moves its approver
	// leaves out.
	Skip     []string `json:"skip,omitempty" lint:"identifier" maxItems:"49" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"With proposal: the keys of proposed moves the approver leaves out; each names one of the moves, and at least one move stays"`
	Proposal string   `json:"proposal,omitempty" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-P[1-9][0-9]{0,17}$" doc:"Approves this proposal: the moves must be the ones proposed (422 proposal_mismatch)" example:"PA-P7"`
}

// ArcMove is one arc's move.
type ArcMove struct {
	Key             string `json:"key" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The arc's key" example:"PA-7"`
	To              string `json:"to" lint:"text" minLength:"1" maxLength:"40" doc:"The target state" example:"to-shape"`
	ExpectedVersion int64  `json:"expected_version" minimum:"1" doc:"The arc's version as last read" example:"1"`
	Reason          string `json:"reason,omitempty" lint:"text" maxLength:"200" doc:"Required on edges with requires_reason, such as drop"`
}

// ArcsMoveOut says what became of each move, in the order sent.
type ArcsMoveOut struct {
	Moved   []ArcMoved       `json:"moved" doc:"The moves made, each arc's key, state and version after it"`
	Refused []ArcMoveRefused `json:"refused,omitempty" doc:"The moves refused, each with the code and detail ticket.transition would have answered alone"`
	Skipped []string         `json:"skipped,omitempty" doc:"The moves the approver left out"`
	// EventSeq is the last move's event.
	EventSeq int64 `json:"event_seq"`
	// Warnings never refuse: the moves are made (BAT-287).
	Warnings []problem.Violation `json:"warnings,omitempty" doc:"What was kept but is worth a look: wait_loop, as ticket.transition's, on moves[i].waits, when a project's move out of a closed state has tickets wait on each other for ever; focus_full, as ticket.transition's, on moves[i].focus, when the focus names its most arcs (50), so the arc is not placed"`
}

// ArcMoved is a move made.
type ArcMoved struct {
	Key     string `json:"key" example:"PA-7"`
	State   string `json:"state" example:"to-shape"`
	Version int64  `json:"version" example:"2"`
}

// ArcMoveOutcome is what an approval of arcs.move did of one move, which
// its proposal keeps: made, skipped (its approver unticked it) or refused
// (Code and Detail as ArcMoveRefused's), and From, the state the arc stood
// in when it was approved ("" for a key the workspace held no longer).
type ArcMoveOutcome struct {
	Key     string `json:"key"`
	Outcome string `json:"outcome"`
	From    string `json:"from,omitempty"`
	Code    string `json:"code,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

// The outcomes of an approved arcs.move's moves.
const (
	OutcomeMade    = "made"
	OutcomeSkipped = "skipped"
	OutcomeRefused = "refused"
)

// ArcMoveRefused is a move refused, with its reason.
type ArcMoveRefused struct {
	Key    string `json:"key" example:"PA-7"`
	Code   string `json:"code" example:"version_conflict"`
	Detail string `json:"detail" doc:"Why, cut to 200 characters"`
}
