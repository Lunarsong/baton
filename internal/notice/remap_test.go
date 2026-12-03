package notice_test

import (
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// renamed is cfg with state from called to, in its states and its edges.
func renamed(cfg workflow.Config, from, to string) workflow.Config {
	states := make([]workflow.State, len(cfg.Workflow.States))
	for i, s := range cfg.Workflow.States {
		if s.Name == from {
			s.Name = to
		}
		states[i] = s
	}
	edges := make([]workflow.Transition, len(cfg.Workflow.Transitions))
	for i, e := range cfg.Workflow.Transitions {
		f := make([]string, len(e.From))
		for j, s := range e.From {
			if s == from {
				s = to
			}
			f[j] = s
		}
		e.From = f
		if e.To == from {
			e.To = to
		}
		edges[i] = e
	}
	cfg.Workflow.States, cfg.Workflow.Transitions = states, edges
	if c, ok := cfg.Columns[from]; ok {
		cols := map[string]workflow.Column{to: c}
		for s, c := range cfg.Columns {
			if s != from {
				cols[s] = c
			}
		}
		cfg.Columns = cols
	}
	return cfg
}

// TestRemapKeepsClaim (ruling 12, R176 B3-G1; guard remap_claim): a remap
// of a held ticket's state neither ends nor moves its claim, and its holder
// is told once, on its next read.
func TestRemapKeepsClaim(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		k := newTicket(t, w.World, 1)
		held := w.take(k)
		w.want("holding the claim", 200, nil)
		lead := w.Lead()
		var cfg api.ConfigGetOut
		lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": cfg.ConfigVersion,
			"config": renamed(cfg.Config, "in-progress", "doing"), "state_map": body{"in-progress": "doing"}}).WantSuccess(t)

		// Read as the lead: the agent's own reply would carry the notice.
		var snap api.Snapshot
		lead.Call("snapshot.get", apitest.P{"key": k}, nil).WantStatus(t, http.StatusOK).JSON(t, &snap)
		if snap.Ticket.State != "doing" {
			t.Fatalf("after the remap the ticket is in %q; want doing", snap.Ticket.State)
		}
		a := snap.Claim.Active
		if a == nil || a.ID != held.Claim || a.State != "active" || a.Version != 1 {
			t.Fatalf("after the remap the live claim is %+v; want %s, active, at version 1, untouched", a, held.Claim)
		}
		w.want("after the remap", 200, []string{k + " moved from in-progress to doing at " + w.at("ticket.state_remapped") +
			" by a workflow change lead made; you still hold it."})
		w.want("read again", 200, nil)
	})
}
