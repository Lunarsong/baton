package needs

import (
	"context"
	"fmt"
	"slices"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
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

// Finished (BAT-249) is what agents finished for a person that the person
// may want to look at: the tickets approved by review whose approval was
// owed to them, in the last 30 days, while each stands on that approval,
// less the rows they dismissed. A row's id is the event that satisfied
// the approval wait, e<workspace>.<seq>. An agent has none.
func finishedRows(ctx context.Context, q store.Queryer, a *core.Actor, spaces []space, now int64) ([]api.FinishedRow, error) {
	if a.Kind != core.KindHuman {
		return nil, nil
	}
	ids := make([]int64, len(spaces))
	for i, s := range spaces {
		ids[i] = s.id
	}
	found, err := wait.Finished(ctx, q, a.ID, ids, now-checkDays.Milliseconds())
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
		r.ID, r.At = id, f.At
		out = append(out, *r)
	}
	slices.SortStableFunc(out, func(x, y api.FinishedRow) int {
		if x.At != y.At {
			return int(y.At - x.At)
		}
		return 0
	})
	return out, nil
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
		if rows, err = finishedRows(ctx, q, c.Actor, spaces, c.Now); err != nil {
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
