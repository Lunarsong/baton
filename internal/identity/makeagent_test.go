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
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/identity"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// makes has c make the agent handle, for the workspace ws unless it is "".
func makes(c *apitest.Client, handle, ws string, more body) *apitest.Response {
	b := body{"idempotency_key": useKey(), "handle": handle}
	if ws != "" {
		b["workspace"], b["roles"] = ws, []string{"implementer"}
	}
	for k, v := range more {
		b[k] = v
	}
	return c.Call("agent.create", nil, b)
}

// noneMade fails t when an account has the handle.
func noneMade(t *testing.T, w *apitest.World, handle string) {
	t.Helper()
	if n := count(t, w, "actor WHERE handle = ?", handle); n != 0 {
		t.Errorf("%s was made all the same", handle)
	}
}

// TestAdminMakesAgent (BAT-D140 A): a workspace's admin who doesn't run the
// server makes an agent for it, the account and its membership in one
// write, once for a retry; for no workspace, another's or one that isn't
// there they are refused, each leaving a security event (guard
// agent_make_scope); an operator makes one with or without a workspace.
func TestAdminMakesAgent(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead, pat := w.Lead(), w.Human("pat", apitest.Admin, apitest.PA)
		member := w.Human("mem-9", apitest.Member, apitest.PA)
		key := useKey()
		for range 2 {
			makes(pat, "rev-13", apitest.PA, body{"idempotency_key": key}).WantSuccess(t)
		}
		id := one[string](t, w, "SELECT id FROM actor WHERE handle = 'rev-13'")
		if got := one[string](t, w, "SELECT access || ' ' || role_labels || ' ' || version FROM membership WHERE actor_id = ?", id); got != `agent ["implementer"] 1` {
			t.Errorf("rev-13 is a member as %s", got)
		}
		if n := count(t, w, `actor a JOIN workspace w ON w.id = a.made_for WHERE a.id = ? AND w.key = 'PA' AND a.admin_made = 1 AND a.created_by = ?`, id, w.ActorID("pat")); n != 1 {
			t.Error("the account doesn't say that pat made it for PA as its admin")
		}
		if n := count(t, w, "event WHERE type = 'agent.created' AND object_id = ? AND payload LIKE '%\"by_admin\":true%' AND payload LIKE '%\"made_for\":\"PA\"%'", id); n != 1 {
			t.Error("agent.created doesn't say so")
		}
		for i, r := range []*apitest.Response{makes(pat, "rev-14", "", nil), makes(pat, "rev-14", apitest.PB, nil), makes(pat, "rev-14", "NONE", nil),
			makes(member, "rev-14", apitest.PA, nil)} {
			p := r.WantProblem(t, http.StatusForbidden, problem.CodeAccessRequired)
			if p.WhoCan == nil || !slices.Contains(p.WhoCan.Actors, "lead") {
				t.Errorf("refusal %d names %+v, want lead", i, p.WhoCan)
			}
		}
		noneMade(t, w, "rev-14")
		w.RunJob(t, "secevent.flush")
		if n := one[int](t, w, "SELECT COALESCE(SUM(count), 0) FROM security_event WHERE operation = 'agent.create' AND code = 'access_required'"); n != 4 {
			t.Errorf("%d security events of 4 refusals", n)
		}
		makes(lead, "rev-15", "", nil).WantStatus(t, http.StatusCreated)
		makes(lead, "rev-16", apitest.PB, nil).WantStatus(t, http.StatusCreated)
		makes(lead, "rev-17", "NONE", nil).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		if n := count(t, w, "actor WHERE handle IN ('rev-15', 'rev-16') AND admin_made = 0"); n != 2 {
			t.Error("an operator's agents are counted as an admin's")
		}
		w.Check(t)
	})
}

