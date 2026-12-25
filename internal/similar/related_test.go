package similar_test

import (
	"context"
	"encoding/json"
	"slices"
	"sync/atomic"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/similar"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestRelatedOpen (find-step plan, sections 2 and 6; appendix B; R447): a
// commit link lists, in its reply's related_open, the open tickets sharing
// a structural signal with the ticket at a possible score or more, most
// related first: never one matching on text alone, the ticket's child, a
// ticket linked to it, or a pair dismissed either way. Each row's title
// keeps 48 bytes and its why 32, within 512 bytes, and the listed keys are
// recorded as similar.related_shown, its first ticket the one that listed
// them. L is scored only for the candidates with the highest S, so past
// the cap a ticket whose text alone would lift it is not listed. Guards
// related_push_structural, related_dismissed and related_cap.
func TestRelatedOpen(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		paths := []string{"checkout/totals.go", "checkout/round.go"}
		title, goal := "Order total off by a cent with two discount codes", "Totals round each line once, before the discount."
		file := func(title, goal string, paths []string) string {
			return x.file(apitest.PA, filing{Title: title, Type: "bug", Goal: goal, Paths: paths})
		}
		own := file(title, goal, paths)
		long := file("Receipt header breaks when the store name is long and wraps across three lines", "The header wraps.", paths)
		tax := file("Tax line prints twice on the receipt", "One tax line.", paths)
		textOnly := file(title, goal, nil)
		onePath := file(title, goal, paths[:1])
		dismissedBy := file("Coupon field clears on reload", "It stays.", paths)
		dismissing := file("Gift card balance shown in cents", "It shows in dollars.", paths)
		child := file("Split the rounding helper out", "A helper of its own.", paths)
		linked := file("Rounding mode setting per store", "A setting.", paths)
		x.lead.Call("similar.dismiss", apitest.P{"key": own}, map[string]any{"other": dismissedBy, "reason": "Different screens."}).WantSuccess(t)
		x.lead.Call("similar.dismiss", apitest.P{"key": dismissing}, map[string]any{"other": own, "reason": "Different screens."}).WantSuccess(t)
		n := 0
		link := func(key string, b map[string]any) api.LinkAddOut {
			t.Helper()
			n++
			b["idempotency_key"] = "related:" + string(rune('a'+n))
			var out api.LinkAddOut
			x.lead.Call("link.add", apitest.P{"key": key}, b).WantStatus(t, 201).JSON(t, &out)
			return out
		}
		link(child, map[string]any{"kind": "child-of", "target": own})
		link(linked, map[string]any{"kind": "relates-to", "target": own})
		commit := func(sha string) *api.RelatedOpen {
			t.Helper()
			return link(own, map[string]any{"kind": "external", "url": "https://git.example.org/acme/shop/commit/" + sha, "url_kind": "commit"}).RelatedOpen
		}
		keys := func(r *api.RelatedOpen) []string {
			var out []string
			if r != nil {
				for _, row := range r.Rows {
					out = append(out, row.Key)
				}
			}
			return out
		}
		got := commit("abc1234def5678")
		if k := keys(got); len(k) != 3 || got.More != 0 || k[0] != onePath || !slices.Contains(k, long) || !slices.Contains(k, tax) {
			t.Fatalf("related_open: %+v; want %s first, then %s and %s, and none of %s (text alone), %s and %s (dismissed), %s (child), %s (linked)",
				got, onePath, long, tax, textOnly, dismissedBy, dismissing, child, linked)
		}
		b, _ := json.Marshal(got)
		for _, r := range got.Rows {
			if len(r.Title) > 48 || len(r.Why) > 32 || r.Why == "" {
				t.Errorf("row %+v: title %d bytes, why %d; want at most 48 and 32, a why", r, len(r.Title), len(r.Why))
			}
		}
		if len(b) > 512 {
			t.Errorf("related_open is %d bytes, past 512: %s", len(b), b)
		}
		ctx := context.Background()
		rows, err := x.w.Store().R.QueryContext(ctx, "SELECT ticket_ids, payload FROM event WHERE workspace_id = ? AND type = ? ORDER BY seq",
			x.w.WS(apitest.PA), similar.EventRelatedShown)
		if err != nil {
			t.Fatal(err)
		}
		var shown [][]string
		for rows.Next() {
			var ids, payload string
			if err := rows.Scan(&ids, &payload); err != nil {
				t.Fatal(err)
			}
			var tickets []string
			var p struct {
				RelatedShown []string `json:"related_shown"`
			}
			if json.Unmarshal([]byte(ids), &tickets) != nil || json.Unmarshal([]byte(payload), &p) != nil || len(tickets) == 0 || tickets[0] != x.ticketID(own) {
				t.Errorf("similar.related_shown: tickets %s, payload %s; want %s first", ids, payload, own)
			}
			shown = append(shown, p.RelatedShown)
		}
		rows.Close()
		if len(shown) != 1 || !slices.Equal(shown[0], keys(got)) {
			t.Errorf("similar.related_shown events: %v; want one listing %v", shown, keys(got))
		}
		// Past a cap of 2, the one-path ticket's S is the lowest, so its
		// text is not scored and it is not listed.
		restore := similar.SetRelatedCap(2)
		defer restore()
		if k := keys(commit("fed9876cba54321")); len(k) != 2 || slices.Contains(k, onePath) {
			t.Errorf("related_open with a cap of 2: %v; want %s and %s only", k, long, tax)
		}
		restore()
		x.w.Check(t)
	})
}

