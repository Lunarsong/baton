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

// TestSearchTextUpgrade: on a database made before the migration, every
// ticket is named to be filled and no text is copied yet; the way back
// drops both tables, and the way up names the tickets again.
func TestSearchTextUpgrade(t *testing.T) {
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
		if _, err := p.UpTo(ctx, 12011); err != nil {
			t.Fatal(err)
		}
		if _, err := st.W.ExecContext(ctx, `INSERT INTO workspace (id, key, name, config, created_at, created_by, updated_at, updated_by)
			VALUES (1, 'PA', 'Project A', '{}', 0, 'system', 0, 'system')`); err != nil {
			t.Fatal(err)
		}
		for i := range 3 {
			if _, err := st.W.ExecContext(ctx, `INSERT INTO ticket (id, workspace_id, number, type, title, state, priority, fields, state_entered_at,
				updated_seq, state_entered_seq, version, created_at, created_by, updated_at, updated_by)
				VALUES (?, 1, ?, 'bug', 'A failure', 'ready', 'p2', '{}', 0, 1, 1, 1, 0, 'system', 0, 'system')`, fmt.Sprintf("t_%d", i), i+1); err != nil {
				t.Fatal(err)
			}
		}
		for range 2 {
			if _, err := p.UpTo(ctx, 12012); err != nil {
				t.Fatal(err)
			}
			var fill, text int
			if err := st.R.QueryRowContext(ctx, "SELECT (SELECT COUNT(*) FROM search_fill), (SELECT COUNT(*) FROM search_text)").Scan(&fill, &text); err != nil {
				t.Fatal(err)
			}
			if fill != 3 || text != 0 {
				t.Errorf("%d tickets to be filled, %d texts copied; want 3 and 0", fill, text)
			}
			if _, err := p.DownTo(ctx, 12011); err != nil {
				t.Fatal(err)
			}
		}
	})
}
