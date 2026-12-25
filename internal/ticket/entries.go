package ticket

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"sync/atomic"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/workflow"
)

// The way between tickets and entries (slice 2a plan, section 10's fixed
// interfaces). The entry package imports this one, never the reverse
// (its ruling 8): entry calls LoadRef, ReadRef and Touch, and this package
// reads what the entries say through the EntrySource that entry's
// Module().Provide registers with UseEntries. internal/app refuses to start
// without one (ruling R33), so the guards that read entries never pass for
// want of a source.

// Ref is a ticket as the entry operations need it: its id and key, its
// state and that state's category, its workspace, its version, and the
// sequence number of the event that moved it into its state. In a move,
// LeftSeq is the event that had moved it into the state it leaves, whose
// close a reopen undoes (slice 2c plan, section 2; F1).
type Ref struct {
	ID, Key, Type, State, Category string
	// Label is its state's label in its own workflow, "" without one.
	Label                        string
	WS, Version, StateEnteredSeq int64
	LeftSeq                      int64
	// ByReview is the review a move approved by review passed on: the
	// approval wait it closes is satisfied, naming it (BAT-249).
	ByReview string
}

// StateLabel is the words a refusal names its state by, as the config's
// StateLabel gives them.
func (r *Ref) StateLabel() string { return cmp.Or(r.Label, r.State) }

// Stands is where the ticket stands, as a refusal says it: "PA-1 is Won't
// fix, a closed state".
func (r *Ref) Stands() string {
	return fmt.Sprintf("%s is %s, a %s state", r.Key, r.StateLabel(), r.Category)
}

// LoadRef reads the ticket a key names in the command's workspace, under
// the lock. An unknown key is the 404 of an unknown key.
func LoadRef(c *core.Cmd, key string) (*Ref, error) {
	return ReadRef(c.Ctx, c.Q, c.WS, key)
}

// ReadRef reads the ticket a key names in workspace ws, for a read, with
// its state's category in its own workflow (guard ref_reads_own_workflow).
// An unknown key, and a key naming another workspace (R246), is the 404
// of an unknown key.
func ReadRef(ctx context.Context, q store.Queryer, ws int64, key string) (*Ref, error) {
	prefix, number, ok := core.SplitTicketKey(key)
	if !ok {
		return nil, problem.NotFound("Ticket " + key)
	}
	r := &Ref{Key: key, WS: ws}
	var cfg string
	err := q.QueryRowContext(ctx, `SELECT t.id, t.type, t.state, t.version, t.state_entered_seq, w.config FROM ticket t
		JOIN workspace w ON w.id = t.workspace_id WHERE t.workspace_id = ? AND t.number = ? AND w.key = ?`, ws, number, prefix).
		Scan(&r.ID, &r.Type, &r.State, &r.Version, &r.StateEnteredSeq, &cfg)
	if store.IsNoRows(err) {
		return nil, problem.NotFound("Ticket " + key)
	}
	if err != nil {
		return nil, err
	}
	var c workflow.Config
	if err := json.Unmarshal([]byte(cfg), &c); err != nil {
		return nil, fmt.Errorf("workspace %d: config: %w", ws, err)
	}
	// The state's category is the ticket's own workflow's: an arc's in
	// the arc workflow (R221).
	own := &c
	if !guardRefOwnWorkflow.Off() {
		own = c.ForType(r.Type)
	}
	if s, ok := own.StateByName(r.State); ok {
		r.Category, r.Label = s.Category, s.Label
	}
	return r, nil
}

