package feed_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// requireBuilt skips a whole test, before its engines' subtests, when the
// server binds none of ops' handlers in this build.
func requireBuilt(t *testing.T, ops ...string) {
	t.Helper()
	w := apitest.New(t, store.SQLite)
	for _, op := range ops {
		if !w.Built(op) {
			t.Skipf("%s is not bound in this build", op)
		}
	}
}

// TestEveryAddressedEventHasAudience: each event appendix A9 addresses, as
// R93 and ruling 31 widen it, is stamped at write with its audience, and
// impl-1's addressed_to=me reads the ones addressed to it: a ticket
// assigned to it and every change on it; a question to its role; a
// decision addressed to it; a wait owed to it, closing. A wait is stamped
// for whom it is owed by, and an item for its owner.
func TestEveryAddressedEventHasAudience(t *testing.T) {
	requireBuilt(t, "wait.add", "item.add")
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		w := apitest.New(t, engine)
		lead := w.Lead()
		impl := w.Agent("impl-1", "box-a", "implementer", apitest.WithScopes("read", "write", "decide"))
		rev := w.Agent("rev-1", "box-r", "reviewer")
		q := w.Store().R
		head := func() int64 {
			var n int64
			if err := q.QueryRowContext(ctx, "SELECT event_seq FROM workspace WHERE id = ?", w.WS(apitest.PA)).Scan(&n); err != nil {
				t.Fatal(err)
			}
			return n
		}
		start := head()
		// audience reads the parties stamped on PA's event seq.
		audience := func(seq int64) []string {
			rows, err := q.QueryContext(ctx, "SELECT party FROM event_audience WHERE workspace_id = ? AND seq = ? ORDER BY party", w.WS(apitest.PA), seq)
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			var out []string
			for rows.Next() {
				var p string
				if err := rows.Scan(&p); err != nil {
					t.Fatal(err)
				}
				out = append(out, p)
			}
			return out
		}
		lastOf := func(typ string) int64 {
			var n int64
			if err := q.QueryRowContext(ctx, "SELECT MAX(seq) FROM event WHERE workspace_id = ? AND type = ?", w.WS(apitest.PA), typ).Scan(&n); err != nil {
				t.Fatalf("no %s: %v", typ, err)
			}
			return n
		}
		implParty, revParty := "actor:"+w.ActorID("impl-1"), "actor:"+w.ActorID("rev-1")
		want := map[int64][]string{}
		expect := func(typ string, parties ...string) {
			seq := lastOf(typ)
			want[seq] = parties
		}

		var created api.TicketCreateOut
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "PA:aud:ticket", "title": "Receipt total",
			"assignees": []string{"impl-1"}, "summary": map[string]any{"goal": "The total is right."}}).WantStatus(t, http.StatusCreated).JSON(t, &created)
		key := created.Ticket.Key
		expect("ticket.created", implParty)
		v := int64(1)
		lead.Call("ticket.update", apitest.P{"key": key}, api.TicketUpdateBody{ExpectedVersion: &v, Title: "Receipt total with a gift card"}).
			WantStatus(t, http.StatusOK)
		expect("ticket.updated", implParty)
		lead.Call("entry.append", apitest.P{"key": key}, map[string]any{"idempotency_key": "PA:aud:question", "type": "question",
			"body": "Before or after tax?", "fields": map[string]any{"addressee": "role:implementer"}}).WantStatus(t, http.StatusCreated)
		expect("entry.appended", "role:implementer")
		var raised api.DecisionRaiseOut
		lead.Call("decision.raise", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "PA:aud:decision", "kind": "technical",
			"addressee": "impl-1", "question": "Round per line or once?",
			"options":        []any{map[string]any{"key": "A", "label": "Per line", "trade_off": "x"}, map[string]any{"key": "B", "label": "Once", "trade_off": "y"}},
			"recommendation": map[string]any{"option": "A", "reason": "z"}}).WantStatus(t, http.StatusCreated).JSON(t, &raised)
		expect("decision.raised", implParty)
		var wa api.WaitAddOut
		impl.Call("wait.add", apitest.P{"key": key}, map[string]any{"idempotency_key": "PA:aud:wait", "kind": "actor", "target": "rev-1",
			"reason": "rev-1 confirms."}).WantStatus(t, http.StatusCreated).JSON(t, &wa)
		expect("wait.added", revParty)
		var g api.WaitGetOut
		lead.Call("wait.get", apitest.P{"key": key, "id": wa.Wait.ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &g)
		rev.Call("wait.close", apitest.P{"key": key, "id": wa.Wait.ID}, map[string]any{"expected_version": g.Wait.Version}).WantStatus(t, http.StatusOK)
		expect("wait.closed", implParty)
		impl.Call("item.add", apitest.P{"key": key}, map[string]any{"idempotency_key": "PA:aud:item", "text": "Check the rounding",
			"owner": "role:reviewer"}).WantStatus(t, http.StatusCreated)
		expect("item.added", "role:reviewer")

		for seq, parties := range want {
			got := audience(seq)
			for _, p := range parties {
				found := false
				for _, x := range got {
					if x == p {
						found = true
					}
				}
				if !found {
					t.Errorf("event %d is addressed to %v; want %s among them", seq, got, p)
				}
			}
		}
		// impl-1 reads them through addressed_to=me: the changes on the
		// ticket it is assigned, the question to its role, the decision
		// addressed to it, and the wait owed to it closing.
		var page api.EventReadOut
		impl.CallQuery("event.read", apitest.P{"ws": apitest.PA}, map[string][]string{"after": {itoa(start)}, "addressed_to": {"me"},
			"limit": {"500"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &page)
		var types []string
		for _, e := range page.Events {
			types = append(types, e.Type)
		}
		for _, typ := range []string{"ticket.created", "ticket.updated", "entry.appended", "decision.raised", "wait.closed"} {
			if !strings.Contains(" "+strings.Join(types, " ")+" ", " "+typ+" ") {
				t.Errorf("impl-1's addressed_to=me lacks %s: %v", typ, types)
			}
		}
	})
}

func itoa(n int64) string {
	b := []byte{}
	if n == 0 {
		return "0"
	}
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
