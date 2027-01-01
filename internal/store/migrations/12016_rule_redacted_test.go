package migrations_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/pressly/goose/v3"

	"baton/internal/store"
	"baton/internal/store/migrations"
	"baton/internal/testenv"
)

// A lint rule or allow entry edited after its workspace's latest redaction,
// under a build that owed nothing for it, may have left its old pattern in
// the database's files: the upgrade has that redaction cleared again. One
// edited before it, only added or only removed owes nothing, and neither does
// an older redaction.
func TestRuleEditsFromBeforeTheUpgrade(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		ctx := context.Background()
		st, err := store.Open(ctx, store.Options{Engine: eng, DSN: testenv.DSN(t, eng), SkipMigrate: true, NonDurable: true})
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		dialect := goose.DialectSQLite3
		if eng == store.Postgres {
			dialect = goose.DialectPostgres
		}
		p, err := goose.NewProvider(dialect, st.W.Raw(), migrations.SQL,
			goose.WithGoMigrations(migrations.Go(migrations.Engine(eng))...), goose.WithDisableGlobalRegistry(true))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.UpTo(ctx, 12015); err != nil {
			t.Fatal(err)
		}
		exec := func(q string, args ...any) {
			t.Helper()
			if _, err := st.W.ExecContext(ctx, q, args...); err != nil {
				t.Fatal(err)
			}
		}
		// Each workspace has one rule or allow entry, and redactions made at 100
		// and 200, all cleared at 300.
		for i, c := range []struct {
			table, state string
			version, at  int
		}{
			{"lint_rule", "active", 2, 250}, {"lint_rule", "removed", 3, 250}, {"lint_allow", "active", 2, 250},
			{"lint_rule", "active", 2, 150}, {"lint_rule", "active", 1, 250}, {"lint_rule", "removed", 2, 250}, {"lint_allow", "removed", 2, 250},
		} {
			ws := i + 1
			exec(`INSERT INTO workspace (id, key, name, config, created_at, created_by, updated_at, updated_by) VALUES (?, ?, 'Project', '{}', 0, 'system', 0, 'system')`, ws, fmt.Sprint("P", ws))
			exec(`INSERT INTO `+c.table+` (id, workspace_id, rule, kind, pattern, pattern_hash, reason, state, version, created_at, created_by, updated_at, updated_by)
				VALUES (?, ?, 'name', 'literal', 'larkspur', 'h', 'A name', ?, ?, 0, 'system', ?, 'system')`, fmt.Sprint("l", ws), ws, c.state, c.version, c.at)
			for seq, at := range map[int]int{1: 100, 2: 200} {
				exec(`INSERT INTO redaction (id, workspace_id, seq, targets, reason, marker, created_at, created_by, updated_at, updated_by, cleared_at)
					VALUES (?, ?, ?, '[]', 'a name', 'redacted', ?, 'system', ?, 'system', 300)`, fmt.Sprintf("rd%d-%d", ws, seq), ws, seq, at, at)
			}
		}
		if _, err := p.UpTo(ctx, 12016); err != nil {
			t.Fatal(err)
		}
		rows, err := st.R.QueryContext(ctx, "SELECT id FROM redaction WHERE cleared_at IS NULL ORDER BY id")
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var got []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				t.Fatal(err)
			}
			got = append(got, id)
		}
		if want := "[rd1-2 rd2-2 rd3-2]"; fmt.Sprint(got) != want {
			t.Errorf("owed a clear after the upgrade: %v, want %s", got, want)
		}
		rows.Close()
		// The pages then name the edit, not a redaction they said was cleared.
		var edits int
		if err := st.R.QueryRowContext(ctx, "SELECT COUNT(again_first) FROM redaction WHERE cleared_at IS NULL AND again_seq = again_first").Scan(&edits); err != nil || edits != len(got) {
			t.Errorf("%d of them count for an edit, want %d (%v)", edits, len(got), err)
		}
		if _, err := p.DownTo(ctx, 12015); err != nil {
			t.Fatal(err)
		}
	})
}