// TestAgentHandleReadsAsAnother: a handle that could be taken for one that
// exists is refused to an admin, naming that one only when they may see it
// (guards agent_make_likes, agent_make_like_seen); an operator confirms it.
func TestAgentHandleReadsAsAnother(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead, pat := w.Lead(), w.Human("pat", apitest.Admin, apitest.PA)
		makes(lead, "rev-13", apitest.PA, nil).WantStatus(t, http.StatusCreated)
		makes(lead, "bot-0", apitest.PB, nil).WantStatus(t, http.StatusCreated)
		for _, h := range []string{"rev-l3", "rev-i3", "rev_13", "rev13"} {
			p := makes(pat, h, apitest.PA, nil).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
			if p.Field != "handle" || !strings.Contains(p.Detail, "taken for rev-13") || p.Extra["like"] != "rev-13" {
				t.Errorf("%s: %+v", h, p)
			}
			noneMade(t, w, h)
		}
		r := makes(pat, "b0t.o", apitest.PA, nil)
		if p := r.WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed); p.Field != "handle" || strings.Contains(string(r.Body), "bot-0") {
			t.Errorf("the refusal tells of bot-0, or doesn't name the handle: %s", r.Body)
		}
		if p := makes(pat, "rev-13", apitest.PA, nil).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed); p.Extra["taken"] != true {
			t.Errorf("a handle in use: %+v", p)
		}
		if n := refusals(t, w, problem.CodeValidationFailed); n != 6 {
			t.Errorf("%d security events of 6 handles refused", n)
		}
		makes(pat, "rev-14", apitest.PA, nil).WantStatus(t, http.StatusCreated)
		for _, h := range []string{"build-1.0", "build-10"} {
			makes(pat, h, apitest.PA, nil).WantStatus(t, http.StatusCreated)
		}
		makes(pat, "build-l.0", apitest.PA, nil).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		if p := makes(lead, "rev-13", "", nil).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed); p.Extra["taken"] != true {
			t.Errorf("a handle in use, to an operator: %+v", p)
		}
		p := makes(lead, "rev-l3", "", nil).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeConfirmationRequired)
		if p.Extra["like"] != "rev-13" {
			t.Errorf("lead is told %+v", p.Extra)
		}
		noneMade(t, w, "rev-l3")
		makes(lead, "rev-l3", "", body{"confirm": []string{"like_handle"}}).WantStatus(t, http.StatusCreated)
		w.Check(t)
	})
}

// TestAgentLimit: a workspace's admins together make AgentsMade agents in
// AgentsWindow (guard agent_make_limit); an operator's own count for
// nothing (guard agent_make_own), nor does another workspace's; once the
// first is as old as the window, one more is made.
func TestAgentLimit(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead, pat, sam := w.Lead(), w.Human("pat", apitest.Admin, apitest.PA, apitest.PB), w.Human("sam", apitest.Admin, apitest.PA)
		makes(lead, "op-a", apitest.PA, nil).WantStatus(t, http.StatusCreated)
		for i := range identity.AgentsMade {
			makes([]*apitest.Client{pat, sam}[i%2], fmt.Sprintf("n%c", 'a'+i), apitest.PA, nil).WantStatus(t, http.StatusCreated)
		}
		p := makes(sam, "nx", apitest.PA, nil).WantProblem(t, http.StatusForbidden, problem.CodeAccessRequired)
		first := one[int64](t, w, "SELECT created_at FROM actor WHERE handle = 'na'")
		if fmt.Sprint(p.Extra["limit"]) != "10" || int64(p.Extra["next_at"].(float64)) != first+identity.AgentsWindow.Milliseconds() || !slices.Contains(p.WhoCan.Actors, "lead") {
			t.Errorf("past the limit: %+v", p)
		}
		noneMade(t, w, "nx")
		makes(pat, "ny", apitest.PB, nil).WantStatus(t, http.StatusCreated)
		makes(lead, "nz", apitest.PA, nil).WantStatus(t, http.StatusCreated)
		w.Check(t)
		exec(t, w, "UPDATE actor SET created_at = created_at - ? WHERE handle = 'na'", identity.AgentsWindow.Milliseconds())
		makes(sam, "nx", apitest.PA, nil).WantStatus(t, http.StatusCreated)
	})
}

// asksNew has a new device ask for the new agent handle in the workspaces.
func asksNew(t *testing.T, w *apitest.World, n int, handle string, ws ...string) *device {
	t.Helper()
	roles := map[string]string{}
	for _, k := range ws {
		roles[k] = "implementer"
	}
	d := newDevice(n, "box-"+itoa(n))
	return ask(t, w, d, askBody(d, handle, true, roles))
}

// refusals is how many refusals with code the security events hold.
func refusals(t *testing.T, w *apitest.World, code string) int {
	t.Helper()
	w.RunJob(t, "secevent.flush")
	return one[int](t, w, "SELECT COALESCE(SUM(count), 0) FROM security_event WHERE code = ?", code)
}

