package similar_test

import (
	"testing"

	"baton/internal/apitest"
	"baton/internal/similar"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestIndexCapTotal (plan section 3): the cap is the instance's. When a
// held workspace's postings grow by catch-up past it while another is
// held, the least recently used other goes. Guard index_cap.
func TestIndexCapTotal(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		x.file(apitest.PA, filing{Title: "Gift card balance negative after refund", Type: "bug", Goal: "The balance never goes below zero."})
		for _, ti := range []string{"Receipt PDF misses the footer on every page", "Webhook retries flood the delivery queue at night", "Invoice totals ignore the shipping discount codes"} {
			x.file(apitest.PB, filing{Title: ti, Type: "bug", Goal: "Customers see the right document and amounts again."})
		}
		x.index()
		q := map[string]any{"text": "gift card balance refund"}
		x.similar(apitest.PA, q)
		x.similar(apitest.PB, q)
		st, pa, pb := x.w.Store(), x.w.WS(apitest.PA), x.w.WS(apitest.PB)
		limit := similar.HeldBytes(st, pa) + similar.HeldBytes(st, pb) + 1
		defer similar.SetPostingsCap(limit)()
		// Its profile is written in the command; a Rebuild here would drop
		// both workspaces' postings, past the catch-up and the cap.
		x.file(apitest.PA, filing{Title: "Gift card refund rounding", Type: "bug", Goal: "Rounds."})
		x.similar(apitest.PA, q)
		if total := similar.HeldBytes(st, pa) + similar.HeldBytes(st, pb); !similar.Held(st, pa) || similar.Held(st, pb) || total > limit {
			t.Errorf("after PA's catch-up: PA held %v, PB held %v, %d bytes held of a %d-byte cap; want PA alone, within it",
				similar.Held(st, pa), similar.Held(st, pb), total, limit)
		}
	})
}
