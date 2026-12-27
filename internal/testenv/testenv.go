// Package testenv gives tests a fresh database on each engine: a SQLite file
// in a temporary directory, or a new database on the throwaway PostgreSQL
// cluster that scripts/with-postgres.sh starts and names in
// BATON_TEST_PG_URL. A test that wants its database migrated gets a copy of
// a migrated template (MigratedDSN): one the test process makes once for
// SQLite, and one the run makes once for PostgreSQL. A test of what
// migrating does starts from an empty database (DSN, OpenEmpty).
//
// Every database test runs as the subtests "sqlite" and "postgres"
// (ForEach). Without a cluster the PostgreSQL subtests are skipped, and say
// so; BATON_REQUIRE_PG=1 turns that skip into a failure, so CI cannot pass
// on SQLite alone.
package testenv

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/fnv"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib" // the "pgx" database/sql driver

	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/store/migrations"
)

// The environment variables testenv reads.
const (
	// PGEnv names the throwaway cluster's URL, exported by
	// scripts/with-postgres.sh.
	PGEnv = "BATON_TEST_PG_URL"
	// RequirePGEnv set to 1 fails a test whose PostgreSQL subtest would be
	// skipped.
	RequirePGEnv = "BATON_REQUIRE_PG"
)

// PGURL returns the cluster's URL, or "" when no cluster was started.
func PGURL() string { return os.Getenv(PGEnv) }

// Engines lists both engines.
var Engines = []store.Engine{store.SQLite, store.Postgres}

// ForEach runs f as a subtest on each engine. Call it at the top of a test,
// so that the engine is the first subtest level: a case in a package's
// guardcases.txt names TestX/sub for the subtest TestX/<engine>/sub.
func ForEach(t *testing.T, f func(t *testing.T, engine store.Engine)) {
	t.Helper()
	if err := guard.CheckEnv(); err != nil {
		t.Fatal(err)
	}
	for _, e := range Engines {
		t.Run(string(e), func(t *testing.T) { f(t, e) })
	}
}

// NeedPG skips the test when no cluster is running, or fails it when
// BATON_REQUIRE_PG=1, and otherwise returns the cluster's URL.
func NeedPG(t testing.TB) string {
	t.Helper()
	admin := PGURL()
	if admin == "" {
		if os.Getenv(RequirePGEnv) == "1" {
			t.Fatalf("PostgreSQL: %s is not set, and %s=1 forbids skipping; run under scripts/with-postgres.sh", PGEnv, RequirePGEnv)
		}
		t.Skipf("PostgreSQL: %s is not set; run under scripts/with-postgres.sh", PGEnv)
	}
	return admin
}

// FreshPostgres creates an empty database on the cluster at adminURL and
// returns its URL and a function that drops it.
func FreshPostgres(ctx context.Context, adminURL, prefix string) (string, func(), error) {
	return createPostgres(ctx, adminURL, prefix, "")
}

// createPostgres creates a database on the cluster at adminURL, a copy of
// template, or of the cluster's template1 when template is "", and returns
// its URL and a function that drops it.
func createPostgres(ctx context.Context, adminURL, prefix, template string) (string, func(), error) {
	var r [6]byte
	if _, err := rand.Read(r[:]); err != nil {
		return "", nil, err
	}
	name := prefix + "_" + hex.EncodeToString(r[:])
	dsn, err := databaseURL(adminURL, name)
	if err != nil {
		return "", nil, err
	}
	admin, err := sql.Open("pgx", adminURL)
	if err != nil {
		return "", nil, err
	}
	create := `CREATE DATABASE "` + name + `"`
	if template != "" {
		create += ` TEMPLATE "` + template + `"`
	}
	if _, err := admin.ExecContext(ctx, create); err != nil {
		admin.Close()
		return "", nil, fmt.Errorf("create database: %w", err)
	}
	drop := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_, _ = admin.ExecContext(ctx, `DROP DATABASE IF EXISTS "`+name+`" WITH (FORCE)`)
		admin.Close()
	}
	return dsn, drop, nil
}

