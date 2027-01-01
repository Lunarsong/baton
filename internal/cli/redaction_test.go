package cli_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/app"
	"baton/internal/cli"
	"baton/internal/config"
	"baton/internal/redact"
	"baton/internal/store"
	"baton/internal/testenv"
)

// baton redaction clear, with the server stopped, clears the old text of
// redactions from the SQLite database's files: it says first what it needs,
// and then how many it cleared, in what time, and the size before and after.
// Beside a server, and while another program reads the database, it is
// refused with what to do, and nothing is said to be cleared; with nothing
// to clear it does nothing. It makes no database, and on PostgreSQL it says
// that it cannot.
func TestRedactionClear(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		var cfg config.Config
		w := apitest.New(t, eng, apitest.WithConfig(func(c *config.Config) { cfg = *c }))
		args := []string{"redaction", "clear", "--data", cfg.Data}
		if eng == store.Postgres {
			if r := run(t, append(args, "--database-url", cfg.DatabaseURL)...); r.code != cli.ExitRefused || !strings.Contains(r.stderr, "cannot clear them. Fix: ") {
				t.Fatalf("on PostgreSQL: exit %d: %s", r.code, r.stderr)
			}
			return
		}
		none := t.TempDir()
		if r := run(t, "redaction", "clear", "--data", none); r.code == 0 || !strings.Contains(r.stderr, "no database") {
			t.Fatalf("on an empty data directory: exit %d: %s", r.code, r.stderr)
		}
		if names, _ := os.ReadDir(none); len(names) != 0 {
			t.Fatalf("it made %d files in an empty data directory", len(names))
		}

		lead := w.Lead()
		var tk api.TicketCreateOut
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"title": "Receipts", "summary": map[string]any{"goal": strings.Repeat("Quillfeather pays. ", 15)}}).
			WantStatus(t, 201).JSON(t, &tk)
		targets := []any{map[string]any{"object": "summary", "id": tk.Ticket.Key, "field": "goal"}}
		var plan api.RedactionPlanOut
		lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, map[string]any{"targets": targets}).WantStatus(t, 200).JSON(t, &plan)
		lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, map[string]any{"reason": "a name", "idempotency_key": "x",
			"targets": targets, "as_of_seq": plan.AsOfSeq}).WantStatus(t, 201)
		if r := run(t, args...); r.code != cli.ExitRefused || !strings.Contains(r.stderr, "instance lock") || !strings.Contains(r.stderr, "Fix: stop the server") {
			t.Fatalf("beside a running server: exit %d: %s", r.code, r.stderr)
		}
		if err := w.App.Close(); err != nil {
			t.Fatal(err)
		}
		held := func() bool {
			t.Helper()
			for _, p := range []string{cfg.DSN(), cfg.DSN() + "-wal"} {
				if b, err := os.ReadFile(p); err == nil && bytes.Contains(b, []byte("Quillfeather")) {
					return true
				}
			}
			return false
		}
		if !held() {
			t.Fatal("the files do not hold the text before the clear: this shows nothing")
		}

		ctx := context.Background()
		ro, err := app.OpenStoreReadOnly(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer ro.Close()
		tx, err := ro.R.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		owed := func(q store.Queryer) (n int) {
			t.Helper()
			if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM redaction WHERE cleared_at IS NULL").Scan(&n); err != nil {
				t.Fatal(err)
			}
			return n
		}
		if owed(tx) != 1 {
			t.Fatal("no redaction waits to be cleared")
		}
		if r := run(t, args...); r.code != cli.ExitRefused || r.stdout != "" || !strings.Contains(r.stderr, "Fix: end that program") {
			t.Errorf("beside a program that reads: exit %d: %s%s", r.code, r.stdout, r.stderr)
		}
		if owed(ro.R) != 1 {
			t.Error("beside a program that reads, the redaction is said to be cleared")
		}
		tx.Rollback()

		r := mustRun(t, append(args, "--json=false")...)
		if !strings.HasPrefix(r.stdout, "cleared the old text of 1 redaction in ") || !strings.Contains(r.stdout, "; the database was ") {
			t.Errorf("as text: %q", r.stdout)
		}
		if !strings.HasPrefix(r.stderr, "clearing the old text of 1 redaction from the database, ") || !strings.Contains(r.stderr, " free in "+filepath.Clean(cfg.Data)+" and ") {
			t.Errorf("what it needs: %q", r.stderr)
		}
		if held() || owed(ro.R) != 0 {
			t.Errorf("after the clear: text in the files %v, %d not cleared", held(), owed(ro.R))
		}
		if r := mustRun(t, append(args, "--json=false")...); !strings.HasPrefix(r.stdout, "nothing to clear") || r.stderr != "" {
			t.Errorf("a second time: %q %q", r.stdout, r.stderr)
		}
		var res app.RedactionClearResult
		decode(t, mustRun(t, append(args, "--json")...).stdout, &res)
		if res.Redactions != 0 || res.Size == 0 || res.Size != res.SizeBefore {
			t.Errorf("--json: %+v", res)
		}
	})
}

