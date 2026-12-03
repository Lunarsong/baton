package migrations_test

import (
	"context"
	"testing"

	"github.com/pressly/goose/v3"

	"baton/internal/store"
	"baton/internal/store/migrations"
	"baton/internal/testenv"
)

// TestLeaningOtherMigration (R422): on a world at 11702 with an option's
// leaning, 11703 keeps it and lets a leaning hold Other's words with no
// option, on both engines; one leaning per person and subject stays
// unique; down to 11702 drops the Other leanings and the words, keeping
// the option's, and up again applies alike.
func TestLeaningOtherMigration(t *testing.T) {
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
		if _, err := p.UpTo(ctx, 11702); err != nil {
			t.Fatalf("migrating to 11702: %v", err)
		}
		exec := func(q string) error {
			_, err := st.W.ExecContext(ctx, q)
			return err
		}
		must := func(q string) {
			t.Helper()
			if err := exec(q); err != nil {
				t.Fatalf("%s: %v", q, err)
			}
		}
		must(`INSERT INTO workspace (id, key, name, config, created_at, created_by, updated_at, updated_by)
			VALUES (1, 'PA', 'Project A', '{}', 0, 'system', 0, 'system')`)
		for _, a := range []string{"p_ines", "p_omar"} {
			must(`INSERT INTO actor (id, kind, handle, created_at, created_by, updated_at, updated_by)
				VALUES ('` + a + `', 'human', '` + a[2:] + `', 0, 'system', 0, 'system')`)
		}
		const ines = `INSERT INTO leaning (id, workspace_id, subject, subject_id, actor_id, option_key, line, seq, created_at, created_by, updated_at, updated_by)
			VALUES ('dl_1', 1, 'decision', 'd_1', 'p_ines', 'B', 'It matches.', 3, 0, 'p_ines', 0, 'p_ines')`
		must(ines)
		count := func(q string) int {
			t.Helper()
			var n int
			if err := st.W.QueryRowContext(ctx, q).Scan(&n); err != nil {
				t.Fatalf("%s: %v", q, err)
			}
			return n
		}
		for round := range 2 {
			if _, err := p.UpTo(ctx, 11703); err != nil {
				t.Fatalf("round %d, migrating to 11703: %v", round, err)
			}
			if n := count(`SELECT COUNT(*) FROM leaning WHERE id = 'dl_1' AND option_key = 'B' AND line = 'It matches.' AND other = ''`); n != 1 {
				t.Errorf("round %d: ines's leaning kept %d times; want once, with no words", round, n)
			}
			must(`INSERT INTO leaning (id, workspace_id, subject, subject_id, actor_id, other, seq, created_at, created_by, updated_at, updated_by)
				VALUES ('dl_2', 1, 'decision', 'd_1', 'p_omar', 'Neither: a link to the shop.', 4, 0, 'p_omar', 0, 'p_omar')`)
			if n := count(`SELECT COUNT(*) FROM leaning WHERE id = 'dl_2' AND option_key IS NULL AND line = ''`); n != 1 {
				t.Errorf("round %d: omar's Other leaning stored %d times; want once, with no option", round, n)
			}
			if err := exec(`INSERT INTO leaning (id, workspace_id, subject, subject_id, actor_id, other, seq, created_at, created_by, updated_at, updated_by)
				VALUES ('dl_3', 1, 'decision', 'd_1', 'p_omar', 'Again.', 5, 0, 'p_omar', 0, 'p_omar')`); err == nil {
				t.Errorf("round %d: a second leaning by omar on d_1 was stored; want one per person", round)
			}
			if _, err := p.DownTo(ctx, 11702); err != nil {
				t.Fatalf("round %d, down to 11702: %v", round, err)
			}
			if n := count(`SELECT COUNT(*) FROM leaning`); n != 1 {
				t.Errorf("round %d: %d leanings after down; want ines's alone", round, n)
			}
			if err := exec(`INSERT INTO leaning (id, workspace_id, subject, subject_id, actor_id, seq, created_at, created_by, updated_at, updated_by)
				VALUES ('dl_4', 1, 'decision', 'd_1', 'p_omar', 6, 0, 'p_omar', 0, 'p_omar')`); err == nil {
				t.Errorf("round %d: a leaning with no option was stored at 11702", round)
				must(`DELETE FROM leaning WHERE id = 'dl_4'`)
			}
		}
	})
}
