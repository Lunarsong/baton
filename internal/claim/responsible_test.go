package claim_test

import (
	"net/http"
	"net/url"
	"reflect"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestResponsibleBesideAgent (R367, BAT-140): every read of a ticket with
// an agent on it names the agent's responsible human as it is now. The
// board card's holder and snapshot.get's live claim carry the live
// claim's connection's; ticket.get names each agent assignee's, from its
// live connections to the workspace, sorted: a revoked connection's human
// and one whose connection is to another workspace are left out, and a
// person, holder or assignee, has none.
func TestResponsibleBesideAgent(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		if w.Real() {
			// The case needs agents run by sam, pat, lee and kim; the real
			// operations' world confirms every connection as lead.
			t.Skip("agents run by members other than lead need the inserted world")
		}
		for _, h := range []string{"pat", "sam", "lee"} {
			w.Human(h, apitest.Member, apitest.PA)
		}
		w.Human("kim", apitest.Member, apitest.PB)
		a := w.Agent("plan-1", "box-a", "implementer", apitest.RunBy("sam"))
		w.Agent("plan-1", "box-c", "implementer", apitest.RunBy("pat"))
		gone := w.Agent("plan-1", "box-d", "implementer", apitest.RunBy("lee"))
		w.Agent("plan-1", "box-e", "implementer", apitest.RunBy("kim"), apitest.OnWorkspaces(apitest.PB))
		w.Lead().Call("connection.revoke", apitest.P{"id": gone.ConnectionID}, body{"reason": "Box retired"}).WantSuccess(t)

		held, free := newTicket(t, w, 1), newTicket(t, w, 2)
		take(a, held, nil).WantSuccess(t)
		take(w.Lead(), free, nil).WantSuccess(t)

		var board api.BoardGetOut
		w.Lead().Call("board.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &board)
		cards := map[string]api.Card{}
		for _, col := range board.Columns {
			for _, k := range col.Cards {
				cards[k.Key] = k
			}
		}
		if h := cards[held].Holder; h == nil || h.Actor != "plan-1" || h.HostLabel != "box-a" || h.Responsible != "sam" {
			t.Errorf("the agent's card's holder %+v; want plan-1 on box-a, sam's agent", h)
		}
		if h := cards[free].Holder; h == nil || !h.Human || h.Responsible != "" {
			t.Errorf("the person's card's holder %+v; want lead's own claim with no responsible human", h)
		}

		var snap api.Snapshot
		w.Lead().CallQuery("snapshot.get", apitest.P{"key": held}, nil, nil).WantStatus(t, http.StatusOK).JSON(t, &snap)
		if c := snap.Claim.Active; c == nil || c.Actor != "plan-1" || c.Responsible != "sam" {
			t.Errorf("snapshot.get's live claim %+v; want plan-1, sam's agent", c)
		}

		w.Lead().Call("ticket.update", apitest.P{"key": held}, body{"expected_version": ticketVersion(t, w.Lead(), held),
			"assignees": []string{"plan-1", "lead"}}).WantSuccess(t)
		want := map[string][]string{"plan-1": {"pat", "sam"}}
		for _, view := range []string{"", "current"} {
			q := url.Values{}
			if view != "" {
				q.Set("view", view)
			}
			var out api.TicketGetOut
			w.Lead().CallQuery("ticket.get", apitest.P{"key": held}, q, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			if !reflect.DeepEqual(out.AssigneeResponsible, want) {
				t.Errorf("ticket.get (view %q) names the assignees' responsible humans %v; want %v", view, out.AssigneeResponsible, want)
			}
		}
	})
}
