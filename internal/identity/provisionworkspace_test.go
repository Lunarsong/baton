package identity_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/config"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// makeWS has c make the workspace key, Space key, under the grant g.
func makeWS(c *apitest.Client, g, key string, more body) *apitest.Response {
	b := body{"idempotency_key": useKey(), "grant": g, "key": key, "name": "Space " + key}
	for k, v := range more {
		b[k] = v
	}
	return c.Call("provision.workspace_create", nil, b)
}

// granted is a world where lead lets coord-1, over box-c, make workspaces.
func granted(t *testing.T, engine store.Engine, more body, opts ...apitest.Option) (*apitest.World, *apitest.Client, string) {
	t.Helper()
	w := realWorld(t, engine, opts...)
	coord := coordinator(w)
	return w, coord, giveWG(t, w.Lead(), wgBody(connectionOf(t, w, "coord-1", "box-c"), more)).Grant.ID
}

// exceeded is the refusal of a use past the grant, its field and detail.
func exceeded(t *testing.T, r *apitest.Response, field, detail string) {
	t.Helper()
	p := r.WantProblem(t, http.StatusForbidden, problem.CodeGrantExceeded)
	if len(p.Violations) != 1 || p.Violations[0].Field != field || !strings.Contains(p.Violations[0].Detail, detail) {
		t.Errorf("refused with %+v, want one of %s that says %q", p.Violations, field, detail)
	}
}

// TestProvisionWorkspace: under a grant an agent makes a workspace whose
// admin is the giver, and joins it as the ordinary member the grant says;
// every event of it names the grant (guard workspace_grant_stamp), and the
// grant makes no more than its giver allowed (guard workspace_grant_count),
// whose keys start as it says (guard workspace_grant_prefix).
func TestProvisionWorkspace(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w, coord, g := granted(t, engine, body{"max_count": 2, "key_prefix": "X"})
		lead := w.Lead()
		exceeded(t, makeWS(coord, g, "YA", nil), "key", "starts with X")
		makeWS(coord, g, "XA", body{"name": "Space\u202eA"}).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)

		key := useKey()
		var out, again api.ProvisionWorkspaceCreateOut
		makeWS(coord, g, "XA", body{"idempotency_key": key}).WantStatus(t, http.StatusCreated).JSON(t, &out)
		makeWS(coord, g, "XA", body{"idempotency_key": key}).WantSuccess(t).JSON(t, &again)
		if out.Workspace.Key != "XA" || out.Left != 1 || !out.Joined || again != out {
			t.Errorf("made %+v, then %+v", out, again)
		}
		ws := one[int64](t, w, "SELECT id FROM workspace WHERE key = 'XA'")
		for who, want := range map[string]string{"lead": `admin ["owner"]`, "coord-1": `agent ["implementer"]`} {
			if got := one[string](t, w, "SELECT access || ' ' || role_labels FROM membership WHERE workspace_id = ? AND actor_id = ?", ws, w.ActorID(who)); got != want {
				t.Errorf("%s is %s, want %s", who, got, want)
			}
		}
		for _, e := range []struct {
			stream int64
			typ    string
			n      int
		}{{0, "workspace.created", 1}, {0, "connection.updated", 1}, {ws, "config.changed", 1}, {ws, "member.added", 2}} {
			if n := count(t, w, "event WHERE workspace_id = ? AND type = ? AND actor_id = ? AND payload LIKE ?", e.stream, e.typ, w.ActorID("coord-1"),
				`%"workspace_grant":"`+g+`"%`); n != e.n {
				t.Errorf("%d %s of coord-1 name the grant, want %d", n, e.typ, e.n)
			}
		}
		// The session that made it reaches it no more than any other new
		// workspace; one started now does.
		coord.Call("workspace.get", apitest.P{"ws": "XA"}, nil).WantStatus(t, http.StatusForbidden)
		startSession(t, w, coord, map[string]string{"XA": "implementer"}).Call("workspace.get", apitest.P{"ws": "XA"}, nil).WantStatus(t, http.StatusOK)

		makeWS(coord, g, "XC", nil).WantStatus(t, http.StatusCreated)
		exceeded(t, makeWS(coord, g, "XE", nil), "grant", "2 workspaces are made")
		r := listWG(t, lead, nil).Grants[0]
		if r.State != "used_up" || r.UsedCount != 2 || len(r.Made) != 2 || r.Made[0].Workspace != "XA" || r.Made[1].Workspace != "XC" || r.Made[0].At == 0 {
			t.Errorf("lead reads %+v", r)
		}
		w.Check(t)
	})
}

