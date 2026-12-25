// Package wait holds a ticket's waits (design 2, 5 and 7.5; appendix A5,
// E2; slice 2b plan, sections 3 and 10; slice 2c plan, sections 2 and 10):
// why a ticket cannot move, and who owes the next step. It is the wait
// table's only writer. A wait is of one of the seven kinds in Kinds:
// decision waits come with decisions and approval waits with the moves
// into and out of a state that awaits a human; the other five are added by
// hand, with a condition for an external wait and owed_by for an actor or
// a role wait. Who owes a ticket, decision, question or approval wait is
// read from its target, so the two never disagree; owed_to is the adder
// unless named.
//
// It imports internal/ticket, never the reverse: its Module's Provide
// registers the WaitSource through which the ticket package reads a
// ticket's open waits for no_open_waits and the board, cancels them when a
// move closes the ticket (I17), and tells it of every move (Moved).
// internal/app registers this module after ticket's and entry's, and
// refuses to start without the source.
package wait

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"

	"baton/internal/api"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

// The wait kinds (appendix A5), as workflow.WaitKinds lists them.
const (
	KindDecision = "decision"
	KindTicket   = "ticket"
	KindQuestion = "question"
	KindApproval = "approval"
	KindActor    = "actor"
	KindRole     = "role"
	KindExternal = "external"
)

// Kinds lists the kinds of wait this package writes. No CHECK constrains
// the column: the kinds live here.
var Kinds = []string{KindDecision, KindTicket, KindQuestion, KindApproval, KindActor, KindRole, KindExternal}

// The wait states (appendix E2).
const (
	StateOpen      = "open"
	StateSatisfied = "satisfied"
	StateCancelled = "cancelled"
)

// IDPrefix starts a wait's id (appendix F9's w_3).
const IDPrefix = "w"

// MaxOpen is the most open waits a ticket may have (appendix A5, C1): one
// more is 422 too_many_waits.
const MaxOpen = 20

// ReasonTicketClosed is the cancel reason of the waits a move into a done
// or closed state cancels (appendix A5).
const ReasonTicketClosed = "ticket closed"

// The events and object type of waits (appendix A10).
const (
	EventAdded     = "wait.added"
	EventSatisfied = "wait.satisfied"
	EventCancelled = "wait.cancelled"
	EventClosed    = "wait.closed"
	EventReopened  = "wait.reopened"
	ObjectType     = "wait"
)

// System is the actor of the approval waits migration 08006 gave the
// tickets already in a state that awaits a human. They have no wait.added
// and created_seq 0: a baseline, open at version 1, the checks replay from
// (P-05).
const System = "system"

var guardCloseCancels = guard.Declare("close_cancels_waits",
	"a move into a done or closed state leaves the ticket's open waits open, so a closed ticket still waits (I17)")

// Wait is one wait, as its row holds it.
type Wait struct {
	ID        string
	WS        int64
	TicketID  string
	TicketKey string
	Kind      string
	// Target is what the wait waits on: a decision's id for a decision
	// wait, a ticket's id for a ticket wait, a question's entry id, an
	// actor's id, a role's label, or an approval wait's state.
	Target string
	// Condition is an external wait's, as JSON.
	Condition string
	State     string
	Reason    string
	// OwedBy is an actor or a role wait's party (actor:<id> or
	// role:<label>); OwedTo the actor it is owed to, by id.
	OwedBy string
	OwedTo string
	// DueAt is when the wait falls due, in UTC milliseconds; nil for none.
	DueAt          *int64
	SatisfiedBySeq int64
	CancelReason   string
	ClosedAt       int64
	ClosedBy       string
	CreatedSeq     int64
	CreatedAt      int64
	CreatedBy      string
	Version        int64
}

