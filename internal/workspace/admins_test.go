package workspace_test

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestWorkspaceListNamesAdmins (BAT-84): an operator who is no member of a
// workspace reads its admins on its row, those a refusal's who_can names and
// no others: people, admins, not disabled, in a web session. A member, a
// person outside it and an operator's token read none, and a long name keeps
// its place in the row before the admins'.
func TestWorkspaceListNamesAdmins(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		w.Human("ada", apitest.Admin, apitest.PA)
		w.Human("gone", apitest.Admin, apitest.PA)
		exec(t, w, "UPDATE actor SET disabled_at = 1 WHERE handle = 'gone'")
		w.Human("dev-1", apitest.Member, apitest.PA)
		op := w.Human("op-2", apitest.Member, apitest.PB)
		exec(t, w, "UPDATE actor SET operator = 1 WHERE handle = 'op-2'")
		admins := func(l *api.WorkspaceListOut, key string) []string {
			for _, s := range l.Workspaces {
				if s.Key == key {
					return s.Admins
				}
			}
			return nil
		}
		read := func(c *apitest.Client) *api.WorkspaceListOut {
			var l api.WorkspaceListOut
			c.Call("workspace.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &l)
			return &l
		}
		l := read(op)
		if got := admins(l, apitest.PA); !reflect.DeepEqual(got, []string{"ada", "lead"}) {
			t.Errorf("an operator outside PA reads its admins as %v; want ada and lead", got)
		}
		if got := admins(l, apitest.PB); got != nil {
			t.Errorf("an operator who is a member of PB reads its admins as %v on its row; want none", got)
		}
		for who, c := range map[string]*apitest.Client{"a member": w.Human("dev-2", apitest.Member, apitest.PA), "a person outside": w.Human("dev-3", apitest.Member)} {
			for _, s := range read(c).Workspaces {
				if s.Admins != nil {
					t.Errorf("%s reads %s's admins as %v; want none", who, s.Key, s.Admins)
				}
			}
		}
		token := &core.Actor{ID: w.ActorID("op-2"), Handle: "op-2", Kind: core.KindHuman, Cred: core.CredSessionToken, Operator: true, Scopes: []string{"read"}}
		reply, err := w.App.Deps.Core.ExecuteAs(context.Background(), "workspace.list", token, &api.WorkspaceListIn{})
		if err != nil {
			t.Fatal(err)
		}
		if got := admins(reply.Value.(*api.WorkspaceListOut), apitest.PA); got != nil {
			t.Errorf("an operator's token reads PA's admins as %v; want none", got)
		}

		// Five admins at the longest handle beside a long name: as many as
		// fit the row, and the name is what it is without them.
		for _, c := range "01234" {
			w.Human("a"+strings.Repeat(string(c), 39), apitest.Admin, apitest.PA)
		}
		exec(t, w, "UPDATE workspace SET name = '"+strings.Repeat("é", 80)+"' WHERE key = 'PA'")
		for _, s := range read(op).Workspaces {
			if s.Key != apitest.PA {
				continue
			}
			if n := core.EncodedLen(&s); n > core.RowBudget || len(s.Admins) == 0 || len(s.Admins) >= 5 || len(s.Name) != 160 || s.Truncated {
				t.Errorf("a row with five long admins is %d bytes with %d of them, a name of %d, truncated %v; want at most %d, some of them, the name whole", n, len(s.Admins), len(s.Name), s.Truncated, core.RowBudget)
			}
		}
	})
}
