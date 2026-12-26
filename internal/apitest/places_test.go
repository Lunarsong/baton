package apitest

import (
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestPlacesForCommandLines (BAT-285): a command line that does not say it
// takes marked places is given bare ones by event.list and needs.get, so the
// places in its files are ones an older server takes too; one that says so,
// a page and an agent's own program are given them marked. A bare place reads
// on from where it stands. Guard places_bare.
func TestPlacesForCommandLines(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := New(t, eng)
		impl := w.Agent("impl-1", "box-a", "implementer")
		w.Lead().Call("ticket.create", P{"ws": PA}, map[string]any{"idempotency_key": "PA:one", "title": "Cart"}).WantStatus(t, http.StatusCreated)
		places := func(c *Client) (after, since string) {
			t.Helper()
			var list api.EventListOut
			c.Call("event.list", P{"after": "PA:0"}, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
			var needs api.NeedsGetOut
			c.Call("needs.get", P{"since": "PA:0"}, nil).WantStatus(t, http.StatusOK).JSON(t, &needs)
			return list.NextAfter, needs.NextSince
		}
		for _, c := range []struct {
			who    string
			c      *Client
			marked bool
		}{
			{"this command line", impl, true},
			{"a released command line", impl.Program("cli/0.2.0-dev"), false},
			{"an agent's own program", impl.Program(""), true},
			{"a program with a name of its own", impl.Program("planner/1.0"), true},
			{"a page", w.Lead(), true},
		} {
			after, since := places(c.c)
			for what, got := range map[string]string{"event.list's next_after": after, "needs.get's next_since": since} {
				pa := false
				// A person's names every workspace; one with no event yet stands at 0, with no mark.
				for _, part := range strings.Split(got, ",") {
					key, p, ok := api.ParsePlace(part)
					pa = pa || key == PA && p.Seq > 0
					if !ok || (p.Mark != "") != (c.marked && p.Seq > 0) {
						t.Errorf("%s, %s: %q; want each place marked %v", c.who, what, got, c.marked)
					}
				}
				if !pa {
					t.Errorf("%s, %s: %q; want PA's place in it", c.who, what, got)
				}
			}
			if !c.marked {
				var next api.EventListOut
				c.c.Call("event.list", P{"after": after, "wait": "0"}, nil).WantStatus(t, http.StatusOK).JSON(t, &next)
				if len(next.Events) != 0 || next.Restarted != nil || next.NextAfter != after {
					t.Errorf("%s reads on from %s: %+v; want nothing new and the same place", c.who, after, next)
				}
			}
		}
	})
}
