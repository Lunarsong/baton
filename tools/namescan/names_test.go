package namescan

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

// TestVocabulary is the tree scan (R113a, R114c): neither word,
// case-insensitive, as any substring, in the path or the content of any
// tracked file in the product's scope. It prints positions and word numbers
// only.
func TestVocabulary(t *testing.T) {
	root, err := RepoRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	found, read, err := ScanTree(root, Default())
	if err != nil {
		t.Fatal(err)
	}
	if read < 100 {
		t.Fatalf("only %d files read", read)
	}
	report(t, found)
	t.Logf("%d files read", read)
}

// report fails the test with each finding, and a count per file.
func report(t *testing.T, found []Finding) {
	t.Helper()
	if len(found) == 0 {
		return
	}
	perFile := map[string]int{}
	const shown = 200
	for i, f := range found {
		perFile[f.Path]++
		if i < shown {
			t.Error(f)
		}
	}
	files := make([]string, 0, len(perFile))
	for f := range perFile {
		files = append(files, f)
	}
	sort.Strings(files)
	if len(found) > shown {
		t.Errorf("… and %d more", len(found)-shown)
	}
	t.Errorf("%d matches in %d places", len(found), len(files))
}

// seededTree is a scratch checkout: each file's content, by path.
var seededTree = map[string]string{
	"a/clean.txt":                "nothing to see\n",
	"a/hit.txt":                  "line one\nsome xWOMBATy text\n",
	"b/wombat-dir/x.txt":         "clean\n",
	"c/two.go":                   "// pangolins\nvar a = 1 // Wombat\n",
	"docs/phase-2/record.md":     "a wombat in a dated record\n",
	"docs/phase-0/record.md":     "a wombat in a dated record\n",
	"docs/phase-1/review-log.md": "a wombat in a dated record\n",
	"docs/phase-1/design.md":     "a wombat in the design\n",
	"spike/main.go":              "// wombat\n",
	"internal/apitest/testdata/slice1-world.json":                   "{\"label\": \"wombat\"}\n",
	"internal/apitest/testdata/followup-world.json":                 "{\"label\": \"wombat\"}\n",
	"internal/apitest/testdata/guardcases.txt":                      "wombat_case\n",
	"internal/apitest/testdata/followup-configdir/credentials.json": "{\"wombat\": {}}\n",
	"internal/apitest/testdata/slice3-world.json":                   "{\"label\": \"wombat\"}\n",
}

// seededWant is what the scan must report on seededTree.
var seededWant = []string{
	"a/hit.txt:2:7: word 1",
	"b/wombat-dir/x.txt: the path holds word 1",
	"c/two.go:1:4: word 2",
	"c/two.go:2:14: word 1",
	"docs/phase-1/design.md:1:3: word 1",
	"internal/apitest/testdata/followup-configdir/credentials.json:1:3: word 1",
	"internal/apitest/testdata/guardcases.txt:1:1: word 1",
	"internal/apitest/testdata/slice3-world.json:1:12: word 1",
}

func writeTree(t *testing.T, root string) {
	t.Helper()
	for p, c := range seededTree {
		full := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func scanStrings(t *testing.T, root string) []string {
	t.Helper()
	found, _, err := ScanTree(root, NewMatcher(standInWords))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range found {
		got = append(got, f.String())
	}
	sort.Strings(got)
	return got
}

// TestTreeScanSeeded plants the stand-in words in a scratch tree, walked
// with no .git: the matcher reports each place in scope, by path and by
// position, and none of the dated records, the tool's directory or the four
// world files.
func TestTreeScanSeeded(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root)
	if got := scanStrings(t, root); !reflect.DeepEqual(got, seededWant) {
		t.Fatalf("seeded scan:\n got %q\nwant %q", got, seededWant)
	}
}

// TestTreeScanSeededGit is the same scratch tree in a git repository: the
// scan reads what git tracks, so an untracked file is not read.
func TestTreeScanSeededGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	root := t.TempDir()
	writeTree(t, root)
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	git("add", ".")
	if err := os.WriteFile(filepath.Join(root, "untracked-wombat.txt"), []byte("wombat\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	files, tracked, err := TreeFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	if !tracked || len(files) != len(seededTree) {
		t.Fatalf("TreeFiles: tracked %v, %d files, want %d", tracked, len(files), len(seededTree))
	}
	if got := scanStrings(t, root); !reflect.DeepEqual(got, seededWant) {
		t.Fatalf("seeded scan:\n got %q\nwant %q", got, seededWant)
	}
}

// TestInScope pins the scope's exceptions by path.
func TestInScope(t *testing.T) {
	for p, want := range map[string]bool{
		"docs/phase-2/rename-step-plan.md":               false,
		"docs/phase-1/review-log.md":                     false,
		"docs/phase-1/design.md":                         true,
		"docs/phase-1/api-reference.md":                  true,
		"spike/go.mod":                                   false,
		"tools/namescan/namescan.go":                     true,
		"internal/apitest/testdata/followup-world.json":  false,
		"internal/apitest/testdata/guardcases.txt":       true,
		"internal/apitest/testdata/followup-configdir/x": true,
		"README.md":                            true,
		"web/src/fonts/nunito-sans/OFL.txt":    false,
		"web/src/fonts/jetbrains-mono/OFL.txt": false,
		"web/src/fonts/fonts.css":              true,
		"web/src/fonts/nunito-sans/OFL.md":     true,
		"web/src/fonts/jetbrains-mono/OFL.md":  true,
		"deploy/aws/README.md":                 false,
		"deployment.md":                        true,
	} {
		if got := InScope(p); got != want {
			t.Errorf("InScope(%q) = %v, want %v", p, got, want)
		}
	}
}
