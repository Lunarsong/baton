package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// privateNames is the list file at the repository root; .gitignore excludes it.
const privateNames = ".private-names"

// list is the union of the list sources. names[i] is entry i+1.
type list struct {
	names   []string
	sources []listSource
	// namesFile is the absolute path BATON_NAMES_FILE names, or "".
	namesFile string
}

type listSource struct {
	label       string
	first, last int // entry numbers, 1-based; last < first when the source is empty
}

// loadList reads the three sources in order. It never puts a list file's path
// or an entry into an error, since neither has been checked yet.
func loadList(root string, getenv func(string) string) (*list, error) {
	l := &list{}
	add := func(label string, text string) {
		src := listSource{label: label, first: len(l.names) + 1}
		l.names = append(l.names, parseEntries(text)...)
		src.last = len(l.names)
		l.sources = append(l.sources, src)
	}
	// With the names_list_union guard off, only the first source that holds
	// an entry is read.
	done := func() bool { return guardOff("names_list_union") && len(l.names) > 0 }

	if p := getenv("BATON_NAMES_FILE"); p != "" {
		abs, err := filepath.Abs(p)
		if err != nil {
			return nil, errors.New("BATON_NAMES_FILE: the path cannot be resolved")
		}
		l.namesFile = abs
		b, err := os.ReadFile(abs)
		switch {
		case err == nil:
			add("BATON_NAMES_FILE", string(b))
		case guardOff("names_list_unreadable"):
			// Treated as if the variable were unset.
		default:
			return nil, fmt.Errorf("BATON_NAMES_FILE is set but the file cannot be read (%s); fix the path or unset it", describeFSError(err))
		}
	}
	if !done() {
		b, err := os.ReadFile(filepath.Join(root, privateNames))
		switch {
		case err == nil:
			add(privateNames, string(b))
		case errors.Is(err, fs.ErrNotExist):
		default:
			return nil, fmt.Errorf("%s exists but cannot be read (%s)", privateNames, describeFSError(err))
		}
	}
	if !done() {
		if v := getenv("BATON_NAMES"); v != "" {
			add("BATON_NAMES", v)
		}
	}
	return l, nil
}

// parseEntries returns one entry per line, leaving out blank lines, comments
// (a line whose first non-space character is #) and lines with nothing but
// separators, which could match nothing.
func parseEntries(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#") && !guardOff("names_list_comments") {
			continue
		}
		if len(entryWords(line)) == 0 {
			continue
		}
		out = append(out, line)
	}
	return out
}

// describe says how many entries came from each source, by number, never by
// content or path.
func (l *list) describe() string {
	var parts []string
	for _, s := range l.sources {
		switch {
		case s.last < s.first:
			parts = append(parts, "none from "+s.label)
		case s.last == s.first:
			parts = append(parts, fmt.Sprintf("%d from %s", s.first, s.label))
		default:
			parts = append(parts, fmt.Sprintf("%d-%d from %s", s.first, s.last, s.label))
		}
	}
	n := len(l.names)
	noun := "entries"
	if n == 1 {
		noun = "entry"
	}
	return fmt.Sprintf("%d list %s (%s)", n, noun, strings.Join(parts, ", "))
}

// checkListFiles refuses a list file that git tracks, wherever it is, and a
// list file inside the work tree that .gitignore does not exclude. It checks
// .private-names even when the file is absent from the work tree, since the
// index may still hold it.
func checkListFiles(root string, l *list) error {
	type candidate struct{ label, path string }
	cands := []candidate{{privateNames, filepath.Join(root, privateNames)}}
	if l.namesFile != "" {
		cands = append(cands, candidate{"the file named by BATON_NAMES_FILE", l.namesFile})
	}
	for _, c := range cands {
		rel, inside := relInside(root, c.path)
		if !inside {
			continue
		}
		if !guardOff("names_tracked_list") {
			out, err := gitOut(root, "ls-files", "-z", "--cached", "--", ":(literal)"+rel)
			if err != nil {
				return err
			}
			if len(out) > 0 {
				return fmt.Errorf("git tracks the list file (%s). Remove it from the index with git rm --cached, keep it untracked, and rewrite any commit that holds it", c.label)
			}
		}
		if guardOff("names_unignored_list") {
			continue
		}
		if _, err := os.Lstat(c.path); err != nil {
			continue
		}
		ignored, err := gitIgnored(root, rel)
		if err != nil {
			return err
		}
		if !ignored {
			return fmt.Errorf("the list file (%s) is inside the work tree and .gitignore does not exclude it, so the next git add would commit it. Ignore it or move it outside the repository", c.label)
		}
	}
	return nil
}

// relInside reports p's path relative to root, slash-separated, and whether p
// lies inside root and outside its .git directory. The directory part of p is
// resolved through symlinks, as git resolves root, but the last element is
// not, so a symlink inside the work tree counts as inside.
func relInside(root, p string) (string, bool) {
	dir, base := filepath.Split(filepath.Clean(p))
	if d, err := filepath.EvalSymlinks(dir); err == nil {
		dir = d
	}
	if r, err := filepath.EvalSymlinks(root); err == nil {
		root = r
	}
	rel, err := filepath.Rel(root, filepath.Join(dir, base))
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", false
	}
	rel = filepath.ToSlash(rel)
	// git never adds what lies inside its own directory, so a list kept there
	// (.git/info, say) is as safe as one outside the work tree.
	if rel == ".git" || strings.HasPrefix(rel, ".git/") {
		return "", false
	}
	return rel, true
}

// describeFSError names the failure without the path it carries.
func describeFSError(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return "unreadable"
}
