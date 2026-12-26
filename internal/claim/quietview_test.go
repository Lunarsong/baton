package claim_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestQuietView (BAT-239): the board's card and the ticket's claim block
// say the same of a quiet ticket: since when, who was on it, whether its
// claim ran out or ended with its session, when its hours end, and what
// happens then: the state it goes back to, or who is asked to look at it.
// Nobody is asked of a person's own ticket, of one that someone moved
// since, nor of one stopped for no change, whose stop is in Check already. A held ticket and one past its
// hours say none of it. Guards quiet_asks and claim_flag_quiet.
func TestQuietView(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		a := w.Agent("impl-1", "host-1", "implementer")
		says := func(what, key string, want *api.QuietTicket) {
			t.Helper()
			var s api.Snapshot
			lead.CallQuery("snapshot.get", apitest.P{"key": key}, nil, nil).WantStatus(t, http.StatusOK).JSON(t, &s)
			_, card := quietCard(t, w, key)
			for where, got := range map[string]*api.QuietTicket{"the card": card.Quiet, "the ticket": s.Claim.Quiet} {
				if (got == nil) != (want == nil) || got != nil && *got != *want {
					t.Errorf("%s: %s says %+v, want %+v", what, where, got, want)
				}
			}
			if (card.Quiet != nil) != slices.Contains(card.ClaimFlags, "quiet") {
				t.Errorf("%s: the card is flagged %v and says %+v", what, card.ClaimFlags, card.Quiet)
			}
		}
		tick := func(d time.Duration) { w.Clock.Advance(d); w.RunJob(t, "claim.reap") }
		const hours = 4 * 3600_000

		goes := working(t, w, a, 1)
		says("held", goes, nil)
		end := w.Clock.NowMs() + 15*60_000
		w.Clock.Advance(16 * time.Minute)
		says("run out, not reaped yet", goes, &api.QuietTicket{Since: end, Until: end + hours, BackTo: "ready", Actor: "impl-1"})
		w.RunJob(t, "claim.reap")
		says("run out", goes, &api.QuietTicket{Since: end, Until: end + hours, BackTo: "ready", Actor: "impl-1"})
		take(a, goes, nil).WantSuccess(t)
		says("taken again", goes, nil)

		// Someone moved it since: it is theirs, so it stays, and nobody is
		// asked to look at it.
		moved := working(t, w, a, 6)
		tick(16 * time.Minute)
		_, card := quietCard(t, w, moved)
		move(t, lead, moved, card.Version, "ready")
		move(t, lead, moved, card.Version+1, "in-progress")
		at := w.Clock.NowMs()
		if card.Quiet == nil || card.Quiet.BackTo != "ready" {
			t.Errorf("run out, before the move: %+v", card.Quiet)
		}
		says("moved since", moved, &api.QuietTicket{Since: at, Until: at + hours, Actor: "impl-1"})

		noWayBack(t, w)
		ended, own, stopped := working(t, w, a, 2), newTicket(t, w, 3), newTicket(t, w, 4)
		end = w.Clock.NowMs()
		a.Call("session.end", apitest.P{"id": a.SessionID}, body{"abandon": true}).WantSuccess(t)
		says("its session ended", ended, &api.QuietTicket{Since: end, Until: end + hours, Actor: "impl-1", SessionEnded: true, Asks: apitest.LeadHandle})

		a = w.Agent("impl-1", "host-1", "implementer")
		stays := working(t, w, a, 5)
		end = w.Clock.NowMs() + 15*60_000
		tick(16 * time.Minute)
		says("run out with no way back", stays, &api.QuietTicket{Since: end, Until: end + hours, Actor: "impl-1", Asks: apitest.LeadHandle})
		tick(4*time.Hour - 2*time.Minute)
		says("a minute before its hours end", stays, &api.QuietTicket{Since: end, Until: end + hours, Actor: "impl-1", Asks: apitest.LeadHandle})
		tick(time.Minute)
		says("its hours over", stays, nil)

		move(t, lead, own, 1, "ready")
		take(lead, own, body{"move_to": "in-progress", "expected_version": 2}).WantSuccess(t)
		end = w.Clock.NowMs() + 8*3600_000
		tick(8*time.Hour + time.Minute)
		says("a person's own claim run out", own, &api.QuietTicket{Since: end, Until: end + hours, Actor: apitest.LeadHandle})

		// Its agent reports progress each hour and changes nothing: its
		// renewals stop after 8 hours, and its person's Check says so.
		move(t, lead, stopped, 1, "ready")
		take(a, stopped, body{"move_to": "in-progress", "expected_version": 2, "ttl_s": 7200}).WantSuccess(t)
		for i := range 9 {
			w.Clock.Advance(time.Hour)
			renew(t, a, body{"tickets": []string{stopped}, "progress": body{"note": fmt.Sprintf("Hour %d.", i+1)}})
		}
		tick(2 * time.Hour)
		_, card = quietCard(t, w, stopped)
		if q := card.Quiet; q == nil || q.Asks != "" || q.BackTo != "" || q.Actor != "impl-1" {
			t.Errorf("stopped for no change: the card says %+v, want impl-1's, with nobody asked", q)
		}
		// Its person was asked when it was stopped, not when its hours end.
		for _, r := range readLost(t, w.Agent("impl-1", "host-1", "implementer"), head(t, w)).check {
			if strings.HasPrefix(r, stopped+" ") && !strings.Contains(r, "stays in in-progress, a person is asked to look at it: ") {
				t.Errorf("stopped for no change, its agent reads %q", r)
			}
		}
	})
}

