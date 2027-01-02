package notice_test

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/identity"
	"baton/internal/notice"
	"baton/internal/seen"
	"baton/internal/store"
	"baton/internal/testenv"
)

type body = map[string]any

func newTicket(t *testing.T, w *apitest.World, n int) string {
	t.Helper()
	var out api.TicketCreateOut
	w.Lead().Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": fmt.Sprintf("notice-test-%d", n),
		"title": fmt.Sprintf("Notices test ticket %d", n), "summary": body{"goal": "A ticket to claim."}}).
		WantStatus(t, http.StatusCreated).JSON(t, &out)
	return out.Ticket.Key
}

// world is an agent holding claims in PA, and how to read its notices.
type world struct {
	*apitest.World
	t     *testing.T
	agent *apitest.Client
	coord *apitest.Client
}

func newWorld(t *testing.T, engine store.Engine) *world {
	notice.UseMarks(&notice.Marks{Since: seen.NoticeSince, Saw: seen.SawNotice})
	w := apitest.New(t, engine)
	return &world{World: w, t: t, agent: w.Agent("impl-1", "host-1", "implementer"), coord: w.Agent("coord-1", "host-3", "coordinator")}
}

// take claims key for the agent, moving it into in-progress: a ticket held
// in a backlog or ready state is claimed_unmoved, and would draw a behind
// notice into every read (R106).
func (w *world) take(key string) api.ClaimOut {
	w.t.Helper()
	w.ready(key)
	var out api.ClaimOut
	w.agent.Call("claim.take", apitest.P{"key": key}, body{"move_to": "in-progress", "expected_version": 2}).WantSuccess(w.t).JSON(w.t, &out)
	return out
}

// ready moves a new ticket, key, from backlog to ready.
func (w *world) ready(key string) {
	w.t.Helper()
	w.Lead().Call("ticket.transition", apitest.P{"key": key}, body{"expected_version": 1, "to": "ready"}).WantSuccess(w.t)
}

func (w *world) takeOver(key string, held api.ClaimOut) {
	w.t.Helper()
	w.coord.Call("claim.takeover", apitest.P{"key": key}, body{"expected_claim_id": held.Claim, "expected_claim_version": 1,
		"force": true, "reason": "Its holder stopped."}).WantSuccess(w.t)
}

func (w *world) notices(budget int) []string {
	w.t.Helper()
	got, err := notice.For(context.Background(), w.Store().R, identity.SessionRef{SessionID: w.agent.SessionID, ActorID: w.ActorID("impl-1")}, budget)
	if err != nil {
		w.t.Fatal(err)
	}
	return got
}

// counted counts the statements read through it.
type counted struct {
	store.Queryer
	n     int
	texts []string
}

func (c *counted) QueryContext(ctx context.Context, q string, a ...any) (*sql.Rows, error) {
	c.n, c.texts = c.n+1, append(c.texts, q)
	return c.Queryer.QueryContext(ctx, q, a...)
}

func (c *counted) QueryRowContext(ctx context.Context, q string, a ...any) *sql.Row {
	c.n, c.texts = c.n+1, append(c.texts, q)
	return c.Queryer.QueryRowContext(ctx, q, a...)
}

// TestNoticeReadsFixed: notice.For reads as many statements for a session
// holding 6 tickets as for one holding 2, each held in ready (so behind,
// claimed_unmoved) with an open item of its holder's: the behind reasons
// and the behind notice read every held ticket at once, not one by one.
// The count is a reply's with no new event, after the mark has moved.
func TestNoticeReadsFixed(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		n := 0
		hold := func(more int) int {
			for range more {
				n++
				key := newTicket(t, w.World, n)
				w.ready(key)
				w.agent.Call("claim.take", apitest.P{"key": key}, body{}).WantSuccess(t)
				w.agent.Call("item.add", apitest.P{"key": key}, body{"idempotency_key": fmt.Sprintf("reads-%d", n), "text": "Check the receipt total"}).WantSuccess(t)
			}
			w.notices(4096)
			c := &counted{Queryer: w.Store().R}
			if _, err := notice.For(context.Background(), c, identity.SessionRef{SessionID: w.agent.SessionID, ActorID: w.ActorID("impl-1")}, 4096); err != nil {
				t.Fatal(err)
			}
			return c.n
		}
		two := hold(2)
		if six := hold(4); six != two {
			t.Errorf("notice.For read %d statements for 2 held tickets and %d for 6; want the same", two, six)
		}
	})
}

