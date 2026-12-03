package similar_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/similar"
	"baton/internal/store"
	"baton/internal/testenv"
)

// vaultPanic is an error whose signature names the vault's till.
var vaultPanic = "panic: vault: till 12 short\n\ngoroutine 3 [running]:\nshop/vault.openTill(0x1)\n\tshop/vault/till.go:41 +0x1\n"

// TestSimilarRedacted (appendix B): redacting a ticket's title, goal and
// signals' path, test, commit and error, a hand-off's body and work path and a
// commit link's URL rebuilds the ticket's profile and signal rows in the
// redaction's command, so ticket.similar matches neither the words, nor
// the paths, nor the test, nor the commit, and the rows hold none of them;
// a value redacted, now the marker every value redacted alike shares,
// gives no row; and the copies two merges made of the rows, into one
// ticket and from it into another, are copied again from them. Guard
// similar_redact.
func TestSimilarRedacted(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		x := newWorld(t, engine)
		k := x.file(apitest.PA, filing{Title: "Obsidianfern receipts round down", Type: "bug", Goal: "Receipts round half up.",
			ErrorText: vaultPanic, Paths: []string{"shop/vault/till.go"}, Tests: []string{"TestVaultTill"}, Commits: []string{"4e1f0a2c9b"}})
		x.file(apitest.PA, filing{Title: "Invoice totals drift", Type: "bug", Goal: "Invoices add up."})
		intoKey := x.file(apitest.PA, filing{Title: "Ledger close posts twice", Type: "bug", Goal: "One post per close."})
		ontoKey := x.file(apitest.PA, filing{Title: "Stock counts lag a day", Type: "bug", Goal: "Counts are current."})
		id, into, onto := x.ticketID(k), x.ticketID(intoKey), x.ticketID(ontoKey)
		ctx, st, ws := context.Background(), x.w.Store(), x.w.WS(apitest.PA)
		call := func(op string, b map[string]any) {
			t.Helper()
			x.lead.Call(op, apitest.P{"key": k}, b).WantStatus(t, http.StatusCreated)
		}
		call("entry.append", map[string]any{"idempotency_key": "rd:handoff", "type": "handoff", "body": "Stopped.",
			"fields": map[string]any{"stopped_at": "Rounding found.", "work": map[string]any{"paths": []string{"shop/vault/keep.go"}}}})
		call("link.add", map[string]any{"idempotency_key": "rd:commit", "kind": "external", "url": "https://example.com/shop/commit/0b1d2e3f4a5/", "url_kind": "commit"})
		// The ticket merged into holds a path of its own, redacted first.
		x.lead.Call("entry.append", apitest.P{"key": intoKey}, map[string]any{"idempotency_key": "rd:into", "type": "handoff", "body": "Stopped.",
			"fields": map[string]any{"stopped_at": "Drawer found.", "work": map[string]any{"paths": []string{"shop/vault/drawer.go"}}}}).WantStatus(t, http.StatusCreated)
		var entryID, intoEntryID, linkID string
		for _, e := range []struct {
			ticket string
			to     *string
		}{{id, &entryID}, {into, &intoEntryID}} {
			if err := st.R.QueryRowContext(ctx, "SELECT id FROM entry WHERE workspace_id = ? AND type = 'handoff' AND ticket_id = ?", ws, e.ticket).Scan(e.to); err != nil {
				t.Fatal(err)
			}
		}
		if err := st.R.QueryRowContext(ctx, "SELECT id FROM link WHERE workspace_id = ? AND url_kind = 'commit'", ws).Scan(&linkID); err != nil {
			t.Fatal(err)
		}
		// Two merges' copies, as a merge writes them (source merge, the
		// duplicate's id): the ticket's rows into one ticket, and that
		// ticket's on into another.
		for _, m := range [][2]string{{id, into}, {into, onto}} {
			if _, err := st.W.ExecContext(ctx, `INSERT INTO ticket_signal (workspace_id, ticket_id, kind, value, source, source_id)
				SELECT workspace_id, ?, kind, value, 'merge', ? FROM ticket_signal WHERE workspace_id = ? AND ticket_id = ?`, m[1], m[0], ws, m[0]); err != nil {
				t.Fatal(err)
			}
		}
		_, fp := similar.Fingerprint(vaultPanic)
		held := func(ticketID string) int {
			t.Helper()
			var n int
			if err := st.R.QueryRowContext(ctx, `SELECT COUNT(*) FROM ticket_signal WHERE workspace_id = ? AND ticket_id = ? AND (kind = 'fp'
				OR LOWER(value) LIKE '%vault%' OR value LIKE '0b1d2e3%' OR value LIKE '4e1f0a2%' OR value LIKE 'redacted by %')`, ws, ticketID).Scan(&n); err != nil {
				t.Fatal(err)
			}
			return n
		}
		queries := map[string]map[string]any{"the title's word": {"text": "Obsidianfern"}, "the work path": {"paths": []string{"shop/vault/keep.go"}},
			"the signals' path": {"paths": []string{"shop/vault/till.go"}}, "the test": {"tests": []string{"TestVaultTill"}},
			"the commit": {"commits": []string{"0b1d2e3f4a5"}}, "the signals' commit": {"commits": []string{"4e1f0a2c9b"}}}
		for what, q := range queries {
			if got := keys(x.similar(apitest.PA, q).Rows); !strings.Contains(" "+got+" ", " "+k+" ") {
				t.Fatalf("before the redaction, %s matches %q; want %s", what, got, k)
			}
		}
		for _, h := range []string{id, into, onto} {
			if held(h) == 0 {
				t.Fatalf("before the redaction, ticket %s holds no row of the path, test, commit or error", h)
			}
		}
		var before string
		if err := st.R.QueryRowContext(ctx, "SELECT terms FROM ticket_profile WHERE workspace_id = ? AND ticket_id = ?", ws, id).Scan(&before); err != nil ||
			!strings.Contains(before, "receipts") || !strings.Contains(before, "stopped") {
			t.Fatalf("before the redaction, the profile's terms lack the goal's or the hand-off's words (%v): %.300s", err, before)
		}

		targets := []any{map[string]any{"object": "entry", "id": intoEntryID, "field": "fields.work.paths[0]"},
			map[string]any{"object": "ticket", "id": k, "field": "title"},
			map[string]any{"object": "summary", "id": k, "field": "goal"},
			map[string]any{"object": "entry", "id": entryID, "field": "body"},
			map[string]any{"object": "ticket", "id": k, "field": "signals.paths[0]"},
			map[string]any{"object": "ticket", "id": k, "field": "signals.tests[0]"},
			map[string]any{"object": "ticket", "id": k, "field": "signals.commits[0]"},
			map[string]any{"object": "ticket", "id": k, "field": "signals.error.signature"},
			map[string]any{"object": "entry", "id": entryID, "field": "fields.work.paths[0]"},
			map[string]any{"object": "link", "id": linkID, "field": "url"}}
		var plan api.RedactionPlanOut
		x.lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, map[string]any{"targets": targets}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		x.lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, map[string]any{"targets": targets, "reason": "a customer's name",
			"as_of_seq": plan.AsOfSeq}).WantStatus(t, http.StatusCreated)

		for what, q := range queries {
			got := " " + keys(x.similar(apitest.PA, q).Rows) + " "
			for _, key := range []string{k, intoKey, ontoKey} {
				if strings.Contains(got, " "+key+" ") {
					t.Errorf("after the redaction, %s still matches %s (%q)", what, key, got)
				}
			}
		}
		for _, h := range []string{id, into, onto} {
			if n := held(h); n != 0 {
				t.Errorf("ticket %s: %d signal rows still hold a path, test, commit or error redacted, or the marker (fingerprint %s)", h, n, fp)
			}
		}
		// The title, goal and hand-off body are now the marker, whose words
		// every text redacted alike shares (R440): none is a term.
		var terms string
		if err := st.R.QueryRowContext(ctx, "SELECT terms FROM ticket_profile WHERE workspace_id = ? AND ticket_id = ?", ws, id).Scan(&terms); err != nil ||
			strings.Contains(terms, "obsidianfern") || strings.Contains(terms, "redacted") || strings.Contains(terms, "customer") {
			t.Errorf("the profile's terms hold the redacted word or the marker's (%v): %.300s", err, terms)
		}
		if got := " " + keys(x.similar(apitest.PA, map[string]any{"text": "redacted a customer's name"}).Rows) + " "; strings.Contains(got, " "+k+" ") {
			t.Errorf("after the redaction, the marker's words match %s (%q)", k, got)
		}
		x.w.Check(t)
	})
}