// TestProvisionWorkspaceAlone: a grant without join makes a workspace that
// the agent is not in.
func TestProvisionWorkspaceAlone(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w, coord, g := granted(t, engine, body{"join": nil})
		var out api.ProvisionWorkspaceCreateOut
		makeWS(coord, g, "XA", nil).WantStatus(t, http.StatusCreated).JSON(t, &out)
		if n := count(t, w, "membership m JOIN workspace w ON w.id = m.workspace_id WHERE w.key = 'XA'"); out.Joined || n != 1 {
			t.Errorf("made %+v with %d members, want the giver alone", out, n)
		}
		// With no one let in, what the connection holds doesn't matter.
		exec(t, w, `UPDATE connection SET scopes = '["provision","read","write","decide"]' WHERE host_label = 'box-c'`)
		makeWS(coord, g, "XC", nil).WantStatus(t, http.StatusCreated)
	})
}

// TestProvisionWorkspaceRefused: what no use of a grant does: another
// connection's of the same agent or another agent's (guard
// workspace_grant_own), once it expired, at that very moment (guard
// workspace_grant_expiry), once ended, while its giver has no right to run
// the server whoever recorded that (guard workspace_grant_recheck), or
// while the connection holds other permissions than the giver read (guard
// workspace_grant_pinned). None makes or counts anything.
func TestProvisionWorkspaceRefused(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w, coord, g := granted(t, engine, nil)
		lead := w.Lead()
		second := w.Agent("coord-1", "box-d", "coordinator", apitest.WithScopes("read", "write", "provision"))
		other := w.Agent("impl-1", "box-i", "implementer", apitest.WithScopes("read", "write", "provision"))
		none := "wg_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"
		want := makeWS(coord, none, "XA", nil).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		for who, c := range map[string]*apitest.Client{"coord-1 on box-d": second, "impl-1": other} {
			p := makeWS(c, g, "XA", nil).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
			if strings.ReplaceAll(p.Detail, g, none) != want.Detail || p.Fix != want.Fix {
				t.Errorf("%s: %q, want what an unknown grant gets, %q", who, p.Detail, want.Detail)
			}
		}
		w.Agent("impl-2", "box-j", "implementer").Call("provision.workspace_create", nil,
			body{"idempotency_key": useKey(), "grant": g, "key": "XA", "name": "Space"}).WantProblem(t, http.StatusForbidden, problem.CodeScopeMissing)

		expires := one[int64](t, w, "SELECT expires_at FROM workspace_grant WHERE id = ?", g)
		exec(t, w, "UPDATE workspace_grant SET expires_at = ? WHERE id = ?", w.Clock.NowMs(), g)
		exceeded(t, makeWS(coord, g, "XA", nil), "grant", "expired")
		exec(t, w, "UPDATE workspace_grant SET expires_at = ? WHERE id = ?", expires, g)
		exec(t, w, "UPDATE connection SET expires_at = ? WHERE host_label = 'box-c'", w.Clock.NowMs())
		if r := listWG(t, lead, nil).Grants[0]; r.State != "expired" {
			t.Errorf("once its connection expired: %+v", r)
		}
		exec(t, w, "UPDATE connection SET expires_at = NULL WHERE host_label = 'box-c'")

		held := one[string](t, w, "SELECT scopes FROM connection WHERE host_label = 'box-c'")
		exec(t, w, `UPDATE connection SET scopes = '["decide","provision","read","write"]' WHERE host_label = 'box-c'`)
		exceeded(t, makeWS(coord, g, "XA", nil), "grant", "holds decide, provision, read, write by now")
		if r := listWG(t, lead, nil).Grants[0]; r.State != "live" || !r.JoinChanged {
			t.Errorf("once the connection changed: %+v", r)
		}
		exec(t, w, "UPDATE connection SET scopes = ? WHERE host_label = 'box-c'", held)

		// A role that is a power by the time of the use (guard workspace_join_roles).
		exec(t, w, `UPDATE workspace_grant SET join_roles = '["coordinator"]' WHERE id = ?`, g)
		exceeded(t, makeWS(coord, g, "XA", nil), "grant", "as coordinator")
		exec(t, w, `UPDATE workspace_grant SET join_roles = '["implementer"]' WHERE id = ?`, g)

		// As a program that knows no workspace grants would record it.
		for _, set := range []string{"operator = 0", "disabled_at = 1"} {
			exec(t, w, "UPDATE actor SET "+set+" WHERE handle = 'lead'")
			exceeded(t, makeWS(coord, g, "XA", nil), "grant", "lead, who gave it, no longer runs this server")
			exec(t, w, "UPDATE actor SET operator = 1, disabled_at = NULL WHERE handle = 'lead'")
		}
		w.RunJob(t, "secevent.flush")
		if n := count(t, w, "security_event WHERE code = 'grant_exceeded'"); n == 0 {
			t.Error("no refusal left a security event")
		}

		lead.Call("workspace_grant.end", apitest.P{"id": g}, body{}).WantStatus(t, http.StatusOK)
		exceeded(t, makeWS(coord, g, "XA", nil), "grant", "a person ended it")
		if n := count(t, w, "workspace WHERE key LIKE 'X%'") + one[int](t, w, "SELECT used_count FROM workspace_grant WHERE id = ?", g); n != 0 {
			t.Errorf("%d workspaces and uses, want none", n)
		}

		// One over a connection that expires sooner says that date, and the
		// form is told it before; a connection that never does says none.
		soon := w.Clock.NowMs() + 3600*1000
		exec(t, w, "UPDATE connection SET expires_at = ? WHERE host_label = 'box-c'", soon)
		if o := giveWG(t, lead, wgBody(connectionOf(t, w, "coord-1", "box-c"), nil)); o.ExpiresAt != soon {
			t.Errorf("expires at %d, its connection at %d", o.ExpiresAt, soon)
		}
		for _, o := range listWG(t, lead, apitest.P{"connections": "true"}).Connections {
			if want := map[string]int64{"box-c": soon}[o.HostLabel]; o.ExpiresAt != want {
				t.Errorf("the form is told %+v, want %d", o, want)
			}
		}
	})
}

