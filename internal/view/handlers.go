package view

import (
	"database/sql"
	"errors"
	"fmt"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/problem"
)

// ref is a view in a version conflict's current: its id and version, never
// its name or filter, so the refusal stays small.
type ref struct {
	ID      string `json:"id"`
	Version int64  `json:"version"`
}

// payload is a view event's: the view and whether it is shared. Its name
// and filter stay out, so the workspace's feed never shows a person's own
// view to anyone else.
type payload struct {
	View   string `json:"view"`
	Shared bool   `json:"shared,omitempty"`
}

// target is what a write loaded: the view (nil for a new one) and, for a
// new one, how many the caller has.
type target struct {
	r     *row
	count int
}

func isAdmin(c *core.Cmd) (bool, error) {
	var access string
	err := c.Q.QueryRowContext(c.Ctx, "SELECT access FROM membership WHERE workspace_id = ? AND actor_id = ?", c.WS, c.Actor.ID).Scan(&access)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return access == "admin", err
}

func admins(c *core.Cmd) problem.WhoCan {
	return c.WhoCan(core.WhoCanQuery{Workspace: c.WS, Kind: core.KindHuman, Access: []string{"admin"}})
}

func notFound(id string) error { return problem.NotFound("View " + id + " of yours") }

// audience is a view event's: its owner, or everyone once it is shared.
func audience(r *row) []string {
	if r.Shared {
		return []string{"any_human"}
	}
	return []string{"actor:" + r.Owner}
}

func saveHandler() core.Write[api.ViewSaveIn, target, api.View] {
	return core.Write[api.ViewSaveIn, target, api.View]{
		Load: func(c *core.Cmd, in *api.ViewSaveIn) (*target, error) {
			if in.Body.ID == "" {
				t := &target{}
				err := c.Q.QueryRowContext(c.Ctx, "SELECT COUNT(*) FROM saved_view WHERE workspace_id = ? AND owner = ?", c.WS, c.Actor.ID).Scan(&t.count)
				return t, err
			}
			r, err := one(c.Ctx, c.Q, c.WS, in.Body.ID)
			if err != nil {
				return nil, err
			}
			if r == nil || r.Owner != c.Actor.ID && !guardOwner.Off() {
				return nil, notFound(in.Body.ID)
			}
			c.SetTarget(ObjectType, r.ID, "View "+r.ID)
			return &target{r: r}, nil
		},
		Authorize: func(c *core.Cmd, in *api.ViewSaveIn, _ *target) error {
			if !in.Body.Shared || guardShareAdmin.Off() {
				return nil
			}
			ok, err := isAdmin(c)
			if err != nil || ok {
				return err
			}
			return c.Refuse(problem.AccessRequired(fmt.Sprintf("Sharing a view in %s needs admin access; %s does not have it there. Save it unshared, or ask an admin to share one.",
				c.WSKey, c.Actor.Handle), admins(c)))
		},
		Version: func(c *core.Cmd, in *api.ViewSaveIn, t *target) error {
			if t.r == nil {
				return nil
			}
			return c.CheckVersion(in.Body.ExpectedVersion, t.r.Version, ref{ID: t.r.ID, Version: t.r.Version})
		},
		Rules: func(c *core.Cmd, in *api.ViewSaveIn, t *target, v *core.Violations) {
			if t.r == nil && t.count >= MaxPerPerson && !guardLimit.Off() {
				v.Add(problem.New(problem.CodeTooManyViews, fmt.Sprintf("%s has %d saved views in %s, the most a person keeps.", c.Actor.Handle, t.count, c.WSKey), ""))
			}
			f, err := canon.Marshal(filterOf(in))
			switch {
			case err != nil:
				v.Add(problem.Validation("filter", "The filter holds a number that is not a whole number; a filter's numbers are whole."))
			case len(f) > FilterMax:
				v.Add(problem.Validation("filter", fmt.Sprintf("The filter is %d bytes as canonical JSON; a filter is at most %d.", len(f), FilterMax)))
			}
			self := ""
			if t.r != nil {
				self = t.r.ID
			}
			var other string
			err = c.Q.QueryRowContext(c.Ctx, "SELECT id FROM saved_view WHERE workspace_id = ? AND owner = ? AND name = ? AND id <> ?",
				c.WS, c.Actor.ID, in.Body.Name, self).Scan(&other)
			if err == nil {
				v.Add(problem.Validation("name", fmt.Sprintf("Your view %s has this name already. Save under another name, or change that view with its id.", other)))
			}
		},
		Apply: func(c *core.Cmd, in *api.ViewSaveIn, t *target) (*api.View, error) {
			f, err := canon.Marshal(filterOf(in))
			if err != nil {
				return nil, err
			}
			r := t.r
			if r == nil {
				r = &row{ID: clock.NewID(IDPrefix), Owner: c.Actor.ID, OwnerHandle: c.Actor.Handle}
			}
			r.Name, r.Filter, r.Shared, r.Version = in.Body.Name, string(f), in.Body.Shared, r.Version+1
			if _, err := c.Emit(core.EventIn{Type: EventSaved, ObjectType: ObjectType, ObjectID: r.ID, VersionAfter: r.Version,
				Payload: payload{View: r.ID, Shared: r.Shared}, Audience: audience(r)}); err != nil {
				return nil, err
			}
			if t.r == nil {
				_, err = c.Q.ExecContext(c.Ctx, `INSERT INTO saved_view (id, workspace_id, owner, name, filter, shared, version, created_at, created_by, updated_at, updated_by)
					VALUES (?, ?, ?, ?, ?, ?, 1, ?, ?, ?, ?)`, r.ID, c.WS, r.Owner, r.Name, r.Filter, r.Shared, c.Now, c.Actor.ID, c.Now, c.Actor.ID)
			} else {
				err = updated(c, `UPDATE saved_view SET name = ?, filter = ?, shared = ?, version = ?, updated_at = ?, updated_by = ?
					WHERE workspace_id = ? AND id = ? AND version = ?`, r.ID, r.Name, r.Filter, r.Shared, r.Version, c.Now, c.Actor.ID, c.WS, r.ID, r.Version-1)
			}
			if err != nil {
				return nil, err
			}
			out := r.out()
			return &out, nil
		},
	}
}