// TestStrandedOld (BAT-239): a person is asked to look at a ticket whose
// claim ran out and that stayed, from the end of its hours for as long as
// Check reads back, though the reaper ticks only an hour later. One that
// lapsed days ago, recorded with no word of its quiet by a server that did
// not know the hours, makes no row; the board says stranded all the same,
// and its agent's words say only that it stays. So does a session's end.
// Guard stranded_old.
func TestStrandedOld(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		noWayBack(t, w)
		setQuietHours(t, w, 168)
		a := w.Agent("impl-1", "host-1", "implementer")
		old := working(t, w, a, 1)
		w.Clock.Advance(16 * time.Minute)
		w.RunJob(t, "claim.reap")
		w.Clock.Advance(100 * time.Hour)
		// Its claim's end as a server that did not know the hours recorded it.
		on := ""
		if engine == store.Postgres {
			on = " ON event"
		}
		if _, err := w.Store().W.ExecContext(context.Background(), "DROP TRIGGER event_no_update"+on); err != nil {
			t.Fatal(err)
		}
		res, err := w.Store().W.ExecContext(context.Background(), `UPDATE event SET payload = REPLACE(payload, ',"quiet":true', '') WHERE type = 'claim.expired' AND payload LIKE '%"quiet":true%'`)
		if err != nil {
			t.Fatal(err)
		}
		if n, _ := res.RowsAffected(); n != 1 {
			t.Fatalf("%d lapses said that their ticket was quiet, want 1", n)
		}
		setQuietHours(t, w, 4)
		w.RunJob(t, "claim.reap")
		row := func(key string) string {
			return "lease: impl-1's claim on " + key + " ran out, and nobody is working on it"
		}
		stranded := func(what, key, words string) {
			t.Helper()
			if _, card := quietCard(t, w, key); !slices.Contains(card.ClaimFlags, "stranded") {
				t.Errorf("%s: %s is flagged %v, want stranded", what, key, card.ClaimFlags)
			}
			for _, r := range readLost(t, w.Agent("impl-1", "host-1", "implementer"), head(t, w)).check {
				if strings.HasPrefix(r, key+" ") && !strings.Contains(r, words+": baton call claim.take key="+key) {
					t.Errorf("%s: its agent reads %q, want it to end its words with %q", what, r, words)
				}
			}
		}
		same(t, "after an upgrade", strandedRows(t, w), nil)
		stranded("after an upgrade", old, " UTC, stays in in-progress")

		// The reaper does not tick from before a lapse until an hour after
		// its ticket's hours end.
		a = w.Agent("impl-1", "host-1", "implementer")
		fresh := working(t, w, a, 2)
		w.Clock.Advance(15*time.Minute + 5*time.Hour)
		w.RunJob(t, "claim.reap")
		same(t, "after an hour with no tick", strandedRows(t, w), []string{row(fresh)})
		stranded("after an hour with no tick", fresh, " UTC, stays in in-progress, a person is asked to look at it")

		a = w.Agent("impl-1", "host-1", "implementer")
		left := working(t, w, a, 3)
		a.Call("session.end", apitest.P{"id": a.SessionID}, body{"abandon": true}).WantSuccess(t)
		w.Clock.Advance(23*time.Hour - time.Minute)
		ended := "abandoned: impl-1 ended its session still holding " + left + ", and nobody is working on it"
		same(t, "a minute before a day", strandedRows(t, w), []string{row(fresh), ended})
		w.Clock.Advance(time.Minute)
		same(t, "after a day", strandedRows(t, w), []string{row(fresh), ended})
		w.Clock.Advance(3 * 24 * time.Hour)
		same(t, "after a long weekend", strandedRows(t, w), []string{row(fresh), ended})
		stranded("after a long weekend", fresh, " UTC, stays in in-progress, a person is asked to look at it")
	})
}