// TestProvisionWorkspaceLikes: a grant makes no workspace whose key or name
// could be read as another's, archived ones included (guard
// workspace_grant_likes). The answer is the same as a used key's, byte for
// byte, so that it doesn't tell which keys exist (guard
// workspace_grant_alike); each try leaves a security event that names the
// operation, and counts towards the connection's writes a minute.
func TestProvisionWorkspaceLikes(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		const writes = 12
		w, coord, g := granted(t, engine, nil, apitest.WithConfig(func(c *config.Config) { c.RateWrites = writes }))
		lead := w.Lead()
		lead.Call("workspace.create", nil, body{"key": "OB1", "name": "Harbour", "admin": "lead"}).WantStatus(t, http.StatusCreated)
		lead.Call("workspace.create", nil, body{"key": "ATLAS", "name": "Atlas", "admin": "lead"}).WantStatus(t, http.StatusCreated)
		lead.Call("workspace.archive", apitest.P{"ws": "OB1"}, body{}).WantStatus(t, http.StatusOK)
		recorded := func() int64 {
			w.RunJob(t, "secevent.flush")
			return one[int64](t, w, "SELECT COALESCE(SUM(count), 0) FROM security_event WHERE code = 'grant_exceeded' AND operation = 'provision.workspace_create'")
		}
		var first string
		for i, b := range []body{{"key": "ATLAS"}, {"key": "OB1"}, {"key": "OBI"}, {"key": "ATLA5"}, {"key": "ATLASX"}, {"key": "QUAY", "name": " harbour"}} {
			before := recorded()
			r := makeWS(coord, g, b["key"].(string), b)
			exceeded(t, r, "key", "could be read as another's")
			if i == 0 {
				first = string(r.Body)
			}
			if string(r.Body) != first {
				t.Errorf("%v is refused with %s, and a used key with %s", b, r.Body, first)
			}
			if n := recorded(); n != before+1 {
				t.Errorf("%v left %d security events, want 1", b, n-before)
			}
		}
		limited := 0
		for range writes {
			if makeWS(coord, g, "ATLAS", nil).Status == http.StatusTooManyRequests {
				limited++
			}
		}
		if limited == 0 {
			t.Error("refused tries never met the limit of writes a minute")
		}
		if n := one[int](t, w, "SELECT used_count FROM workspace_grant WHERE id = ?", g); n != 0 {
			t.Errorf("used_count %d", n)
		}
	})
}