// TestAdminApprovesNewAgent (BAT-D140 A): a person who administers one of
// the workspaces a request for a new agent names approves it for that one,
// which makes it as agent.create does, and not for several at once (guard
// agent_make_one). A handle that could be taken for another's, and one
// agent too many, are refused, each leaving a security event; the card says
// so before (guard agent_make_card), and an operator may approve both.
func TestAdminApprovesNewAgent(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead, pat, sam := w.Lead(), w.Human("pat", apitest.Admin, apitest.PA, apitest.PB), w.Human("sam", apitest.Admin, apitest.PA)
		ticks := body{"confirm": newTicks}
		d := asksNew(t, w, 1, "rev-21", apitest.PA, apitest.PB)
		if v := card(t, pat, d.out.Request.ID); v.HandleRefused || v.LooksLike != "" || v.Workspaces[0].NextAgentAt != 0 {
			t.Errorf("pat's card of rev-21: %+v", v)
		}
		if p := approve(t, pat, d, ticks).WantProblem(t, http.StatusForbidden, problem.CodeAccessRequired); !slices.Contains(p.WhoCan.Actors, "lead") {
			t.Errorf("rev-21 for PA and PB is refused with %+v", p)
		}
		if n := refusals(t, w, problem.CodeAccessRequired); n != 1 {
			t.Errorf("%d security events of that refusal", n)
		}
		noneMade(t, w, "rev-21")
		var out api.EnrolmentApproveOut
		approve(t, pat, d, body{"confirm": newTicks, "workspaces": []body{{"workspace": apitest.PA, "role": "implementer"}}}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if !out.AgentCreated || out.MembersAdded != 1 {
			t.Errorf("pat's approval: %+v", out)
		}
		if n := count(t, w, `actor a JOIN workspace w ON w.id = a.made_for WHERE a.handle = 'rev-21' AND w.key = 'PA' AND a.admin_made = 1 AND a.created_by = ?`, w.ActorID("pat")); n != 1 {
			t.Error("the account doesn't say that pat made it for PA as its admin")
		}

		// A handle like another's: named only to who may see that one, and not before the code is typed.
		makes(lead, "bot-0", apitest.PB, nil).WantStatus(t, http.StatusCreated)
		like, hidden := asksNew(t, w, 2, "rev-2l", apitest.PA), asksNew(t, w, 3, "b0t-o", apitest.PA)
		if v := card(t, sam, like.out.Request.ID); !v.HandleRefused || v.LooksLike != "rev-21" {
			t.Errorf("sam's card of rev-2l: %+v", v)
		}
		if v := card(t, sam, hidden.out.Request.ID); !v.HandleRefused || v.LooksLike != "" {
			t.Errorf("sam's card of b0t-o: %+v", v)
		}
		approve(t, sam, like, body{"confirm": newTicks, "user_code": "BBBB-BBBB"}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeConfirmationRequired)
		if p := approve(t, sam, like, ticks).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed); p.Field != "agent" || p.Extra["like"] != "rev-21" {
			t.Errorf("rev-2l is refused with %+v", p)
		}
		r := approve(t, sam, hidden, ticks)
		if r.WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed); strings.Contains(string(r.Body), "bot-0") {
			t.Errorf("the refusal tells of bot-0: %s", r.Body)
		}
		noneMade(t, w, "rev-2l")
		noneMade(t, w, "b0t-o")
		if n := refusals(t, w, problem.CodeValidationFailed); n != 2 {
			t.Errorf("%d security events of 2 handles refused", n)
		}
		if v := card(t, lead, like.out.Request.ID); v.HandleRefused || v.LooksLike != "rev-21" {
			t.Errorf("lead's card of rev-2l: %+v", v)
		}
		if p := approve(t, lead, like, ticks).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeConfirmationRequired); fmt.Sprint(p.Extra["needed"]) != "[like_handle]" {
			t.Errorf("lead is asked for %v", p.Extra["needed"])
		}
		approve(t, lead, like, body{"confirm": append([]string{"like_handle"}, newTicks...)}).WantStatus(t, http.StatusOK)

		// The limit, which an approval and agent.create share.
		for i := 1; i < identity.AgentsMade; i++ {
			makes(pat, fmt.Sprintf("n%c", 'a'+i), apitest.PA, nil).WantStatus(t, http.StatusCreated)
		}
		over, before := asksNew(t, w, 4, "nx", apitest.PA, apitest.PB), refusals(t, w, problem.CodeAccessRequired)
		next := one[int64](t, w, "SELECT created_at FROM actor WHERE handle = 'rev-21'") + identity.AgentsWindow.Milliseconds()
		if v := card(t, pat, over.out.Request.ID); v.HandleRefused || v.Workspaces[0].NextAgentAt != next || v.Workspaces[1].NextAgentAt != 0 {
			t.Errorf("pat's card past PA's limit: %+v", v)
		}
		in := func(ws string) body {
			return body{"confirm": newTicks, "workspaces": []body{{"workspace": ws, "role": "implementer"}}}
		}
		if p := approve(t, pat, over, in(apitest.PA)).WantProblem(t, http.StatusForbidden, problem.CodeAccessRequired); int64(p.Extra["next_at"].(float64)) != next {
			t.Errorf("past PA's limit: %+v", p)
		}
		noneMade(t, w, "nx")
		if n := refusals(t, w, problem.CodeAccessRequired); n != before+1 {
			t.Errorf("%d security events of the limit's refusal", n-before)
		}
		approve(t, pat, over, in(apitest.PB)).WantStatus(t, http.StatusOK)
		approve(t, lead, asksNew(t, w, 5, "ny", apitest.PA), ticks).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}

