package wait

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

// Adding, closing with a move and reopening waits (slice 2c plan, sections
// 2 to 4): the fixed interfaces AddWith and Reopen, the ticket package's
// Moved hook, and AwaitsHumanOn, which config.change calls.

var (
	guardApprovalWait = guard.Declare("approval_wait",
		"a move into or out of a state that awaits a human opens and closes no approval wait")
	guardAwaitsHumanLeavesArcs = guard.Declare("awaits_human_leaves_arcs",
		"turning awaits_human on or off in the ticket workflow adds or cancels the approval waits of arcs in a state of that name")
	guardAwaitsHumanLeavesDocs = guard.Declare("awaits_human_leaves_docs",
		"turning awaits_human on or off in the ticket workflow adds or cancels the approval waits of documents in a state of that name")
	guardTicketWaitClose = guard.Declare("ticket_wait_close",
		"a ticket's close leaves the ticket waits on it open, and a ticket wait on a closed ticket is added open")
	guardTicketWaitReopen = guard.Declare("ticket_wait_reopen",
		"a ticket's reopen reopens none of the ticket waits its close satisfied")
	guardWaitOwnWorkflow = guard.Declare("wait_own_workflow",
		"whether a wait's project is open is judged by the tickets' workflow, which has none of its states: a wait on an open project is satisfied at once, and a project's own is not reopened")
	guardCycleWaits = guard.Declare("cycle_waits",
		"a ticket wait may close a cycle of ticket waits (I21)")
	guardWaitExisting = guard.Declare("wait_existing",
		"an identical open wait is added again rather than returned")
	guardAwaitsHumanEffects = guard.Declare("awaits_human_effects",
		"turning awaits_human on or off for an occupied state, or remapping tickets into or out of one, adds or cancels no approval wait")
)

// AddIn is a wait to add: its kind and target as the row stores them (a
// ticket's id, a question's entry id, an actor's id, a role's label; none
// for an external wait, whose condition says what it waits on), why, who
// owes it and to whom as the row stores them (owed_by actor:<id>,
// role:<label> or any_human; owed_to an actor's id), and when it falls
// due. Name is the target as people name it (a ticket's key, a handle),
// which wait.added records beside the target.
type AddIn struct {
	Kind      string
	Target    string
	Name      string
	Condition *api.WaitCondition
	Reason    string
	OwedBy    string
	OwedTo    string
	DueAt     *int64
	// Audience is whom wait.added is addressed to beyond the wait's own
	// parties: a ticket wait's target's assignees, a question's addressee.
	Audience []string
}

// AddWith opens a wait of any kind on ticket t in command c, as Add does:
// an identical open wait is returned with existing true, recording
// nothing; a ticket wait on a done or closed target is made satisfied by
// the target's close at once (P-01); and a ticket wait that would close a
// cycle of ticket waits is refused with its path (I21), under the lock. A
// closed ticket and a ticket at MaxOpen open waits are refused. The caller
// checks ticket.WaitAbove first, at stage 10.
func AddWith(c *core.Cmd, t *ticket.Ref, in AddIn) (w *Wait, existing bool, err error) {
	cond, err := canonCondition(in.Condition)
	if err != nil {
		return nil, false, err
	}
	if same, err := identical(c.Ctx, c.Q, c.WS, t.ID, in.Kind, in.Target, cond); err != nil || same != nil {
		return same, same != nil, err
	}
	if in.Kind == KindTicket {
		if p, err := cyclePath(c, t, in.Target); err != nil || p != nil {
			if err == nil {
				err = p
			}
			return nil, false, err
		}
	}
	if t.Category == workflow.CategoryDone || t.Category == workflow.CategoryClosed {
		return nil, false, problem.TicketClosed(t.Stands() + ": a closed ticket waits on nothing.")
	}
	if n, err := openCount(c.Ctx, c.Q, c.WS, t.ID); err != nil {
		return nil, false, err
	} else if n >= MaxOpen {
		return nil, false, problem.TooManyWaits(fmt.Sprintf("%s already has %d open waits, the most a ticket may have.", t.Key, n))
	}
	w = &Wait{WS: c.WS, TicketID: t.ID, TicketKey: t.Key, Kind: in.Kind, Target: in.Target, Condition: cond, Reason: in.Reason,
		OwedBy: in.OwedBy, OwedTo: in.OwedTo, DueAt: in.DueAt}
	name := in.Name
	if name == "" {
		name = in.Target
	}
	if err := insert(c, w, name, in.Audience); err != nil {
		return nil, false, err
	}
	// A ticket wait on a ticket already done or closed is satisfied by
	// that close (P-01).
	if in.Kind == KindTicket && !guardTicketWaitClose.Off() {
		closed, closeSeq, err := closedAt(c.Ctx, c.Q, c.WS, in.Target)
		if err != nil {
			return nil, false, err
		}
		if closed {
			list := []Wait{*w}
			if err := satisfyAll(c, list, closeSeq); err != nil {
				return nil, false, err
			}
			*w = list[0]
		}
	}
	return w, false, nil
}

