//go:build guardtest

package main

import (
	"fmt"
	"os"
	"sort"
	"strings"
)

// guards lists every guard of the names check that a test build may switch
// off, with what removing it means. guardcases.txt names the test that fails
// without each one.
//
// The tool keeps its own switch rather than importing internal/guard, because
// the fixed import graph lets tools/* import only app, api and client. The
// switch works as internal/guard's does: the guardtest tag, BATON_GUARD_OFF,
// and a name this binary does not declare is an error.
var guards = map[string]string{
	"names_tracked":          "tracked files are not read",
	"names_staged":           "the staged version of a tracked file that differs from the work tree is not read",
	"names_untracked":        "untracked files that .gitignore does not exclude are not read",
	"names_paths":            "file and directory names are not checked",
	"names_bundle":           "the built UI bundle under web/dist is not read",
	"names_require_bundle":   "--require-bundle passes when web/dist holds no bundle",
	"names_openapi":          "api/openapi.json is read only when git tracks it or leaves it unignored",
	"names_seed":             "the output of baton seed dump is not read",
	"names_seed_required":    "a seed dump that fails or prints nothing is skipped instead of failing the check",
	"names_history_blobs":    "--history reads no blob",
	"names_history_messages": "--history reads no commit or annotated tag",
	"names_history_refs":     "--history checks no branch or tag name",
	"names_history_paths":    "--history checks no path in the trees",
	"names_fold":             "matching is case-sensitive",
	"names_separators":       "an entry matches only as written: no space, hyphen or underscore variants, no line wrap",
	"names_redact":           "output lines are printed without redaction, so a path or ref name holding a name is printed whole",
	"names_list_union":       "only the first list source that holds an entry is read",
	"names_list_comments":    "a line starting with # is an entry, not a comment",
	"names_list_unreadable":  "a BATON_NAMES_FILE that cannot be read counts as no list instead of failing",
	"names_no_list":          "with no list the check passes (exit 0) instead of reporting it skipped (exit 3)",
	"names_tracked_list":     "a list file that git tracks is not refused",
	"names_unignored_list":   "a list file inside the work tree that .gitignore does not exclude is not refused",
}

var guardsOff = func() map[string]bool {
	off := map[string]bool{}
	for _, name := range strings.Split(os.Getenv("BATON_GUARD_OFF"), ",") {
		if name = strings.TrimSpace(name); name != "" {
			off[name] = true
		}
	}
	return off
}()

// guardOff reports whether BATON_GUARD_OFF names the guard. A name the code
// asks about but never declared is a bug in this package.
func guardOff(name string) bool {
	if _, ok := guards[name]; !ok {
		panic(fmt.Sprintf("guardOff: unknown guard %q", name))
	}
	return guardsOff[name]
}

// checkGuardEnv reports a BATON_GUARD_OFF entry that names no guard of this
// binary: a misspelt case, or a case run against the wrong package's test
// binary, would otherwise pass with every guard on.
func checkGuardEnv() error {
	var unknown []string
	for n := range guardsOff {
		if _, ok := guards[n]; !ok {
			unknown = append(unknown, n)
		}
	}
	if len(unknown) == 0 {
		return nil
	}
	sort.Strings(unknown)
	return fmt.Errorf("BATON_GUARD_OFF names guards the names check does not declare: %s", strings.Join(unknown, ", "))
}
