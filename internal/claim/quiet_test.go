package claim_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/claim"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// quietCard is the board's card of ticket key, with the state of its
// column.
func quietCard(t *testing.T, w *apitest.World, key string) (state string, card api.Card) {
	t.Helper()
	var out api.BoardGetOut
	w.Lead().Call("board.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
	for _, col := range out.Columns {
		for _, k := range col.Cards {
			if k.Key == key {
				return col.State, k
			}
		}
	}
	t.Fatalf("no card %s", key)
	return "", api.Card{}
}

func setQuietHours(t *testing.T, w *apitest.World, hours int) {
	t.Helper()
	lead := w.Lead()
	var got api.ConfigGetOut
	lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
	got.Config.Timings = &workflow.Timings{QuietHours: &hours}
	lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": got.ConfigVersion, "config": got.Config}).WantSuccess(t)
}

// TestQuietWaits (BAT-D121, BAT-239): a ticket whose claim ran out stays in
// its state, held by nobody and flagged quiet since the claim's end, for
// the workspace's hours, 4 unless its config says otherwise; then the
// reaper moves it back to ready, once. The agent's write on it starts the
// hours again and its read does not; another agent may take it meanwhile;
// with 0 hours it goes back with the claim's end. Guards lapse_waits_hours,
// lapse_returns, quiet_signs and claim_flag_quiet.
func TestQuietWaits(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a, b, lead := w.Agent("impl-1", "host-1", "implementer"), w.Agent("impl-2", "host-2", "implementer"), w.Lead()
		start := func(n int) string {
			t.Helper()
			key := newTicket(t, w, n)
			move(t, lead, key, 1, "ready")
			take(a, key, body{"move_to": "in-progress", "expected_version": 2}).WantSuccess(t)
			return key
		}
		is := func(what, key, state string, flags ...string) api.Card {
			t.Helper()
			got, card := quietCard(t, w, key)
			if got != state || len(card.ClaimFlags) != len(flags) || len(flags) > 0 && card.ClaimFlags[0] != flags[0] {
				t.Fatalf("%s: %s is in %s flagged %v, want %s flagged %v", what, key, got, card.ClaimFlags, state, flags)
			}
			return card
		}
		tick := func(d time.Duration) { w.Clock.Advance(d); w.RunJob(t, "claim.reap") }

		left, wrote, other := start(1), start(2), start(3)
		end := w.Clock.NowMs() + 15*60_000
		tick(20 * time.Minute)
		card := is("after the claim ran out", left, "in-progress", "quiet")
		if want := (api.QuietTicket{Since: end, Until: end + 4*3600_000, BackTo: "ready", Actor: "impl-1"}); card.Quiet == nil || *card.Quiet != want {
			t.Errorf("the card is quiet %+v, want %+v", card.Quiet, want)
		}
		take(b, other, nil).WantSuccess(t)
		tick(3 * time.Hour)
		a.Call("ticket.get", apitest.P{"key": left}, nil).WantSuccess(t)
		a.Call("entry.append", apitest.P{"key": wrote}, body{"idempotency_key": "sign", "type": "note", "body": "Still measuring."}).WantSuccess(t)
		signed := w.Clock.NowMs()
		tick(54 * time.Minute)
		is("a minute before its hours are over", left, "in-progress", "quiet")
		tick(2 * time.Minute)
		is("once its hours are over", left, "ready")
		if c := is("after the agent wrote on it", wrote, "in-progress", "quiet"); c.Quiet == nil || c.Quiet.Since != signed {
			t.Errorf("quiet %+v, want since the agent's note at %d", c.Quiet, signed)
		}
		if got, _ := quietCard(t, w, other); got != "in-progress" {
			t.Errorf("the ticket impl-2 took is in %s, want in-progress", got)
		}
		tick(3 * time.Hour)
		is("4 hours after the note", wrote, "in-progress", "quiet")
		tick(5 * time.Minute)
		is("past them", wrote, "ready")

		setQuietHours(t, w, 0)
		now := start(4)
		tick(16 * time.Minute)
		is("with no wait", now, "ready")
		var said int
		if err := w.Store().R.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM event WHERE type = 'claim.expired' AND payload LIKE '%"moved_to":"ready"%"quiet"%'`).Scan(&said); err != nil || said != 0 {
			t.Errorf("%d lapses, %v, say both that their ticket went back and that it is quiet, want none", said, err)
		}
		setQuietHours(t, w, 168)
		week := start(5)
		tick(16 * time.Minute)
		tick(167 * time.Hour)
		if got, c := quietCard(t, w, week); got != "in-progress" || c.Quiet == nil || c.Quiet.BackTo != "ready" {
			t.Errorf("within a week's wait: %s, %v", got, c.ClaimFlags)
		}
		tick(time.Hour)
		if got, _ := quietCard(t, w, week); got != "ready" {
			t.Errorf("after a week's wait: %s, want ready", got)
		}
	})
}

// TestQuietTakenBack (BAT-D121): an agent whose renewals stopped at the
// idle limit takes the ticket back while it waits quiet, though the limit
// refuses a claim on any other (TestIdleRules). Guard lapse_frees.
func TestQuietTakenBack(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a, lead := w.Agent("impl-1", "host-1", "implementer"), w.Lead()
		key := newTicket(t, w, 1)
		move(t, lead, key, 1, "ready")
		take(a, key, body{"move_to": "in-progress", "expected_version": 2}).WantSuccess(t)
		for m := 0; m < 125; m += 5 {
			w.Clock.Advance(5 * time.Minute)
			renew(t, a, body{"tickets": []string{key}})
		}
		w.Clock.Advance(15 * time.Minute)
		take(a, key, nil).WantSuccess(t)
		if out := renew(t, a, body{"tickets": []string{key}}); len(out.Renewed) != 1 {
			t.Errorf("the claim taken back does not renew: %+v", out)
		}
	})
}

// TestQuietTakeRacesReturn: the reaper's move back and an agent's claim at
// one moment, the ticket's hours over, end in one of two ways, whichever
// takes the lock first: the ticket is held by the agent, and it never
// moves under a claim taken before it.
func TestQuietTakeRacesReturn(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a, b, lead := w.Agent("impl-1", "host-1", "implementer"), w.Agent("impl-2", "host-2", "implementer"), w.Lead()
		var keys []string
		for n := 1; n <= 6; n++ {
			key := newTicket(t, w, n)
			move(t, lead, key, 1, "ready")
			take(a, key, body{"move_to": "in-progress", "expected_version": 2}).WantSuccess(t)
			keys = append(keys, key)
		}
		w.Clock.Advance(16 * time.Minute)
		w.RunJob(t, "claim.reap")
		w.Clock.Advance(4 * time.Hour)
		done := make(chan int, len(keys))
		for _, key := range keys {
			go func() { done <- take(b, key, nil).Status }()
		}
		w.RunJob(t, "claim.reap")
		for range keys {
			if s := <-done; s >= 400 {
				t.Errorf("a claim beside the reaper: %d", s)
			}
		}
		w.RunJob(t, "claim.reap")
		for _, key := range keys {
			if _, card := quietCard(t, w, key); card.Holder == nil || card.Holder.Actor != "impl-2" {
				t.Errorf("%s is not held by impl-2: %+v", key, card)
			}
		}
		var late int
		if err := w.Store().R.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM event r JOIN event k ON k.workspace_id = r.workspace_id
			AND k.ticket_ids = r.ticket_ids AND k.type = 'claim.taken' AND k.seq < r.seq JOIN claim c ON c.id = k.object_id AND c.actor_id =
			(SELECT id FROM actor WHERE handle = 'impl-2') WHERE r.type = 'claim.returned'`).Scan(&late); err != nil {
			t.Fatal(err)
		}
		if late != 0 {
			t.Errorf("%d tickets went back to ready under impl-2's claim", late)
		}
	})
}

