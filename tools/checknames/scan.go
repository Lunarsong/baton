package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	bundleDir   = "web/dist"
	openAPIFile = "api/openapi.json"
	seedSource  = "baton seed dump"
	seedTimeout = 5 * time.Minute
)

type scanner struct {
	root    string
	m       *matcher
	p       *printer
	matches int

	scanned     map[string]bool // work-tree paths already read
	pathChecked map[string]bool // path prefixes already checked for a name
	// workTree holds, per work-tree path, each matching line's entry and
	// text, so a staged version reports only what the work tree lacks.
	workTree   map[string]map[lineKey]bool
	count      map[string]int // what was scanned, for the summary
	notScanned []string
}

func newScanner(root string, m *matcher, p *printer) *scanner {
	return &scanner{
		root:        root,
		m:           m,
		p:           p,
		scanned:     map[string]bool{},
		pathChecked: map[string]bool{},
		workTree:    map[string]map[lineKey]bool{},
		count:       map[string]int{},
	}
}

func (s *scanner) scanAll(o options) error {
	if err := s.scanTracked(); err != nil {
		return err
	}
	if err := s.scanUntracked(); err != nil {
		return err
	}
	if err := s.scanBundle(o.requireBundle); err != nil {
		return err
	}
	if err := s.scanOpenAPI(); err != nil {
		return err
	}
	if err := s.scanSeedDump(o); err != nil {
		return err
	}
	if o.history {
		if err := s.scanHistory(); err != nil {
			return err
		}
	} else {
		s.notScanned = append(s.notScanned, "history (run with --history)")
	}
	return nil
}

// report prints one match. The printer redacts the label.
func (s *scanner) report(label, where string, entry int) {
	s.matches++
	s.p.say("%s:%s matches list entry %d", label, where, entry)
}

// lineHit is one entry matched on one line. A match that spans lines belongs
// to its first line.
type lineHit struct {
	line, entry int
	text        string // the whole first line
}

type lineKey struct {
	entry int
	text  string
}

// findLines returns each line and entry that match, once, in line order.
func (s *scanner) findLines(content []byte) []lineHit {
	var found []lineHit
	seen := map[[2]int]bool{}
	line, pos := 1, 0
	for _, h := range s.m.find(content) {
		line += bytes.Count(content[pos:h.start], []byte{'\n'})
		pos = h.start
		if seen[[2]int{line, h.entry}] {
			continue
		}
		seen[[2]int{line, h.entry}] = true
		start := bytes.LastIndexByte(content[:h.start], '\n') + 1
		end := len(content)
		if i := bytes.IndexByte(content[h.start:], '\n'); i >= 0 {
			end = h.start + i
		}
		found = append(found, lineHit{line: line, entry: h.entry, text: string(content[start:end])})
	}
	sort.SliceStable(found, func(i, j int) bool {
		if found[i].line != found[j].line {
			return found[i].line < found[j].line
		}
		return found[i].entry < found[j].entry
	})
	return found
}

// scanBytes reports each line of content that matches an entry, once per line
// and entry.
func (s *scanner) scanBytes(label string, content []byte) []lineHit {
	hits := s.findLines(content)
	for _, h := range hits {
		s.report(label, fmt.Sprint(h.line), h.entry)
	}
	return hits
}

// checkPath reports each element of a slash-separated path that holds a name,
// once per path prefix, so a directory named after a project is reported once
// rather than once per file inside it.
func (s *scanner) checkPath(prefix, rel string) {
	if guardOff("names_paths") {
		return
	}
	parts := strings.Split(rel, "/")
	for i, part := range parts {
		p := strings.Join(parts[:i+1], "/")
		if s.pathChecked[prefix+p] {
			continue
		}
		s.pathChecked[prefix+p] = true
		if n := s.m.firstEntry(part); n > 0 {
			s.report(prefix+p, "path", n)
		}
	}
}

// scanFile checks a work-tree path and reads the file. A symlink is scanned as
// the target text git stores for it, never followed.
func (s *scanner) scanFile(rel, kind string) error {
	rel = strings.TrimSuffix(rel, "/")
	if s.scanned[rel] {
		return nil
	}
	s.scanned[rel] = true
	s.checkPath("", rel)
	full := filepath.Join(s.root, filepath.FromSlash(rel))
	fi, err := os.Lstat(full)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		// A tracked file deleted in the work tree: its staged version is
		// scanned. Any other file went away after it was listed.
		if kind == "tracked files" {
			s.count["tracked files deleted in the work tree"]++
		}
		return nil
	case err != nil:
		return fmt.Errorf("%s cannot be read: %v", rel, describeFSError(err))
	}
	var content []byte
	switch {
	case fi.Mode()&fs.ModeSymlink != 0:
		target, err := os.Readlink(full)
		if err != nil {
			return fmt.Errorf("%s: the symlink cannot be read: %v", rel, describeFSError(err))
		}
		content = []byte(target)
	case fi.IsDir():
		// An untracked directory git lists whole is a nested repository,
		// which this repository never commits.
		s.count["nested repositories skipped"]++
		return nil
	case !fi.Mode().IsRegular():
		return nil
	default:
		content, err = os.ReadFile(full)
		if err != nil {
			return fmt.Errorf("%s cannot be read: %v", rel, describeFSError(err))
		}
	}
	s.count[kind]++
	keys := map[lineKey]bool{}
	for _, h := range s.scanBytes(rel, content) {
		keys[lineKey{h.entry, h.text}] = true
	}
	s.workTree[rel] = keys
	return nil
}

