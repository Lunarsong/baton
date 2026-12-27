package proposal_test

import (
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/proposal"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// TestConfigChanges (BAT-298): a config proposal says its changes as the
// review of the same config does, each state and move by its key, to its
// approver, to an operator who is no member and to the agent that made it.
// They are against the config in force: a save made since shows as what the
// proposal would undo. Once it is approved it lists none, whatever is saved
// later.
func TestConfigChanges(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		ops := w.Human("ops", apitest.Member) // a member of no workspace
		var who api.PersonGetOut
		w.lead.Call("person.get", apitest.P{"handle": "ops"}, nil).WantStatus(t, http.StatusOK).JSON(t, &who)
		w.lead.Call("person.update", apitest.P{"handle": "ops"}, body{"expected_version": who.Person.Version, "operator": true}).WantStatus(t, http.StatusOK)
		cfg, v := w.config(apitest.PA)
		wf := cfg["workflow"].(map[string]any)
		moves := wf["transitions"].([]any)
		var opened string
		for _, m := range moves {
			e := m.(map[string]any)
			g, _ := e["guards"].(map[string]any)
			if from, ok := e["from"].([]any); ok && len(from) == 1 && g["requires_claim"] == true {
				delete(g, "requires_claim")
				opened = "moves." + from[0].(string) + "->" + e["to"].(string) + ".guards.requires_claim"
				break
			}
		}
		if opened == "" {
			t.Fatal("the config has no move of one state that needs a claim")
		}
		states := wf["states"].([]any)
		states[0].(map[string]any)["label"] = "Ideas"
		renamed := "states." + states[0].(map[string]any)["name"].(string) + ".label"
		cfg["agent_rules"] = "Say what you claim.\n" + strings.Repeat("Keep a claim short and say why. ", 40)
		key := w.proposed(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg})

		// read is the proposal's changes as c reads them, whole or in its card.
		read := func(c *apitest.Client, full string) api.ProposalView {
			t.Helper()
			var out api.ProposalGetOut
			c.CallQuery("proposal.get", apitest.P{"key": key}, url.Values{"full": {full}}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			return out.Proposal
		}
		review := func() []workflow.Change {
			t.Helper()
			var out api.ConfigValidateOut
			w.lead.CallQuery("config.validate", apitest.P{"ws": apitest.PA}, url.Values{"full": {"true"}}, body{"config": cfg}).WantStatus(t, http.StatusOK).JSON(t, &out)
			return out.Changes
		}
		same := func(when string) []string {
			t.Helper()
			want := review()
			for _, c := range []*apitest.Client{w.lead, ops, w.coord} {
				if p := read(c, "true"); !reflect.DeepEqual(p.Changes, want) || p.Omitted != nil {
					t.Fatalf("%s, %s reads the changes %+v, omitted %+v; the review lists %+v", when, c.Handle, p.Changes, p.Omitted, want)
				}
			}
			var paths []string
			for _, c := range want {
				paths = append(paths, c.Path)
			}
			return paths
		}
		if got, want := same("as proposed"), []string{renamed, opened, "agent_rules"}; !slices.Equal(got, want) {
			t.Fatalf("the changes are of %v, want %v", got, want)
		}
		// The agent's card names each by key too, in its 8 KB.
		card := read(w.coord, "false")
		if len(card.Changes) != 3 || card.Changes[1].Path != opened || card.Changes[1].Before != "true" || card.Changes[1].After != "" {
			t.Fatalf("the card's changes: %+v", card.Changes)
		}

		// Someone saves a label meanwhile: the proposal would take it away.
		w.save(w.labelsConfig(apitest.PA, "design"))
		if got, want := same("after a save"), []string{renamed, opened, "agent_rules", "labels"}; !slices.Equal(got, want) {
			t.Fatalf("after a save the changes are of %v, want %v", got, want)
		}

		// Approved, and then the config changes again: that is not its change.
		_, v = w.config(apitest.PA)
		key = w.proposed(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg})
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, w.approval(key)).WantStatus(t, http.StatusOK)
		w.save(w.labelsConfig(apitest.PA, "hosting"))
		if p := read(w.lead, "true"); p.State != "approved" || len(p.Changes) != 0 || len(p.Diff) != 0 || p.What != "Change PA's config" {
			t.Fatalf("%s after its approval and a later save: %s, %q, changes %+v, diff %+v", key, p.State, p.What, p.Changes, p.Diff)
		}

		// Its line names what says who may do what before the rest.
		cfg, v = w.config(apitest.PA)
		cfg["agent_rules"], cfg["done_words"], cfg["others_may_answer"], cfg["limits"] = "Claim first.", []any{"shipped"}, false, map[string]any{"workspace": 9}
		cfg["workflow"].(map[string]any)["states"].([]any)[0].(map[string]any)["label"] = "Later"
		key = w.proposed(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg})
		if p := read(w.lead, "true"); p.What != "Change PA's config: workflow, limits, agent rules and 2 more" {
			t.Fatalf("the line of a change to five sections: %q", p.What)
		}

		// A new order of the columns alone lets a coordinator make a move: said
		// alike, as a change of its own (BAT-301).
		cfg, v = w.config(apitest.PA)
		wf = cfg["workflow"].(map[string]any)
		states = wf["states"].([]any)
		back := states[1].(map[string]any)["name"].(string) + "->" + states[0].(map[string]any)["name"].(string)
		wf["transitions"] = append(wf["transitions"].([]any), body{"from": []any{states[1].(map[string]any)["name"]}, "to": states[0].(map[string]any)["name"], "guards": body{"human_only": true}})
		cfg["coordinators"] = body{"agents": []string{w.coord.Handle}, "powers": body{"review_moves": false}}
		w.save(cfg, v)
		cfg, v = w.config(apitest.PA)
		states = cfg["workflow"].(map[string]any)["states"].([]any)
		states[0], states[1] = states[1], states[0]
		key = w.proposed(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg})
		if got, want := same("a new order"), []string{"states.order", "moves." + back + ".coordinator_power"}; !slices.Equal(got, want) {
			t.Fatalf("a new order's changes are of %v, want %v", got, want)
		}

		// So does a new people-only move, under a power that is on.
		cfg, v = w.config(apitest.PA)
		wf = cfg["workflow"].(map[string]any)
		states = wf["states"].([]any)
		from, to := states[0].(map[string]any)["name"].(string), states[2].(map[string]any)["name"].(string)
		wf["transitions"] = append(wf["transitions"].([]any), body{"from": []any{from}, "to": to, "guards": body{"human_only": true}})
		key = w.proposed(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg})
		if got, want := same("a new people-only move"), []string{"moves." + from + "->" + to + ".coordinator_power", "moves." + from + "->" + to}; !slices.Equal(got, want) {
			t.Fatalf("a new people-only move's changes are of %v, want %v", got, want)
		}
		w.Check(t)
	})
}