// TestQuietLeftAlone (BAT-D121): the reaper leaves an archived workspace's
// quiet tickets until it is restored; and claim.reap leaves one that
// someone moved since its claim ran out, however long ago.
func TestQuietLeftAlone(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a, lead := w.Agent("impl-1", "host-1", "implementer"), w.Lead()
		key, moved := working(t, w, a, 1), working(t, w, a, 2)
		var last string
		if err := w.Store().R.QueryRowContext(context.Background(), "SELECT c.id FROM claim c JOIN ticket t ON t.id = c.ticket_id WHERE t.number = 2").Scan(&last); err != nil {
			t.Fatal(err)
		}
		w.Clock.Advance(16 * time.Minute)
		w.RunJob(t, "claim.reap")
		w.Clock.Advance(time.Minute)
		move(t, lead, moved, stateOf(t, lead, moved).Version, "ready")
		move(t, lead, moved, stateOf(t, lead, moved).Version, "in-progress")
		lead.Call("workspace.archive", apitest.P{"ws": apitest.PA}, body{}).WantStatus(t, http.StatusOK)
		w.Clock.Advance(5 * time.Hour)
		w.RunJob(t, "claim.reap") // fails the test on an error
		lead.Call("workspace.restore", apitest.P{"ws": apitest.PA}, body{}).WantStatus(t, http.StatusOK)
		w.RunJob(t, "claim.reap")
		if _, err := w.App.Deps.Core.ExecuteAs(context.Background(), "claim.reap", core.System(""), &api.ClaimReapIn{Key: moved, Claim: last}); err != nil {
			t.Fatal(err)
		}
		for k, want := range map[string]string{key: "ready", moved: "in-progress"} {
			if got := stateOf(t, lead, k).State; got != want {
				t.Errorf("%s is in %s, want %s", k, got, want)
			}
		}
	})
}

