package pickup_test

import (
	"net/http"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestRemovedMemberSeesNoPickups: a person or an agent removed from a
// workspace no longer sees its pick-up items, in inbox.list or the bell.
func TestRemovedMemberSeesNoPickups(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		x.runBy("box-a", "ana", 0)
		x.w.SetPickup(t, apitest.PA, body{"question_s": 600})
		passed := x.ask(x.w.Lead(), "impl-1")
		x.sweepAfter(10 * time.Minute)
		later := x.ask(x.w.Lead(), "impl-1")
		if x.inbox(x.ana)[passed].State != api.PickupPassed || len(x.bell(x.ana)) != 1 || x.inbox(x.impl)[later].Object == "" {
			t.Fatalf("before the removal: ana's inbox %v, bell %v; impl-1's inbox %v", x.inbox(x.ana), x.bell(x.ana), x.inbox(x.impl))
		}
		var ml api.MemberListOut
		x.w.Lead().Call("member.list", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &ml)
		for _, m := range ml.Members {
			if m.Handle == "ana" || m.Handle == "impl-1" {
				x.w.Lead().Call("member.remove", apitest.P{"ws": apitest.PA, "handle": m.Handle}, body{"expected_version": m.Version}).
					WantStatus(t, http.StatusOK)
			}
		}
		if got := x.inbox(x.ana); len(got) != 0 {
			t.Fatalf("removed, ana's inbox has %v", got)
		}
		if got := x.bell(x.ana); len(got) != 0 {
			t.Fatalf("removed, ana's bell has %v", got)
		}
		if got := x.inbox(x.impl); len(got) != 0 {
			t.Fatalf("removed, impl-1's inbox has %v", got)
		}
	})
}
