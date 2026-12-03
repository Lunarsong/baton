package similar_test

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/similar"
	"baton/internal/store"
	"baton/internal/testenv"
)

// world is a ranking test's world: PA and PB, lead filing as a person.
type world struct {
	t    *testing.T
	w    *apitest.World
	lead *apitest.Client
}

func newWorld(t *testing.T, engine store.Engine, opts ...apitest.Option) *world {
	w := apitest.New(t, engine, opts...)
	return &world{t: t, w: w, lead: w.Lead()}
}

// file files a ticket in ws and returns its key.
func (x *world) file(ws string, f filing) string {
	x.t.Helper()
	var out api.TicketCreateOut
	body := f.body()
	x.lead.Call("ticket.create", apitest.P{"ws": ws}, body).WantStatus(x.t, 201).JSON(x.t, &out)
	// ticket.create stores no signals until 1c (R424): store them as it
	// will, so the rows Rebuild derives carry them.
	if sig, ok := body["signals"]; ok {
		b, _ := json.Marshal(sig)
		_, n, _ := strings.Cut(out.Ticket.Key, "-")
		if _, err := x.w.Store().W.ExecContext(context.Background(), "UPDATE ticket SET signals = ? WHERE workspace_id = ? AND number = ?",
			string(b), x.w.WS(ws), n); err != nil {
			x.t.Fatal(err)
		}
	}
	return out.Ticket.Key
}

// index builds the derived rows ticket.create does not write yet (1c).
func (x *world) index() {
	x.t.Helper()
	if _, err := similar.Rebuild(context.Background(), x.w.Store(), false); err != nil {
		x.t.Fatal(err)
	}
}

func (x *world) similar(ws string, q map[string]any) api.TicketSimilarOut {
	x.t.Helper()
	var out api.TicketSimilarOut
	x.lead.Call("ticket.similar", apitest.P{"ws": ws}, q).WantSuccess(x.t).JSON(x.t, &out)
	return out
}

func keys(rows []api.SimilarRow) string {
	var ks []string
	for _, r := range rows {
		ks = append(ks, r.Key)
	}
	return strings.Join(ks, " ")
}

var totalsPanic = "panic: checkout: total 1290 != 1310\n\ngoroutine 7 [running]:\nshop/checkout.applyGiftCard(0x1)\n\tshop/checkout/totals.go:88 +0x1\n"

// TestSimilarScope (appendix B): ticket.similar ranks its own workspace
// only, and its body is neither stored nor logged. Guards similar_scope,
// similar_not_logged.
func TestSimilarScope(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		var log strings.Builder
		x := newWorld(t, engine, apitest.WithLog(&log))
		f := filing{Title: "Gift card total wrong at checkout", Type: "bug", Goal: "The total is right with a gift card.",
			ErrorText: totalsPanic, Paths: []string{"checkout/totals.go"}}
		pa := x.file(apitest.PA, f)
		pb := x.file(apitest.PB, f)
		x.index()
		const marker = "zqxmarker4471 gift card total"
		out := x.similar(apitest.PA, map[string]any{"text": marker, "error": totalsPanic, "paths": []string{"checkout/totals.go"}})
		if got := keys(out.Rows); got != pa {
			t.Errorf("ticket.similar in PA lists %q; want only %s, never %s", got, pa, pb)
		}
		if strings.Contains(log.String(), "zqxmarker4471") {
			t.Errorf("the server's log holds ticket.similar's body")
		}
		for _, table := range []string{"event", "idempotency", "ticket_profile", "similar_pair"} {
			var n int
			if err := x.w.Store().R.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM "+table+" WHERE "+
				map[string]string{"event": "payload", "idempotency": "response_body", "ticket_profile": "terms", "similar_pair": "COALESCE(reason, '')"}[table]+
				" LIKE ?", "%zqxmarker4471%").Scan(&n); err != nil {
				t.Fatal(err)
			}
			if n > 0 {
				t.Errorf("%s stores ticket.similar's body", table)
			}
		}
	})
}