// TestAdminAgentApprovesNoNewAgent: an agent that holds Admin approves a
// request to enrol an agent that exists, and none that makes a new one,
// which a person does (guard agent_make_person). Nor does it make one with
// agent.create, by its session or its connection. It reads no request's card.
func TestAdminAgentApprovesNoNewAgent(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead, adm := w.Lead(), w.Agent("adm-1", "box-a", "implementer")
		w.Agent("impl-1", "box-b", "implementer")
		lead.Call("member.update", apitest.P{"ws": apitest.PA, "handle": "adm-1"}, body{"expected_version": 1, "access": "admin"}).WantSuccess(t)
		approves := func(d *device) *apitest.Response {
			return adm.Call("enrolment.approve", apitest.P{"id": d.out.Request.ID}, body{"expected_version": card(t, lead, d.out.Request.ID).Version,
				"user_code": d.out.UserCode, "confirm": allTicks, "responsible": "lead"})
		}
		known := newDevice(1, "box-c")
		approves(ask(t, w, known, askBody(known, "impl-1", false, map[string]string{apitest.PA: "implementer"}))).WantStatus(t, http.StatusOK)
		before := refusals(t, w, problem.CodeAccessRequired)
		if p := approves(asksNew(t, w, 2, "new-1", apitest.PA)).WantProblem(t, http.StatusForbidden, problem.CodeAccessRequired); !slices.Contains(p.WhoCan.Actors, "lead") {
			t.Errorf("adm-1's approval of a new agent is refused with %+v", p)
		}
		noneMade(t, w, "new-1")
		for _, c := range []*apitest.Client{adm, adm.Connection()} {
			makes(c, "new-2", apitest.PA, nil).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		}
		noneMade(t, w, "new-2")
		adm.Call("enrolment.get", apitest.P{"id": known.out.Request.ID}, nil).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		if n := refusals(t, w, problem.CodeAccessRequired); n != before+1 {
			t.Errorf("%d security events of the refusal", n-before)
		}
		w.Check(t)
	})
}

// waiting returns once n statements wait for a lock on PostgreSQL. SQLite's
// writers wait their turn before they read, so there it returns at once.
func waiting(t *testing.T, w *apitest.World, engine store.Engine, n int) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); engine == store.Postgres; time.Sleep(5 * time.Millisecond) {
		if count(t, w, "pg_stat_activity WHERE wait_event_type = 'Lock' AND datname = current_database()") >= n {
			return
		}
		if time.Now().After(end) {
			t.Fatalf("fewer than %d wait for a lock", n)
		}
	}
}

