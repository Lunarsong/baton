package ticket_test

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/identity"
	"baton/internal/notice"
	"baton/internal/seen"
	"baton/internal/store"
	"baton/internal/testenv"
)

// work claims key for agent c and moves it into in-progress with the claim
// (move_to), as an agent starting work does, so no not-moved notice for it
// stands before the arc notices these tests read (R258).
func (w *world) work(c *apitest.Client, key string) {
	w.t.Helper()
	w.move(w.lead, key, "ready", nil)
	c.Call("claim.take", apitest.P{"key": key}, body{"move_to": "in-progress", "expected_version": w.version(key)}).WantSuccess(w.t)
}

// TestPauseNotifiesHolders (arcs plan, section 4; guard pause_notice): an
// agent holding work under an arc a focus change pauses hears it once,
// "PA-30 paused: finish this step, then hand off."; a person holding work
// there hears it in the bell (R237); an agent holding work under the
// smaller arc the pause excepts, or under an arc left in Now, hears
// nothing; holders_told counts each holder once, not each claim; and a
// later change that leaves the arc paused tells no one again.
func TestPauseNotifiesHolders(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		notice.UseMarks(&notice.Marks{Since: seen.NoticeSince, Saw: seen.SawNotice})
		w := newWorld(t, engine)
		w.setConfig(apitest.PA, func(cfg map[string]any) { cfg["limits"] = map[string]any{"workspace": 8} })
		first, second := w.arcIn("building", "Checkout"), w.arcIn("building", "Search")
		smaller := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Checkout receipts", "parent": first})
		w.setState(smaller, "building")
		w.changeFocus(body{"now": []body{{"arc": first, "at_least": 1}, {"arc": second, "at_least": 1}}})
		holders := map[string]*apitest.Client{}
		for i, under := range []string{first, smaller, second} {
			handle := "impl-" + string(rune('1'+i))
			c := w.Agent(handle, "box-"+string(rune('k'+i)), "implementer", apitest.WithScopes("read", "write"))
			w.work(c, w.child(under, "Task under "+under))
			holders[handle] = c
		}
		heard := func(handle string) []string {
			t.Helper()
			got, err := notice.For(context.Background(), w.Store().R,
				identity.SessionRef{SessionID: holders[handle].SessionID, ActorID: w.ActorID(handle)}, 400)
			if err != nil {
				t.Fatal(err)
			}
			return got
		}
		// impl-1 holds three tickets under first; a person holds one there,
		// and another person one under the smaller arc.
		for _, title := range []string{"Second task", "Third task"} {
			w.work(holders["impl-1"], w.child(first, title))
		}
		dev, devOther := w.Human("dev-1", apitest.Member, apitest.PA), w.Human("dev-2", apitest.Member, apitest.PA)
		dev.Call("claim.take", apitest.P{"key": w.child(first, "A person's task under "+first)}, body{}).WantSuccess(t)
		devOther.Call("claim.take", apitest.P{"key": w.child(smaller, "A person's task under "+smaller)}, body{}).WantSuccess(t)
		bell := func(c *apitest.Client) []string {
			t.Helper()
			var out api.NotificationListOut
			c.Call("notification.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			var got []string
			for _, n := range out.Notifications {
				if n.Kind == "arc_paused" {
					got = append(got, n.Ticket+": "+n.Text)
				}
			}
			return got
		}
		for handle := range holders {
			if got := heard(handle); len(got) != 0 {
				t.Fatalf("%s before the pause: notices %q; want none", handle, got)
			}
		}

		pause := body{"now": []body{{"arc": second, "at_least": 1}}, "paused": []body{{"arc": first, "except": []string{smaller}}}}
		var v api.FocusValidateOut
		w.lead.Call("focus.validate", apitest.P{"ws": apitest.PA}, pause).WantStatus(t, http.StatusOK).JSON(t, &v)
		if v.Effects.HoldersTold != 2 {
			t.Errorf("pausing %s: holders_told %d; want 2, impl-1 once for its three claims and dev-1", first, v.Effects.HoldersTold)
		}
		w.changeFocus(pause)
		want := map[string][]string{"impl-1": {first + " paused: finish this step, then hand off."}, "impl-2": nil, "impl-3": nil}
		for handle, n := range want {
			if got := heard(handle); !slices.Equal(got, n) {
				t.Errorf("%s after the pause: notices %q; want %q", handle, got, n)
			}
		}
		if got := heard("impl-1"); len(got) != 0 {
			t.Errorf("impl-1 read again: notices %q; want none", got)
		}
		inBell := []string{first + ": " + first + " paused: finish this step, then hand off."}
		if got := bell(dev); !slices.Equal(got, inBell) {
			t.Errorf("dev-1's bell after the pause: %q; want %q", got, inBell)
		}
		if got := bell(devOther); len(got) != 0 {
			t.Errorf("dev-2's bell, holding work under the excepted %s: %q; want none", smaller, got)
		}

		w.changeFocus(body{"now": []body{{"arc": second, "at_least": 2}}, "paused": []body{{"arc": first, "except": []string{smaller}}}})
		if got := heard("impl-1"); len(got) != 0 {
			t.Errorf("impl-1 after a change that leaves its arc paused: notices %q; want none", got)
		}
		if got := bell(dev); !slices.Equal(got, inBell) {
			t.Errorf("dev-1's bell after a change that leaves its arc paused: %q; want the one row %q", got, inBell)
		}
	})
}

