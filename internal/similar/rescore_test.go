package similar_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/similar"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestRescoreListedChanged (R454): Rescore re-reads what changed under
// the ranking. Three tickets Rank listed below their later scores gain
// the fingerprint, a fourth closes and a fifth is merged; the rows
// Rescore gives are Rank's at the head: the three rescored, the closed
// one with its state now, the merged one gone.
func TestRescoreListedChanged(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		titles := []string{"Gift card total wrong after a refund", "Gift card total rounds wrong", "Checkout total wrong with a gift card",
			"Gift card total wrong on the receipt", "Gift card total wrong for staff"}
		var ids []string
		for _, ti := range titles {
			ids = append(ids, x.file(apitest.PA, filing{Title: ti, Type: "bug", Goal: "The total is right."}))
		}
		closed, merged := ids[3], ids[4]
		ctx, st, ws := context.Background(), x.w.Store(), x.w.WS(apitest.PA)
		in := api.SimilarQuery{Text: "Gift card total wrong at checkout", Error: totalsPanic, State: "all", Limit: 20}
		rows, asOf, err := similar.Rank(ctx, st.R, ws, in)
		if err != nil {
			t.Fatal(err)
		}
		for _, k := range ids {
			if score(rows, k) == 0 {
				t.Fatalf("Rank lists %+v; want each of %v", rows, ids)
			}
		}
		version := func(k string) int64 {
			var g api.TicketGetOut
			x.lead.Call("ticket.get", apitest.P{"key": k}, nil).WantSuccess(t).JSON(t, &g)
			return g.Ticket.Version
		}
		sig, fp := similar.Fingerprint(totalsPanic)
		for _, k := range ids[:3] {
			x.lead.Call("ticket.update", apitest.P{"key": k}, map[string]any{"expected_version": version(k),
				"signals": map[string]any{"error": map[string]any{"signature": sig, "fingerprint": fp}}}).WantSuccess(t)
		}
		x.lead.Call("ticket.transition", apitest.P{"key": closed}, map[string]any{"expected_version": version(closed), "to": "wont-fix",
			"fields": map[string]any{"wont_fix_reason": "Receipts are out of scope."}}).WantSuccess(t)
		x.lead.Call("ticket.mark_duplicate", apitest.P{"key": merged}, map[string]any{"idempotency_key": "rescore:merge",
			"expected_version": version(merged), "of": ids[2], "reason": "One report."}).WantSuccess(t)
		got, err := similar.Rescore(&core.Cmd{Ctx: ctx, Q: st.R, WS: ws}, in, rows, asOf)
		if err != nil {
			t.Fatal(err)
		}
		fresh, _, err := similar.Rank(ctx, st.R, ws, in)
		if err != nil {
			t.Fatal(err)
		}
		if score(rows, ids[0]) >= score(fresh, ids[0]) {
			t.Fatalf("%s: listed at %d, %d after the fingerprint; want it raised", ids[0], score(rows, ids[0]), score(fresh, ids[0]))
		}
		want := map[string]api.SimilarRow{}
		for _, r := range fresh {
			want[r.Key] = r
		}
		for _, r := range got {
			w, ok := want[r.Key]
			if !ok || r.Score != w.Score || r.State != w.State || r.ClosedAs != w.ClosedAs {
				t.Errorf("Rescore lists %s at %d, state %q, closed_as %q; Rank at the head gives %+v (listed %v)", r.Key, r.Score, r.State, r.ClosedAs, w, ok)
			}
			delete(want, r.Key)
			if r.Key == merged {
				t.Errorf("Rescore lists %s, merged into %s since the ranking", merged, ids[2])
			}
		}
		for k := range want {
			t.Errorf("Rescore leaves out %s, which Rank at the head lists", k)
		}
	})
}

// TestRescoreOnlyWrittenSince (R456): Rescore ranks only the tickets
// written since the ranking. Two tickets share the query's error and
// paths and Rank lists one; a ticket filed since shares nothing, so the
// re-score adds no row: the other sharer was not written since.
func TestRescoreOnlyWrittenSince(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		paths := []string{"checkout/totals.go", "checkout/giftcard.go"}
		x.file(apitest.PA, filing{Title: "Ledger close posts twice", Type: "bug", Goal: "One post per close.", ErrorText: totalsPanic, Paths: paths})
		x.file(apitest.PA, filing{Title: "Gift card total wrong at checkout", Type: "bug", Goal: "The total is right.", ErrorText: totalsPanic, Paths: paths})
		x.index()
		ctx, st, ws := context.Background(), x.w.Store(), x.w.WS(apitest.PA)
		in := api.SimilarQuery{Text: "Gift card total wrong at checkout", Error: totalsPanic, Paths: paths, Limit: 1}
		rows, asOf, err := similar.Rank(ctx, st.R, ws, in)
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != 1 {
			t.Fatalf("Rank lists %+v; want one row", rows)
		}
		// Filed since, with no rebuild: a rebuild writes every profile.
		x.file(apitest.PA, filing{Title: "Shipping quote missing for islands", Type: "bug", Goal: "Islands get a quote."})
		got, err := similar.Rescore(&core.Cmd{Ctx: ctx, Q: st.R, WS: ws}, in, rows, asOf)
		if err != nil {
			t.Fatal(err)
		}
		if keys(got) != keys(rows) {
			t.Errorf("Rescore lists %q; want Rank's %q, since nothing written since ranks", keys(got), keys(rows))
		}
	})
}

