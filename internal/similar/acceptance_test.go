package similar_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/similar"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestBurstReports (find-step plan, appendix C 1): five agents on five
// connections hit one failing test within 10 s, each filing it in words of
// its own with the test and the error. The result is one ticket: the other
// four are refused with possible_duplicate listing it, and each resend
// with duplicate_of adds its report to it, four ticket.report_added. The
// profiles equal their sources after. Keep: red with dup_lock_rescore off,
// when the creates ranked before the first commit are all filed.
func TestBurstReports(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		// The five creates rank before any of them takes the lock, as a
		// burst inside one ranking's time does: each waits before the lock
		// until all five have ranked, at most 5 s.
		var mu sync.Mutex
		ranked, all := 0, make(chan struct{})
		armed := true
		hooks := &core.Hooks{BeforeLock: func(op string) {
			mu.Lock()
			if op != "ticket.create" || !armed {
				mu.Unlock()
				return
			}
			if ranked++; ranked == 5 {
				armed = false
				close(all)
			}
			mu.Unlock()
			select {
			case <-all:
			case <-time.After(5 * time.Second):
			}
		}}
		x := newWorld(t, engine, apitest.WithHooks(hooks))
		ctx, st, ws := context.Background(), x.w.Store(), x.w.WS(apitest.PA)
		const sig, test = "AssertionError: total <n> != <n> | applyGiftCard totals.go", "TestCheckoutTotals"
		titles := []string{"Checkout total wrong with a gift card", "Gift card total assertion fails in checkout",
			"TestCheckoutTotals fails: total mismatch", "Order total off after applying a gift card", "Gift card checkout sums the wrong total"}
		agents := make([]*apitest.Client, len(titles))
		for i := range agents {
			agents[i] = x.w.Agent(fmt.Sprintf("impl-%d", i+1), fmt.Sprintf("box-%c", 'a'+i), "implementer")
		}
		body := func(i int) map[string]any {
			return map[string]any{"idempotency_key": fmt.Sprintf("burst:%d", i), "title": titles[i], "type": "bug",
				"summary": map[string]any{"goal": "The checkout total includes the gift card once."},
				"signals": map[string]any{"error": map[string]any{"signature": sig}, "tests": []any{test}}}
		}
		start := make(chan struct{})
		replies := make([]*apitest.Response, len(agents))
		var wg sync.WaitGroup
		for i, a := range agents {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				replies[i] = a.Call("ticket.create", apitest.P{"ws": apitest.PA}, body(i))
			}()
		}
		began := time.Now()
		close(start)
		wg.Wait()
		if took := time.Since(began); took > 10*time.Second {
			t.Fatalf("the burst took %s; want within 10 s", took)
		}
		filed, refused, lists := "", []int{}, map[int][]string{}
		for i, r := range replies {
			switch r.Status {
			case http.StatusCreated:
				var out api.TicketCreateOut
				r.JSON(t, &out)
				if filed != "" {
					t.Fatalf("%s and %s were both filed; want one ticket", filed, out.Ticket.Key)
				}
				filed = out.Ticket.Key
			default:
				r.WantProblem(t, http.StatusUnprocessableEntity, problem.CodePossibleDuplicate)
				var doc struct {
					Candidates []struct {
						Key string `json:"key"`
					} `json:"candidates"`
				}
				if err := json.Unmarshal(r.Body, &doc); err != nil {
					t.Fatal(err)
				}
				var keys []string
				for _, c := range doc.Candidates {
					keys = append(keys, c.Key)
				}
				refused = append(refused, i)
				lists[i] = keys
			}
		}
		if filed == "" || len(refused) != 4 {
			t.Fatalf("filed %q, refused %d; want one filed and four refused", filed, len(refused))
		}
		for _, i := range refused {
			if !slices.Equal(lists[i], []string{filed}) {
				t.Errorf("impl-%d's refusal lists %v; want only %s, the burst's ticket", i+1, lists[i], filed)
			}
		}
		for _, i := range refused {
			b := body(i)
			b["idempotency_key"], b["duplicate_of"] = fmt.Sprintf("burst:%d:report", i), filed
			var out api.TicketCreateOut
			agents[i].Call("ticket.create", apitest.P{"ws": apitest.PA}, b).WantStatus(t, http.StatusCreated).JSON(t, &out)
			if out.AddedTo != filed {
				t.Errorf("impl-%d's resend: added_to %q; want %s", i+1, out.AddedTo, filed)
			}
		}
		var tickets, reports int
		if err := st.R.QueryRowContext(ctx, "SELECT COUNT(*) FROM ticket WHERE workspace_id = ?", ws).Scan(&tickets); err != nil {
			t.Fatal(err)
		}
		if err := st.R.QueryRowContext(ctx, "SELECT COUNT(*) FROM event WHERE workspace_id = ? AND type = 'ticket.report_added'", ws).Scan(&reports); err != nil {
			t.Fatal(err)
		}
		if tickets != 1 || reports != 4 {
			t.Errorf("%d tickets and %d ticket.report_added; want one ticket and four reports added to it", tickets, reports)
		}
		if err := similar.Consistent(ctx, st.R, true); err != nil {
			t.Error(err)
		}
		x.w.Check(t)
	})
}