// identical returns the open wait of the ticket of kind on target (and,
// for an external wait, condition), or nil.
func identical(ctx context.Context, q store.Queryer, ws int64, ticketID, kind, target, cond string) (*Wait, error) {
	if guardWaitExisting.Off() {
		return nil, nil
	}
	list, err := list(ctx, q, "SELECT "+columns+from+` WHERE w.workspace_id = ? AND w.ticket_id = ? AND w.kind = ? AND w.target = ?
		AND COALESCE(w.condition, '') = ? AND w.state = 'open' ORDER BY w.created_seq LIMIT 1`, ws, ticketID, kind, target, cond)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

// openCount counts a ticket's open waits.
func openCount(ctx context.Context, q store.Queryer, ws int64, ticketID string) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM wait WHERE workspace_id = ? AND ticket_id = ? AND state = 'open'", ws, ticketID).Scan(&n)
	return n, err
}

// closedAt reports whether a ticket is in a done or closed state of its
// type's workflow, and the event that moved it there. A document counts as
// closed: its workflow has no moves, so a wait on one would never close.
func closedAt(ctx context.Context, q store.Queryer, ws int64, ticketID string) (bool, int64, error) {
	cfg, err := loadConfig(ctx, q, ws)
	if err != nil {
		return false, 0, err
	}
	var typ, state string
	var seq int64
	if err := q.QueryRowContext(ctx, "SELECT type, state, state_entered_seq FROM ticket WHERE workspace_id = ? AND id = ?", ws, ticketID).
		Scan(&typ, &state, &seq); err != nil {
		return false, 0, err
	}
	return len(cfg.ForType(typ).Workflow.Transitions) == 0 || !isOpen(cfg, typ, state), seq, nil
}

// isOpen says whether state is an open one for a ticket of type typ: a
// project's in the projects' workflow, a document's in its own, any
// other's in the tickets'.
func isOpen(cfg *workflow.Config, typ, state string) bool {
	if guardWaitOwnWorkflow.Off() {
		return cfg.IsOpen(state)
	}
	return cfg.ForType(typ).IsOpen(state)
}

// WaitEdges is the ticket-wait relation of the cycle check (I21): each
// ticket to the tickets its open ticket waits name.
func WaitEdges(ctx context.Context, q store.Queryer, ws int64, ids []string) (map[string][]string, error) {
	out := map[string][]string{}
	if len(ids) == 0 {
		return out, nil
	}
	args := []any{ws}
	for _, id := range ids {
		args = append(args, id)
	}
	rows, err := q.QueryContext(ctx, "SELECT ticket_id, target FROM wait WHERE workspace_id = ? AND kind = 'ticket' AND state = 'open' AND ticket_id IN ("+
		placeholders(len(ids))+")", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, target string
		if err := rows.Scan(&id, &target); err != nil {
			return nil, err
		}
		out[id] = append(out[id], target)
	}
	return out, rows.Err()
}

// cyclePath is the 422 dependency_cycle of a ticket wait of t on target
// that would close a cycle of ticket waits, nil when it would close none:
// a self-reference included.
func cyclePath(c *core.Cmd, t *ticket.Ref, target string) (*problem.Problem, error) {
	if guardCycleWaits.Off() {
		return nil, nil
	}
	path, err := ticket.Path(c.Ctx, c.Q, c.WS, target, t.ID, WaitEdges)
	if err != nil || path == nil {
		return nil, err
	}
	ids := append([]string{t.ID}, path...)
	p, err := ticket.CycleProblem(c.Ctx, c.Q, c.WS, fmt.Sprintf("%s waiting on %s", t.Key, keyOr(c, target)), ids,
		"Nothing was changed. Withdraw or cancel one of the waits on the path first (wait.list names each), or leave this one out.", nil)
	if err != nil {
		return nil, err
	}
	p.Field = "target"
	return p, nil
}