// TestAgentLimitRace: at one agent short of the limit, two admins who make
// one each and approve a request for one, all at once, make one between
// them (guard agent_make_limit). On PostgreSQL no account is written until
// all three are under way: what keeps them to one is the instance's lock,
// which each takes before it counts, and then the workspace's.
func TestAgentLimitRace(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		pat, sam := w.Human("pat", apitest.Admin, apitest.PA), w.Human("sam", apitest.Admin, apitest.PA)
		for i := 1; i < identity.AgentsMade; i++ {
			makes(pat, fmt.Sprintf("n%c", 'a'+i), apitest.PA, nil).WantStatus(t, http.StatusCreated)
		}
		d := asksNew(t, w, 1, "x-1", apitest.PA)
		v := card(t, sam, d.out.Request.ID)
		calls := []func() *apitest.Response{
			func() *apitest.Response { return makes(pat, "x-2", apitest.PA, nil) },
			func() *apitest.Response { return makes(sam, "x-3", apitest.PA, nil) },
			func() *apitest.Response {
				return sam.Call("enrolment.approve", apitest.P{"id": v.ID}, body{"expected_version": v.Version, "user_code": d.out.UserCode, "confirm": newTicks})
			},
		}
		hold, err := w.Store().W.BeginTx(context.Background(), nil)
		if err == nil && engine == store.Postgres {
			_, err = hold.ExecContext(context.Background(), "LOCK TABLE actor IN SHARE MODE")
		}
		if err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		statuses := make([]int, len(calls))
		for i, call := range calls {
			wg.Go(func() { statuses[i] = call().Status })
		}
		waiting(t, w, engine, len(calls))
		if err := hold.Commit(); err != nil {
			t.Fatal(err)
		}
		wg.Wait()
		made := 0
		for _, s := range statuses {
			if s < 300 {
				made++
			} else if s != http.StatusForbidden {
				t.Errorf("one answered %d", s)
			}
		}
		if n := count(t, w, "actor WHERE admin_made = 1"); made != 1 || n != identity.AgentsMade {
			t.Errorf("%d made at once, %d in all: %v", made, n, statuses)
		}
		w.Check(t)
	})
}

// TestNewAgentAfterRoleTaken: an admin whose role is taken while their new
// agent, or their approval of one, waits for the workspace's lock is refused
// it. SQLite holds one writer for the whole file, so there it waits sooner.
func TestNewAgentAfterRoleTaken(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		pat := w.Human("pat", apitest.Admin, apitest.PA)
		d := asksNew(t, w, 1, "rev-13", apitest.PA)
		v := card(t, pat, d.out.Request.ID)
		ctx, id := context.Background(), w.ActorID("pat")
		for name, call := range map[string]func() *apitest.Response{
			"agent.create": func() *apitest.Response { return makes(pat, "rev-14", apitest.PA, nil) },
			"enrolment.approve": func() *apitest.Response {
				return pat.Call("enrolment.approve", apitest.P{"id": v.ID}, body{"expected_version": v.Version, "user_code": d.out.UserCode, "confirm": newTicks})
			},
		} {
			exec(t, w, "UPDATE membership SET access = 'admin' WHERE actor_id = ?", id)
			tx, err := w.Store().W.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			for _, q := range []string{"UPDATE workspace SET lock_count = lock_count + 1 WHERE key = 'PA' AND ? <> ''", "UPDATE membership SET access = 'member' WHERE actor_id = ?"} {
				if _, err := tx.ExecContext(ctx, q, id); err != nil {
					t.Fatal(err)
				}
			}
			done := make(chan *apitest.Response, 1)
			go func() { done <- call() }()
			waiting(t, w, engine, 1)
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
			if r := <-done; r.Status != http.StatusForbidden && r.Status != http.StatusNotFound {
				t.Errorf("%s once pat's role is taken: %d %s", name, r.Status, r.Body)
			}
		}
		noneMade(t, w, "rev-13")
		noneMade(t, w, "rev-14")
	})
}

// TestAgentMakerTold: agent.get and agent.list tell who made an agent, and
// for which workspace, to an operator and to that workspace's admins; to
// an admin of another workspace the agent is in, neither (guard
// agent_maker_told).
func TestAgentMakerTold(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead, pat, sam := w.Lead(), w.Human("pat", apitest.Admin, apitest.PA), w.Human("sam", apitest.Admin, apitest.PB)
		makes(pat, "rev-13", apitest.PA, nil).WantStatus(t, http.StatusCreated)
		lead.Call("member.add", apitest.P{"ws": apitest.PB}, body{"idempotency_key": useKey(), "handle": "rev-13", "access": "agent"}).WantStatus(t, http.StatusCreated)
		for c, want := range map[*apitest.Client]string{lead: "pat PA", pat: "pat PA", sam: " "} {
			var got api.AgentGetOut
			c.Call("agent.get", apitest.P{"handle": "rev-13"}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			if s := got.Agent.MadeBy + " " + got.Agent.MadeFor; s != want {
				t.Errorf("agent.get tells %s %q, want %q", c.Handle, s, want)
			}
			var list api.AgentListOut
			c.Call("agent.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
			i := slices.IndexFunc(list.Agents, func(a api.AgentView) bool { return a.Handle == "rev-13" })
			if i < 0 || list.Agents[i].MadeBy+" "+list.Agents[i].MadeFor != want {
				t.Errorf("agent.list tells %s %+v, want %q", c.Handle, list.Agents, want)
			}
		}
	})
}