// TestQuietProject (BAT-D121, BAT-277): a project is quiet by its own
// workflow, which has no way back from Shaping: it stays, its agent reads
// so, and its person's row comes at the end of the hours, dated then. The
// reaper tries its move once an hour. A ticket that does go back asks
// nobody in the moments before the tick that moves it.
func TestQuietProject(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a, lead := w.Agent("plan-1", "host-1", "planner"), w.Lead()
		var p api.TicketCreateOut
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "p", "title": "Checkout", "type": "arc"}).WantSuccess(t).JSON(t, &p)
		move(t, lead, p.Ticket.Key, 1, "to-shape")
		take(a, p.Ticket.Key, body{"move_to": "shaping", "expected_version": 2}).WantSuccess(t)
		working(t, w, a, 2)
		due := w.Clock.NowMs() + 15*60_000 + 4*3600_000
		w.Clock.Advance(20 * time.Minute)
		w.RunJob(t, "claim.reap")
		if got := readLost(t, a, 0).check; len(got) != 2 || !strings.Contains(got[0], " UTC, stays in shaping, and a person is asked to look at it at ") {
			t.Errorf("its agent reads %q, want that the project stays", got)
		}
		w.Clock.Advance(time.Duration(due-w.Clock.NowMs()+30_000) * time.Millisecond)
		var n api.NeedsGetOut
		lead.Call("needs.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &n)
		var rows []string
		for _, s := range n.Sections {
			for _, k := range s.Checks {
				if k.Source == api.CheckClaimStranded {
					rows = append(rows, fmt.Sprintf("%s in %s at %d", k.Ticket, k.State, k.At))
				}
			}
		}
		same(t, "the person's rows before the tick", rows, []string{fmt.Sprintf("%s in shaping at %d", p.Ticket.Key, due)})
		for _, x := range []struct {
			after time.Duration
			want  int
		}{{0, 2}, {59 * time.Minute, 0}, {2 * time.Minute, 1}} {
			w.Clock.Advance(x.after)
			if got, err := claim.Overdue(context.Background(), w.Store().R, w.Clock.NowMs()); err != nil || got != x.want {
				t.Errorf("%v on, the tick finds %d tickets, %v; want %d", x.after, got, err, x.want)
			}
			w.RunJob(t, "claim.reap")
		}
		if got := stateOf(t, lead, p.Ticket.Key).State; got != "shaping" {
			t.Errorf("the project is in %s, want shaping", got)
		}
	})
}