// TestCacheKeepRace (R454): two workspaces ranked at once, each catching
// up, while keep weighs the other's postings. Its check is the race
// detector's: run with -race.
func TestCacheKeepRace(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		ctx, st := context.Background(), x.w.Store()
		pa, pb := x.w.WS(apitest.PA), x.w.WS(apitest.PB)
		in := api.SimilarQuery{Text: "gift card balance refund"}
		for i := 0; i < 12; i++ {
			x.file(apitest.PA, filing{Title: fmt.Sprintf("Gift card balance wrong on refund %d", i), Type: "bug", Goal: "Right balance."})
			x.file(apitest.PB, filing{Title: fmt.Sprintf("Receipt footer missing on page %d", i), Type: "bug", Goal: "The footer prints."})
			var wg sync.WaitGroup
			for _, ws := range []int64{pa, pb, pa, pb} {
				wg.Add(1)
				go func(ws int64) {
					defer wg.Done()
					if _, _, err := similar.Rank(ctx, st.R, ws, in); err != nil {
						t.Error(err)
					}
				}(ws)
			}
			wg.Wait()
		}
	})
}

// failSecond fails its second QueryRowContext, as a store error would.
type failSecond struct {
	store.Queryer
	n int
}

func (f *failSecond) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	if f.n++; f.n == 2 {
		c, cancel := context.WithCancel(ctx)
		cancel()
		ctx = c
	}
	return f.Queryer.QueryRowContext(ctx, query, args...)
}

// TestReportRedacted (R446): redacting a report's note drops the signal
// rows it carried, so ticket.similar on the report's path no longer lists
// the ticket the report went to. Guard similar_redact.
func TestReportRedacted(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		target := x.file(apitest.PA, filing{Title: "Ledger close posts twice", Type: "bug", Goal: "One post per close."})
		const path = "shop/ledger/close.go"
		var out api.TicketCreateOut
		x.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "rr:report", "title": "Close posts the day twice",
			"summary": map[string]any{"goal": "One post a day."}, "duplicate_of": target, "signals": map[string]any{"paths": []string{path}}}).
			WantStatus(t, http.StatusCreated).JSON(t, &out)
		if out.AddedTo != target {
			t.Fatalf("the create added its report to %q; want %s", out.AddedTo, target)
		}
		ctx, st, ws := context.Background(), x.w.Store(), x.w.WS(apitest.PA)
		var note string
		if err := st.R.QueryRowContext(ctx, "SELECT source_id FROM ticket_signal WHERE workspace_id = ? AND ticket_id = ? AND source = ? AND value = ?",
			ws, x.ticketID(target), api.SignalFromEntry, path).Scan(&note); err != nil {
			t.Fatalf("the report's path row: %v", err)
		}
		onPath := func() bool {
			return strings.Contains(" "+keys(x.similar(apitest.PA, map[string]any{"paths": []string{path}}).Rows)+" ", " "+target+" ")
		}
		if !onPath() {
			t.Fatalf("before the redaction, ticket.similar on %s does not list %s", path, target)
		}
		targets := []any{map[string]any{"object": "entry", "id": note, "field": "body"}}
		var plan api.RedactionPlanOut
		x.lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, map[string]any{"targets": targets}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		x.lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, map[string]any{"targets": targets, "reason": "a customer's name",
			"as_of_seq": plan.AsOfSeq}).WantStatus(t, http.StatusCreated)
		if onPath() {
			t.Errorf("after the note's redaction, ticket.similar on %s still lists %s", path, target)
		}
		var n int
		if err := st.R.QueryRowContext(ctx, "SELECT COUNT(*) FROM ticket_signal WHERE workspace_id = ? AND source = ? AND source_id = ?",
			ws, api.SignalFromEntry, note).Scan(&n); err != nil || n != 0 {
			t.Errorf("%d signal rows still come from the redacted note (%v); want none", n, err)
		}
	})
}

// TestDismissStoreError (R454): similar.dismiss reports a store error
// reading the other ticket as that error, not as invalid_reference.
func TestDismissStoreError(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		a := x.file(apitest.PA, filing{Title: "Coupon field clears on reload", Type: "bug", Goal: "It stays."})
		b := x.file(apitest.PA, filing{Title: "Tax line prints twice", Type: "bug", Goal: "One tax line."})
		in := &api.SimilarDismissIn{Key: a}
		in.Body.Other = b
		c := &core.Cmd{Ctx: context.Background(), Q: &failSecond{Queryer: x.w.Store().R}, WS: x.w.WS(apitest.PA)}
		_, err := similar.Dismiss(c, in, nil)
		if p := problem.As(err); p != nil || !errors.Is(err, context.Canceled) {
			t.Errorf("dismiss with the other ticket's read failing returns %v (problem %+v); want the store's error", err, p)
		}
	})
}
