package apitest

import (
	"bytes"
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/redact"
	"baton/internal/store"
)

// The redactions that a database holds from an older build are cleared from
// its files once, after the first start of a build that does so, and so is
// one that a stop left (BAT-32). The copy made before migrating holds none of
// the old text: it is written from the rows. SQLite alone, whose files are
// Baton's.
func TestOldRedactionsClearedAfterAStart(t *testing.T) {
	ctx := context.Background()
	w := New(t, store.SQLite)
	dsn := w.Store().DSN()
	redacted := func(name string) {
		t.Helper()
		var tk api.TicketCreateOut
		w.Lead().Call("ticket.create", P{"ws": PA}, map[string]any{"title": name, "summary": map[string]any{"goal": strings.Repeat("Quillfeather pays. ", 15)}}).
			WantStatus(t, 201).JSON(t, &tk)
		targets := []any{map[string]any{"object": "summary", "id": tk.Ticket.Key, "field": "goal"}}
		var plan api.RedactionPlanOut
		w.Lead().Call("redaction.plan", P{"ws": PA}, map[string]any{"targets": targets}).WantStatus(t, 200).JSON(t, &plan)
		w.Lead().Call("redaction.apply", P{"ws": PA}, map[string]any{"reason": "a name", "idempotency_key": name,
			"targets": targets, "as_of_seq": plan.AsOfSeq}).WantStatus(t, 201)
	}
	number := func(q string) (n int) {
		t.Helper()
		if err := w.Store().R.QueryRowContext(ctx, q).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	const owed, clears = "SELECT COUNT(*) FROM redaction WHERE cleared_at IS NULL", "PRAGMA schema_version"
	holds := func(p string) bool {
		b, err := os.ReadFile(p)
		return err == nil && bytes.Contains(b, []byte("Quillfeather"))
	}
	// passes lets a minute pass and runs the job as often.
	passes := func() {
		t.Helper()
		for range 60 {
			w.Clock.Fake.Advance(time.Second)
			w.RunJob(t, redact.JobClear)
		}
	}
	redacted("Receipts")
	redacted("Refunds")
	w.Clock.Fake.Advance(6 * time.Hour)
	w.reopen(t, func() error {
		db, err := sql.Open("sqlite", dsn)
		if err != nil {
			return err
		}
		defer db.Close()
		// Every migration from 12014 on is undone, the newest first.
		for _, q := range []string{
			"DROP INDEX actor_made_for",
			"ALTER TABLE actor DROP COLUMN admin_made",
			"ALTER TABLE actor DROP COLUMN made_for",
			"DROP INDEX redaction_uncleared",
			"ALTER TABLE redaction DROP COLUMN cleared_at",
			"DELETE FROM goose_db_version WHERE version_id >= 12014",
		} {
			if _, err := db.Exec(q); err != nil {
				return err
			}
		}
		return nil
	})
	if n := number(owed); n != 2 || !holds(dsn) && !holds(dsn+"-wal") {
		t.Fatalf("after the upgrade %d redactions wait to be cleared, want 2, with their text in the files", n)
	}
	copies, err := filepath.Glob(filepath.Join(filepath.Dir(dsn), store.BackupDir, "*.db"))
	if err != nil || len(copies) != 1 || holds(copies[0]) {
		t.Errorf("the copies made before migrating: %v, %v; want one without the text", copies, err)
	}
	was := number(clears)
	passes()
	if n, c := number(owed), number(clears)-was; n != 0 || c != 1 || holds(dsn) || holds(dsn+"-wal") {
		t.Fatalf("a minute after the start: %d not cleared, %d clears, text in the file %v, in the log %v", n, c, holds(dsn), holds(dsn+"-wal"))
	}
	passes()
	if c := number(clears) - was; c != 1 {
		t.Errorf("%d clears, want the one", c)
	}

	redacted("Returns")
	w.reopen(t, func() error { return nil })
	if n := number(owed); n != 1 {
		t.Fatalf("a stop left %d to clear, want 1", n)
	}
	was = number(clears)
	passes()
	if n, c := number(owed), number(clears)-was; n != 0 || c != 1 || holds(dsn) || holds(dsn+"-wal") {
		t.Errorf("after the next start: %d not cleared, %d clears", n, c)
	}
}