// save puts a config in force on the web.
func (w *world) save(cfg map[string]any, v int64) {
	w.t.Helper()
	w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("save"), "expected_version": v, "config": cfg}).
		WantStatus(w.t, http.StatusOK)
}

// TestConfigChangesCard: a card's changes and its diff share its 8 KB, each
// cut counted, and neither is left out for the other (BAT-298).
func TestConfigChangesCard(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		cfg, v := w.config(apitest.PA)
		// Every move the workflow does not allow yet, each with rules of its own.
		wf := cfg["workflow"].(map[string]any)
		has := map[string]bool{}
		for _, m := range wf["transitions"].([]any) {
			for _, from := range m.(map[string]any)["from"].([]any) {
				has[from.(string)+">"+m.(map[string]any)["to"].(string)] = true
			}
		}
		var names []string
		for _, s := range wf["states"].([]any) {
			names = append(names, s.(map[string]any)["name"].(string))
		}
		for _, from := range names {
			for _, to := range names {
				if from != to && !has[from+">"+to] {
					wf["transitions"] = append(wf["transitions"].([]any), body{"from": []string{from}, "to": to,
						"guards": body{"human_only": true, "requires_reason": true, "requires_handoff": true}})
				}
			}
		}
		key := w.proposed(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg})
		r := w.coord.Call("proposal.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK)
		var card, whole api.ProposalGetOut
		r.JSON(t, &card)
		w.coord.CallQuery("proposal.get", apitest.P{"key": key}, url.Values{"full": {"true"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &whole)
		p, all := card.Proposal, whole.Proposal
		if len(r.Body) > proposal.CardBudget || !p.Truncated || p.Omitted == nil {
			t.Fatalf("the card is %d bytes of %d, truncated %v, omitted %+v", len(r.Body), proposal.CardBudget, p.Truncated, p.Omitted)
		}
		if len(all.Changes) <= proposal.CardChanges || len(p.Changes) < 5 || len(p.Diff) < 5 || len(p.Changes)+p.Omitted.Changes != len(all.Changes) || len(p.Diff)+p.Omitted.DiffChanges != len(all.Diff) {
			t.Fatalf("the card has %d changes and %d of the diff, omitted %+v, of %d and %d", len(p.Changes), len(p.Diff), p.Omitted, len(all.Changes), len(all.Diff))
		}
		w.Check(t)
	})
}