type indexEntry struct {
	mode, id, path string
}

// scanTracked reads every tracked file from the work tree, then the staged
// version of each tracked file whose work-tree copy differs from it, since a
// plain "git commit" commits that version.
func (s *scanner) scanTracked() error {
	out, err := gitOut(s.root, "ls-files", "-z", "--stage")
	if err != nil {
		return err
	}
	var entries []indexEntry
	byPath := map[string][]indexEntry{}
	for _, rec := range splitZ(out) {
		// "<mode> <id> <stage>\t<path>"
		meta, p, ok := strings.Cut(rec, "\t")
		f := strings.Fields(meta)
		if !ok || len(f) != 3 {
			return fmt.Errorf("git ls-files: unexpected record")
		}
		e := indexEntry{mode: f[0], id: f[1], path: p}
		entries = append(entries, e)
		byPath[p] = append(byPath[p], e)
	}
	if !guardOff("names_tracked") {
		for _, e := range entries {
			if e.mode == "160000" { // a submodule: another repository
				continue
			}
			if err := s.scanFile(e.path, "tracked files"); err != nil {
				return err
			}
		}
	}
	if guardOff("names_staged") {
		return nil
	}
	diff, err := gitOut(s.root, "diff", "--name-only", "-z", "--no-renames", "--no-ext-diff")
	if err != nil {
		return err
	}
	var ids []string
	pathOf := map[string]string{}
	for _, p := range splitZ(diff) {
		for _, e := range byPath[p] {
			if e.mode == "160000" {
				continue
			}
			if _, dup := pathOf[e.id]; !dup {
				ids = append(ids, e.id)
			}
			pathOf[e.id] = p
		}
	}
	// A staged match whose line also stands, unchanged, in the work tree was
	// reported there already; only what the work tree lacks is reported again.
	return catFile(s.root, ids, func(id, typ string, content []byte) error {
		s.count["staged versions"]++
		p := pathOf[id]
		for _, h := range s.findLines(content) {
			if !s.workTree[p][lineKey{h.entry, h.text}] {
				s.report(p+" (staged)", fmt.Sprint(h.line), h.entry)
			}
		}
		return nil
	})
}

// scanUntracked reads every untracked file that no exclude rule ignores: the
// files most likely to be committed next.
func (s *scanner) scanUntracked() error {
	if guardOff("names_untracked") {
		return nil
	}
	out, err := gitOut(s.root, "ls-files", "-z", "--others", "--exclude-standard")
	if err != nil {
		return err
	}
	for _, p := range splitZ(out) {
		if err := s.scanFile(p, "untracked files"); err != nil {
			return err
		}
	}
	return nil
}

// scanBundle reads the built UI under web/dist/, which .gitignore excludes.
func (s *scanner) scanBundle(required bool) error {
	n := 0
	dir := filepath.Join(s.root, filepath.FromSlash(bundleDir))
	if !guardOff("names_bundle") {
		var scanErr error
		err := filepath.WalkDir(dir, func(full string, d fs.DirEntry, err error) error {
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) && full == dir {
					return fs.SkipAll
				}
				return err
			}
			rel, err := filepath.Rel(s.root, full)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			if d.IsDir() || rel == bundleDir+"/.keep" {
				return nil
			}
			n++
			scanErr = s.scanFile(rel, "UI bundle files")
			return scanErr
		})
		if scanErr != nil {
			return scanErr
		}
		if err != nil {
			return fmt.Errorf("%s cannot be read: %v", bundleDir, describeFSError(err))
		}
	}
	if n == 0 {
		if required && !guardOff("names_require_bundle") {
			return fmt.Errorf("--require-bundle: %s holds no built UI bundle; build it with npm ci and npm run build in web/", bundleDir)
		}
		s.notScanned = append(s.notScanned, bundleDir+" (no built UI bundle)")
	}
	return nil
}

// scanOpenAPI reads the generated API description, whether or not git tracks
// or ignores it.
func (s *scanner) scanOpenAPI() error {
	if guardOff("names_openapi") {
		return nil
	}
	if _, err := os.Lstat(filepath.Join(s.root, filepath.FromSlash(openAPIFile))); errors.Is(err, fs.ErrNotExist) {
		s.notScanned = append(s.notScanned, openAPIFile+" (not present)")
		return nil
	}
	return s.scanFile(openAPIFile, "generated API files")
}

