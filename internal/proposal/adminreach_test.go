package proposal_test

import (
	"net/http"
	"sync"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// newAdminWorld is a coordWorld with one more people-only edge, backlog to
// awaiting-approval, and a BeforeLock hook: arm(op, f) runs f once, when
// op's next call has been identified and has not yet taken its lock.
func newAdminWorld(t *testing.T, engine store.Engine) (*coordWorld, func(op string, f func())) {
	t.Helper()
	var mu sync.Mutex
	var armedOp string
	var armed func()
	h := &core.Hooks{BeforeLock: func(op string) {
		mu.Lock()
		f := armed
		if op == armedOp {
			armed, armedOp = nil, ""
		} else {
			f = nil
		}
		mu.Unlock()
		if f != nil {
			f()
		}
	}}
	w := newWorld(t, engine, apitest.WithHooks(h))
	cfg, v := w.config(apitest.PA)
	cfg["provisioning_grants"] = true
	wf := cfg["workflow"].(map[string]any)
	wf["transitions"] = append(wf["transitions"].([]any), body{"from": []any{"backlog"}, "to": "awaiting-approval", "guards": body{"human_only": true}})
	w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("cfg"), "expected_version": v, "config": cfg}).
		WantStatus(t, http.StatusOK)
	mw := &moveWorld{world: w}
	mw.tk = mw.ticket("Login fails on Safari")
	cw := &coordWorld{moveWorld: mw, lc: w.Agent("lead-coord", "box-c", "coordinator", apitest.WithScopes("read", "write", "propose"))}
	return cw, func(op string, f func()) {
		mu.Lock()
		armedOp, armed = op, f
		mu.Unlock()
	}
}

// TestAdminAgentOperations (BAT-D48 B, BAT-D53): an agent a person gives
// Admin creates a grant, changes a connection's scopes and edits,
// activates and retires a template, by its session and its connection
// token, and approves a proposal that lowers the floor. Its Admin taken
// back between a call's identification and its lock, the call is refused
// (Recheck refreshes the actor's Admin); taken back, its live session and
// token are refused every admin operation and every act for people.
func TestAdminAgentOperations(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w, arm := newAdminWorld(t, engine)
		adm := w.lc
		w.giveAdmin(w.lead, "lead-coord").WantSuccess(t)

		for i, c := range []*apitest.Client{adm, adm.Connection()} {
			c.Call("grant.create", nil, body{"idempotency_key": w.key("grant"), "grantee": "coord-1", "workspaces": []string{apitest.PA},
				"scopes": []string{"read", "write"}, "max_count": 1, "expires_in_days": 1}).WantStatus(t, http.StatusCreated)
			c.Call("connection.update", apitest.P{"id": w.impl.ConnectionID},
				body{"expected_version": w.connVersion(w.impl.ConnectionID), "scopes": [][]string{{"read", "write", "claim"}, {"read", "write"}}[i]}).WantStatus(t, http.StatusOK)

			key := []string{"release", "handover"}[i]
			var ed api.TemplateEditOut
			c.Call("template.edit", apitest.P{"ws": apitest.PA, "key": key}, body{"target_kind": "ticket", "target": "task",
				"fields": []any{}, "sections": []any{}, "activate": true}).WantStatus(t, http.StatusOK)
			c.Call("template.edit", apitest.P{"ws": apitest.PA, "key": key}, body{"target_kind": "ticket", "target": "task",
				"fields": []any{}, "sections": []any{body{"heading": "Why"}}}).WantStatus(t, http.StatusOK).JSON(t, &ed)
			var act api.TemplateActivateOut
			c.Call("template.activate", apitest.P{"ws": apitest.PA, "key": key}, body{"expected_version": ed.Template.RowVersion,
				"version": ed.Template.Version}).WantStatus(t, http.StatusOK).JSON(t, &act)
			c.Call("template.retire", apitest.P{"ws": apitest.PA, "key": key}, body{"expected_version": act.Template.RowVersion,
				"reason": "Folded into the task template."}).WantStatus(t, http.StatusOK)
		}

		// A proposal that lowers the floor, alone with its reason: an agent
		// without Admin is refused its approval, the Admin agent approves it.
		cfg, v := w.config(apitest.PA)
		for _, tr := range cfg["workflow"].(map[string]any)["transitions"].([]any) {
			if tr := tr.(map[string]any); tr["to"] == "awaiting-approval" {
				delete(tr["guards"].(map[string]any), "human_only")
			}
		}
		var out api.ProposalCreateOut
		w.coord.Call("proposal.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("propose"), "operation": "config.change",
			"body": body{"expected_version": v, "config": cfg}, "reason": "Agents triage the backlog now."}).
			WantStatus(t, http.StatusCreated).JSON(t, &out)
		w.coord.Call("config.change", apitest.P{"ws": apitest.PA}, w.approval(out.Proposal.Key)).
			WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		adm.Call("config.change", apitest.P{"ws": apitest.PA}, w.approval(out.Proposal.Key)).WantStatus(t, http.StatusOK)
		if _, now := w.config(apitest.PA); now != v+1 {
			t.Fatalf("the config is at version %d after the Admin agent's approval, want %d", now, v+1)
		}

		// It acts for people with no coordinator named: a people-only move.
		adm.Call("ticket.transition", apitest.P{"key": w.tk}, wontFix(1)).WantStatus(t, http.StatusOK)
		if !w.marked("ticket.transitioned") {
			t.Fatalf("the Admin agent's people-only move carries no as_coordinator mark")
		}

		// Its Admin taken back after the call is identified, before its lock.
		var demoted *apitest.Response
		arm("ticket.transition", func() {
			var m api.MemberGetOut
			w.lead.Call("member.get", apitest.P{"ws": apitest.PA, "handle": "lead-coord"}, nil).JSON(t, &m)
			demoted = w.lead.Call("member.update", apitest.P{"ws": apitest.PA, "handle": "lead-coord"},
				body{"expected_version": m.Member.Version, "access": "agent"})
		})
		late := w.ticket("Logout fails on Safari")
		adm.Call("ticket.transition", apitest.P{"key": late}, wontFix(1)).WantStatus(t, http.StatusForbidden)
		if demoted == nil || demoted.Status != http.StatusOK {
			t.Fatalf("the hook's member.update: %+v", demoted)
		}

		// Taken back: the same session and token are refused everything.
		for _, c := range []*apitest.Client{adm, adm.Connection()} {
			cfg, v := w.config(apitest.PA)
			c.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": v, "config": cfg}).
				WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
			c.Call("member.update", apitest.P{"ws": apitest.PA, "handle": "impl-1"}, body{"expected_version": 1, "access": "admin"}).
				WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
			c.Call("grant.create", nil, body{"grantee": "coord-1", "workspaces": []string{apitest.PA}, "scopes": []string{"read"},
				"max_count": 1, "expires_in_days": 1}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
			c.Call("template.edit", apitest.P{"ws": apitest.PA, "key": "chore"}, body{"target_kind": "ticket", "target": "task",
				"fields": []any{}, "sections": []any{}}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
			c.Call("ticket.transition", apitest.P{"key": late}, wontFix(1)).WantStatus(t, http.StatusForbidden)
		}
		w.Check(t)
	})
}
