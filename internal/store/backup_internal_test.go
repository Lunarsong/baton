package store

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// openAt makes an SQLite database at dsn with the migrations applied up to
// version, as an older build left it.
func openAt(t *testing.T, dsn string, version int64) {
	t.Helper()
	ctx := context.Background()
	s, err := Open(ctx, Options{Engine: SQLite, DSN: dsn, SkipMigrate: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	p, err := s.provider()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, version); err != nil {
		t.Fatal(err)
	}
}

// versionOf is the newest migration applied to the SQLite database at path.
func versionOf(t *testing.T, path string) int64 {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var v int64
	if err := db.QueryRow("SELECT MAX(version_id) FROM goose_db_version WHERE is_applied").Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func copiesIn(t *testing.T, dir string) []string {
	t.Helper()
	m, err := filepath.Glob(filepath.Join(dir, BackupDir, "baton-*.db"))
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(m)
	return m
}

// TestBackupBeforeMigrate is G5 (plan sections 1 and 7, coverage item 19):
// an SQLite database an older build left is copied with VACUUM INTO to
// backups/ before any pending migration is applied; the newest three
// copies are kept and nothing else there is touched; nothing pending, a
// new database and a negative keep take no copy; and with less than 1.2
// times the database's size free the migration is refused and nothing is
// applied. The engines' runs both use SQLite: PostgreSQL takes no copy.
func TestBackupBeforeMigrate(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	dsn := filepath.Join(dir, "baton.db")
	s, err := Open(ctx, Options{Engine: SQLite, DSN: dsn, SkipMigrate: true})
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.provider()
	s.Close()
	if err != nil {
		t.Fatal(err)
	}
	var before, last int64
	for _, src := range p.ListSources() {
		if src.Version < 11000 && src.Version > before {
			before = src.Version
		}
		if src.Version > last {
			last = src.Version
		}
	}

	openAt(t, dsn, before)
	bdir := filepath.Join(dir, BackupDir)
	if err := os.MkdirAll(bdir, 0o700); err != nil {
		t.Fatal(err)
	}
	old := []string{"baton-20200101T000000.000Z-from-00001.db", "baton-20200102T000000.000Z-from-00002.db", "baton-20200103T000000.000Z-from-00003.db"}
	for _, n := range append(old, "notes.txt") {
		if err := os.WriteFile(filepath.Join(bdir, n), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	s, err = Open(ctx, Options{Engine: SQLite, DSN: dsn, SkipMigrate: true})
	if err != nil {
		t.Fatal(err)
	}
	backup, err := s.MigrateWithBackup(ctx)
	s.Close()
	if err != nil {
		t.Fatal(err)
	}
	got := copiesIn(t, dir)
	if backup == "" || len(got) != 3 || got[2] != backup || filepath.Base(got[0]) != old[1] || filepath.Base(got[1]) != old[2] {
		t.Fatalf("migrating from %05d: copy %q, backups/ holds %q; want a new copy and the newest two old ones", before, backup, got)
	}
	if v := versionOf(t, backup); v != before {
		t.Fatalf("the copy is at %05d; want %05d, the version before migrating", v, before)
	}
	if v := versionOf(t, dsn); v != last {
		t.Fatalf("the database is at %05d after migrating; want %05d", v, last)
	}
	if fi, err := os.Stat(backup); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("the copy's mode: %v, %v; want 0600", fi, err)
	}
	if _, err := os.Stat(filepath.Join(bdir, "notes.txt")); err != nil {
		t.Fatalf("a file not named as a copy was touched: %v", err)
	}

	// Nothing pending: no copy.
	s, err = Open(ctx, Options{Engine: SQLite, DSN: dsn})
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	if again := copiesIn(t, dir); len(again) != 3 || again[2] != backup {
		t.Fatalf("with nothing pending, backups/ holds %q; want it unchanged", again)
	}

	// A new database: no copy.
	fresh := t.TempDir()
	s, err = Open(ctx, Options{Engine: SQLite, DSN: filepath.Join(fresh, "baton.db")})
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, err := os.Stat(filepath.Join(fresh, BackupDir)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a new database made backups/: %v", err)
	}

	// A negative keep takes none.
	none := t.TempDir()
	openAt(t, filepath.Join(none, "baton.db"), before)
	s, err = Open(ctx, Options{Engine: SQLite, DSN: filepath.Join(none, "baton.db"), BackupKeep: -1})
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, err := os.Stat(filepath.Join(none, BackupDir)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a negative keep made backups/: %v", err)
	}

	// Short of space: refused, nothing applied.
	short := t.TempDir()
	sdsn := filepath.Join(short, "baton.db")
	openAt(t, sdsn, before)
	fi, err := os.Stat(sdsn)
	if err != nil {
		t.Fatal(err)
	}
	defer func(f func(string) (int64, error)) { freeBytes = f }(freeBytes)
	freeBytes = func(string) (int64, error) { return fi.Size(), nil }
	if s, err = Open(ctx, Options{Engine: SQLite, DSN: sdsn}); !errors.Is(err, ErrBackupSpace) {
		if err == nil {
			s.Close()
		}
		t.Fatalf("with only the database's size free: %v; want ErrBackupSpace", err)
	}
	if v := versionOf(t, sdsn); v != before {
		t.Fatalf("after the refusal the database is at %05d; want %05d", v, before)
	}
	freeBytes = func(string) (int64, error) { return 2 * fi.Size(), nil }
	if s, err = Open(ctx, Options{Engine: SQLite, DSN: sdsn}); err != nil {
		t.Fatalf("with twice the database's size free: %v", err)
	}
	s.Close()
	if n := len(copiesIn(t, short)); n != 1 {
		t.Fatalf("with room, %d copies; want 1", n)
	}
}
