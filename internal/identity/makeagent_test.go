package identity_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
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
		makes(pat, "rev-14", apitest.PA, nil).WantStatus(t, http.StatusCreated)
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
