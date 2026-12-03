//go:build guardtest

package guard

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
)

var (
	envOnce sync.Once
	envOff  map[string]bool
)

func offSet() map[string]bool {
	envOnce.Do(func() {
		envOff = map[string]bool{}
		for _, n := range strings.Split(os.Getenv(EnvVar), ",") {
			if n = strings.TrimSpace(n); n != "" {
				envOff[n] = true
			}
		}
	})
	return envOff
}

var checkOnce sync.Once

// Off reports whether BATON_GUARD_OFF names this guard. Its first call checks
// that every name in the variable is declared in this binary, and stops the
// process if one is not: a misspelt case, or a case run against the wrong
// package, would otherwise "fail as expected" or pass with every guard on.
// By the first call every package's guards are declared, since packages
// declare them in their variable initialisers.
func (g Guard) Off() bool {
	checkOnce.Do(func() {
		if err := CheckEnv(); err != nil {
			fmt.Fprintln(os.Stderr, "guard:", err)
			os.Exit(3)
		}
	})
	return offSet()[g.name]
}

// Disabled lists the guards BATON_GUARD_OFF switches off, sorted.
func Disabled() []string {
	var out []string
	for n := range offSet() {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// CheckEnv reports a BATON_GUARD_OFF entry that names no guard declared in
// this binary: a misspelt case, or a case run against the wrong package's
// test binary, would otherwise pass with every guard on. testenv.ForEach
// fails the test on it.
func CheckEnv() error {
	var unknown []string
	for n := range offSet() {
		if !isDeclared(n) {
			unknown = append(unknown, n)
		}
	}
	if len(unknown) == 0 {
		return nil
	}
	sort.Strings(unknown)
	return fmt.Errorf("%s names guards this binary does not declare: %s", EnvVar, strings.Join(unknown, ", "))
}
