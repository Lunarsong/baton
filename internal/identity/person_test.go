package identity_test

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestDisableActorEndsAccess: disabling an agent (agent.update) or a person
// (person.update) ends their sessions and revokes their tokens in the same
// command, each recorded; the agent's connection token and the person's
// personal token are refused, and a disabled person cannot sign in (guard
// disable_cascade).
func TestDisableActorEndsAccess(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		a := w.Agent("impl-1", "box-a", "implementer")
		a2 := startSession(t, w, a, implementerInPA)
		dev := w.HumanWithRoles("dev-1", apitest.Member, []string{"implementer"}, apitest.PA)
		tok, tokID := personalToken(t, dev, []string{apitest.PA})
		cli := cliSession(t, w, "dev-1", tok, "192.0.2.10", "box-d", implementerInPA)

		var agents api.AgentListOut
		lead.Call("agent.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &agents)
		i := slices.IndexFunc(agents.Agents, func(p api.AgentView) bool { return p.Handle == "impl-1" })
		if i < 0 {
			t.Fatalf("agent.list lacks impl-1: %+v", agents.Agents)
		}
		var out api.AgentUpdateOut
		lead.Call("agent.update", apitest.P{"handle": "impl-1"}, body{"expected_version": agents.Agents[i].Version, "disabled": true}).
			WantStatus(t, http.StatusOK).JSON(t, &out)
		if !out.Agent.Disabled || out.SessionsEnded != 2 {
			t.Errorf("disabling impl-1: %+v, want it disabled and 2 sessions ended", out)
		}
		for _, s := range []*apitest.Client{a, a2} {
			if got := sessionEnd(t, w, s.SessionID); got != "actor_disabled" {
				t.Errorf("session %s: %q", s.SessionID, got)
			}
			p := s.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantProblem(t, 401, "session_ended")
			if p.Extra["end_reason"] != "actor_disabled" {
				t.Errorf("end_reason %v", p.Extra["end_reason"])
			}
		}
		if !revoked(t, w, a.Connection().CredentialID) {
			t.Error("impl-1's connection token is live")
		}
		a.Connection().Call("session.start", nil, startBody(a.Connection(), implementerInPA)).WantProblem(t, 401, "token_revoked")

		var people api.PersonListOut
		lead.Call("person.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &people)
		i = slices.IndexFunc(people.People, func(p api.PersonView) bool { return p.Handle == "dev-1" })
		if i < 0 {
			t.Fatalf("person.list lacks dev-1: %+v", people.People)
		}
		var pout api.PersonUpdateOut
		lead.Call("person.update", apitest.P{"handle": "dev-1"}, body{"expected_version": people.People[i].Version, "disabled": true}).
			WantStatus(t, http.StatusOK).JSON(t, &pout)
		if !pout.Person.Disabled || pout.SessionsEnded != 2 {
			t.Errorf("disabling dev-1: %+v, want them disabled and 2 sessions (web and CLI) ended", pout)
		}
		for _, s := range []*apitest.Client{dev, cli} {
			if got := sessionEnd(t, w, s.SessionID); got != "actor_disabled" {
				t.Errorf("session %s: %q", s.SessionID, got)
			}
		}
		dev.Call("auth.session", nil, nil).WantProblem(t, 401, "session_ended")
		if !revoked(t, w, tokID) {
			t.Error("dev-1's personal token is live")
		}
		w.Token(tok).Call("session.start", nil, body{"acting_roles": implementerInPA, "install_id": newInstall(), "host_label": "box-d",
			"client_version": "1.0.0"}).WantProblem(t, 401, "token_revoked")
		login(w, "dev-1", dev.Password).WantProblem(t, 401, "unauthenticated")
		if n := count(t, w, "event WHERE workspace_id = 0 AND type = 'session.ended'"); n != 4 {
			t.Errorf("%d session.ended events, want 4", n)
		}
		w.Check(t)

		// Enabled again, the person signs in; the old sessions stay ended.
		lead.Call("person.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &people)
		i = slices.IndexFunc(people.People, func(p api.PersonView) bool { return p.Handle == "dev-1" })
		lead.Call("person.update", apitest.P{"handle": "dev-1"}, body{"expected_version": people.People[i].Version, "disabled": false}).
			WantStatus(t, http.StatusOK)
		login(w, "dev-1", dev.Password).WantStatus(t, http.StatusOK)
		dev.Call("auth.session", nil, nil).WantProblem(t, 401, "session_ended")
	})
}

// TestActorRules: handles are unique among people and agents, and "me"
// and "system" are reserved; an agent gets no invitation; the last
// operator cannot lose the flag or be disabled, nor the last human admin of
// a workspace; person.list and agent.list show an admin the people and
// agents of its workspaces and an operator all, each list one kind only.
func TestActorRules(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		lead.Call("person.create", nil, body{"handle": "lead"}).WantProblem(t, 400, "validation_failed")
		lead.Call("person.create", nil, body{"handle": "me"}).WantProblem(t, 400, "validation_failed")
		lead.Call("agent.create", nil, body{"handle": "system"}).WantProblem(t, 400, "validation_failed")
		lead.Call("agent.create", nil, body{"handle": "lead"}).WantProblem(t, 400, "validation_failed")
		var agent api.AgentCreateOut
		lead.Call("agent.create", nil, body{"handle": "impl-9"}).WantStatus(t, http.StatusCreated).JSON(t, &agent)
		if agent.Agent.Handle != "impl-9" || agent.Agent.Version != 1 {
			t.Errorf("agent.create: %+v", agent)
		}

		v := me(t, lead).Person.Version
		p := lead.Call("person.update", apitest.P{"handle": "lead"}, body{"expected_version": v, "operator": false}).
			WantProblem(t, 400, "validation_failed")
		if p.Field != "operator" {
			t.Errorf("the last operator: %+v", p)
		}
		p = lead.Call("person.update", apitest.P{"handle": "lead"}, body{"expected_version": v, "disabled": true}).
			WantProblem(t, 400, "validation_failed")
		if len(p.Violations) < 2 {
			t.Errorf("disabling the last operator and last admin reports %d violations: %+v", len(p.Violations), p.Violations)
		}
		lead.Call("person.update", apitest.P{"handle": "nobody"}, body{"expected_version": 1, "display_name": "x"}).WantProblem(t, 404, "not_found")

		dev := w.Human("dev-1", apitest.Admin, apitest.PA)
		w.Human("dev-2", apitest.Member, apitest.PB)
		var list api.PersonListOut
		dev.Call("person.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		var handles []string
		for _, p := range list.People {
			handles = append(handles, p.Handle)
		}
		if !slices.Equal(handles, []string{"dev-1", "lead"}) || list.Total != 2 {
			t.Errorf("an admin of PA lists %v (total %d), want dev-1 and lead", handles, list.Total)
		}
		dev.Call("person.list", apitest.P{"workspace": apitest.PB}, nil).WantProblem(t, 404, "not_found")
		lead.Call("person.list", apitest.P{"limit": "2"}, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		if len(list.People) != 2 || list.NextCursor == "" || list.Total != 3 {
			t.Errorf("an operator's first page: %+v", list)
		}
		var page2 api.PersonListOut
		lead.Call("person.list", apitest.P{"limit": "2", "cursor": list.NextCursor}, nil).WantStatus(t, http.StatusOK).JSON(t, &page2)
		if len(page2.People) != 1 || page2.NextCursor != "" || page2.People[0].Handle != "lead" {
			t.Errorf("the second page: %+v", page2)
		}
		var agents api.AgentListOut
		lead.Call("agent.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &agents)
		if len(agents.Agents) != 1 || agents.Agents[0].Handle != "impl-9" || agents.Total != 1 {
			t.Errorf("an operator's agent.list: %+v, want impl-9 alone", agents)
		}
		w.Human("dev-3", apitest.Member, apitest.PA).Call("person.list", nil, nil).WantProblem(t, 403, "access_required")
		w.Check(t)
	})
}

// TestPersonOpsArePeopleOnly (R115a, ruling 3): person.get,
// person.update and person.reset_link answer an agent's handle with the
// 404 an unknown handle gets, whose fix names agent.get; person.list lists
// no agent; person.create takes no kind, so it cannot make one; agent.get
// and agent.update answer a person's handle with the agent's 404, and
// agent.list lists no person. No refusal about an agent names person.*
// (guard agent_split).
func TestPersonOpsArePeopleOnly(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		w.Agent("impl-1", "box-a", "implementer")
		w.Human("dev-1", apitest.Member, apitest.PA)
		lead.Call("agent.create", nil, body{"handle": "impl-off"}).WantStatus(t, http.StatusCreated)
		var off api.AgentGetOut
		lead.Call("agent.get", apitest.P{"handle": "impl-off"}, nil).WantStatus(t, http.StatusOK).JSON(t, &off)
		lead.Call("agent.update", apitest.P{"handle": "impl-off"}, body{"expected_version": off.Agent.Version, "disabled": true}).
			WantStatus(t, http.StatusOK)

		// Refusals about an agent name agent.*, never person.*.
		aboutAgent := func(what string, p *problem.Problem) {
			t.Helper()
			if strings.Contains(p.Detail+" "+p.Fix, "person.") {
				t.Errorf("%s: a refusal about an agent names person.*: %q, fix %q", what, p.Detail, p.Fix)
			}
		}
		for _, h := range []string{"impl-1", "impl-off"} {
			p := lead.Call("person.get", apitest.P{"handle": h}, nil).WantProblem(t, 404, "not_found")
			if !strings.Contains(p.Fix, "agent.get") {
				t.Errorf("person.get %s: the fix %q does not name agent.get", h, p.Fix)
			}
			aboutAgent("person.get "+h, p)
			aboutAgent("person.update "+h, lead.Call("person.update", apitest.P{"handle": h}, body{"expected_version": 1, "display_name": "x"}).
				WantProblem(t, 404, "not_found"))
			aboutAgent("person.reset_link "+h, lead.Call("person.reset_link", apitest.P{"handle": h}, nil).WantProblem(t, 404, "not_found"))
		}
		unknown := lead.Call("person.get", apitest.P{"handle": "nobody"}, nil).WantProblem(t, 404, "not_found")
		agentP := lead.Call("person.get", apitest.P{"handle": "impl-1"}, nil).WantProblem(t, 404, "not_found")
		if strings.ReplaceAll(agentP.Detail, "impl-1", "nobody") != unknown.Detail || agentP.Fix != unknown.Fix {
			t.Errorf("person.get tells an agent's handle from an unknown one: %+v and %+v", agentP, unknown)
		}
		aboutAgent("connection.add for a disabled agent", lead.Call("connection.add", apitest.P{"handle": "impl-off"},
			body{"host_label": "box-z", "workspaces": []string{apitest.PA}, "scopes": []string{"read"}, "responsible": apitest.LeadHandle}).
			WantProblem(t, 422, "invalid_reference"))
		aboutAgent("connection.add for no agent", lead.Call("connection.add", apitest.P{"handle": "nobody"},
			body{"host_label": "box-z", "workspaces": []string{apitest.PA}, "scopes": []string{"read"}, "responsible": apitest.LeadHandle}).
			WantProblem(t, 422, "invalid_reference"))

		var people api.PersonListOut
		lead.Call("person.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &people)
		var listed []string
		for _, p := range people.People {
			listed = append(listed, p.Handle)
		}
		if !slices.Equal(listed, []string{"dev-1", "lead"}) || people.Total != 2 {
			t.Errorf("person.list lists %v (total %d), want dev-1 and lead alone", listed, people.Total)
		}
		lead.Call("person.create", nil, body{"handle": "impl-2", "kind": "agent"}).WantProblem(t, 400, "validation_failed")
		if n := count(t, w, "actor WHERE handle = 'impl-2'"); n != 0 {
			t.Errorf("person.create with a kind made %d actors", n)
		}

		for _, h := range []string{"lead", "dev-1"} {
			p := lead.Call("agent.get", apitest.P{"handle": h}, nil).WantProblem(t, 404, "not_found")
			if !strings.Contains(p.Fix, "person.get") {
				t.Errorf("agent.get %s: the fix %q does not name person.get", h, p.Fix)
			}
			lead.Call("agent.update", apitest.P{"handle": h}, body{"expected_version": 1, "display_name": "x"}).WantProblem(t, 404, "not_found")
		}
		var agents api.AgentListOut
		lead.Call("agent.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &agents)
		listed = nil
		for _, a := range agents.Agents {
			listed = append(listed, a.Handle)
		}
		if !slices.Equal(listed, []string{"impl-1", "impl-off"}) || agents.Total != 2 {
			t.Errorf("agent.list lists %v (total %d), want impl-1 and impl-off alone", listed, agents.Total)
		}
		w.Check(t)
	})
}

// TestAgentUpdateKeepsDisplayNameAndEnable (R115a, ruling 2):
// agent.update changes an agent's display name, disables it and enables it
// again; each change keeps the others, and each is recorded as
// agent.updated with what changed.
func TestAgentUpdateKeepsDisplayNameAndEnable(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		w.Agent("impl-1", "box-a", "implementer")
		get := func() api.AgentView {
			t.Helper()
			var out api.AgentGetOut
			lead.Call("agent.get", apitest.P{"handle": "impl-1"}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			return out.Agent
		}
		update := func(b body) api.AgentUpdateOut {
			t.Helper()
			b["expected_version"] = get().Version
			var out api.AgentUpdateOut
			lead.Call("agent.update", apitest.P{"handle": "impl-1"}, b).WantStatus(t, http.StatusOK).JSON(t, &out)
			return out
		}
		before := count(t, w, "event WHERE workspace_id = 0 AND type = 'agent.updated'")
		update(body{"display_name": "Implementer One"})
		if a := get(); a.DisplayName != "Implementer One" || a.Disabled {
			t.Fatalf("after the new display name: %+v", a)
		}
		if out := update(body{"disabled": true}); !out.Agent.Disabled || out.SessionsEnded != 1 {
			t.Fatalf("disabling: %+v, want it disabled and its session ended", out)
		}
		if a := get(); a.DisplayName != "Implementer One" || !a.Disabled {
			t.Fatalf("after disabling: %+v, want the display name kept", a)
		}
		if out := update(body{"disabled": false}); out.Agent.Disabled {
			t.Fatalf("enabling: %+v", out)
		}
		if a := get(); a.DisplayName != "Implementer One" || a.Disabled {
			t.Fatalf("after enabling: %+v, want the display name kept and the agent enabled", a)
		}
		lead.Call("agent.update", apitest.P{"handle": "impl-1"}, body{"expected_version": get().Version}).WantProblem(t, 400, "validation_failed")
		if n := count(t, w, "event WHERE workspace_id = 0 AND type = 'agent.updated'") - before; n != 3 {
			t.Errorf("%d agent.updated events, want 3", n)
		}
		var changes []string
		rows, err := w.Store().R.QueryContext(context.Background(), `SELECT payload FROM event WHERE workspace_id = 0 AND type = 'agent.updated' AND object_type = 'agent'
			ORDER BY seq`)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var p string
			if err := rows.Scan(&p); err != nil {
				t.Fatal(err)
			}
			changes = append(changes, p)
		}
		rows.Close()
		want := []string{`"changes":{"display_name":"Implementer One"}`, `"changes":{"disabled":true}`, `"changes":{"disabled":false}`}
		if len(changes) < 3 {
			t.Fatalf("agent.updated payloads: %v", changes)
		}
		for i, c := range changes[len(changes)-3:] {
			if !strings.Contains(c, want[i]) || !strings.Contains(c, `"agent":"`) || !strings.Contains(c, `"handle":"impl-1"`) {
				t.Errorf("agent.updated %d: %s, want %s with the agent and its handle", i, c, want[i])
			}
		}
		w.Check(t)
	})
}

