package store

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"github.com/pressly/goose/v3"

	"baton/internal/guard"
	"baton/internal/store/migrations"
)

// analyzeSQL is the statement that analyzes a migrated PostgreSQL
// database: every table, as the owner the store connects as.
var analyzeSQL = "ANALYZE"

var schemaKnown = guard.Declare("schema_known", "migrate applies the pending migrations to a database whose schema this build does not make, committing some and failing on the rest")

// ErrUnknownSchema is the refusal of a database whose schema this build's
// migrations did not make.
var ErrUnknownSchema = errors.New("this database's schema is not one this build makes or upgrades")

// Migration is one migration and whether it is applied.
type Migration struct {
	Version int64  `json:"version"`
	Source  string `json:"source"`
	Applied bool   `json:"applied"`
}

func (s *Store) provider() (*goose.Provider, error) {
	if s.W == nil {
		return nil, fmt.Errorf("migrations need the writer pool; the store was opened read-only")
	}
	dialect := goose.DialectSQLite3
	if s.Engine == Postgres {
		dialect = goose.DialectPostgres
	}
	sqlFS, err := fs.Sub(migrations.SQL, ".")
	if err != nil {
		return nil, err
	}
	return goose.NewProvider(dialect, s.W.Raw(), sqlFS,
		goose.WithGoMigrations(migrations.Go(migrations.Engine(s.Engine))...),
		goose.WithDisableGlobalRegistry(true))
}

// Migrate applies every pending migration, then gives a new instance its
// epoch. The caller holds the instance lock (Open takes it first). A
// database whose schema this build does not make is refused first, and
// nothing is written (CheckSchema). An SQLite database with migrations
// applied is copied to backups/ beside it before any pending one is
// applied (backupBeforeMigrating). A PostgreSQL database that holds
// events is analyzed once any migration is applied; an ANALYZE that fails
// is logged, and the migrate goes on.
func (s *Store) Migrate(ctx context.Context) error {
	_, err := s.MigrateWithBackup(ctx)
	return err
}

// MigrateWithBackup is Migrate, returning the path of the copy taken
// before migrating, or "" when none was.
func (s *Store) MigrateWithBackup(ctx context.Context) (string, error) {
	if err := s.CheckSchema(ctx); err != nil {
		return "", err
	}
	p, err := s.provider()
	if err != nil {
		return "", err
	}
	current, target, err := p.GetVersions(ctx)
	if err != nil {
		return "", fmt.Errorf("migrate: %w", err)
	}
	backup, err := s.backupBeforeMigrating(ctx, current, target)
	if err != nil {
		return "", err
	}
	if _, err := p.Up(ctx); err != nil {
		return backup, fmt.Errorf("migrate: %w", err)
	}
	if current != target && s.Engine == Postgres {
		// A migrated PostgreSQL database that holds events has no
		// statistics for the tables a migration made or rewrote until
		// autovacuum's first pass, and the planner guesses blind until
		// then: ANALYZE gives it each table's size at once. One with no
		// events is not analyzed: statistics of empty tables would tell
		// the planner they stay empty as rows arrive, where a table never
		// analyzed is sized by its pages, and autovacuum analyzes it once
		// rows arrive. SQLite has no autovacuum to refresh what ANALYZE
		// would store, and its planner trusts sqlite_stat1 whatever the
		// tables grow to, so it keeps its defaults. The migration is
		// committed by now, so an ANALYZE that fails fails neither the
		// migrate nor the start: it is logged as a warning, and the
		// planner waits for autovacuum.
		if err := s.analyze(ctx); err != nil {
			s.log.Warn("migrate: the migrated database is not analyzed; the planner has no statistics until autovacuum analyzes it", "err", err)
		}
	}
	_, err = s.W.ExecContext(ctx, "UPDATE instance SET epoch = ? WHERE id = 1 AND epoch = ''", newEpoch())
	return backup, err
}

// analyze analyzes a migrated PostgreSQL database that holds events.
func (s *Store) analyze(ctx context.Context) error {
	var held bool
	if err := s.W.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM event)").Scan(&held); err != nil || !held {
		return err
	}
	_, err := s.W.ExecContext(ctx, analyzeSQL)
	return err
}

// CheckSchema refuses a database whose schema this build's migrations did
// not make: one with migrations applied but no table actor, which the
// first migration makes. goose keys on version numbers alone, so it would
// apply the pending migrations to such a database, commit those that
// happen to run and fail on the next, leaving it half migrated; and a
// server would fail at start. It only reads. A new database, with no
// migration applied, passes.
func (s *Store) CheckSchema(ctx context.Context) error {
	if schemaKnown.Off() {
		return nil
	}
	q := s.W
	if q == nil {
		q = s.R
	}
	hasTable := func(name string) (bool, error) {
		query := "SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?"
		if s.Engine == Postgres {
			query = "SELECT COUNT(*) FROM pg_tables WHERE schemaname = current_schema() AND tablename = ?"
		}
		var n int
		err := q.QueryRowContext(ctx, query, name).Scan(&n)
		return n > 0, err
	}
	versioned, err := hasTable("goose_db_version")
	if err != nil || !versioned {
		return err
	}
	var applied int64
	if err := q.QueryRowContext(ctx, "SELECT COALESCE(MAX(version_id), 0) FROM goose_db_version").Scan(&applied); err != nil {
		return err
	}
	if applied == 0 {
		return nil
	}
	known, err := hasTable("actor")
	if err != nil || known {
		return err
	}
	return fmt.Errorf("%w: its migrations are applied up to %05d, but it has no table actor. Nothing was changed; open it with the build that made it", ErrUnknownSchema, applied)
}

// Migrations lists every migration Baton knows, applied or pending.
func (s *Store) Migrations(ctx context.Context) ([]Migration, error) {
	p, err := s.provider()
	if err != nil {
		return nil, err
	}
	st, err := p.Status(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Migration, 0, len(st))
	for _, m := range st {
		src := m.Source.Path
		if src == "" {
			src = fmt.Sprintf("%05d (Go)", m.Source.Version)
		}
		out = append(out, Migration{Version: m.Source.Version, Source: src, Applied: m.State == goose.StateApplied})
	}
	return out, nil
}

// Pending lists the migrations not yet applied.
func (s *Store) Pending(ctx context.Context) ([]Migration, error) {
	all, err := s.Migrations(ctx)
	if err != nil {
		return nil, err
	}
	var out []Migration
	for _, m := range all {
		if !m.Applied {
			out = append(out, m)
		}
	}
	return out, nil
}