// TestRelatedRescore (R448): related_open is ranked before the command's
// lock and rescored under it, so a ticket linked to the ticket, a pair
// dismissed or a ticket closed between the ranking and the command is not
// listed, nor recorded as shown.
func TestRelatedRescore(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		paths := []string{"checkout/totals.go", "checkout/round.go"}
		file := func(title, goal string) string {
			return x.file(apitest.PA, filing{Title: title, Type: "bug", Goal: goal, Paths: paths})
		}
		own := file("Order total off by a cent with two discount codes", "Totals round each line once, before the discount.")
		kept := file("Tax line prints twice on the receipt", "One tax line.")
		dismissed := file("Coupon field clears on reload", "It stays.")
		linked := file("Rounding mode setting per store", "A setting.")
		closed := file("Receipt printer cuts the total line", "The total prints.")
		// Once: the close's own move ranks related_open too, and passes.
		var fired atomic.Bool
		defer similar.SetRelatedRanked(func() {
			if fired.CompareAndSwap(false, true) {
				x.lead.Call("similar.dismiss", apitest.P{"key": own}, map[string]any{"other": dismissed, "reason": "Different screens."}).WantSuccess(t)
				x.lead.Call("link.add", apitest.P{"key": linked}, map[string]any{"idempotency_key": "rescore:linked", "kind": "relates-to",
					"target": own}).WantStatus(t, 201)
				var g api.TicketGetOut
				x.lead.Call("ticket.get", apitest.P{"key": closed}, nil).WantSuccess(t).JSON(t, &g)
				x.lead.Call("ticket.transition", apitest.P{"key": closed}, map[string]any{"expected_version": g.Ticket.Version, "to": "wont-fix",
					"fields": map[string]any{"wont_fix_reason": "Printers are out of scope."}}).WantSuccess(t)
			}
		})()
		var out api.LinkAddOut
		x.lead.Call("link.add", apitest.P{"key": own}, map[string]any{"idempotency_key": "rescore:commit", "kind": "external",
			"url": "https://git.example.org/acme/shop/commit/abc1234def5678", "url_kind": "commit"}).WantStatus(t, 201).JSON(t, &out)
		var got []string
		if out.RelatedOpen != nil {
			for _, r := range out.RelatedOpen.Rows {
				got = append(got, r.Key)
			}
		}
		if !slices.Equal(got, []string{kept}) || out.RelatedOpen.More != 0 {
			t.Fatalf("related_open: %+v; want %s alone, not %s (dismissed after the ranking), %s (linked after it) or %s (closed after it)",
				out.RelatedOpen, kept, dismissed, linked, closed)
		}
		var payload string
		// The link's, the last: the close's own move recorded one before it.
		if err := x.w.Store().R.QueryRowContext(context.Background(), "SELECT payload FROM event WHERE workspace_id = ? AND type = ? ORDER BY seq DESC",
			x.w.WS(apitest.PA), similar.EventRelatedShown).Scan(&payload); err != nil {
			t.Fatal(err)
		}
		var p struct {
			RelatedShown []string `json:"related_shown"`
		}
		if json.Unmarshal([]byte(payload), &p) != nil || !slices.Equal(p.RelatedShown, []string{kept}) {
			t.Errorf("similar.related_shown payload %s; want %s alone", payload, kept)
		}
		x.w.Check(t)
	})
}

