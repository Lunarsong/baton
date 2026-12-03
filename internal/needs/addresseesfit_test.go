package needs_test

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestRowFitCutsAddressees (R406): a decision asks ten roles and rae holds
// the last. Her needs.get row and her decision.list row each keep within
// their budget (420 and 400 bytes): the list is cut to the first it asks
// and hers, and the other eight are counted. With labels of 20 characters
// both rows keep the whole question; with labels at their longest (40
// characters) her needs.get row still does, while decision.list's last
// stage keeps hers alone, counting nine, and most of the question.
func TestRowFitCutsAddressees(t *testing.T) {
	for _, c := range []struct {
		name  string
		label int
		whole bool
	}{{"labels of 20", 20, true}, {"labels of 40", 40, false}} {
		t.Run(c.name, func(t *testing.T) { rowFitCutsAddressees(t, c.label, c.whole) })
	}
}

func rowFitCutsAddressees(t *testing.T, label int, whole bool) {
	const q = "With a discount code and a gift card, which applies first?"
	kept := func(s string) bool { return s != "" && (!whole || s == q) }
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		var roles, to []string
		for i := 0; i < 10; i++ {
			l := fmt.Sprintf("r%d%s", i, strings.Repeat("x", label-2))
			roles = append(roles, l)
			to = append(to, "role:"+l)
		}
		w.HumanWithRoles("omar", apitest.Member, roles[:9], apitest.PA)
		rae := w.HumanWithRoles("rae", apitest.Member, roles[9:], apitest.PA)
		w.impl.Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("raise"), "kind": "technical",
			"addressees": to, "question": q,
			"options": []any{body{"key": "A", "label": "Discount first", "explanation": "Code, then gift card.", "trade_off": "Matches the terms"},
				body{"key": "B", "label": "Gift card first", "explanation": "Gift card, then code.", "trade_off": "Simpler"}},
			"recommendation": body{"option": "A", "reason": "Matches the terms; smallest change."}}).WantStatus(t, http.StatusCreated)
		want := []string{to[0], to[9]}
		s := section(t, needs(t, rae, nil), api.SectionDecide)
		if len(s.Rows) != 1 {
			t.Fatalf("rae's Decide holds %d rows", len(s.Rows))
		}
		r := s.Rows[0]
		if n := core.EncodedLen(&r); n > api.OwedRowMax || r.What != q || !slices.Equal(r.Addressees, want) || r.AddresseesOmitted != 10-len(want) {
			t.Errorf("needs.get row: %d bytes (budget %d), what %q, addressees %v and %d more; want %v and %d more, the whole question",
				n, api.OwedRowMax, r.What, r.Addressees, r.AddresseesOmitted, want, 10-len(want))
		}
		if label == 40 {
			want = want[1:] // decision.list's last stage keeps hers alone
		}

		// Her decision.list row keeps her part whether or not she filters
		// on waiting_on.
		for _, v := range []url.Values{{"waiting_on": {"me"}}, nil} {
			var list api.DecisionListOut
			rae.CallQuery("decision.list", nil, v, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
			if len(list.Decisions) != 1 {
				t.Fatalf("rae's decision.list %v lists %d", v, len(list.Decisions))
			}
			d := list.Decisions[0]
			if n := core.EncodedLen(&d); n > api.DecisionRowMax || !kept(d.Question) || !slices.Equal(d.Addressees, want) || d.AddresseesOmitted != 10-len(want) {
				t.Errorf("decision.list %v row: %d bytes (budget %d), question %q, addressees %v and %d more; want %v and %d more, the whole question %v",
					v, n, api.DecisionRowMax, d.Question, d.Addressees, d.AddresseesOmitted, want, 10-len(want), whole)
			}
		}
	})
}
