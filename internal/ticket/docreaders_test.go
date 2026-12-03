package ticket_test

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

// TestInStatesLeavesDocs (R323, R327; guard states_leave_docs): the ticket
// PA-1 and the document PA-2 both sit in an active state of the ticket
// workflow, the document left there as a stored design ticket may be.
// InStates' active condition, which the claim flags, the behind flags and
// focus's state matches read, holds the ticket and not the document. Back
// in the design workflow's one state, a backlog state, the document is in
// no category's condition either: the behind flags read backlog.
func TestInStatesLeavesDocs(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		ctx := context.Background()
		var made api.TicketCreateOut
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"title": "Checkout flow: wrong total", "idempotency_key": "PA:test:1"}).
			WantStatus(t, http.StatusCreated).JSON(t, &made)
		doc := w.DesignTicket(t, apitest.PA, "Checkout design")
		var got api.ConfigGetOut
		lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		cfg := got.Config
		active := ""
		for _, s := range cfg.Workflow.States {
			if s.Category == workflow.CategoryActive && active == "" {
				active = s.Name
			}
		}
		ws := w.WS(apitest.PA)
		match := func(cat string) []string {
			t.Helper()
			cond, args := ticket.InStates(&cfg, cat)
			if cond == "" {
				t.Fatalf("InStates(%s): no condition", cat)
			}
			rows, err := w.Store().R.QueryContext(ctx, "SELECT t.number FROM ticket t WHERE t.workspace_id = ? AND "+cond+" ORDER BY t.number",
				append([]any{ws}, args...)...)
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			var out []string
			for rows.Next() {
				var n int64
				if err := rows.Scan(&n); err != nil {
					t.Fatal(err)
				}
				out = append(out, apitest.PA+"-"+itoa(n))
			}
			return out
		}
		if _, err := w.Store().W.ExecContext(ctx, "UPDATE ticket SET state = ? WHERE workspace_id = ?", active, ws); err != nil {
			t.Fatal(err)
		}
		if got := match(workflow.CategoryActive); !slices.Equal(got, []string{made.Ticket.Key}) {
			t.Errorf("InStates(active) with both in %q: %v, want %s alone, not the document %s", active, got, made.Ticket.Key, doc)
		}
		if _, err := w.Store().W.ExecContext(ctx, "UPDATE ticket SET state = ? WHERE workspace_id = ? AND type = ?", workflow.DesignState, ws, cfg.DesignType()); err != nil {
			t.Fatal(err)
		}
		if got := match(workflow.CategoryBacklog); slices.Contains(got, doc) {
			t.Errorf("InStates(backlog) with the document in %q: %v, want no document: the behind flags read backlog", workflow.DesignState, got)
		}
	})
}

// TestReviewRowsLeaveDocs (R327; guard states_leave_docs): PA's ticket
// workflow takes a review by another out of in-review, and the ticket
// PA-1 and the document PA-2 both sit there, the document left there as a
// stored design ticket may be. pat's Review rows in needs.get hold the
// ticket alone: a document is in the design workflow's one state, which
// is never a review state.
func TestReviewRowsLeaveDocs(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.ReviewByOther(t, apitest.PA)
		pat := w.Human("pat", apitest.Member, apitest.PA)
		key := w.create(w.lead, apitest.PA, body{"title": "Checkout flow: wrong total"})
		doc := w.DesignTicket(t, apitest.PA, "Checkout design")
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE ticket SET state = 'in-review' WHERE workspace_id = ?", w.WS(apitest.PA)); err != nil {
			t.Fatal(err)
		}
		var out api.NeedsGetOut
		pat.Call("needs.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
		var got []string
		for _, s := range out.Sections {
			if s.Section == api.SectionReview {
				for _, r := range s.Rows {
					got = append(got, r.Ticket)
				}
			}
		}
		if !slices.Equal(got, []string{key}) {
			t.Errorf("pat's Review rows with both in in-review: %v, want %s alone, not the document %s", got, key, doc)
		}
	})
}

