package identity_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// Naming coordinators by role (BAT-D43 B; design section 1): giving an
// agent a role the coordinators setting names is a person's act. A
// proposal, a provisioning grant and default_role never give it.

// configNow is a workspace's config and its version, as an admin reads it.
func configNow(t *testing.T, c *apitest.Client, ws string) (workflow.Config, int64) {
	t.Helper()
	var out api.ConfigGetOut
	c.Call("config.get", apitest.P{"ws": ws}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
	return out.Config, out.ConfigVersion
}

// nameCoordinators sets the coordinators setting in a workspace, as an
// admin, and returns the response.
func nameCoordinators(t *testing.T, admin *apitest.Client, ws string, k *workflow.Coordinators) *apitest.Response {
	t.Helper()
	cfg, v := configNow(t, admin, ws)
	cfg.Coordinators = k
	return admin.Call("config.change", apitest.P{"ws": ws}, body{"expected_version": v, "config": cfg})
}

// proposeAs makes a proposal and returns its key.
func proposeAs(t *testing.T, c *apitest.Client, key, op string, params map[string]string, b body) string {
	t.Helper()
	var out api.ProposalCreateOut
	c.Call("proposal.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": key, "operation": op, "params": params, "body": b,
		"reason": "So that it helps."}).WantStatus(t, http.StatusCreated).JSON(t, &out)
	return out.Proposal.Key
}

// wantNamesRole fails unless a refusal names the role.
func wantNamesRole(t *testing.T, what, detail, role string) {
	t.Helper()
	if !strings.Contains(detail, role) {
		t.Fatalf("%s: %q does not name the role %s", what, detail, role)
	}
}

// TestFirstAdminIsAPerson, its named-role half (guard coord_role_paths):
// once triage is a coordinator role in PA, each path that would give an
// agent triage without a person is 422 not_proposable naming the role, and
// each subtest checks one path, so each fails alone: a member.update or
// member.add proposal, a config.change proposal making triage the default
// role while the config in force names it or while its own body names it,
// approving a member.update proposal made before the role was named, and a
// grant whose roles include it. A person on the web gives the role.
func TestFirstAdminIsAPerson(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		prop := w.Agent("prop-1", "box-p", "implementer", apitest.WithScopes("read", "write", "propose"))
		w.Agent("impl-1", "box-a", "implementer")
		w.Agent("new-1", "box-n", "implementer", apitest.OnWorkspaces(apitest.PB))
		coordinator(w)
		setGrants(t, lead, apitest.PA, true)
		early := proposeAs(t, prop, "PA:propose:early", "member.update", map[string]string{"handle": "impl-1"},
			body{"expected_version": 1, "roles": []string{"implementer", "triage"}})
		nameCoordinators(t, lead, apitest.PA, &workflow.Coordinators{Roles: []string{"triage"}}).WantStatus(t, http.StatusOK)

		// refused fails unless r is 422 not_proposable naming triage (or
		// the role given) at field.
		refused := func(t *testing.T, r *apitest.Response, field string, role ...string) {
			t.Helper()
			p := r.WantProblem(t, http.StatusUnprocessableEntity, "not_proposable")
			wantNamesRole(t, "refusal", p.Detail, append(role, "triage")[0])
			if p.Field != field {
				t.Fatalf("field %q, want %q: %s", p.Field, field, p.Detail)
			}
		}
		create := func(key, op string, params map[string]string, b body) *apitest.Response {
			return prop.Call("proposal.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": key, "operation": op, "params": params,
				"body": b, "reason": "So that it helps."})
		}
		t.Run("member_update", func(t *testing.T) {
			refused(t, create("PA:propose:upd", "member.update", map[string]string{"handle": "impl-1"},
				body{"expected_version": 1, "roles": []string{"implementer", "triage"}}), "body.roles")
		})
		t.Run("member_add", func(t *testing.T) {
			refused(t, create("PA:propose:add", "member.add", nil, body{"handle": "new-1", "access": "agent", "roles": []string{"triage"}}),
				"body.roles")
		})
		t.Run("default_role_in_force", func(t *testing.T) {
			cfg, v := configNow(t, lead, apitest.PA)
			cfg.Coordinators, cfg.DefaultRole = nil, "triage"
			refused(t, create("PA:propose:default", "config.change", nil, body{"expected_version": v, "config": cfg}),
				"body.config.default_role")
		})
		t.Run("default_role_in_body", func(t *testing.T) {
			cfg, v := configNow(t, lead, apitest.PA)
			cfg.Coordinators, cfg.DefaultRole = &workflow.Coordinators{Roles: []string{"triage", "lookout"}}, "lookout"
			refused(t, create("PA:propose:default-body", "config.change", nil, body{"expected_version": v, "config": cfg}),
				"body.config.default_role", "lookout")
		})
		t.Run("approve_time", func(t *testing.T) {
			refused(t, lead.Call("member.update", apitest.P{"ws": apitest.PA, "handle": "impl-1"},
				body{"expected_version": 1, "roles": []string{"implementer", "triage"}, "proposal": early}), "body.roles")
		})
		t.Run("grant_create", func(t *testing.T) {
			refused(t, lead.Call("grant.create", nil, grantBody(body{"roles": []string{"implementer", "triage"}})), "body.roles")
			if n := count(t, w, "provisioning_grant"); n != 0 {
				t.Fatalf("a refused grant made %d rows", n)
			}
		})
		// The Admin half (BAT-D48 B): no proposal gives an agent Admin,
		// and an agent without Admin gives none, to another or to itself,
		// by its session or its connection token.
		t.Run("admin_proposal", func(t *testing.T) {
			p := create("PA:propose:admin", "member.update", map[string]string{"handle": "impl-1"},
				body{"expected_version": 1, "access": "admin"}).WantProblem(t, http.StatusUnprocessableEntity, "not_proposable")
			if !strings.Contains(p.Detail, "admin access") {
				t.Fatalf("refusal %q does not name admin access", p.Detail)
			}
		})
		t.Run("admin_by_agent", func(t *testing.T) {
			for _, c := range []*apitest.Client{prop, prop.Connection()} {
				for _, h := range []string{"impl-1", "prop-1"} {
					c.Call("member.update", apitest.P{"ws": apitest.PA, "handle": h}, body{"expected_version": 1, "access": "admin"}).
						WantProblem(t, http.StatusForbidden, "human_only")
				}
			}
		})

		lead.Call("member.update", apitest.P{"ws": apitest.PA, "handle": "impl-1"},
			body{"expected_version": 1, "roles": []string{"implementer", "triage"}}).WantSuccess(t)
		lead.Call("member.update", apitest.P{"ws": apitest.PA, "handle": "impl-1"},
			body{"expected_version": 2, "access": "admin"}).WantSuccess(t)
		w.Check(t)
	})
}

