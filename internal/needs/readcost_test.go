package needs_test

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	needspkg "baton/internal/needs"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestNeedsReadCost: needs.get's parts run as many statements for fifty
// questions, Review rows and Not moved rows as for five of each. The
// agent's are its open questions, each with a reply, its answered ones, the
// tickets it left Not moved and those it may review; the person's are the
// questions they answer, with their own newest entry, and the agent's Not
// moved tickets a day on. A decision's row and a stale claim's have reads
// of their own, which this does not count.
func TestNeedsReadCost(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		w.ReviewByOther(t, apitest.PA)
		impl := &core.Actor{ID: w.ActorID("impl-1"), Handle: "impl-1", Kind: core.KindAgent}
		lead := &core.Actor{ID: w.ActorID(apitest.LeadHandle), Handle: apitest.LeadHandle, Kind: core.KindHuman, Cred: core.CredWebSession}
		say := func(c *apitest.Client, key, typ string, fields body) {
			t.Helper()
			c.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key(key + ":" + typ), "type": typ, "body": "The total is the receipt's.", "fields": fields}).
				WantStatus(t, http.StatusCreated)
		}
		made := 0
		cost := func(n int) (agent, person int) {
			t.Helper()
			for ; made < n; made++ {
				title := func(s string) string { return fmt.Sprintf("%s, part %d", s, made) }
				open := w.ticket(apitest.PA, title("Gift card totals"))
				w.ask(w.impl, open, apitest.LeadHandle)
				say(w.lead, open, "note", nil)
				closed := w.ticket(apitest.PA, title("Refund rows"))
				asked := w.ask(w.impl, closed, "coord-1")
				say(w.coord, closed, "answer", body{"target": asked})
				left := w.ticket(apitest.PA, title("Tax lines"))
				w.lead.Call("ticket.transition", apitest.P{"key": left}, body{"expected_version": 1, "to": "ready"}).WantSuccess(t)
				w.impl.Call("claim.take", apitest.P{"key": left}, body{}).WantSuccess(t)
				say(w.impl, left, "note", nil)
				w.impl.Call("claim.release", apitest.P{"key": left}, body{}).WantSuccess(t)
				lost := w.ticket(apitest.PA, title("Print view"))
				w.impl.Call("claim.take", apitest.P{"key": lost}, body{}).WantSuccess(t)
				for _, sql := range []string{"UPDATE claim SET state = 'expired', end_reason = 'lease', ended_at = taken_at, expires_at = taken_at WHERE workspace_id = ? AND ticket_id = (SELECT id FROM ticket WHERE workspace_id = claim.workspace_id AND number = ?)",
					"UPDATE ticket SET state = 'in-progress' WHERE workspace_id = ? AND number = ?",
					// A stale row's assignee is read ticket by ticket, for a person.
					"DELETE FROM ticket_assignee WHERE workspace_id = ? AND ticket_id = (SELECT id FROM ticket WHERE workspace_id = ticket_assignee.workspace_id AND number = ?)"} {
					if _, err := w.Store().W.ExecContext(context.Background(), sql, w.WS(apitest.PA), numberOf(t, lost)); err != nil {
						t.Fatal(err)
					}
				}
				review := w.ticket(apitest.PA, title("Rounding"))
				if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE ticket SET state = 'in-review' WHERE workspace_id = ? AND number = ?",
					w.WS(apitest.PA), numberOf(t, review)); err != nil {
					t.Fatal(err)
				}
			}
			now := w.Clock.NowMs()
			read := func(a *core.Actor, now int64, want map[string]int) int {
				t.Helper()
				q := &countingQ{q: w.Store().R}
				rows, err := needspkg.PartReads(context.Background(), q, a, now)
				if err != nil {
					t.Fatal(err)
				}
				if !maps.Equal(rows, want) {
					t.Fatalf("%d of each gave %s the rows %v, want %v", n, a.Handle, rows, want)
				}
				return q.n
			}
			return read(impl, now, map[string]int{"owed": 0, "review": n, "asked": 2 * n, "check": 2 * n}),
				read(lead, now+2*(24*time.Hour).Milliseconds(), map[string]int{"owed": n, "review": 0, "asked": 0, "check": n})
		}
		agent, person := cost(5)
		moreAgent, morePerson := cost(50)
		t.Logf("%s: the agent's parts run %d statements, the person's %d", eng, agent, person)
		if agent != moreAgent || person != morePerson {
			t.Errorf("five rows of a kind take the agent %d statements and the person %d; fifty take %d and %d: want no more", agent, person, moreAgent, morePerson)
		}
	})
}

