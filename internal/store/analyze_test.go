package store_test

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/pressly/goose/v3"

	"baton/internal/store"
	"baton/internal/store/migrations"
	"baton/internal/testenv"
)

// TestMigrateAnalyzes: a migration applied on PostgreSQL to a database that
// holds events leaves every table analyzed, so the planner has the
// tables' sizes at once, not after autovacuum's first pass. A database
// with no events is not analyzed: its tables keep pg_class.reltuples -1
// (never analyzed), from which the planner sizes them by their pages as
// rows arrive, until autovacuum analyzes them. SQLite is never analyzed
// (no sqlite_stat1). An ANALYZE that fails is logged, and the migrate
// goes on.
func TestMigrateAnalyzes(t *testing.T) {
	tables := []string{"actor", "ticket", "event", "item"}
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		reltuples := func(st *store.Store) map[string]float64 {
			t.Helper()
			out := map[string]float64{}
			if eng == store.SQLite {
				var n int
				if err := st.R.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_master WHERE name = 'sqlite_stat1'").Scan(&n); err != nil || n != 0 {
					t.Errorf("sqlite_stat1: %d tables, %v; want none", n, err)
				}
				return nil
			}
			for _, table := range tables {
				var n float64
				if err := st.R.QueryRowContext(ctx, "SELECT reltuples FROM pg_class WHERE oid = '"+table+"'::regclass").Scan(&n); err != nil {
					t.Fatal(err)
				}
				out[table] = n
			}
			return out
		}
		t.Run("empty", func(t *testing.T) {
			st, err := store.Open(ctx, store.Options{Engine: eng, DSN: testenv.DSN(t, eng)})
			must(t, err)
			defer st.Close()
			for table, n := range reltuples(st) {
				if n != -1 {
					t.Errorf("after a new database's migration, %s's reltuples is %v; want -1, never analyzed", table, n)
				}
			}
		})
		// beforeLast migrates st to the migration before the last and
		// writes an event, for Migrate to apply the last over it.
		beforeLast := func(st *store.Store) {
			t.Helper()
			dialect := goose.DialectSQLite3
			if eng == store.Postgres {
				dialect = goose.DialectPostgres
			}
			p, err := goose.NewProvider(dialect, st.W.Raw(), migrations.SQL,
				goose.WithGoMigrations(migrations.Go(migrations.Engine(eng))...), goose.WithDisableGlobalRegistry(true))
			must(t, err)
			_, target, err := p.GetVersions(ctx)
			must(t, err)
			sources := p.ListSources()
			if len(sources) < 2 || sources[len(sources)-1].Version != target {
				t.Fatalf("migrations: %d, the last not %d", len(sources), target)
			}
			_, err = p.UpTo(ctx, sources[len(sources)-2].Version)
			must(t, err)
			_, err = st.W.ExecContext(ctx, `INSERT INTO event (workspace_id, seq, at, actor_id, actor_kind, actor, type, object_type, object_id,
				version_after, payload, payload_hash, prev_hash, hash) VALUES (1, 1, 0, 'system', 'system', 'system', 'workspace.created', 'workspace', 'PA',
				1, '{}', '', '', '')`)
			must(t, err)
		}
		t.Run("events", func(t *testing.T) {
			st, err := store.Open(ctx, store.Options{Engine: eng, DSN: testenv.DSN(t, eng), SkipMigrate: true})
			must(t, err)
			defer st.Close()
			beforeLast(st)
			must(t, st.Migrate(ctx))
			for table, n := range reltuples(st) {
				if n < 0 {
					t.Errorf("after the last migration over an event, %s's reltuples is %v: never analyzed; want 0 or more", table, n)
				}
			}
		})
		if eng != store.Postgres {
			return
		}
		// An ANALYZE that fails neither fails the migrate nor stops the
		// start: the store logs a warning and goes on to the epoch.
		t.Run("analyze fails", func(t *testing.T) {
			defer store.SetAnalyzeSQL("ANALYZE no_such_table")()
			var log bytes.Buffer
			st, err := store.Open(ctx, store.Options{Engine: eng, DSN: testenv.DSN(t, eng), SkipMigrate: true, Logger: slog.New(slog.NewTextHandler(&log, nil))})
			must(t, err)
			defer st.Close()
			beforeLast(st)
			if err := st.Migrate(ctx); err != nil {
				t.Fatalf("migrate, its ANALYZE failing: %v; want it done", err)
			}
			var epoch string
			must(t, st.R.QueryRowContext(ctx, "SELECT epoch FROM instance WHERE id = 1").Scan(&epoch))
			if epoch == "" {
				t.Error("after the migrate, the instance has no epoch; want the migrate to go on after the failed ANALYZE")
			}
			if got := log.String(); !strings.Contains(got, "level=WARN") || !strings.Contains(got, "no_such_table") {
				t.Errorf("the store's log %q; want a warning naming the ANALYZE's error", got)
			}
		})
	})
}
