package feed

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
)

// checkScope refuses a workspace outside the caller's scope with exactly the
// 404 an unknown workspace key gets (appendix B).
func checkScope(ctx context.Context, db store.Queryer, c *core.ReadCmd) error {
	if feedScope.Off() {
		return nil
	}
	ok, err := inScope(ctx, db, c.Actor, c.WS)
	if err != nil {
		return err
	}
	if !ok {
		return problem.NotFound("Workspace " + c.WSKey)
	}
	return nil
}

// inScope reports whether the actor may read workspace ws now (design 2.2:
// membership access ∩ token scopes). Its actor must be a member there,
// with any access. A token (a session, connection or personal token) must also
// list the workspace in its credential's workspaces (plan section 3: a JSON
// list of workspace ids), the list core's stage 2a reads as
// Actor.Workspaces; a web session reaches its human's memberships. The rows
// are read each time, so a long-poll sees a membership removed, or a
// workspace dropped from a token (an admin's connection.revoke, A3), while it
// waits.
func inScope(ctx context.Context, db store.Queryer, a *core.Actor, ws int64) (bool, error) {
	if a.IsSystem() {
		return true, nil
	}
	if a.ID == "" {
		return false, nil
	}
	var n int64
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM membership WHERE workspace_id = ? AND actor_id = ?",
		ws, a.ID).Scan(&n); err != nil {
		return false, err
	}
	if n == 0 {
		return false, nil
	}
	switch a.Cred {
	case core.CredWebSession:
		return true, nil
	case core.CredSessionToken, core.CredConnectionToken, core.CredPersonalToken:
		var list string
		err := db.QueryRowContext(ctx, "SELECT workspaces FROM credential WHERE id = ?", a.CredentialID).Scan(&list)
		if store.IsNoRows(err) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		return listed(list, ws)
	}
	return false, nil
}

// listed reports whether a credential's workspace list, a JSON list of
// workspace ids (plan section 3), names ws. The identifier reads the same
// column the same way, an empty value as an empty list.
func listed(list string, ws int64) (bool, error) {
	if list == "" {
		return false, nil
	}
	var ids []int64
	if err := json.Unmarshal([]byte(list), &ids); err != nil {
		return false, fmt.Errorf("credential workspaces %q: %w", clip(list), err)
	}
	return slices.Contains(ids, ws), nil
}
