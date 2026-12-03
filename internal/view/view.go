// Package view is a person's saved views of the board (slice 3 plan,
// sections 2 and 3; R77): view.list, view.save and view.delete. A view is
// a name and a filter (the filters, changed_since, the lanes and the sort)
// that its owner saved in a workspace, at most MaxPerPerson of them; an
// admin of the workspace may share one with everyone in it.
//
// Only a view's owner changes it. Its owner deletes it, and so may an admin
// of the workspace once it is shared, so a shared view never outlives the
// admins who could remove it. Anyone else is told it is not found, unless
// they can see it, shared, and an admin could delete it: then the refusal
// names the admins.
package view

import (
	"context"
	"database/sql"
	"errors"
	"sort"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/guard"
	"baton/internal/registry"
	"baton/internal/store"
)

const (
	// ObjectType is a view's object type: its events' and redaction's.
	ObjectType = "saved_view"
	// IDPrefix makes a view's id v_ and 26 characters.
	IDPrefix     = "v"
	EventSaved   = "view.saved"
	EventDeleted = "view.deleted"
	// MaxPerPerson is how many views a person keeps in one workspace.
	MaxPerPerson = 50
	// FilterMax is a filter's most bytes, as canonical JSON.
	FilterMax = 1024
)

var (
	guardLimit = guard.Declare("view_limit",
		"a person keeps at most 50 saved views in a workspace: one more is refused too_many_views")
	guardShareAdmin = guard.Declare("view_share_admin",
		"only an admin of the workspace saves a view shared with it")
	guardOwner = guard.Declare("view_owner",
		"only a view's owner changes it; its owner, or an admin once it is shared, deletes it")
)

// Module returns the package's plug-in for internal/app.
func Module() deps.Module { return deps.Module{Name: "view", Bind: bind} }

func bind(r *registry.Registry, _ deps.Deps) {
	core.BindRead(r, "view.list", list)
	core.BindWrite(r, "view.save", saveHandler())
	core.BindWrite(r, "view.delete", deleteHandler())
}

// row is a saved_view row, with its owner's handle.
type row struct {
	ID, Owner, OwnerHandle, Name, Filter string
	Shared                               bool
	Version                              int64
}

const columns = `v.id, v.owner, p.handle, v.name, v.filter, v.shared, v.version
	FROM saved_view v JOIN actor p ON p.id = v.owner`

func scan(sc interface{ Scan(...any) error }) (*row, error) {
	r := &row{}
	return r, sc.Scan(&r.ID, &r.Owner, &r.OwnerHandle, &r.Name, &r.Filter, &r.Shared, &r.Version)
}

// one reads the workspace's view id, or nil.
func one(ctx context.Context, q store.Queryer, ws int64, id string) (*row, error) {
	r, err := scan(q.QueryRowContext(ctx, "SELECT "+columns+" WHERE v.workspace_id = ? AND v.id = ?", ws, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return r, err
}

// out is the view as the API answers it. A filter that does not decode,
// which no write stores, reads as empty.
func (r *row) out() api.View {
	f := map[string]any{}
	if v, err := canon.Decode([]byte(r.Filter)); err == nil {
		if m, ok := v.(map[string]any); ok {
			f = m
		}
	}
	return api.View{ID: r.ID, Owner: r.OwnerHandle, Name: r.Name, Filter: f, Shared: r.Shared, Version: r.Version}
}

// list answers the caller's views by name, then those others shared, by
// name. Names sort by their bytes, the same on both engines.
func list(ctx context.Context, c *core.ReadCmd, _ *api.ViewListIn) (*api.ViewListOut, error) {
	var rows []*row
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		rs, err := q.QueryContext(ctx, "SELECT "+columns+" WHERE v.workspace_id = ? AND (v.owner = ? OR v.shared = ?)", c.WS, c.Actor.ID, true)
		if err != nil {
			return err
		}
		defer rs.Close()
		for rs.Next() {
			r, err := scan(rs)
			if err != nil {
				return err
			}
			rows = append(rows, r)
		}
		return rs.Err()
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if ai, bi := a.Owner == c.Actor.ID, b.Owner == c.Actor.ID; ai != bi {
			return ai
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.ID < b.ID
	})
	out := &api.ViewListOut{Views: make([]api.View, 0, len(rows))}
	for _, r := range rows {
		out.Views = append(out.Views, r.out())
	}
	return out, nil
}