// addedPayload is wait.added: the ticket, the kind and target as stored
// and as people name it (name, when it differs: a ticket's key, a handle,
// role:<label>), an external wait's condition, why, who owes it and to
// whom as stored (owed_by actor:<id>, role:<label> or any_human; owed_to
// an actor's id), and when it falls due. Together with the events that
// close and reopen it, it rebuilds the row (check.go). The object is the
// wait; ticket_ids names its ticket.
type addedPayload struct {
	Ticket    string             `json:"ticket"`
	Kind      string             `json:"kind"`
	Target    string             `json:"target"`
	Name      string             `json:"name,omitempty"`
	Condition *api.WaitCondition `json:"condition,omitempty"`
	Reason    string             `json:"reason,omitempty"`
	OwedBy    string             `json:"owed_by,omitempty"`
	OwedTo    string             `json:"owed_to,omitempty"`
	DueAt     *int64             `json:"due_at,omitempty"`
}

// closedPayload is wait.satisfied, wait.cancelled, wait.closed and
// wait.reopened: the ticket, the kind and target, the event that met the
// condition, and why it was cancelled, closed or reopened.
type closedPayload struct {
	Ticket         string `json:"ticket"`
	Kind           string `json:"kind"`
	Target         string `json:"target"`
	SatisfiedBySeq int64  `json:"satisfied_by_seq,omitempty"`
	// SatisfiedByReview names the review an approval by review passed on
	// (BAT-249).
	SatisfiedByReview string `json:"satisfied_by_review,omitempty"`
	// Entry names the entry a wait.closed closed it with, sent with
	// satisfies (BAT-49).
	Entry  string `json:"entry,omitempty"`
	Reason string `json:"reason,omitempty"`
	// AsCoordinator marks a wait a coordinator closed or cancelled for
	// people, or one its act for people closed (BAT-D39 C).
	AsCoordinator bool `json:"as_coordinator,omitempty"`
}

// Add opens a wait of kind on target for ticket t in command c, recording
// wait.added: refused on a done or closed ticket (422 ticket_closed), past
// MaxOpen open waits (422 too_many_waits), and, for a decision wait, when
// one is open on the same decision already (the unique index).
func Add(c *core.Cmd, t *ticket.Ref, kind, target string, due *int64) (*Wait, error) {
	// The callers check both rules at stage 10, every broken one at once;
	// these are the backstop.
	if t.Category == workflow.CategoryDone || t.Category == workflow.CategoryClosed {
		return nil, problem.TicketClosed(t.Stands() + ": a closed ticket waits on nothing.")
	}
	var open int
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT COUNT(*) FROM wait WHERE workspace_id = ? AND ticket_id = ? AND state = 'open'",
		c.WS, t.ID).Scan(&open); err != nil {
		return nil, err
	}
	if open >= MaxOpen {
		return nil, problem.TooManyWaits(fmt.Sprintf("%s already has %d open waits, the most a ticket may have.", t.Key, open))
	}
	w := &Wait{WS: c.WS, TicketID: t.ID, TicketKey: t.Key, Kind: kind, Target: target, State: StateOpen, DueAt: due}
	if err := insert(c, w, "", nil); err != nil {
		return nil, err
	}
	return w, nil
}

