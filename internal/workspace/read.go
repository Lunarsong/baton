package workspace

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/workflow"
)

// listWorkspaces is workspace.list: the caller's workspaces by key, each
// with its open-ticket count, a page at a time; an operator's lists every
// workspace. A token limited to some workspaces lists only those. A page
// holds up to limit rows or core.PageBudget bytes, whichever comes first,
// and at least one; its next_cursor carries on from the last row it holds
// (appendix C2; slice 1 ruling R14). Each row is cut to core.RowBudget
// (fitWorkspaceRow).
func listWorkspaces(ctx context.Context, c *core.ReadCmd, in *api.WorkspaceListIn) (*api.WorkspaceListOut, error) {
	out := &api.WorkspaceListOut{Workspaces: []api.WorkspaceSummary{}}
	a := c.Actor
	scope := map[int64]bool{}
	for _, id := range a.Workspaces {
		scope[id] = true
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 20
	}
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		*out = api.WorkspaceListOut{Workspaces: []api.WorkspaceSummary{}}
		// The live workspaces, or with archived=true an operator's
		// archived ones (R364).
		which := core.LiveWorkspace("w")
		if in.Archived {
			which = "w.archived_at IS NOT NULL"
			if !a.ReadsArchived() {
				which = "1 = 0"
			}
		}
		query := `SELECT w.id, w.key, w.name, m.access, m.role_labels, w.archived_at FROM workspace w
			JOIN membership m ON m.workspace_id = w.id AND m.actor_id = ? WHERE ` + which + ` ORDER BY w.key`
		if a.Operator {
			query = `SELECT w.id, w.key, w.name, m.access, m.role_labels, w.archived_at FROM workspace w
				LEFT JOIN membership m ON m.workspace_id = w.id AND m.actor_id = ? WHERE ` + which + ` ORDER BY w.key`
		}
		rows, err := q.QueryContext(ctx, query, a.ID)
		if err != nil {
			return err
		}
		type ws struct {
			id    int64
			s     api.WorkspaceSummary
			roles *string
		}
		var list []ws
		for rows.Next() {
			var w ws
			var access *string
			var archivedAt *int64
			if err := rows.Scan(&w.id, &w.s.Key, &w.s.Name, &access, &w.roles, &archivedAt); err != nil {
				rows.Close()
				return err
			}
			if archivedAt != nil {
				w.s.ArchivedAt = *archivedAt
			}
			if a.Workspaces != nil && !scope[w.id] {
				continue
			}
			if access != nil {
				w.s.Access = *access
			}
			list = append(list, w)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		// The page: the rows after the cursor, up to limit, in key order.
		sort.Slice(list, func(i, j int) bool { return list[i].s.Key < list[j].s.Key })
		out.Total = len(list)
		start := 0
		for start < len(list) && in.Cursor != "" && list[start].s.Key <= in.Cursor {
			start++
		}
		list = list[start:]
		more := len(list) > limit
		if more {
			list = list[:limit]
		}
		page := make([]api.WorkspaceSummary, 0, len(list))
		for _, w := range list {
			if w.roles != nil {
				if err := json.Unmarshal([]byte(*w.roles), &w.s.Roles); err != nil {
					return fmt.Errorf("membership role_labels: %w", err)
				}
			}
			var cfgText string
			if err := q.QueryRowContext(ctx, "SELECT config FROM workspace WHERE id = ?", w.id).Scan(&cfgText); err != nil {
				return err
			}
			var cfg workflow.Config
			if err := json.Unmarshal([]byte(cfgText), &cfg); err != nil {
				return fmt.Errorf("workspace %s: config: %w", w.s.Key, err)
			}
			n, err := openTickets(ctx, q, w.id, &cfg)
			if err != nil {
				return err
			}
			w.s.OpenTickets = n
			fitWorkspaceRow(&w.s)
			if w.s.Access == "" && !in.Archived && a.Kind == core.KindHuman && a.Cred == core.CredWebSession {
				nameAdmins(&w.s, c.Engine().WhoCan(ctx, q, a, core.WhoCanQuery{Workspace: w.id, Kind: core.KindHuman, Access: []string{"admin"}}).Actors)
			}
			page = append(page, w.s)
		}
		cut := func(p *api.WorkspaceListOut, k int) {
			p.Workspaces, p.NextCursor = page[:k], ""
			if k < len(page) || more {
				p.NextCursor = page[k-1].Key
			}
		}
		n := core.FitPage(len(page), core.PageBudget, func(k int) int {
			p := *out
			cut(&p, k)
			return core.EncodedLen(&p)
		})
		cut(out, n)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// fitWorkspaceRow cuts a workspace.list row to core.RowBudget and marks it
// truncated (appendix C2; slice 1 ruling R14): first the name to
// core.DisplayBytes, then the caller's role labels to the first that fit,
// with roles_count saying how many there are. workspace.get returns the
// name and the caller's membership whole.
func fitWorkspaceRow(w *api.WorkspaceSummary) {
	if guardMemberRowFit.Off() {
		return
	}
	size := func() int { return core.EncodedLen(w) }
	core.Fit(size, core.RowBudget, &w.Truncated,
		func() { core.Cut(&w.Name, core.DisplayBytes) },
		func() { fitRoles(&w.Roles, &w.RolesCount, size) })
}

// nameAdmins puts in an operator's row of a workspace they are no member of
// the admins to ask there, as who_can names them on a refusal (R276): those
// that fit the row, so they cut nothing else of it.
func nameAdmins(w *api.WorkspaceSummary, admins []string) {
	w.Admins = admins
	for len(w.Admins) > 0 && core.EncodedLen(w) > core.RowBudget {
		w.Admins = w.Admins[:len(w.Admins)-1]
	}
}

// openTickets counts a workspace's tickets whose state is not in a done or
// closed category. A ticket in a state the config no longer has counts as
// open: it still needs someone to move it.
func openTickets(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config) (int, error) {
	rows, err := q.QueryContext(ctx, "SELECT type, state, COUNT(*) FROM ticket WHERE workspace_id = ? GROUP BY type, state", ws)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	total := 0
	for rows.Next() {
		var typ, state string
		var n int
		if err := rows.Scan(&typ, &state, &n); err != nil {
			return 0, err
		}
		// An arc's state is judged by the arc workflow (R222).
		if s, ok := cfg.ForType(typ).StateByName(state); ok && (s.Category == workflow.CategoryDone || s.Category == workflow.CategoryClosed) {
			continue
		}
		total += n
	}
	return total, rows.Err()
}

// getWorkspace is workspace.get: the workspace, its versions and head, and
// the caller's own membership.
func getWorkspace(ctx context.Context, c *core.ReadCmd, in *api.WorkspaceGetIn) (*api.WorkspaceGetOut, error) {
	var out *api.WorkspaceGetOut
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		w, err := loadWorkspace(ctx, q, c.WS)
		if err != nil {
			return err
		}
		v := api.WorkspaceView{Key: w.Key, Name: w.Name, Version: w.Version, ConfigVersion: w.ConfigVersion, HeadSeq: w.EventSeq, CreatedAt: w.CreatedAt}
		var access, roles, arcs string
		err = q.QueryRowContext(ctx, "SELECT access, role_labels, arcs FROM membership WHERE workspace_id = ? AND actor_id = ?", c.WS, c.Actor.ID).
			Scan(&access, &roles, &arcs)
		switch {
		case err == nil:
			m := &api.Membership{Workspace: w.Key, Name: w.Name, Access: access, Arcs: arcsLevel(c.Actor.Kind, access, arcs)}
			if err := json.Unmarshal([]byte(roles), &m.Roles); err != nil {
				return fmt.Errorf("membership role_labels: %w", err)
			}
			m.Roles = nonNil(m.Roles)
			v.Membership = m
		case !store.IsNoRows(err):
			return err
		}
		out = &api.WorkspaceGetOut{Workspace: v}
		return nil
	})
	return out, err
}
