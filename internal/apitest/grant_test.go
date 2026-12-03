package apitest_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"baton/internal/store"
	"baton/internal/testenv"
)

// psql finds psql in PG_BIN, then on PATH.
func psql(t *testing.T) string {
	t.Helper()
	if bin := os.Getenv("PG_BIN"); bin != "" {
		if p := filepath.Join(bin, "psql"); fileExists(p) {
			return p
		}
	}
	p, err := exec.LookPath("psql")
	if err != nil {
		if os.Getenv(testenv.RequirePGEnv) == "1" {
			t.Fatal("psql: not in PG_BIN or on PATH, and BATON_REQUIRE_PG=1 forbids skipping")
		}
		t.Skip("psql: not in PG_BIN or on PATH")
	}
	return p
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// TestGrantScript (appendix G6; slice 4 plan, section 4): scripts/
// pg-grant-runtime.sql, run as the owner after the migrations, gives the
// runtime role every table but event to read and write, event to read and
// append to only, and the redaction function to execute, which no other
// role may; run again, it changes nothing; and it refuses a runtime role
// that owns event.
func TestGrantScript(t *testing.T) {
	dsn := testenv.DSN(t, store.Postgres)
	st, err := store.Open(context.Background(), store.Options{Engine: store.Postgres, DSN: dsn})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_, file, _, _ := runtime.Caller(0)
	script := filepath.Join(filepath.Dir(file), "..", "..", "scripts", "pg-grant-runtime.sql")
	bin := psql(t)
	grant := func(role string) (string, error) {
		out, err := exec.Command(bin, dsn, "-X", "-q", "-v", "runtime="+role, "-f", script).CombinedOutput()
		return string(out), err
	}
	for i := 0; i < 2; i++ {
		if out, err := grant("baton_rt_test"); err != nil {
			t.Fatalf("run %d: %v\n%s", i+1, err, out)
		}
	}
	ctx := context.Background()
	has := func(query string, args ...any) bool {
		var ok bool
		if err := st.R.QueryRowContext(ctx, query, args...).Scan(&ok); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		return ok
	}
	for priv, want := range map[string]bool{"SELECT": true, "INSERT": true, "UPDATE": false, "DELETE": false, "TRUNCATE": false} {
		if got := has("SELECT has_table_privilege('baton_rt_test', 'event', ?)", priv); got != want {
			t.Errorf("event %s: %v, want %v", priv, got, want)
		}
	}
	for _, table := range []string{"ticket", "attachment", "blob_job", "decision_answer"} {
		if !has("SELECT has_table_privilege('baton_rt_test', ?, 'UPDATE')", table) {
			t.Errorf("%s: no UPDATE", table)
		}
	}
	if !has("SELECT has_function_privilege('baton_rt_test', 'baton_redact_event(bigint, bigint, text)', 'EXECUTE')") {
		t.Error("the runtime role cannot redact")
	}
	if has(`SELECT has_function_privilege('public', 'baton_redact_event(bigint, bigint, text)', 'EXECUTE')`) {
		t.Error("every role may run the redaction function")
	}
	// A runtime role that owns event is refused.
	if _, err := st.W.ExecContext(ctx, "CREATE ROLE baton_rt_owner NOLOGIN"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.W.ExecContext(ctx, "ALTER TABLE event OWNER TO baton_rt_owner"); err != nil {
		t.Fatal(err)
	}
	if out, err := grant("baton_rt_owner"); err == nil || !strings.Contains(out, "owns event") {
		t.Errorf("a runtime role owning event: %v\n%s", err, out)
	}
}