// insert records a new open wait: wait.added, with the audience given and
// the wait's own parties, and its row; then it raises its ticket's
// updated_seq. It sets the wait's id, created_seq and version.
func insert(c *core.Cmd, w *Wait, name string, audience []string) error {
	w.ID, w.State, w.Version = clock.NewID(IDPrefix), StateOpen, 1
	pl := addedPayload{Ticket: w.TicketKey, Kind: w.Kind, Target: w.Target, Reason: w.Reason, OwedBy: w.OwedBy, OwedTo: w.OwedTo, DueAt: w.DueAt}
	if name != w.Target {
		pl.Name = name
	}
	if w.Condition != "" {
		var cond api.WaitCondition
		if err := json.Unmarshal([]byte(w.Condition), &cond); err != nil {
			return fmt.Errorf("wait condition: %w", err)
		}
		pl.Condition = &cond
	}
	seq, err := c.Emit(core.EventIn{Type: EventAdded, ObjectType: ObjectType, ObjectID: w.ID, VersionAfter: 1, TicketIDs: []string{w.TicketID},
		Payload: pl, Audience: withParties(audience, w)})
	if err != nil {
		return err
	}
	by := c.Actor.ID
	if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO wait (id, workspace_id, ticket_id, kind, target, condition, reason, owed_by, owed_to,
		state, due_at, created_seq, version, created_at, created_by, updated_at, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'open', ?, ?, 1, ?, ?, ?, ?)`,
		w.ID, c.WS, w.TicketID, w.Kind, w.Target, nullable(w.Condition), nullable(w.Reason), nullable(w.OwedBy), nullable(w.OwedTo),
		nullableInt(w.DueAt), seq, c.Now, by, c.Now, by); err != nil {
		return err
	}
	w.CreatedSeq, w.CreatedBy = seq, by
	return ticket.Touch(c, w.TicketID, seq, false)
}

// Satisfy closes every open wait of kind on target in command c, its
// condition met, recording wait.satisfied for each, and returns them. The
// event that met the condition is the target's latest event in the
// command's stream: the answer the command recorded just before.
func Satisfy(c *core.Cmd, kind, target string) ([]Wait, error) {
	list, err := openOn(c.Ctx, c.Q, c.WS, kind, target, nil)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	var by int64
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT COALESCE(MAX(seq), 0) FROM event WHERE workspace_id = ? AND object_id = ?",
		c.WS, target).Scan(&by); err != nil {
		return nil, err
	}
	if err := satisfyAll(c, list, by); err != nil {
		return nil, err
	}
	return list, nil
}

// SatisfyBy closes every open wait of kind on target in command c,
// satisfied by the event seq the command recorded, recording
// wait.satisfied for each, and returns them: a question's answer, whose
// event is the answer's own entry, satisfies its question's waits so.
func SatisfyBy(c *core.Cmd, kind, target string, seq int64) ([]Wait, error) {
	list, err := openOn(c.Ctx, c.Q, c.WS, kind, target, nil)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	if err := satisfyAll(c, list, seq); err != nil {
		return nil, err
	}
	return list, nil
}

// satisfyAll closes each open wait of list as satisfied by the event by,
// recording wait.satisfied for each.
func satisfyAll(c *core.Cmd, list []Wait, by int64) error {
	for i := range list {
		w := &list[i]
		if err := closeWait(c, w, EventSatisfied, closedPayload{Ticket: w.TicketKey, Kind: w.Kind, Target: w.Target, SatisfiedBySeq: by}); err != nil {
			return err
		}
	}
	return nil
}

// Cancel cancels the open waits of kind on target in command c, those of
// the tickets named or every one when ticketIDs is nil, recording
// wait.cancelled with the reason for each; then it calls the functions
// OnCancelled registered for the kind, in the same command.
func Cancel(c *core.Cmd, kind, target string, ticketIDs []string, reason string) ([]Wait, error) {
	if ticketIDs != nil && len(ticketIDs) == 0 {
		return nil, nil
	}
	list, err := openOn(c.Ctx, c.Q, c.WS, kind, target, ticketIDs)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	for i := range list {
		w := &list[i]
		if err := closeWait(c, w, EventCancelled, closedPayload{Ticket: w.TicketKey, Kind: w.Kind, Target: w.Target, Reason: reason}); err != nil {
			return nil, err
		}
	}
	for _, fn := range onCancelled(kind) {
		if err := fn(c, list, reason); err != nil {
			return nil, err
		}
	}
	return list, nil
}

// closeWait closes an open wait, recording typ: wait.satisfied (its
// condition met by the event pl names), wait.cancelled (with pl's reason)
// or wait.closed (by hand, satisfied by its own event, with pl's optional
// reason or entry), addressed to whom it is owed; then it raises its ticket's
// updated_seq.
func closeWait(c *core.Cmd, w *Wait, typ string, pl closedPayload) error {
	state, cancelReason := StateSatisfied, ""
	if typ == EventCancelled {
		state, cancelReason = StateCancelled, pl.Reason
	}
	pl.AsCoordinator = c.ActedForPeople()
	seq, err := c.Emit(core.EventIn{Type: typ, ObjectType: ObjectType, ObjectID: w.ID, VersionAfter: w.Version + 1,
		TicketIDs: []string{w.TicketID}, Payload: pl, Audience: owedTo(w)})
	if err != nil {
		return err
	}
	by := pl.SatisfiedBySeq
	if typ == EventClosed {
		by = seq
	}
	actor := c.Actor.ID
	res, err := c.Q.ExecContext(c.Ctx, `UPDATE wait SET state = ?, satisfied_by_seq = ?, cancel_reason = ?, closed_at = ?, closed_by = ?,
		version = version + 1, updated_at = ?, updated_by = ? WHERE workspace_id = ? AND id = ? AND state = 'open' AND version = ?`,
		state, nullableSeq(by), nullable(cancelReason), c.Now, actor, c.Now, actor, c.WS, w.ID, w.Version)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return fmt.Errorf("wait %s: the conditional update changed %d rows under the lock", w.ID, n)
	}
	w.State, w.ClosedAt, w.ClosedBy, w.Version, w.SatisfiedBySeq, w.CancelReason = state, c.Now, actor, w.Version+1, by, cancelReason
	if err := ticket.Touch(c, w.TicketID, seq, false); err != nil {
		return err
	}
	if typ == EventCancelled && pl.Reason == ReasonTicketClosed {
		// The ticket's own close: nothing is unblocked.
		return nil
	}
	// A wait that held back an approval by review lets it through
	// (BAT-249); the approval wait is closed by the approve move itself.
	if w.Kind != KindApproval {
		if err := ticket.ApproveByReviewOnWait(c, w.TicketKey); err != nil {
			return err
		}
	}
	return lastClosed(c, w)
}

// owedTo is a closing or reopening event's audience: the actor the wait is
// owed to (slice 2c plan, ruling 31).
func owedTo(w *Wait) []string {
	if w.OwedTo == "" {
		return nil
	}
	return []string{core.AudienceActor + w.OwedTo}
}

// withParties adds a new wait's parties to an audience: the party its
// row stores as owing it, and the actor it is owed to.
func withParties(audience []string, w *Wait) []string {
	out := append([]string(nil), audience...)
	if w.OwedBy != "" {
		out = append(out, w.OwedBy)
	}
	return append(out, owedTo(w)...)
}

const columns = `w.id, w.workspace_id, w.ticket_id, w.kind, w.target, COALESCE(w.condition, ''), w.state, COALESCE(w.reason, ''),
	COALESCE(w.owed_by, ''), COALESCE(w.owed_to, ''), w.due_at, COALESCE(w.satisfied_by_seq, 0), COALESCE(w.cancel_reason, ''),
	COALESCE(w.closed_at, 0), COALESCE(w.closed_by, ''), w.created_seq, w.created_at, w.created_by, w.version, t.number, ws.key`

func scan(sc interface{ Scan(...any) error }) (*Wait, error) {
	w := &Wait{}
	var due sql.NullInt64
	var number int64
	var wsKey string
	if err := sc.Scan(&w.ID, &w.WS, &w.TicketID, &w.Kind, &w.Target, &w.Condition, &w.State, &w.Reason, &w.OwedBy, &w.OwedTo, &due,
		&w.SatisfiedBySeq, &w.CancelReason, &w.ClosedAt, &w.ClosedBy, &w.CreatedSeq, &w.CreatedAt, &w.CreatedBy, &w.Version, &number, &wsKey); err != nil {
		return nil, err
	}
	if due.Valid {
		d := due.Int64
		w.DueAt = &d
	}
	w.TicketKey = fmt.Sprintf("%s-%d", wsKey, number)
	return w, nil
}

const from = ` FROM wait w JOIN ticket t ON t.workspace_id = w.workspace_id AND t.id = w.ticket_id
	JOIN workspace ws ON ws.id = w.workspace_id`

// openOn lists the open waits of kind on target, of the tickets named or
// every one when ticketIDs is nil, by ticket number.
func openOn(ctx context.Context, q store.Queryer, ws int64, kind, target string, ticketIDs []string) ([]Wait, error) {
	query := "SELECT " + columns + from + " WHERE w.workspace_id = ? AND w.kind = ? AND w.target = ? AND w.state = 'open'"
	args := []any{ws, kind, target}
	if ticketIDs != nil {
		query += " AND w.ticket_id IN (" + placeholders(len(ticketIDs)) + ")"
		for _, id := range ticketIDs {
			args = append(args, id)
		}
	}
	// + keeps SQLite on the waits: to have them by number it would walk the
	// workspace's every ticket.
	return list(ctx, q, query+" ORDER BY +t.number, w.created_seq", args...)
}

func list(ctx context.Context, q store.Queryer, query string, args ...any) ([]Wait, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Wait
	for rows.Next() {
		w, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *w)
	}
	return out, rows.Err()
}

// OpenOn lists the open waits of kind on target, by ticket number: what a
// decision blocks.
func OpenOn(ctx context.Context, q store.Queryer, ws int64, kind, target string) ([]Wait, error) {
	return openOn(ctx, q, ws, kind, target, nil)
}

// OpenOnTargets lists the open waits of kind on any of targets, each
// target's by ticket number, as OpenOn has them.
func OpenOnTargets(ctx context.Context, q store.Queryer, ws int64, kind string, targets []string) ([]Wait, error) {
	var out []Wait
	// + for the reason openOn gives.
	err := store.EachIn(ctx, q, "SELECT "+columns+from+` WHERE w.workspace_id = ? AND w.kind = ? AND w.state = 'open' AND w.target IN (?...)
		ORDER BY +t.number, w.created_seq`, []any{ws, kind}, targets, func(rows *sql.Rows) error {
		w, err := scan(rows)
		if err == nil {
			out = append(out, *w)
		}
		return err
	})
	return out, err
}

// OfTicket lists a ticket's waits of kind, open or closed, oldest first.
func OfTicket(ctx context.Context, q store.Queryer, ws int64, ticketID, kind string) ([]Wait, error) {
	return list(ctx, q, "SELECT "+columns+from+" WHERE w.workspace_id = ? AND w.ticket_id = ? AND w.kind = ? ORDER BY w.created_seq",
		ws, ticketID, kind)
}

// OfTarget lists every wait of kind on target, open or closed, oldest
// first.
func OfTarget(ctx context.Context, q store.Queryer, ws int64, kind, target string) ([]Wait, error) {
	return list(ctx, q, "SELECT "+columns+from+" WHERE w.workspace_id = ? AND w.kind = ? AND w.target = ? ORDER BY w.created_seq",
		ws, kind, target)
}

var (
	cancelledMu sync.Mutex
	cancelled   = map[string][]func(c *core.Cmd, w []Wait, reason string) error{}
)

// OnCancelled registers fn to run, in the cancelling command, after waits
// of kind are cancelled: the decision package's, which makes a decision
// moot when the last ticket it blocked closes (appendix A6).
func OnCancelled(kind string, fn func(c *core.Cmd, w []Wait, reason string) error) {
	cancelledMu.Lock()
	defer cancelledMu.Unlock()
	cancelled[kind] = append(cancelled[kind], fn)
}

// onCancelled returns the functions registered for kind.
func onCancelled(kind string) []func(c *core.Cmd, w []Wait, reason string) error {
	cancelledMu.Lock()
	defer cancelledMu.Unlock()
	return append([]func(c *core.Cmd, w []Wait, reason string) error(nil), cancelled[kind]...)
}

// Owing says, for a kind of wait, what each open wait's target is called
// and who owes the next step, read where the target lives: a decision
// wait's from its decision (the decision package registers it), so the two
// never disagree.
type Owing func(ctx context.Context, q store.Queryer, ws int64, targets []string) (map[string]Named, error)

// Named is a wait's target as a refusal names it, and who owes it.
type Named struct {
	// Name is the target as people call it: a decision's key.
	Name string
	// Label is the state an approval wait is in as words name it, where
	// Name is its key; "" for another kind.
	Label string
	// arc is the arc workflow's config, which an arc's wait is read by.
	arc *workflow.Config
	// By names the party that owes the next step: a handle, role:<label>
	// or any_human, and the actors now able to give it.
	By OwedBy
	// Parties names every party that owes it, where By names the first:
	// each assignee of a ticket wait's target, each role an approval
	// wait's approving edges name. Empty means By.Party alone.
	Parties []string
	// HumanOnly says only a person can give what is owed: blocked_on=human
	// (design 10.1; P-23).
	HumanOnly bool
	// May is the party that may give it, whoever owes it: any_human for an
	// approval whose approving edge names no roles, owed by whoever sent
	// the ticket for approval (R406); arcs_approvers for an arc's plan or
	// outcome, owed by whoever asked for the plan (BAT-245). "" where only
	// those who owe it may.
	May string
	// AskedBy is who asked for the plan of an arc whose approval is owed
	// by them, or by the person an agent asked for: whoever pressed Shape
	// this, by handle. "" for any other wait.
	AskedBy string
	// Shared is an approval wait's shares (R406 part 4): those shared
	// with to approve are among Parties.
	Shared []apShare
}

// OwedBy is who owes a wait (appendix A5): the addressee and the
// actors who may now answer, at most five. Parties names everyone a
// decision asks when it asks more than one (R406), Party first; Named's
// Parties, which owing reads, is apart from it.
type OwedBy struct {
	Party   string   `json:"party"`
	Actors  []string `json:"actors,omitempty"`
	Parties []string `json:"parties,omitempty"`
}

var (
	owingMu sync.Mutex
	owing   = map[string]Owing{}
)

// OwedFor registers how a kind's waits name their target and who owes
// them. Registering a kind again replaces its function.
func OwedFor(kind string, fn Owing) {
	owingMu.Lock()
	defer owingMu.Unlock()
	owing[kind] = fn
}

func owingOf(kind string) Owing {
	owingMu.Lock()
	defer owingMu.Unlock()
	return owing[kind]
}

// Module returns the package's plug-in for internal/app. Its Provide
// registers the ticket package's wait source, who owes each kind this
// package resolves itself and their target resolvers; its Bind binds the
// wait operations.
func Module() deps.Module {
	return deps.Module{Name: "wait", Provide: func(*deps.Deps) {
		ticket.UseWaits(source{})
		OwedFor(KindTicket, owingTicket)
		OwedFor(KindApproval, owingApproval)
		OwedFor(KindActor, owingActor)
		OwedFor(KindRole, owingRole)
		OwedFor(KindExternal, owingExternal)
		for _, k := range []string{KindDecision, KindApproval} {
			TargetFor(k, reserved(k))
		}
		for _, k := range []string{KindTicket, KindActor, KindRole, KindExternal} {
			TargetFor(k, ownTarget)
		}
	}, Bind: bind, Checks: Checks()}
}

// reserved is the target resolver of a kind wait.add never adds: decision
// and approval waits come with their own operations.
func reserved(kind string) func(c *core.Cmd, target string) (string, error) {
	return func(*core.Cmd, string) (string, error) {
		return "", problem.ReservedWaitKind(fmt.Sprintf("%s waits are added by their own operations, never by wait.add.", kind), "")
	}
}

// ownTarget is the target resolver of the kinds this package resolves
// itself, in wait.add's Load: it takes the target as given.
func ownTarget(_ *core.Cmd, target string) (string, error) { return target, nil }

// Resolvable reports whether every kind in Kinds has its OwedFor and its
// target resolver registered: internal/app refuses to start otherwise
// (slice 2c plan, section 4; R33).
func Resolvable() []string {
	var missing []string
	for _, k := range Kinds {
		if owingOf(k) == nil {
			missing = append(missing, k+" (who owes it)")
		}
		if TargetOf(k) == nil {
			missing = append(missing, k+" (its target)")
		}
	}
	return missing
}

// source is the ticket package's way into the waits.
type source struct{}

// Open lists a ticket's open waits, oldest first, each naming its target
// and who owes it.
func (source) Open(ctx context.Context, q store.Queryer, ws int64, ticketID string) ([]workflow.Wait, error) {
	ws0, err := list(ctx, q, "SELECT "+columns+from+" WHERE w.workspace_id = ? AND w.ticket_id = ? AND w.state = 'open' ORDER BY w.created_seq, w.id",
		ws, ticketID)
	if err != nil {
		return nil, err
	}
	named, err := resolve(ctx, q, ws, ws0)
	if err != nil {
		return nil, err
	}
	out := make([]workflow.Wait, 0, len(ws0))
	for _, w := range ws0 {
		n := named[w.ID]
		x := workflow.Wait{ID: w.ID, Kind: w.Kind, Target: n.Name, Since: w.CreatedSeq, OwedBy: n.By}
		if x.Target == "" && w.Kind == KindExternal {
			if cond := conditionOf(w.Condition); cond != nil {
				x.Target = cond.Ref
			}
		}
		out = append(out, x)
	}
	return out, nil
}

// Counts gives each ticket named its count of open waits and its first
// open wait, the oldest, in words: its kind and its target as people name
// it, cut to 40 characters.
func (source) Counts(ctx context.Context, q store.Queryer, ws int64, ticketIDs []string) (map[string]api.CardWait, error) {
	out := map[string]api.CardWait{}
	if len(ticketIDs) == 0 {
		return out, nil
	}
	args := []any{ws}
	for _, id := range ticketIDs {
		args = append(args, id)
	}
	open, err := list(ctx, q, "SELECT "+columns+from+" WHERE w.workspace_id = ? AND w.state = 'open' AND w.ticket_id IN ("+
		placeholders(len(ticketIDs))+") ORDER BY w.ticket_id, w.created_seq, w.id", args...)
	if err != nil {
		return nil, err
	}
	var firsts []Wait
	for _, w := range open {
		cw := out[w.TicketID]
		if cw.Open == 0 {
			firsts = append(firsts, w)
		}
		cw.Open++
		out[w.TicketID] = cw
	}
	named, err := resolve(ctx, q, ws, firsts)
	if err != nil {
		return nil, err
	}
	for _, w := range firsts {
		cw := out[w.TicketID]
		cw.Kind, cw.Target = w.Kind, nameOf(w, named[w.ID])
		cw.Target, cw.Truncated = cutRunes(cw.Target, api.WaitTargetCut)
		out[w.TicketID] = cw
	}
	return out, nil
}

// nameOf is what a wait waits on, as people name it: its target's name, or
// an external wait's condition's reference.
func nameOf(w Wait, n Named) string {
	if w.Kind == KindExternal {
		if cond := conditionOf(w.Condition); cond != nil {
			return cond.Ref
		}
	}
	if n.Name != "" {
		return n.Name
	}
	return w.Target
}

// cutRunes cuts s to at most n characters, saying whether it cut.
func cutRunes(s string, n int) (string, bool) {
	i := 0
	for j := range s {
		if i == n {
			return s[:j], true
		}
		i++
	}
	return s, false
}

// CloseTicket cancels a ticket's open waits in a move that closes it (I17),
// each recorded as wait.cancelled with the reason "ticket closed"; a
// decision losing its last open wait so becomes moot.
func (source) CloseTicket(c *core.Cmd, t *ticket.Ref) error {
	if guardCloseCancels.Off() {
		return nil
	}
	open, err := list(c.Ctx, c.Q, "SELECT "+columns+from+" WHERE w.workspace_id = ? AND w.ticket_id = ? AND w.state = 'open' ORDER BY w.created_seq",
		c.WS, t.ID)
	if err != nil {
		return err
	}
	type key struct{ kind, target string }
	var order []key
	seen := map[key]bool{}
	for _, w := range open {
		k := key{w.Kind, w.Target}
		if !seen[k] {
			seen[k] = true
			order = append(order, k)
		}
	}
	for _, k := range order {
		if _, err := Cancel(c, k.kind, k.target, []string{t.ID}, ReasonTicketClosed); err != nil {
			return err
		}
	}
	return nil
}

func placeholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat("?, ", n), ", ")
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullableSeq(n int64) any {
	if n == 0 {
		return nil
	}
	return n
}

func nullableInt(p *int64) any {
	if p == nil {
		return nil
	}
	return *p
}

var (
	targetsMu sync.Mutex
	targets   = map[string]func(c *core.Cmd, target string) (name string, err error){}
)

// TargetFor registers how a kind's target is checked when a wait is added,
// and returns it as the row stores it: the entry package's for question
// waits accepts an open, addressed question of the workspace, by its
// entry id, and refuses any other (422 invalid_reference). A kind this
// package resolves itself registers ownTarget, and decision and approval
// waits a refusal. Registering a kind again replaces its function.
func TargetFor(kind string, fn func(c *core.Cmd, target string) (name string, err error)) {
	targetsMu.Lock()
	defer targetsMu.Unlock()
	targets[kind] = fn
}

// TargetOf returns the function registered for kind, or nil.
func TargetOf(kind string) func(c *core.Cmd, target string) (name string, err error) {
	targetsMu.Lock()
	defer targetsMu.Unlock()
	return targets[kind]
}

// Current is the current-state view's waits block (appendix C1; slice 2c
// plan, section 5): at most api.WaitViewRows open waits, those of the
// kinds first names first (the next forward edge's no_open_waits), then
// the oldest; each target cut to 40 characters, an external wait's
// condition to 100 characters in all, the reference cut first, and any
// other wait's reason to 40; who owes it as its party, without its actors;
// whom it is owed to; since when; and the count of them all. It is never
// cut, and stays within 1,500 bytes: a reason cut to 40 keeps a row within
// an external wait's.
func (source) Current(ctx context.Context, q store.Queryer, ws int64, ticketID string, first []string) (api.CurrentWaits, error) {
	open, err := list(ctx, q, "SELECT "+columns+from+" WHERE w.workspace_id = ? AND w.ticket_id = ? AND w.state = 'open' ORDER BY w.created_seq, w.id",
		ws, ticketID)
	if err != nil {
		return api.CurrentWaits{}, err
	}
	out := api.CurrentWaits{Waits: []api.WaitBrief{}, Count: len(open)}
	sort.SliceStable(open, func(i, j int) bool { return contains(first, open[i].Kind) && !contains(first, open[j].Kind) })
	if len(open) > api.WaitViewRows {
		open = open[:api.WaitViewRows]
	}
	named, err := resolve(ctx, q, ws, open)
	if err != nil {
		return api.CurrentWaits{}, err
	}
	for i := range open {
		w := &open[i]
		n := named[w.ID]
		b := api.WaitBrief{ID: w.ID, Kind: w.Kind, Target: nameOf(*w, n), OwedBy: n.By.Party, Since: w.CreatedAt}
		var cut bool
		if w.Kind != KindExternal {
			if b.Reason, cut = cutRunes(w.Reason, api.WaitReasonCut); cut {
				b.Truncated = true
			}
		}
		if w.Kind == KindExternal {
			b.Target = ""
			if cond := conditionOf(w.Condition); cond != nil {
				b.Condition = cond
				if CutCondition(cond, api.WaitConditionCut) {
					b.Truncated = true
				}
			}
		}
		if b.Target, cut = cutRunes(b.Target, api.WaitTargetCut); cut {
			b.Truncated = true
		}
		if b.OwedTo, err = handleOf(ctx, q, w.OwedTo); err != nil {
			return api.CurrentWaits{}, err
		}
		out.Waits = append(out.Waits, b)
	}
	return out, nil
}

// CutCondition cuts an external wait's condition to n characters in all,
// the reference first, then the event, then the status (ruling R150,
// CM-G2), reporting whether it cut.
func CutCondition(c *api.WaitCondition, n int) bool {
	count := func(s string) int { return len([]rune(s)) }
	over := count(c.Ref) + count(c.Event) + count(c.Status) - n
	if over <= 0 {
		return false
	}
	for _, s := range []*string{&c.Ref, &c.Event, &c.Status} {
		if over <= 0 {
			break
		}
		keep := count(*s) - over
		if keep < 0 {
			keep = 0
		}
		over -= count(*s) - keep
		*s, _ = cutRunes(*s, keep)
	}
	return true
}