// The command covers the old pattern of a lint rule edited after the
// redaction that named it was cleared: that redaction counts again.
func TestRedactionClearAfterARuleEdit(t *testing.T) {
	t.Run(string(store.SQLite), func(t *testing.T) {
		var cfg config.Config
		w := apitest.New(t, store.SQLite, apitest.WithConfig(func(c *config.Config) { cfg = *c }))
		w.Store().SetClearLimits(store.ClearLimits{Hold: 5 * time.Minute})
		lead := w.Lead()
		at := apitest.P{"ws": apitest.PA}
		var tk api.TicketCreateOut
		lead.Call("ticket.create", at, map[string]any{"title": "Receipts", "summary": map[string]any{"goal": "Quillfeather pays."}}).WantStatus(t, 201).JSON(t, &tk)
		rules := make([]api.LintRuleAddOut, 8)
		for i := range rules {
			lead.Call("lint_rule.add", at, map[string]any{"rule": fmt.Sprint("name-", i), "kind": "literal", "pattern": "Quillfeather" + strings.Repeat(" and sons", i*3),
				"reason": "A name", "idempotency_key": fmt.Sprint("r", i)}).WantStatus(t, 201).JSON(t, &rules[i])
		}
		targets := []any{map[string]any{"object": "summary", "id": tk.Ticket.Key, "field": "goal"}}
		var plan api.RedactionPlanOut
		lead.Call("redaction.plan", at, map[string]any{"targets": targets}).WantStatus(t, 200).JSON(t, &plan)
		lead.Call("redaction.apply", at, map[string]any{"reason": "a name", "idempotency_key": "x", "targets": targets, "as_of_seq": plan.AsOfSeq}).WantStatus(t, 201)
		w.Clock.Advance(time.Hour)
		w.RunJob(t, redact.JobClear)
		for i, r := range rules {
			lead.Call("lint_rule.update", apitest.P{"ws": apitest.PA, "id": r.Rule.ID}, map[string]any{"pattern": fmt.Sprint("larkspur", i), "reason": "Another", "expected_version": 1}).WantStatus(t, 200)
		}
		if err := w.App.Close(); err != nil {
			t.Fatal(err)
		}
		held := func() bool {
			for _, p := range []string{cfg.DSN(), cfg.DSN() + "-wal"} {
				if b, err := os.ReadFile(p); err == nil && bytes.Contains(b, []byte("Quillfeather")) {
					return true
				}
			}
			return false
		}
		if !held() {
			t.Fatal("the files do not hold an old pattern before the clear: this shows nothing")
		}
		args := []string{"redaction", "clear", "--data", cfg.Data, "--json=false"}
		if r := mustRun(t, args...); !strings.HasPrefix(r.stdout, "cleared the old text of edited lint rules or allowed texts in ") || !strings.HasPrefix(r.stderr, "clearing the old text of edited lint rules or allowed texts from the database, ") || held() {
			t.Errorf("after the edits: %q, %q; an old pattern in the files: %v", r.stderr, r.stdout, held())
		}
		if r := mustRun(t, args...); !strings.HasPrefix(r.stdout, "nothing to clear") {
			t.Errorf("a second time: %q", r.stdout)
		}
	})
}
