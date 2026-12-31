package redact

import (
	"context"

	"baton/internal/api"
	"baton/internal/attach"
	"baton/internal/store"
)

// oldText says what becomes of redacted text in the database's own files,
// for the workspace's admin: how it is cleared, and how many of the
// workspace's redactions are still to be. On PostgreSQL Baton knows neither.
func oldText(ctx context.Context, st *store.Store, q store.Queryer, ws int64) (api.RedactionOldText, error) {
	if st.Engine != store.SQLite {
		return api.RedactionOldText{State: api.OldTextServer}, nil
	}
	var n int
	if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM redaction WHERE workspace_id = ? AND cleared_at IS NULL", ws).Scan(&n); err != nil {
		return api.RedactionOldText{}, err
	}
	c, err := st.ClearState(ctx, q)
	if err != nil {
		return api.RedactionOldText{}, err
	}
	out := api.RedactionOldText{State: attach.OldTextState(c), NotCleared: &n}
	if out.State == api.OldTextFailing {
		out.FailingSince = c.FailingSince
	}
	return out, nil
}
