package cli_test

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/app"
	"baton/internal/cli"
	"baton/internal/config"
	"baton/internal/similar"
	"baton/internal/store"
	"baton/internal/testenv"
)

// baton similar rebuild, offline beside the data directory as migrate
// runs, rewrites every ticket's profile and field-sourced signal rows from
// their sources, as the commands write them (find-step plan, section 3 and
// appendix B): a missing, a stale and an extra row all come out as
// similar.Consistent derives them, each profile at its workspace's head,
// and no event is written (I1). Beside a running server it is refused on
// the instance lock, with the fix. Guard similar_rebuild.
func TestSimilarRebuild(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		if eng == store.SQLite {
			empty := t.TempDir()
			if r := run(t, "similar", "rebuild", "--data", empty); r.code == 0 || !strings.Contains(r.stderr, "no database") {
				t.Fatalf("on an empty data directory: exit %d: %s", r.code, r.stderr)
			}
			if names, _ := os.ReadDir(empty); len(names) != 0 {
				t.Fatalf("rebuild made %d files in an empty data directory", len(names))
			}
		}
		var cfg config.Config
		w := apitest.New(t, eng, apitest.WithConfig(func(c *config.Config) { cfg = *c }))
		args := []string{"similar", "rebuild", "--data", cfg.Data}
		if eng == store.Postgres {
			args = append(args, "--database-url", cfg.DatabaseURL)
		}
		ctx, st, lead := context.Background(), w.Store(), w.Lead()
		exec := func(q string, a ...any) {
			t.Helper()
			if _, err := st.W.ExecContext(ctx, q, a...); err != nil {
				t.Fatal(err)
			}
		}
		// file files a ticket. ticket.create does not store signals (R424),
		// so they are stored as the body gives them.
		file := func(ws string, body map[string]any) string {
			t.Helper()
			var out api.TicketCreateOut
			lead.Call("ticket.create", apitest.P{"ws": ws}, body).WantStatus(t, 201).JSON(t, &out)
			var id string
			if err := st.R.QueryRowContext(ctx, "SELECT id FROM ticket WHERE workspace_id = ? AND number = ?",
				w.WS(ws), strings.SplitN(out.Ticket.Key, "-", 2)[1]).Scan(&id); err != nil {
				t.Fatal(err)
			}
			if s, ok := body["signals"]; ok {
				b, _ := json.Marshal(s)
				exec("UPDATE ticket SET signals = ? WHERE id = ?", string(b), id)
			}
			return id
		}
		missing := file(apitest.PA, map[string]any{"title": "Gift card total panics at checkout", "type": "bug", "labels": []string{"checkout"},
			"summary": map[string]any{"goal": "The total is right with a gift card."},
			"signals": map[string]any{"paths": []string{"checkout/totals.go"}, "tests": []string{"TestGiftCardTotal/zero"}, "commits": []string{"0123456789abcdef"}}})
		lead.Call("entry.append", apitest.P{"key": apitest.PA + "-1"}, map[string]any{"type": "note", "body": "The panic follows a zero balance card."}).WantStatus(t, 201)
		stale := file(apitest.PA, map[string]any{"title": "Discount code ignored on reorder", "type": "bug",
			"signals": map[string]any{"paths": []string{"orders/reorder.go"}}})
		file(apitest.PB, map[string]any{"title": "Ledger close posts twice", "type": "bug", "summary": map[string]any{"goal": "One post per close."}})

		// Whatever the commands wrote: one ticket's rows are lost, another's
		// are stale, with a field row its sources no longer give.
		exec("DELETE FROM ticket_profile WHERE ticket_id = ?", missing)
		exec("DELETE FROM ticket_signal WHERE ticket_id = ? AND source = 'field'", missing)
		exec("DELETE FROM ticket_profile WHERE ticket_id = ?", stale)
		exec("INSERT INTO ticket_profile (workspace_id, ticket_id, terms, term_count, updated_seq) VALUES (?, ?, ?, 2, 1)",
			w.WS(apitest.PA), stale, "title\treorder stale\n")
		exec(`INSERT INTO ticket_signal (workspace_id, ticket_id, kind, value, source, source_id) VALUES (?, ?, 'path', 'orders/gone.go', 'field', ?)`,
			w.WS(apitest.PA), stale, stale)
		if err := similar.Consistent(ctx, st.R, true); err == nil {
			t.Fatal("the lost and stale rows are consistent before the rebuild")
		}
		var events int
		if err := st.R.QueryRowContext(ctx, "SELECT COUNT(*) FROM event").Scan(&events); err != nil {
			t.Fatal(err)
		}

		// Beside the running server, which holds the instance lock.
		if r := run(t, args...); r.code != cli.ExitRefused || !strings.Contains(r.stderr, "instance lock") || !strings.Contains(r.stderr, "Fix: stop the server") {
			t.Fatalf("beside a running server: exit %d: %s", r.code, r.stderr)
		}
		if err := w.App.Close(); err != nil {
			t.Fatal(err)
		}

		if r := mustRun(t, append(args, "--json=false")...); r.stdout != "rebuilt the profile and signal rows of 3 tickets\n" {
			t.Errorf("as text: %q", r.stdout)
		}
		var res struct {
			Tickets int `json:"tickets"`
		}
		decode(t, mustRun(t, append(args, "--json")...).stdout, &res)
		if res.Tickets != 3 {
			t.Errorf("--json: %d tickets rebuilt; want 3", res.Tickets)
		}

		ro, err := app.OpenStoreReadOnly(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer ro.Close()
		if err := similar.Consistent(ctx, ro.R, true); err != nil {
			t.Fatalf("after the rebuild: %v", err)
		}
		var profiles, behind, after int
		if err := ro.R.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(CASE WHEN p.updated_seq <> w.event_seq THEN 1 ELSE 0 END), 0)
			FROM ticket_profile p JOIN workspace w ON w.id = p.workspace_id`).Scan(&profiles, &behind); err != nil {
			t.Fatal(err)
		}
		if profiles != 3 || behind != 0 {
			t.Fatalf("%d profiles, %d of them not at their workspace's head; want 3 and 0", profiles, behind)
		}
		if err := ro.R.QueryRowContext(ctx, "SELECT COUNT(*) FROM event").Scan(&after); err != nil {
			t.Fatal(err)
		}
		if after != events {
			t.Fatalf("the rebuild wrote %d events", after-events)
		}
	})
}
