package proposal_test

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/canon"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/testenv"
)

// legacy rewrites a pending proposal's stored params and body as a
// proposal made before the fix round's rules would hold it: the row only,
// so the proposal's events no longer rebuild it and these tests do not run
// the checks. It returns nothing; the approval then sends the new params
// and body.
func (w *world) legacy(key string, in core.ProposalInput) {
	w.t.Helper()
	b, err := canon.Marshal(in.ProposalBody())
	if err != nil {
		w.t.Fatal(err)
	}
	h, err := core.ProposalHash(in)
	if err != nil {
		w.t.Fatal(err)
	}
	shape, err := registry.InputShape(reflect.TypeOf(in).Elem())
	if err != nil {
		w.t.Fatal(err)
	}
	params := shape.PathParams(in)
	if params == nil {
		params = map[string]string{}
	}
	p, err := canon.Marshal(params)
	if err != nil {
		w.t.Fatal(err)
	}
	_, n, _ := core.SplitProposalKey(key)
	if _, err := w.Store().W.ExecContext(context.Background(), `UPDATE proposal SET params = ?, body = ?, body_hash = ?
		WHERE number = ? AND state = 'pending'`, string(p), string(b), hex.EncodeToString(h), n); err != nil {
		w.t.Fatal(err)
	}
}

// TestConnectionProposalOnlyForProposer (ruling R82a; finding r-01): a
// connection.add proposal may add a connection only for its proposer, which
// collects the code: one whose path names impl-1, proposed by coord-1, is
// 422 not_proposable on params.handle and stored nowhere, since coord-1
// would collect the code and act as impl-1. The card of coord-1's own says
// it collects the code. A proposal for another agent stored before the rule
// is refused at approval, with nothing added. Guard proposal_own_connection.
func TestConnectionProposalOnlyForProposer(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.Agent("impl-2", "box-b", "reviewer", apitest.OnWorkspaces(apitest.PB))
		agentOf := func(agent string) map[string]string { return map[string]string{"handle": agent} }
		add := func(host string) body {
			return body{"host_label": host, "workspaces": []string{apitest.PA}, "scopes": []string{"read", "write"},
				"responsible": apitest.LeadHandle}
		}
		p := w.propose(w.coord, apitest.PA, "connection.add", agentOf("impl-1"), add("box-z")).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotProposable)
		if p.Field != "params.handle" || !strings.Contains(p.Detail, "coord-1") || !strings.Contains(p.Detail, "impl-1") {
			t.Fatalf("the refusal: %+v", p)
		}
		// A workspace the proposer is not in, and an agent of it.
		b := add("box-y")
		b["workspaces"] = []string{apitest.PA, apitest.PB}
		w.propose(w.coord, apitest.PA, "connection.add", agentOf("impl-2"), b).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotProposable)
		if n := w.count("SELECT COUNT(*) FROM proposal"); n != 0 {
			t.Fatalf("%d proposals stored", n)
		}
		own := w.proposed(w.coord, apitest.PA, "connection.add", agentOf("coord-1"), add("box-z"))
		if v := w.get(w.lead, own); !strings.Contains(v.What, "for coord-1") || !strings.Contains(v.What, "coord-1 collects its enrolment code") {
			t.Fatalf("the card's line: %q", v.What)
		}
		w.Check(t)

		// A proposal stored before the rule.
		old := w.proposed(w.coord, apitest.PA, "connection.add", agentOf("coord-1"), add("box-x"))
		w.legacy(old, &api.ConnectionAddIn{Handle: "impl-1", Body: api.ConnectionAddBody{HostLabel: "box-x", Workspaces: []string{apitest.PA},
			Scopes: []string{"read", "write"}, Responsible: apitest.LeadHandle}})
		before := w.count("SELECT COUNT(*) FROM connection")
		w.lead.Call("connection.add", w.params(old), w.approval(old)).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotProposable)
		if n := w.count("SELECT COUNT(*) FROM connection"); n != before {
			t.Fatalf("connections %d, then %d", before, n)
		}
		if v := w.get(w.lead, old); v.State != "pending" {
			t.Fatalf("the refused approval consumed %s: %s", old, v.State)
		}
	})
}

