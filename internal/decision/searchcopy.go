package decision

import (
	"context"

	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/store"
)

// SearchAnew makes the search copies of decisions anew from their texts and
// their answers' as they stand in the command: a redaction's, so nothing of
// a redacted text stays in them. It writes no event.
func SearchAnew(c *core.Cmd, ids []string) error {
	for _, id := range ids {
		if _, err := searchAnew(c.Ctx, c.Q, c.WS, id); err != nil {
			return err
		}
	}
	return nil
}

// searchAnew writes one decision's search copy where it differs from its
// texts, and reports whether it did.
func searchAnew(ctx context.Context, q store.Queryer, ws int64, id string) (bool, error) {
	d, err := byID(ctx, q, ws, id)
	if err != nil || d == nil {
		return false, err
	}
	answers, err := answersOf(ctx, q, ws, id)
	if err != nil {
		return false, err
	}
	text := searchText(d, answers)
	if text == d.SearchText {
		return false, nil
	}
	_, err = q.ExecContext(ctx, "UPDATE decision SET search_text = ? WHERE workspace_id = ? AND id = ?", text, ws, id)
	return true, err
}

// start makes the search copy of each decision with a redacted text anew,
// before serving, under the instance lock: one redacted in parts could keep
// words of the text around the part.
func start(ctx context.Context, d deps.Deps) error {
	release, err := d.Store.AcquireWriter(ctx)
	if err != nil {
		return err
	}
	defer release()
	tx, err := d.Store.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, "SELECT workspace_id, id FROM decision WHERE search_text LIKE '%redacted by %' ORDER BY workspace_id, id")
	if err != nil {
		return err
	}
	type one struct {
		ws int64
		id string
	}
	var all []one
	for rows.Next() {
		var x one
		if err := rows.Scan(&x.ws, &x.id); err != nil {
			rows.Close()
			return err
		}
		all = append(all, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, x := range all {
		if _, err := searchAnew(ctx, tx, x.ws, x.id); err != nil {
			return err
		}
	}
	return tx.Commit()
}
