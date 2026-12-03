package item_test

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/item"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// wantBehind reads a ticket's flag, as the view, the snapshot and the card
// agree on it, and fails unless its reasons are reason alone, or it has
// none when reason is empty.
func (w *world) wantBehind(key, reason string) *api.Behind {
	w.t.Helper()
	b := w.behindOf(key)
	if reason == "" {
		if b != nil {
			w.t.Fatalf("%s is flagged %+v; want none", key, b)
		}
		return nil
	}
	if b == nil || !slices.Equal(b.Reasons, []string{reason}) || b.Since == 0 {
		w.t.Fatalf("%s is flagged %+v; want %s", key, b, reason)
	}
	return b
}

// take takes a two-hour claim on key as c.
func (w *world) take(c *apitest.Client, key string) api.ClaimOut {
	w.t.Helper()
	var out api.ClaimOut
	c.Call("claim.take", apitest.P{"key": key}, body{"ttl_s": 7200}).WantSuccess(w.t).JSON(w.t, &out)
	return out
}

// takenSeq is the sequence number of a claim's claim.taken event.
func (w *world) takenSeq(claim string) int64 {
	w.t.Helper()
	var seq int64
	if err := w.Store().R.QueryRowContext(context.Background(), `SELECT seq FROM event WHERE type = 'claim.taken' AND object_id = ?`,
		claim).Scan(&seq); err != nil {
		w.t.Fatal(err)
	}
	return seq
}

// TestClaimedUnmoved (R106, ruling 21; guard behind_claimed): a ticket an
// agent holds in a backlog or ready state is Not moved, claimed_unmoved, since
// the newer of the claim's taking and the ticket's entry into its state; it
// lists under the holder's behind=me, and clears when the ticket moves to
// an active state or the claim is released. A person's claim flags
// nothing. The claim's assignment of its holder (R367) is part of the
// claim, so Not moved counts from the taking, not the assignment after it
// (R368).
func TestClaimedUnmoved(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		held := w.ticket(w.lead, nil)
		claim := w.take(w.impl, held)
		taken := w.takenSeq(claim.Claim)
		if b := w.wantBehind(held, api.BehindClaimed); b.Since != taken {
			t.Fatalf("%s is behind since %d; want the claim's taking, %d", held, b.Since, taken)
		}
		if got := w.behindMine(w.impl); !slices.Equal(got, []string{held}) {
			t.Fatalf("impl-1's behind=me is %v; want [%s]", got, held)
		}
		w.move(w.impl, held, "ready", nil)
		if b := w.wantBehind(held, api.BehindClaimed); b.Since <= claim.EventSeq {
			t.Fatalf("%s is behind since %d; want its entry into ready, after the claim's %d", held, b.Since, claim.EventSeq)
		}
		w.move(w.impl, held, "in-progress", nil)
		w.wantBehind(held, "")
		// Held in a review state, the claim is the agent's to end: its
		// notice tells it, and no person reads the ticket as Not moved
		// (R482).
		w.move(w.impl, held, "in-review", nil)
		w.wantBehind(held, "")
		if got := w.behindMine(w.impl); len(got) != 0 {
			t.Fatalf("impl-1's behind=me, holding %s in in-review, is %v; want none", held, got)
		}

		released := w.ticket(w.lead, nil)
		w.take(w.impl, released)
		w.wantBehind(released, api.BehindClaimed)
		w.impl.Call("claim.release", apitest.P{"key": released}, body{}).WantSuccess(t)
		w.wantBehind(released, "")

		person := w.ticket(w.lead, nil)
		w.take(w.lead, person)
		w.wantBehind(person, "")
	})
}

// TestItemsUntouched (O11 F5; guard items_untouched; fake clock): the
// holder owns an open item, makes two substantive changes without touching
// it, and 30 minutes after the second the ticket is Not moved,
// items_untouched, since that change; one change, or less than 30 minutes,
// is not enough. Touching the item clears it.
func TestItemsUntouched(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		// The holder's item by its handle, and by ticket:holder (ruling 19).
		for _, owner := range []string{"impl-1", ticket.HolderOwner} {
			t.Run(owner, func(t *testing.T) { itemsUntouched(t, engine, owner) })
		}
	})
}

func itemsUntouched(t *testing.T, engine store.Engine, owner string) {
	w := newWorld(t, engine)
	key := w.ticket(w.impl, nil)
	// The long claim comes first, so the walk keeps it (R211).
	w.take(w.impl, key)
	w.walk(key, "in-progress")
	it := w.item(w.impl, key, body{"text": "Add the migration", "owner": owner})
	// Another hold, whose changes (its moves) came after key's touch but
	// before its own items' touch, is never flagged: each hold's changes
	// count from its own touch, though one read serves every hold.
	other := w.ticket(w.impl, nil)
	w.take(w.impl, other)
	w.walk(other, "in-progress")
	w.item(w.impl, other, body{"text": "Add the index", "owner": owner})
	evidence := func(what string) {
		t.Helper()
		w.impl.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key("evidence"), "type": "evidence",
			"body": "Runs pass.", "fields": body{"evidence_key": what}}).WantStatus(t, http.StatusCreated)
	}
	// later passes UntouchedAfter and a minute in two steps, the holder
	// renewing between them, so its session and claim stay live.
	later := func() {
		t.Helper()
		w.Advance(20 * time.Minute)
		w.impl.Call("claim.renew", nil, body{"tickets": []string{key}}).WantSuccess(t)
		w.Advance(item.UntouchedAfter - 19*time.Minute)
	}
	evidence("unit")
	later()
	w.wantBehind(key, "")
	evidence("integration")
	w.wantBehind(key, "")
	later()
	w.wantBehind(key, api.BehindItemsUntouched)
	w.wantBehind(other, "")
	if got := w.behindMine(w.impl); !slices.Equal(got, []string{key}) {
		t.Fatalf("impl-1's behind=me is %v; want [%s]", got, key)
	}
	w.settle(w.impl, key, body{"id": it.Item.ID, "to": "keep"}).WantStatus(t, http.StatusOK)
	w.wantBehind(key, "")
	// Kept, the item is still the holder's. Held in a review state, the
	// hold is the agent's to end (R482): no person reads it as Not moved.
	w.move(w.impl, key, "in-review", nil)
	evidence("review")
	later()
	w.wantBehind(key, "")
}
