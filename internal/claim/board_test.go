package claim_test

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestHoldersOnBoardAndList (R200, CM3-G1, CM3-G2; board-3.html): a held
// ticket's list row says whether the caller's session holds it, its card
// carries the holder line and the lease ring, and the Agents strip lists
// the agent with its count; once the holder has missed two renewals, the
// row and the card say it is not renewing. An unheld ticket has none.
func TestHoldersOnBoardAndList(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a := w.Agent("impl-1", "host-1", "implementer")
		b := w.Agent("impl-2", "host-2", "implementer")
		held, free := newTicket(t, w, 1), newTicket(t, w, 2)
		take(a, held, nil).WantSuccess(t)
		rows := func(c *apitest.Client) map[string]api.TicketRow {
			t.Helper()
			var out api.TicketListOut
			c.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, url.Values{"limit": {"200"}}, nil).
				WantStatus(t, http.StatusOK).JSON(t, &out)
			m := map[string]api.TicketRow{}
			for _, r := range out.Tickets {
				m[r.Key] = r
			}
			return m
		}
		board := func() (map[string]api.Card, api.BoardGetOut) {
			t.Helper()
			var out api.BoardGetOut
			w.Lead().Call("board.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			m := map[string]api.Card{}
			for _, col := range out.Columns {
				for _, k := range col.Cards {
					m[k.Key] = k
				}
			}
			return m, out
		}
		if r := rows(a); r[held].Holder != api.RowHolderMe || r[held].Lease != "" || r[free].Holder != "" {
			t.Errorf("the holder's rows: held %q %q, free %q; want me, no lease, none", r[held].Holder, r[held].Lease, r[free].Holder)
		}
		if r := rows(b); r[held].Holder != api.RowHolderOther {
			t.Errorf("another agent's row of the held ticket says %q, want other", r[held].Holder)
		}
		cards, out := board()
		h := cards[held].Holder
		if h == nil || h.Actor != "impl-1" || h.HostLabel != "host-1" || h.Human || h.LeaseS <= 0 || h.ExpiresAt <= 0 || h.NotRenewing {
			t.Errorf("the held card's holder %+v; want impl-1 on host-1 with its lease, renewing", h)
		}
		if cards[free].Holder != nil {
			t.Errorf("the free card has a holder %+v", cards[free].Holder)
		}
		if len(out.Agents) != 1 || out.Agents[0].Actor != "impl-1" || out.Agents[0].HostLabel != "host-1" ||
			out.Agents[0].Claims != "1" || out.AgentsCount != 0 {
			t.Errorf("the Agents strip %+v (count %d); want impl-1 on host-1 holding 1", out.Agents, out.AgentsCount)
		}
		// R226 item 7 (B2-G26): the workspace's live claims, which the
		// Limits and timings tab's line reads.
		var raw map[string]any
		w.Lead().Call("board.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &raw)
		if raw["claims_held"] != float64(1) {
			t.Errorf("board.get's claims_held %v, want 1", raw["claims_held"])
		}
		w.Clock.Advance(time.Duration(h.LeaseS) * time.Second * 2 / 3)
		if r := rows(a); r[held].Lease != api.RowLeaseNotRenewing {
			t.Errorf("after two missed renewals the row's lease is %q, want not_renewing", r[held].Lease)
		}
		if cards, _ = board(); cards[held].Holder == nil || !cards[held].Holder.NotRenewing {
			t.Errorf("after two missed renewals the card's holder is %+v, want not renewing", cards[held].Holder)
		}
	})
}