// TestQuietProjectPage (BAT-281): a project's claim block says that its
// planner went quiet, and once the workspace's hours are over it goes on
// saying since when, and who is asked to look at it, for as long as that
// person's Check asks: not once the project is handed off, nor of a lapse a
// server recorded with no word of its quiet and that is a day past its
// hours, nor of a claim stopped for no change, nor of a ticket, whose page says so by itself. Guard quiet_asked.
func TestQuietProjectPage(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead, a, b := w.Lead(), w.Agent("plan-1", "host-1", "planner"), w.Agent("plan-2", "host-2", "planner")
		shaping := func(by *apitest.Client, name string) string {
			t.Helper()
			var p api.TicketCreateOut
			lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": name, "title": name, "type": "arc"}).WantSuccess(t).JSON(t, &p)
			lead.Call("ticket.transition", apitest.P{"key": p.Ticket.Key}, body{"to": "to-shape", "expected_version": 1}).WantSuccess(t)
			take(by, p.Ticket.Key, body{"move_to": "shaping", "expected_version": 2}).WantSuccess(t)
			return p.Ticket.Key
		}
		quiet := func(key string) *api.QuietTicket {
			t.Helper()
			var s api.Snapshot
			lead.Call("snapshot.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &s)
			return s.Claim.Quiet
		}
		asked := func(key string) bool {
			t.Helper()
			var n api.NeedsGetOut
			lead.Call("needs.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &n)
			for _, s := range n.Sections {
				if slices.ContainsFunc(s.Checks, func(r api.CheckRow) bool { return r.Source == api.CheckClaimStranded && r.Ticket == key }) {
					return true
				}
			}
			return false
		}
		says := func(when, key string, check bool, want *api.QuietTicket) {
			t.Helper()
			if got := quiet(key); (got == nil) != (want == nil) || got != nil && *got != *want {
				t.Errorf("%s: %s's page says %+v, want %+v", when, key, got, want)
			}
			if got := asked(key); got != check {
				t.Errorf("%s: lead's Check asks to look at %s: %v, want %v", when, key, got, check)
			}
		}
		const hours = 4 * 3600_000

		lapsed, ended := shaping(a, "Checkout"), shaping(b, "Returns")
		end := w.Clock.NowMs() + 15*60_000
		says("held", lapsed, false, nil)
		over := w.Clock.NowMs()
		b.Call("session.end", apitest.P{"id": b.SessionID}, body{"abandon": true}).WantSuccess(t)
		w.Clock.Advance(20 * time.Minute)
		w.RunJob(t, "claim.reap")
		ran := &api.QuietTicket{Since: end, Until: end + hours, Actor: "plan-1", Asks: "lead"}
		gone := &api.QuietTicket{Since: over, Until: over + hours, Actor: "plan-2", SessionEnded: true, Asks: "lead"}
		says("in its hours", lapsed, false, ran)
		says("in its hours", ended, false, gone)
		w.Clock.Advance(5 * time.Hour)
		w.RunJob(t, "claim.reap")
		says("past its hours", lapsed, true, ran)
		says("past its hours", ended, true, gone)

		// One stopped for no change: Check says that it was stopped, and asks for no look.
		stop := func(why string) {
			t.Helper()
			if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE claim SET idle_stop = "+why+" WHERE actor_id = (SELECT id FROM actor WHERE handle = 'plan-1')"); err != nil {
				t.Fatal(err)
			}
		}
		stop("'no_change'")
		says("stopped for no change", lapsed, false, nil)
		stop("NULL")

		// A ticket that stays says so by its last claim, as before.
		impl := w.Agent("impl-1", "host-3", "implementer")
		plain := working(t, w, impl, 9)
		impl.Call("session.end", apitest.P{"id": impl.SessionID}, body{"abandon": true}).WantSuccess(t)
		w.Clock.Advance(5 * time.Hour)
		w.RunJob(t, "claim.reap")
		says("past its hours", plain, true, nil)

		w.Clock.Advance(2 * time.Second)
		lead.Call("entry.append", apitest.P{"key": ended}, body{"idempotency_key": "h", "type": "handoff", "body": "", "fields": body{"stopped_at": "For whoever is next."}}).WantSuccess(t)
		says("handed off", ended, false, nil)

		// The lapse as a server that knew no quiet hours recorded it.
		on := ""
		if engine == store.Postgres {
			on = " ON event"
		}
		if _, err := w.Store().W.ExecContext(context.Background(), "DROP TRIGGER event_no_update"+on); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Store().W.ExecContext(context.Background(), `UPDATE event SET payload = REPLACE(payload, '"quiet":true', '"quiet":false') WHERE type = 'claim.expired'`); err != nil {
			t.Fatal(err)
		}
		says("recorded with no word of its quiet", lapsed, true, ran)
		w.Clock.Advance(25 * time.Hour)
		says("a day past its hours", lapsed, false, nil)
	})
}