// TestNoticeReadsWhatItHolds (BAT-338): every reply to an agent asks for its
// notices, so they read what it holds once, its workspace's config once, and
// of Not moved only the reasons that tickets in the states it holds them in
// can have: in in-progress none of a ticket nobody has begun or of an
// approved one, in in-review none of one in progress either.
func TestNoticeReadsWhatItHolds(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		k := newTicket(t, w.World, 1)
		w.take(k)
		begun := []string{"AS holder", "'" + api.BehindUnheld + "'", "AS agent", "COALESCE(s.at, 0)"} // working, unheld, approved, claimed
		for _, x := range []struct {
			state       string
			reads       int
			asks, never []string
		}{
			{"in-progress", 15, []string{"i.closed_seq", "e.type = 'handoff' AND +", "'" + api.BehindDone + "'", "i.touched_seq"}, begun},
			{"in-review", 13, []string{"i.closed_seq"}, append([]string{"e.type = 'handoff' AND +", "'" + api.BehindDone + "'", "i.touched_seq"}, begun...)},
		} {
			if x.state == "in-review" {
				w.toReview(k)
			}
			w.notices(4096)
			c := &counted{Queryer: w.Store().R}
			if _, err := notice.For(context.Background(), c, identity.SessionRef{SessionID: w.agent.SessionID, ActorID: w.ActorID("impl-1")}, 4096); err != nil {
				t.Fatal(err)
			}
			all := strings.Join(c.texts, "\n;\n")
			for of, n := range map[string]int{"SELECT key, config": 1, "t.number FROM claim c": 1} {
				if got := strings.Count(all, of); got != n {
					t.Errorf("holding a ticket in %s: %q is read %d times; want %d", x.state, of, got, n)
				}
			}
			for _, of := range x.asks {
				if !strings.Contains(all, of) {
					t.Errorf("holding a ticket in %s: %q is not read", x.state, of)
				}
			}
			for _, of := range x.never {
				if strings.Contains(all, of) {
					t.Errorf("holding a ticket in %s: %q is read, of a reason that no ticket there has", x.state, of)
				}
			}
			if c.n > x.reads {
				t.Errorf("holding a ticket in %s: %d statements; want at most %d:\n%s", x.state, c.n, x.reads, all)
			}
		}
	})
}

// at is the time of the newest event of type typ, as notices say it.
func (w *world) at(typ string) string {
	w.t.Helper()
	var ms int64
	if err := w.Store().R.QueryRowContext(context.Background(), "SELECT MAX(at) FROM event WHERE type = ?", typ).Scan(&ms); err != nil {
		w.t.Fatal(err)
	}
	return time.UnixMilli(ms).UTC().Format("15:04")
}

func (w *world) want(what string, budget int, want []string) {
	w.t.Helper()
	if got := w.notices(budget); !slices.Equal(got, want) {
		w.t.Fatalf("%s: notices %q; want %q", what, got, want)
	}
}

// TestNoticeClaimLost (A4, S2; guard notice_claim_lost): a session is told
// once that someone else took over or broke its claim, and that a decision
// about a ticket it holds was answered; the flush writes its mark beside
// seq.
func TestNoticeClaimLost(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		k1, k2, k3 := newTicket(t, w.World, 1), newTicket(t, w.World, 2), newTicket(t, w.World, 3)
		h1, h2 := w.take(k1), w.take(k2)
		w.take(k3)
		w.want("holding three tickets", 200, nil)

		w.takeOver(k1, h1)
		w.want("after a takeover", 200, []string{k1 + " taken over at " + w.at("claim.taken_over") + " by coord-1 on host-3: stop, and read its snapshot."})
		w.want("read again", 200, nil)

		lead := w.Lead()
		lead.Call("claim.break", apitest.P{"key": k2}, body{"expected_claim_id": h2.Claim, "expected_claim_version": 1, "reason": "Needed elsewhere."}).
			WantSuccess(t)
		w.want("after a break", 200, []string{k2 + ": your claim was broken at " + w.at("claim.broken") + " by " + lead.Handle + ": stop, and read its snapshot."})
		var h2b api.ClaimOut // a person's takeover: the person has no host
		w.agent.Call("claim.take", apitest.P{"key": k2}, body{}).WantSuccess(t).JSON(t, &h2b)
		lead.Call("claim.takeover", apitest.P{"key": k2}, body{"expected_claim_id": h2b.Claim, "expected_claim_version": 1, "reason": "Taking it on."}).WantSuccess(t)
		w.want("after a person's takeover", 200, []string{k2 + " taken over at " + w.at("claim.taken_over") + " by " + lead.Handle + ": stop, and read its snapshot."})

		var raised struct{ Decision struct{ Key string } }
		w.coord.Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "notice-test-about", "kind": "scope",
			"question": "Which rounding applies to the receipt total?", "addressee": "role:owner",
			"options": []any{body{"key": "A", "label": "Half up", "explanation": "Round half up.", "trade_off": "Matches the till"},
				body{"key": "B", "label": "Half even", "explanation": "Round half to even.", "trade_off": "Matches the bank"}},
			"recommendation": body{"option": "A", "reason": "Matches the till."}, "fields": body{"about": []string{k3}}}).
			WantSuccess(t).JSON(t, &raised)
		w.want("after a raise about a held ticket", 200, nil)
		lead.Call("decision.answer", apitest.P{"key": raised.Decision.Key}, body{"expected_version": 1, "kind": "option", "option": "A"}).WantSuccess(t)
		w.want("after its answer", 200, []string{raised.Decision.Key + " about " + k3 + " was answered: read it."})

		ctx := context.Background()
		if err := seen.Flush(ctx, w.Store(), w.Clock.NowMs()); err != nil {
			t.Fatal(err)
		}
		var seq, mark, head int64
		if err := w.Store().R.QueryRowContext(ctx, "SELECT seq, notice_seq FROM session_seq WHERE session_id = ? AND workspace_id = ?",
			w.agent.SessionID, w.WS(apitest.PA)).Scan(&seq, &mark); err != nil {
			t.Fatal(err)
		}
		if err := w.Store().R.QueryRowContext(ctx, "SELECT MAX(seq) FROM event WHERE workspace_id = ?", w.WS(apitest.PA)).Scan(&head); err != nil {
			t.Fatal(err)
		}
		if mark != head || seq != 0 {
			t.Fatalf("after the flush: notice_seq %d, seq %d; want %d and 0", mark, seq, head)
		}
	})
}