// TestColumnWIPLeavesDocs (R327; guard states_leave_docs): ready holds a
// WIP limit of one, and the document PA-2 sits in ready, as a stored
// design ticket may. lead's move of the ticket PA-1 into ready is no
// wip_limit_reached: a column's count leaves documents out.
func TestColumnWIPLeavesDocs(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.create(w.lead, apitest.PA, body{"title": "Checkout flow: wrong total"})
		doc := w.DesignTicket(t, apitest.PA, "Checkout design")
		w.setConfig(apitest.PA, func(cfg map[string]any) {
			cfg["columns"] = map[string]any{"ready": map[string]any{"wip": 1}}
		})
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE ticket SET state = 'ready' WHERE workspace_id = ? AND type = ?",
			w.WS(apitest.PA), workflow.DesignTypeDefault); err != nil {
			t.Fatal(err)
		}
		if r := w.try(w.lead, key, "ready", nil); r.Status != http.StatusOK {
			t.Fatalf("moving %s into ready, WIP 1, with the document %s there: %d %s, want 200", key, doc, r.Status, r.Body)
		}
		// The column is full now, and its refusal names the ticket alone.
		next := w.create(w.lead, apitest.PA, body{"title": "Gift card balance in the header"})
		r := w.try(w.lead, next, "ready", nil)
		r.WantProblem(t, http.StatusConflict, "wip_limit_reached")
		var named struct {
			Tickets []string `json:"tickets"`
		}
		if err := json.Unmarshal(r.Body, &named); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(named.Tickets, []string{key}) {
			t.Errorf("wip_limit_reached for %s names %v, want %s alone, not the document %s", next, named.Tickets, key, doc)
		}
	})
}

// TestAwaitsHumanLeavesDocs (R327; guard awaits_human_leaves_docs): the
// ticket workflow gains a state named document, the design workflow's one
// state, with a human-only exit, and the ticket PA-1 sits in it beside the
// document PA-2 in its own state of that name. Turning awaits_human on for
// the state adds the ticket's approval wait and none for the document.
func TestAwaitsHumanLeavesDocs(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.create(w.lead, apitest.PA, body{"title": "Checkout flow: wrong total"})
		doc := w.DesignTicket(t, apitest.PA, "Checkout design")
		change := func(edit func(cfg *workflow.Config)) api.ConfigChangeOut {
			t.Helper()
			var got api.ConfigGetOut
			w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			edit(&got.Config)
			var out api.ConfigChangeOut
			w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": got.ConfigVersion, "config": got.Config}).
				WantStatus(t, http.StatusOK).JSON(t, &out)
			return out
		}
		change(func(cfg *workflow.Config) {
			cfg.Workflow.States = append(cfg.Workflow.States, workflow.State{Name: workflow.DesignState, Category: workflow.CategoryReview})
			cfg.Workflow.Transitions = append(cfg.Workflow.Transitions,
				workflow.Transition{From: []string{workflow.DesignState}, To: "in-progress", Label: "approve", Guards: workflow.Guards{HumanOnly: true}})
		})
		w.setState(key, workflow.DesignState)
		out := change(func(cfg *workflow.Config) {
			for i, s := range cfg.Workflow.States {
				if s.Name == workflow.DesignState {
					cfg.Workflow.States[i].AwaitsHuman = true
				}
			}
		})
		if out.WaitsAdded != 1 || w.approvals(key) != workflow.DesignState+" open actor" || w.approvals(doc) != "" {
			t.Errorf("awaits_human on for %q: %d added; %s %q, the document %s %q; want the ticket's wait alone", workflow.DesignState,
				out.WaitsAdded, key, w.approvals(key), doc, w.approvals(doc))
		}
		w.Check(t)
	})
}

// TestDocJudgedByOwnWorkflow (R341): the ticket workflow gains a review
// state named document that requires summary.goal. The document PA-n sits
// in the design workflow's state of that name, a backlog state requiring
// nothing: ticket.get names its category backlog, and summary.update
// empties its goal, since its own workflow judges it.
func TestDocJudgedByOwnWorkflow(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		doc := w.DesignTicket(t, apitest.PA, "Checkout design")
		var got api.ConfigGetOut
		w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		got.Config.Workflow.States = append(got.Config.Workflow.States, workflow.State{Name: workflow.DesignState,
			Category: workflow.CategoryReview, RequiredFields: []string{workflow.SummaryPrefix + "goal"}})
		got.Config.Workflow.Transitions = append(got.Config.Workflow.Transitions,
			workflow.Transition{From: []string{workflow.DesignState}, To: "in-progress"})
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": got.ConfigVersion, "config": got.Config}).
			WantStatus(t, http.StatusOK)

		var view api.TicketGetOut
		w.lead.Call("ticket.get", apitest.P{"key": doc}, nil).WantStatus(t, http.StatusOK).JSON(t, &view)
		if view.Ticket.Category != workflow.CategoryBacklog {
			t.Errorf("ticket.get %s: category %q, want %q, its own workflow's", doc, view.Ticket.Category, workflow.CategoryBacklog)
		}
		w.lead.Call("summary.update", apitest.P{"key": doc}, w.sumBody(doc, body{"goal": "One checkout for guests"})).WantSuccess(t)
		w.lead.Call("summary.update", apitest.P{"key": doc}, w.sumBody(doc, body{"goal": ""})).WantSuccess(t)
		w.Check(t)
	})
}

func itoa(n int64) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoa(n/10) + string(rune('0'+n%10))
}