// TestAuditVerifyAgentMakers: audit verify finds an account whose maker,
// workspace or whose-say no agent.created tells, and one that dropped what
// its event tells (guard agent_make_audit).
func TestAuditVerifyAgentMakers(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead, pat := w.Lead(), w.Human("pat", apitest.Admin, apitest.PA)
		makes(pat, "rev-13", apitest.PA, nil).WantStatus(t, http.StatusCreated)
		makes(lead, "rev-14", apitest.PA, nil).WantStatus(t, http.StatusCreated)
		makes(lead, "rev-15", "", nil).WantStatus(t, http.StatusCreated)
		w.Audit(t)
		found := func() (n int) {
			for _, m := range w.App.Modules {
				for _, c := range m.Checks {
					if m.Name == "identity" && strings.HasPrefix(c.Name, "an agent") && c.Run(context.Background(), w.Store().R) != nil {
						n++
					}
				}
			}
			return n
		}
		pa, pb := w.WS(apitest.PA), w.WS(apitest.PB)
		for _, e := range []struct{ change, back, handle string }{
			{fmt.Sprintf("made_for = %d", pb), fmt.Sprintf("made_for = %d", pa), "rev-13"},
			{"admin_made = 0", "admin_made = 1", "rev-13"},
			{"admin_made = 1", "admin_made = 0", "rev-14"},
			{"created_by = '" + w.ActorID("lead") + "'", "created_by = '" + w.ActorID("pat") + "'", "rev-13"},
			{"made_for = NULL, admin_made = 0", fmt.Sprintf("made_for = %d, admin_made = 1", pa), "rev-13"},
			{fmt.Sprintf("made_for = %d", pa), "made_for = NULL", "rev-15"},
		} {
			exec(t, w, "UPDATE actor SET "+e.change+" WHERE handle = ?", e.handle)
			if n := found(); n != 1 {
				t.Errorf("%s with %s fails %d checks, want 1", e.handle, e.change, n)
			}
			exec(t, w, "UPDATE actor SET "+e.back+" WHERE handle = ?", e.handle)
		}
		if n := found(); n != 0 {
			t.Errorf("%d checks fail on the accounts as made", n)
		}
	})
}

