package identity_test

import (
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// TestSessionStartAgentRules (R297, R298, R299): session.start gives an
// agent each acting workspace's agent_rules, whole, in workspace-key order,
// in a list of its own within 8,192 bytes; a workspace whose rules do not
// fit is listed cut, with config.get as its fix. A person's session gets
// none.
func TestSessionStartAgentRules(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		setRules := func(ws, rules string) {
			t.Helper()
			var cfg api.ConfigGetOut
			w.Lead().Call("config.get", apitest.P{"ws": ws}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
			c := cfg.Config
			c.AgentRules = rules
			w.Lead().Call("config.change", apitest.P{"ws": ws}, body{"expected_version": cfg.ConfigVersion, "config": c}).WantStatus(t, http.StatusOK)
		}
		m := w.Agent("impl-1", "box-a", "implementer", apitest.OnWorkspaces(apitest.PA, apitest.PB)).Connection()
		roles := map[string]string{apitest.PB: "implementer", apitest.PA: "implementer"}
		start := func() api.SessionStartOut {
			t.Helper()
			var out api.SessionStartOut
			m.Call("session.start", nil, startBody(m, roles)).WantStatus(t, http.StatusCreated).JSON(t, &out)
			if n := core.EncodedLen(out.AgentRules); n > api.AgentRulesBudget {
				t.Errorf("session.start: a %d-byte agent_rules list, over %d", n, api.AgentRulesBudget)
			}
			return out
		}

		// The seeded rules, whole, PA before PB.
		pb := "- PB's own rule: a hand-off names its next step."
		setRules(apitest.PB, pb)
		out := start()
		if len(out.AgentRules) != 2 || out.AgentRules[0] != (api.SessionAgentRules{Workspace: apitest.PA, Rules: workflow.SeedAgentRules}) ||
			out.AgentRules[1] != (api.SessionAgentRules{Workspace: apitest.PB, Rules: pb}) {
			t.Errorf("session.start's agent_rules: %+v, want PA's seeded rules then PB's, whole", out.AgentRules)
		}
		// How arcs work, beside the rules and outside their characters (R408).
		if out.ArcGuide != workflow.ArcGuide {
			t.Errorf("session.start's arc_guide: %q, want workflow.ArcGuide", out.ArcGuide)
		}

		// Two workspaces of 2,000 three-byte characters each come to 12,000
		// bytes: PA's fit whole, PB's are listed cut with its fix.
		wide := strings.Repeat("€", 2000)
		setRules(apitest.PA, wide)
		setRules(apitest.PB, wide)
		out = start()
		cutPB := api.SessionAgentRules{Workspace: apitest.PB, Cut: true, Fix: "baton call config.get ws=PB gives its agent_rules whole"}
		if len(out.AgentRules) != 2 || out.AgentRules[0].Rules != wide || out.AgentRules[0].Cut || out.AgentRules[1] != cutPB {
			t.Errorf("session.start's agent_rules past 8,192 bytes: %.200v, want PA whole, PB cut with config.get", out.AgentRules)
		}

		// A workspace with no rules is left out.
		setRules(apitest.PA, "")
		if out = start(); len(out.AgentRules) != 1 || out.AgentRules[0].Workspace != apitest.PB || out.AgentRules[0].Rules != wide {
			t.Errorf("session.start's agent_rules with PA's empty: %.200v, want PB's alone, whole", out.AgentRules)
		}

		// A person's CLI session gets none.
		dev := w.HumanWithRoles("dev-1", apitest.Member, []string{"implementer"}, apitest.PA, apitest.PB)
		tok, _ := personalToken(t, dev, []string{apitest.PA, apitest.PB})
		var human api.SessionStartOut
		w.Token(tok).From("192.0.2.10").Call("session.start", nil, body{"acting_roles": roles, "install_id": newInstall(), "host_label": "box-d",
			"client_version": "1.0.0"}).WantStatus(t, http.StatusCreated).JSON(t, &human)
		if human.Session.Kind != "human_cli" || human.AgentRules != nil {
			t.Errorf("a person's session.start: kind %q, agent_rules %+v, want none", human.Session.Kind, human.AgentRules)
		}
	})
}

// TestSessionStartApproveByReview: while a workspace's Approve by review
// is on, session.start gives an agent its paragraph beside the workspace's
// agent_rules, never inside them; a workspace with it off gets none.
func TestSessionStartApproveByReview(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		var cfg api.ConfigGetOut
		w.Lead().Call("config.get", apitest.P{"ws": apitest.PB}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		c := cfg.Config
		c.ApproveByReview = &workflow.ApproveByReview{On: true}
		w.Lead().Call("config.change", apitest.P{"ws": apitest.PB}, body{"expected_version": cfg.ConfigVersion, "config": c}).WantStatus(t, http.StatusOK)
		m := w.Agent("impl-1", "box-a", "implementer", apitest.OnWorkspaces(apitest.PA, apitest.PB)).Connection()
		var out api.SessionStartOut
		m.Call("session.start", nil, startBody(m, map[string]string{apitest.PA: "implementer", apitest.PB: "implementer"})).
			WantStatus(t, http.StatusCreated).JSON(t, &out)
		if len(out.AgentRules) != 2 || out.AgentRules[0].ApproveByReview != "" || out.AgentRules[1].ApproveByReview != workflow.ApproveByReviewRules ||
			strings.Contains(out.AgentRules[1].Rules, workflow.ApproveByReviewRules) {
			t.Errorf("session.start's agent_rules: %+v, want PB's paragraph beside its rules, none for PA", out.AgentRules)
		}
	})
}