// filterOf is the body's filter, {} when it sent none.
func filterOf(in *api.ViewSaveIn) map[string]any {
	if in.Body.Filter == nil {
		return map[string]any{}
	}
	return in.Body.Filter
}

// updated runs a conditional write of view id that must change one row.
func updated(c *core.Cmd, q, id string, args ...any) error {
	res, err := c.Q.ExecContext(c.Ctx, q, args...)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return fmt.Errorf("view %s: the conditional write changed %d rows under the lock", id, n)
	}
	return nil
}

func deleteHandler() core.Write[api.ViewDeleteIn, row, api.ViewDeleteOut] {
	return core.Write[api.ViewDeleteIn, row, api.ViewDeleteOut]{
		Load: func(c *core.Cmd, in *api.ViewDeleteIn) (*row, error) {
			r, err := one(c.Ctx, c.Q, c.WS, in.ID)
			if err != nil {
				return nil, err
			}
			if r == nil || r.Owner != c.Actor.ID && !r.Shared && !guardOwner.Off() {
				return nil, notFound(in.ID)
			}
			c.SetTarget(ObjectType, r.ID, "View "+r.ID)
			return r, nil
		},
		Authorize: func(c *core.Cmd, in *api.ViewDeleteIn, r *row) error {
			if r.Owner == c.Actor.ID || guardOwner.Off() {
				return nil
			}
			ok, err := isAdmin(c)
			if err != nil || ok {
				return err
			}
			return c.Refuse(problem.AccessRequired(fmt.Sprintf("View %s is %s's, shared in %s: only its owner or an admin there deletes it.",
				r.ID, r.OwnerHandle, c.WSKey), admins(c)))
		},
		Version: func(c *core.Cmd, in *api.ViewDeleteIn, r *row) error {
			return c.CheckVersion(in.Body.ExpectedVersion, r.Version, ref{ID: r.ID, Version: r.Version})
		},
		Apply: func(c *core.Cmd, in *api.ViewDeleteIn, r *row) (*api.ViewDeleteOut, error) {
			if _, err := c.Emit(core.EventIn{Type: EventDeleted, ObjectType: ObjectType, ObjectID: r.ID, VersionAfter: r.Version + 1,
				Payload: payload{View: r.ID, Shared: r.Shared}, Audience: audience(r)}); err != nil {
				return nil, err
			}
			if err := updated(c, "DELETE FROM saved_view WHERE workspace_id = ? AND id = ? AND version = ?", r.ID, c.WS, r.ID, r.Version); err != nil {
				return nil, err
			}
			return &api.ViewDeleteOut{Deleted: r.ID}, nil
		},
	}
}
