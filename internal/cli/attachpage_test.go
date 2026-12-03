package cli

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func zipNames(t *testing.T, b []byte) []string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	return names
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// TestAttachPage (R400): baton attach reads a folder with index.html, a
// lone HTML file or a zip with index.html at its root as a page, zips a
// folder the same way each time without its dot-files, puts --still at
// the root as preview.png, warns of each outside address but XML's
// namespaces, passes its own lint, and leaves any other file as before.
func TestAttachPage(t *testing.T) {
	dir := t.TempDir()
	site := filepath.Join(dir, "checkout")
	writeFiles(t, site, map[string]string{
		"index.html":  "<!doctype html><title>Checkout</title><script src=sub/app.js></script>\n",
		"style.css":   "h1 { color: red; }\n",
		"sub/app.js":  "import('https://cdn.example.test/lib.js');\n",
		"logo.svg":    `<svg xmlns="http://www.w3.org/2000/svg"></svg>` + "\n",
		".git/config": "x\n",
		".env":        "x\n",
	})
	pg, ok, err := asPage(site, "")
	if err != nil || !ok {
		t.Fatalf("%v %v", ok, err)
	}
	if pg.name != "checkout.zip" || !slices.Equal(zipNames(t, pg.data), []string{"index.html", "logo.svg", "style.css", "sub/app.js"}) {
		t.Fatalf("%s %v", pg.name, zipNames(t, pg.data))
	}
	if len(pg.warnings) != 1 || !strings.Contains(pg.warnings[0], "sub/app.js names https://cdn.example.test/lib.js") {
		t.Errorf("warnings %q", pg.warnings)
	}
	again, _, _ := asPage(site, "")
	if !bytes.Equal(again.data, pg.data) {
		t.Error("the same folder zipped to other bytes")
	}
	if report, ok := lintLocally(pg.data, pg.name, "", true); !ok {
		t.Errorf("its own lint: %s", report)
	}

	writeFiles(t, dir, map[string]string{"shot.png": "\x89PNG\r\n\x1a\nnot really", "one.html": "<p>one</p>\n", "notes.txt": "plain\n"})
	pg, _, err = asPage(site, filepath.Join(dir, "shot.png"))
	if err != nil || !slices.Contains(zipNames(t, pg.data), "preview.png") {
		t.Fatalf("--still: %v %v", err, zipNames(t, pg.data))
	}
	one, ok, err := asPage(filepath.Join(dir, "one.html"), "")
	if err != nil || !ok || one.name != "one.zip" || !slices.Equal(zipNames(t, one.data), []string{"index.html"}) {
		t.Fatalf("a lone HTML file: %v %v %+v", ok, err, one)
	}
	if err := os.WriteFile(filepath.Join(dir, "page.zip"), one.data, 0o644); err != nil {
		t.Fatal(err)
	}
	if z, ok, err := asPage(filepath.Join(dir, "page.zip"), ""); err != nil || !ok || z.name != "page.zip" {
		t.Fatalf("a page's zip: %v %v", ok, err)
	}
	if _, ok, err := asPage(filepath.Join(dir, "notes.txt"), ""); ok || err != nil {
		t.Errorf("a text file: %v %v", ok, err)
	}
	if _, _, err := asPage(filepath.Join(dir, "notes.txt"), filepath.Join(dir, "shot.png")); err == nil {
		t.Error("--still with a text file passed")
	}
	bare := filepath.Join(dir, "bare")
	writeFiles(t, bare, map[string]string{"app.js": "x\n"})
	if _, _, err := asPage(bare, ""); err == nil || !strings.Contains(err.Error(), "no index.html") {
		t.Errorf("a folder without index.html: %v", err)
	}
	if err := os.Symlink(filepath.Join(dir, "notes.txt"), filepath.Join(site, "link.txt")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := asPage(site, ""); err == nil || !strings.Contains(err.Error(), "link") {
		t.Errorf("a folder with a link: %v", err)
	}
}
