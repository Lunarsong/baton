package testenv

import (
	"context"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"baton/internal/guard"
	"baton/internal/store"
)

// elsewhere is a guard no migration can read.
var elsewhere = guard.Declare("testenv_elsewhere", "nothing: a guard declared outside the store, for TestSchemaKey")

// TestSchemaKey: each guard the store or a migration declares names a
// template of its own, since it can change the schema a migration makes;
// any other guard's cases share the one made with every guard on, whose
// schema is theirs. The store builds on no other package that declares a
// guard, so none is missed.
func TestSchemaKey(t *testing.T) {
	key := func(off ...string) string {
		t.Helper()
		k, err := schemaKey(off)
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	names := map[string]string{key(): "every guard on"}
	var stores []string
	for _, g := range guard.Declared() {
		if !strings.HasPrefix(g.Package, "baton/") {
			t.Fatalf("guard %s is declared in %q, which is no package of this module", g.Name, g.Package)
		}
		if !strings.HasPrefix(g.Package, "baton/internal/store") {
			continue
		}
		stores = append(stores, g.Name)
		k := key(g.Name)
		if other, ok := names[k]; ok {
			t.Errorf("with %s off the template is the one of %s", g.Name, other)
		}
		names[k] = g.Name
	}
	for _, name := range []string{"event_triggers", "claim_unique_index", "schema_known"} {
		if !slices.Contains(stores, name) {
			t.Errorf("%s is not among the store's guards %v", name, stores)
		}
	}
	if key(elsewhere.Name()) != key() {
		t.Error("a guard declared outside the store names a template of its own")
	}
	if a, b := key("event_triggers", "claim_unique_index"), key("claim_unique_index", elsewhere.Name(), "event_triggers"); a != b {
		t.Error("the order of the guards, or one declared elsewhere, changes the template")
	}

	out, err := exec.Command("go", "list", "-deps", "baton/internal/store").Output()
	if err != nil {
		t.Fatal(err)
	}
	deps := strings.Fields(string(out))
	if !slices.Contains(deps, "baton/internal/store/migrations") {
		t.Fatalf("the store's packages are %v", deps)
	}
	for _, g := range guard.Declared() {
		if !inStore(g.Package) && slices.Contains(deps, g.Package) {
			t.Errorf("the store builds on %s, which declares %s: its guards belong in the template's name", g.Package, g.Name)
		}
	}
}

// A copy of the migrated template is the database a migration makes: the
// same tables, columns, indexes, triggers and functions, the same rows,
// every migration recorded as applied; and each store that opens a copy
// gives it an epoch of its own.
func TestMigratedTemplate(t *testing.T) {
	NeedPG(t)
	ctx := context.Background()
	open := func(dsn string) *store.Store {
		st, err := store.Open(ctx, store.Options{Engine: store.Postgres, DSN: dsn})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { st.Close() })
		return st
	}
	migrated := open(DSN(t, store.Postgres))
	first := open(MigratedDSN(t, store.Postgres))
	second := open(MigratedDSN(t, store.Postgres))
	want := schema(t, migrated)
	for i, got := range [][]string{schema(t, first), schema(t, second)} {
		for j := 0; j < max(len(want), len(got)); j++ {
			w, g := line(want, j), line(got, j)
			if w != g {
				t.Fatalf("copy %d differs from a migrated database at line %d:\n migrated: %s\n copy:     %s", i+1, j+1, w, g)
			}
		}
	}
	if p, err := first.Pending(ctx); err != nil || len(p) != 0 {
		t.Fatalf("a copy's pending migrations: %v, %v", p, err)
	}
	seen := map[string]bool{}
	for _, st := range []*store.Store{migrated, first, second} {
		var epoch string
		if err := st.R.QueryRowContext(ctx, "SELECT epoch FROM instance WHERE id = 1").Scan(&epoch); err != nil {
			t.Fatal(err)
		}
		if epoch == "" || seen[epoch] {
			t.Fatalf("epoch %q: each database's store gives it its own", epoch)
		}
		seen[epoch] = true
	}
}

func line(lines []string, i int) string {
	if i < len(lines) {
		return lines[i]
	}
	return "(none)"
}

// schema lists a database's tables' columns, indexes, triggers, functions,
// applied migrations and rows per table, without the epoch.
func schema(t *testing.T, st *store.Store) []string {
	t.Helper()
	var out []string
	for _, q := range []string{
		`SELECT table_name, column_name, data_type, is_nullable, COALESCE(column_default, '') FROM information_schema.columns
			WHERE table_schema = 'public' ORDER BY 1, 2`,
		`SELECT indexname, indexdef FROM pg_indexes WHERE schemaname = 'public' ORDER BY 1`,
		`SELECT tgname, tgrelid::regclass::text, pg_get_triggerdef(oid) FROM pg_trigger WHERE NOT tgisinternal ORDER BY 1, 2`,
		`SELECT p.proname, md5(p.prosrc) FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
			WHERE n.nspname = 'public' ORDER BY 1, 2`,
		`SELECT version_id, is_applied FROM goose_db_version ORDER BY id`,
		`SELECT id, lock_count, event_seq, head_hash, last_now, next_workspace_id, min_client_version FROM instance`,
	} {
		out = append(out, rows(t, st, q)...)
	}
	for _, table := range rows(t, st, `SELECT table_name FROM information_schema.tables WHERE table_schema = 'public' ORDER BY 1`) {
		for _, n := range rows(t, st, `SELECT COUNT(*) FROM "`+table+`"`) {
			out = append(out, table+" rows "+n)
		}
	}
	return out
}

func rows(t *testing.T, st *store.Store, q string) []string {
	t.Helper()
	rs, err := st.R.QueryContext(context.Background(), q)
	if err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	defer rs.Close()
	cols, err := rs.Columns()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for rs.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rs.Scan(ptrs...); err != nil {
			t.Fatal(err)
		}
		parts := make([]string, len(vals))
		for i, v := range vals {
			if b, ok := v.([]byte); ok {
				v = string(b)
			}
			parts[i] = fmt.Sprint(v)
		}
		out = append(out, strings.Join(parts, " | "))
	}
	if err := rs.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}