// TestCoordinatorRoleToPerson: a member proposal giving a coordinator role
// to a person is no coordinator's path (a person holding the role is no
// coordinator), so it is made as any other member proposal is.
func TestCoordinatorRoleToPerson(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		prop := w.Agent("prop-1", "box-p", "implementer", apitest.WithScopes("read", "write", "propose"))
		w.Human("pat", apitest.Member, apitest.PA)
		nameCoordinators(t, lead, apitest.PA, &workflow.Coordinators{Roles: []string{"triage"}}).WantStatus(t, http.StatusOK)
		proposeAs(t, prop, "PA:propose:pat", "member.update", map[string]string{"handle": "pat"},
			body{"expected_version": 1, "roles": []string{"triage"}})
		w.Check(t)
	})
}

// TestCoordinatorRoleGrantLive (guard coord_role_grant_live): a
// config.change naming a role that a live grant carries is 422
// config_invalid, coordinator_role_grant_live naming the grant, and
// nothing is saved; once the grant is revoked, the role is named.
func TestCoordinatorRoleGrantLive(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		coordinator(w)
		setGrants(t, lead, apitest.PA, true)
		id := newGrant(t, lead, grantBody(body{"roles": []string{"implementer", "triage"}}))
		_, before := configNow(t, lead, apitest.PA)
		p := nameCoordinators(t, lead, apitest.PA, &workflow.Coordinators{Roles: []string{"triage"}}).
			WantProblem(t, http.StatusUnprocessableEntity, "config_invalid")
		var hit bool
		for _, v := range p.Violations {
			if v.Code == "coordinator_role_grant_live" && v.Field == "coordinators.roles[0]" && strings.Contains(v.Detail, id) {
				hit = true
			}
		}
		if !hit {
			t.Fatalf("config.change naming triage while %s carries it: %+v", id, p.Violations)
		}
		if _, v := configNow(t, lead, apitest.PA); v != before {
			t.Fatalf("a refused config.change saved: version %d, want %d", v, before)
		}
		lead.Call("grant.revoke", apitest.P{"id": id}, body{"reason": "Triage is a coordinator role now"}).WantStatus(t, http.StatusOK)
		nameCoordinators(t, lead, apitest.PA, &workflow.Coordinators{Roles: []string{"triage"}}).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}

