package proposal_test

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestItemUpdateProposal (BAT-65): an agent that does not own an item gets
// not_item_owner with proposal.create of item.update as its fix; it
// proposes the change, the proposal says what it does, and a person
// approves it by sending item.update with the proposal: a member who may
// change the item, not only an admin. A proposal of an
// item the workspace does not hold is 422 invalid_reference; one whose item
// has changed since is stale.
func TestItemUpdateProposal(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		var tk api.TicketCreateOut
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("t"), "title": "Totals wrong"}).
			WantStatus(t, http.StatusCreated).JSON(t, &tk)
		var it api.ItemAddOut
		w.lead.Call("item.add", apitest.P{"key": tk.Ticket.Key}, body{"idempotency_key": w.key("i"), "text": "Reproduce the bug", "owner": "impl-1"}).
			WantStatus(t, http.StatusCreated).JSON(t, &it)
		params := map[string]string{"key": tk.Ticket.Key, "id": it.Item.ID}
		change := body{"expected_version": 1, "fields": body{"text": "Reproduce the bug on a clean install", "owner": "coord-1"}}

		r := w.coord.Call("item.update", apitest.P(params), body{"idempotency_key": w.key("u"), "expected_version": 1, "fields": body{"text": "Mine now"}})
		r.WantProblem(t, http.StatusForbidden, problem.CodeNotItemOwner)
		if !strings.Contains(string(r.Body), "proposal.create of item.update") || !strings.Contains(string(r.Body), "or a person may") {
			t.Errorf("not_item_owner for an agent names no proposal, or not who may: %s", r.Body)
		}
		pat := w.Human("pat", apitest.Member, apitest.PA)

		key := w.proposed(w.coord, apitest.PA, "item.update", params, change)
		v := w.get(w.lead, key)
		// The item by its words, not its id: the Approve row is read on a phone.
		if want := tk.Ticket.Key + `'s item "Reproduce the bug", reword it to`; !strings.Contains(v.What, want) || strings.Contains(v.What, it.Item.ID) || v.Stale {
			t.Errorf("proposal %s: what %q (want %q, no id), stale %v", key, v.What, want, v.Stale)
		}
		// The item's own agent may send item.update, but not approve a
		// proposal with it: only a person's web session approves.
		// Its who_can names the members who may approve, not only admins.
		ho := w.impl.Call("item.update", w.params(key), w.approval(key)).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		if ho.WhoCan == nil || !slices.Contains(ho.WhoCan.Actors, "pat") || !strings.Contains(ho.Detail, "a person sends") {
			t.Errorf("human_only names no member who may approve, or not a person: %s, %+v", ho.Detail, ho.WhoCan)
		}
		// A member who may change the item finds it under Approve's quiet
		// line, since coord-1's responsible person lead owes it (R406), and
		// approves it; an admin is not needed.
		if r := pat.CallQuery("needs.get", nil, url.Values{"section": {"approve"}, "others": {"true"}}, nil).WantStatus(t, http.StatusOK); !strings.Contains(string(r.Body), key) {
			t.Errorf("pat's needs.get has no %s: %s", key, r.Body)
		}
		var out api.ItemUpdateOut
		pat.Call("item.update", w.params(key), w.approval(key)).WantStatus(t, http.StatusOK).JSON(t, &out)
		var got api.ItemGetOut
		w.lead.Call("item.get", apitest.P(params), nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if got.Item.Text != "Reproduce the bug on a clean install" || got.Item.Owner != "coord-1" || got.Item.Version != 2 {
			t.Errorf("item after approval: %+v", got.Item)
		}
		if s := w.get(w.lead, key).State; s != "approved" {
			t.Errorf("proposal %s state %s", key, s)
		}

		// The item has moved past version 1: a proposal against it is stale.
		late := w.proposed(w.coord, apitest.PA, "item.update", params, change)
		if !w.get(w.lead, late).Stale {
			t.Errorf("proposal %s against version 1 of a version 2 item is not stale", late)
		}
		// An item the workspace does not hold.
		w.propose(w.coord, apitest.PA, "item.update", map[string]string{"key": tk.Ticket.Key, "id": "i_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"}, change).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		w.Check(t)
	})
}
