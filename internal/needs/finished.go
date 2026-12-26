package needs

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/decision"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/proposal"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/wait"
)

var (
	guardFinishedUncounted = guard.Declare("finished_uncounted",
		"needs.get counts Finished's rows in counts.total")
	guardFinishedDismissed = guard.Declare("finished_dismissed",
		"Finished lists a row its person dismissed")
)

// Finished (BAT-249; BAT-D54 C) is what agents finished for a person
// that the person may want to look at, in the last 30 days, less the rows
// they dismissed: the tickets approved by review whose approval was owed
// to them, while each stands on that approval, and the acts coordinators
// did in their place, in the same days (days, acted). A row's id is its event, e<workspace>.<seq>:
// the one that satisfied the approval wait, or the coordinator's. An agent
// has none.
func finishedRows(ctx context.Context, q store.Queryer, a *core.Actor, spaces []space, days *store.Since, acted actsRead) ([]api.FinishedRow, error) {
	if a.Kind != core.KindHuman {
		return nil, nil
	}
	ids := make([]int64, len(spaces))
	for i, s := range spaces {
		ids[i] = s.id
	}
	found, err := wait.Finished(ctx, q, a.ID, ids, days)
	if err != nil {
		return nil, err
	}
	read, err := dismissed(ctx, q, a.ID)
	if err != nil {
		return nil, err
	}
	var out []api.FinishedRow
	for _, f := range found {
		id := fmt.Sprintf("e%d.%d", f.WS, f.Seq)
		if read[id] && !guardFinishedDismissed.Off() {
			continue
		}
		r, err := ticket.FinishedOf(ctx, q, f.WS, a, f.TicketID, f.Review)
		if err != nil {
			return nil, err
		}
		if r == nil {
			continue
		}
		r.ID, r.At, r.By = id, f.At, api.FinishedByReview
		out = append(out, *r)
	}
	acts, err := acted(ctx, q)
	if err != nil {
		return nil, err
	}
	undoer := ticket.NewUndoer(a)
	for _, y := range acts {
		id := fmt.Sprintf("e%d.%d", y.s.id, y.a.seq)
		if read[id] && !guardFinishedDismissed.Off() {
			continue
		}
		r, err := actRow(ctx, q, a, undoer, y)
		if err != nil {
			return nil, err
		}
		r.ID = id
		out = append(out, r)
	}
	slices.SortStableFunc(out, func(x, y api.FinishedRow) int {
		if x.At != y.At {
			return int(y.At - x.At)
		}
		return 0
	})
	return out, nil
}

// actRow is Finished's row of act y a coordinator did for its reader
// (BAT-D54 C): who, what and why, the ticket or the decision as it stands
// now, and the act's undo while what it did still stands and its reader
// me may make it, judged as the undo's own act judges it, else ticket.
func actRow(ctx context.Context, q store.Queryer, me *core.Actor, undoer *ticket.Undoer, y youAct) (api.FinishedRow, error) {
	a := y.a
	r := api.FinishedRow{At: a.at, By: api.FinishedByCoordinator, Workspace: y.s.key, Ticket: a.ticket, Actor: a.actor,
		Act: a.act, To: a.to, Reason: a.reason, What: a.what, Undo: a.undo, Read: "ticket.get", Passed: a.passed}
	switch {
	case a.typ == "decision.answered":
		r.Object, r.Read = a.key, "decision.get"
		_, num, _ := core.SplitDecisionKey(a.key)
		err := q.QueryRowContext(ctx, "SELECT question, state FROM decision WHERE workspace_id = ? AND number = ?", y.s.id, num).Scan(&r.Title, &r.State)
		if err != nil && !store.IsNoRows(err) {
			return r, errorf("finished: "+a.key, err)
		}
		// Override while the answer stands, for a reader who may give it.
		if r.State != "answered" {
			r.Undo = "ticket"
		} else if ok, err := decision.PersonMayOverride(ctx, q, y.s.id, me, a.key); err != nil {
			return r, err
		} else if !ok {
			r.Undo = "ticket"
		}
		return r, nil
	case strings.HasPrefix(a.typ, "proposal."):
		r.Object, r.Read = a.key, "proposal.get"
		// An approval that made no ticket's move says what it approved.
		if a.typ == "proposal.approved" && a.moveIDs == "" {
			var err error
			if r.Approved, err = proposal.ApprovedLine(ctx, q, me, y.s.id, y.s.key, a.key); err != nil {
				return r, err
			}
		}
	}
	// An approved proposal's row shows the ticket its move moved.
	var ids []string
	if err := json.Unmarshal([]byte(cmp.Or(a.moveIDs, a.ticketIDs)), &ids); err != nil {
		return r, errorf("finished: act", err)
	}
	var t *ticket.ActTicket
	if len(ids) > 0 {
		var err error
		if t, err = ticket.ActTicketOf(ctx, q, y.s.id, ids[0]); err != nil {
			return r, err
		}
	}
	if t != nil {
		r.Ticket, r.Title, r.State, r.Version = t.Key, t.Title, t.State, t.Version
	} else if r.Read == "proposal.get" {
		// A proposal on no ticket: Now is the proposal's state.
		_, num, _ := core.SplitProposalKey(a.key)
		err := q.QueryRowContext(ctx, "SELECT state FROM proposal WHERE workspace_id = ? AND number = ?", y.s.id, num).Scan(&r.State)
		if err != nil && !store.IsNoRows(err) {
			return r, errorf("finished: "+a.key, err)
		}
	}
	// Restore and Reopen undo a move that still stands: the ticket is
	// still where the coordinator put it.
	if (r.Undo == "restore" || r.Undo == "reopen") && (t == nil || t.State != a.to) {
		r.Undo = "ticket"
	}
	if r.Undo == "restore" {
		r.RestoreTo = t.RestoreTo
	}
	// Restore and Reopen are offered only to a reader who may make them.
	if r.Undo == "restore" || r.Undo == "reopen" {
		ok, err := undoer.May(ctx, q, y.s.id, t, r.Undo, t.RestoreTo)
		if err != nil {
			return r, err
		}
		if !ok {
			r.Undo, r.RestoreTo = "ticket", ""
		}
	}
	return r, nil
}