// TestFixedWithoutKnowing (find-step plan, appendix C 4): impl-1's
// hand-off of a ticket, touching checkout/totals.go, lists in related_open
// an open ticket filed on that path; impl-1 links that ticket fixed-by the
// first; the first reaches done, and lead's Check lists the fixed ticket,
// "<fixer> is done and may have fixed <ticket>", whose Close… (wont-fix,
// "Fixed by <fixer>") clears the row. Keep: red with check_fixed_by off.
func TestFixedWithoutKnowing(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		impl := x.w.Agent("impl-1", "box-a", "implementer")
		create := func(title, goal string, paths ...string) string {
			b := map[string]any{"idempotency_key": fmt.Sprintf("fixed:create:%d", len(paths)), "title": title, "type": "bug", "summary": map[string]any{"goal": goal}}
			if len(paths) > 0 {
				b["signals"] = map[string]any{"paths": paths}
			}
			var out api.TicketCreateOut
			x.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, b).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Ticket.Key
		}
		version := func(key string) int64 {
			var g api.TicketGetOut
			x.lead.Call("ticket.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &g)
			return g.Ticket.Version
		}
		fixer := create("Round each order line before the discount", "Every order line rounds once, before the discount.")
		fixed := create("Order total off by a cent with two discount codes", "Two discount codes leave the order total right.",
			"checkout/totals.go", "checkout/round.go")

		impl.Call("claim.take", apitest.P{"key": fixer}, map[string]any{}).WantSuccess(t)
		var h api.HandoffWriteOut
		impl.Call("handoff.write", apitest.P{"key": fixer}, map[string]any{"idempotency_key": "fixed:handoff", "stopped_at": "Lines round before the discount.",
			"work": map[string]any{"head": "9C41E7A0", "paths": []any{"checkout/totals.go", "checkout/round.go"}}, "release": true}).
			WantStatus(t, http.StatusCreated).JSON(t, &h)
		var listed []string
		if h.RelatedOpen != nil {
			for _, r := range h.RelatedOpen.Rows {
				listed = append(listed, r.Key)
			}
		}
		if !slices.Equal(listed, []string{fixed}) {
			t.Fatalf("the hand-off's related_open: %+v; want %s, filed on checkout/totals.go", h.RelatedOpen, fixed)
		}
		impl.Call("link.add", apitest.P{"key": fixed}, map[string]any{"idempotency_key": "fixed:link", "kind": "fixed-by", "target": fixer,
			"reason": "Rounding each line before the discount also fixes the cent on two codes."}).
			WantStatus(t, http.StatusCreated)

		for _, to := range []string{"ready", "in-progress", "in-review", "awaiting-approval", "approved", "done"} {
			b := map[string]any{"expected_version": version(fixer), "to": to}
			switch to {
			case "in-review":
				b["fields"] = map[string]any{"head_revision": "9c41e7a0", "verification": []any{map[string]any{"check": "unit tests", "result": "pass", "evidence": "run 12"}}}
			case "done":
				b["fields"] = map[string]any{"merged_revision": "d4e5f6a7"}
			}
			x.lead.Call("ticket.transition", apitest.P{"key": fixer}, b).WantStatus(t, http.StatusOK)
		}
		check := func() []api.CheckRow {
			t.Helper()
			var rows []api.CheckRow
			read := func(group string) []api.CheckRow {
				q := url.Values{"section": {api.SectionCheck}}
				if group != "" {
					q.Set("group", group)
				}
				var out api.NeedsGetOut
				x.lead.CallQuery("needs.get", nil, q, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
				var got []api.CheckRow
				for _, s := range out.Sections {
					if s.Section == api.SectionCheck {
						got = append(got, s.Checks...)
					}
				}
				return got
			}
			for _, r := range read("") {
				switch {
				case r.Source != "fixed_by":
				case r.Group != "":
					rows = append(rows, read(r.Group)...)
				default:
					rows = append(rows, r)
				}
			}
			return rows
		}
		rows := check()
		want := fmt.Sprintf("%s is done and may have fixed %s", fixer, fixed)
		if len(rows) != 1 || rows[0].Ticket != fixed || rows[0].Target != fixer || rows[0].What != want {
			t.Fatalf("lead's Check fixed_by rows: %+v; want one, %q, its ticket %s and target %s", rows, want, fixed, fixer)
		}
		x.lead.Call("ticket.transition", apitest.P{"key": fixed}, map[string]any{"expected_version": version(fixed), "to": "wont-fix",
			"fields": map[string]any{"wont_fix_reason": "Fixed by " + fixer}}).WantStatus(t, http.StatusOK)
		if rows := check(); len(rows) != 0 {
			t.Errorf("after the close, lead's Check fixed_by rows: %+v; want none", rows)
		}
		x.w.Check(t)
	})
}
