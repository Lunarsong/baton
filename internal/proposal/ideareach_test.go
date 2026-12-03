package proposal_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestAgentIdeaReachesByProposal (BAT-141, R477): an agent's idea reaches
// a person who may shape it through the agent's proposal of Shape this,
// never by its filing. Filed alone, the idea is on no one's Waiting on you (the
// quiet list, BAT-D14). Once coord-1 proposes the move, its responsible
// person lead owes it under Approve, and dev-1, at the arcs permission's
// edit, finds it on Approve's quiet line; pat, below edit, finds it
// nowhere and may not approve it, since only a person at edit may make
// the move (guard proposal_arc_edit). An agent run by pat proposes its
// own idea's Shape this: dev-1 owes it and counts it, never pat.
func TestAgentIdeaReachesByProposal(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		if w.Real() {
			// The case needs an agent run by pat, below the arcs permission's
			// edit; the real operations' world confirms every connection as lead.
			t.Skip("an agent run by a member other than lead needs the inserted world")
		}
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		pat := w.Human("pat", apitest.Member, apitest.PA)
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE membership SET arcs = 'edit' WHERE workspace_id = ? AND actor_id = ?",
			w.WS(apitest.PA), w.ActorID("dev-1")); err != nil {
			t.Fatal(err)
		}
		var idea api.TicketCreateOut
		w.coord.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("idea"), "type": "arc", "title": "Cache the tax table"}).
			WantStatus(t, http.StatusCreated).JSON(t, &idea)
		ik := idea.Ticket.Key
		approve := func(c *apitest.Client, others bool) string {
			t.Helper()
			q := url.Values{"section": {"approve"}}
			if others {
				q.Set("others", "true")
			}
			return string(c.CallQuery("needs.get", nil, q, nil).WantStatus(t, http.StatusOK).Body)
		}
		for _, c := range []*apitest.Client{w.lead, dev, pat} {
			if n := approve(c, true); strings.Contains(n, ik) {
				t.Errorf("before any proposal, %s's Approve names the idea %s: %s", c.Handle, ik, n)
			}
		}

		key := w.proposed(w.coord, apitest.PA, "ticket.transition", map[string]string{"key": ik}, body{"to": "to-shape", "expected_version": 1})
		line := "Move " + ik + " from Idea to To shape"
		if n := approve(w.lead, false); !strings.Contains(n, key) || !strings.Contains(n, line) {
			t.Errorf("lead, coord-1's responsible person, does not owe %s (%s): %s", key, line, n)
		}
		if n := approve(dev, false); strings.Contains(n, key) {
			t.Errorf("dev-1 owes %s, which coord-1's responsible person owes: %s", key, n)
		}
		if n := approve(dev, true); !strings.Contains(n, key) {
			t.Errorf("dev-1, at the arcs permission's edit, finds %s nowhere on Approve's quiet line: %s", key, n)
		}
		if n := approve(pat, true); strings.Contains(n, key) {
			t.Errorf("pat, below edit, finds %s: %s", key, n)
		}
		pat.Call("proposal.get", apitest.P{"key": key}, nil).WantProblem(t, http.StatusNotFound, problem.CodeNotFound)
		pat.Call("ticket.transition", w.params(key), w.approval(key)).WantProblem(t, http.StatusForbidden, problem.CodeArcsPermissionRequired)

		// An agent run by pat, below edit: its Shape this is owed by dev-1,
		// at edit, and counted there, never by pat.
		pats := w.Agent("coord-2", "box-p", "coordinator", apitest.WithScopes("read", "write", "propose"), apitest.RunBy("pat"))
		var other api.TicketCreateOut
		pats.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("idea2"), "type": "arc", "title": "Seats for four"}).
			WantStatus(t, http.StatusCreated).JSON(t, &other)
		key2 := w.proposed(pats, apitest.PA, "ticket.transition", map[string]string{"key": other.Ticket.Key}, body{"to": "to-shape", "expected_version": 1})
		var devNeeds api.NeedsGetOut
		dev.CallQuery("needs.get", nil, url.Values{"section": {"approve"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &devNeeds)
		if devNeeds.Counts.Approve != 1 {
			t.Errorf("dev-1's Approve counts %d; want 1, coord-2's Shape this", devNeeds.Counts.Approve)
		}
		if n := approve(dev, false); !strings.Contains(n, key2) {
			t.Errorf("dev-1, at edit, does not owe %s, coord-2's Shape this, its responsible person below edit: %s", key2, n)
		}
		if n := approve(pat, true); strings.Contains(n, key2) {
			t.Errorf("pat, below edit, finds %s: %s", key2, n)
		}
		dev.Call("ticket.transition", w.params(key2), w.approval(key2)).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}
