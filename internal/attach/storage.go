package attach

import (
	"context"
	"encoding/json"
	"fmt"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/workflow"
)

// admin.storage (slice 4 plan, ruling 35; R157): the figures Server admin
// shows, an operator's read; and workspace.storage (R158), one workspace's
// figure, an admin's, which its Config page shows. They live here, beside
// the store and the commands that keep workspace.stored_bytes, since
// workspace may not import attach.

var guardStorageRowFit = guard.Declare("storage_row_fit",
	"admin.storage's workspace rows carry their names whole past 360 bytes")

// storageFigures is admin.storage: the store's kind, free space and floor,
// the bytes every workspace's live files take, and one page of workspaces
// by key, each with its stored bytes and quota (rows of at most 360 bytes,
// pages of limit rows or 8 KB).
func storageFigures(ctx context.Context, c *core.ReadCmd, in *api.AdminStorageIn) (*api.AdminStorageOut, error) {
	st := Store()
	if st == nil {
		return nil, problem.StorageUnavailable("No attachment store is open.")
	}
	free, known, err := st.Free(ctx)
	if err != nil {
		return nil, problem.StorageUnavailable("The attachment store did not say how much space it has free.")
	}
	set := currentSettings()
	kind := set.kind
	if kind == "" {
		kind = "disk"
	}
	out := &api.AdminStorageOut{Store: api.StoreFigures{Kind: kind, MinFreeBytes: max(set.minFree, 0)}, Workspaces: []api.WorkspaceStorage{}}
	if known {
		out.Store.FreeBytes = &free
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 20
	}
	err = c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		rows, err := q.QueryContext(ctx, "SELECT key, name, stored_bytes, config FROM workspace ORDER BY key")
		if err != nil {
			return err
		}
		var all []api.WorkspaceStorage
		for rows.Next() {
			var w api.WorkspaceStorage
			var raw string
			if err := rows.Scan(&w.Workspace, &w.Name, &w.StoredBytes, &raw); err != nil {
				rows.Close()
				return err
			}
			cfg := &workflow.Config{}
			if err := json.Unmarshal([]byte(raw), cfg); err != nil {
				rows.Close()
				return fmt.Errorf("workspace %s: config: %w", w.Workspace, err)
			}
			w.QuotaBytes = cfg.AttachmentQuota()
			out.Store.StoredBytes += w.StoredBytes
			all = append(all, w)
		}
		if err := rows.Close(); err != nil {
			return err
		}
		out.Total = len(all)
		start := 0
		// Keys are capital letters and digits, so byte order is the
		// database's order on either engine.
		for start < len(all) && in.Cursor != "" && all[start].Workspace <= in.Cursor {
			start++
		}
		page := all[start:min(start+limit, len(all))]
		for i := range page {
			fitStorageRow(&page[i])
		}
		k := core.FitPage(len(page), core.PageBudget, func(k int) int {
			p := *out
			p.Workspaces = page[:k]
			p.NextCursor = page[max(k-1, 0)].Workspace
			return core.EncodedLen(&p)
		})
		out.Workspaces = page[:k]
		if k > 0 && start+k < len(all) {
			out.NextCursor = page[k-1].Workspace
		}
		return nil
	})
	return out, err
}

// workspaceFigures is workspace.storage: one workspace's stored bytes
// against its quota, an admin's read (ruling 35; R158). It reads no store,
// so it answers while the store does not.
func workspaceFigures(ctx context.Context, c *core.ReadCmd, in *api.WorkspaceStorageIn) (*api.WorkspaceStorageOut, error) {
	var out *api.WorkspaceStorageOut
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		var raw string
		o := &api.WorkspaceStorageOut{}
		if err := q.QueryRowContext(ctx, "SELECT key, stored_bytes, config, event_seq FROM workspace WHERE id = ?", c.WS).
			Scan(&o.Workspace, &o.StoredBytes, &raw, &o.AsOfSeq); err != nil {
			return err
		}
		cfg := &workflow.Config{}
		if err := json.Unmarshal([]byte(raw), cfg); err != nil {
			return fmt.Errorf("workspace %s: config: %w", o.Workspace, err)
		}
		o.QuotaBytes = cfg.AttachmentQuota()
		out = o
		return nil
	})
	return out, err
}

// fitStorageRow keeps a workspace's row within RowBudget: its name cut to
// 40 bytes, marked truncated.
func fitStorageRow(w *api.WorkspaceStorage) {
	if guardStorageRowFit.Off() {
		return
	}
	core.Fit(func() int { return core.EncodedLen(w) }, core.RowBudget, &w.Truncated,
		func() { w.Name, _ = core.CutText(w.Name, core.DisplayBytes) })
}
