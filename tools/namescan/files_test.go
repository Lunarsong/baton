package namescan

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

// TestBundle is the bundle scan (RS-C02):
// neither word in the path or the content of any file of the built UI,
// web/dist, which baton embeds and serves. It skips when no bundle is
// built; with BATON_REQUIRE_BUNDLE=1, as check-all sets after the UI's
// build, a missing bundle fails.
func TestBundle(t *testing.T) {
	root, err := RepoRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	found, read, err := ScanDir(filepath.Join(root, "web", "dist"), "web/dist", Default())
	if err != nil {
		t.Fatal(err)
	}
	if read == 0 {
		if os.Getenv("BATON_REQUIRE_BUNDLE") == "1" {
			t.Fatal("no UI bundle in web/dist: run npm --prefix web run build first")
		}
		t.Skip("no UI bundle in web/dist")
	}
	report(t, found)
	t.Logf("%d files read", read)
}

// TestBundleSeeded plants the stand-in words in a scratch bundle: the scan
// reports each by path, line and column, a word in a file's path too, and
// leaves .keep out.
func TestBundleSeeded(t *testing.T) {
	dist := t.TempDir()
	for p, c := range map[string]string{
		".keep":                    "wombat\n",
		"index.html":               "<title>Baton</title>\n",
		"assets/index-Ab12.js":     "const a=1;\nfunction x(){return\"Pangolins\"}const wombat=2\n",
		"assets/wombat-Cd34.css":   ".clean{}\n",
		"assets/fonts/plain.woff2": "\x00\x01wOmBaT\x02",
	} {
		full := filepath.Join(dist, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	found, read, err := ScanDir(dist, "web/dist", NewMatcher(standInWords))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range found {
		got = append(got, f.String())
	}
	sort.Strings(got)
	want := []string{
		"web/dist/assets/fonts/plain.woff2:1:3: word 1",
		"web/dist/assets/index-Ab12.js:2:21: word 2",
		"web/dist/assets/index-Ab12.js:2:38: word 1",
		"web/dist/assets/wombat-Cd34.css: the path holds word 1",
	}
	if read != 4 || !reflect.DeepEqual(got, want) {
		t.Fatalf("seeded bundle: read %d\n got %q\nwant %q", read, got, want)
	}
	if found, read, err := ScanDir(filepath.Join(dist, "missing"), "x", Default()); err != nil || read != 0 || len(found) != 0 {
		t.Fatalf("a missing directory: %v %d %v", found, read, err)
	}
}

// TestRecordedPages scans what the pages sent and showed in Playwright's
// run of 98-vocabulary (RC2-06): every
// request's path, every JSON body and every page's visible text, as the
// spec records them in the file BATON_RECORDED_PAGES names, one record per
// line. It skips without BATON_RECORDED_PAGES; with it, a missing or empty
// file fails, since the spec then recorded nothing.
func TestRecordedPages(t *testing.T) {
	p := os.Getenv("BATON_RECORDED_PAGES")
	if p == "" {
		t.Skip("BATON_RECORDED_PAGES is not set: no recorded run to scan")
	}
	found, size, err := ScanFile(p, "recorded pages", Default())
	if err != nil {
		t.Fatalf("reading the recorded pages: %v", err)
	}
	if size == 0 {
		t.Fatal("the recorded pages are empty: the spec recorded nothing")
	}
	report(t, found)
	t.Logf("%d bytes read", size)
}

// TestRecordedPagesSeeded plants the stand-in words in a scratch recording:
// the scan reports each by line and column, never its text.
func TestRecordedPagesSeeded(t *testing.T) {
	p := filepath.Join(t.TempDir(), "recorded.jsonl")
	rec := `{"page":"/w/PA/team","kind":"text","value":"Connections"}` + "\n" +
		`{"page":"/w/PA/team","kind":"request","value":"GET /v1/wombats?limit=50"}` + "\n" +
		`{"page":"/admin","kind":"body","value":{"PANGOLINS":[]}}` + "\n"
	if err := os.WriteFile(p, []byte(rec), 0o600); err != nil {
		t.Fatal(err)
	}
	found, size, err := ScanFile(p, "recorded pages", NewMatcher(standInWords))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range found {
		got = append(got, f.String())
	}
	want := []string{"recorded pages:2:56: word 1", "recorded pages:3:42: word 2"}
	if size != int64(len(rec)) || !reflect.DeepEqual(got, want) {
		t.Fatalf("seeded recording: %d bytes\n got %q\nwant %q", size, got, want)
	}
}
