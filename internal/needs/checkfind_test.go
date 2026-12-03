package needs_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"sort"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/canon"
	"baton/internal/store"
	"baton/internal/testenv"
)

// findPath is Basic's forward path, and findEnter what a move into each
// state must carry.
var findPath = []string{"backlog", "ready", "in-progress", "in-review", "awaiting-approval", "approved", "done"}

func findEnter(to string) body {
	switch to {
	case "in-review":
		return body{"fields": body{"head_revision": "a1b2c3d", "verification": []any{body{"check": "unit tests", "result": "pass", "evidence": "run 12"}}}}
	case "done":
		return body{"fields": body{"merged_revision": "d4e5f6a7"}}
	}
	return nil
}

// checkRows lists c's Check rows, or one group's.
func checkRows(t *testing.T, c *apitest.Client, group string) []api.CheckRow {
	t.Helper()
	q := url.Values{"section": {api.SectionCheck}}
	if group != "" {
		q.Set("group", group)
	}
	var rows []api.CheckRow
	for _, s := range needs(t, c, q).Sections {
		if s.Section == api.SectionCheck {
			rows = append(rows, s.Checks...)
		}
	}
	return rows
}

// TestCheckFindGrouped (find-step plan, section 6; appendix B): in a
// person's Check, one agent's merges and unmerges are one line, "impl-1
// merged 2 tickets", and the tickets one done fixer may have fixed are
// one line, "PA-7 is done and may have fixed 2 tickets", naming the fixer
// in target; each line's group lists its rows. Guard check_find_grouped.
func TestCheckFindGrouped(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		ctx := context.Background()
		var raw string
		if err := w.Store().R.QueryRowContext(ctx, "SELECT config FROM workspace WHERE key = ?", apitest.PA).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		var cfg map[string]any
		if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
			t.Fatal(err)
		}
		cfg["similar"] = map[string]any{"agents_may_merge": true}
		if _, err := w.Store().W.ExecContext(ctx, "UPDATE workspace SET config = ?, config_version = config_version + 1 WHERE key = ?",
			string(canon.MustMarshal(cfg)), apitest.PA); err != nil {
			t.Fatal(err)
		}
		of := w.ticket(apitest.PA, "Receipt totals drop the gift card")
		dups := []string{w.ticket(apitest.PA, "Gift card missing from the printed total"), w.ticket(apitest.PA, "Printed receipt ignores the card balance")}
		for _, d := range dups {
			var g api.TicketGetOut
			w.lead.Call("ticket.get", apitest.P{"key": d}, nil).WantStatus(t, http.StatusOK).JSON(t, &g)
			w.impl.Call("ticket.mark_duplicate", apitest.P{"key": d}, body{"idempotency_key": w.key("merge"), "expected_version": g.Ticket.Version,
				"of": of, "reason": "Same failure as " + of}).WantStatus(t, http.StatusOK)
		}
		fixer := w.ticket(apitest.PA, "Round each line before the discount")
		fixed := []string{w.ticket(apitest.PA, "Totals off by a cent with two codes"), w.ticket(apitest.PA, "Refund amount differs from the charge")}
		for _, f := range fixed {
			w.lead.Call("link.add", apitest.P{"key": f}, body{"idempotency_key": w.key("fixed"), "kind": "fixed-by", "target": fixer}).
				WantStatus(t, http.StatusCreated)
		}
		for _, to := range findPath[1:] {
			w.move(w.lead, fixer, to, findEnter(to))
		}
		lines := map[string]api.CheckRow{}
		for _, r := range checkRows(t, w.lead, "") {
			if r.Source == "merged" || r.Source == "fixed_by" {
				if _, dup := lines[r.Source]; dup {
					t.Errorf("a second %s line: %+v; want one", r.Source, r)
				}
				lines[r.Source] = r
			}
		}
		for source, want := range map[string]struct {
			what, target string
			keys         []string
		}{
			"merged":   {"impl-1 merged 2 tickets", "", dups},
			"fixed_by": {fixer + " is done and may have fixed 2 tickets", fixer, fixed},
		} {
			l := lines[source]
			if l.Group == "" || l.Count != 2 || l.What != want.what || l.Target != want.target {
				t.Errorf("the %s line: %+v; want a group of 2, %q, target %q", source, l, want.what, want.target)
				continue
			}
			var got []string
			for _, m := range checkRows(t, w.lead, l.Group) {
				got = append(got, m.Ticket)
			}
			sort.Strings(got)
			keys := append([]string(nil), want.keys...)
			sort.Strings(keys)
			if len(got) != 2 || got[0] != keys[0] || got[1] != keys[1] {
				t.Errorf("the %s group's rows: %v; want %v", source, got, keys)
			}
		}
		w.Check(t)
	})
}