// TestSimilarParity (appendix B): one ranking on both engines, byte for
// byte: eight tickets alike in every word and signal tie, and the
// ranking orders them by number on each engine, as testdata/parity.json
// records; PB's two rankings after them pin the score's formula and its
// weights. Guard similar_parity.
func TestSimilarParity(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		x.file(apitest.PA, filing{Title: "Receipt PDF misses the footer", Type: "bug", Goal: "The footer prints.", Paths: []string{"receipts/pdf.go"}})
		for i := 0; i < 8; i++ {
			x.file(apitest.PA, filing{Title: "Gift card total wrong at checkout", Type: "bug", Goal: "The total is right with a gift card.",
				ErrorText: totalsPanic, Paths: []string{"checkout/totals.go", "checkout/giftcard.go"}, Tests: []string{"TestCheckoutTotals"}})
		}
		x.file(apitest.PA, filing{Title: "Checkout total rounding", Type: "bug", Goal: "Totals round half up.", Paths: []string{"checkout/round.go"}})
		// PB pins the score and its fixed weights (R433), in two rankings
		// recorded after PA's rows. Text alone: PB-1 holds the query's words
		// in its title where the query has them as its goal, so its L passes
		// 1 and its score lands between 70 and 100. Signals alone: each
		// other ticket shares one kind with the query and no word, so each
		// scores its weight: a fingerprint alone 60, two paths 40, a test 30,
		// a label 5.
		x.file(apitest.PB, filing{Title: "Webhook retries flood the delivery queue", Type: "bug", Goal: "Each hook backs off."})
		x.file(apitest.PB, filing{Title: "Ledger close posts twice", Type: "bug", Goal: "One post per close.", ErrorText: totalsPanic})
		x.file(apitest.PB, filing{Title: "Statement footer overlaps the amounts", Type: "bug", Goal: "The footer fits.",
			Paths: []string{"ledger/post.go", "ledger/close.go"}})
		x.file(apitest.PB, filing{Title: "Nightly export skips archived rows", Type: "bug", Goal: "Archived rows export.", Tests: []string{"TestLedgerClose"}})
		labelled := x.file(apitest.PB, filing{Title: "Currency symbol missing on invoices", Type: "bug", Goal: "Invoices show the symbol."})
		// PB's config declares no label: store the row ticket.update would.
		if _, err := x.w.Store().W.ExecContext(context.Background(), "INSERT INTO ticket_label (workspace_id, ticket_id, label) VALUES (?, ?, 'billing')",
			x.w.WS(apitest.PB), x.ticketID(labelled)); err != nil {
			t.Fatal(err)
		}
		x.index()
		out := x.similar(apitest.PA, map[string]any{"text": "Gift card total wrong at checkout\nThe total is right with a gift card.",
			"error": totalsPanic, "paths": []string{"checkout/totals.go"}, "state": "all", "limit": 20})
		text := x.similar(apitest.PB, map[string]any{"text": "\nWebhook retries flood the delivery queue", "state": "all", "limit": 20})
		signals := x.similar(apitest.PB, map[string]any{"error": totalsPanic, "tests": []string{"TestLedgerClose"},
			"paths": []string{"ledger/post.go", "ledger/close.go"}, "labels": []string{"billing"}, "state": "all", "limit": 20})
		got, _ := json.MarshalIndent(append(append(out.Rows, text.Rows...), signals.Rows...), "", " ")
		const golden = "testdata/parity.json"
		if os.Getenv("BATON_UPDATE_GOLDEN") == "1" {
			if err := os.WriteFile(golden, append(got, '\n'), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(golden)
		if err != nil {
			t.Fatal(err)
		}
		if string(append(got, '\n')) != string(want) {
			t.Errorf("the ranking differs from %s:\n%s", golden, got)
		}
	})
}

// TestIndexCatchUp (appendix B): the postings, once built, apply the
// profiles written above their mark before the next ranking. Guard
// index_catchup.
func TestIndexCatchUp(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		first := x.file(apitest.PA, filing{Title: "Export of orders drops the refunds", Type: "bug", Goal: "Refunds are exported."})
		x.index()
		q := map[string]any{"text": "Gift card balance negative after refund"}
		if out := x.similar(apitest.PA, q); strings.Contains(keys(out.Rows), first) && len(out.Rows) != 1 {
			t.Fatalf("before: %q", keys(out.Rows))
		}
		before := x.similar(apitest.PA, q).AsOfSeq
		// ticket.create writes its profile in the command; no Rebuild here,
		// which would drop the held postings and build them afresh, past the
		// catch-up this test pins.
		later := x.file(apitest.PA, filing{Title: "Gift card balance negative after refund", Type: "bug", Goal: "The balance never goes below zero."})
		out := x.similar(apitest.PA, q)
		if len(out.Rows) == 0 || out.Rows[0].Key != later {
			t.Errorf("after %s was filed and indexed, ticket.similar lists %q; want %s first", later, keys(out.Rows), later)
		}
		if out.AsOfSeq <= before {
			t.Errorf("as_of_seq stayed at %d", out.AsOfSeq)
		}
		if !similar.Held(x.w.Store(), x.w.WS(apitest.PA)) {
			t.Errorf("PA's postings are not held in memory")
		}
		if err := similar.Consistent(context.Background(), x.w.Store().R, true); err != nil {
			t.Error(err)
		}
	})
}

// TestIndexOverCap (appendix B): a workspace whose postings would pass the
// cap is scanned, never held, and ranks as a held one does. Guard
// index_cap.
func TestIndexOverCap(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		a := x.file(apitest.PA, filing{Title: "Gift card balance negative after refund", Type: "bug", Goal: "The balance never goes below zero."})
		x.file(apitest.PA, filing{Title: "Receipt PDF misses the footer", Type: "bug", Goal: "The footer prints."})
		x.index()
		q := map[string]any{"text": "gift card balance refund"}
		held := x.similar(apitest.PA, q)
		undo := similar.SetPostingsCap(1)
		defer undo()
		x.file(apitest.PA, filing{Title: "Shipping quote missing for islands", Type: "bug", Goal: "Islands get a quote."})
		x.index()
		scanned := x.similar(apitest.PA, q)
		if similar.Held(x.w.Store(), x.w.WS(apitest.PA)) {
			t.Errorf("PA's postings are held past the cap")
		}
		if len(scanned.Rows) == 0 || scanned.Rows[0].Key != a || len(held.Rows) == 0 || held.Rows[0].Key != a {
			t.Errorf("scanned, ticket.similar lists %+v; held, %+v", scanned.Rows, held.Rows)
		}
	})
}
