package testenv

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"testing"

	"baton/internal/store"
)

// A copy of the migrated SQLite template is the database a migration makes:
// the same schema, the same rows, the same settings of the file and of the
// writer's connection, and the same files beside it. What two migrated
// databases do not share, their epochs, two copies do not share either; and
// a copy has every migration applied, and no epoch, before a store migrates
// it.
func TestMigratedSQLite(t *testing.T) {
	ctx := context.Background()
	open := func(dsn string) *store.Store {
		t.Helper()
		st, err := store.Open(ctx, store.Options{Engine: store.SQLite, DSN: dsn})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { st.Close() })
		return st
	}
	migrated := sqliteState(t, open(DSN(t, store.SQLite)))
	other := sqliteState(t, open(DSN(t, store.SQLite)))
	st := open(MigratedDSN(t, store.SQLite))
	first := sqliteState(t, st)
	// The second copy is made after the first is written to.
	if _, err := st.W.ExecContext(ctx, "UPDATE instance SET next_workspace_id = 99 WHERE id = 1"); err != nil {
		t.Fatal(err)
	}
	second := sqliteState(t, open(MigratedDSN(t, store.SQLite)))

	unique := map[string]bool{}
	for k, v := range migrated {
		if other[k] != v {
			unique[k] = true
		}
	}
	if !unique["instance 1 epoch"] {
		t.Fatalf("two migrated databases differ in %v, want their epochs among them", slices.Sorted(maps.Keys(unique)))
	}
	for i, got := range []map[string]string{first, second} {
		both := maps.Clone(migrated)
		maps.Copy(both, got)
		for _, k := range slices.Sorted(maps.Keys(both)) {
			w, inMigrated := migrated[k]
			g, inCopy := got[k]
			if inMigrated != inCopy || g != w && !unique[k] {
				t.Errorf("copy %d differs from a migrated database in %s:\n migrated: %q\n copy:     %q", i+1, k, w, g)
			}
		}
	}
	for k := range unique {
		if values := []string{migrated[k], other[k], first[k], second[k]}; first[k] == "" || len(slices.Compact(slices.Sorted(slices.Values(values)))) != len(values) {
			t.Errorf("%s is %q: each database has its own", k, values)
		}
	}

	st, err := store.Open(ctx, store.Options{Engine: store.SQLite, DSN: MigratedDSN(t, store.SQLite), SkipMigrate: true})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if p, err := st.Pending(ctx); err != nil || len(p) != 0 {
		t.Errorf("a copy's pending migrations: %v, %v", p, err)
	}
	if e := sqliteState(t, st)["instance 1 epoch"]; e != "" {
		t.Errorf("a copy has the epoch %q before a store migrates it", e)
	}
}

// The process makes its template once, however many tests ask for it at
// once, and its directory is gone when they have it.
func TestSQLiteTemplateMadeOnce(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	var tpl sqliteTemplate
	var got [4][]byte
	var errs [4]error
	var wg sync.WaitGroup
	for i := range got {
		wg.Go(func() { got[i], errs[i] = tpl.bytes(context.Background()) })
	}
	wg.Wait()
	for i := range got {
		if errs[i] != nil {
			t.Fatal(errs[i])
		}
		if len(got[i]) == 0 || &got[i][0] != &got[0][0] {
			t.Errorf("caller %d has a template of its own", i+1)
		}
	}
	left, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Errorf("making the template left %v", left)
	}
}

// Making the template fails for the test that asked, and the next test to ask
// makes it.
func TestSQLiteTemplateTriedAgain(t *testing.T) {
	var tpl sqliteTemplate
	ended, end := context.WithCancel(context.Background())
	end()
	if b, err := tpl.bytes(ended); err == nil || b != nil {
		t.Fatalf("a template of %d bytes, %v, from a context that has ended; want an error alone", len(b), err)
	}
	if b, err := tpl.bytes(context.Background()); err != nil || len(b) == 0 {
		t.Errorf("a template of %d bytes, %v, after one that failed; want it made", len(b), err)
	}
}

