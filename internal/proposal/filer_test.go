package proposal_test

import (
	"net/http"
	"net/url"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestProposedMoveKeepsFiler (BAT-244; guard created_by_filter): an
// agent's idea that moves through an approved proposal stays the agent's.
// ticket.list created_by=coord-1 lists it and its row names coord-1, as
// ticket.get's created_by does; the approver's created_by=me lists it not.
// ticket.create itself is not proposable, so an approval never files a
// ticket.
func TestProposedMoveKeepsFiler(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		var idea api.TicketCreateOut
		w.coord.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("idea"), "type": "arc", "title": "Cache the tax table"}).
			WantStatus(t, http.StatusCreated).JSON(t, &idea)
		ik := idea.Ticket.Key
		key := w.proposed(w.coord, apitest.PA, "ticket.transition", map[string]string{"key": ik}, body{"to": "to-shape", "expected_version": 1})
		w.lead.Call("ticket.transition", w.params(key), w.approval(key)).WantStatus(t, http.StatusOK)
		list := func(by string) map[string]api.TicketRow {
			t.Helper()
			var out api.TicketListOut
			w.lead.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, url.Values{"created_by": {by}, "limit": {"200"}}, nil).
				WantStatus(t, http.StatusOK).JSON(t, &out)
			rows := map[string]api.TicketRow{}
			for _, r := range out.Tickets {
				rows[r.Key] = r
			}
			return rows
		}
		var g api.TicketGetOut
		w.lead.Call("ticket.get", apitest.P{"key": ik}, nil).WantStatus(t, http.StatusOK).JSON(t, &g)
		if g.Ticket.State != "to-shape" || g.Ticket.CreatedBy.Handle != "coord-1" {
			t.Fatalf("after the approval %s is %s, filed by %s; want to-shape, filed by coord-1", ik, g.Ticket.State, g.Ticket.CreatedBy.Handle)
		}
		r, ok := list("coord-1")[ik]
		if !ok || r.CreatedBy == nil || r.CreatedBy.Handle != "coord-1" || r.CreatedBy.Kind != g.Ticket.CreatedBy.Kind {
			t.Errorf("created_by=coord-1 lists %s %v with created_by %+v; want it, by coord-1/%s", ik, ok, r.CreatedBy, g.Ticket.CreatedBy.Kind)
		}
		if _, ok := list("me")[ik]; ok {
			t.Errorf("created_by=me as %s, the approver, lists %s, which coord-1 filed", w.lead.Handle, ik)
		}
	})
}
