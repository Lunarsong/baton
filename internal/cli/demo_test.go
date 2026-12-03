package cli_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// demo/slice-1.sh asked for PostgreSQL without BATON_TEST_PG_URL fails at
// once, after printing its engine and before building or serving anything,
// so a PostgreSQL run can never quietly run SQLite (plan section 10); an
// unknown engine is refused the same way.
func TestDemoNeedsThePostgresURL(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is not installed")
	}
	script, err := filepath.Abs(filepath.Join("..", "..", "demo", "slice-1.sh"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args       []string
		engine, in string
	}{
		{[]string{"--engine", "postgres"}, "postgres", "BATON_TEST_PG_URL"},
		{[]string{"--engine=postgres", "--keep"}, "postgres", "BATON_TEST_PG_URL"},
		{[]string{"--engine", "mysql"}, "mysql", "sqlite or postgres"},
	} {
		tmp := t.TempDir()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		cmd := exec.CommandContext(ctx, bash, append([]string{script}, tc.args...)...)
		var env []string
		for _, kv := range os.Environ() {
			if !strings.HasPrefix(kv, "BATON_TEST_PG_URL=") && !strings.HasPrefix(kv, "TMPDIR=") {
				env = append(env, kv)
			}
		}
		cmd.Env = append(env, "TMPDIR="+tmp)
		var out, errb bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &errb
		start := time.Now()
		err := cmd.Run()
		cancel()
		ee, ok := err.(*exec.ExitError)
		if !ok || ee.ExitCode() != 2 {
			t.Fatalf("demo %v: %v, want exit 2\nstdout: %s\nstderr: %s", tc.args, err, out.String(), errb.String())
		}
		if first, _, _ := strings.Cut(out.String(), "\n"); first != "engine: "+tc.engine {
			t.Fatalf("demo %v printed %q first", tc.args, first)
		}
		if !strings.Contains(errb.String(), tc.in) {
			t.Fatalf("demo %v: stderr does not mention %s: %s", tc.args, tc.in, errb.String())
		}
		if d := time.Since(start); d > 5*time.Second {
			t.Fatalf("demo %v took %v to refuse", tc.args, d)
		}
		if entries, _ := os.ReadDir(tmp); len(entries) != 0 {
			t.Fatalf("demo %v made %d temporary entries before refusing", tc.args, len(entries))
		}
	}
}
