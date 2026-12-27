package claim_test

import (
	"net/http"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestCardSaysWhenItsHoldBegan (BAT-293): a held card's holder carries the
// time snapshot.get gives as the live claim's start, whoever holds it and
// however often it was renewed, so a page that says "held for 2 h" of each
// held card reads the board alone. The next holder's hold starts at its own
// claim, and a card nobody holds has no holder.
func TestCardSaysWhenItsHoldBegan(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a := w.Agent("impl-1", "host-1", "implementer")
		b := w.Agent("impl-2", "host-2", "implementer")
		card := func(key string) *api.CardHolder {
			t.Helper()
			var out api.BoardGetOut
			w.Lead().Call("board.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			for _, col := range out.Columns {
				for _, k := range col.Cards {
					if k.Key == key {
						return k.Holder
					}
				}
			}
			t.Fatalf("no card %s on the board", key)
			return nil
		}
		// same checks key's card against its snapshot: actor holds it since at,
		// or with no actor nobody does.
		same := func(when, key, actor string, at int64) {
			t.Helper()
			var s struct {
				Claim api.SnapshotClaim `json:"claim"`
			}
			w.Lead().Call("snapshot.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &s)
			h, live := card(key), s.Claim.Active
			if actor == "" {
				if h != nil || live != nil {
					t.Errorf("%s: the card's holder %+v, the snapshot's live claim %+v; want none", when, h, live)
				}
				return
			}
			if h == nil || live == nil {
				t.Fatalf("%s: the card's holder %+v, the snapshot's live claim %+v; want %s", when, h, live, actor)
			}
			if h.Actor != actor || live.Actor != actor || h.TakenAt != at || live.TakenAt != at {
				t.Errorf("%s: the card says %s since %d, the snapshot %s since %d; want %s since %d",
					when, h.Actor, h.TakenAt, live.Actor, live.TakenAt, actor, at)
			}
		}
		now := func() int64 { return w.Clock.NowMs() }

		key, other := newTicket(t, w, 1), newTicket(t, w, 2)
		same("before any claim", key, "", 0)
		first := now()
		take(a, key, nil).WantSuccess(t)
		same("held", key, "impl-1", first)

		w.Clock.Advance(10 * time.Minute)
		second := now()
		take(a, other, nil).WantSuccess(t)
		renew(t, a, body{"tickets": []string{key}, "progress": body{"note": "Half of the totals add up."}})
		same("renewed", key, "impl-1", first)
		same("the same agent's second", other, "impl-1", second)

		w.Clock.Advance(5 * time.Minute)
		a.Call("handoff.write", apitest.P{"key": key}, body{"idempotency_key": "ho-1", "stopped_at": "The totals add up; the receipt is next.", "release": true}).WantSuccess(t)
		same("handed off", key, "", 0)
		w.Clock.Advance(time.Minute)
		third := now()
		var got api.ClaimOut
		take(b, key, nil).WantSuccess(t).JSON(t, &got)
		same("taken by the next", key, "impl-2", third)

		w.Clock.Advance(time.Minute)
		fourth := now()
		takeover(w.Lead(), key, body{"expected_claim_id": got.Claim, "expected_claim_version": got.Version}).WantSuccess(t)
		same("taken over by a person", key, "lead", fourth)
		w.Lead().Call("claim.release", apitest.P{"key": key}, body{}).WantSuccess(t)
		same("released", key, "", 0)

		var again api.ClaimOut
		take(b, key, body{"ttl_s": 300}).WantSuccess(t).JSON(t, &again)
		same("claimed again", key, "impl-2", now())
		w.Clock.Advance(5*time.Minute + time.Second)
		same("lapsed", key, "", 0)

		take(b, key, nil).WantSuccess(t)
		same("claimed after it lapsed", key, "impl-2", now())
		b.Call("session.end", apitest.P{"id": b.SessionID}, body{}).WantSuccess(t)
		same("its session ended", key, "", 0)
	})
}
