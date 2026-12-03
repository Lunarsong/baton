package needs_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	needspkg "baton/internal/needs"
	"baton/internal/store"
	"baton/internal/testenv"
)

func notifications(t *testing.T, c *apitest.Client) api.NotificationListOut {
	t.Helper()
	var out api.NotificationListOut
	c.Call("notification.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
	return out
}

// kinds lists a notification list's rows as kind and ticket, newest first.
func kinds(out api.NotificationListOut) []string {
	var got []string
	for _, r := range out.Notifications {
		got = append(got, r.Kind+" "+r.Ticket)
	}
	return got
}

// TestNotificationSeqAndActor (R226 items 5 and 6, B2-G12 and G18): an
// event row carries its event's seq and its actor; a due request carries no
// seq; as_of is, per workspace, the newest seq of the rows the list showed,
// never the head, so marking to it reads what was shown and nothing after.
func TestNotificationSeqAndActor(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		k1, k2 := w.ticket(apitest.PA, "Seq one"), w.ticket(apitest.PA, "Seq two")
		var held api.ClaimOut
		w.pat.Call("claim.take", apitest.P{"key": k1}, body{}).WantSuccess(t).JSON(t, &held)
		w.lead.Call("claim.takeover", apitest.P{"key": k1}, body{"expected_claim_id": held.Claim, "expected_claim_version": 1,
			"force": true, "reason": "Needed for the release."}).WantSuccess(t)
		w.raise(w.lead, apitest.PA, "pat", body{"default": body{"option": "A",
			"deadline": w.Clock.NowMs() + (5 * time.Hour).Milliseconds(), "on_deadline": "escalate"}})
		w.ticket(apitest.PA, "After the rows") // the head moves past them
		var raw struct {
			Notifications []map[string]any `json:"notifications"`
			AsOf          map[string]int64 `json:"as_of"`
		}
		w.pat.Call("notification.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &raw)
		var heads api.NeedsGetOut
		w.pat.Call("needs.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &heads)
		var taken map[string]any
		for _, r := range raw.Notifications {
			switch r["kind"] {
			case "claim_taken_over":
				taken = r
			case "item_due":
				if _, ok := r["seq"]; ok {
					t.Errorf("a due request carries a seq: %v", r)
				}
			}
		}
		if taken == nil || taken["actor"] != "lead" || taken["seq"] == nil || taken["seq"].(float64) <= 0 {
			t.Fatalf("the takeover's row %v; want its seq and actor lead (rows %v)", taken, raw.Notifications)
		}
		asOf := raw.AsOf[apitest.PA]
		if asOf < int64(taken["seq"].(float64)) || asOf >= heads.Heads[apitest.PA] {
			t.Fatalf("as_of %v; want the newest seq shown, from %v, below the head %d", raw.AsOf, taken["seq"], heads.Heads[apitest.PA])
		}
		w.pat.Call("claim.take", apitest.P{"key": k2}, body{}).WantSuccess(t).JSON(t, &held)
		w.lead.Call("claim.takeover", apitest.P{"key": k2}, body{"expected_claim_id": held.Claim, "expected_claim_version": 1,
			"force": true, "reason": "Needed too."}).WantSuccess(t)
		w.pat.Call("read_marker.set", nil, body{"scope": "notify", "workspace": apitest.PA, "seq": asOf}).WantStatus(t, http.StatusOK)
		out := notifications(t, w.pat)
		if out.New != 1 || len(out.Notifications) == 0 || out.Notifications[0].Ticket != k2 || !out.Notifications[0].New {
			t.Fatalf("after Mark all read to as_of: %+v; want only %s's takeover new", out, k2)
		}
	})
}

// TestNotificationNewPastTheCut (R194): the bell's count of new rows
// counts every new row, those past the list's 50 too.
func TestNotificationNewPastTheCut(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		for i := 0; i <= needspkg.NotifyRows; i++ {
			w.raise(w.lead, apitest.PA, "pat", body{"default": body{"option": "A",
				"deadline": w.Clock.NowMs() + (5 * time.Hour).Milliseconds(), "on_deadline": "escalate"}})
		}
		out := notifications(t, w.pat)
		if len(out.Notifications) != needspkg.NotifyRows || out.New != needspkg.NotifyRows+1 {
			t.Fatalf("pat's bell: %d rows, %d new; want %d rows, %d new", len(out.Notifications), out.New, needspkg.NotifyRows, needspkg.NotifyRows+1)
		}
	})
}