// TestProvisionWorkspaceRaces: uses at once never pass the count, one key
// is made once, a repeated call counts once, and none is made once the
// grant has ended.
func TestProvisionWorkspaceRaces(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w, coord, g := granted(t, engine, body{"max_count": 4})
		lead := w.Lead()
		// at runs n calls at once and counts their statuses.
		at := func(n int, call func(i int) *apitest.Response) map[int]int {
			got := make([]int, n)
			var wg sync.WaitGroup
			for i := range n {
				wg.Go(func() { got[i] = call(i).Status })
			}
			wg.Wait()
			out := map[int]int{}
			for _, s := range got {
				out[s]++
			}
			return out
		}
		used := func() int { return one[int](t, w, "SELECT used_count FROM workspace_grant WHERE id = ?", g) }

		key := useKey()
		at(4, func(int) *apitest.Response { return makeWS(coord, g, "XA", body{"idempotency_key": key}) })
		if n := used(); n != 1 {
			t.Errorf("one call sent 4 times at once: used_count %d", n)
		}
		if got := at(4, func(int) *apitest.Response { return makeWS(coord, g, "XC", nil) }); got[http.StatusCreated] != 1 || got[http.StatusForbidden] != 3 {
			t.Errorf("4 calls for one key: %v", got)
		}
		if got := at(5, func(i int) *apitest.Response { return makeWS(coord, g, fmt.Sprintf("X%c", 'D'+i), nil) }); got[http.StatusCreated] != 2 || got[http.StatusForbidden] != 3 {
			t.Errorf("5 calls for the last 2: %v", got)
		}
		if n, made := used(), count(t, w, "workspace WHERE key LIKE 'X%'"); n != 4 || made != 4 {
			t.Errorf("used_count %d, %d workspaces, want 4 and 4", n, made)
		}

		g = giveWG(t, lead, wgBody(connectionOf(t, w, "coord-1", "box-c"), body{"max_count": 5, "join": nil})).Grant.ID
		// 4 uses of 5, so that the grant always stands to be ended.
		at(5, func(i int) *apitest.Response {
			if i == 3 {
				return lead.Call("workspace_grant.end", apitest.P{"id": g}, body{}).WantStatus(t, http.StatusOK)
			}
			return makeWS(coord, g, fmt.Sprintf("Q%c", 'D'+i), nil)
		})
		if n := count(t, w, `event u JOIN event e ON e.workspace_id = 0 AND e.object_id = u.object_id AND e.type = 'workspace_grant.ended'
			WHERE u.workspace_id = 0 AND u.object_id = ? AND u.type = 'workspace_grant.used' AND u.seq > e.seq`, g); n != 0 {
			t.Errorf("%d workspaces made after the grant ended", n)
		}
		if n, made := used(), count(t, w, "workspace WHERE key LIKE 'Q%'"); n != made {
			t.Errorf("used_count %d, %d workspaces", n, made)
		}
		w.Audit(t)
	})
}

// failingJoiner lets no one in.
type failingJoiner struct{}

func (failingJoiner) Join(*core.Cmd, string, string, string, []string) error {
	return problem.RequestClosed("No one is let in.", "join_changed")
}

// TestProvisionWorkspaceWhole: when the agent can't be let in, nothing of
// the use stands: no workspace, no count, no event.
func TestProvisionWorkspaceWhole(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w, coord, g := granted(t, engine, nil)
		old := core.Joiner()
		t.Cleanup(func() { core.UseWorkspaceJoiner(old) })
		core.UseWorkspaceJoiner(failingJoiner{})
		before := head(t, w, 0)
		makeWS(coord, g, "XA", nil).WantProblem(t, http.StatusConflict, problem.CodeRequestClosed)
		if n := count(t, w, "workspace WHERE key = 'XA'") + one[int](t, w, "SELECT used_count FROM workspace_grant WHERE id = ?", g); n != 0 || head(t, w, 0) != before {
			t.Errorf("%d workspaces and uses, and %d events", n, head(t, w, 0)-before)
		}
		core.UseWorkspaceJoiner(old)
		makeWS(coord, g, "XA", nil).WantStatus(t, http.StatusCreated)
		if r := listWG(t, coord, nil).Grants[0]; len(r.Made) != 1 || r.Made[0].Workspace != "XA" {
			t.Errorf("coord-1 reads %+v", r)
		}
	})
}