// TestNoticeOwnResume (guard notice_own_resume): a session whose claims its
// agent resumed in a newer one is told to stop while it runs, by name of
// each ticket; its last reply, once it has ended, says nothing of them,
// and still tells of a claim that a coordinator took.
func TestNoticeOwnResume(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		for _, ends := range []bool{false, true} {
			w := newWorld(t, engine)
			var keys []string
			var held []api.ClaimOut
			for n := 1; n <= 4; n++ {
				keys = append(keys, newTicket(t, w.World, n))
				held = append(held, w.take(keys[n-1]))
			}
			var out api.SessionStartOut
			w.agent.Connection().Call("session.start", nil, body{"acting_roles": map[string]string{apitest.PA: "implementer"},
				"install_id": w.agent.InstallID, "host_label": w.agent.HostLabel, "client_version": "1.0.0"}).WantSuccess(t).JSON(t, &out)
			newer := w.agent.WithToken(out.SessionToken)
			for i := range 3 {
				newer.Call("claim.takeover", apitest.P{"key": keys[i]}, body{"expected_claim_id": held[i].Claim, "expected_claim_version": 1,
					"reason": "A newer session.", "resume": true}).WantSuccess(t)
			}
			w.takeOver(keys[3], held[3])
			at := w.at("claim.taken_over")
			lost := keys[3] + " taken over at " + at + " by coord-1 on host-3: stop, and read its snapshot."
			if ends {
				var last struct {
					Notices []string `json:"notices"`
				}
				w.agent.Call("session.end", apitest.P{"id": w.agent.SessionID}, body{"reason": "Replaced."}).WantSuccess(t).JSON(t, &last)
				if !slices.Equal(last.Notices, []string{lost}) {
					t.Fatalf("the replaced session's last reply says %q; want %q", last.Notices, []string{lost})
				}
				continue
			}
			var want []string
			for _, k := range keys[:3] {
				want = append(want, k+" taken over at "+at+" by impl-1 on host-1: stop, and read its snapshot.")
			}
			w.want("while the replaced session runs", 4096, append(want, lost))
		}
	})
}

// TestNoticesFit (section 5; guard notices_fit): the notices keep within
// their budget, the last giving way to "+n".
func TestNoticesFit(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		// Every claim is taken before any is taken over: the agent's next
		// reply would carry the notices due.
		var keys []string
		var held []api.ClaimOut
		for n := 1; n <= 3; n++ {
			key := newTicket(t, w.World, n)
			held = append(held, w.take(key))
			keys = append(keys, key)
		}
		for i, key := range keys {
			w.takeOver(key, held[i])
		}
		at := w.at("claim.taken_over")
		text := func(key string) string {
			return key + " taken over at " + at + " by coord-1 on host-3: stop, and read its snapshot."
		}
		got := w.notices(200)
		if want := []string{text(keys[0]), text(keys[1]), "+1"}; !slices.Equal(got, want) || notice.Member(got) > 200 {
			t.Fatalf("three takeovers in 200 bytes: %q (%d bytes); want %q", got, notice.Member(got), want)
		}
		if got := notice.Fit([]string{text(keys[0])}, 20); !slices.Equal(got, []string{"+1"}) {
			t.Fatalf("a budget that holds only \"+1\": %q", got)
		}
		if got := notice.Fit([]string{text(keys[0])}, 16); got != nil {
			t.Fatalf("a budget that holds not even \"+1\": %q", got)
		}
	})
}