// databaseURL is the URL of the database name on the cluster at adminURL.
func databaseURL(adminURL, name string) (string, error) {
	u, err := url.Parse(adminURL)
	if err != nil {
		return "", err
	}
	q := u.Query()
	u.Path = "/" + name
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// MigratedDSN returns a fresh database for one test that a store opens with
// every migration already applied, so that the test's store applies none and
// gives the database its own epoch: on SQLite a copy of the process's
// migrated file (MigratedSQLite), and on PostgreSQL a copy of the cluster's
// migrated template (migratedTemplate), dropped at cleanup.
func MigratedDSN(t testing.TB, engine store.Engine) string {
	t.Helper()
	if engine == store.SQLite {
		path := DSN(t, engine)
		MigratedSQLite(t, path)
		return path
	}
	ctx := context.Background()
	admin := NeedPG(t)
	template, err := migratedTemplate(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	dsn, drop, err := createPostgres(ctx, admin, "t", template)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(drop)
	return dsn
}

// MigratedSQLite makes the SQLite database at path, where there is no file
// yet, with every migration applied and no epoch: a copy of the one this
// process migrated (sqliteTemplate).
func MigratedSQLite(t testing.TB, path string) {
	t.Helper()
	b, err := migratedSQLite.bytes(context.Background())
	if err != nil {
		t.Fatalf("the migrated SQLite template: %v", err)
	}
	// The mode is the one SQLite gives a file it makes.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.Write(b)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		t.Fatal(err)
	}
}

// migratedSQLite is the template of this process's tests.
var migratedSQLite sqliteTemplate

// sqliteTemplate holds the bytes of a migrated SQLite database, made when
// they are first asked for. The process's own migrations make it, under the
// guards the process has off, and those stay off while it runs
// (guard.Guard.Off): so all its tests share one, which needs no key for its
// schema, as the templates processes share on PostgreSQL do (schemaKey). The
// bytes stay in memory, where a test's database is no part of them and the
// process leaves nothing when it ends.
type sqliteTemplate struct {
	mu   sync.Mutex
	file []byte
}

// bytes returns the template, which the caller must not change. A migration
// that fails leaves none, so each test that asks reports the migration's
// error, as its own store would.
func (s *sqliteTemplate) bytes(ctx context.Context) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.file == nil {
		b, err := buildSQLite(ctx)
		if err != nil {
			return nil, err
		}
		s.file = b
	}
	return s.file, nil
}

// buildSQLite migrates an empty SQLite file through store.Open, clears the
// epoch Migrate gave it, so that each copy's store gives its own, and
// returns the file's bytes. Its directory is removed at once: only a process
// killed in here leaves it, as one leaves its test's. NonDurable is a
// setting of the connections, so the file keeps nothing of it.
func buildSQLite(ctx context.Context) ([]byte, error) {
	dir, err := os.MkdirTemp("", "baton-template-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "baton.db")
	st, err := store.Open(ctx, store.Options{Engine: store.SQLite, DSN: path, NonDurable: true})
	if err != nil {
		return nil, err
	}
	_, err = st.W.ExecContext(ctx, "UPDATE instance SET epoch = '' WHERE id = 1")
	if e := st.Close(); err == nil {
		err = e
	}
	if err != nil {
		return nil, err
	}
	// The last connection to close moves the write-ahead log into the file
	// and removes it; what a log still held would be missing from a copy.
	if _, err := os.Stat(path + "-wal"); err == nil {
		return nil, errors.New("the closed database still has a write-ahead log")
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	return os.ReadFile(path)
}

// templateLock is the advisory lock, on the cluster's admin database, under
// which the test processes of one run build the template called name once:
// a 64-bit FNV-1a digest of "btmpl " and the name, so templates of different
// names build at once. Two names with one digest build one after the other.
func templateLock(name string) int64 {
	h := fnv.New64a()
	h.Write([]byte("btmpl " + name))
	return int64(h.Sum64())
}

// templates holds, per cluster, the migrated template this process found or
// built.
var templates = struct {
	sync.Mutex
	name map[string]string
}{name: map[string]string{}}

// migratedTemplate returns the name of a database on the cluster at
// adminURL with every migration applied and no epoch, building it when the
// cluster has none. The name carries schemaKey, so a test process gets a
// template its own migrations made, and the run's test processes build it
// once (ensureTemplate); it is built under another name and renamed when
// complete, so a process stopped while building leaves no half-migrated
// template. It takes no connection once built, since CREATE DATABASE copies
// only a database no session is connected to.
func migratedTemplate(ctx context.Context, adminURL string) (string, error) {
	templates.Lock()
	defer templates.Unlock()
	if name, ok := templates.name[adminURL]; ok {
		return name, nil
	}
	key, err := schemaKey(guard.Disabled())
	if err != nil {
		return "", err
	}
	name := "tpl_" + key
	if _, err := ensureTemplate(ctx, adminURL, name, buildTemplate); err != nil {
		return "", fmt.Errorf("the migrated template: %w", err)
	}
	templates.name[adminURL] = name
	return name, nil
}

// ensureTemplate makes sure the cluster at adminURL has a database called
// name, calling build to make it when there is none, under the name's
// advisory lock (templateLock): processes that want one template at once
// build it once, and the later ones find it built. It reports whether it
// called build.
func ensureTemplate(ctx context.Context, adminURL, name string, build func(ctx context.Context, conn *sql.Conn, adminURL, name string) error) (bool, error) {
	admin, err := sql.Open("pgx", adminURL)
	if err != nil {
		return false, err
	}
	defer admin.Close()
	conn, err := admin.Conn(ctx)
	if err != nil {
		return false, err
	}
	defer conn.Close()
	lock := templateLock(name)
	if _, err := conn.ExecContext(ctx, "SELECT pg_advisory_lock($1)", lock); err != nil {
		return false, err
	}
	defer conn.ExecContext(context.Background(), "SELECT pg_advisory_unlock($1)", lock)
	var exists bool
	if err := conn.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)", name).Scan(&exists); err != nil {
		return false, err
	}
	if exists {
		return false, nil
	}
	return true, build(ctx, conn, adminURL, name)
}

