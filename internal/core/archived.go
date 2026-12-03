package core

import (
	"context"
	"database/sql"

	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
)

// guardArchivedRefused is R364's: an archived workspace takes no write,
// and only an operator reads it.
var guardArchivedRefused = guard.Declare("workspace_archived_refused",
	"a write in an archived workspace is accepted, and anyone with access reads it, as if it were live")

// guardArchivedHidden is R364's: an archived workspace leaves the
// switcher, the Dashboard, the digest, notices and every list across
// workspaces.
var guardArchivedHidden = guard.Declare("workspace_archived_hidden",
	"an archived workspace stays in workspace.list, the Dashboard, the digest, notices and session restarts, as if it were live")

// LiveWorkspace is the SQL condition that the workspace row aliased as
// alias is live, not archived (R364): every list across workspaces
// carries it.
func LiveWorkspace(alias string) string {
	if guardArchivedHidden.Off() {
		return "1 = 1"
	}
	return alias + ".archived_at IS NULL"
}

// WorkspaceArchived reports whether an operator archived the workspace
// with id ws (R364). A workspace that does not exist is not archived.
func WorkspaceArchived(ctx context.Context, q store.Queryer, ws int64) (bool, error) {
	var at sql.NullInt64
	err := q.QueryRowContext(ctx, "SELECT archived_at FROM workspace WHERE id = ?", ws).Scan(&at)
	if store.IsNoRows(err) {
		return false, nil
	}
	return at.Valid, err
}

// HidesArchived reports whether a list leaves out the workspace with id
// ws because it is archived (R364): ready_for=me lists nothing there, even
// for an operator who reads it.
func HidesArchived(ctx context.Context, q store.Queryer, ws int64) (bool, error) {
	if guardArchivedHidden.Off() {
		return false, nil
	}
	return WorkspaceArchived(ctx, q, ws)
}

// RefuseArchived is 409 workspace_archived when the workspace with id ws,
// which the caller named key, is archived: for an operation that names a
// workspace in its body, as session.start's acting roles do (R364).
func RefuseArchived(ctx context.Context, q store.Queryer, ws int64, key string) error {
	if guardArchivedRefused.Off() {
		return nil
	}
	archived, err := WorkspaceArchived(ctx, q, ws)
	if err != nil {
		return err
	}
	if archived {
		return problem.WorkspaceArchived(key)
	}
	return nil
}

// ReadsArchived reports whether the actor reads an archived workspace it
// reaches: an operator in a web session (R364). Nobody writes in one.
func (a *Actor) ReadsArchived() bool {
	return a != nil && a.Operator && a.Kind == KindHuman && a.Cred == CredWebSession
}