// Touch records that the event seq changed a ticket through one of its
// entries: it raises the ticket's updated_seq, outside its version (E3), so
// a changed_since_seq scan finds it. With signal (a status, evidence or
// hand-off entry) it also sets unsummarised_since, unless already set, so
// the summary is behind 30 minutes later (design 7.1; slice 2a plan,
// ruling 4).
func Touch(c *core.Cmd, ticketID string, seq int64, signal bool) error {
	bump := !guardEntriesBump.Off()
	signal = signal && !guardSummaryBehind.Off()
	switch {
	case signal && bump:
		_, err := c.Q.ExecContext(c.Ctx, `UPDATE ticket SET updated_seq = ?,
			unsummarised_seq = CASE WHEN unsummarised_since IS NULL THEN ? ELSE unsummarised_seq END,
			unsummarised_since = COALESCE(unsummarised_since, ?) WHERE workspace_id = ? AND id = ?`,
			seq, seq, c.Now, c.WS, ticketID)
		return err
	case signal:
		_, err := c.Q.ExecContext(c.Ctx, `UPDATE ticket SET
			unsummarised_seq = CASE WHEN unsummarised_since IS NULL THEN ? ELSE unsummarised_seq END,
			unsummarised_since = COALESCE(unsummarised_since, ?) WHERE workspace_id = ? AND id = ?`,
			seq, c.Now, c.WS, ticketID)
		return err
	case bump:
		_, err := c.Q.ExecContext(c.Ctx, "UPDATE ticket SET updated_seq = ? WHERE workspace_id = ? AND id = ?", seq, c.WS, ticketID)
		return err
	}
	return nil
}

// EntryFacts are what a ticket's entries tell the workflow's guards (slice
// 2a plan, section 4).
type EntryFacts struct {
	// Findings are the ticket's open findings, most severe first by the
	// config's severities, then oldest first.
	Findings []OpenEntry
	// Questions are its open questions, oldest first.
	Questions []OpenEntry
	// HandoffSince is whether a current hand-off entry was appended after
	// the sequence number asked about: the ticket's state_entered_seq,
	// for requires_handoff (ruling 3).
	HandoffSince bool
	// SessionReview is the one review_by_other "session" passes on, by a
	// session that held no claim then (R305).
	SessionReview string
	// Review is the READY review entry review_by_other passes on, by an
	// actor that held no claim since the ticket's work began; the ticket
	// package finds it (reviewedByOther), "" when none qualifies.
	Review string
}

// OpenEntry is an open finding or question, as a blocked refusal lists it
// and its who_can names who may close it.
type OpenEntry struct {
	ID string
	// Number is a finding's number in its ticket (F1); Severity its
	// severity.
	Number, Severity string
	// Addressee is a question's: a handle, role:<label> or any_human.
	Addressee string
	// AuthorID, Author and AuthorKind are its author's actor id,
	// handle and kind.
	AuthorID, Author, AuthorKind string
	// Seq is the event that appended it.
	Seq int64
}

// EntrySource is how this package reads a ticket's entries.
type EntrySource interface {
	// Facts are what the entries tell the guards, as of a command or a
	// read; sinceSeq is the ticket's state_entered_seq.
	Facts(ctx context.Context, q store.Queryer, ws int64, ticketID string, sinceSeq int64) (EntryFacts, error)
	// Current is the current-state view's entry parts, with the collapse
	// rules applied as of now (UTC milliseconds).
	Current(ctx context.Context, q store.Queryer, ws int64, ticketID string, now int64) (api.CurrentEntries, error)
}

// QuestionsClosing is what the entry source gives besides EntrySource: a
// move into a done or closed state closes the ticket's open questions with
// it, recording the move's seq, and with reopen a move out of one opens
// again those that close closed (R209, BAT-54).
type QuestionsClosing interface {
	CloseQuestions(c *core.Cmd, t *Ref, reopen bool) error
}

var entrySource atomic.Pointer[EntrySource]

// UseEntries registers the entry source: entry's Module().Provide calls it.
// A nil source removes it. This package's tests keep made-up facts.
func UseEntries(s EntrySource) {
	if s == nil {
		entrySource.Store(nil)
		return
	}
	entrySource.Store(&s)
}

// Entries returns the registered entry source, or nil when there is none.
func Entries() EntrySource {
	p := entrySource.Load()
	if p == nil {
		return nil
	}
	return *p
}