// scanSeedDump scans what "baton seed dump" prints: the Basic workspace and
// the --demo data. A dump that fails or prints nothing fails the check, so a
// broken build never passes for a clean seed.
func (s *scanner) scanSeedDump(o options) error {
	if o.skipSeedDump {
		s.notScanned = append(s.notScanned, seedSource+" (--skip-seed-dump)")
		return nil
	}
	if guardOff("names_seed") {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), seedTimeout)
	defer cancel()
	var cmd *exec.Cmd
	how := "go run ./cmd/baton seed dump"
	if o.baton != "" {
		cmd = exec.CommandContext(ctx, o.baton, "seed", "dump")
		how = "--baton BIN seed dump"
	} else {
		cmd = exec.CommandContext(ctx, "go", "run", "./cmd/baton", "seed", "dump")
	}
	cmd.Dir = s.root
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if err == nil && len(bytes.TrimSpace(stdout.Bytes())) == 0 {
		err = errors.New("it printed nothing")
	}
	if err != nil {
		if guardOff("names_seed_required") {
			return nil
		}
		msg := fmt.Sprintf("%s failed (%v); pass --skip-seed-dump to check without it", how, err)
		if e := strings.TrimSpace(stderr.String()); e != "" {
			lines := strings.Split(e, "\n")
			if len(lines) > 10 {
				lines = append(lines[:10], "…")
			}
			msg += "\n" + strings.Join(lines, "\n")
		}
		return errors.New(msg)
	}
	s.count["seed dumps"]++
	s.scanBytes(seedSource, stdout.Bytes())
	return nil
}

// scanHistory scans every ref name, then every object reachable from any ref:
// commits and annotated tags whole (message, author and tagger), the entry
// names of every tree, and every blob.
func (s *scanner) scanHistory() error {
	if !guardOff("names_history_refs") {
		out, err := gitOut(s.root, "for-each-ref", "--format=%(refname)")
		if err != nil {
			return err
		}
		for _, ref := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			if ref == "" {
				continue
			}
			s.count["refs"]++
			if n := s.m.firstEntry(ref); n > 0 {
				s.report("ref "+ref, "name", n)
			}
		}
	}

	out, err := gitOut(s.root, "rev-list", "--objects", "--all")
	if err != nil {
		return err
	}
	var ids []string
	paths := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		id, p, _ := strings.Cut(line, " ")
		if id == "" {
			continue
		}
		if _, dup := paths[id]; dup {
			continue
		}
		ids = append(ids, id)
		paths[id] = p
	}
	return catFile(s.root, ids, func(id, typ string, content []byte) error {
		short := id[:min(12, len(id))]
		switch typ {
		case "commit":
			s.count["commits"]++
			if !guardOff("names_history_messages") {
				s.scanBytes("commit "+short, content)
			}
		case "tag":
			s.count["annotated tags"]++
			if !guardOff("names_history_messages") {
				s.scanBytes("tag "+short, content)
			}
		case "tree":
			s.count["trees"]++
			if !guardOff("names_history_paths") {
				return s.scanTree(paths[id], len(id)/2, content)
			}
		case "blob":
			s.count["blobs"]++
			if !guardOff("names_history_blobs") {
				label := "blob " + short
				if p := paths[id]; p != "" {
					label += " " + p
				}
				s.scanBytes(label, content)
			}
		}
		return nil
	})
}

// scanTree checks the name of each entry of a raw tree object: "<mode>
// <name>\0" followed by the binary object id.
func (s *scanner) scanTree(dir string, idLen int, content []byte) error {
	for len(content) > 0 {
		sp := bytes.IndexByte(content, ' ')
		nul := bytes.IndexByte(content, 0)
		if sp < 0 || nul < sp || nul+1+idLen > len(content) {
			return errors.New("a tree object could not be parsed")
		}
		name := string(content[sp+1 : nul])
		content = content[nul+1+idLen:]
		if n := s.m.firstEntry(name); n > 0 {
			p := path.Join(dir, name)
			if !s.pathChecked["history "+p] {
				s.pathChecked["history "+p] = true
				s.report("history "+p, "path", n)
			}
		}
	}
	return nil
}

// summary says what was scanned and what was not, so a clean result is never
// mistaken for a check of something it did not read.
func (s *scanner) summary() []string {
	order := [][2]string{
		{"tracked files", "tracked file"},
		{"staged versions", "staged version"},
		{"untracked files", "untracked file"},
		{"UI bundle files", "UI bundle file"},
		{"generated API files", "generated API file"},
		{"seed dumps", "seed dump"},
		{"refs", "ref"},
		{"commits", "commit"},
		{"annotated tags", "annotated tag"},
		{"trees", "tree"},
		{"blobs", "blob"},
		{"tracked files deleted in the work tree", "tracked file deleted in the work tree"},
		{"nested repositories skipped", "nested repository skipped"},
	}
	var parts []string
	for _, k := range order {
		switch n := s.count[k[0]]; n {
		case 0:
		case 1:
			parts = append(parts, "1 "+k[1])
		default:
			parts = append(parts, fmt.Sprintf("%d %s", n, k[0]))
		}
	}
	lines := []string{"scanned: " + strings.Join(parts, ", ")}
	if len(s.notScanned) > 0 {
		lines = append(lines, "not scanned: "+strings.Join(s.notScanned, "; "))
	}
	return lines
}