// TestPersonInvitationState (R102): a person
// who has not set a password reads, in person.get and their person.list
// row, invitation pending with the link's expiry; expired once it expired
// unused; pending again with a new link; and none once they set a password.
// A person with a password never has one. An admin sees it for the people
// of its workspaces only, the rows person.list shows it (guard
// invitation_pending).
func TestPersonInvitationState(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		admin := w.Human("adm-1", apitest.Admin, apitest.PA)
		row := func(c *apitest.Client, handle string) (api.PersonView, bool) {
			t.Helper()
			var list api.PersonListOut
			c.Call("person.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
			i := slices.IndexFunc(list.People, func(p api.PersonView) bool { return p.Handle == handle })
			if i < 0 {
				return api.PersonView{}, false
			}
			return list.People[i], true
		}
		state := func(c *apitest.Client, handle, want string, expires int64) {
			t.Helper()
			var got api.PersonGetOut
			c.Call("person.get", apitest.P{"handle": handle}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			listed, ok := row(c, handle)
			if !ok {
				t.Fatalf("person.list does not list %s", handle)
			}
			for _, v := range []api.PersonView{got.Person, listed} {
				if v.Invitation != want || v.InvitationExpiresAt != expires {
					t.Errorf("%s: invitation %q expiring at %d, want %q at %d", handle, v.Invitation, v.InvitationExpiresAt, want, expires)
				}
			}
		}

		var created api.PersonCreateOut
		lead.Call("person.create", nil, body{"handle": "dev-1"}).WantStatus(t, http.StatusCreated).JSON(t, &created)
		lead.Call("member.add", apitest.P{"ws": apitest.PA}, body{"handle": "dev-1", "access": "member"}).WantStatus(t, http.StatusCreated)
		state(lead, "dev-1", "pending", created.InvitationExpiresAt)
		state(admin, "dev-1", "pending", created.InvitationExpiresAt)
		for _, h := range []string{"lead", "adm-1"} {
			state(lead, h, "", 0)
		}

		w.Clock.Advance(25 * time.Hour)
		state(lead, "dev-1", "expired", 0)
		state(admin, "dev-1", "expired", 0)

		var reissued api.PersonResetLinkOut
		lead.Call("person.reset_link", apitest.P{"handle": "dev-1"}, nil).WantStatus(t, http.StatusCreated).JSON(t, &reissued)
		state(lead, "dev-1", "pending", reissued.ResetLinkExpiresAt)
		w.Anonymous().WithToken(apitest.LinkToken(reissued.ResetLink)).Call("password.link_accept", nil, body{"password": newPassword()}).
			WantStatus(t, http.StatusOK)
		state(lead, "dev-1", "", 0)
		state(admin, "dev-1", "", 0)

		// Only the people of the admin's workspaces: dev-2 is invited into
		// PB alone, so PA's admin reads neither their row nor their state.
		var other api.PersonCreateOut
		lead.Call("person.create", nil, body{"handle": "dev-2"}).WantStatus(t, http.StatusCreated).JSON(t, &other)
		lead.Call("member.add", apitest.P{"ws": apitest.PB}, body{"handle": "dev-2", "access": "member"}).WantStatus(t, http.StatusCreated)
		state(lead, "dev-2", "pending", other.InvitationExpiresAt)
		if v, ok := row(admin, "dev-2"); ok {
			t.Errorf("PA's admin lists dev-2: %+v", v)
		}
		admin.Call("person.get", apitest.P{"handle": "dev-2"}, nil).WantProblem(t, 404, "not_found")
		w.Check(t)
	})
}