// TestPassing: a move back that a busy database refused is tried again at
// the reaper's next tick; one that its rules refused waits an hour.
func TestPassing(t *testing.T) {
	for _, c := range []struct {
		err  error
		want bool
	}{
		{nil, false},
		{fmt.Errorf("moving PA-1 back: %w", problem.Busy("The database is busy.")), true},
		{problem.TransitionNotAllowed("PA-1 is done.", "done", "ready", nil), false},
		{errors.New("no such table"), false},
	} {
		if got := claim.Passing(c.err); got != c.want {
			t.Errorf("%v passes: %t, want %t", c.err, got, c.want)
		}
	}
}

// TestReturnBusy (BAT-239): a quiet ticket whose move back ran over the
// server's write time-out goes back at the reaper's next tick, not an hour
// later.
func TestReturnBusy(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		busy := false
		w := apitest.New(t, engine, apitest.WithHooks(&core.Hooks{WriteTimeout: func(op string) time.Duration {
			if busy && op == "claim.reap" {
				return time.Nanosecond
			}
			return 0
		}}))
		key := working(t, w, w.Agent("impl-1", "host-1", "implementer"), 1)
		w.Clock.Advance(20 * time.Minute)
		w.RunJob(t, "claim.reap")
		w.Clock.Advance(4 * time.Hour)
		busy = true
		if err := claim.Reap(context.Background(), w.App.Deps.Core, w.Store(), w.Clock.NowMs()); !claim.Passing(err) {
			t.Fatalf("a tick over the write time-out: %v, want a passing error", err)
		}
		busy = false
		if state, _ := quietCard(t, w, key); state != "in-progress" {
			t.Fatalf("after the refused move %s is in %s", key, state)
		}
		w.Clock.Advance(claim.ReapEvery)
		w.RunJob(t, "claim.reap")
		if state, _ := quietCard(t, w, key); state != "ready" {
			t.Errorf("at the next tick %s is in %s, want ready", key, state)
		}
	})
}

// TestQuietBuilt (BAT-239): a project whose tickets are being built is
// worked under their claims. One on the project itself that runs out, or
// ends with its session, leaves it neither quiet nor lost, and asks nobody
// to look; one in Shaping does.
func TestQuietBuilt(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a, b, lead := w.Agent("plan-1", "host-1", "planner"), w.Agent("plan-2", "host-2", "planner"), w.Lead()
		project := func(key, state string) string {
			t.Helper()
			var p api.TicketCreateOut
			lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": key, "title": "Checkout " + key, "type": "arc"}).WantSuccess(t).JSON(t, &p)
			if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE ticket SET state = '"+state+"' WHERE id = (SELECT id FROM ticket ORDER BY number DESC LIMIT 1)"); err != nil {
				t.Fatal(err)
			}
			return p.Ticket.Key
		}
		lapsed, ended, shaped := project("lapsed", "building"), project("ended", "building"), project("shaped", "shaping")
		for key, by := range map[string]*apitest.Client{lapsed: a, ended: b, shaped: a} {
			take(by, key, body{}).WantSuccess(t)
		}
		b.Call("session.end", apitest.P{"id": b.SessionID}, body{"abandon": true}).WantSuccess(t)
		for _, x := range []struct {
			after time.Duration
			asked []string // the person's rows
		}{{20 * time.Minute, nil}, {5 * time.Hour, []string{shaped}}} {
			w.Clock.Advance(x.after)
			w.RunJob(t, "claim.reap")
			got := readLost(t, a, 0)
			if len(got.check) != 1 || !strings.HasPrefix(got.check[0], shaped+" ") || len(got.digest) != 1 {
				t.Errorf("%v on, plan-1 is told %q and %q, want of %s alone", x.after, got.check, got.digest, shaped)
			}
			for _, key := range []string{lapsed, ended} {
				var snap api.Snapshot
				lead.Call("snapshot.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &snap)
				if snap.Claim.Active != nil || snap.Claim.Quiet != nil {
					t.Errorf("%v on, %s: %+v, want no claim and not quiet", x.after, key, snap.Claim)
				}
			}
			var n api.NeedsGetOut
			lead.Call("needs.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &n)
			var rows []string
			for _, s := range n.Sections {
				for _, k := range s.Checks {
					if k.Source == api.CheckClaimStranded {
						rows = append(rows, k.Ticket)
					}
				}
			}
			same(t, "the person's rows", rows, x.asked)
		}
	})
}