// TestNotificationForced (R233): a takeover's row carries forced when the
// holder still renewed, and none when its renewals had stopped, so the
// bell never reads the server's words for it. Guard notify_forced.
func TestNotificationForced(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		k1, k2 := w.ticket(apitest.PA, "Taken while renewing"), w.ticket(apitest.PA, "Taken once stopped")
		var renewing, stopped api.ClaimOut
		w.pat.Call("claim.take", apitest.P{"key": k1}, body{}).WantSuccess(t).JSON(t, &renewing)
		w.lead.Call("claim.takeover", apitest.P{"key": k1}, body{"expected_claim_id": renewing.Claim, "expected_claim_version": renewing.Version,
			"force": true, "reason": "Needed for the release."}).WantSuccess(t)
		w.pat.Call("claim.take", apitest.P{"key": k2}, body{}).WantSuccess(t).JSON(t, &stopped)
		// Three quarters of its lease, unrenewed: past the two thirds at
		// which its renewals count as stopped.
		w.Clock.Advance(time.Duration(stopped.ExpiresAt-w.Clock.NowMs()) * time.Millisecond * 3 / 4)
		w.lead.Call("claim.takeover", apitest.P{"key": k2}, body{"expected_claim_id": stopped.Claim, "expected_claim_version": stopped.Version,
			"reason": "pat stopped renewing."}).WantSuccess(t)
		var raw struct {
			Notifications []map[string]any `json:"notifications"`
		}
		w.pat.Call("notification.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &raw)
		forced := map[string]any{}
		for _, r := range raw.Notifications {
			if r["kind"] == "claim_taken_over" {
				forced[r["ticket"].(string)] = r["forced"]
			}
		}
		if len(forced) != 2 || forced[k1] != true || forced[k2] != nil {
			t.Fatalf("the takeovers' forced: %v; want %s true and %s absent (rows %v)", forced, k1, k2, raw.Notifications)
		}
	})
}

