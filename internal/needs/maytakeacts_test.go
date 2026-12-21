package needs_test

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	needspkg "baton/internal/needs"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestMayTakeNamesWhoMayAct: lead's may_take names an agent on a
// decision, a proposal or an approval exactly when that agent's own act on
// it passes, under each of the powers it leans on, in two workspaces. PA
// names lead-coord by handle and night-coord by role; PB names pb-coord
// alone, which PA does not, and lead-coord is in both. Each agent acts on
// a row of its own, so no act decides another's row. ops-bot, which holds
// Admin in PA and no setting names, is on no row, though its acts pass
// (decision.CoordinatorAgents says why). Every agent here holds the scopes
// the acts need: may_take does not read a connection's scopes.
func TestMayTakeNamesWhoMayAct(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		s := &soak{world: w, t: t}
		scopes, both := apitest.WithScopes("read", "write", "decide", "propose"), apitest.OnWorkspaces(apitest.PA, apitest.PB)
		lc := w.Agent("lead-coord", "box-c", "planner", scopes, both)
		nc := w.Agent("night-coord", "box-n", "dispatcher", scopes)
		pb := w.Agent("pb-coord", "box-p", "builder", scopes, both)
		w.Agent("ops-bot", "box-o", "builder", scopes)
		w.lead.Call("member.update", apitest.P{"ws": apitest.PA, "handle": "ops-bot"},
			body{"idempotency_key": w.key("admin"), "expected_version": s.member("ops-bot"), "access": "admin"}).WantStatus(t, http.StatusOK)
		var cfg struct {
			ConfigVersion int64          `json:"config_version"`
			Config        map[string]any `json:"config"`
		}
		w.lead.Call("config.get", apitest.P{"ws": apitest.PB}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		cfg.Config["coordinators"] = body{"agents": []any{"pb-coord"}}
		w.lead.Call("config.change", apitest.P{"ws": apitest.PB}, body{"idempotency_key": w.key("config"), "expected_version": cfg.ConfigVersion, "config": cfg.Config}).
			WantStatus(t, http.StatusOK)

		raise := func(by *apitest.Client, ws, kind string) string {
			var out api.DecisionRaiseOut
			by.Call("decision.raise", apitest.P{"ws": ws}, body{"idempotency_key": w.key("raise"), "kind": kind, "addressee": apitest.LeadHandle,
				"question": "Does the gift card show its balance?", "options": []any{
					body{"key": "A", "label": "Yes", "explanation": "On the page.", "trade_off": "One more read"},
					body{"key": "B", "label": "No", "explanation": "By email.", "trade_off": "Slower"}},
				"recommendation": body{"option": "A", "reason": "People ask for it."}}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Decision.Key
		}
		propose := func(by *apitest.Client, ws string) string {
			var out api.ProposalCreateOut
			key := w.ticket(ws, "Old coupon banner")
			by.Call("proposal.create", apitest.P{"ws": ws}, body{"idempotency_key": w.key("propose"), "operation": "ticket.transition",
				"params": map[string]string{"key": key}, "reason": "A duplicate of an earlier ticket.",
				"body": body{"to": "wont-fix", "expected_version": s.version(key), "fields": body{"wont_fix_reason": "A duplicate."}}}).
				WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Proposal.Key
		}
		weigh := func(string) string {
			key := raise(w.impl, apitest.PA, "scope")
			var d api.DecisionGetOut
			w.lead.Call("decision.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
			w.lead.Call("decision.share", apitest.P{"key": key}, body{"idempotency_key": w.key("share"), "expected_version": d.Decision.Version,
				"to": []string{"role:planner"}, "level": "weigh_in"}).WantStatus(t, http.StatusOK)
			return key
		}
		answer := func(c *apitest.Client, key string) *apitest.Response {
			return s.reply(c, key, body{"kind": "option", "option": "A"})
		}
		approve := func(c *apitest.Client, key string) *apitest.Response { return s.try(c, key, "approved", nil) }
		rows := []struct {
			what, kind, ws string
			make           func(ws string) string
			act            func(*apitest.Client, string) *apitest.Response
		}{
			{"a decision", "decision", apitest.PA, func(ws string) string { return raise(w.impl, ws, "scope") }, answer},
			{"a decision whose kind names a role", "decision", apitest.PA, func(ws string) string { return raise(w.impl, ws, "reversal") }, answer},
			{"a decision lead-coord raised", "decision", apitest.PA, func(ws string) string { return raise(lc, ws, "scope") }, answer},
			{"a decision that asks planners to weigh in", "decision", apitest.PA, weigh, answer},
			{"a proposal", "proposal", apitest.PA, func(ws string) string { return propose(w.coord, ws) }, s.approveProposal},
			{"a proposal lead-coord made", "proposal", apitest.PA, func(ws string) string { return propose(lc, ws) }, s.approveProposal},
			{"an approval", "approval", apitest.PA, func(ws string) string { return w.awaitingApproval(ws, "Round invoice totals") }, approve},
			{"PB's decision", "decision", apitest.PB, func(ws string) string { return raise(w.impl, ws, "scope") }, answer},
			{"PB's proposal", "proposal", apitest.PB, func(ws string) string { return propose(lc, ws) }, s.approveProposal},
			{"PB's approval", "approval", apitest.PB, func(ws string) string { return w.awaitingApproval(ws, "Round invoice totals") }, approve},
		}
		lead := &core.Actor{ID: w.ActorID(apitest.LeadHandle), Handle: apitest.LeadHandle, Kind: core.KindHuman, Cred: core.CredWebSession}
		named := 0
		for _, powers := range []body{nil, {"decisions": false}, {"proposals": false}, {"close": false}, {"review_moves": false}, {"own_work": false}, {"pass_roles": true}} {
			s.name(powers)
			set, _ := json.Marshal(powers)
			for _, r := range rows {
				agents := []*apitest.Client{lc, nc, pb}
				if r.ws == apitest.PB {
					agents = []*apitest.Client{lc, pb}
				}
				for _, c := range agents {
					key := r.make(r.ws)
					got, err := needspkg.MayTakeReads(context.Background(), w.Store().R, lead, w.Clock.NowMs())
					if err != nil {
						t.Fatal(err)
					}
					names, ok := got.Names[r.kind+"/"+key]
					if !ok {
						t.Fatalf("powers %s: lead has no %s row for %s, %s", set, r.kind, key, r.what)
					}
					if slices.Contains(names, "ops-bot") {
						t.Errorf("powers %s, %s, %s: may_take %v names ops-bot, an Admin agent named nowhere", set, r.what, key, names)
					}
					has := slices.Contains(names, c.Handle)
					if has {
						named++
					}
					if a := r.act(c, key); has != (a.Status < 300) {
						t.Errorf("powers %s, %s, %s: may_take %v, but %s's act answers %d %s", set, r.what, key, names, c.Handle, a.Status, a.Body)
					}
				}
			}
		}
		if named == 0 {
			t.Error("no row named an agent")
		}
	})
}
