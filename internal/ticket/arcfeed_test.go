package ticket_test

import (
	"net/http"
	"strconv"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestArcApprovalAddressedToApprovers (the coordinator's ruling on the
// feed; guard audience_arcs_approvers): addressed_to=me reads an arc's
// approval wait for its approvers, a person at edit and an agent at edit
// and approve, and not for a person at propose or an agent at edit.
func TestArcApprovalAddressedToApprovers(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc := w.arcIn("shaping", "Checkout redesign")
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		w.setArcs("dev-1", "edit")
		ops := w.Human("ops-1", apitest.Member, apitest.PA)
		w.setArcs("ops-1", "propose")
		approver := w.Agent("coord-2", "box-l", "coordinator", apitest.WithScopes("read", "write", "arcs_approve"))
		editor := w.Agent("coord-1", "box-k", "coordinator", apitest.WithScopes("read", "write", "arcs"))
		var head api.EventReadOut
		w.lead.CallQuery("event.read", apitest.P{"ws": apitest.PA}, map[string][]string{"after": {"0"}, "limit": {"1"}}, nil).
			WantStatus(t, http.StatusOK).JSON(t, &head)
		w.move(w.lead, arc, "plan-review", nil)
		for _, c := range []struct {
			who  *apitest.Client
			want bool
		}{{dev, true}, {approver, true}, {ops, false}, {editor, false}} {
			var page api.EventReadOut
			c.who.CallQuery("event.read", apitest.P{"ws": apitest.PA}, map[string][]string{"after": {strconv.FormatInt(head.HeadSeq, 10)}, "addressed_to": {"me"},
				"limit": {"500"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &page)
			got := false
			for _, e := range page.Events {
				if e.Type == "wait.added" {
					got = true
				}
			}
			if got != c.want {
				t.Errorf("%s's addressed_to=me reads the arc's approval wait: %v, want %v", c.who.Handle, got, c.want)
			}
		}
	})
}