// TestRelatedHandoffOnce (R450): handoff.write with a move into review,
// done or closed lists related_open once, for its hand-off: the reply's
// rows, and one similar.related_shown naming them. Guard
// handoff_related_once.
func TestRelatedHandoffOnce(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		paths := []string{"checkout/totals.go", "checkout/round.go"}
		file := func(title, goal string) string {
			return x.file(apitest.PA, filing{Title: title, Type: "bug", Goal: goal, Paths: paths})
		}
		own := file("Order total off by a cent with two discount codes", "Totals round each line once, before the discount.")
		related := file("Tax line prints twice on the receipt", "One tax line.")
		var g api.TicketGetOut
		x.lead.Call("ticket.get", apitest.P{"key": own}, nil).WantStatus(t, 200).JSON(t, &g)
		var out api.HandoffWriteOut
		x.lead.Call("handoff.write", apitest.P{"key": own}, map[string]any{"idempotency_key": "once:handoff", "stopped_at": "Not worth fixing now.",
			"work":       map[string]any{"head": "9C41E7A0", "paths": paths},
			"transition": map[string]any{"expected_version": g.Ticket.Version, "to": "wont-fix", "fields": map[string]any{"wont_fix_reason": "Text receipts wait."}}}).
			WantStatus(t, 201).JSON(t, &out)
		var listed []string
		if out.RelatedOpen != nil {
			for _, r := range out.RelatedOpen.Rows {
				listed = append(listed, r.Key)
			}
		}
		if !slices.Equal(listed, []string{related}) {
			t.Fatalf("related_open: %+v; want %s", out.RelatedOpen, related)
		}
		rows, err := x.w.Store().R.QueryContext(context.Background(), "SELECT payload FROM event WHERE workspace_id = ? AND type = ? ORDER BY seq",
			x.w.WS(apitest.PA), similar.EventRelatedShown)
		if err != nil {
			t.Fatal(err)
		}
		var shown []string
		for rows.Next() {
			var payload string
			if err := rows.Scan(&payload); err != nil {
				t.Fatal(err)
			}
			shown = append(shown, payload)
		}
		rows.Close()
		var p struct {
			RelatedShown []string `json:"related_shown"`
		}
		if len(shown) != 1 || json.Unmarshal([]byte(shown[0]), &p) != nil || !slices.Equal(p.RelatedShown, listed) {
			t.Errorf("similar.related_shown events %v; want one, listing %v", shown, listed)
		}
		x.w.Check(t)
	})
}

// TestRelatedProjectMove (BAT-277): a project's move into a state the
// tickets' workflow does not have, Dropped here, lists the open tickets
// it may also settle, as a ticket's close does: the move is judged by the
// projects' workflow. Keep: red with the tickets' workflow read.
func TestRelatedProjectMove(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		paths := []string{"checkout/totals.go", "checkout/round.go"}
		project := x.file(apitest.PA, filing{Title: "Order totals right to the cent", Type: "arc", Goal: "Totals round each line once, before the discount.", Paths: paths})
		related := x.file(apitest.PA, filing{Title: "Tax line prints twice on the receipt", Type: "bug", Goal: "One tax line.", Paths: paths})
		x.index()
		var g api.TicketGetOut
		x.lead.Call("ticket.get", apitest.P{"key": project}, nil).WantStatus(t, 200).JSON(t, &g)
		var out api.TicketTransitionOut
		x.lead.Call("ticket.transition", apitest.P{"key": project}, map[string]any{"expected_version": g.Ticket.Version, "to": "dropped",
			"reason": "Not this quarter."}).WantStatus(t, 200).JSON(t, &out)
		if out.RelatedOpen == nil || len(out.RelatedOpen.Rows) != 1 || out.RelatedOpen.Rows[0].Key != related {
			t.Fatalf("related_open of the project's drop: %+v; want %s", out.RelatedOpen, related)
		}
		x.w.Check(t)
	})
}
