package migrations_test

import (
	"context"
	"testing"

	"github.com/pressly/goose/v3"

	"baton/internal/store"
	"baton/internal/store/migrations"
	"baton/internal/testenv"
)

// TestDecisionAddresseesMigration (R406 part 2): on a world at 11502 with
// decisions to a person, a role and any_human, 11700 makes each one's
// addressee a list of one on both engines; down to 11502 and up again
// applies alike.
func TestDecisionAddresseesMigration(t *testing.T) {
	ctx := context.Background()
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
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
		if _, err := p.UpTo(ctx, 11502); err != nil {
			t.Fatalf("migrating to 11502: %v", err)
		}
		exec := func(q string) {
			t.Helper()
			if _, err := st.W.ExecContext(ctx, q); err != nil {
				t.Fatalf("%s: %v", q, err)
			}
		}
		exec(`INSERT INTO workspace (id, key, name, config, created_at, created_by, updated_at, updated_by)
			VALUES (1, 'PA', 'Project A', '{}', 0, 'system', 0, 'system')`)
		for i, to := range []string{"lead", "role:owner", "any_human"} {
			exec(`INSERT INTO decision (id, workspace_id, number, kind, question, addressee, state, raised_by, raised_by_kind, created_seq,
				created_at, created_by, updated_at, updated_by) VALUES ('d_` + to + `', 1, ` + string(rune('1'+i)) + `, 'scope', 'Which?', '` + to + `',
				'open', 'p_impl', 'agent', 1, 0, 'p_impl', 0, 'p_impl')`)
		}
		lists := func() map[string]string {
			t.Helper()
			rows, err := st.W.QueryContext(ctx, `SELECT addressee, addressees FROM decision ORDER BY number`)
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			out := map[string]string{}
			for rows.Next() {
				var a, list string
				if err := rows.Scan(&a, &list); err != nil {
					t.Fatal(err)
				}
				out[a] = list
			}
			return out
		}
		want := map[string]string{"lead": `["lead"]`, "role:owner": `["role:owner"]`, "any_human": `["any_human"]`}
		for round := range 2 {
			if _, err := p.UpTo(ctx, 11700); err != nil {
				t.Fatalf("round %d, migrating to 11700: %v", round, err)
			}
			got := lists()
			for a, l := range want {
				if got[a] != l {
					t.Errorf("round %d: %s's addressees %q, want %q", round, a, got[a], l)
				}
			}
			if _, err := p.DownTo(ctx, 11502); err != nil {
				t.Fatalf("round %d, down to 11502: %v", round, err)
			}
		}
	})
}
