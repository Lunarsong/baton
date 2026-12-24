package needs_test

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"testing"
	"time"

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
			return read(impl, now, map[string]int{"owed": 0, "review": n, "asked": 2 * n, "check": n}),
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

func numberOf(t *testing.T, key string) (n int64) {
	t.Helper()
	if _, err := fmt.Sscanf(key, apitest.PA+"-%d", &n); err != nil {
		t.Fatal(err)
	}
	return n
}