// TestNeedsReadCostPlans (BAT-245): who asked for each project's plan that
// waits for approval is read for all of them at once, so five plans take
// needs.get's owed part no more statements than one, for the one who asked
// and for another who may approve them.
func TestNeedsReadCostPlans(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := newWorld(t, eng)
		w.Human("sam", apitest.Member, apitest.PA)
		row := func(query string, args ...any) {
			t.Helper()
			if _, err := w.Store().W.ExecContext(context.Background(), query, args...); err != nil {
				t.Fatal(err)
			}
		}
		row("UPDATE membership SET arcs = ? WHERE workspace_id = ? AND actor_id = ?", core.ArcsEdit, w.WS(apitest.PA), w.ActorID("sam"))
		planner := w.Agent("plan-1", "box-p", "planner", apitest.WithScopes("read", "write", "arcs", "propose"))
		made := 0
		cost := func(n int) (asker, other int) {
			t.Helper()
			for ; made < n; made++ {
				var arc api.TicketCreateOut
				w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("arc"), "type": "arc", "title": fmt.Sprintf("Gift cards, part %d", made)}).
					WantStatus(t, http.StatusCreated).JSON(t, &arc)
				moveTo := func(c *apitest.Client, to string) {
					t.Helper()
					var got api.TicketGetOut
					w.lead.CallQuery("ticket.get", apitest.P{"key": arc.Ticket.Key}, nil, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
					c.Call("ticket.transition", apitest.P{"key": arc.Ticket.Key}, body{"expected_version": got.Ticket.Version, "to": to}).WantSuccess(t)
				}
				moveTo(w.lead, "to-shape")
				row("UPDATE ticket SET state = 'shaping' WHERE workspace_id = ? AND number = ?", w.WS(apitest.PA), numberOf(t, arc.Ticket.Key))
				planner.Call("claim.take", apitest.P{"key": arc.Ticket.Key}, body{}).WantSuccess(t)
				moveTo(planner, "plan-review")
			}
			read := func(handle string, owed int) int {
				t.Helper()
				q := &countingQ{q: w.Store().R}
				a := &core.Actor{ID: w.ActorID(handle), Handle: handle, Kind: core.KindHuman, Cred: core.CredWebSession}
				rows, err := needspkg.PartReads(context.Background(), q, a, w.Clock.NowMs())
				if err != nil {
					t.Fatal(err)
				}
				if rows["owed"] != owed {
					t.Fatalf("%d plans gave %s the rows %v, want %d owed", n, handle, rows, owed)
				}
				return q.n
			}
			return read(apitest.LeadHandle, n), read("sam", 0)
		}
		noAsker, noOther := cost(0)
		asker, other := cost(1)
		moreAsker, moreOther := cost(5)
		t.Logf("%s: with no plan waiting the one who asked takes %d statements and another who may approve %d; with one, %d and %d", eng, noAsker, noOther, asker, other)
		if asker != moreAsker || other != moreOther {
			t.Errorf("one plan takes the one who asked %d statements and another %d; five take %d and %d: want no more", asker, other, moreAsker, moreOther)
		}
	})
}

func numberOf(t *testing.T, key string) (n int64) {
	t.Helper()
	if _, err := fmt.Sscanf(key, apitest.PA+"-%d", &n); err != nil {
		t.Fatal(err)
	}
	return n
}
