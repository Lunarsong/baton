package claim_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestParkAndUnblock (A4's parking; plan section 4's park_wait and
// unblocked_ready): the last close of a parked ticket's waits records one
// ticket.unblocked, addressed to the actor that parked it and its claim's
// acting role; a close that leaves a wait open, a ticket never parked, and
// a parked ticket's own close record none.
func TestParkAndUnblock(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		a := w.Agent("impl-1", "host-1", "implementer")
		ctx := context.Background()
		idOf := func(table, col, val string) string {
			t.Helper()
			var id string
			if err := w.Store().R.QueryRowContext(ctx, `SELECT id FROM `+table+` WHERE `+col+` = ?`, val).Scan(&id); err != nil {
				t.Fatal(err)
			}
			return id
		}
		ticketID := func(key string) string {
			t.Helper()
			var id string
			n := strings.TrimPrefix(key, apitest.PA+"-")
			if err := w.Store().R.QueryRowContext(ctx, `SELECT t.id FROM ticket t JOIN workspace s ON s.id = t.workspace_id
				WHERE s.key = ? AND CAST(t.number AS TEXT) = ?`, apitest.PA, n).Scan(&id); err != nil {
				t.Fatal(err)
			}
			return id
		}
		addWait := func(key, target string) {
			t.Helper()
			a.Call("wait.add", apitest.P{"key": key}, body{"idempotency_key": "unblock-" + key + "-" + target, "kind": "ticket",
				"target": target}).WantSuccess(t)
		}
		// A ticket wait closes itself when its target closes.
		closeTarget := func(target string) {
			t.Helper()
			lead.Call("ticket.transition", apitest.P{"key": target}, body{"expected_version": 1, "to": "wont-fix",
				"fields": body{"wont_fix_reason": "Not needed."}}).WantSuccess(t)
		}
		unblocked := func(key string) (int, map[string]any, []string) {
			t.Helper()
			id := ticketID(key)
			n, p := events(t, w, id, "ticket.unblocked")
			rs, err := w.Store().R.QueryContext(ctx, `SELECT a.party FROM event_audience a JOIN event e ON e.workspace_id = a.workspace_id
				AND e.seq = a.seq WHERE e.type = 'ticket.unblocked' AND e.object_id = ?`, id)
			if err != nil {
				t.Fatal(err)
			}
			defer rs.Close()
			var parties []string
			for rs.Next() {
				var party string
				if err := rs.Scan(&party); err != nil {
					t.Fatal(err)
				}
				parties = append(parties, party)
			}
			return n, p, parties
		}
		k1, k2, k3, k4 := newTicket(t, w, 1), newTicket(t, w, 2), newTicket(t, w, 3), newTicket(t, w, 4)

		key := newTicket(t, w, 5)
		var held api.ClaimOut
		take(a, key, nil).WantSuccess(t).JSON(t, &held)
		addWait(key, k1)
		addWait(key, k2)
		a.Call("claim.release", apitest.P{"key": key}, body{"park": true}).WantSuccess(t)
		closeTarget(k1)
		if n, _, _ := unblocked(key); n != 0 {
			t.Fatalf("one wait still open: %d ticket.unblocked", n)
		}
		closeTarget(k2)
		n, p, parties := unblocked(key)
		actor := idOf("actor", "handle", "impl-1")
		if n != 1 || p["ticket"] != key || p["claim"] != held.Claim || p["parked_by"] != actor || p["role"] != "implementer" {
			t.Fatalf("the last wait closed: %d ticket.unblocked, payload %v", n, p)
		}
		if !slices.Contains(parties, "actor:"+actor) || !slices.Contains(parties, "role:implementer") {
			t.Fatalf("ticket.unblocked's audience %v names neither the parking actor nor its role", parties)
		}

		never := newTicket(t, w, 6)
		addWait(never, k3)
		closeTarget(k3)
		if n, _, _ := unblocked(never); n != 0 {
			t.Fatalf("a ticket never parked: %d ticket.unblocked", n)
		}

		closing := newTicket(t, w, 7)
		take(a, closing, nil).WantSuccess(t)
		addWait(closing, k4)
		a.Call("claim.release", apitest.P{"key": closing}, body{"park": true}).WantSuccess(t)
		lead.Call("ticket.transition", apitest.P{"key": closing}, body{"expected_version": 2, "to": "wont-fix",
			"fields": body{"wont_fix_reason": "Not needed."}}).WantSuccess(t)
		if n, _, _ := unblocked(closing); n != 0 {
			t.Fatalf("a parked ticket's own close: %d ticket.unblocked", n)
		}
	})
}