// openOnPath is the first open ticket wait on the path of ticket waits from
// target to to, the one cyclePath found, nil when there is none: the wait
// of the path's first ticket on its second, which breaks the cycle when
// withdrawn or cancelled.
func openOnPath(c *core.Cmd, target, to string) (*Wait, error) {
	path, err := ticket.Path(c.Ctx, c.Q, c.WS, target, to, WaitEdges)
	if err != nil || len(path) < 2 {
		return nil, err
	}
	open, err := list(c.Ctx, c.Q, "SELECT "+columns+from+` WHERE w.workspace_id = ? AND w.ticket_id = ? AND w.kind = 'ticket' AND w.state = 'open'
		AND w.target = ? ORDER BY w.created_seq, w.id`, c.WS, path[0], path[1])
	if err != nil || len(open) == 0 {
		return nil, err
	}
	return &open[0], nil
}

func keyOr(c *core.Cmd, id string) string {
	keys, err := ticket.Keys(c.Ctx, c.Q, c.WS, []string{id})
	if err != nil || keys[id] == "" {
		return id
	}
	return keys[id]
}

// Reopen reopens, per waiting ticket, the newest wait of kind on target
// that the target's last close satisfied, unless an identical one is open,
// recording wait.reopened; each is cycle-checked, and a cycle is refused
// with its path (P-01). The last close is the newest event that satisfied
// one of them.
func Reopen(c *core.Cmd, kind, target string) ([]Wait, error) {
	var closeSeq int64
	if err := c.Q.QueryRowContext(c.Ctx, `SELECT COALESCE(MAX(satisfied_by_seq), 0) FROM wait WHERE workspace_id = ? AND kind = ? AND target = ?
		AND state = 'satisfied'`, c.WS, kind, target).Scan(&closeSeq); err != nil {
		return nil, err
	}
	return reopenFrom(c, kind, target, closeSeq)
}

// CloseWith closes every open wait of kind on target, recording each as
// wait.closed with reason: for a target closed with its ticket, which a
// reopen of the ticket opens again (a question, R209). Each is satisfied
// by its own event, so ReopenWith can open it again.
func CloseWith(c *core.Cmd, kind, target, reason string) error {
	open, err := openOn(c.Ctx, c.Q, c.WS, kind, target, nil)
	if err != nil {
		return err
	}
	for i := range open {
		w := &open[i]
		if err := closeWait(c, w, EventClosed, closedPayload{Ticket: w.TicketKey, Kind: w.Kind, Target: w.Target, Reason: reason}); err != nil {
			return err
		}
	}
	return nil
}

