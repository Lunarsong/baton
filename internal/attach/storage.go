package attach

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"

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

// OldTextState names what c says of redacted text in the SQLite database's
// files, as api.RedactionOldText and api.DatabaseFigures give it.
func OldTextState(c store.ClearState) string {
	switch {
	case c.ByHand:
		return api.OldTextByHand
	case c.Short != nil:
		return api.OldTextNoSpace
	case c.FailingSince != 0:
		return api.OldTextFailing
	}
	return api.OldTextSoon
}

// OldText says what becomes of redacted text in the database's own files,
// for a workspace's admin: how it is cleared, and how many of the
// workspace's redactions are still to be. On PostgreSQL Baton knows neither.
func OldText(ctx context.Context, st *store.Store, q store.Queryer, ws int64) (api.RedactionOldText, error) {
	if st.Engine != store.SQLite {
		return api.RedactionOldText{State: api.OldTextServer}, nil
	}
	var n, edits int
	if err := q.QueryRowContext(ctx, "SELECT COUNT(*), COUNT(again_first) FROM redaction WHERE workspace_id = ? AND cleared_at IS NULL", ws).Scan(&n, &edits); err != nil {
		return api.RedactionOldText{}, err
	}
	c, err := st.ClearState(ctx, q)
	if err != nil {
		return api.RedactionOldText{}, err
	}
	out := api.RedactionOldText{State: OldTextState(c), NotCleared: &n, RuleEdits: edits}
	if out.State == api.OldTextFailing {
		out.FailingSince = c.FailingSince
	}
	return out, nil
}

// databaseFigures are what is still to be cleared from the database's files
// after redactions, and what an operator does about it. A lack of space and
// the command are given only while something is.
func databaseFigures(ctx context.Context, st *store.Store, q store.Queryer) (api.DatabaseFigures, error) {
	if st.Engine != store.SQLite {
		return api.DatabaseFigures{OldText: api.OldTextServer}, nil
	}
	var n, edits int
	if err := q.QueryRowContext(ctx, "SELECT COUNT(*), COUNT(again_first) FROM redaction WHERE cleared_at IS NULL").Scan(&n, &edits); err != nil {
		return api.DatabaseFigures{}, err
	}
	c, err := st.ClearState(ctx, q)
	if err != nil {
		return api.DatabaseFigures{}, err
	}
	out := api.DatabaseFigures{OldText: OldTextState(c), SizeBytes: c.Size, NotCleared: &n, RuleEdits: edits}
	if out.OldText == api.OldTextFailing {
		out.FailingSince = c.FailingSince
	}
	if n == 0 {
		return out, nil
	}
	if c.Short != nil {
		out.NeedBytes, out.FreeBytes, out.Folder = c.Short.Need, &c.Short.Free, c.Short.Dir
	}
	if c.ByHand || out.OldText == api.OldTextFailing {
		out.Command = clearCommand(filepath.Dir(st.DSN()))
	}
	return out, nil
}

// clearCommand is the command that clears the database file in a data
// folder, for a shell on the server's computer.
func clearCommand(dir string) string {
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	if strings.Trim(dir, `abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789/._-`) != "" {
		if runtime.GOOS == "windows" {
			dir = `"` + dir + `"`
		} else {
			dir = "'" + strings.ReplaceAll(dir, "'", `'\''`) + "'"
		}
	}
	return "baton redaction clear --data " + dir
}

// storageFigures is admin.storage: the store's kind, free space and floor,
// the bytes every workspace's live files take, and one page of workspaces
// by key, each with its stored bytes and quota, and what is still to be
// cleared from the database's files (rows of at most 360 bytes,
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
		var err error
		if out.Database, err = databaseFigures(ctx, c.Engine().Store(), q); err != nil {
			return err
		}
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
// against its quota, an admin's read (ruling 35; R158), and whether the old
// text of its redactions has left the database's files. It reads no store,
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
		var err error
		o.OldText, err = OldText(ctx, c.Engine().Store(), q, c.WS)
		out = o
		return err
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
