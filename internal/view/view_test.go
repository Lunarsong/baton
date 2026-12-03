package view_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/view"
)

func world(t *testing.T, eng store.Engine) *apitest.World {
	return apitest.New(t, eng)
}

func save(t *testing.T, c *apitest.Client, body map[string]any) *apitest.Response {
	t.Helper()
	return c.Call("view.save", apitest.P{"ws": "PA"}, body)
}

func saved(t *testing.T, c *apitest.Client, body map[string]any) api.View {
	t.Helper()
	var v api.View
	save(t, c, body).WantSuccess(t).JSON(t, &v)
	return v
}

func names(t *testing.T, c *apitest.Client) string {
	t.Helper()
	var out api.ViewListOut
	c.Call("view.list", apitest.P{"ws": "PA"}, nil).WantSuccess(t).JSON(t, &out)
	var n []string
	for _, v := range out.Views {
		n = append(n, v.Owner+":"+v.Name)
	}
	return strings.Join(n, ",")
}

func del(c *apitest.Client, v api.View) *apitest.Response {
	return c.Call("view.delete", apitest.P{"ws": "PA", "id": v.ID}, map[string]any{"expected_version": v.Version})
}

// TestViews saves, lists, changes and deletes views: the caller's own by
// name, then those an admin shared; a change needs the version read, and a
// delete without it is 428 version_required (R368).
func TestViews(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := world(t, eng)
		lead := w.Lead()
		ana := w.Human("ana", apitest.Member, "PA")
		mine := saved(t, ana, map[string]any{"name": "Mine", "filter": map[string]any{"lanes": "holder", "changed_since": 86400}})
		saved(t, ana, map[string]any{"name": "Agents", "filter": map[string]any{}})
		team := saved(t, lead, map[string]any{"name": "Team", "filter": map[string]any{"sort": "rank"}, "shared": true})
		saved(t, lead, map[string]any{"name": "Lead only", "filter": map[string]any{}})
		if !strings.HasPrefix(mine.ID, "v_") || mine.Version != 1 || mine.Owner != "ana" || mine.Filter["changed_since"] != float64(86400) {
			t.Fatalf("the saved view: %+v", mine)
		}
		if got, want := names(t, ana), "ana:Agents,ana:Mine,"+team.Owner+":Team"; got != want {
			t.Fatalf("ana's views: %s; want %s", got, want)
		}

		changed := saved(t, ana, map[string]any{"id": mine.ID, "expected_version": 1, "name": "Mine, today", "filter": map[string]any{"changed_since": 3600}})
		if changed.ID != mine.ID || changed.Version != 2 || changed.Filter["changed_since"] != float64(3600) {
			t.Fatalf("the changed view: %+v", changed)
		}
		save(t, ana, map[string]any{"id": mine.ID, "expected_version": 1, "name": "Stale", "filter": map[string]any{}}).
			WantProblem(t, http.StatusConflict, problem.CodeVersionConflict)
		del(ana, mine).WantProblem(t, http.StatusConflict, problem.CodeVersionConflict)
		ana.Call("view.delete", apitest.P{"ws": "PA", "id": changed.ID}, map[string]any{}).
			WantProblem(t, http.StatusPreconditionRequired, problem.CodeVersionRequired)
		// Null is no version: the schema refuses it, as ticket.transition's.
		ana.Call("view.delete", apitest.P{"ws": "PA", "id": changed.ID}, map[string]any{"expected_version": nil}).
			WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		var out api.ViewDeleteOut
		del(ana, changed).WantSuccess(t).JSON(t, &out)
		if out.Deleted != mine.ID {
			t.Fatalf("deleted %q; want %s", out.Deleted, mine.ID)
		}
		if got, want := names(t, ana), "ana:Agents,"+team.Owner+":Team"; got != want {
			t.Fatalf("after the delete: %s; want %s", got, want)
		}
		w.Check(t)
	})
}

// TestViewRules refuses a filter past 1 KB or with a fraction, a name the
// person uses already, and a view past the 50 a person keeps (view_limit).
func TestViewRules(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := world(t, eng)
		ana := w.Human("ana", apitest.Member, "PA")
		field := func(r *apitest.Response, want string) {
			t.Helper()
			if p := r.WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed); p.Field != want {
				t.Fatalf("refused on %q: %s; want %s", p.Field, p.Detail, want)
			}
		}
		field(save(t, ana, map[string]any{"name": "Big", "filter": map[string]any{"q": strings.Repeat("a", view.FilterMax)}}), "filter")
		field(save(t, ana, map[string]any{"name": "Half", "filter": map[string]any{"n": 1.5}}), "filter")
		saved(t, ana, map[string]any{"name": "Fits", "filter": map[string]any{"q": strings.Repeat("a", view.FilterMax-10)}})
		field(save(t, ana, map[string]any{"name": "Fits", "filter": map[string]any{}}), "name")

		for i := 1; i < view.MaxPerPerson; i++ {
			saved(t, ana, map[string]any{"name": fmt.Sprintf("View %02d", i), "filter": map[string]any{}})
		}
		save(t, ana, map[string]any{"name": "One more", "filter": map[string]any{}}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTooManyViews)
		saved(t, w.Lead(), map[string]any{"name": "One more", "filter": map[string]any{}})
	})
}

// TestViewAuthority: only an admin shares a view (view_share_admin); only
// its owner changes a view, and its owner or, once shared, an admin
// deletes it (view_owner).
func TestViewAuthority(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := world(t, eng)
		lead := w.Lead()
		ana := w.Human("ana", apitest.Member, "PA")
		bo := w.Human("bo", apitest.Member, "PA")
		cy := w.Human("cy", apitest.Admin, "PA")

		t.Run("share", func(t *testing.T) {
			p := save(t, ana, map[string]any{"name": "Shared", "filter": map[string]any{}, "shared": true}).
				WantProblem(t, http.StatusForbidden, problem.CodeAccessRequired)
			if p.WhoCan == nil || len(p.WhoCan.Actors) == 0 {
				t.Fatalf("the refusal names no admin: %+v", p)
			}
		})
		t.Run("owner", func(t *testing.T) {
			own := saved(t, ana, map[string]any{"name": "Ana's", "filter": map[string]any{}})
			save(t, bo, map[string]any{"id": own.ID, "expected_version": 1, "name": "Taken", "filter": map[string]any{}}).
				WantProblem(t, http.StatusNotFound, problem.CodeNotFound)
			del(bo, own).WantProblem(t, http.StatusNotFound, problem.CodeNotFound)
			del(cy, own).WantProblem(t, http.StatusNotFound, problem.CodeNotFound)

			shared := saved(t, lead, map[string]any{"name": "Board", "filter": map[string]any{}, "shared": true})
			save(t, cy, map[string]any{"id": shared.ID, "expected_version": 1, "name": "Mine now", "filter": map[string]any{}}).
				WantProblem(t, http.StatusNotFound, problem.CodeNotFound)
			del(bo, shared).WantProblem(t, http.StatusForbidden, problem.CodeAccessRequired)
			del(cy, shared).WantSuccess(t)
			del(ana, own).WantSuccess(t)
		})
	})
}
