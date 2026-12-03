package identity

import (
	"database/sql"
	"fmt"

	"baton/internal/api"
	"baton/internal/auth"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
)

// guardArchiveSessions is R364's: archiving a workspace ends the sessions
// acting in it.
var guardArchiveSessions = guard.Declare("archive_ends_sessions",
	"workspace.archive leaves the sessions acting in the workspace live")

// guardArchiveAudit is R364's: audit verify checks archived_at against
// the instance stream's archive events.
var guardArchiveAudit = guard.Declare("archive_audit",
	"audit verify skips the check that a workspace's archived_at agrees with its last workspace.archived or workspace.restored")

// The events workspace.archive and workspace.restore record on the
// instance stream (R364); identity's check replays them.
const (
	EventWorkspaceArchived = "workspace.archived"
	EventWorkspaceRestored = "workspace.restored"
)

// archiveTarget is what workspace.archive's and workspace.restore's
// phases share: the workspace, locked, and the live sessions acting in it.
type archiveTarget struct {
	id         int64
	key, name  string
	version    int64
	archivedAt sql.NullInt64
	sessions   []*session
}

// loadArchiveTarget reads the workspace key names and locks its stream,
// after the instance stream (the spec's), with the streams of every
// workspace the sessions acting in it act in when ending, so that their
// claims end in lock order.
func loadArchiveTarget(c *core.Cmd, key string, ending bool) (*archiveTarget, error) {
	t := &archiveTarget{key: key}
	err := c.Q.QueryRowContext(c.Ctx, "SELECT id, name, version, archived_at FROM workspace WHERE key = ?", key).
		Scan(&t.id, &t.name, &t.version, &t.archivedAt)
	if store.IsNoRows(err) {
		return nil, problem.NotFound("Workspace " + key)
	}
	if err != nil {
		return nil, err
	}
	if ending && !t.archivedAt.Valid && !guardArchiveSessions.Off() {
		live, err := sessionsWhere(c.Ctx, c.Q, "ended_at IS NULL")
		if err != nil {
			return nil, err
		}
		for _, s := range live {
			if _, ok := s.ActingRoles[t.id]; ok {
				t.sessions = append(t.sessions, s)
			}
		}
	}
	if err := lockFor(c, t.sessions, t.id); err != nil {
		return nil, err
	}
	// The row again, under the workspace's lock.
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT version, archived_at FROM workspace WHERE id = ?", t.id).
		Scan(&t.version, &t.archivedAt); err != nil {
		return nil, err
	}
	return t, nil
}

// refuseArchivedIn is 409 workspace_archived when ids, the workspaces a
// request's body names, hold an archived one (R364): nothing is added to
// one, given one, or provisioned into one. It runs once the caller's
// access is checked, so the refusal tells only those who may act there.
func refuseArchivedIn(c *core.Cmd, all map[int64]workspace, ids ...int64) error {
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if err := core.RefuseArchived(c.Ctx, c.Q, id, all[id].Key); err != nil {
			return err
		}
	}
	return nil
}

// thenLive runs an Authorize phase, then refuses a body that names an
// archived workspace (refuseArchivedIn).
func thenLive[I, T any](authorize func(*core.Cmd, *I, *T) error, ws func(*T) (map[int64]workspace, []int64)) func(*core.Cmd, *I, *T) error {
	return func(c *core.Cmd, in *I, t *T) error {
		if err := authorize(c, in, t); err != nil {
			return err
		}
		all, ids := ws(t)
		return refuseArchivedIn(c, all, ids...)
	}
}

func (s *svc) bindArchive(r *registry.Registry) {
	core.BindWrite(r, "workspace.archive", core.Write[api.WorkspaceArchiveIn, archiveTarget, api.WorkspaceArchiveOut]{
		Load: func(c *core.Cmd, in *api.WorkspaceArchiveIn) (*archiveTarget, error) {
			c.SetTarget("workspace", in.WS)
			t, err := loadArchiveTarget(c, in.WS, true)
			if err != nil {
				return nil, err
			}
			if t.archivedAt.Valid {
				p := problem.WorkspaceArchived(in.WS)
				p.Detail = fmt.Sprintf("The workspace %s is already archived.", in.WS)
				return nil, p
			}
			return t, nil
		},
		Apply: func(c *core.Cmd, in *api.WorkspaceArchiveIn, t *archiveTarget) (*api.WorkspaceArchiveOut, error) {
			t.version++
			if _, err := c.Q.ExecContext(c.Ctx, `UPDATE workspace SET archived_at = ?, version = ?, updated_at = ?, updated_by = ?
				WHERE id = ?`, c.Now, t.version, c.Now, by(c), t.id); err != nil {
				return nil, err
			}
			seq, err := c.Emit(core.EventIn{Stream: core.Instance, Type: EventWorkspaceArchived, ObjectType: "workspace", ObjectID: t.key,
				VersionAfter: t.version, Payload: map[string]any{"key": t.key, "name": t.name, "archived_at": c.Now}})
			if err != nil {
				return nil, err
			}
			n, last, err := endSessions(c, t.sessions, auth.EndWorkspaceArchived)
			if err != nil {
				return nil, err
			}
			return &api.WorkspaceArchiveOut{Workspace: api.WorkspaceRef{Key: t.key, Version: t.version}, ArchivedAt: c.Now,
				SessionsEnded: n, EventSeq: max(seq, last)}, nil
		},
	})

	core.BindWrite(r, "workspace.restore", core.Write[api.WorkspaceRestoreIn, archiveTarget, api.WorkspaceRestoreOut]{
		Load: func(c *core.Cmd, in *api.WorkspaceRestoreIn) (*archiveTarget, error) {
			c.SetTarget("workspace", in.WS)
			t, err := loadArchiveTarget(c, in.WS, false)
			if err != nil {
				return nil, err
			}
			if !t.archivedAt.Valid {
				p := problem.Validation("ws", fmt.Sprintf("The workspace %s is not archived.", in.WS))
				p.Fix = "Only an archived workspace is restored; the archived ones are on Server admin (workspace.list archived=true)."
				return nil, p
			}
			return t, nil
		},
		Apply: func(c *core.Cmd, in *api.WorkspaceRestoreIn, t *archiveTarget) (*api.WorkspaceRestoreOut, error) {
			t.version++
			if _, err := c.Q.ExecContext(c.Ctx, `UPDATE workspace SET archived_at = NULL, version = ?, updated_at = ?, updated_by = ?
				WHERE id = ?`, t.version, c.Now, by(c), t.id); err != nil {
				return nil, err
			}
			seq, err := c.Emit(core.EventIn{Stream: core.Instance, Type: EventWorkspaceRestored, ObjectType: "workspace", ObjectID: t.key,
				VersionAfter: t.version, Payload: map[string]any{"key": t.key, "name": t.name}})
			if err != nil {
				return nil, err
			}
			return &api.WorkspaceRestoreOut{Workspace: api.WorkspaceRef{Key: t.key, Version: t.version}, EventSeq: seq}, nil
		},
	})
}