// TestCoordinatorRemovedMember (guard coord_remove_name): member.remove
// of a named agent drops its handle from coordinators.agents in the same
// command, at a config version of its own, so adding the agent back does
// not make it a coordinator again.
func TestCoordinatorRemovedMember(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		w.Agent("lead-coord", "box-k", "coordinator")
		w.Agent("triage-2", "box-t", "coordinator")
		nameCoordinators(t, lead, apitest.PA, &workflow.Coordinators{Agents: []string{"lead-coord", "triage-2"}}).WantStatus(t, http.StatusOK)
		_, before := configNow(t, lead, apitest.PA)
		lead.Call("member.remove", apitest.P{"ws": apitest.PA, "handle": "lead-coord"}, body{"expected_version": 1, "reason": "Moved on"}).WantSuccess(t)
		cfg, after := configNow(t, lead, apitest.PA)
		if after != before+1 {
			t.Fatalf("config version after member.remove: %d, want %d", after, before+1)
		}
		if k := cfg.Coordinators; k == nil || !slices.Equal(k.Agents, []string{"triage-2"}) {
			t.Fatalf("coordinators after removing lead-coord: %+v, want triage-2 alone", k)
		}
		lead.Call("member.add", apitest.P{"ws": apitest.PA}, body{"handle": "lead-coord", "access": "agent", "roles": []string{"coordinator"}}).
			WantStatus(t, http.StatusCreated)
		if cfg, _ := configNow(t, lead, apitest.PA); slices.Contains(cfg.Coordinators.Agents, "lead-coord") {
			t.Fatalf("lead-coord is named again after it was added back: %+v", cfg.Coordinators)
		}
		w.Check(t)
	})
}

// TestCoordinatorRoleGrantExpired (guard coord_role_grant_live counts live
// grants only): a grant past its expiry gives nothing, so naming a role it
// carries is accepted without revoking it.
func TestCoordinatorRoleGrantExpired(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		coordinator(w)
		setGrants(t, lead, apitest.PA, true)
		newGrant(t, lead, grantBody(body{"roles": []string{"implementer", "triage"}}))
		w.Clock.Advance(24 * time.Hour)
		nameCoordinators(t, lead, apitest.PA, &workflow.Coordinators{Roles: []string{"triage"}}).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}

// TestCoordinatorRoleGrantHidden: config.validate names the live grant that
// carries a role only to a caller who may read that grant; any other
// reader of the workspace sees "a provisioning grant".
func TestCoordinatorRoleGrantHidden(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		reader := w.Agent("impl-1", "box-a", "implementer")
		member := w.Human("dev-1", apitest.Member, apitest.PA)
		coordinator(w)
		setGrants(t, lead, apitest.PA, true)
		id := newGrant(t, lead, grantBody(body{"roles": []string{"implementer", "triage"}}))
		cfg, _ := configNow(t, lead, apitest.PA)
		cfg.Coordinators = &workflow.Coordinators{Roles: []string{"triage"}}
		detail := func(c *apitest.Client) string {
			var out api.ConfigValidateOut
			c.Call("config.validate", apitest.P{"ws": apitest.PA}, body{"config": cfg}).WantStatus(t, http.StatusOK).JSON(t, &out)
			for _, v := range out.Violations {
				if v.Code == "coordinator_role_grant_live" {
					return v.Detail
				}
			}
			t.Fatalf("config.validate: no coordinator_role_grant_live in %+v", out.Violations)
			return ""
		}
		if d := detail(reader); strings.Contains(d, id) || !strings.Contains(d, "a provisioning grant") {
			t.Fatalf("to impl-1, which may not read %s: %q", id, d)
		}
		if d := detail(member); strings.Contains(d, id) || !strings.Contains(d, "a provisioning grant") {
			t.Fatalf("to dev-1, a member on the web who may not read %s: %q", id, d)
		}
		if d := detail(lead); !strings.Contains(d, id) {
			t.Fatalf("to the admin: %q does not name %s", d, id)
		}
	})
}

// TestCoordinatorGrantCascade: grant.revoke with cascade removes the
// members the grant made, and drops a removed agent's handle from
// coordinators.agents in the same command, at a config version of its
// own, as member.remove does.
func TestCoordinatorGrantCascade(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		coord := coordinator(w)
		w.Agent("triage-2", "box-t", "coordinator")
		setGrants(t, lead, apitest.PA, true)
		g := newGrant(t, lead, grantBody(body{"new_agents": true}))
		provMember(coord, g, "impl-c", true, nil).WantStatus(t, http.StatusCreated)
		nameCoordinators(t, lead, apitest.PA, &workflow.Coordinators{Agents: []string{"impl-c", "triage-2"}}).WantStatus(t, http.StatusOK)
		_, before := configNow(t, lead, apitest.PA)
		lead.Call("grant.revoke", apitest.P{"id": g}, body{"reason": "The setup is done", "cascade": true}).WantStatus(t, http.StatusOK)
		cfg, after := configNow(t, lead, apitest.PA)
		if k := cfg.Coordinators; k == nil || !slices.Equal(k.Agents, []string{"triage-2"}) || after != before+1 {
			t.Fatalf("after the cascade removed impl-c: coordinators %+v at version %d, want triage-2 alone at %d", k, after, before+1)
		}
		w.Check(t)
	})
}
