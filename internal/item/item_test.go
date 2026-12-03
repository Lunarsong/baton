package item_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestItemTickAuthority (P-25; F2): an item is ticked by its owner, a
// holder of its role, or a human; another agent's tick is refused, 403
// not_item_owner naming who may, and the item stays open. An agent's done
// without evidence is stored assumed and reads "done · no evidence".
// Guards item_owner and item_assumed.
func TestItemTickAuthority(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket(w.impl, nil)
		mine := w.item(w.impl, tk, body{"text": "Add the migration", "done_when": "It runs on both engines"})
		p := w.tick(w.rev, tk, mine.Item.ID, "done", nil).WantProblem(t, http.StatusForbidden, problem.CodeNotItemOwner)
		if p.WhoCan == nil || !contains(p.WhoCan.Actors, "impl-1") {
			t.Errorf("who_can %+v", p.WhoCan)
		}
		if v := w.getItem(tk, mine.Item.ID); v.State != "open" {
			t.Fatalf("after the refused tick: %+v", v)
		}
		w.tick(w.impl, tk, mine.Item.ID, "done", nil).WantStatus(t, http.StatusOK)
		if v := w.getItem(tk, mine.Item.ID); v.State != "done" || v.Confidence != "assumed" || !v.Unverified {
			t.Errorf("an agent's done without evidence: %+v", v)
		}
		// A role's item: a holder of the role ticks it; a human may tick
		// any.
		role := w.item(w.impl, tk, body{"text": "Review the schema", "owner": "role:reviewer"})
		w.tick(w.impl, tk, role.Item.ID, "done", nil).WantProblem(t, http.StatusForbidden, problem.CodeNotItemOwner)
		w.tick(w.rev, tk, role.Item.ID, "done", body{"fields": body{"confidence": "verified",
			"evidence": []any{body{"url": "https://ci.example.org/runs/1"}}}}).WantStatus(t, http.StatusOK)
		if v := w.getItem(tk, role.Item.ID); v.Unverified || v.Confidence != "verified" {
			t.Errorf("done with evidence: %+v", v)
		}
		other := w.item(w.impl, tk, body{"text": "Write the changelog"})
		w.tick(w.lead, tk, other.Item.ID, "dropped", nil).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
		w.tick(w.lead, tk, other.Item.ID, "dropped", body{"reason": "Not needed"}).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// TestOpenItemsBlock: an edge whose no_open names items is refused while
// one is open, the refusal naming it and its owner; once it is done the
// move is made. Guard no_open_items.
func TestOpenItemsBlock(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.setConfig(apitest.PA, func(cfg map[string]any) {
			edgeOf(t, cfg, "ready", "in-progress")["guards"].(map[string]any)["no_open"] = map[string]any{"items": true}
		})
		tk := w.ticket(w.impl, nil)
		w.move(w.impl, tk, "ready", nil)
		it := w.item(w.impl, tk, body{"text": "Read the spec"})
		p := w.try(w.impl, tk, "in-progress", nil).WantProblem(t, http.StatusConflict, problem.CodeBlocked)
		items, _ := p.Extra["items"].([]any)
		if len(items) != 1 || items[0].(map[string]any)["id"] != it.Item.ID {
			t.Fatalf("the refusal names %v", p.Extra["items"])
		}
		w.tick(w.impl, tk, it.Item.ID, "done", nil).WantStatus(t, http.StatusOK)
		w.move(w.impl, tk, "in-progress", nil)
		w.Check(t)
	})
}

// TestUnverifiedDoneBlocks (F2): the Basic seed's move into
// awaiting-approval counts a done item without evidence, or assumed, as
// open (no_open.items "unverified"), naming it; with evidence the move is
// made. Guard items_unverified.
func TestUnverifiedDoneBlocks(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket(w.impl, nil)
		w.walk(tk, "in-review")
		it := w.item(w.impl, tk, body{"text": "Run the soak"})
		w.tick(w.impl, tk, it.Item.ID, "done", nil).WantStatus(t, http.StatusOK)
		p := w.try(w.impl, tk, "awaiting-approval", nil).WantProblem(t, http.StatusConflict, problem.CodeBlocked)
		items, _ := p.Extra["items"].([]any)
		if len(items) != 1 || items[0].(map[string]any)["unverified"] != true {
			t.Fatalf("the refusal names %v (%s)", p.Extra["items"], p.Detail)
		}
		w.tick(w.impl, tk, it.Item.ID, "done", body{"fields": body{"confidence": "verified",
			"evidence": []any{body{"url": "https://ci.example.org/runs/2"}}}}).WantStatus(t, http.StatusOK)
		w.move(w.impl, tk, "awaiting-approval", nil)
		w.Check(t)
	})
}

