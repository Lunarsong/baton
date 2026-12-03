package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The names in these tests are invented for them. None is the name of a real
// product, company or repository.
var testNames = []string{"Ember Quill", "Vexbarrow", "Ærnwick"}

func TestMain(m *testing.M) {
	// Keep git away from the developer's configuration and from any
	// repository the tests were started in: a git hook sets GIT_DIR and
	// GIT_INDEX_FILE, which would point the throwaway repositories' commands
	// at the real one.
	for _, v := range []string{
		"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY",
		"GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_COMMON_DIR", "GIT_NAMESPACE",
		"GIT_PREFIX", "GIT_CEILING_DIRECTORIES", "BATON_NAMES", "BATON_NAMES_FILE",
	} {
		os.Unsetenv(v)
	}
	for k, v := range map[string]string{
		"GIT_CONFIG_GLOBAL":   os.DevNull,
		"GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME":     "Test",
		"GIT_AUTHOR_EMAIL":    "",
		"GIT_COMMITTER_NAME":  "Test",
		"GIT_COMMITTER_EMAIL": "",
		"GIT_TERMINAL_PROMPT": "0",
	} {
		os.Setenv(k, v)
	}
	if err := checkGuardEnv(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}

type repo struct {
	t   *testing.T
	dir string
}

// newRepo makes a throwaway repository with one clean commit. Its .gitignore
// excludes the list file, the UI bundle and ignored/, as the real one does.
func newRepo(t *testing.T) *repo {
	t.Helper()
	r := &repo{t: t, dir: t.TempDir()}
	r.git("init", "-q", "-b", "main")
	r.write(".gitignore", "/.private-names\n/web/dist/\n/ignored/\n")
	r.write("README.md", "A clean repository for the names check's tests.\n")
	r.commitAll("Start")
	return r
}

func (r *repo) git(args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", append([]string{"-C", r.dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

func (r *repo) write(rel, content string) {
	r.t.Helper()
	full := filepath.Join(r.dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r *repo) remove(rel string) {
	r.t.Helper()
	if err := os.RemoveAll(filepath.Join(r.dir, filepath.FromSlash(rel))); err != nil {
		r.t.Fatal(err)
	}
}

func (r *repo) commitAll(msg string) {
	r.t.Helper()
	r.git("add", "-A")
	r.git("commit", "-q", "--allow-empty", "-m", msg)
}

type result struct {
	code  int
	out   string
	lines []string
}

// check runs the names check in-process on the repository. env replaces the
// process environment for BATON_NAMES and BATON_NAMES_FILE.
func (r *repo) check(env map[string]string, args ...string) result {
	r.t.Helper()
	var buf bytes.Buffer
	code := run(append([]string{"--repo", r.dir}, args...), func(k string) string { return env[k] }, &buf, &buf)
	res := result{code: code, out: buf.String()}
	res.lines = strings.Split(strings.TrimRight(res.out, "\n"), "\n")
	return res
}

// scan is check without the seed dump, which a throwaway repository cannot
// build.
func (r *repo) scan(env map[string]string, args ...string) result {
	r.t.Helper()
	return r.check(env, append([]string{"--skip-seed-dump"}, args...)...)
}

func names(list ...string) map[string]string {
	return map[string]string{"BATON_NAMES": strings.Join(list, "\n")}
}

func (res result) wantCode(t *testing.T, code int) {
	t.Helper()
	if res.code != code {
		t.Fatalf("exit code %d, want %d; output:\n%s", res.code, code, res.out)
	}
}

func (res result) wantLine(t *testing.T, line string) {
	t.Helper()
	for _, l := range res.lines {
		if l == line {
			return
		}
	}
	t.Errorf("output lacks the line %q; output:\n%s", line, res.out)
}

func (res result) wantLineMatching(t *testing.T, pattern string) {
	t.Helper()
	re := regexp.MustCompile(pattern)
	for _, l := range res.lines {
		if re.MatchString(l) {
			return
		}
	}
	t.Errorf("output lacks a line matching %q; output:\n%s", pattern, res.out)
}

// matchLines returns the lines that report a match.
func (res result) matchLines() []string {
	var out []string
	for _, l := range res.lines {
		if strings.Contains(l, " matches list entry ") {
			out = append(out, l)
		}
	}
	return out
}

// wantNoLeak fails if any output line holds a name, under a comparison that
// does not use the matcher being tested: lower case, with spaces, hyphens and
// underscores removed.
func (res result) wantNoLeak(t *testing.T, list ...string) {
	t.Helper()
	norm := func(s string) string {
		return strings.NewReplacer(" ", "", "-", "", "_", "", "\t", "").Replace(strings.ToLower(s))
	}
	for _, l := range res.lines {
		for _, name := range list {
			if strings.Contains(norm(l), norm(name)) {
				t.Errorf("an output line holds list entry %q: %q", name, l)
			}
		}
	}
}

// Section 8: planted matches in a tracked file and in an untracked, unignored
// one are both reported, by position only. An ignored file is not read.
func TestPlantedMatchesReported(t *testing.T) {
	r := newRepo(t)
	r.write("notes.md", "Intro\n\nThe ember-quill importer.\n")
	r.commitAll("Add notes")
	r.write("draft.txt", "Draft\nVEXBARROW totals\n")      // untracked, not ignored
	r.write("ignored/scratch.txt", "Vexbarrow, ignored\n") // excluded by .gitignore

	res := r.scan(names(testNames...))
	res.wantCode(t, exitMatches)
	res.wantLine(t, "notes.md:3 matches list entry 1")
	res.wantLine(t, "draft.txt:2 matches list entry 2")
	res.wantLine(t, "2 matches")
	if got := res.matchLines(); len(got) != 2 {
		t.Errorf("want exactly 2 match lines, got %q", got)
	}
	res.wantNoLeak(t, testNames...)
}

// A clean repository passes and says what it scanned and what it did not.
func TestCleanRepositoryPasses(t *testing.T) {
	r := newRepo(t)
	res := r.scan(names(testNames...))
	res.wantCode(t, exitClean)
	res.wantLine(t, "names check: 3 list entries (1-3 from BATON_NAMES)")
	res.wantLineMatching(t, `^scanned: 2 tracked files$`)
	res.wantLineMatching(t, `^not scanned: web/dist \(no built UI bundle\); api/openapi\.json \(not present\); baton seed dump \(--skip-seed-dump\); history \(run with --history\)$`)
	res.wantLine(t, "0 matches")
}

// A plain "git commit" commits the staged version, so it is read when the
// work tree differs from it.
func TestStagedVersionScanned(t *testing.T) {
	r := newRepo(t)
	r.write("notes.md", "Clean notes.\n")
	r.commitAll("Add notes")
	r.write("notes.md", "Vexbarrow notes.\n")
	r.git("add", "notes.md")
	r.write("notes.md", "Clean notes again.\n") // the work tree is clean; the index is not

	res := r.scan(names(testNames...))
	res.wantCode(t, exitMatches)
	res.wantLine(t, "notes.md (staged):1 matches list entry 2")
	if got := res.matchLines(); len(got) != 1 {
		t.Errorf("want exactly 1 match line, got %q", got)
	}
}

// A staged match whose line stands unchanged in the work tree is reported
// once, for the work tree; a staged line the work tree no longer has is
// reported for the staged version.
func TestStagedVersionNotRepeated(t *testing.T) {
	r := newRepo(t)
	r.write("notes.md", "Clean notes.\n")
	r.commitAll("Add notes")
	r.write("notes.md", "Vexbarrow notes.\nThe ember quill draft.\n")
	r.git("add", "notes.md")
	r.write("notes.md", "Vexbarrow notes.\nA clean second line.\n")

	res := r.scan(names(testNames...))
	res.wantCode(t, exitMatches)
	res.wantLine(t, "notes.md:1 matches list entry 2")
	res.wantLine(t, "notes.md (staged):2 matches list entry 1")
	if got := res.matchLines(); len(got) != 2 {
		t.Errorf("want exactly 2 match lines, got %q", got)
	}
}

// File and directory names are checked, and printed with the name replaced.
func TestPathNamesChecked(t *testing.T) {
	r := newRepo(t)
	r.write("docs/vexbarrow/plan.md", "Clean.\n")
	r.write("docs/vexbarrow/later.md", "Clean.\n")
	r.commitAll("Add plans")
	r.write("Ember_Quill.txt", "Clean.\n") // untracked

	res := r.scan(names(testNames...))
	res.wantCode(t, exitMatches)
	res.wantLine(t, "docs/[#2]:path matches list entry 2") // once for the directory, not per file
	res.wantLine(t, "[#1].txt:path matches list entry 1")
	if got := res.matchLines(); len(got) != 2 {
		t.Errorf("want exactly 2 match lines, got %q", got)
	}
	res.wantNoLeak(t, testNames...)
}

// Matching folds case under Unicode simple case folding: the Kelvin sign
// matches K, and Æ matches æ.
func TestMatchingFoldsCase(t *testing.T) {
	r := newRepo(t)
	r.write("fold.txt", "\u212Ailnworth line\næRNWICK line\nvexBARROW line\n")
	r.commitAll("Add folding cases")

	res := r.scan(names("Kilnworth", "Ærnwick", "Vexbarrow"))
	res.wantCode(t, exitMatches)
	res.wantLine(t, "fold.txt:1 matches list entry 1")
	res.wantLine(t, "fold.txt:2 matches list entry 2")
	res.wantLine(t, "fold.txt:3 matches list entry 3")
}

// A space, hyphen or underscore in an entry also matches nothing, a hyphen,
// an underscore, other whitespace, or a line wrap.
func TestMatchingSeparatorVariants(t *testing.T) {
	r := newRepo(t)
	r.write("variants.txt", strings.Join([]string{
		"EmberQuill",        // 1: spaces removed
		"ember-quill",       // 2: hyphen
		"EMBER_QUILL",       // 3: underscore
		"Ember",             // 4: wrapped across lines 4 and 5
		"   Quill",          // 5
		"Ember\u00a0Quill",  // 6: no-break space
		"embers quill",      // 7: not a match
		"slate harbor",      // 8: the entry is written with an underscore
		"SlateHarbor",       // 9
		"ember quill again", // 10: as written
	}, "\n")+"\n")
	r.commitAll("Add variants")

	res := r.scan(names("Ember Quill", "Slate_Harbor"))
	res.wantCode(t, exitMatches)
	for _, line := range []int{1, 2, 3, 4, 6, 10} {
		res.wantLine(t, "variants.txt:"+strconv.Itoa(line)+" matches list entry 1")
	}
	res.wantLine(t, "variants.txt:8 matches list entry 2")
	res.wantLine(t, "variants.txt:9 matches list entry 2")
	if got := res.matchLines(); len(got) != 8 {
		t.Errorf("want exactly 8 match lines, got %q", got)
	}
}

// No output line holds a name: not a path, not a ref name, not an error.
func TestOutputNeverHoldsAnEntry(t *testing.T) {
	r := newRepo(t)
	r.write("docs/vexbarrow-notes/ember-quill.md", "Ærnwick\n")
	r.commitAll("Add the Ember Quill notes")
	r.git("branch", "feature/ærnwick-totals")
	r.git("tag", "vexbarrow-1")
	r.write("Ember Quill draft.txt", "untracked\n")

	res := r.scan(names(testNames...), "--history")
	res.wantCode(t, exitMatches)
	if len(res.matchLines()) < 6 {
		t.Errorf("want at least 6 match lines; output:\n%s", res.out)
	}
	res.wantNoLeak(t, testNames...)
}

// The list is the union of BATON_NAMES_FILE, .private-names and BATON_NAMES,
// numbered in that order.
func TestListSourcesUnion(t *testing.T) {
	r := newRepo(t)
	listFile := filepath.Join(t.TempDir(), "names.txt") // outside the repository
	if err := os.WriteFile(listFile, []byte("Ember Quill\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.write(".private-names", "# private list\nVexbarrow\n")
	r.write("all.txt", "ember quill\nvexbarrow\nærnwick\n")
	r.commitAll("Add all three")

	res := r.scan(map[string]string{"BATON_NAMES_FILE": listFile, "BATON_NAMES": "Ærnwick"})
	res.wantCode(t, exitMatches)
	res.wantLine(t, "names check: 3 list entries (1 from BATON_NAMES_FILE, 2 from .private-names, 3 from BATON_NAMES)")
	res.wantLine(t, "all.txt:1 matches list entry 1")
	res.wantLine(t, "all.txt:2 matches list entry 2")
	res.wantLine(t, "all.txt:3 matches list entry 3")
}

// Comment lines and blank lines are not entries, and do not take a number.
func TestListCommentsAndBlankLinesIgnored(t *testing.T) {
	r := newRepo(t)
	r.write("doc.md", "# Ember notes\nNothing to see.\nvexbarrow\n")
	r.commitAll("Add doc")

	res := r.scan(names("# Ember notes", "", "   ", "Vexbarrow"))
	res.wantCode(t, exitMatches)
	res.wantLine(t, "names check: 1 list entry (1 from BATON_NAMES)")
	res.wantLine(t, "doc.md:3 matches list entry 1")
	if got := res.matchLines(); len(got) != 1 {
		t.Errorf("want exactly 1 match line, got %q", got)
	}
}

// Without any list the check is skipped, exit 3, so a run without the list is
// never taken for a pass.
func TestNoListExits3(t *testing.T) {
	r := newRepo(t)
	r.write("doc.md", "Vexbarrow\n")
	r.commitAll("Add doc")

	for _, env := range []map[string]string{nil, names("# only a comment", "")} {
		res := r.scan(env)
		res.wantCode(t, exitNoList)
		if res.out != "skipped: list not available\n" {
			t.Errorf("output %q, want exactly the skip line", res.out)
		}
	}
}

// A BATON_NAMES_FILE that cannot be read fails the check, without printing
// its path, which may itself hold a name.
func TestUnreadableListFileFails(t *testing.T) {
	r := newRepo(t)
	missing := filepath.Join(t.TempDir(), "vexbarrow-names.txt")
	res := r.scan(map[string]string{"BATON_NAMES_FILE": missing, "BATON_NAMES": "Vexbarrow"})
	res.wantCode(t, exitFailed)
	if !strings.Contains(res.out, "BATON_NAMES_FILE is set but the file cannot be read") {
		t.Errorf("output does not explain the failure:\n%s", res.out)
	}
	res.wantNoLeak(t, "Vexbarrow")
}

// The check refuses to run while git tracks a list file, whichever source
// names it.
func TestTrackedListFileRefused(t *testing.T) {
	t.Run("private-names", func(t *testing.T) {
		r := newRepo(t)
		r.write(".private-names", "Vexbarrow\n")
		r.git("add", "-f", ".private-names")
		r.git("commit", "-q", "-m", "Track the list by mistake")

		res := r.scan(nil)
		res.wantCode(t, exitFailed)
		if !strings.Contains(res.out, "refusing to run: git tracks the list file (.private-names)") {
			t.Errorf("output does not refuse the tracked list:\n%s", res.out)
		}
		res.wantNoLeak(t, "Vexbarrow")
	})
	t.Run("deleted-but-tracked", func(t *testing.T) {
		// Only the index holds it, so only the tracked-file check sees it:
		// git counts no tracked file as ignored, but a missing file is not
		// checked for that.
		r := newRepo(t)
		r.write(".private-names", "Vexbarrow\n")
		r.git("add", "-f", ".private-names")
		r.git("commit", "-q", "-m", "Track the list by mistake")
		r.remove(".private-names")

		res := r.scan(names("Vexbarrow"))
		res.wantCode(t, exitFailed)
		if !strings.Contains(res.out, "refusing to run: git tracks the list file (.private-names)") {
			t.Errorf("output does not refuse the tracked list:\n%s", res.out)
		}
	})
	t.Run("names-file", func(t *testing.T) {
		r := newRepo(t)
		r.write("lists/names.txt", "Vexbarrow\n")
		r.commitAll("Track a list file")

		res := r.scan(map[string]string{"BATON_NAMES_FILE": filepath.Join(r.dir, "lists", "names.txt")})
		res.wantCode(t, exitFailed)
		if !strings.Contains(res.out, "refusing to run: git tracks the list file (the file named by BATON_NAMES_FILE)") {
			t.Errorf("output does not refuse the tracked list:\n%s", res.out)
		}
		res.wantNoLeak(t, "Vexbarrow")
	})
}

// A list file inside the work tree that .gitignore does not exclude is
// refused: the next "git add" would commit it.
func TestUnignoredListFileRefused(t *testing.T) {
	r := newRepo(t)
	r.write("names.txt", "Vexbarrow\n") // untracked, not ignored

	res := r.scan(map[string]string{"BATON_NAMES_FILE": filepath.Join(r.dir, "names.txt")})
	res.wantCode(t, exitFailed)
	if !strings.Contains(res.out, "refusing to run: the list file (the file named by BATON_NAMES_FILE) is inside the work tree and .gitignore does not exclude it") {
		t.Errorf("output does not refuse the unignored list:\n%s", res.out)
	}
}

// A list kept inside .git is accepted: git never adds what lies there.
func TestListFileInsideGitDirAccepted(t *testing.T) {
	r := newRepo(t)
	listFile := filepath.Join(r.dir, ".git", "info", "names")
	if err := os.WriteFile(listFile, []byte("Vexbarrow\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.write("doc.md", "vexbarrow\n")
	r.commitAll("Add doc")

	res := r.scan(map[string]string{"BATON_NAMES_FILE": listFile})
	res.wantCode(t, exitMatches)
	res.wantLine(t, "doc.md:1 matches list entry 1")
}

// --history reads what the work tree no longer holds: blobs, commit and tag
// objects, ref names and the paths in every tree.
func TestHistoryMode(t *testing.T) {
	t.Run("blob", func(t *testing.T) {
		r := newRepo(t)
		r.write("old/notes.md", "line one\nVexbarrow pricing\n")
		r.commitAll("Add notes")
		r.remove("old")
		r.commitAll("Remove notes")

		r.scan(names(testNames...)).wantCode(t, exitClean)
		res := r.scan(names(testNames...), "--history")
		res.wantCode(t, exitMatches)
		res.wantLineMatching(t, `^blob [0-9a-f]{12} old/notes\.md:2 matches list entry 2$`)
		res.wantNoLeak(t, testNames...)
	})
	t.Run("message", func(t *testing.T) {
		r := newRepo(t)
		r.git("commit", "-q", "--allow-empty", "-m", "Fix the ember quill import")
		r.git("tag", "-a", "v1", "-m", "Release for Ærnwick")

		r.scan(names(testNames...)).wantCode(t, exitClean)
		res := r.scan(names(testNames...), "--history")
		res.wantCode(t, exitMatches)
		res.wantLineMatching(t, `^commit [0-9a-f]{12}:6 matches list entry 1$`)
		res.wantLineMatching(t, `^tag [0-9a-f]{12}:6 matches list entry 3$`)
		res.wantNoLeak(t, testNames...)
	})
	t.Run("ref", func(t *testing.T) {
		r := newRepo(t)
		r.git("branch", "feature/vexbarrow-search")
		r.git("tag", "ember-quill-1")

		r.scan(names(testNames...)).wantCode(t, exitClean)
		res := r.scan(names(testNames...), "--history")
		res.wantCode(t, exitMatches)
		res.wantLine(t, "ref refs/heads/feature/[#2]-search:name matches list entry 2")
		res.wantLine(t, "ref refs/tags/[#1]-1:name matches list entry 1")
		res.wantNoLeak(t, testNames...)
	})
	t.Run("path", func(t *testing.T) {
		r := newRepo(t)
		r.write("archive/Ærnwick.txt", "Clean.\n")
		r.commitAll("Archive")
		r.remove("archive")
		r.commitAll("Drop the archive")

		r.scan(names(testNames...)).wantCode(t, exitClean)
		res := r.scan(names(testNames...), "--history")
		res.wantCode(t, exitMatches)
		res.wantLine(t, "history archive/[#3].txt:path matches list entry 3")
		res.wantNoLeak(t, testNames...)
	})
}

// The built UI bundle is read although .gitignore excludes it, and
// --require-bundle fails when there is none.
func TestBundle(t *testing.T) {
	t.Run("scanned", func(t *testing.T) {
		r := newRepo(t)
		r.write("web/dist/.keep", "")
		r.write("web/dist/assets/app.js", "const a = 1;\nconst title = \"EMBERQUILL\";\n")

		res := r.scan(names(testNames...), "--require-bundle")
		res.wantCode(t, exitMatches)
		res.wantLine(t, "web/dist/assets/app.js:2 matches list entry 1")
		res.wantLineMatching(t, `^scanned: .*1 UI bundle file(,|$)`)
	})
	t.Run("required", func(t *testing.T) {
		r := newRepo(t)
		r.write("web/dist/.keep", "")

		r.scan(names(testNames...)).wantCode(t, exitClean)
		res := r.scan(names(testNames...), "--require-bundle")
		res.wantCode(t, exitFailed)
		if !strings.Contains(res.out, "--require-bundle: web/dist holds no built UI bundle") {
			t.Errorf("output does not explain the failure:\n%s", res.out)
		}
	})
}

// api/openapi.json is read even when git ignores it.
func TestOpenAPIScanned(t *testing.T) {
	r := newRepo(t)
	r.write(".gitignore", "/.private-names\n/web/dist/\n/api/openapi.json\n")
	r.commitAll("Ignore the API file")
	r.write("api/openapi.json", "{\n  \"info\": {\"title\": \"Ærnwick API\"}\n}\n")

	res := r.scan(names(testNames...))
	res.wantCode(t, exitMatches)
	res.wantLine(t, "api/openapi.json:2 matches list entry 3")
}

// The output of "baton seed dump" is read, and a dump that fails or prints
// nothing fails the check rather than passing it.
func TestSeedDump(t *testing.T) {
	fake := func(t *testing.T, body string) string {
		t.Helper()
		p := filepath.Join(t.TempDir(), "baton")
		script := "#!/bin/sh\nif [ \"$1\" = seed ] && [ \"$2\" = dump ]; then\n" + body + "\nfi\nexit 64\n"
		if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	t.Run("scanned", func(t *testing.T) {
		r := newRepo(t)
		bin := fake(t, `printf '{\n  "workspaces": [\n    {"key": "PA", "name": "Vexbarrow"}\n  ]\n}\n'; exit 0`)

		res := r.check(names(testNames...), "--baton", bin)
		res.wantCode(t, exitMatches)
		res.wantLine(t, "baton seed dump:3 matches list entry 2")
	})
	t.Run("relative_path", func(t *testing.T) {
		// The dump runs in the repository root; a relative --baton is taken
		// from the caller's directory all the same.
		r := newRepo(t)
		bin := fake(t, `printf '{"name": "Vexbarrow"}\n'; exit 0`)
		t.Chdir(filepath.Dir(bin))

		res := r.check(names(testNames...), "--baton", "./baton")
		res.wantCode(t, exitMatches)
		res.wantLine(t, "baton seed dump:1 matches list entry 2")
	})
	t.Run("fails_closed", func(t *testing.T) {
		r := newRepo(t)
		for _, body := range []string{"echo broken >&2; exit 1", "exit 0"} {
			res := r.check(names(testNames...), "--baton", fake(t, body))
			res.wantCode(t, exitFailed)
			if !strings.Contains(res.out, "pass --skip-seed-dump to check without it") {
				t.Errorf("output does not explain the failure:\n%s", res.out)
			}
		}
	})
}
