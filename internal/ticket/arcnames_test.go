package ticket_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

// approvals lists a ticket's approval waits, oldest first, each as its
// target, state and party.
func (w *world) approvals(key string) string {
	w.t.Helper()
	ws, n := splitKey(w.t, key)
	rows, err := w.Store().R.QueryContext(context.Background(), `SELECT w.target, w.state, COALESCE(w.owed_by, '') FROM wait w
		JOIN ticket t ON t.id = w.ticket_id WHERE w.workspace_id = ? AND t.number = ? AND w.kind = 'approval' ORDER BY w.created_seq`,
		w.WS(ws), n)
	if err != nil {
		w.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var target, state, by string
		if err := rows.Scan(&target, &state, &by); err != nil {
			w.t.Fatal(err)
		}
		out = append(out, strings.TrimSpace(target+" "+state+" "+strings.SplitN(by, ":", 2)[0]))
	}
	return strings.Join(out, "; ")
}

// TestTicketWorkflowEditsLeaveArcs (the coordinator's ruling on arcs'
// by-name collisions; guards awaits_human_leaves_arcs, remap_leaves_arcs
// and occupied_leaves_arcs): the ticket workflow's Building and Checking,
// named as the arc workflow's states are, change only the tickets that
// read the ticket workflow. Turning awaits_human on adds no wait to an arc
// in Building, and off cancels no arc's approval wait in Checking;
// removing Building with a map moves the ticket there and leaves the arc;
// removing Checking, where only an arc is, needs no map.
func TestTicketWorkflowEditsLeaveArcs(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		change := func(edit func(cfg *workflow.Config), m map[string]string) *apitest.Response {
			t.Helper()
			var got api.ConfigGetOut
			w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			edit(&got.Config)
			b := body{"expected_version": got.ConfigVersion, "config": got.Config}
			if m != nil {
				b["state_map"] = m
			}
			return w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, b)
		}
		awaits := func(on bool, names ...string) func(cfg *workflow.Config) {
			return func(cfg *workflow.Config) {
				for i, s := range cfg.Workflow.States {
					for _, n := range names {
						if s.Name == n {
							cfg.Workflow.States[i].AwaitsHuman = on
						}
					}
				}
			}
		}
		drop := func(name string) func(cfg *workflow.Config) {
			return func(cfg *workflow.Config) {
				var states []workflow.State
				for _, s := range cfg.Workflow.States {
					if s.Name != name {
						states = append(states, s)
					}
				}
				var moves []workflow.Transition
				for _, e := range cfg.Workflow.Transitions {
					if e.To != name && e.From[0] != name {
						moves = append(moves, e)
					}
				}
				cfg.Workflow.States, cfg.Workflow.Transitions = states, moves
			}
		}
		change(func(cfg *workflow.Config) {
			for _, s := range []workflow.State{{Name: "building", Category: workflow.CategoryActive}, {Name: "checking", Category: workflow.CategoryReview}} {
				cfg.Workflow.States = append(cfg.Workflow.States, s)
				cfg.Workflow.Transitions = append(cfg.Workflow.Transitions,
					workflow.Transition{From: []string{s.Name}, To: "in-progress", Label: "approve", Guards: workflow.Guards{HumanOnly: true}})
			}
		}, nil).WantStatus(t, http.StatusOK)
		checking, building := w.create(w.lead, apitest.PA, body{"title": "Fix the sign-in loop"}), w.create(w.lead, apitest.PA, body{"title": "Cache the board"})
		w.setState(checking, "checking")
		w.setState(building, "building")
		shaped, built := w.arcIn("building", "Checkout redesign"), w.arcIn("building", "Search rewrite")
		w.move(w.lead, shaped, "checking", nil)

		var out api.ConfigChangeOut
		change(awaits(true, "building", "checking"), nil).WantStatus(t, http.StatusOK).JSON(t, &out)
		// A ticket's wait stores whoever sent it into the state, lead
		// (R406: actor:<id>); an arc's names the arcs approvers.
		if out.WaitsAdded != 2 || w.approvals(checking) != "checking open actor" || w.approvals(building) != "building open actor" {
			t.Errorf("on: added %d; %s %q, %s %q", out.WaitsAdded, checking, w.approvals(checking), building, w.approvals(building))
		}
		if got := w.approvals(built); got != "" {
			t.Errorf("on: the arc in Building has approval waits %q, want none", got)
		}

		out = api.ConfigChangeOut{}
		change(awaits(false, "checking"), nil).WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.WaitsCancelled != 1 || w.approvals(checking) != "checking cancelled actor" {
			t.Errorf("off: cancelled %d; %s %q", out.WaitsCancelled, checking, w.approvals(checking))
		}
		if got := w.approvals(shaped); got != "checking open arcs_approvers" {
			t.Errorf("off: the arc in Checking's approval waits %q, want its own open", got)
		}

		out = api.ConfigChangeOut{}
		change(drop("building"), map[string]string{"building": "backlog"}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.Remapped != 1 || w.get(w.lead, building, nil).Ticket.State != "backlog" {
			t.Errorf("remap: %+v; %s is %s", out, building, w.get(w.lead, building, nil).Ticket.State)
		}
		if got := w.get(w.lead, built, nil).Ticket; got.State != "building" || w.lastEvent(built).Type == ticket.EventStateRemapped {
			t.Errorf("remap: the arc in Building is %s, last event %s", got.State, w.lastEvent(built).Type)
		}

		w.move(w.lead, checking, "in-progress", nil)
		change(drop("checking"), nil).WantStatus(t, http.StatusOK)
		if got := w.get(w.lead, shaped, nil).Ticket.State; got != "checking" || w.approvals(shaped) != "checking open arcs_approvers" {
			t.Errorf("removing the ticket workflow's Checking: the arc is %s with %q", got, w.approvals(shaped))
		}
	})
}
