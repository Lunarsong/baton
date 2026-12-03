package proposal_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// arcOpened is the arc workflow's seed as config.get shows a config, with
// its human_only move from idea to to-shape open to agents (R445).
func arcOpened(t *testing.T) map[string]any {
	t.Helper()
	wf := workflow.ArcWorkflowSeed()
	for i := range wf.Transitions {
		if wf.Transitions[i].To == "to-shape" && wf.Transitions[i].From[0] == "idea" {
			wf.Transitions[i].Guards.HumanOnly = false
		}
	}
	raw, err := json.Marshal(wf)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestConfigProposalLowersFloor (ruling R444): an agent with propose may
// propose a config change that lowers the human-only floor and nothing
// else, with a reason. Its card lists each lowered rule in the floor
// check's words and its row marks it, for the workspace's admins alone: a
// member neither reads nor approves it, and an agent's approval is
// refused. Without a reason, at creation or at approval, it is refused;
// mixed with another change it is refused, naming the lowering to propose
// alone (TestConfigProposalCannotLowerFloor's cases).
func TestConfigProposalLowersFloor(t *testing.T) {
	// lowered is PA's config with its first human_only edge open to
	// agents, and how many moves that opens.
	lowered := func(w *world) (map[string]any, int64, int) {
		cfg, v := w.config(apitest.PA)
		for _, tr := range cfg["workflow"].(map[string]any)["transitions"].([]any) {
			if g, ok := tr.(map[string]any)["guards"].(map[string]any); ok && g["human_only"] == true {
				delete(g, "human_only")
				return cfg, v, len(tr.(map[string]any)["from"].([]any))
			}
		}
		t.Fatal("PA's config has no human_only edge")
		return nil, 0, 0
	}
	create := func(w *world, cfg map[string]any, v int64, reason string) *apitest.Response {
		return w.coord.Call("proposal.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("propose"), "operation": "config.change",
			"body": body{"expected_version": v, "config": cfg}, "reason": reason})
	}
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		t.Run("alone_with_reason", func(t *testing.T) {
			w := newWorld(t, engine)
			member := w.Human("mo", apitest.Member, apitest.PA)
			cfg, v, moves := lowered(w)
			var out api.ProposalCreateOut
			create(w, cfg, v, "Agents triage the backlog now.").WantStatus(t, http.StatusCreated).JSON(t, &out)
			key := out.Proposal.Key

			// The admin's card names each lowered rule; the row marks it.
			card := w.get(w.lead, key)
			if len(card.Lowers) != moves || !card.MayApprove {
				t.Fatalf("the card lists %q (may_approve %v); want %d lowered moves", card.Lowers, card.MayApprove, moves)
			}
			for _, l := range card.Lowers {
				if !strings.HasPrefix(l, "Agents may now move a ticket from ") || !strings.HasSuffix(l, " Only people could before.") {
					t.Errorf("a lowered rule in other words: %q", l)
				}
			}
			var list api.ProposalListOut
			w.lead.Call("proposal.list", apitest.P{"workspace": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
			if len(list.Proposals) != 1 || !list.Proposals[0].LowersFloor {
				t.Fatalf("the admin's list: %+v", list.Proposals)
			}

			// A member neither reads nor approves it.
			member.Call("proposal.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusNotFound)
			var theirs api.ProposalListOut
			member.Call("proposal.list", apitest.P{"workspace": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &theirs)
			if len(theirs.Proposals) != 0 {
				t.Fatalf("a member lists %+v", theirs.Proposals)
			}
			member.Call("config.change", apitest.P{"ws": apitest.PA}, w.approval(key)).WantProblem(t, http.StatusForbidden, problem.CodeAccessRequired)

			// An agent's approval is refused, its proposer's or another's.
			for _, a := range []*apitest.Client{w.coord, w.impl} {
				a.Call("config.change", apitest.P{"ws": apitest.PA}, w.approval(key)).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
			}
			if _, now := w.config(apitest.PA); now != v {
				t.Fatalf("the config moved to version %d", now)
			}

			// The admin approves it on the web, and the card lists nothing
			// once the lowering is in force.
			w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, w.approval(key)).WantStatus(t, http.StatusOK)
			if _, now := w.config(apitest.PA); now != v+1 {
				t.Fatalf("the config is at version %d after the approval", now)
			}
			if after := w.get(w.lead, key); after.State != "approved" || len(after.Lowers) != 0 {
				t.Fatalf("after the approval: %s, %q", after.State, after.Lowers)
			}
			w.Check(t)
		})
		t.Run("no_reason", func(t *testing.T) {
			w := newWorld(t, engine)
			cfg, v, _ := lowered(w)
			// The schema refuses an empty reason; the floor check, one that
			// shows nothing: spaces, or characters that render as nothing.
			create(w, cfg, v, "").WantStatus(t, http.StatusBadRequest)
			for _, blank := range []string{"   ", "\u00a0\u3000", "\u200b\u2060"} {
				if p := create(w, cfg, v, blank).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed); p.Field != "body.reason" {
					t.Fatalf("the refusal of %q names no reason: %+v", blank, p)
				}
			}
			if n := w.count("SELECT COUNT(*) FROM proposal"); n != 0 {
				t.Fatalf("%d proposals stored", n)
			}
		})
		t.Run("no_reason_at_approval", func(t *testing.T) {
			// A proposal stored without a reason is refused at approval.
			w := newWorld(t, engine)
			cfg, v, _ := lowered(w)
			var out api.ProposalCreateOut
			create(w, cfg, v, "Agents triage the backlog now.").WantStatus(t, http.StatusCreated).JSON(t, &out)
			if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE proposal SET reason = ' '"); err != nil {
				t.Fatal(err)
			}
			w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, w.approval(out.Proposal.Key)).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
			if _, now := w.config(apitest.PA); now != v {
				t.Fatalf("the config moved to version %d", now)
			}
		})
		t.Run("arc_alone", func(t *testing.T) {
			// An arc move opened to agents lowers the floor too; the card
			// names it in the arc workflow's labels (R445).
			w := newWorld(t, engine)
			cfg, v := w.config(apitest.PA)
			cfg["arc_workflow"] = arcOpened(t)
			var out api.ProposalCreateOut
			create(w, cfg, v, "Agents shape the briefs they are given.").WantStatus(t, http.StatusCreated).JSON(t, &out)
			want := "Agents may now move an arc from Idea to To shape. Only people could before."
			if card := w.get(w.lead, out.Proposal.Key); len(card.Lowers) != 1 || card.Lowers[0] != want {
				t.Fatalf("the card lists %q; want %q", card.Lowers, want)
			}
			var list api.ProposalListOut
			w.lead.Call("proposal.list", apitest.P{"workspace": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
			if len(list.Proposals) != 1 || !list.Proposals[0].LowersFloor {
				t.Fatalf("the admin's list: %+v", list.Proposals)
			}
		})
		t.Run("mixed", func(t *testing.T) {
			w := newWorld(t, engine)
			cfg, v, moves := lowered(w)
			cfg["labels"] = append(cfg["labels"].([]any), "design")
			p := create(w, cfg, v, "Agents triage the backlog now.").WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotProposable)
			if p.Field != "body.config" || len(p.Violations) != moves || !strings.Contains(p.Detail, "proposed alone") || !strings.Contains(p.Fix, "Propose the lowering alone") {
				t.Fatalf("the refusal: %+v", p)
			}
		})
		t.Run("agents_may_merge_alone", func(t *testing.T) {
			// Turning similar.agents_may_merge on stays a person's edit,
			// even alone and with a reason (R418, R444): refused naming the
			// setting, and stored nowhere.
			w := newWorld(t, engine)
			cfg, v := w.config(apitest.PA)
			cfg["similar"] = body{"agents_may_merge": true}
			p := create(w, cfg, v, "Agents clear the duplicates the find check reports.").WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotProposable)
			if p.Field != "body.config.similar.agents_may_merge" || !strings.HasPrefix(p.Detail, "No proposal may make this change: ") {
				t.Fatalf("the refusal: %+v", p)
			}
			var list api.ProposalListOut
			w.lead.Call("proposal.list", apitest.P{"workspace": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
			if len(list.Proposals) != 0 {
				t.Fatalf("the refused proposal is listed: %+v", list.Proposals)
			}
			if _, now := w.config(apitest.PA); now != v {
				t.Fatalf("the config moved to version %d", now)
			}
		})
		t.Run("agents_may_shape_alone", func(t *testing.T) {
			// Turning agents_may_shape on stays a person's edit, as
			// agents_may_merge does (BAT-D32): refused naming the setting.
			w := newWorld(t, engine)
			cfg, v := w.config(apitest.PA)
			cfg["agents_may_shape"] = true
			p := create(w, cfg, v, "Agents shape the ideas they file.").WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotProposable)
			if p.Field != "body.config.agents_may_shape" || !strings.HasPrefix(p.Detail, "No proposal may make this change: ") {
				t.Fatalf("the refusal: %+v", p)
			}
		})
		t.Run("approve_by_review_alone", func(t *testing.T) {
			// Turning approve_by_review on, or widening it, is a person's
			// edit (BAT-249, approve_by_review_web_only); narrowing it is
			// an ordinary proposal.
			w := newWorld(t, engine)
			cfg, v := w.config(apitest.PA)
			cfg["approve_by_review"] = map[string]any{"on": true, "priorities": []string{"low"}}
			p := create(w, cfg, v, "Agents' reviews approve low tickets.").WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotProposable)
			if p.Field != "body.config.approve_by_review" {
				t.Fatalf("the refusal: %+v", p)
			}
			w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": v, "config": cfg}).WantStatus(t, http.StatusOK)
			cfg, v = w.config(apitest.PA)
			cfg["approve_by_review"] = map[string]any{"on": true}
			p = create(w, cfg, v, "Agents' reviews approve every ticket.").WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotProposable)
			if p.Field != "body.config.approve_by_review" {
				t.Fatalf("widening, the refusal: %+v", p)
			}
			cfg["approve_by_review"] = map[string]any{"on": false}
			create(w, cfg, v, "Approve by review is off for now.").WantStatus(t, http.StatusCreated)
		})
		t.Run("coordinators_alone", func(t *testing.T) {
			// Naming a coordinator, or turning a coordinator power on, is
			// a person's edit, not even proposable alone (BAT-D43 B, D46).
			w := newWorld(t, engine)
			cfg, v := w.config(apitest.PA)
			cfg["coordinators"] = map[string]any{"roles": []string{"coordinator"}}
			p := create(w, cfg, v, "A coordinator unblocks the board.").WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotProposable)
			if p.Field != "body.config.coordinators" {
				t.Fatalf("the refusal: %+v", p)
			}
			w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": v, "config": cfg}).WantStatus(t, http.StatusOK)
			cfg, v = w.config(apitest.PA)
			cfg["coordinators"] = map[string]any{"roles": []string{"coordinator"}, "powers": map[string]bool{"cancel_wait": true}}
			p = create(w, cfg, v, "A coordinator cancels stale waits.").WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotProposable)
			if p.Field != "body.config.coordinators.powers.cancel_wait" {
				t.Fatalf("the refusal: %+v", p)
			}
			// Dropping a key set off, whose default is on, turns it on.
			cfg["coordinators"] = map[string]any{"roles": []string{"coordinator"}, "powers": map[string]bool{"close": false}}
			w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": v, "config": cfg}).WantStatus(t, http.StatusOK)
			cfg, v = w.config(apitest.PA)
			cfg["coordinators"] = map[string]any{"roles": []string{"coordinator"}}
			p = create(w, cfg, v, "Coordinators close stale work again.").WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotProposable)
			if p.Field != "body.config.coordinators.powers.close" {
				t.Fatalf("the refusal: %+v", p)
			}
		})
		t.Run("stale", func(t *testing.T) {
			// The config moved after the proposal: its approval hears so
			// (409), not that it changes more besides.
			w := newWorld(t, engine)
			cfg, v, _ := lowered(w)
			var out api.ProposalCreateOut
			create(w, cfg, v, "Agents triage the backlog now.").WantStatus(t, http.StatusCreated).JSON(t, &out)
			moved, _ := w.labelsConfig(apitest.PA, "security")
			w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": v, "config": moved}).WantStatus(t, http.StatusOK)
			// Its card says it is out of date and lists no lowered rules,
			// which would read the config's moves since as its own (R445).
			if card := w.get(w.lead, out.Proposal.Key); !card.Stale || len(card.Lowers) != 0 {
				t.Fatalf("the stale card: stale %v, lowers %q", card.Stale, card.Lowers)
			}
			var list api.ProposalListOut
			w.lead.Call("proposal.list", apitest.P{"workspace": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
			if len(list.Proposals) != 1 || !list.Proposals[0].Stale || list.Proposals[0].LowersFloor {
				t.Fatalf("the admin's list: %+v", list.Proposals)
			}
			w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, w.approval(out.Proposal.Key)).WantProblem(t, http.StatusConflict, problem.CodeVersionConflict)
			if _, now := w.config(apitest.PA); now != v+1 {
				t.Fatalf("the config is at version %d", now)
			}
		})
	})
}