// buildTemplate migrates a new database through store.Open, clears the
// epoch Migrate gave it, so that each copy's store gives its own, closes it
// to connections and renames it to name.
func buildTemplate(ctx context.Context, conn *sql.Conn, adminURL, name string) error {
	building := name + "_building"
	if _, err := conn.ExecContext(ctx, `DROP DATABASE IF EXISTS "`+building+`" WITH (FORCE)`); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, `CREATE DATABASE "`+building+`"`); err != nil {
		return err
	}
	dsn, err := databaseURL(adminURL, building)
	if err != nil {
		return err
	}
	st, err := store.Open(ctx, store.Options{Engine: store.Postgres, DSN: dsn})
	if err != nil {
		return err
	}
	_, err = st.W.ExecContext(ctx, "UPDATE instance SET epoch = '' WHERE id = 1")
	st.Close()
	if err != nil {
		return err
	}
	for _, q := range []string{
		`ALTER DATABASE "` + building + `" WITH ALLOW_CONNECTIONS false`,
		`ALTER DATABASE "` + building + `" RENAME TO "` + name + `"`,
	} {
		if _, err := conn.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return nil
}

// schemaKey names the schema this build's migrations make: a digest of the
// SQL migrations, the Go migrations' versions and those of the guards turned
// off that the store or its migrations declare, since such a guard can leave
// out a migration's trigger. Any other guard's cases share the template made
// with every guard on. The test processes of one with-postgres.sh run come
// from one tree.
func schemaKey(disabled []string) (string, error) {
	h := sha256.New()
	err := fs.WalkDir(migrations.SQL, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(migrations.SQL, path)
		if err != nil {
			return err
		}
		fmt.Fprintf(h, "%s %d\n", path, len(b))
		h.Write(b)
		return nil
	})
	if err != nil {
		return "", err
	}
	for _, m := range migrations.Go(migrations.Engine(store.Postgres)) {
		fmt.Fprintf(h, "go %d\n", m.Version)
	}
	var off []string
	for _, g := range guard.Declared() {
		if slices.Contains(disabled, g.Name) && inStore(g.Package) {
			off = append(off, g.Name)
		}
	}
	fmt.Fprintf(h, "guards off %s\n", strings.Join(off, ","))
	return hex.EncodeToString(h.Sum(nil))[:16], nil
}

// inStore reports whether the package pkg is the store or one below it, the
// packages whose code a migration runs.
func inStore(pkg string) bool {
	return pkg == storePackage || strings.HasPrefix(pkg, storePackage+"/")
}

const storePackage = "baton/internal/store"

// DSN returns a fresh database for one test: a SQLite file in the test's
// temporary directory, or a new PostgreSQL database dropped at cleanup.
func DSN(t testing.TB, engine store.Engine) string {
	t.Helper()
	switch engine {
	case store.SQLite:
		return filepath.Join(t.TempDir(), "baton.db")
	case store.Postgres:
		dsn, drop, err := FreshPostgres(context.Background(), NeedPG(t), "t")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(drop)
		return dsn
	}
	t.Fatalf("unknown engine %q", engine)
	return ""
}

// Analyze gives the planner the statistics of a test world's tables on
// PostgreSQL, as a server's autovacuum would, before a probe times reads:
// a world's rows are written after its migration's ANALYZE, so without it
// the planner guesses blind. SQLite keeps its defaults, as a server's does.
func Analyze(t testing.TB, st *store.Store) {
	t.Helper()
	if st.Engine != store.Postgres {
		return
	}
	if _, err := st.W.ExecContext(context.Background(), "ANALYZE"); err != nil {
		t.Fatal(err)
	}
}

// Open opens a fresh, migrated database for one test (MigratedDSN) and
// closes it at cleanup. Commits are durable, as in production, and SQLite's
// readers map the file, as a server's do by default on macOS (elsewhere with
// --sqlite-map), unless o says otherwise.
func Open(t testing.TB, engine store.Engine, o ...func(*store.Options)) *store.Store {
	t.Helper()
	return open(t, engine, MigratedDSN(t, engine), o)
}

// OpenEmpty is Open for a test of what migrating makes, as the store's and
// its migrations' are: on SQLite the test's store migrates an empty file. On
// PostgreSQL it is Open.
func OpenEmpty(t testing.TB, engine store.Engine, o ...func(*store.Options)) *store.Store {
	t.Helper()
	if engine != store.SQLite {
		return Open(t, engine, o...)
	}
	return open(t, engine, DSN(t, engine), o)
}

func open(t testing.TB, engine store.Engine, dsn string, o []func(*store.Options)) *store.Store {
	t.Helper()
	opts := store.Options{Engine: engine, DSN: dsn, MapSize: 1 << 30}
	for _, f := range o {
		f(&opts)
	}
	st, err := store.Open(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}