// TestAgentMadeChecked: each operator's Check, and no one else's, has a row
// for each agent a workspace's admin made or approved, with who made it and
// for which workspace, until it is acknowledged or its account is disabled;
// none for an agent an operator made, nor for one they made themselves
// before they ran the server (guard agent_make_check).
func TestAgentMadeChecked(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead, other, pat := w.Lead(), w.Human("ops", apitest.Member), w.Human("pat", apitest.Admin, apitest.PA)
		setPerson(t, lead, "ops", body{"operator": true})
		long := w.Human(strings.Repeat("p", 40), apitest.Admin, apitest.PA)
		makes(pat, "rev-13", apitest.PA, nil).WantStatus(t, http.StatusCreated)
		approve(t, pat, asksNew(t, w, 1, "rev-14", apitest.PA), body{"confirm": newTicks}).WantStatus(t, http.StatusOK)
		makes(long, strings.Repeat("r", 40), apitest.PA, nil).WantStatus(t, http.StatusCreated)
		makes(lead, "rev-16", apitest.PA, nil).WantStatus(t, http.StatusCreated)
		approve(t, lead, asksNew(t, w, 2, "rev-17", apitest.PA), body{"confirm": newTicks}).WantStatus(t, http.StatusOK)
		read := func(c *apitest.Client) []api.CheckRow {
			t.Helper()
			var n api.NeedsGetOut
			c.CallQuery("needs.get", nil, url.Values{"section": {"check"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &n)
			var out []api.CheckRow
			for _, sec := range n.Sections {
				for _, r := range sec.Checks {
					if r.Source == api.CheckAgentMade {
						out = append(out, r)
					}
				}
			}
			return out
		}
		rows := read(lead)
		if len(rows) != 3 {
			t.Fatalf("lead's Check: %+v", rows)
		}
		for i, handle := range []string{"rev-13", "rev-14"} {
			r, want := rows[i], "pat made the agent "+handle+" for PA; to undo it, disable the account"
			if r.What != want || r.Workspace != "PA" || r.Object != handle || r.By != "pat" || r.Read != "agent.get" || r.At == 0 {
				t.Errorf("lead's Check: %+v, want %q", r, want)
			}
		}
		if n := core.EncodedLen(&rows[2]); n > core.RowBudget || !strings.HasSuffix(rows[2].What, "disable the account") {
			t.Errorf("the longest handles' row, %d bytes: %+v", n, rows[2])
		}
		if got := read(other); len(got) != 3 || got[0].Workspace != "" || got[0].What != rows[0].What {
			t.Errorf("the Check of an operator who is in no workspace: %+v", got)
		}
		if got := read(pat); len(got) != 0 {
			t.Errorf("pat's Check: %+v", got)
		}
		lead.Call("agent.update", apitest.P{"handle": "rev-13"}, body{"expected_version": 1, "disabled": true}).WantStatus(t, http.StatusOK)
		if got := read(other); len(got) != 2 || got[0].Object != "rev-14" {
			t.Errorf("once rev-13 is disabled: %+v", got)
		}
		lead.Call("read_marker.set", nil, body{"scope": "check", "id": rows[1].ID, "at": rows[1].At}).WantSuccess(t)
		if got := read(lead); len(got) != 1 || got[0].Object != rows[2].Object {
			t.Errorf("once lead acknowledged rev-14: %+v", got)
		}
		if got := read(other); len(got) != 2 {
			t.Errorf("another operator's Check once lead acknowledged theirs: %+v", got)
		}
		setPerson(t, lead, "pat", body{"operator": true})
		if got := read(pat); len(got) != 1 || got[0].By == "pat" {
			t.Errorf("the Check of pat, an operator now, who made rev-14 themselves: %+v", got)
		}
	})
}

// TestRemovedAgentDoesNothing: the undo an admin has for an agent they
// made. Once they revoked its connection and removed it from the workspace,
// it can't sign in there, by its token or a new connection, and can't be
// given work there.
func TestRemovedAgentDoesNothing(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		pat := w.Human("pat", apitest.Admin, apitest.PA)
		d := asksNew(t, w, 1, "rev-13", apitest.PA)
		var ok api.EnrolmentApproveOut
		approve(t, pat, d, body{"confirm": newTicks}).WantStatus(t, http.StatusOK).JSON(t, &ok)
		var in api.ConnectionEnrollOut
		pickup(w, d).WantSuccess(t).JSON(t, &in)
		signIn := func() *apitest.Response {
			return w.Token(in.ConnectionToken).From(d.addr).Call("session.start", nil, body{"acting_roles": map[string]string{apitest.PA: "implementer"},
				"install_id": d.install, "host_label": d.host, "client_version": "1.0.0"})
		}
		work := func() *apitest.Response {
			return pat.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": useKey(), "title": "Count the boxes", "assignees": []string{"rev-13"}})
		}
		connect := func() *apitest.Response {
			return pat.Call("connection.add", apitest.P{"handle": "rev-13"}, body{"idempotency_key": useKey(), "host_label": "box-2",
				"workspaces": []string{apitest.PA}, "scopes": []string{"read", "write"}, "responsible": "pat"})
		}
		signIn().WantStatus(t, http.StatusCreated)
		work().WantStatus(t, http.StatusCreated)

		pat.Call("connection.revoke", apitest.P{"id": ok.Connection.ID}, body{"reason": "Not needed"}).WantSuccess(t)
		pat.Call("member.remove", apitest.P{"ws": apitest.PA, "handle": "rev-13"}, body{"expected_version": 1}).WantSuccess(t)
		signIn().WantProblem(t, http.StatusUnauthorized, problem.CodeTokenRevoked)
		if p := connect().WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference); p.Field != "handle" {
			t.Errorf("a new connection for rev-13 is refused with %+v", p)
		}
		if p := work().WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference); p.Field != "assignees" {
			t.Errorf("work for rev-13 is refused with %+v", p)
		}
		w.Check(t)
	})
}
