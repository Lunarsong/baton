package claim_test

import (
	"net/http"
	"net/url"
	"slices"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestHolderOwes (ruling 19, R275): an item owned by ticket:holder is the
// ticket's holder's while it holds the ticket: an Unblock row in its owed
// list, which needs.get reads, under its item.list?owner=me and in its
// digest's open items, and it may tick it, another agent may not; once the
// claim ends, no agent owes it. Guard item_holder.
func TestHolderOwes(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a := w.Agent("impl-1", "host-1", "implementer")
		other := w.Agent("impl-2", "host-2", "implementer")
		lead := w.Lead()
		key := newTicket(t, w, 1)
		add := func(n string) api.ItemAck {
			t.Helper()
			var out api.ItemAddOut
			lead.Call("item.add", apitest.P{"key": key}, body{"idempotency_key": "holder-item-" + n, "text": "Run the checkout suite " + n,
				"owner": "ticket:holder"}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Item
		}
		owes := func(c *apitest.Client) int {
			t.Helper()
			var out api.OwedListOut
			lead.CallQuery("owed.list", nil, url.Values{"dir": {"by"}, "party": {"actor:" + c.Handle}, "limit": {"200"}}, nil).
				WantStatus(t, http.StatusOK).JSON(t, &out)
			for _, r := range out.Rows {
				if r.Kind == "items" && r.Ticket == key {
					if r.Section != api.SectionUnblock {
						t.Errorf("%s's items row on %s is in %q, want %q", c.Handle, key, r.Section, api.SectionUnblock)
					}
					return r.Count
				}
			}
			return 0
		}
		mine := func(c *apitest.Client) []string {
			t.Helper()
			var out api.ItemListOut
			c.CallQuery("item.list", apitest.P{"key": key}, url.Values{"owner": {"me"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			var ids []string
			for _, it := range out.Items {
				ids = append(ids, it.ID)
			}
			return ids
		}
		first := add("1")
		if n := owes(a); n != 0 {
			t.Fatalf("before the claim impl-1 owes %d holder items on %s, want none", n, key)
		}
		take(a, key, nil).WantSuccess(t)
		if n := owes(a); n != 1 {
			t.Errorf("while impl-1 holds %s it owes %d holder items there, want 1", key, n)
		}
		if n := owes(other); n != 0 {
			t.Errorf("impl-2, which does not hold %s, owes %d holder items there", key, n)
		}
		if got := mine(a); !slices.Equal(got, []string{first.ID}) {
			t.Errorf("impl-1's item.list?owner=me on %s is %v, want [%s]", key, got, first.ID)
		}
		if got := mine(other); len(got) != 0 {
			t.Errorf("impl-2's item.list?owner=me on %s is %v, want none", key, got)
		}
		var d api.Digest
		a.Call("digest.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
		if d.MyOpenItems.Count != 1 {
			t.Errorf("impl-1's digest counts %d open items of its own, want the holder's 1", d.MyOpenItems.Count)
		}
		tick := func(c *apitest.Client, it api.ItemAck) *apitest.Response {
			return c.Call("item.update", apitest.P{"key": key, "id": it.ID}, body{"expected_version": it.Version, "state": "done"})
		}
		tick(other, first).WantProblem(t, http.StatusForbidden, problem.CodeNotItemOwner)
		tick(a, first).WantStatus(t, http.StatusOK)
		second := add("2")
		a.Call("claim.release", apitest.P{"key": key}, body{}).WantSuccess(t)
		if n := owes(a); n != 0 {
			t.Errorf("after the release impl-1 owes %d holder items on %s, want none", n, key)
		}
		if got := mine(a); len(got) != 0 {
			t.Errorf("after the release impl-1's item.list?owner=me on %s is %v, want none", key, got)
		}
		tick(a, second).WantProblem(t, http.StatusForbidden, problem.CodeNotItemOwner)
	})
}
