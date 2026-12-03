package identity_test

import (
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/config"
	"baton/internal/store"
	"baton/internal/testenv"
)

// R364 (BAT-133): setup names the first workspace. A first start makes no
// workspace; setup.complete takes the workspace's key, by workspace.create's
// rules, and its name, and makes it with the first operator its admin,
// holding role owner.
func TestSetupNamesFirstWorkspace(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.NewBare(t, engine)
		if n := count(t, w, "workspace"); n != 0 {
			t.Fatalf("a first start made %d workspaces before setup, want none", n)
		}
		setup := w.Anonymous().WithToken(apitest.LinkToken(w.SetupLink()))
		pw := newPassword()
		for _, b := range []body{
			{"handle": "lead", "password": pw},
			{"handle": "lead", "password": pw, "workspace_key": "acme", "workspace_name": "Acme"},
			{"handle": "lead", "password": pw, "workspace_key": "A", "workspace_name": "Acme"},
			{"handle": "lead", "password": pw, "workspace_key": "ACME", "workspace_name": ""},
		} {
			setup.Call("setup.complete", nil, b).WantProblem(t, http.StatusBadRequest, "validation_failed")
		}
		r := setup.Call("setup.complete", nil, body{"handle": "lead", "password": pw, "workspace_key": "ACME", "workspace_name": "Acme"}).
			WantStatus(t, http.StatusCreated)
		lead := w.SignedIn(r, "lead", pw)
		var out api.WorkspaceListOut
		lead.Call("workspace.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
		if len(out.Workspaces) != 1 || out.Workspaces[0].Key != "ACME" || out.Workspaces[0].Name != "Acme" {
			t.Errorf("workspace.list after setup: %+v, want ACME alone", out.Workspaces)
		}
		if n := count(t, w, `membership m JOIN workspace ws ON ws.id = m.workspace_id JOIN actor a ON a.id = m.actor_id
			WHERE ws.key = 'ACME' AND a.handle = 'lead' AND m.access = 'admin' AND m.role_labels = '["owner"]'`); n != 1 {
			t.Errorf("lead is ACME's admin with role owner %d times, want once", n)
		}
		lead.Call("ticket.create", apitest.P{"ws": "ACME"}, body{"title": "The first ticket"}).WantStatus(t, http.StatusCreated)
		w.Check(t)
	})
}

// R364 (BAT-133): with --demo, Project A exists before setup with no
// admin. setup.complete refuses the key PA as already used, naming
// workspace_key, and with a key of its own makes that workspace; the
// operator is admin with role owner of both.
func TestSetupKeyTakenWithDemo(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.NewBare(t, engine, apitest.WithConfig(func(c *config.Config) { c.Demo = true }))
		setup := w.Anonymous().WithToken(apitest.LinkToken(w.SetupLink()))
		pw := newPassword()
		p := setup.Call("setup.complete", nil, body{"handle": "lead", "password": pw, "workspace_key": "PA", "workspace_name": "Mine"}).
			WantProblem(t, http.StatusBadRequest, "validation_failed")
		if p.Field != "workspace_key" || !strings.Contains(p.Detail, "already used") {
			t.Errorf("setup.complete with the key PA: field %q, detail %q; want workspace_key already used", p.Field, p.Detail)
		}
		r := setup.Call("setup.complete", nil, body{"handle": "lead", "password": pw, "workspace_key": "ACME", "workspace_name": "Acme"}).
			WantStatus(t, http.StatusCreated)
		lead := w.SignedIn(r, "lead", pw)
		var out api.WorkspaceListOut
		lead.Call("workspace.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
		var keys []string
		for _, ws := range out.Workspaces {
			keys = append(keys, ws.Key)
		}
		if strings.Join(keys, ",") != "PA,ACME" && strings.Join(keys, ",") != "ACME,PA" {
			t.Errorf("workspace.list after setup: %v, want PA and ACME", keys)
		}
		if n := count(t, w, `membership m JOIN actor a ON a.id = m.actor_id
			WHERE a.handle = 'lead' AND m.access = 'admin' AND m.role_labels = '["owner"]'`); n != 2 {
			t.Errorf("lead is admin with role owner of %d workspaces, want 2", n)
		}
		w.Check(t)
	})
}