// TestNotifications: the bell holds the person's own immediate set (C5;
// R194): their claims taken over or broken by someone else, a request to
// them escalated, and the requests they owe that are due within a day; an
// agent's claim broken, a break the person made and a request they raised
// are not theirs. New is read against the workspace's notify marker.
func TestNotifications(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		k1, k2, k3 := w.ticket(apitest.PA, "Notified one"), w.ticket(apitest.PA, "Notified two"), w.ticket(apitest.PA, "Notified three")
		var held api.ClaimOut
		w.pat.Call("claim.take", apitest.P{"key": k1}, body{}).WantSuccess(t).JSON(t, &held)
		w.lead.Call("claim.takeover", apitest.P{"key": k1}, body{"expected_claim_id": held.Claim, "expected_claim_version": 1,
			"force": true, "reason": "Needed for the release."}).WantSuccess(t)
		w.pat.Call("claim.take", apitest.P{"key": k2}, body{}).WantSuccess(t).JSON(t, &held)
		w.lead.Call("claim.break", apitest.P{"key": k2}, body{"expected_claim_id": held.Claim, "expected_claim_version": 1,
			"reason": "Stopped for now."}).WantSuccess(t)
		// impl-1's claim broken goes to Check, never to a bell.
		w.impl.Call("claim.take", apitest.P{"key": k3}, body{}).WantSuccess(t).JSON(t, &held)
		w.lead.Call("claim.break", apitest.P{"key": k3}, body{"expected_claim_id": held.Claim, "expected_claim_version": 1,
			"reason": "Stopped for now."}).WantSuccess(t)
		// A request to pat due in five hours, and one with no deadline.
		due := w.raise(w.lead, apitest.PA, "pat", body{"default": body{"option": "A",
			"deadline": w.Clock.NowMs() + (5 * time.Hour).Milliseconds(), "on_deadline": "escalate"}})
		w.raise(w.lead, apitest.PA, "pat", nil)

		out := notifications(t, w.pat)
		want := []string{"item_due ", "claim_broken " + k2, "claim_taken_over " + k1}
		if got := kinds(out); len(got) != len(want) || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] || out.New != 3 {
			t.Fatalf("pat's notifications: %v, %d new; want %v, 3 new (rows %+v)", got, out.New, want, out.Notifications)
		}
		if r := out.Notifications[0]; r.ID != due || !r.New {
			t.Errorf("the due request's row: %+v", r)
		}
		// pat's claim still renewed, so a person's takeover is forced (R226).
		if r := out.Notifications[2]; r.Text != "Your claim on "+k1+" was taken over by force by "+apitest.LeadHandle+": Needed for the release." {
			t.Errorf("the takeover's text: %q", r.Text)
		}
		if got := notifications(t, w.lead); len(got.Notifications) != 0 || got.New != 0 {
			t.Fatalf("lead's notifications: %+v; want none (its own breaks and requests)", got)
		}

		// Marked read to the workspace's head, nothing is new.
		var head int64
		if err := w.Store().R.QueryRowContext(context.Background(), "SELECT event_seq FROM workspace WHERE key = ?", apitest.PA).Scan(&head); err != nil {
			t.Fatal(err)
		}
		w.pat.Call("read_marker.set", nil, body{"scope": "notify", "workspace": apitest.PA, "seq": head}).WantStatus(t, http.StatusOK)
		if out = notifications(t, w.pat); out.New != 0 || len(out.Notifications) != 3 {
			t.Fatalf("after Mark all read: %d new of %d", out.New, len(out.Notifications))
		}

		// The deadline passes: the request escalates to pat, new, and is
		// overdue; its raiser hears of it in the feed, not the bell.
		w.Clock.Advance(5*time.Hour + time.Second)
		w.RunJob(t, "decision.deadline")
		out = notifications(t, w.pat)
		if len(out.Notifications) != 4 || out.New != 1 || out.Notifications[0].Kind != "escalated" || !out.Notifications[0].New {
			t.Fatalf("after the escalation: %v, %d new", kinds(out), out.New)
		}
		if got := notifications(t, w.lead); len(got.Notifications) != 0 {
			t.Fatalf("lead's notifications after the escalation: %v", kinds(got))
		}
	})
}

// TestEscalationNotifiesEachAddressee (R406): a request asked of lead and
// the reviewers escalates, and its notice reaches lead and rae, who holds
// the role, not only the first it asks.
func TestEscalationNotifiesEachAddressee(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		rae := w.HumanWithRoles("rae", apitest.Member, []string{"reviewer"}, apitest.PA)
		var out api.DecisionRaiseOut
		w.impl.Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("raise"), "kind": "technical",
			"addressees": []string{apitest.LeadHandle, "role:reviewer"}, "question": "With a discount code and a gift card, which applies first?",
			"options": []any{body{"key": "A", "label": "Discount first", "explanation": "Code, then gift card.", "trade_off": "Matches the terms"},
				body{"key": "B", "label": "Gift card first", "explanation": "Gift card, then code.", "trade_off": "Simpler"}},
			"recommendation": body{"option": "A", "reason": "Matches the terms; smallest change."},
			"fields":         body{"default": body{"option": "A", "deadline": w.Clock.NowMs() + (5 * time.Hour).Milliseconds(), "on_deadline": "escalate"}}}).
			WantStatus(t, http.StatusCreated).JSON(t, &out)
		w.Clock.Advance(5*time.Hour + time.Second)
		w.RunJob(t, "decision.deadline")
		want := out.Decision.Key + " escalated to you: its deadline passed"
		for _, c := range []struct {
			who string
			c   *apitest.Client
		}{{"lead", w.lead}, {"rae", rae}} {
			got := notifications(t, c.c)
			found := false
			for _, r := range got.Notifications {
				found = found || r.Kind == "escalated" && r.Text == want
			}
			if !found {
				t.Errorf("%s's notifications after the escalation: %v; want %q", c.who, kinds(got), want)
			}
		}
	})
}

