package store_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/pressly/goose/v3"

	"baton/internal/store"
	"baton/internal/store/migrations"
	"baton/internal/testenv"
)

// unknownSchema makes a database whose schema this build's migrations did
// not make: migrated to 06003, then its table actor given another name.
// It returns the database and the tables it then has.
func unknownSchema(t *testing.T, eng store.Engine) (dsn string, tables string) {
	t.Helper()
	dsn = testenv.DSN(t, eng)
	st, err := store.Open(ctx, store.Options{Engine: eng, DSN: dsn, SkipMigrate: true})
	must(t, err)
	defer st.Close()
	dialect := goose.DialectSQLite3
	if eng == store.Postgres {
		dialect = goose.DialectPostgres
	}
	p, err := goose.NewProvider(dialect, st.W.Raw(), migrations.SQL,
		goose.WithGoMigrations(migrations.Go(migrations.Engine(eng))...), goose.WithDisableGlobalRegistry(true))
	must(t, err)
	_, err = p.UpTo(ctx, 6003)
	must(t, err)
	_, err = st.W.ExecContext(ctx, "ALTER TABLE actor RENAME TO someone")
	must(t, err)
	return dsn, tableNames(t, st)
}

// tableNames lists a database's tables, sorted, goose's included.
func tableNames(t *testing.T, st *store.Store) string {
	t.Helper()
	q := "SELECT name FROM sqlite_master WHERE type = 'table' ORDER BY name"
	if st.Engine == store.Postgres {
		q = "SELECT tablename FROM pg_tables WHERE schemaname = current_schema() ORDER BY tablename"
	}
	rows, err := st.R.QueryContext(ctx, q)
	must(t, err)
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		must(t, rows.Scan(&n))
		out = append(out, n)
	}
	must(t, rows.Err())
	return strings.Join(out, " ")
}

// gooseVersion is the highest migration goose records as applied.
func gooseVersion(t *testing.T, st *store.Store) int64 {
	t.Helper()
	var v int64
	must(t, st.R.QueryRowContext(ctx, "SELECT MAX(version_id) FROM goose_db_version").Scan(&v))
	return v
}

// TestUnknownSchemaRefused (G2): a database whose schema this build does
// not make is refused before any migration runs, and nothing is written.
// Here it is one migrated to 06003 whose table actor then has another
// name: Migrate refuses it, and so does Open, which `baton serve` and
// `baton migrate` reach; goose's version stays 06003 and no table is made.
// A new database still migrates. Guard schema_known.
func TestUnknownSchemaRefused(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		dsn, before := unknownSchema(t, eng)
		refused := func(what string, err error) {
			t.Helper()
			if !errors.Is(err, store.ErrUnknownSchema) || !strings.Contains(err.Error(), "06003") || !strings.Contains(err.Error(), "no table actor") {
				t.Errorf("%s: %v, want the refusal naming 06003 and the table actor", what, err)
			}
		}

		st, err := store.Open(ctx, store.Options{Engine: eng, DSN: dsn, SkipMigrate: true})
		must(t, err)
		refused("CheckSchema", st.CheckSchema(ctx))
		refused("Migrate", st.Migrate(ctx))
		st.Close()

		st, err = store.Open(ctx, store.Options{Engine: eng, DSN: dsn})
		if err == nil {
			st.Close()
		}
		refused("Open", err)

		st, err = store.Open(ctx, store.Options{Engine: eng, DSN: dsn, SkipMigrate: true})
		must(t, err)
		defer st.Close()
		if v := gooseVersion(t, st); v != 6003 {
			t.Errorf("goose's version is %05d after the refusals, want 06003", v)
		}
		if after := tableNames(t, st); after != before {
			t.Errorf("the tables changed:\nbefore %s\nafter  %s", before, after)
		}

		fresh := testenv.OpenEmpty(t, eng)
		must(t, fresh.CheckSchema(ctx))
	})
}
