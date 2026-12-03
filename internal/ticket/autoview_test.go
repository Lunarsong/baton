package ticket_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestAutoAssignedViews: a ticket filed with assign auto names its
// auto_assigned on ticket.get's view=current as on its default view; the
// ticket page reads view=current, where its line comes from. Keep: red
// before view=current read auto_assigned.
func TestAutoAssignedViews(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		var out api.TicketCreateOut
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "autoview", "assign": "auto",
			"title": "Password reset mail never arrives", "summary": map[string]any{"goal": "Mail arrives."}}).
			WantStatus(t, http.StatusCreated).JSON(t, &out)
		if out.Assigned == nil || out.Assigned.Reason != api.AssignNoHistory {
			t.Fatalf("assigned %+v; want no_history", out.Assigned)
		}
		want, _ := json.Marshal(out.Assigned)
		for _, q := range []url.Values{nil, {"view": {"current"}}} {
			var got api.TicketGetOut
			lead.CallQuery("ticket.get", apitest.P{"key": out.Ticket.Key}, q, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			if b, _ := json.Marshal(got.Ticket.AutoAssigned); string(b) != string(want) {
				t.Errorf("ticket.get %v: auto_assigned %s; want %s", q, b, want)
			}
		}
	})
}
