//go:build guardtest

package lint

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

const thisPackage = "./internal/lint"

// TestMain refuses a BATON_GUARD_OFF that names a guard the lint does not
// declare, as internal/guard does in the packages that use it.
func TestMain(m *testing.M) {
	if err := checkGuardEnv(); err != nil {
		fmt.Fprintln(os.Stderr, "guard:", err)
		os.Exit(3)
	}
	os.Exit(m.Run())
}

type guardCase struct {
	line                   int
	expect, engine, guards string
	pkg, test              string
}

func readGuardCases(t *testing.T) []guardCase {
	t.Helper()
	f, err := os.Open("guardcases.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var cases []guardCase
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Fields(line)
		if len(f) != 5 {
			t.Fatalf("guardcases.txt:%d: want EXPECT ENGINE GUARDS PACKAGE TEST, got %d fields", n, len(f))
		}
		cases = append(cases, guardCase{line: n, expect: f[0], engine: f[1], guards: f[2], pkg: f[3], test: f[4]})
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return cases
}

// TestGuardCases shows, in the spike's guard pattern, that each behaviour's
// test fails without the guard that enforces it: it runs every case of
// guardcases.txt in a fresh test process with its guards switched off.
// scripts/guard-check.sh runs the same cases; this test lets the lint prove
// them alone.
func TestGuardCases(t *testing.T) {
	if os.Getenv("BATON_GUARD_OFF") != "" {
		t.Skip("runs its cases itself; start it with every guard on")
	}
	cases := readGuardCases(t)

	// Every declared guard has a case that fails without it, and every case
	// names declared guards and an existing test of this package.
	listed, err := exec.Command(os.Args[0], "-test.list", ".").Output()
	if err != nil {
		t.Fatalf("listing tests: %v", err)
	}
	tests := map[string]bool{}
	for _, name := range strings.Fields(string(listed)) {
		tests[name] = true
	}
	covered := map[string]bool{}
	for _, c := range cases {
		if c.pkg != thisPackage || c.engine != "none" || (c.expect != "fail" && c.expect != "pass") {
			t.Errorf("guardcases.txt:%d: want EXPECT fail or pass, ENGINE none and PACKAGE %s", c.line, thisPackage)
		}
		for _, g := range strings.Split(c.guards, ",") {
			if _, ok := guards[g]; !ok {
				t.Errorf("guardcases.txt:%d: unknown guard %q", c.line, g)
			}
			if c.expect == "fail" {
				covered[g] = true
			}
		}
		if top, _, _ := strings.Cut(c.test, "/"); !tests[top] {
			t.Errorf("guardcases.txt:%d: no test %s in this package", c.line, top)
		}
	}
	for g := range guards {
		if !covered[g] {
			t.Errorf("guard %s has no case expecting a failure", g)
		}
	}
	if t.Failed() {
		return
	}

	for _, c := range cases {
		parts := strings.Split(c.test, "/")
		for i, p := range parts {
			parts[i] = "^" + regexp.QuoteMeta(p) + "$"
		}
		cmd := exec.Command(os.Args[0], "-test.run", strings.Join(parts, "/"), "-test.count=1", "-test.v")
		cmd.Env = append(os.Environ(), "BATON_GUARD_OFF="+c.guards)
		out, err := cmd.CombinedOutput()
		// Under -test.v the named test's own result line says how it went.
		got := "none"
		switch {
		case strings.Contains(string(out), "--- FAIL: "+c.test+" "):
			got = "fail"
		case err == nil && strings.Contains(string(out), "--- PASS: "+c.test+" "):
			got = "pass"
		}
		mark := "ok"
		if got != c.expect {
			mark = "MISMATCH"
			t.Errorf("guardcases.txt:%d: %s with %s off: expected %s, got %s\n%s", c.line, c.test, c.guards, c.expect, got, out)
		}
		t.Logf("%-8s | expect %-4s | got %-4s | %-26s | %s", mark, c.expect, got, c.guards, c.test)
	}
}

// TestUnknownGuardRefused: a misspelt guard name stops the test binary
// before any test runs, with the words scripts/guard-check.sh looks for.
func TestUnknownGuardRefused(t *testing.T) {
	if os.Getenv("BATON_GUARD_OFF") != "" {
		t.Skip("start it with every guard on")
	}
	cmd := exec.Command(os.Args[0], "-test.run", "^TestRuleTable$", "-test.count=1")
	cmd.Env = append(os.Environ(), "BATON_GUARD_OFF=lint_home_pth")
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "names guards this binary does not declare: lint_home_pth") {
		t.Errorf("a misspelt guard ran: %v\n%s", err, out)
	}
}
