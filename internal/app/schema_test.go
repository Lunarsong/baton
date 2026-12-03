package app_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/pressly/goose/v3"

	"baton/internal/app"
	"baton/internal/store"
	"baton/internal/store/migrations"
	"baton/internal/testenv"
)

// TestCommandsRefuseUnknownSchema (G2): `baton migrate --plan`, `baton
// migrate` and `baton serve` each refuse a database whose schema this
// build does not make, and none writes: here one migrated to 06003 whose
// table actor then has another name. goose's version stays 06003 and the
// first pending migration's table is never made. Guard schema_known.
func TestCommandsRefuseUnknownSchema(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		cfg := serverConfig(t, engine)
		st, err := app.OpenStore(ctx, cfg, true)
		if err != nil {
			t.Fatal(err)
		}
		dialect := goose.DialectSQLite3
		if engine == store.Postgres {
			dialect = goose.DialectPostgres
		}
		p, err := goose.NewProvider(dialect, st.W.Raw(), migrations.SQL,
			goose.WithGoMigrations(migrations.Go(migrations.Engine(engine))...), goose.WithDisableGlobalRegistry(true))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.UpTo(ctx, 6003); err != nil {
			t.Fatal(err)
		}
		if _, err := st.W.ExecContext(ctx, "ALTER TABLE actor RENAME TO someone"); err != nil {
			t.Fatal(err)
		}
		st.Close()

		if res, err := app.Migrate(ctx, cfg, true); !errors.Is(err, store.ErrUnknownSchema) {
			t.Errorf("baton migrate --plan: %+v, %v; want the refusal", res, err)
		}
		if _, err := app.Migrate(ctx, cfg, false); !errors.Is(err, store.ErrUnknownSchema) {
			t.Errorf("baton migrate: %v; want the refusal", err)
		}
		a, err := app.New(ctx, cfg, app.Options{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
		if err == nil {
			a.Close()
		}
		if !errors.Is(err, store.ErrUnknownSchema) {
			t.Errorf("baton serve: %v; want the refusal", err)
		}

		st, err = app.OpenStoreReadOnly(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		var v int64
		if err := st.R.QueryRowContext(ctx, "SELECT MAX(version_id) FROM goose_db_version").Scan(&v); err != nil || v != 6003 {
			t.Errorf("goose's version after the refusals: %d (%v), want 06003", v, err)
		}
		var made int
		q := "SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'enrolment_request'"
		if engine == store.Postgres {
			q = "SELECT COUNT(*) FROM pg_tables WHERE schemaname = current_schema() AND tablename = 'enrolment_request'"
		}
		if err := st.R.QueryRowContext(ctx, q).Scan(&made); err != nil || made != 0 {
			t.Errorf("07000's table was made (%d, %v)", made, err)
		}
	})
}