// A copy is never made over a file that is there: the test that asks fails.
func TestMigratedSQLiteKeepsAFile(t *testing.T) {
	path := DSN(t, store.SQLite)
	if err := os.WriteFile(path, []byte("held"), 0o600); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	wg.Go(func() { MigratedSQLite(failing{t}, path) })
	wg.Wait()
	if b, err := os.ReadFile(path); err != nil || string(b) != "held" {
		t.Errorf("the file holds %d bytes, %v; want the 4 it held", len(b), err)
	}
}

// failing is a test whose Fatal ends its goroutine and marks nothing failed.
type failing struct{ testing.TB }

func (failing) Fatal(...any) { runtime.Goexit() }

// OpenEmpty gives a store a database with no migration applied: the tests of
// what migrating makes migrate it themselves.
func TestOpenEmpty(t *testing.T) {
	st := OpenEmpty(t, store.SQLite, func(o *store.Options) { o.SkipMigrate = true })
	all, err := st.Migrations(context.Background())
	if err != nil || len(all) == 0 || slices.ContainsFunc(all, func(m store.Migration) bool { return m.Applied }) {
		t.Errorf("OpenEmpty's %d migrations, %v; want some, none applied", len(all), err)
	}
}

// sqliteState lists what a store's SQLite database holds and how it is set,
// each value under its name: the schema's entries, every cell of every table
// but the times goose applied its migrations at, the settings of the file
// and of the writer's connection, and the files beside it with their modes.
func sqliteState(t *testing.T, st *store.Store) map[string]string {
	t.Helper()
	ctx := context.Background()
	state := map[string]string{}
	add := func(k, v string) {
		if _, dup := state[k]; dup {
			t.Fatalf("two values are named %s", k)
		}
		state[k] = v
	}
	var tables []string
	for _, schema := range []string{"main", "temp"} {
		for i, row := range cells(t, st, `SELECT type, name, tbl_name, sql FROM `+schema+`.sqlite_schema`) {
			add(fmt.Sprintf("%s %s %s of %s", schema, row["type"], row["name"], row["tbl_name"]), row["sql"])
			if row["type"] == "table" {
				tables = append(tables, row["name"])
			}
			add(fmt.Sprintf("%s's entry %d", schema, i+1), row["name"])
		}
	}
	for _, table := range tables {
		for i, row := range cells(t, st, `SELECT * FROM "`+table+`"`) {
			for col, v := range row {
				if table != "goose_db_version" || col != "tstamp" {
					add(fmt.Sprintf("%s %d %s", table, i+1, col), v)
				}
			}
		}
	}
	for _, p := range []string{
		// The file's.
		"application_id", "auto_vacuum", "encoding", "freelist_count", "journal_mode", "page_count", "page_size", "user_version",
		// The connection's.
		"automatic_index", "busy_timeout", "cache_size", "cache_spill", "cell_size_check", "checkpoint_fullfsync", "defer_foreign_keys",
		"foreign_keys", "fullfsync", "ignore_check_constraints", "journal_size_limit", "legacy_alter_table", "locking_mode", "mmap_size",
		"query_only", "read_uncommitted", "recursive_triggers", "reverse_unordered_selects", "secure_delete", "synchronous", "temp_store",
		"trusted_schema", "wal_autocheckpoint", "writable_schema",
	} {
		var v string
		if err := st.W.QueryRowContext(ctx, "PRAGMA "+p).Scan(&v); err != nil {
			t.Fatalf("PRAGMA %s: %v", p, err)
		}
		add("PRAGMA "+p, v)
	}
	files, err := os.ReadDir(filepath.Dir(st.DSN()))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		fi, err := f.Info()
		if err != nil {
			t.Fatal(err)
		}
		add("file "+f.Name(), fi.Mode().String())
	}
	return state
}

// cells returns the rows of q read by the writer's connection, each a map
// from column to value.
func cells(t *testing.T, st *store.Store, q string) []map[string]string {
	t.Helper()
	rs, err := st.W.QueryContext(context.Background(), q)
	if err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	defer rs.Close()
	cols, err := rs.Columns()
	if err != nil {
		t.Fatal(err)
	}
	var out []map[string]string
	for rs.Next() {
		vals, ptrs := make([]any, len(cols)), make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rs.Scan(ptrs...); err != nil {
			t.Fatal(err)
		}
		row := map[string]string{}
		for i, v := range vals {
			row[cols[i]] = fmt.Sprint(v)
		}
		out = append(out, row)
	}
	if err := rs.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}