// TestSignInFailuresNotify: five failed sign-ins to a person's account within
// an hour, from an address new to it, are one sign_in_failed row on their
// bell (R207, B3-G7; 3.md): four are none, and failures from an address the
// account signed in from count for none. The notify marker with no
// workspace, moved to the row, makes it old.
func TestSignInFailuresNotify(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.NewReal(t, engine)
		lead := w.Lead()
		fail := func(addr string, n int) {
			t.Helper()
			for i := 0; i < n; i++ {
				w.Anonymous().From(addr).Call("auth.login", nil, map[string]any{"handle": "lead", "password": "not the password"}).
					WantProblem(t, http.StatusUnauthorized, "unauthenticated")
			}
		}
		signins := func() (rows []api.Notification, fresh int) {
			t.Helper()
			w.RunJob(t, "secevent.flush")
			out := notifications(t, lead)
			for _, r := range out.Notifications {
				if r.Kind == "sign_in_failed" {
					rows = append(rows, r)
				}
			}
			return rows, out.New
		}
		w.Anonymous().From("198.51.100.30").Call("auth.login", nil, map[string]any{"handle": "lead", "password": lead.Password}).
			WantStatus(t, http.StatusOK)
		first := w.Clock.NowMs()
		fail("198.51.100.7", 4)
		if got, _ := signins(); len(got) != 0 {
			t.Fatalf("four failed sign-ins from a new address: %+v, want no sign_in_failed row", got)
		}
		w.Clock.Advance(40 * time.Minute)
		last := w.Clock.NowMs()
		fail("198.51.100.7", 1)
		clock := func(ms int64) string { return time.UnixMilli(ms).UTC().Format("15:04") }
		want := fmt.Sprintf("5 failed sign-ins to your account, from an address new to you, %s to %s", clock(first-first%60000), clock(last))
		got, fresh := signins()
		if len(got) != 1 || got[0].Text != want || got[0].At != last || !got[0].New || fresh != 1 {
			t.Fatalf("five failed sign-ins within an hour from a new address: %+v (%d new), want one new row %q at %d", got, fresh, want, last)
		}
		lead.Call("read_marker.set", nil, map[string]any{"scope": "notify", "at": got[0].At, "id": got[0].ID}).WantSuccess(t)
		fail("198.51.100.30", 5)
		if again, fresh := signins(); len(again) != 1 || again[0].ID != got[0].ID || again[0].New || fresh != 0 {
			t.Fatalf("after the marker, and five failures from an address lead signed in from: %+v (%d new), want the one row, read", again, fresh)
		}
		// R293: a notify marker naming an entry is refused before the no-workspace branch, as with a workspace.
		for _, b := range []map[string]any{{"at": got[0].At, "id": got[0].ID}, {"workspace": apitest.PA, "seq": 0}} {
			b["scope"], b["entry"] = "notify", "e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"
			if p := lead.Call("read_marker.set", nil, b).WantProblem(t, http.StatusBadRequest, "validation_failed"); p.Field != "entry" {
				t.Errorf("read_marker.set %v is refused on %q; want entry", b, p.Field)
			}
		}
	})
}

// TestLapseEndedSession: the agent_not_listening row is a live session's;
// once its session ends, its responsible person's notices drop it, while a
// live session's lapse stays.
func TestLapseEndedSession(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.NewReal(t, engine)
		a := w.Agent("impl-1", "box-a", "implementer")
		b := w.Agent("impl-2", "box-b", "implementer")
		for _, c := range []*apitest.Client{a, b} {
			c.Call("event.read", apitest.P{"ws": apitest.PA, "after": "0", "wait": "30"}, nil).WantStatus(t, http.StatusOK)
		}
		lapsed := func() []string {
			t.Helper()
			var got []string
			for _, n := range notifications(t, w.Lead()).Notifications {
				if n.Kind == "agent_not_listening" {
					got = append(got, n.Actor)
				}
			}
			return got
		}
		w.Clock.Idle(20 * time.Minute)
		w.RunJob(t, "identity.session_sweep")
		if got := lapsed(); len(got) != 2 {
			t.Fatalf("after 20 minutes not listening, the lead's lapse rows name %v; want impl-1 and impl-2", got)
		}
		a.Call("session.end", apitest.P{"id": a.SessionID}, map[string]any{}).WantStatus(t, http.StatusOK)
		if got := lapsed(); len(got) != 1 || got[0] != "impl-2" {
			t.Fatalf("after impl-1's session ended, the lead's lapse rows name %v; want impl-2 alone", got)
		}
	})
}