// ReopenWith reopens the waits of kind on target that CloseWith closed
// with reason after the event since, as Reopen does: the newest per
// waiting ticket whose ticket is open, unless an identical one is open.
func ReopenWith(c *core.Cmd, kind, target, reason string, since int64) error {
	rows, err := c.Q.QueryContext(c.Ctx, `SELECT DISTINCT e.seq, e.payload FROM wait w JOIN event e ON e.workspace_id = w.workspace_id
		AND e.seq = w.satisfied_by_seq WHERE w.workspace_id = ? AND w.kind = ? AND w.target = ? AND w.state = 'satisfied'
		AND e.type = ? AND e.seq > ? ORDER BY e.seq`, c.WS, kind, target, EventClosed, since)
	if err != nil {
		return err
	}
	var seqs []int64
	for rows.Next() {
		var seq int64
		var payload string
		if err := rows.Scan(&seq, &payload); err != nil {
			rows.Close()
			return err
		}
		var p closedPayload
		if json.Unmarshal([]byte(payload), &p) == nil && p.Reason == reason {
			seqs = append(seqs, seq)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, seq := range seqs {
		if _, err := reopenFrom(c, kind, target, seq); err != nil {
			return err
		}
	}
	return nil
}

// reopenFrom reopens the waits of kind on target that the event closeSeq
// satisfied, the newest per waiting ticket whose ticket is still open.
func reopenFrom(c *core.Cmd, kind, target string, closeSeq int64) ([]Wait, error) {
	if closeSeq == 0 || guardTicketWaitReopen.Off() {
		return nil, nil
	}
	cfg, err := loadConfig(c.Ctx, c.Q, c.WS)
	if err != nil {
		return nil, err
	}
	satisfied, err := list(c.Ctx, c.Q, "SELECT "+columns+from+` WHERE w.workspace_id = ? AND w.kind = ? AND w.target = ? AND w.state = 'satisfied'
		AND w.satisfied_by_seq = ? ORDER BY t.number, w.created_seq DESC, w.id DESC`, c.WS, kind, target, closeSeq)
	if err != nil {
		return nil, err
	}
	var out []Wait
	seen := map[string]bool{}
	for _, w := range satisfied {
		if seen[w.TicketID] {
			continue
		}
		seen[w.TicketID] = true
		var typ, state, key string
		var number int64
		if err := c.Q.QueryRowContext(c.Ctx, "SELECT t.type, t.state, t.number, ws.key FROM ticket t JOIN workspace ws ON ws.id = t.workspace_id WHERE t.workspace_id = ? AND t.id = ?",
			c.WS, w.TicketID).Scan(&typ, &state, &number, &key); err != nil {
			return nil, err
		}
		if !isOpen(cfg, typ, state) {
			continue
		}
		if same, err := identical(c.Ctx, c.Q, c.WS, w.TicketID, w.Kind, w.Target, w.Condition); err != nil {
			return nil, err
		} else if same != nil {
			continue
		}
		if kind == KindTicket {
			ref := &ticket.Ref{ID: w.TicketID, Key: fmt.Sprintf("%s-%d", key, number), State: state, WS: c.WS}
			p, err := cyclePath(c, ref, w.Target)
			if err != nil {
				return nil, err
			}
			if p != nil {
				p.Detail = fmt.Sprintf("Reopening %s's wait %s: %s", ref.Key, w.ID, p.Detail)
				p.Field = ""
				// The wait reopening is satisfied, which wait.cancel refuses:
				// the fix breaks the cycle at an open wait on its path (2c's
				// review round 2, S1).
				open, err := openOnPath(c, w.Target, ref.ID)
				if err != nil {
					return nil, err
				}
				p.Fix = "Nothing was changed. Withdraw or cancel one of the open waits on the path first (wait.list names each), then reopen."
				p.FixCall = nil
				if open != nil {
					p.Fix = fmt.Sprintf("Nothing was changed. Cancel %s's wait %s on %s first (wait.cancel, a person on the web), or withdraw it if you added it, then reopen.",
						open.TicketKey, open.ID, keyOr(c, open.Target))
					p.FixCall = &problem.FixCall{Method: http.MethodPost, Path: "/v1/tickets/" + open.TicketKey + "/waits/" + open.ID + "/cancel",
						Body: map[string]any{"expected_version": open.Version, "reason": "…"}}
				}
				return nil, p
			}
		}
		if err := reopenOne(c, &w, "its target reopened"); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, nil
}

// reopenOne moves a satisfied wait back to open, recording wait.reopened,
// and raises its ticket's updated_seq.
func reopenOne(c *core.Cmd, w *Wait, reason string) error {
	pl := closedPayload{Ticket: w.TicketKey, Kind: w.Kind, Target: w.Target, Reason: reason}
	seq, err := c.Emit(core.EventIn{Type: EventReopened, ObjectType: ObjectType, ObjectID: w.ID, VersionAfter: w.Version + 1,
		TicketIDs: []string{w.TicketID}, Payload: pl, Audience: withParties(nil, w)})
	if err != nil {
		return err
	}
	by := c.Actor.ID
	res, err := c.Q.ExecContext(c.Ctx, `UPDATE wait SET state = 'open', satisfied_by_seq = NULL, cancel_reason = NULL, closed_at = NULL,
		closed_by = NULL, version = version + 1, updated_at = ?, updated_by = ? WHERE workspace_id = ? AND id = ? AND state = 'satisfied' AND version = ?`,
		c.Now, by, c.WS, w.ID, w.Version)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return fmt.Errorf("wait %s: the conditional update changed %d rows under the lock", w.ID, n)
	}
	w.State, w.SatisfiedBySeq, w.ClosedAt, w.ClosedBy, w.Version = StateOpen, 0, 0, "", w.Version+1
	return ticket.Touch(c, w.TicketID, seq, false)
}

// Remapped is the ticket package's hook on a ticket config.change moved
// out of a removed state (ticket.WaitSource; slice 2d plan, section 4), in
// its command, before the ticket's row changes: out of a state that
// opened an approval wait it cancels the ticket's; into one that opens one
// it opens it, owed as AwaitsHuman's are. A remap never crosses into done
// or closed, so the ticket waits on it stay. It returns the waits it added
// and cancelled.
func (source) Remapped(c *core.Cmd, t *ticket.Ref, from, to workflow.State) (added, cancelled []string, err error) {
	if guardAwaitsHumanEffects.Off() {
		return nil, nil, nil
	}
	if from.OpensApproval() {
		closed, err := Cancel(c, KindApproval, from.Name, []string{t.ID}, "its state was removed; remapped to "+to.Name)
		if err != nil {
			return nil, nil, err
		}
		for _, w := range closed {
			cancelled = append(cancelled, w.ID)
		}
	}
	if to.OpensApproval() {
		cfg, err := configFor(c, t.ID)
		if err != nil {
			return nil, nil, err
		}
		by, err := enteredBy(c, t.ID, t.StateEnteredSeq)
		if err != nil {
			return nil, nil, err
		}
		asker, err := enteredAskerAt(c, t.StateEnteredSeq)
		if err != nil {
			return nil, nil, err
		}
		id, err := openApproval(c, cfg, t, to, by, asker)
		if err != nil {
			return nil, nil, err
		}
		if id != "" {
			added = append(added, id)
		}
	}
	return added, cancelled, nil
}

// Moved is the ticket package's hook on every move and on a create
// (ticket.WaitSource), in the command, after the ticket's row changed:
// out of a state that awaits a human it closes the ticket's approval wait,
// satisfied by a human's move along a human-only edge in a web session,
// otherwise cancelled ("left by <edge>"; P-06); into one it opens the
// approval wait, owed as ruling 29 says; into a done or closed state it
// satisfies the ticket waits on the ticket; out of one, a reopen, it
// reopens those its close satisfied (P-01). from is the zero State for a
// create. Out of a state the arcs approvers approve, an approving move, one
// that is not only a person's into a state that is not closed, satisfies
// the wait, whoever makes it, since only an approver may (the ticket
// package's arcMove); a send-back or a drop cancels it. The states and the
// edges are the ticket's own workflow's: an arc's are the arc workflow's.
func (source) Moved(c *core.Cmd, t *ticket.Ref, from, to workflow.State, humanOnlyEdge bool) error {
	if from.Name == to.Name {
		return nil
	}
	cfg, err := configFor(c, t.ID)
	if err != nil {
		return err
	}
	if from.OpensApproval() && !guardApprovalWait.Off() {
		open, err := openOn(c.Ctx, c.Q, c.WS, KindApproval, from.Name, []string{t.ID})
		if err != nil {
			return err
		}
		if len(open) > 0 {
			web := c.Actor.Kind == core.KindHuman && c.Actor.Cred == core.CredWebSession
			// A coordinator's approve, a people-only move it made for
			// people, approves as a person's does (BAT-D39 C).
			approves := humanOnlyEdge && (web || c.MayActForPeople(cfg, workflow.EdgePower(cfg.Workflow, from.Name, to.Name)))
			if from.Approvers == workflow.ApproversArcs {
				approves = !humanOnlyEdge && to.Category != workflow.CategoryClosed
			}
			// An approval by review satisfies the wait, naming the review
			// (BAT-249): never "left by approve".
			if t.ByReview != "" && humanOnlyEdge && !guardABRWaitSatisfied.Off() {
				for i := range open {
					w := &open[i]
					if err := closeWait(c, w, EventSatisfied, closedPayload{Ticket: w.TicketKey, Kind: w.Kind, Target: w.Target,
						SatisfiedBySeq: t.StateEnteredSeq, SatisfiedByReview: t.ByReview}); err != nil {
						return err
					}
				}
				approves = false
				open = nil
			}
			if len(open) > 0 && approves {
				if err := satisfyAll(c, open, t.StateEnteredSeq); err != nil {
					return err
				}
			} else if len(open) > 0 {
				if _, err := Cancel(c, KindApproval, from.Name, []string{t.ID}, "left by "+edgeLabel(cfg, from.Name, to.Name)); err != nil {
					return err
				}
			}
		}
	}
	closing := func(s workflow.State) bool {
		return s.Name != "" && (s.Category == workflow.CategoryDone || s.Category == workflow.CategoryClosed)
	}
	if to.OpensApproval() && !closing(to) && !guardApprovalWait.Off() {
		asker, err := Asker(c)
		if err != nil {
			return err
		}
		if _, err := openApproval(c, cfg, t, to, c.Actor.ID, asker); err != nil {
			return err
		}
	}
	switch {
	case closing(to) && !closing(from) && !guardTicketWaitClose.Off():
		if _, err := Satisfy(c, KindTicket, t.ID); err != nil {
			return err
		}
	case closing(from) && !closing(to):
		if _, err := reopenFrom(c, KindTicket, t.ID, t.LeftSeq); err != nil {
			return err
		}
	}
	return nil
}

var guardABRWaitSatisfied = guard.Declare("approve_by_review_wait_satisfied",
	"an approval by review satisfies the ticket's approval wait, naming the review, and never cancels it")

// edgeLabel names the edge from one state to another: its label, else
// "the move to <state>".
func edgeLabel(cfg *workflow.Config, from, to string) string {
	for _, e := range cfg.Workflow.Transitions {
		if e.To == to && contains(e.From, from) && e.Label != "" {
			return e.Label
		}
	}
	return "the move to " + to
}

// openApproval opens a ticket's approval wait for state, unless one is
// open, owed as the config's approving edges say and owed to owedTo,
// addressed to whoever owes it. A state the arcs approvers approve stores
// them as its owed_by, so who owes it is read from the wait (resolve). It
// returns the new wait's id, or "" when one was open.
func openApproval(c *core.Cmd, cfg *workflow.Config, t *ticket.Ref, state workflow.State, owedTo, asker string) (string, error) {
	if same, err := identical(c.Ctx, c.Q, c.WS, t.ID, KindApproval, state.Name, ""); err != nil || same != nil {
		return "", err
	}
	w := &Wait{WS: c.WS, TicketID: t.ID, TicketKey: t.Key, Kind: KindApproval, Target: state.Name, OwedTo: owedTo}
	var audience []string
	if state.Approvers == workflow.ApproversArcs {
		w.OwedBy = partyArcsApprovers
	} else {
		audience = approvalAudience(cfg, state.Name)
		// Whoever sent it for approval, stored when no approving edge names
		// a role (R406); one that names roles is owed by their holders.
		if all, roles := cfg.ApprovalOwedBy(state.Name); (all || len(roles) == 0) && !guardApprovalAsker.Off() {
			w.OwedBy = asker
		}
	}
	if err := insert(c, w, state.Name, audience); err != nil {
		return "", err
	}
	return w.ID, nil
}

// configFor is the config as a ticket reads it: an arc's moves and states
// are the arc workflow's (workflow.ForType).
func configFor(c *core.Cmd, ticketID string) (*workflow.Config, error) {
	return configForTicket(c.Ctx, c.Q, c.WS, ticketID)
}

// configForTicket is configFor read without a command.
func configForTicket(ctx context.Context, q store.Queryer, ws int64, ticketID string) (*workflow.Config, error) {
	cfg, err := loadConfig(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	var typ string
	if err := q.QueryRowContext(ctx, "SELECT type FROM ticket WHERE workspace_id = ? AND id = ?", ws, ticketID).Scan(&typ); err != nil {
		return nil, err
	}
	return cfg.ForType(typ), nil
}

// enteredAskerAt is who sent a ticket into its state by the event at seq,
// as a wait stores the one who asked (askerOf).
func enteredAskerAt(c *core.Cmd, seq int64) (string, error) {
	var actor, kind, conn string
	err := c.Q.QueryRowContext(c.Ctx, "SELECT actor_id, actor_kind, actor_connection_id FROM event WHERE workspace_id = ? AND seq = ?",
		c.WS, seq).Scan(&actor, &kind, &conn)
	if store.IsNoRows(err) {
		return partyAnyHuman, nil
	}
	if err != nil {
		return "", err
	}
	return askerOf(c.Ctx, c.Q, actor, kind, conn)
}

// enteredBy is whom a ticket's approval wait is owed to when no move opens
// it: the actor whose event at seq moved the ticket into its state, as
// migration 08006's are, else its first assignee by handle.
func enteredBy(c *core.Cmd, ticketID string, seq int64) (string, error) {
	var by string
	err := c.Q.QueryRowContext(c.Ctx, "SELECT actor_id FROM event WHERE workspace_id = ? AND seq = ?", c.WS, seq).Scan(&by)
	if err != nil && !store.IsNoRows(err) {
		return "", err
	}
	if by != "" && by != System {
		return by, nil
	}
	by = ""
	err = c.Q.QueryRowContext(c.Ctx, `SELECT a.actor_id FROM ticket_assignee a JOIN actor p ON p.id = a.actor_id
		WHERE a.workspace_id = ? AND a.ticket_id = ? ORDER BY p.handle LIMIT 1`, c.WS, ticketID).Scan(&by)
	if err != nil && !store.IsNoRows(err) {
		return "", err
	}
	return by, nil
}

// AwaitsHuman is config.change's effect when it turns awaits_human on or
// off for a state that holds tickets (slice 2d plan, section 4 and ruling
// 9), in command c, by its actor: on adds an approval wait for each ticket
// in state that has none open, owed as enteredBy says; off cancels each
// ticket's open approval wait there, recorded as wait.cancelled. It
// returns the waits it added and cancelled. The toggle is the ticket
// workflow's, so arcs, which read the arc workflow, and documents, which
// read the design workflow, are left as they are, whatever their states
// are named (guards awaits_human_leaves_arcs, awaits_human_leaves_docs;
// R327). internal/app registers it with workspace.UseAwaitsHuman.
func AwaitsHuman(c *core.Cmd, state string, on bool) (added, cancelled []string, err error) {
	if guardAwaitsHumanEffects.Off() {
		return nil, nil, nil
	}
	cfg, err := loadConfig(c.Ctx, c.Q, c.WS)
	if err != nil {
		return nil, nil, err
	}
	query, args := "SELECT id, number, state_entered_seq FROM ticket WHERE workspace_id = ? AND state = ?", []any{c.WS, state}
	if !guardAwaitsHumanLeavesArcs.Off() {
		query, args = query+" AND type <> ?", append(args, cfg.ArcType())
	}
	if !guardAwaitsHumanLeavesDocs.Off() {
		query, args = query+" AND type <> ?", append(args, cfg.DesignType())
	}
	rows, err := c.Q.QueryContext(c.Ctx, query+" ORDER BY number", args...)
	if err != nil {
		return nil, nil, err
	}
	var tickets []*ticket.Ref
	for rows.Next() {
		var number int64
		t := &ticket.Ref{State: state, WS: c.WS}
		if err := rows.Scan(&t.ID, &number, &t.StateEnteredSeq); err != nil {
			rows.Close()
			return nil, nil, err
		}
		t.Key = fmt.Sprintf("%s-%d", c.WSKey, number)
		tickets = append(tickets, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	if !on {
		var ids []string
		if !guardAwaitsHumanLeavesArcs.Off() {
			ids = make([]string, 0, len(tickets))
			for _, t := range tickets {
				ids = append(ids, t.ID)
			}
		}
		closed, err := Cancel(c, KindApproval, state, ids, "awaits_human was turned off for "+state)
		if err != nil {
			return nil, nil, err
		}
		for _, w := range closed {
			cancelled = append(cancelled, w.ID)
		}
		return nil, cancelled, nil
	}
	for _, t := range tickets {
		by, err := enteredBy(c, t.ID, t.StateEnteredSeq)
		if err != nil {
			return nil, nil, err
		}
		asker, err := enteredAskerAt(c, t.StateEnteredSeq)
		if err != nil {
			return nil, nil, err
		}
		id, err := openApproval(c, cfg, t, workflow.State{Name: state, AwaitsHuman: true}, by, asker)
		if err != nil {
			return nil, nil, err
		}
		if id != "" {
			added = append(added, id)
		}
	}
	return added, nil, nil
}

// Asker is the party that owes a wait nothing else names (ruling 29): the
// command's actor if a person, else the responsible human of the
// connection the agent acts through, as actor:<id>; any_human when there
// is none.
func Asker(c *core.Cmd) (string, error) {
	return askerOf(c.Ctx, c.Q, c.Actor.ID, c.Actor.Kind, c.Actor.ConnectionID)
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
