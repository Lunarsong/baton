package workspace_test

import (
	"context"
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestMemberLiveConnection (BAT-182): member.get says of an agent whether
// it has a live connection to the workspace, to a viewer too; not once its
// only one is revoked, expired, unconfirmed or to another workspace, or its
// person's account is disabled. A person has no such field, nor has a
// member.list row. Guard: member_live_connection.
func TestMemberLiveConnection(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		plan := w.Agent("plan-1", "box-a", "coordinator")
		w.Human("bob", apitest.Admin, apitest.PA)
		pat := w.Human("pat", apitest.Viewer, apitest.PA)
		live := func(handle string) *bool {
			t.Helper()
			var out api.MemberGetOut
			pat.Call("member.get", apitest.P{"ws": apitest.PA, "handle": handle}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			return out.Member.LiveConnection
		}
		exec := func(q string, args ...any) {
			t.Helper()
			if _, err := w.Store().W.ExecContext(context.Background(), q, args...); err != nil {
				t.Fatal(err)
			}
		}
		want := func(what string, is bool) {
			t.Helper()
			if v := live("plan-1"); v == nil || *v != is {
				t.Errorf("%s: live_connection %v; want %v", what, v, is)
			}
		}
		want("connected", true)
		if v := live("bob"); v != nil {
			t.Errorf("a person's live_connection: %v; want none", *v)
		}
		var list api.MemberListOut
		pat.Call("member.list", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		for _, m := range list.Members {
			if m.LiveConnection != nil {
				t.Errorf("member.list's row of %s has live_connection", m.Handle)
			}
		}
		now, id := w.Clock.NowMs(), plan.ConnectionID
		var spaces, person string
		var confirmed int64
		if err := w.Store().R.QueryRowContext(context.Background(), "SELECT workspaces, responsible_human, responsible_confirmed_at FROM connection WHERE id = ?", id).
			Scan(&spaces, &person, &confirmed); err != nil {
			t.Fatal(err)
		}
		for _, c := range []struct {
			what, set string
			to, was   any
		}{
			{"revoked", "UPDATE connection SET revoked_at = ? WHERE id = ?", now, nil},
			{"expired", "UPDATE connection SET expires_at = ? WHERE id = ?", now, nil},
			{"not confirmed", "UPDATE connection SET responsible_confirmed_at = ? WHERE id = ?", nil, confirmed},
			{"to another workspace", "UPDATE connection SET workspaces = ? WHERE id = ?", "[]", spaces},
		} {
			exec(c.set, c.to, id)
			want(c.what, false)
			exec(c.set, c.was, id)
			want("after "+c.what, true)
		}
		exec("UPDATE actor SET disabled_at = ? WHERE id = ?", now, person)
		want("its person disabled", false)
		exec("UPDATE actor SET disabled_at = NULL WHERE id = ?", person)
	})
}
