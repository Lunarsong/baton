package core

import (
	"context"

	"baton/internal/store"
)

// WorkspaceApprover returns the id of the person who may approve a new
// workspace that a proposal in ws names handle as the admin of: handle's,
// while it is an active person who runs this server and is a member of ws,
// so that the proposal is on their Approve list; else "", and no one may.
// It is the one rule for filing such a proposal, reading it and approving it.
func WorkspaceApprover(ctx context.Context, q store.Queryer, ws int64, handle string) (string, error) {
	var id string
	err := q.QueryRowContext(ctx, `SELECT a.id FROM actor a JOIN membership m ON m.actor_id = a.id AND m.workspace_id = ?
		WHERE a.handle = ? AND a.kind = ? AND a.operator = 1 AND a.disabled_at IS NULL`, ws, handle, KindHuman).Scan(&id)
	if store.IsNoRows(err) {
		return "", nil
	}
	return id, err
}
