package wait_test

import (
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// typedConfig reads PA's config and its version.
func (w *world) typedConfig() (workflow.Config, int64) {
	w.t.Helper()
	var out api.ConfigGetOut
	w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	return out.Config, out.ConfigVersion
}

// change sends config.change as c with an optional state map.
func (w *world) change(c *apitest.Client, cfg workflow.Config, v int64, m map[string]string) *apitest.Response {
	b := body{"expected_version": v, "config": cfg}
	if m != nil {
		b["state_map"] = m
	}
	return c.Call("config.change", apitest.P{"ws": apitest.PA}, b)
}

// without is cfg with state and the edges into and out of it removed.
func without(cfg workflow.Config, state string) workflow.Config {
	var states []workflow.State
	for _, s := range cfg.Workflow.States {
		if s.Name != state {
			states = append(states, s)
		}
	}
	var edges []workflow.Transition
	for _, e := range cfg.Workflow.Transitions {
		var from []string
		for _, f := range e.From {
			if f != state {
				from = append(from, f)
			}
		}
		if e.To != state && len(from) > 0 {
			e.From = from
			edges = append(edges, e)
		}
	}
	cfg.Workflow.States, cfg.Workflow.Transitions = states, edges
	return cfg
}

func (w *world) state(key string) api.TicketView {
	w.t.Helper()
	var out api.TicketGetOut
	w.lead.Call("ticket.get", apitest.P{"key": key}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	return out.Ticket
}

// TestRemoveOccupiedStateNeverStrands (slice 2d plan, sections 4 and 7;
// rulings 7 and 8): removing a state that holds tickets with no map is
// refused with state_in_use, its count, a fix_call and who_can, and
// changes nothing; a map across the open/terminal line is refused; with a
// map, every ticket moves to the kept state in the change's command, each
// with one ticket.state_remapped, its version raised and the time it
// entered its state kept, and the audit's checks pass (ticket_state_known
// among them). Guards state_map_required, remap_terminal and
// remap_events.
func TestRemoveOccupiedStateNeverStrands(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		a, b := w.ticket(w.impl, nil), w.ticket(w.impl, nil)
		w.walk(a, "approved")
		w.walk(b, "approved")
		before := map[string]api.TicketView{a: w.state(a), b: w.state(b)}
		cfg, v := w.typedConfig()
		next := without(cfg, "approved")
		head := w.head(apitest.PA)

		p := w.change(w.lead, next, v, nil).WantProblem(t, http.StatusUnprocessableEntity, "config_invalid")
		if len(p.Violations) != 1 || p.Violations[0].Code != workflow.ProblemStateInUse || p.Violations[0].Field != "workflow.states.approved" ||
			!strings.Contains(p.Violations[0].Detail, "2 tickets") {
			t.Errorf("no map: %+v", p.Violations)
		}
		if p.FixCall == nil || !strings.HasSuffix(p.FixCall.Path, "/config/validate") || p.WhoCan == nil {
			t.Errorf("no map: fix_call %+v, who_can %+v", p.FixCall, p.WhoCan)
		}
		p = w.change(w.lead, next, v, map[string]string{"approved": "done"}).WantProblem(t, http.StatusUnprocessableEntity, "config_invalid")
		if len(p.Violations) != 1 || p.Violations[0].Code != workflow.ProblemRemapTerminal {
			t.Errorf("a map to done: %+v", p.Violations)
		}
		if w.head(apitest.PA) != head {
			t.Fatal("a refused change recorded an event")
		}

		var out api.ConfigChangeOut
		w.change(w.lead, next, v, map[string]string{"approved": "in-review"}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.Remapped != 2 || out.ConfigVersion != v+1 {
			t.Errorf("the acknowledgement: %+v", out)
		}
		for _, k := range []string{a, b} {
			got := w.state(k)
			if got.State != "in-review" || got.Version != before[k].Version+1 || got.StateEnteredAt != before[k].StateEnteredAt {
				t.Errorf("%s: state %s version %d entered %d; was %+v", k, got.State, got.Version, got.StateEnteredAt, before[k])
			}
		}
		if n := w.count("SELECT COUNT(*) FROM event WHERE type = 'ticket.state_remapped' AND seq > ?", head); n != 2 {
			t.Errorf("%d ticket.state_remapped, want 2", n)
		}
		if n := w.count("SELECT COUNT(*) FROM event WHERE type = 'config.changed' AND seq > ? AND payload LIKE '%\"remapped\":2%'", head); n != 1 {
			t.Errorf("config.changed names no remap")
		}
		// The map's entry for a state that holds no ticket moves nothing.
		cfg, v = w.typedConfig()
		w.change(w.lead, without(cfg, "awaiting-approval"), v, map[string]string{"awaiting-approval": "in-progress"}).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}

// TestAwaitsHumanOnOccupied (slice 2d plan, section 4 and ruling 9):
// turning awaits_human off for a state that holds tickets cancels their
// approval waits in the command; a remap out of a state that awaits a
// human cancels the ticket's wait, and a remap into one opens it. Turning
// it on is 2c's TestAwaitsHumanOnAddsWaits. Guard awaits_human_effects.
func TestAwaitsHumanOnOccupied(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		a, b := w.ticket(w.impl, nil), w.ticket(w.impl, nil)
		w.walk(a, "awaiting-approval")
		w.walk(b, "approved")
		approval := func(k string) []api.WaitRow {
			var out []api.WaitRow
			for _, x := range w.waits(k, "open") {
				if x.Kind == "approval" {
					out = append(out, x)
				}
			}
			return out
		}
		if len(approval(a)) != 1 {
			t.Fatalf("%s: %+v", a, approval(a))
		}

		// Off: a's approval wait is cancelled.
		cfg, v := w.typedConfig()
		for i := range cfg.Workflow.States {
			if cfg.Workflow.States[i].Name == "awaiting-approval" {
				cfg.Workflow.States[i].AwaitsHuman = false
			}
		}
		var out api.ConfigChangeOut
		w.change(w.lead, cfg, v, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.WaitsCancelled != 1 || len(approval(a)) != 0 {
			t.Errorf("off: %+v; open %+v", out, approval(a))
		}
		w.Check(t)

		// Into: approved is removed and mapped to sign-off, a new state that
		// awaits a human; b gets its approval wait.
		cfg, v = w.typedConfig()
		next := without(cfg, "approved")
		next.Workflow.States = append(next.Workflow.States, workflow.State{Name: "sign-off", Category: workflow.CategoryReview, AwaitsHuman: true})
		next.Workflow.Transitions = append(next.Workflow.Transitions,
			workflow.Transition{From: []string{"sign-off"}, To: "in-progress", Label: "approve", Guards: workflow.Guards{HumanOnly: true}})
		out = api.ConfigChangeOut{}
		w.change(w.lead, next, v, map[string]string{"approved": "sign-off"}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if got := approval(b); out.WaitsAdded != 1 || len(got) != 1 || got[0].Target != "sign-off" {
			t.Errorf("into: %+v; open %+v", out, got)
		}
		w.Check(t)

		// Out: sign-off is removed and mapped to in-review; b's wait is
		// cancelled.
		cfg, v = w.typedConfig()
		out = api.ConfigChangeOut{}
		w.change(w.lead, without(cfg, "sign-off"), v, map[string]string{"sign-off": "in-review"}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.WaitsCancelled != 1 || len(approval(b)) != 0 || w.state(b).State != "in-review" {
			t.Errorf("out: %+v; open %+v", out, approval(b))
		}
		w.Check(t)
	})
}

// TestApprovalForWhoSentIt (R406): an approval wait that turning
// awaits_human on, or a remap into a state that awaits a human, opens for
// a ticket impl-1 moved there is owed as the move's own is, by impl-1's
// responsible person: lead's row is for lead as impl-1's person, by
// impl-1, and pat, who may approve it, owes nothing. Guard approval_asker.
func TestApprovalForWhoSentIt(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		a := w.ticket(w.impl, nil)
		w.walk(a, "awaiting-approval")
		row := func(c *apitest.Client) string {
			var out api.OwedListOut
			c.CallQuery("owed.list", nil, map[string][]string{"dir": {"by"}, "limit": {"200"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			for _, r := range out.Rows {
				if r.Ticket == a && r.Kind == "approval" {
					return r.State + " " + r.For + "/" + r.OwedBy + " by " + r.By
				}
			}
			return ""
		}
		check := func(when, state string) {
			t.Helper()
			if got, want := row(w.lead), state+" person/lead by impl-1"; got != want {
				t.Errorf("%s: lead's row %q; want %q", when, got, want)
			}
			if got := row(w.pat); got != "" {
				t.Errorf("%s: pat owes %q", when, got)
			}
		}
		check("the move", "awaiting-approval")

		// Off, then on: config.change opens it again.
		for _, on := range []bool{false, true} {
			cfg, v := w.typedConfig()
			for i := range cfg.Workflow.States {
				if cfg.Workflow.States[i].Name == "awaiting-approval" {
					cfg.Workflow.States[i].AwaitsHuman = on
				}
			}
			w.change(w.lead, cfg, v, nil).WantStatus(t, http.StatusOK)
		}
		check("awaits_human on", "awaiting-approval")

		// A remap into sign-off, a new state that awaits a human.
		cfg, v := w.typedConfig()
		next := without(cfg, "awaiting-approval")
		next.Workflow.States = append(next.Workflow.States, workflow.State{Name: "sign-off", Category: workflow.CategoryReview, AwaitsHuman: true})
		next.Workflow.Transitions = append(next.Workflow.Transitions,
			workflow.Transition{From: []string{"sign-off"}, To: "in-progress", Label: "approve", Guards: workflow.Guards{HumanOnly: true}})
		w.change(w.lead, next, v, map[string]string{"awaiting-approval": "sign-off"}).WantStatus(t, http.StatusOK)
		check("the remap", "sign-off")
		w.Check(t)
	})
}
