// Command checknames is the names check: it looks for the names of the
// projects that led to Baton in this repository and in what it produces
// (design appendix G15; slice 1 plan, section 8). scripts/check-names builds
// and runs it.
//
// It restricts nothing in Baton's UI, API or data. It only reads the
// repository, and it prints positions, never a name.
//
// # The list
//
// The list is the union, in this order, of the file named by
// BATON_NAMES_FILE, the file .private-names at the repository root (which
// .gitignore excludes), and the newline-separated BATON_NAMES variable, meant
// for a CI secret. A line is one entry. Blank lines, and lines whose first
// non-space character is #, are ignored. Entries are numbered from 1 across
// the union, and the check reports an entry by that number. It refuses to run
// if git tracks a list file, or if a list file inside the work tree is not
// ignored, since the next "git add" would commit it.
//
// # Matching
//
// Matching is case-insensitive under Unicode simple case folding, the folding
// Go's regexp and strings.EqualFold use. Full-folding expansions are not
// equated (ß and "ss", for one), so list such a name in both spellings. A
// space, hyphen or underscore inside an entry matches any run of whitespace,
// hyphens and underscores, or nothing, so "Project Name" also catches
// "ProjectName", "project-name", "PROJECT_NAME" and the name wrapped across
// two lines. Text inside compressed files is not seen.
//
// # What it scans
//
//   - every tracked file as it is in the work tree, so uncommitted edits are
//     caught, and the staged version of every tracked file whose work-tree
//     copy differs from it;
//   - every untracked file that .gitignore does not exclude;
//   - the built UI bundle under web/dist/ (required with --require-bundle);
//   - api/openapi.json;
//   - the output of "baton seed dump" (built with "go run ./cmd/baton", or
//     the binary given by --baton; --skip-seed-dump leaves it out);
//   - with --history: every blob, commit and annotated tag reachable from any
//     ref, every path in those trees, and every ref name.
//
// The path of every file it scans is checked too.
//
// # Output and exit codes
//
// One line per match, "<source>:<line> matches list entry <n>", or
// "<source>:path" and "<source>:name" for a path or ref name, then a count.
// Every output line passes through the same matcher, and any text that
// matches an entry is replaced by "[#n]", so no output line holds a name.
//
// Exit codes: 0 clean, 1 matches, 2 refused or failed, 3 no list available
// ("skipped: list not available").
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	exitClean   = 0
	exitMatches = 1
	exitFailed  = 2
	exitNoList  = 3
)

func main() {
	os.Exit(run(os.Args[1:], os.Getenv, os.Stdout, os.Stderr))
}

type options struct {
	repo          string
	history       bool
	requireBundle bool
	skipSeedDump  bool
	baton         string
}

// run is the whole check. getenv supplies BATON_NAMES and BATON_NAMES_FILE, so
// a test never reads the caller's real list.
func run(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	var o options
	fs := flag.NewFlagSet("checknames", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&o.repo, "repo", ".", "a directory inside the repository to check")
	fs.BoolVar(&o.history, "history", false, "also scan every blob, commit and tag reachable from any ref, every path in that history, and every ref name")
	fs.BoolVar(&o.requireBundle, "require-bundle", false, "fail unless web/dist holds a built UI bundle")
	fs.BoolVar(&o.skipSeedDump, "skip-seed-dump", false, "leave out the output of baton seed dump (for a tree where it cannot be built yet)")
	fs.StringVar(&o.baton, "baton", "", "a built baton binary to run seed dump with (default: go run ./cmd/baton)")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return exitClean
		}
		return exitFailed
	}
	p := &printer{out: stdout, err: stderr}
	if fs.NArg() > 0 {
		p.fail("checknames: takes no arguments besides its flags (see -h)")
		return exitFailed
	}
	// The seed dump runs in the repository root, so a relative --baton is
	// fixed to the caller's directory first.
	if o.baton != "" {
		abs, err := filepath.Abs(o.baton)
		if err != nil {
			p.fail("checknames: --baton: the path cannot be resolved")
			return exitFailed
		}
		o.baton = abs
	}

	root, err := repoRoot(o.repo)
	if err != nil {
		p.fail("checknames: --repo is not inside a git work tree")
		return exitFailed
	}

	lst, err := loadList(root, getenv)
	if err != nil {
		p.fail("checknames: " + err.Error())
		return exitFailed
	}
	if err := checkListFiles(root, lst); err != nil {
		p.fail("checknames: refusing to run: " + err.Error())
		return exitFailed
	}
	if len(lst.names) == 0 && !guardOff("names_no_list") {
		p.say("skipped: list not available")
		return exitNoList
	}
	m, err := newMatcher(lst.names)
	if err != nil {
		p.fail("checknames: " + err.Error())
		return exitFailed
	}
	p.m = m
	p.say("names check: %s", lst.describe())

	s := newScanner(root, m, p)
	if err := s.scanAll(o); err != nil {
		p.fail("checknames: " + err.Error())
		return exitFailed
	}
	for _, line := range s.summary() {
		p.say("%s", line)
	}
	if s.matches == 1 {
		p.say("1 match")
	} else {
		p.say("%d matches", s.matches)
	}
	if s.matches > 0 {
		return exitMatches
	}
	return exitClean
}

// printer writes every output line through the matcher's redaction once the
// list is loaded. Before that it prints only fixed text.
type printer struct {
	out, err io.Writer
	m        *matcher
}

func (p *printer) clean(s string) string {
	if p.m == nil {
		return s
	}
	return p.m.redact(s)
}

func (p *printer) say(format string, a ...any) {
	fmt.Fprintln(p.out, p.clean(fmt.Sprintf(format, a...)))
}

func (p *printer) fail(msg string) {
	for _, line := range strings.Split(strings.TrimRight(msg, "\n"), "\n") {
		fmt.Fprintln(p.err, p.clean(line))
	}
}