// TestIdenticalItemReturned (F1): an open item whose text matches after
// folding case and spaces is returned with existing true, recording
// nothing. Guard item_identical.
func TestIdenticalItemReturned(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket(w.impl, nil)
		first := w.item(w.impl, tk, body{"text": "Add the  migration"})
		head := w.head(apitest.PA)
		again := w.item(w.rev, tk, body{"text": "add the migration "})
		if !again.Existing || again.Item.ID != first.Item.ID || w.head(apitest.PA) != head {
			t.Errorf("the identical item: %+v", again)
		}
		w.Check(t)
	})
}

// TestSimilarItemHint (F1): an item whose words overlap an open one's by
// 0.8 or more is added, and its acknowledgement names the other under
// similar. Guard item_similar.
func TestSimilarItemHint(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket(w.impl, nil)
		first := w.item(w.impl, tk, body{"text": "add the discount order migration for both engines"})
		similar := w.item(w.impl, tk, body{"text": "Add the discount order migration for both engines today"})
		if similar.Existing || len(similar.Similar) != 1 || similar.Similar[0] != first.Item.ID {
			t.Errorf("the similar item: %+v", similar)
		}
		unlike := w.item(w.impl, tk, body{"text": "Write the release notes"})
		if len(unlike.Similar) != 0 {
			t.Errorf("an unlike item names %v", unlike.Similar)
		}
		w.Check(t)
	})
}

// TestCloseDropsItems (F1): a ticket's close drops its open items in the
// same command ("ticket closed"), and its reopen restores those, and only
// those, that close dropped. Guard close_drops_items.
func TestCloseDropsItems(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket(w.impl, nil)
		a := w.item(w.impl, tk, body{"text": "First"})
		b := w.item(w.impl, tk, body{"text": "Second"})
		w.tick(w.impl, tk, b.Item.ID, "dropped", body{"reason": "Out of scope"}).WantStatus(t, http.StatusOK)
		out := w.move(w.lead, tk, "wont-fix", nil)
		if out.Items == nil || out.Items.Count != 1 {
			t.Errorf("the close's acknowledgement: %+v", out.Items)
		}
		if v := w.getItem(tk, a.Item.ID); v.State != "dropped" || v.DropReason != "ticket closed" {
			t.Fatalf("after the close: %+v", v)
		}
		w.move(w.lead, tk, "ready", body{"reason": "Wrong call"})
		if v := w.getItem(tk, a.Item.ID); v.State != "open" {
			t.Errorf("after the reopen: %+v", v)
		}
		if v := w.getItem(tk, b.Item.ID); v.State != "dropped" || v.DropReason != "Out of scope" {
			t.Errorf("an item dropped by hand came back: %+v", v)
		}
		w.Check(t)
	})
}

// TestItemsListAndLimit: item.list by position, filtered by owner (me, a
// role), and the 51st open item refused, 422 too_many_items. Guard
// too_many_items.
func TestItemsListAndLimit(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket(w.impl, nil)
		w.item(w.impl, tk, body{"text": "Mine"})
		w.item(w.impl, tk, body{"text": "The reviewers'", "owner": "role:reviewer", "position": 1})
		var out api.ItemListOut
		w.rev.CallQuery("item.list", apitest.P{"key": tk}, url.Values{"owner": {"me"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
		if len(out.Items) != 1 || out.Items[0].Owner != "role:reviewer" {
			t.Errorf("rev-1's items: %+v", out.Items)
		}
		w.lead.CallQuery("item.list", apitest.P{"key": tk}, nil, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
		if len(out.Items) != 2 || out.Items[0].Text != "The reviewers'" {
			t.Errorf("by position: %+v", out.Items)
		}
		for i := 2; i < api.ItemsOpenMax; i++ {
			w.item(w.impl, tk, body{"text": fmt.Sprintf("Item %d", i)})
		}
		w.addItem(w.impl, tk, body{"text": "One too many"}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTooManyItems)
		raw, _ := json.Marshal(out)
		if len(raw) == 0 {
			t.Fatal("no page")
		}
		w.Check(t)
	})
}