// TestSendBackNotifiesHolders (R245; guard sent_back_notice): an agent
// holding work under an arc whose approved plan is sent back to shaping
// hears it once, "PA-30 went back to shaping: finish this step, then hand
// off.", for its two claims; a person holding work there hears it in the
// bell, kind arc_sent_back; an agent under a smaller arc inside it, whose
// nearest arc is the smaller one, or under another arc in Now, hears
// nothing, nor does a person holding the arc itself; and sending back a
// plan never approved since tells no one again.
func TestSendBackNotifiesHolders(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		notice.UseMarks(&notice.Marks{Since: seen.NoticeSince, Saw: seen.SawNotice})
		w := newWorld(t, engine)
		w.setConfig(apitest.PA, func(cfg map[string]any) { cfg["limits"] = map[string]any{"workspace": 8} })
		arc, other := w.arcIn("plan-review", "Checkout"), w.arcIn("building", "Search")
		smaller := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Checkout receipts", "parent": arc})
		w.setState(smaller, "building")
		w.changeFocus(body{"now": []body{{"arc": arc, "at_least": 1}, {"arc": other, "at_least": 1}}})
		w.move(w.lead, arc, "building", nil)
		agents := map[string]*apitest.Client{}
		for i, under := range []string{arc, smaller, other} {
			handle := "impl-" + string(rune('1'+i))
			c := w.Agent(handle, "box-"+string(rune('k'+i)), "implementer", apitest.WithScopes("read", "write"))
			w.work(c, w.child(under, "Task under "+under))
			agents[handle] = c
		}
		w.work(agents["impl-1"], w.child(arc, "Second task"))
		dev, devArc := w.Human("dev-1", apitest.Member, apitest.PA), w.Human("dev-2", apitest.Member, apitest.PA)
		dev.Call("claim.take", apitest.P{"key": w.child(arc, "A person's task under "+arc)}, body{}).WantSuccess(t)
		devArc.Call("claim.take", apitest.P{"key": arc}, body{}).WantSuccess(t)
		heard := func(handle string) []string {
			t.Helper()
			got, err := notice.For(context.Background(), w.Store().R,
				identity.SessionRef{SessionID: agents[handle].SessionID, ActorID: w.ActorID(handle)}, 400)
			if err != nil {
				t.Fatal(err)
			}
			return got
		}
		bell := func(c *apitest.Client) []string {
			t.Helper()
			var out api.NotificationListOut
			c.Call("notification.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			var got []string
			for _, n := range out.Notifications {
				if n.Kind == "arc_sent_back" {
					got = append(got, n.Ticket+": "+n.Text)
				}
			}
			return got
		}
		for handle := range agents {
			if got := heard(handle); len(got) != 0 {
				t.Fatalf("%s before the send-back: notices %q; want none", handle, got)
			}
		}

		w.move(w.lead, arc, "shaping", body{"reason": "The plan leaves out refunds."})
		words := arc + " went back to shaping: finish this step, then hand off."
		want := map[string][]string{"impl-1": {words}, "impl-2": nil, "impl-3": nil}
		for handle, n := range want {
			if got := heard(handle); !slices.Equal(got, n) {
				t.Errorf("%s after the send-back: notices %q; want %q", handle, got, n)
			}
		}
		if got := heard("impl-1"); len(got) != 0 {
			t.Errorf("impl-1 read again: notices %q; want none", got)
		}
		inBell := []string{arc + ": " + words}
		if got := bell(dev); !slices.Equal(got, inBell) {
			t.Errorf("dev-1's bell after the send-back: %q; want %q", got, inBell)
		}
		if got := bell(devArc); len(got) != 0 {
			t.Errorf("dev-2's bell, holding %s itself: %q; want none", arc, got)
		}

		w.setState(arc, "plan-review")
		w.move(w.lead, arc, "shaping", body{"reason": "Still no refunds."})
		if got := heard("impl-1"); len(got) != 0 {
			t.Errorf("impl-1 after a plan never approved since is sent back: notices %q; want none", got)
		}
		if got := bell(dev); !slices.Equal(got, inBell) {
			t.Errorf("dev-1's bell after a plan never approved since is sent back: %q; want the one row %q", got, inBell)
		}
	})
}
