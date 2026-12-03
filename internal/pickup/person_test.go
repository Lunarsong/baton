package pickup_test

import (
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestPersonSkipsStaleConnections: the agent's person comes only from a
// connection that is confirmed, enrolled, not expired and that covers
// the workspace: a newer connection run by ana that is any of those not
// leaves the lead the person.
func TestPersonSkipsStaleConnections(t *testing.T) {
	for _, c := range []struct{ name, set string }{
		{"unconfirmed", "responsible_confirmed_at = NULL"},
		{"not enrolled", "enrolled_at = NULL"},
		{"expired", "expires_at = 1"},
		{"another workspace", "workspaces = '[]'"},
	} {
		t.Run(c.name, func(t *testing.T) {
			testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
				x := newWorld(t, engine)
				x.w.Agent("impl-1", "box-b", "implementer")
				x.runBy("box-b", "ana", 1)
				x.exec("UPDATE connection SET " + c.set + " WHERE host_label = 'box-b'")
				id := x.ask(x.w.Lead(), "impl-1")
				x.sweepAfter(31 * time.Minute)
				if it := x.inbox(x.w.Lead())[id]; it.State != api.PickupTold || it.Person != apitest.LeadHandle {
					t.Fatalf("the lead's item is %+v; want told to the lead", it)
				}
				if it := x.inbox(x.ana)[id]; it.Object != "" {
					t.Fatalf("ana, whose connection is %s, has %+v", c.name, it)
				}
			})
		})
	}
}
