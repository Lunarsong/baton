package namescan

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// The tree scan's scope is the product: everything that describes Baton as
// it is (R114a). Paths are slash-separated and relative to the repository's
// root.

// DatedRecords are outside the scope: the work records, which keep their
// dates and their words (R114d; R115a, ruling 25). A trailing
// slash names a directory.
var DatedRecords = []string{
	"docs/phase-0/",
	"docs/phase-1/review-log.md",
	"docs/phase-2/",
	"spike/",
}

// OperatorDeploys are outside the scope: one operator's deployment kit,
// its own words for its own cloud, not a description of Baton.
var OperatorDeploys = []string{
	"deploy/",
}

// WorldFixtures are the four converted world files. Their user text keeps
// every byte (PS-03), so the tree scan passes over exactly these four and
// the residue scan reads them through its allowlist (R115a, ruling 11). Everything
// else in their directory is read as any file.
var WorldFixtures = []string{
	"internal/apitest/testdata/slice1-world.json",
	"internal/apitest/testdata/slice2a-world.json",
	"internal/apitest/testdata/slice2b-world.json",
	"internal/apitest/testdata/followup-world.json",
}

// ThirdPartyTexts are licences of bundled third-party work, which must stay
// word for word (R124). They are named by exact path; nothing of Baton's own
// is passed over this way.
var ThirdPartyTexts = []string{
	"web/src/fonts/jetbrains-mono/OFL.txt",
	"web/src/fonts/nunito-sans/OFL.txt",
}

// walkSkips are left out of a walk of a checkout that has no .git: build
// output, dependencies and local data, as .gitignore leaves them out.
var walkSkips = []string{".git/", "web/node_modules/", "web/dist/", "tools/openapi/node_modules/", "bin/", "dist/", "tmp/", "baton-data/"}

// InScope reports whether the tree scan reads the path.
func InScope(rel string) bool {
	for _, list := range [][]string{DatedRecords, OperatorDeploys} {
		for _, p := range list {
			if rel == p || (strings.HasSuffix(p, "/") && strings.HasPrefix(rel, p)) {
				return false
			}
		}
	}
	for _, list := range [][]string{WorldFixtures, ThirdPartyTexts} {
		for _, p := range list {
			if rel == p {
				return false
			}
		}
	}
	return true
}

// A Finding is one match: where it is, and which word it matched, by
// number. It never holds the matched text.
type Finding struct {
	Path string // relative path, or a data set's name
	Line int    // 1-based; 0 when the match is in the path itself
	Col  int    // 1-based byte column
	Word int
	What string // for the residue scan: the place in the data
}

func (f Finding) String() string {
	switch {
	case f.What != "":
		return fmt.Sprintf("%s: %s holds word %d", f.Path, f.What, f.Word)
	case f.Line == 0:
		return fmt.Sprintf("%s: the path holds word %d", f.Path, f.Word)
	default:
		return fmt.Sprintf("%s:%d:%d: word %d", f.Path, f.Line, f.Col, f.Word)
	}
}

// RepoRoot returns the nearest directory at or above dir that holds go.mod.
func RepoRoot(dir string) (string, error) {
	d, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(d, "go.mod")); err == nil {
			return d, nil
		}
		parent := filepath.Dir(d)
		if parent == d {
			return "", errors.New("no go.mod above " + dir)
		}
		d = parent
	}
}

// TreeFiles lists the files the tree scan considers under root: what git
// tracks when root has a .git (a directory, or a worktree's file), else a
// walk of the checkout. Paths are slash-separated and sorted. git runs with
// GIT_OPTIONAL_LOCKS=0, so the scan never takes the index lock a commit in
// the same checkout needs.
func TreeFiles(root string) (files []string, tracked bool, err error) {
	if _, err := os.Stat(filepath.Join(root, ".git")); err == nil {
		cmd := exec.Command("git", "-C", root, "ls-files", "-z")
		cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			return nil, true, fmt.Errorf("git ls-files: %v: %s", err, strings.TrimSpace(stderr.String()))
		}
		for _, f := range bytes.Split(out, []byte{0}) {
			if len(f) > 0 {
				files = append(files, string(f))
			}
		}
		sort.Strings(files)
		return files, true, nil
	}
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		if d.IsDir() {
			for _, s := range walkSkips {
				if rel+"/" == s {
					return filepath.SkipDir
				}
			}
			if d.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		files = append(files, rel)
		return nil
	})
	sort.Strings(files)
	return files, false, err
}

// ScanTree reads every file of TreeFiles that InScope keeps, its path and its
// content, and returns every match. A tracked file missing from the work
// tree is skipped, as are directories (a tracked submodule or symlink to
// one).
func ScanTree(root string, m *Matcher) ([]Finding, int, error) {
	files, _, err := TreeFiles(root)
	if err != nil {
		return nil, 0, err
	}
	var out []Finding
	read := 0
	for _, rel := range files {
		if !InScope(rel) {
			continue
		}
		for _, x := range m.Find([]byte(rel)) {
			out = append(out, Finding{Path: rel, Line: 0, Col: x.Offset + 1, Word: x.Word})
		}
		p := filepath.Join(root, filepath.FromSlash(rel))
		st, err := os.Stat(p)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return nil, read, err
		}
		if st.IsDir() {
			continue
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, read, err
		}
		read++
		out = append(out, findLines(rel, b, m)...)
	}
	return out, read, nil
}

// findLines returns b's matches with their lines and columns.
func findLines(name string, b []byte, m *Matcher) []Finding {
	ms := m.Find(b)
	if len(ms) == 0 {
		return nil
	}
	out := make([]Finding, 0, len(ms))
	line, lineStart, pos := 1, 0, 0
	for _, x := range ms {
		for ; pos < x.Offset; pos++ {
			if b[pos] == '\n' {
				line++
				lineStart = pos + 1
			}
		}
		out = append(out, Finding{Path: name, Line: line, Col: x.Offset - lineStart + 1, Word: x.Word})
	}
	return out
}
