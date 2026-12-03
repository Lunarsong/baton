// Package testenv gives tests and the soak a fresh database on each engine:
// a SQLite file in a temporary directory, or a new database on the throwaway
// PostgreSQL cluster that scripts/with-postgres.sh starts and names in
// BATON_SPIKE_PG_URL.
package testenv

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib" // the "pgx" database/sql driver

	"baton/spike/internal/store"
)

// PGEnv names the variable holding the throwaway cluster's URL.
const PGEnv = "BATON_SPIKE_PG_URL"

// PGURL returns the cluster's URL, or "" when no cluster was started.
func PGURL() string { return os.Getenv(PGEnv) }

// FreshPostgres creates an empty database on the cluster at adminURL and
// returns its URL and a function that drops it.
func FreshPostgres(ctx context.Context, adminURL, prefix string) (string, func(), error) {
	u, err := url.Parse(adminURL)
	if err != nil {
		return "", nil, err
	}
	var r [6]byte
	if _, err := rand.Read(r[:]); err != nil {
		return "", nil, err
	}
	name := prefix + "_" + hex.EncodeToString(r[:])
	admin, err := sql.Open("pgx", adminURL)
	if err != nil {
		return "", nil, err
	}
	if _, err := admin.ExecContext(ctx, `CREATE DATABASE "`+name+`"`); err != nil {
		admin.Close()
		return "", nil, fmt.Errorf("create database: %w", err)
	}
	drop := func() {
		_, _ = admin.ExecContext(context.Background(), `DROP DATABASE IF EXISTS "`+name+`" WITH (FORCE)`)
		admin.Close()
	}
	u.Path = "/" + name
	return u.String(), drop, nil
}

// DSN returns a fresh database for one test: a SQLite file in the test's
// temporary directory, or a new PostgreSQL database dropped at cleanup.
func DSN(t testing.TB, engine store.Engine) string {
	t.Helper()
	switch engine {
	case store.SQLite:
		return filepath.Join(t.TempDir(), "baton.db")
	case store.Postgres:
		admin := PGURL()
		if admin == "" {
			t.Skipf("PostgreSQL: %s is not set; run under scripts/with-postgres.sh", PGEnv)
		}
		dsn, drop, err := FreshPostgres(context.Background(), admin, "t")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(drop)
		return dsn
	}
	t.Fatalf("unknown engine %q", engine)
	return ""
}

// Engines lists both engines. Tests run a subtest per engine; without a
// cluster the PostgreSQL subtests are skipped, loudly.
var Engines = []store.Engine{store.SQLite, store.Postgres}

// ForEach runs f as a subtest on each engine.
func ForEach(t *testing.T, f func(t *testing.T, engine store.Engine)) {
	for _, e := range Engines {
		t.Run(string(e), func(t *testing.T) { f(t, e) })
	}
}