// TestProvisionWorkspaceChecked: Check tells the giver, and no one else, of
// each workspace an agent made under their grant, also once they archived
// it (guard workspace_grant_check).
func TestProvisionWorkspaceChecked(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w, coord, g := granted(t, engine, nil)
		lead, other := w.Lead(), secondOperator(t, w)
		makeWS(coord, g, "XA", body{"name": "Project A2"}).WantStatus(t, http.StatusCreated)
		makeWS(coord, g, "XC", body{"name": strings.Repeat("\U0001F6A2", 80)}).WantStatus(t, http.StatusCreated)
		read := func(c *apitest.Client) []api.CheckRow {
			t.Helper()
			var n api.NeedsGetOut
			c.CallQuery("needs.get", nil, url.Values{"section": {"check"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &n)
			var out []api.CheckRow
			for _, sec := range n.Sections {
				for _, r := range sec.Checks {
					if r.Source == api.CheckWorkspaceMade {
						out = append(out, r)
					}
				}
			}
			return out
		}
		rows := read(lead)
		if len(rows) != 2 {
			t.Fatalf("lead's Check: %+v", rows)
		}
		r, want := rows[0], "coord-1 made the workspace XA, Project A2, as you allowed (1 of 3)"
		if r.What != want || r.Workspace != "XA" || r.Object != g || r.Actor != "coord-1" || r.Read != "workspace_grant.list" || r.At == 0 {
			t.Errorf("lead's Check: %+v, want %q", r, want)
		}
		if n := core.EncodedLen(&rows[1]); n > core.RowBudget || !strings.HasSuffix(rows[1].What, "as you allowed (2 of 3)") {
			t.Errorf("a long name's row, %d bytes: %+v", n, rows[1])
		}
		lead.Call("workspace.archive", apitest.P{"ws": "XA"}, body{}).WantStatus(t, http.StatusOK)
		if rows := read(lead); len(rows) != 2 || rows[0].What != want || rows[0].Workspace != "" {
			t.Errorf("once XA is archived, lead's Check: %+v", rows)
		}
		if rows := read(other); len(rows) != 0 {
			t.Errorf("another operator's Check: %+v", rows)
		}
	})
}

// TestAuditVerifyWorkspaceGrants: audit verify finds a workspace an agent
// made under no grant, and a grant whose count, limits or end are not what
// its events say (guard workspace_grant_audit), and passes what uses made
// and what an approved proposal did.
func TestAuditVerifyWorkspaceGrants(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w, coord, g := granted(t, engine, nil)
		makeWS(coord, g, "XA", nil).WantStatus(t, http.StatusCreated)
		makeWS(coord, g, "XC", nil).WantStatus(t, http.StatusCreated)
		w.Audit(t)
		names := []string{"a workspace an agent made without its workspace_grant.used", "a workspace grant whose used_count is not its workspace_grant.used events",
			"a workspace grant that allows other than its workspace_grant.created", "a workspace grant that ended without its workspace_grant.ended, or stands after it"}
		failing := func() []string {
			var out []string
			for _, m := range w.App.Modules {
				for _, c := range m.Checks {
					if m.Name == "identity" && slices.Contains(names, c.Name) && c.Run(context.Background(), w.Store().R) != nil {
						out = append(out, c.Name)
					}
				}
			}
			return out
		}
		exec(t, w, "UPDATE workspace SET created_by = ? WHERE key = ?", w.ActorID("coord-1"), apitest.PA)
		if got := failing(); !slices.Equal(got, names[:1]) {
			t.Errorf("an agent's workspace under no grant fails %q, want %q", got, names[:1])
		}
		exec(t, w, "UPDATE workspace SET created_by = 'system' WHERE key = ?", apitest.PA)
		exec(t, w, "UPDATE workspace_grant SET used_count = 3 WHERE id = ?", g)
		if got := failing(); !slices.Equal(got, names[1:2]) {
			t.Errorf("a wrong count fails %q, want %q", got, names[1:2])
		}
		exec(t, w, "UPDATE workspace_grant SET used_count = 2 WHERE id = ?", g)
		// Each limit the giver set, and the end, edited in the database.
		w.Lead().Call("workspace_grant.end", apitest.P{"id": g}, body{}).WantStatus(t, http.StatusOK)
		giveWG(t, w.Lead(), wgBody(connectionOf(t, w, "coord-1", "box-c"), body{"join": nil, "key_prefix": "X"}))
		if got := failing(); len(got) != 0 {
			t.Errorf("grants as given, one ended, fail %q", got)
		}
		for _, e := range []struct{ set, back, name string }{
			{"max_count = 5", "max_count = 3", names[2]}, {"expires_at = expires_at + 1", "expires_at = expires_at - 1", names[2]},
			{"key_prefix = 'X'", "key_prefix = ''", names[2]}, {`join_roles = '["reviewer"]'`, `join_roles = '["implementer"]'`, names[2]},
			{"giver = agent_id", "giver = created_by", names[2]}, {"ended_at = NULL", "ended_at = 1", names[3]},
		} {
			exec(t, w, "UPDATE workspace_grant SET "+e.set+" WHERE id = ?", g)
			if got := failing(); !slices.Equal(got, []string{e.name}) {
				t.Errorf("%s fails %q, want %q", e.set, got, e.name)
			}
			exec(t, w, "UPDATE workspace_grant SET "+e.back+" WHERE id = ?", g)
		}
	})
}