// TestConnectionProposalScopes (rulings 9 and R82e; finding r-17): no connection
// proposal gives propose or provision, which a human gives on the web:
// connection.update adding either to impl-1's box-a, and connection.add with
// either, are 422 not_proposable. Adding decide is proposable, and the
// card shows the scopes before and after. Guard proposal_connection_scopes.
func TestConnectionProposalScopes(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		id := w.text("SELECT m.id FROM connection m JOIN actor p ON p.id = m.agent_id WHERE p.handle = 'impl-1'")
		var mg api.ConnectionGetOut
		w.lead.Call("connection.get", apitest.P{"id": id}, nil).WantStatus(t, http.StatusOK).JSON(t, &mg)
		upd := func(scopes ...string) *apitest.Response {
			return w.propose(w.coord, apitest.PA, "connection.update", map[string]string{"handle": "impl-1", "id": id},
				body{"expected_version": mg.Connection.Version, "scopes": scopes})
		}
		for _, s := range []string{"propose", "provision"} {
			p := upd("read", "write", s).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotProposable)
			if p.Field != "body.scopes" || !strings.Contains(p.Detail, s) {
				t.Fatalf("%s: %+v", s, p)
			}
		}
		w.propose(w.coord, apitest.PA, "connection.add", map[string]string{"handle": "coord-1"}, body{"host_label": "box-q", "workspaces": []string{apitest.PA},
			"scopes": []string{"read", "provision"}, "responsible": apitest.LeadHandle}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotProposable)
		if n := w.count("SELECT COUNT(*) FROM proposal"); n != 0 {
			t.Fatalf("%d proposals stored", n)
		}
		var out api.ProposalCreateOut
		upd("read", "write", "decide").WantStatus(t, http.StatusCreated).JSON(t, &out)
		if v := w.get(w.lead, out.Proposal.Key); v.What != "Set connection box-a (impl-1)'s scopes from read, write to read, write, decide" {
			t.Fatalf("the card's line: %q", v.What)
		}
		w.Check(t)
	})
}

