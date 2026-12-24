package ticket

import (
	"errors"
	"fmt"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/workflow"
)

// EventStateRemapped is ticket.state_remapped: config.change moved the
// ticket out of a state the new config removes (slice 2d plan, section 2).
// Only config.change records it.
const EventStateRemapped = "ticket.state_remapped"

// remapFieldsListed is how many missing fields the event names; the rest
// are counted.
const remapFieldsListed = 10

var (
	guardRemapLeavesArcs = guard.Declare("remap_leaves_arcs",
		"a state map of the ticket workflow moves the arcs in a state of the removed one's name, and counts them in the new column's WIP")
	guardRemapLeavesDocs = guard.Declare("remap_leaves_docs",
		"a state map of the ticket workflow moves the documents in a state of the removed one's name, and counts them in the new column's WIP")
	guardStatesLeaveDocs = guard.Declare("states_leave_docs",
		"a reader that matches ticket states by name (InStates, the Dashboard's Review rows, a move's column WIP count) reads a document in a state the ticket workflow shares")
	guardRemapEvents = guard.Declare("remap_events",
		"a state map moves tickets with no ticket.state_remapped, so the stream cannot rebuild their state")
	guardRemapFieldsFlagged = guard.Declare("remap_fields_flagged",
		"a remapped ticket's missing required fields are not recorded, so nothing says why it shows them missing")
)

// stateRemappedPayload is ticket.state_remapped's payload: the move, with
// each state's label beside its key when it has one (the removed state's
// from the config it left), the config version that made it, the fields
// the new state requires that the ticket lacks (10 names and a count), the
// approval waits added and cancelled, and whether the column is now past
// its WIP limit.
type stateRemappedPayload struct {
	Key                string   `json:"key"`
	From               string   `json:"from"`
	FromLabel          string   `json:"from_label,omitempty"`
	To                 string   `json:"to"`
	ToLabel            string   `json:"to_label,omitempty"`
	ConfigVersion      int64    `json:"config_version"`
	FieldsMissing      []string `json:"fields_missing,omitempty"`
	FieldsMissingCount int      `json:"fields_missing_count,omitempty"`
	WaitsAdded         []string `json:"waits_added,omitempty"`
	WaitsCancelled     []string `json:"waits_cancelled,omitempty"`
	OverWIP            bool     `json:"over_wip,omitempty"`
}

// Remap moves every ticket in state from to state to, in config.change's
// command c, as version cfgVersion of the workspace's config, which c has
// already stored (slice 2d plan, section 4; rulings 7 and 8). Each ticket
// records ticket.state_remapped and its version rises; state_entered_at
// and state_entered_seq stay, so neither the board's seven days nor a
// guard counts the remap as new work, and it is no summary-behind signal.
// The new state's required fields are never enforced: the event names
// those missing. A column past its WIP limit is allowed and recorded as
// over_wip. The wait source closes and opens the approval waits. The map
// is the ticket workflow's, so arcs, which read the arc workflow, neither
// move nor count, whatever their states are named (guard
// remap_leaves_arcs).
func Remap(c *core.Cmd, from, to workflow.State, cfgVersion int64) ([]api.Remapped, error) {
	ws := Waits()
	if ws == nil {
		return nil, errors.New("ticket: no wait source is registered, so a remapped ticket's approval waits cannot follow it")
	}
	sp, err := loadSpace(c.Ctx, c.Q, c.WS)
	if err != nil {
		return nil, err
	}
	notArc, arcArgs := "", []any(nil)
	if !guardRemapLeavesArcs.Off() {
		notArc, arcArgs = " AND t.type <> ?", []any{sp.Config.ArcType()}
	}
	if !guardRemapLeavesDocs.Off() {
		notArc, arcArgs = notArc+" AND t.type <> ?", append(arcArgs, sp.Config.DesignType())
	}
	rows, err := c.Q.QueryContext(c.Ctx, "SELECT "+rowColumns+" FROM ticket t WHERE t.workspace_id = ? AND t.state = ?"+notArc+" ORDER BY t.number",
		append([]any{c.WS, from.Name}, arcArgs...)...)
	if err != nil {
		return nil, err
	}
	var list []*row
	for rows.Next() {
		r, err := scanRow(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		list = append(list, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var inTo int
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT COUNT(*) FROM ticket t WHERE t.workspace_id = ? AND t.state = ?"+notArc,
		append([]any{c.WS, to.Name}, arcArgs...)...).Scan(&inTo); err != nil {
		return nil, err
	}
	limit := sp.Config.Columns[to.Name].WIP
	out := make([]api.Remapped, 0, len(list))
	for _, r := range list {
		key := r.key(c.WSKey)
		inTo++
		s, err := loadSummary(c.Ctx, c.Q, c.WS, r.ID)
		if err != nil {
			return nil, err
		}
		moved := *r
		moved.State = to.Name
		missing := fieldsMissing(&sp.Config, &moved, s)
		next := r.Version + 1
		ref := &Ref{ID: r.ID, Key: key, State: to.Name, Category: to.Category, WS: c.WS, Version: next,
			StateEnteredSeq: r.StateEnteredSeq, LeftSeq: r.StateEnteredSeq}
		added, cancelled, err := ws.Remapped(c, ref, from, to)
		if err != nil {
			return nil, err
		}
		pl := stateRemappedPayload{Key: key, From: from.Name, FromLabel: from.Label, To: to.Name, ToLabel: to.Label, ConfigVersion: cfgVersion,
			WaitsAdded: added, WaitsCancelled: cancelled, OverWIP: limit > 0 && inTo > limit}
		if !guardRemapFieldsFlagged.Off() {
			pl.FieldsMissing = missing
			if len(missing) > remapFieldsListed {
				pl.FieldsMissing, pl.FieldsMissingCount = missing[:remapFieldsListed], len(missing)
			}
		}
		seq := r.UpdatedSeq
		if !guardRemapEvents.Off() {
			if seq, err = c.Emit(core.EventIn{Type: EventStateRemapped, ObjectType: ObjectType, ObjectID: r.ID, VersionAfter: next,
				TicketIDs: []string{r.ID}, Payload: pl}); err != nil {
				return nil, err
			}
		}
		res, err := c.Q.ExecContext(c.Ctx, `UPDATE ticket SET state = ?, updated_seq = ?, version = ?, updated_at = ?, updated_by = ?
			WHERE workspace_id = ? AND id = ? AND version = ? AND state = ?`, to.Name, seq, next, c.Now, c.Actor.ID, c.WS, r.ID, r.Version, from.Name)
		if err := oneRow(res, err, key); err != nil {
			return nil, fmt.Errorf("remapping %s: %w", key, err)
		}
		// A remap from a review state to another keeps the review going on;
		// into one from elsewhere, it asks for a review as a move does.
		if from.Category != workflow.CategoryReview && !guardRemapEvents.Off() {
			if err := addressReview(c, sp, r.Type, r.ID, to.Name, seq); err != nil {
				return nil, err
			}
		}
		out = append(out, api.Remapped{Ticket: key, From: from.Name, To: to.Name, Version: next, FieldsMissing: pl.FieldsMissing,
			WaitsAdded: added, WaitsCancelled: cancelled, OverWIP: pl.OverWIP})
	}
	return out, nil
}
