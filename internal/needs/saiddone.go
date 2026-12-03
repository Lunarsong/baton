package needs

import (
	"context"
	"fmt"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/ticket"
)

// dismissSaidDone is said_done.dismiss, Not done on a said-done Check row
// (BAT-251): it marks the agent's note that said the work is done read for
// the caller, written outside a command as finished.dismiss's marks are,
// with no event. Nothing changes on the ticket and the agent is told
// nothing; the ticket's other Not moved reasons still make their rows, and
// a later note saying it is done makes a row again. The id is a said-done
// note standing now by an agent the caller is responsible for, due as a
// row yet or not; one already dismissed counts 0, any other is 404.
func dismissSaidDone(ctx context.Context, c *core.ReadCmd, in *api.SaidDoneDismissIn) (*api.SaidDoneDismissOut, error) {
	id := in.Body.ID
	var mine, read map[string]bool
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		spaces, err := scopeOf(ctx, q, c.Actor)
		if err != nil {
			return err
		}
		ids := make([]int64, len(spaces))
		for i, s := range spaces {
			ids[i] = s.id
		}
		if mine, err = ticket.SaidDone(ctx, q, c.Actor.ID, ids, c.Now); err != nil {
			return err
		}
		read, err = ticket.SaidDoneDismissed(ctx, q, c.Actor.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	out := &api.SaidDoneDismissOut{}
	if read[id] {
		return out, nil
	}
	if !mine[id] {
		return nil, problem.NotFound(fmt.Sprintf("%s is none of your said-done rows now.", id))
	}
	ws, seq, _ := eventOf(id)
	err = bookkeep(ctx, c.Engine().Store(), func(ctx context.Context, tx *store.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO said_done_read (actor_id, workspace_id, event_seq, read_at) VALUES (?, ?, ?, ?)
			ON CONFLICT DO NOTHING`, c.Actor.ID, ws, seq, c.Now)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err == nil {
			out.Dismissed = int(n)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
