package proposal_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestAgentProposesWorkflowChange (slice 2d plan, sections 2 and 7; ruling
// 12): an agent dry-runs a workflow change that removes an occupied state
// with config.validate, which names the state until a state map moves its
// tickets; it is refused saving the change itself, and proposes it; an
// approval with another map is proposal_mismatch and moves nothing; the
// lead's approval of the body as proposed removes the state and moves each
// ticket, and every ticket.state_remapped names the proposal and its
// proposer. A state with human_only moves is not removed by a proposal
// (R395), so the lead first takes them off it. Guard proposal_mismatch.
func TestAgentProposesWorkflowChange(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		ws := apitest.P{"ws": apitest.PA}
		var keys []string
		for _, title := range []string{"Export the arcs as CSV", "Show the arcs on a phone"} {
			var out api.TicketCreateOut
			w.impl.Call("ticket.create", ws, body{"idempotency_key": w.key("create"), "title": title,
				"summary": body{"goal": "Arcs are easy to share."}}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			w.impl.Call("ticket.transition", apitest.P{"key": out.Ticket.Key}, body{"expected_version": out.Ticket.Version, "to": "ready"}).
				WantStatus(t, http.StatusOK)
			keys = append(keys, out.Ticket.Key)
		}
		inReady := func() int64 {
			return w.count("SELECT COUNT(*) FROM ticket WHERE workspace_id = ? AND state = 'ready'", w.WS(apitest.PA))
		}
		occupied := inReady()
		toBacklog := body{"ready": "backlog"}

		// Removing ready as Basic has it removes the human_only moves into
		// and out of it, which lowers the floor (R395): a person first
		// takes them off ready, on the web.
		cfg, v := w.config(apitest.PA)
		w.propose(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": withoutState(cfg, "ready"), "state_map": toBacklog}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotProposable)
		for _, m := range cfg["workflow"].(map[string]any)["transitions"].([]any) {
			e := m.(map[string]any)
			if e["label"] == "reopen" {
				e["to"] = "backlog"
			}
			if e["to"] == "wont-fix" {
				var from []any
				for _, f := range e["from"].([]any) {
					if f != "ready" {
						from = append(from, f)
					}
				}
				e["from"] = from
			}
		}
		w.lead.Call("config.change", ws, body{"expected_version": v, "config": cfg}).WantStatus(t, http.StatusOK)
		cfg, v = w.config(apitest.PA)
		next := withoutState(cfg, "ready")

		// The dry run names the occupied state until a map moves its
		// tickets, and then shows where they go.
		var dry api.ConfigValidateOut
		w.coord.Call("config.validate", ws, body{"config": next}).WantStatus(t, http.StatusOK).JSON(t, &dry)
		if dry.Valid || len(dry.Violations) == 0 || dry.Violations[0].Code != "state_in_use" || dry.Violations[0].Field != "workflow.states.ready" {
			t.Fatalf("the dry run without a map: %+v", dry.Violations)
		}
		dry = api.ConfigValidateOut{}
		w.coord.Call("config.validate", ws, body{"config": next, "state_map": toBacklog}).WantStatus(t, http.StatusOK).JSON(t, &dry)
		if !dry.Valid || len(dry.Effects) == 0 || dry.Effects[0].State != "ready" || dry.Effects[0].RemapTo != "backlog" ||
			int64(dry.Effects[0].Remapped) != occupied {
			t.Fatalf("the dry run with the map: valid %v, effects %+v, violations %+v", dry.Valid, dry.Effects, dry.Violations)
		}

		// Saving it directly is a human's; the agent proposes it.
		change := body{"expected_version": v, "config": next, "state_map": toBacklog}
		direct := body{"idempotency_key": w.key("direct")}
		for k, x := range change {
			direct[k] = x
		}
		w.coord.Call("config.change", ws, direct).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		key := w.proposed(w.coord, apitest.PA, "config.change", nil, change)

		// An approval with another map is not the body proposed.
		edited := w.approval(key)
		edited["state_map"] = body{"ready": "in-progress"}
		w.lead.Call("config.change", ws, edited).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeProposalMismatch)
		if _, now := w.config(apitest.PA); now != v || inReady() != occupied {
			t.Fatalf("an edited approval was applied: config version %d, %d tickets in ready", now, inReady())
		}

		// The body as proposed applies: ready is gone, its tickets are in
		// backlog, and each remap names the proposal and its proposer.
		w.lead.Call("config.change", ws, w.approval(key)).WantStatus(t, http.StatusOK)
		if _, now := w.config(apitest.PA); now != v+1 || inReady() != 0 {
			t.Fatalf("approved: config version %d, %d tickets in ready", now, inReady())
		}
		rows, err := w.Store().R.QueryContext(context.Background(), "SELECT payload FROM event WHERE workspace_id = ? AND type = 'ticket.state_remapped'",
			w.WS(apitest.PA))
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		moved := map[string]bool{}
		for rows.Next() {
			var p string
			if err := rows.Scan(&p); err != nil {
				t.Fatal(err)
			}
			var x map[string]any
			if err := json.Unmarshal([]byte(p), &x); err != nil {
				t.Fatal(err)
			}
			if x["from"] != "ready" || x["to"] != "backlog" || x["proposal"] != key || x["proposed_by"] != w.ActorID("coord-1") {
				t.Errorf("ticket.state_remapped: %s", p)
			}
			k, _ := x["key"].(string)
			moved[k] = true
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		for _, k := range keys {
			if !moved[k] {
				t.Errorf("%s has no ticket.state_remapped", k)
			}
		}
		if int64(len(moved)) != occupied {
			t.Errorf("%d tickets remapped; %d were in ready", len(moved), occupied)
		}
		if got := w.get(w.lead, key); got.State != "approved" {
			t.Errorf("%s: %s", key, got.State)
		}
		w.Check(t)
	})
}

// withoutState is cfg, as config.get answers it, less state and every move
// into or out of it alone.
func withoutState(cfg map[string]any, state string) map[string]any {
	b, _ := json.Marshal(cfg)
	var out map[string]any
	_ = json.Unmarshal(b, &out)
	wf := out["workflow"].(map[string]any)
	var states, moves []any
	for _, s := range wf["states"].([]any) {
		if s.(map[string]any)["name"] != state {
			states = append(states, s)
		}
	}
	for _, m := range wf["transitions"].([]any) {
		e := m.(map[string]any)
		var from []any
		for _, f := range e["from"].([]any) {
			if f != state {
				from = append(from, f)
			}
		}
		if e["to"] != state && len(from) > 0 {
			e["from"] = from
			moves = append(moves, e)
		}
	}
	wf["states"], wf["transitions"] = states, moves
	if cols, ok := out["columns"].(map[string]any); ok {
		delete(cols, state)
	}
	return out
}