// dismissed are the rows person actor dismissed, by id.
func dismissed(ctx context.Context, q store.Queryer, actor string) (map[string]bool, error) {
	rows, err := q.QueryContext(ctx, "SELECT workspace_id, event_seq FROM finished_read WHERE actor_id = ?", actor)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var ws, seq int64
		if err := rows.Scan(&ws, &seq); err != nil {
			return nil, err
		}
		out[fmt.Sprintf("e%d.%d", ws, seq)] = true
	}
	return out, rows.Err()
}

// dismissFinished is finished.dismiss: it marks Finished rows read for
// the caller, the ids named or every row it has now, written outside a
// command as read_marker.set's markers are, with no event. Nothing changes
// on a row's ticket. A row already dismissed counts 0; an id that is none
// of the caller's rows, dismissed or not, is 404.
func dismissFinished(ctx context.Context, c *core.ReadCmd, in *api.FinishedDismissIn) (*api.FinishedDismissOut, error) {
	b := in.Body
	if b.All == (len(b.IDs) > 0) {
		return nil, problem.Validation("ids", "Send the rows' ids, or all with no ids.")
	}
	var rows []api.FinishedRow
	var read map[string]bool
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		spaces, err := scopeOf(ctx, q, c.Actor)
		if err != nil {
			return err
		}
		days := checkSince(c.Now)
		if rows, err = finishedRows(ctx, q, c.Actor, spaces, days, actsOnce(c.Actor, spaces, days)); err != nil {
			return err
		}
		read, err = dismissed(ctx, q, c.Actor.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	mine := map[string]bool{}
	for _, r := range rows {
		mine[r.ID] = true
	}
	ids := b.IDs
	if b.All {
		ids = nil
		for _, r := range rows {
			ids = append(ids, r.ID)
		}
	}
	var marks []string
	for _, id := range ids {
		switch {
		case mine[id]:
			marks = append(marks, id)
		case !read[id]:
			// One already dismissed counts 0, as a retry or an old tab
			// sends it.
			return nil, problem.NotFound(fmt.Sprintf("%s is none of your Finished rows now.", id))
		}
	}
	ids = marks
	out := &api.FinishedDismissOut{}
	if len(ids) == 0 {
		return out, nil
	}
	err = bookkeep(ctx, c.Engine().Store(), func(ctx context.Context, tx *store.Tx) error {
		for _, id := range ids {
			ws, seq, _ := eventOf(id)
			res, err := tx.ExecContext(ctx, `INSERT INTO finished_read (actor_id, workspace_id, event_seq, read_at) VALUES (?, ?, ?, ?)
				ON CONFLICT DO NOTHING`, c.Actor.ID, ws, seq, c.Now)
			if err != nil {
				return err
			}
			if n, err := res.RowsAffected(); err == nil {
				out.Dismissed += int(n)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
