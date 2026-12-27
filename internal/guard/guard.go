// Package guard names the code that enforces each of Baton's invariants, so
// that a test build can switch one guard off and show that its test then
// fails.
//
// Each package declares its own guards:
//
//	var rowVersion = guard.Declare("row_version", "updates ignore expected_version")
//	...
//	if !rowVersion.Off() { q += " AND version = ?" }
//
// In an ordinary build every guard is on and Off is a constant false, so the
// compiler removes the disabled branches. Only a build with the "guardtest"
// tag reads BATON_GUARD_OFF, a comma-separated list of guard names to switch
// off (see off_guardtest.go). scripts/guard-check.sh builds the tests that
// way and runs each case listed in a package's guardcases.txt.
package guard

import (
	"fmt"
	"runtime"
	"sort"
	"strings"
	"sync"
)

// EnvVar names the variable a guardtest build reads.
const EnvVar = "BATON_GUARD_OFF"

// Guard is one declared guard.
type Guard struct{ name string }

// Name returns the guard's name.
func (g Guard) Name() string { return g.name }

var (
	mu       sync.Mutex
	declared = map[string]Info{}
)

// Declare registers a guard and what switching it off means. A name may be
// declared once in a binary: two packages declaring the same name panic at
// start, so guard names never collide across work packages.
func Declare(name, meaning string) Guard {
	if name == "" || meaning == "" {
		panic("guard.Declare: a guard needs a name and a meaning")
	}
	mu.Lock()
	defer mu.Unlock()
	if _, dup := declared[name]; dup {
		panic(fmt.Sprintf("guard.Declare: %q is declared twice", name))
	}
	declared[name] = Info{Name: name, Meaning: meaning, Package: callerPackage()}
	return Guard{name: name}
}

// Declared returns every guard declared in this binary, sorted by name, with
// what switching it off means.
func Declared() []Info {
	mu.Lock()
	defer mu.Unlock()
	out := make([]Info, 0, len(declared))
	for _, i := range declared {
		out = append(out, i)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Info describes a declared guard. Package is the import path of the package
// that declares it.
type Info struct {
	Name    string
	Meaning string
	Package string
}

// callerPackage is the import path of the package that called Declare: its
// function's name up to the first dot after the last slash.
func callerPackage() string {
	pc, _, _, ok := runtime.Caller(2)
	if !ok {
		return ""
	}
	fn := runtime.FuncForPC(pc).Name()
	slash := strings.LastIndex(fn, "/") + 1
	pkg, _, _ := strings.Cut(fn[slash:], ".")
	return fn[:slash] + pkg
}

func isDeclared(name string) bool {
	mu.Lock()
	defer mu.Unlock()
	_, ok := declared[name]
	return ok
}