// TestConfigProposalCannotLowerFloor (rulings R82b, R444; finding r-02): a
// config.change proposal that would lower the human-only floor against
// the config in force together with another change (each case adds a
// label) is 422 not_proposable, naming each lowering under violations, and
// is stored nowhere: one subtest per clause of R82b. A change that keeps
// the floor is proposable, and so is a lowering alone
// (TestConfigProposalLowersFloor). A mixed proposal stored before the rule
// is refused at approval, and the config does not
// change. Guard proposal_config_floor.
func TestConfigProposalCannotLowerFloor(t *testing.T) {
	type change struct {
		name string
		edit func(cfg map[string]any)
		path string
	}
	kind := func(cfg map[string]any, name string) map[string]any {
		for _, k := range cfg["decision_kinds"].([]any) {
			if m := k.(map[string]any); m["name"] == name {
				return m
			}
		}
		t.Fatalf("no decision kind %s", name)
		return nil
	}
	humanOnlyOff := func(cfg map[string]any) int {
		n := 0
		for _, tr := range cfg["workflow"].(map[string]any)["transitions"].([]any) {
			if g, ok := tr.(map[string]any)["guards"].(map[string]any); ok && g["human_only"] == true {
				delete(g, "human_only")
				n++
			}
		}
		return n
	}
	// agentsWrite lets agents write the human-only field wont_fix_reason:
	// its writable_by left out.
	agentsWrite := func(cfg map[string]any) {
		delete(cfg["fields"].(map[string]any)["wont_fix_reason"].(map[string]any), "writable_by")
	}
	changes := []change{
		{"human_only_edge", func(cfg map[string]any) { humanOnlyOff(cfg) }, "body.config.workflow.transitions"},
		{"human_only_fields", func(cfg map[string]any) { cfg["human_only_fields"] = []any{} }, "body.config.human_only_fields"},
		{"answerable_by_agents", func(cfg map[string]any) {
			k := kind(cfg, "process")
			k["answerable_by"] = append(k["answerable_by"].([]any), "role:implementer")
		}, "body.config.decision_kinds.process.answerable_by"},
		{"answers_need_web_off", func(cfg map[string]any) { cfg["answers_need_web"] = false }, "body.config.answers_need_web"},
		{"provisioning_grants_on", func(cfg map[string]any) { cfg["provisioning_grants"] = true }, "body.config.provisioning_grants"},
		{"kind_authority", func(cfg map[string]any) { delete(kind(cfg, "reversal"), "roles") }, "body.config.decision_kinds.reversal.roles"},
		{"writable_by", agentsWrite, "body.config.fields.wont_fix_reason.writable_by"},
	}
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		for _, ch := range changes {
			t.Run(ch.name, func(t *testing.T) {
				{
					w := newWorld(t, engine)
					cfg, v := w.labelsConfig(apitest.PA, "design")
					ch.edit(cfg)
					p := w.propose(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg}).
						WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotProposable)
					found := false
					for _, vi := range p.Violations {
						found = found || vi.Field == ch.path
						if vi.Field != ch.path {
							t.Errorf("an unexpected floor change: %+v", vi)
						}
					}
					if !found || p.Field != "body.config" {
						t.Fatalf("the refusal names no %s: %+v", ch.path, p)
					}
					if n := w.count("SELECT COUNT(*) FROM proposal"); n != 0 {
						t.Fatalf("%d proposals stored", n)
					}
					w.Check(t)
				}
			})
		}
		t.Run("every_change", func(t *testing.T) {
			{
				w := newWorld(t, engine)
				cfg, v := w.labelsConfig(apitest.PA, "design")
				for _, ch := range changes {
					ch.edit(cfg)
				}
				p := w.propose(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg}).
					WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotProposable)
				// 17 changes: eleven human-only moves and one per other clause,
				// the first three in the detail, as many as fit in violations.
				if len(p.Violations) == 0 || !strings.Contains(p.Detail, "; and 14 more.") || !strings.Contains(p.Fix, "of the 17") {
					t.Fatalf("the refusal: %d violations, %q, %q", len(p.Violations), p.Detail, p.Fix)
				}
				if b, _ := json.Marshal(p); len(b) > core.RefusalBudget {
					t.Errorf("the refusal is %d bytes; the budget is %d", len(b), core.RefusalBudget)
				}
			}
		})
		t.Run("floor_kept", func(t *testing.T) {
			{
				w := newWorld(t, engine)
				cfg, v := w.labelsConfig(apitest.PA, "design")
				cfg["answers_need_web"], cfg["provisioning_grants"] = true, false
				kind(cfg, "technical")["answerable_by"] = []any{"human"}
				key := w.proposed(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg})

				// A proposal stored before the rule, lowering the floor, is
				// refused at approval.
				low, _ := w.labelsConfig(apitest.PA, "design")
				humanOnlyOff(low)
				var c api.ConfigChangeIn
				raw, _ := json.Marshal(body{"expected_version": v, "config": low})
				if err := json.Unmarshal(raw, &c.Body); err != nil {
					t.Fatal(err)
				}
				c.WS = apitest.PA
				w.legacy(key, &c)
				w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, w.approval(key)).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotProposable)
				if _, now := w.config(apitest.PA); now != v {
					t.Fatalf("the config moved to version %d", now)
				}
			}
		})
		t.Run("writable_by_at_approval", func(t *testing.T) {
			{
				w := newWorld(t, engine)
				cfg, v := w.labelsConfig(apitest.PA, "design")
				key := w.proposed(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg})

				// A proposal stored before the rule, letting agents write a
				// human-only field, is refused at approval.
				low, _ := w.labelsConfig(apitest.PA, "design")
				agentsWrite(low)
				var c api.ConfigChangeIn
				raw, _ := json.Marshal(body{"expected_version": v, "config": low})
				if err := json.Unmarshal(raw, &c.Body); err != nil {
					t.Fatal(err)
				}
				c.WS = apitest.PA
				w.legacy(key, &c)
				p := w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, w.approval(key)).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotProposable)
				if len(p.Violations) != 1 || p.Violations[0].Field != "body.config.fields.wont_fix_reason.writable_by" {
					t.Fatalf("the refusal names %+v; want fields.wont_fix_reason.writable_by alone", p.Violations)
				}
				if _, now := w.config(apitest.PA); now != v {
					t.Fatalf("the config moved to version %d", now)
				}

				// A person makes the same change directly, on the web: the
				// floor is theirs to lower (R82b).
				w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": v, "config": low}).WantStatus(t, http.StatusOK)
				now, _ := w.config(apitest.PA)
				if f := now["fields"].(map[string]any)["wont_fix_reason"].(map[string]any); f["writable_by"] != nil {
					t.Fatalf("wont_fix_reason is still writable_by %v", f["writable_by"])
				}
			}
		})

		// Removing what only people may do lowers the floor (R395): a
		// people-only field (a rename removes one), a human_only edge, an
		// awaits_human state.
		refused := func(t *testing.T, w *world, cfg map[string]any, v int64, paths ...string) {
			t.Helper()
			p := w.propose(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg}).
				WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotProposable)
			var got []string
			for _, vi := range p.Violations {
				got = append(got, vi.Field)
			}
			if strings.Join(got, " ") != strings.Join(paths, " ") {
				t.Fatalf("the refusal names %+v; want %s", p.Violations, strings.Join(paths, ", "))
			}
			if n := w.count("SELECT COUNT(*) FROM proposal"); n != 0 {
				t.Fatalf("%d proposals stored", n)
			}
		}
		// lead lets edit change ws's config directly, as a person does on
		// the web, and returns the config then in force.
		lead := func(t *testing.T, w *world, edit func(cfg map[string]any)) (map[string]any, int64) {
			t.Helper()
			cfg, v := w.config(apitest.PA)
			edit(cfg)
			w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": v, "config": cfg}).WantStatus(t, http.StatusOK)
			return w.labelsConfig(apitest.PA, "design")
		}
		fields := func(cfg map[string]any) map[string]any { return cfg["fields"].(map[string]any) }
		t.Run("field_removed", func(t *testing.T) {
			w := newWorld(t, engine)
			cfg, v := w.labelsConfig(apitest.PA, "design")
			delete(fields(cfg), "approval_comment")
			refused(t, w, cfg, v, "body.config.fields.approval_comment")
		})
		// The arc workflow's floor counts as the tickets' (R445): a human_only
		// arc move opened to agents, with another change, is refused.
		t.Run("arc_human_only_edge", func(t *testing.T) {
			w := newWorld(t, engine)
			cfg, v := w.labelsConfig(apitest.PA, "design")
			cfg["arc_workflow"] = arcOpened(t)
			refused(t, w, cfg, v, "body.config.arc_workflow.transitions")
		})
		t.Run("field_renamed", func(t *testing.T) {
			w := newWorld(t, engine)
			cfg, v := w.labelsConfig(apitest.PA, "design")
			f := fields(cfg)["approval_comment"].(map[string]any)
			delete(fields(cfg), "approval_comment")
			delete(f, "writable_by")
			fields(cfg)["approval_note"] = f
			refused(t, w, cfg, v, "body.config.fields.approval_comment")
		})
		t.Run("named_field_removed", func(t *testing.T) {
			// A field human_only_fields names is people-only too.
			w := newWorld(t, engine)
			cfg, v := lead(t, w, func(cfg map[string]any) {
				fields(cfg)["notes"] = map[string]any{"type": "text", "max": 200}
				cfg["human_only_fields"] = []any{"priority", "notes"}
			})
			delete(fields(cfg), "notes")
			cfg["human_only_fields"] = []any{"priority"}
			refused(t, w, cfg, v, "body.config.fields.notes")
		})
		t.Run("edge_removed", func(t *testing.T) {
			w := newWorld(t, engine)
			cfg, v := w.labelsConfig(apitest.PA, "design")
			wf := cfg["workflow"].(map[string]any)
			var keep []any
			for _, tr := range wf["transitions"].([]any) {
				if tr.(map[string]any)["label"] != "reject" {
					keep = append(keep, tr)
				}
			}
			wf["transitions"] = keep
			refused(t, w, cfg, v, "body.config.workflow.transitions")
		})
		t.Run("state_removed", func(t *testing.T) {
			// A state that awaits a human, with the human_only edge out its
			// approval needs: both go.
			w := newWorld(t, engine)
			var states, transitions []any
			cfg, v := lead(t, w, func(cfg map[string]any) {
				wf := cfg["workflow"].(map[string]any)
				states, transitions = wf["states"].([]any), wf["transitions"].([]any)
				wf["states"] = append(append([]any(nil), states...), map[string]any{"name": "on-hold", "category": "review", "awaits_human": true})
				wf["transitions"] = append(append([]any(nil), transitions...), map[string]any{"from": []any{"in-review"}, "to": "on-hold"},
					map[string]any{"from": []any{"on-hold"}, "to": "in-review", "guards": map[string]any{"human_only": true}})
			})
			wf := cfg["workflow"].(map[string]any)
			wf["states"], wf["transitions"] = states, transitions
			refused(t, w, cfg, v, "body.config.workflow.transitions", "body.config.workflow.states")
		})

		// A new move into a state only people move a ticket into, or out of
		// one only people move a ticket out of, lowers it too (R396),
		// unless the move is human_only itself.
		onHold := func(cfg map[string]any, out map[string]any) {
			wf := cfg["workflow"].(map[string]any)
			wf["states"] = append(wf["states"].([]any), map[string]any{"name": "on-hold", "category": "review"})
			wf["transitions"] = append(wf["transitions"].([]any), map[string]any{"from": []any{"in-progress"}, "to": "on-hold"}, out)
		}
		t.Run("move_into_people_only", func(t *testing.T) {
			// A new state with an open move into wont-fix.
			w := newWorld(t, engine)
			cfg, v := w.labelsConfig(apitest.PA, "design")
			onHold(cfg, map[string]any{"from": []any{"on-hold"}, "to": "wont-fix"})
			refused(t, w, cfg, v, "body.config.workflow.transitions")
		})
		t.Run("move_out_of_people_only", func(t *testing.T) {
			w := newWorld(t, engine)
			cfg, v := w.labelsConfig(apitest.PA, "design")
			wf := cfg["workflow"].(map[string]any)
			wf["transitions"] = append(wf["transitions"].([]any), map[string]any{"from": []any{"done"}, "to": "in-progress"})
			refused(t, w, cfg, v, "body.config.workflow.transitions")
		})
		t.Run("new_move_human_only", func(t *testing.T) {
			w := newWorld(t, engine)
			cfg, v := w.labelsConfig(apitest.PA, "design")
			onHold(cfg, map[string]any{"from": []any{"on-hold"}, "to": "wont-fix", "guards": map[string]any{"human_only": true}})
			w.proposed(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg})
		})

		// A new ticket starts in the initial state, so making it one only
		// people move a ticket into, or one that awaits a person, lowers
		// it too (R399); one agents reach does not.
		initial := func(cfg map[string]any, state string) {
			cfg["workflow"].(map[string]any)["initial"] = state
		}
		t.Run("initial_people_only", func(t *testing.T) {
			w := newWorld(t, engine)
			cfg, v := w.labelsConfig(apitest.PA, "design")
			initial(cfg, "approved")
			refused(t, w, cfg, v, "body.config.workflow.initial")
		})
		t.Run("initial_awaits_human", func(t *testing.T) {
			w := newWorld(t, engine)
			cfg, v := w.labelsConfig(apitest.PA, "design")
			initial(cfg, "awaiting-approval")
			refused(t, w, cfg, v, "body.config.workflow.initial")
		})
		t.Run("initial_agents_reach", func(t *testing.T) {
			w := newWorld(t, engine)
			cfg, v := w.labelsConfig(apitest.PA, "design")
			initial(cfg, "ready")
			w.proposed(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg})
		})
		t.Run("remove_then_add", func(t *testing.T) {
			// The pair that would open a people-only field to agents is
			// refused at its first proposal, made or approved: removing
			// approval_comment, then adding it back without writable_by.
			w := newWorld(t, engine)
			cfg, v := w.labelsConfig(apitest.PA, "design")
			removed, _ := w.labelsConfig(apitest.PA, "design")
			delete(fields(removed), "approval_comment")
			refused(t, w, removed, v, "body.config.fields.approval_comment")

			key := w.proposed(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg})
			var c api.ConfigChangeIn
			raw, _ := json.Marshal(body{"expected_version": v, "config": removed})
			if err := json.Unmarshal(raw, &c.Body); err != nil {
				t.Fatal(err)
			}
			c.WS = apitest.PA
			w.legacy(key, &c)
			p := w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, w.approval(key)).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotProposable)
			if len(p.Violations) != 1 || p.Violations[0].Field != "body.config.fields.approval_comment" {
				t.Fatalf("at approval, the refusal names %+v; want fields.approval_comment alone", p.Violations)
			}
			now, nv := w.config(apitest.PA)
			if nv != v || fields(now)["approval_comment"] == nil {
				t.Fatalf("the config moved to version %d: %v", nv, fields(now)["approval_comment"])
			}
		})
	})
}

// TestSessionDeniesOwnProposal pins a session's deny of its own proposal. The
// session reads the proposal (its own), but proposal.deny is a floor
// operation, so the floor refuses it 403 human_only before the deny's read
// check: never the 404 of one who may not read it (R251, R285). The
// proposal stays pending, and its proposer withdraws it.
func TestSessionDeniesOwnProposal(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		cfg, v := w.labelsConfig(apitest.PA, "design")
		key := w.proposed(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg})
		w.coord.Call("proposal.deny", apitest.P{"key": key}, body{"reason": "Not now"}).
			WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		if got := w.get(w.coord, key); got.State != "pending" {
			t.Errorf("coord reads %s after its own deny as %s; want pending", key, got.State)
		}
		w.coord.Call("proposal.withdraw", apitest.P{"key": key}, body{"expected_version": 1, "reason": "Superseded"}).WantStatus(t, http.StatusOK)
		if got := w.get(w.coord, key); got.State != "withdrawn" {
			t.Errorf("coord reads %s after its withdrawal as %s", key, got.State)
		}
	})
}
