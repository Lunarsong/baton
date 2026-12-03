package proposal_test

import (
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestApprovalPathParams: an approval sent to another target than the
// proposal's path names is 422 proposal_mismatch naming each parameter
// that differs, for every proposable operation: item.update sent to
// another item's id, and connection.update sent to another agent's
// connection. Nothing changes, and the proposal stays pending.
func TestApprovalPathParams(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		refused := func(t *testing.T, params apitest.P, key, field string, names ...string) {
			t.Helper()
			p := w.lead.Call(w.get(w.lead, key).Operation, params, w.approval(key)).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeProposalMismatch)
			if p.Field != field {
				t.Errorf("field %q, want %q: %s", p.Field, field, p.Detail)
			}
			for _, n := range names {
				if !strings.Contains(p.Detail, n+" "+params[n]) {
					t.Errorf("the detail names no %s %s: %s", n, params[n], p.Detail)
				}
			}
			if s := w.get(w.lead, key).State; s != "pending" {
				t.Errorf("%s is %s after a refused approval", key, s)
			}
		}

		t.Run("item.update", func(t *testing.T) {
			var tk api.TicketCreateOut
			w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("t"), "title": "Totals wrong"}).
				WantStatus(t, http.StatusCreated).JSON(t, &tk)
			ids := make([]string, 2)
			for i, text := range []string{"Reproduce the bug", "Write the fix"} {
				var it api.ItemAddOut
				w.lead.Call("item.add", apitest.P{"key": tk.Ticket.Key}, body{"idempotency_key": w.key("i"), "text": text, "owner": "impl-1"}).
					WantStatus(t, http.StatusCreated).JSON(t, &it)
				ids[i] = it.Item.ID
			}
			key := w.proposed(w.coord, apitest.PA, "item.update", map[string]string{"key": tk.Ticket.Key, "id": ids[0]},
				body{"expected_version": 1, "fields": body{"text": "Reproduce the bug on a clean install"}})
			refused(t, apitest.P{"key": tk.Ticket.Key, "id": ids[1]}, key, "params.id", "id")
			var got api.ItemGetOut
			w.lead.Call("item.get", apitest.P{"key": tk.Ticket.Key, "id": ids[1]}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			if got.Item.Text != "Write the fix" || got.Item.Version != 1 {
				t.Errorf("the other item changed: %+v", got.Item)
			}
		})

		t.Run("connection.update", func(t *testing.T) {
			conn := func(handle string) api.ConnectionGetOut {
				id := w.text("SELECT m.id FROM connection m JOIN actor p ON p.id = m.agent_id WHERE p.handle = ?", handle)
				var mg api.ConnectionGetOut
				w.lead.Call("connection.get", apitest.P{"id": id}, nil).WantStatus(t, http.StatusOK).JSON(t, &mg)
				return mg
			}
			impl, coord := conn("impl-1"), conn("coord-1")
			key := w.proposed(w.coord, apitest.PA, "connection.update", map[string]string{"handle": "impl-1", "id": impl.Connection.ID},
				body{"expected_version": impl.Connection.Version, "scopes": []string{"read", "write", "decide"}})
			refused(t, apitest.P{"handle": "coord-1", "id": coord.Connection.ID}, key, "params.handle", "handle", "id")
			if got := conn("coord-1"); got.Connection.Version != coord.Connection.Version {
				t.Errorf("coord-1's connection changed: version %d to %d", coord.Connection.Version, got.Connection.Version)
			}
		})
		w.Check(t)
	})
}
