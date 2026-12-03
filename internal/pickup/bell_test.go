package pickup_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// bell is c's pick-up rows in its bell, by text.
func (x *world) bell(c *apitest.Client) []string {
	x.t.Helper()
	var out api.NotificationListOut
	c.Call("notification.list", nil, nil).WantStatus(x.t, http.StatusOK).JSON(x.t, &out)
	var rows []string
	for _, r := range out.Notifications {
		if strings.HasPrefix(r.Kind, "pickup_") {
			rows = append(rows, r.Kind+": "+r.Text)
		}
	}
	return rows
}

// TestBellWordsPerKind: the person's bell row says what was not picked
// up, by kind: a question passed or told, an assigned ticket reassigned
// to the person or told, and a decision told, named by its key.
func TestBellWordsPerKind(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		for _, on := range []bool{true, false} {
			x := newWorld(t, engine)
			if on {
				x.w.SetPickup(t, apitest.PA, body{"question_s": 600, "assigned_s": 600})
			}
			x.ask(x.ana, "impl-1")
			x.ready("impl-1")
			x.raise(nil)
			if on {
				x.sweepAfter(10 * time.Minute)
			} else {
				x.sweepAfter(30 * time.Minute)
				x.sweepAfter(90 * time.Minute)
			}
			want := []string{
				"pickup_told: impl-1 has not picked up the question on PA-1 in 30 minutes; it still waits on impl-1",
				"pickup_told: impl-1 has not picked up PA-1, assigned to it, in 120 minutes; it is still assigned to impl-1",
				"pickup_told: impl-1 has not picked up the decision PA-D1 in 30 minutes; it still waits on impl-1",
			}
			if on {
				want = []string{
					"pickup_passed: impl-1 has not picked up the question on PA-1 in 10 minutes: it is in your Answer list too, and the first answer settles it",
					"pickup_passed: impl-1 has not picked up PA-1, assigned to it, in 10 minutes: it is reassigned to you",
					"pickup_told: impl-1 has not picked up the decision PA-D1 in 10 minutes; it still waits on impl-1",
				}
			}
			got := x.bell(x.w.Lead())
			for _, w := range want {
				if !strings.Contains(strings.Join(got, "\n"), w) {
					t.Fatalf("on=%v: the lead's bell has\n%s\nwant a row %q", on, strings.Join(got, "\n"), w)
				}
			}
			if len(got) != 3 {
				t.Fatalf("on=%v: the lead's bell has %d pick-up rows, want 3:\n%s", on, len(got), strings.Join(got, "\n"))
			}
		}
	})
}
