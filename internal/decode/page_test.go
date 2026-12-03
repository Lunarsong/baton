package decode

import (
	"fmt"
	"strings"
	"testing"
)

const pageIndex = `<!doctype html><html><head><title>
  Checkout &amp; pay </title><link rel="stylesheet" href="style.css"></head>
<body><h1>Checkout</h1><script src="app.js"></script></body></html>
`

// TestPage (R400; guards page_paths and page_types): a zip read as a page
// keeps its markup, lints each text and each name, reads its title from
// index.html and its still from preview.png, and refuses a page past its
// caps, without index.html at its root, with a path trick, or with a file
// a page may not hold or whose bytes are not what its name says.
func TestPage(t *testing.T) {
	png := pngWith(t)
	t.Run("a folder's page", func(t *testing.T) {
		f := mustRead(t, zipOf(t, zipMember{"index.html", []byte(pageIndex)}, zipMember{"style.css", []byte("h1 { color: rgb(1, 2, 3); }\n")},
			zipMember{"app.js", []byte("document.querySelector('h1').textContent = 'ran';\n")}, zipMember{"img/", nil},
			zipMember{"img/logo.png", png}, zipMember{"preview.png", png}), Options{Page: true})
		if f.Kind != KindPage || f.MediaType != "application/zip" || !f.Linted || f.Files != 5 || f.Title != "Checkout & pay" || f.Still != PageStill {
			t.Fatalf("%+v", f)
		}
		if !strings.HasPrefix(f.Inside, "5 files: 3 text members") {
			t.Errorf("inside %q", f.Inside)
		}
		var names []string
		for _, x := range f.Texts {
			names = append(names, x.Name)
		}
		if strings.Join(names, ",") != "index.html,style.css,app.js" {
			t.Errorf("texts %v", names)
		}
		if got := textOf(t, f.Texts[0]); got != pageIndex {
			t.Errorf("index.html read as %q", got)
		}
	})
	t.Run("no title, no still", func(t *testing.T) {
		f := mustRead(t, zipOf(t, zipMember{"index.html", []byte("<p>hi</p>\n")}), Options{Page: true})
		if f.Title != "" || f.Still != "" || f.Files != 1 {
			t.Fatalf("%+v", f)
		}
	})
	t.Run("a long title is cut", func(t *testing.T) {
		f := mustRead(t, zipOf(t, zipMember{"index.html", []byte("<title>" + strings.Repeat("ab ", 150) + "</title>")}), Options{Page: true})
		if n := len([]rune(f.Title)); n != MaxPageTitle || !strings.HasSuffix(f.Title, "…") {
			t.Fatalf("%d %q", n, f.Title)
		}
	})
	t.Run("a font only with unlinted binaries", func(t *testing.T) {
		z := zipOf(t, zipMember{"index.html", []byte(pageIndex)}, zipMember{"f.woff2", []byte("wOF2\x00\x01\x00\x00rest")})
		wantRefusal(t, errOf(t, z, Options{Page: true}), 415, "")
		if f := mustRead(t, z, Options{Page: true, UnlintedBinaries: true}); f.Linted || f.Kind != KindPage {
			t.Fatalf("%+v", f)
		}
	})
	t.Run("the same zip is no page without the option", func(t *testing.T) {
		wantRefusal(t, errOf(t, zipOf(t, zipMember{"index.html", []byte(pageIndex)}), Options{}), 415, "")
	})
	index := zipMember{"index.html", []byte(pageIndex)}
	refused := []struct {
		name   string
		file   []byte
		status int
		field  string
	}{
		{"not a zip", []byte(pageIndex), 415, "file"},
		{"no index.html at the root", zipOf(t, zipMember{"site/index.html", []byte(pageIndex)}), 415, "file"},
		{"a parent path", zipOf(t, index, zipMember{"../up.js", []byte("x\n")}), 415, "members[1]"},
		{"an absolute path", zipOf(t, index, zipMember{"/etc/x.js", []byte("x\n")}), 415, "members[1]"},
		{"a dot-file", zipOf(t, index, zipMember{"js/.env.js", []byte("x\n")}), 415, "members[1]"},
		{"a backslash", zipOf(t, index, zipMember{`js\app.js`, []byte("x\n")}), 415, "members[1]"},
		{"one name in two spellings", zipOf(t, index, zipMember{"Index.html", []byte(pageIndex)}), 415, "members[1]"},
		{"a type a page does not hold", zipOf(t, index, zipMember{"tool.exe", []byte("x\n")}), 415, "members[1]"},
		{"text named as a picture", zipOf(t, index, zipMember{"logo.png", []byte("not a picture\n")}), 415, "members[1]"},
		{"a picture named as a script", zipOf(t, index, zipMember{"app.js", png}), 415, "members[1]"},
		{"a jpeg named as a png", zipOf(t, index, zipMember{"logo.png", jpegWith(t)}), 415, "members[1]"},
		{"an archive inside", zipOf(t, index, zipMember{"inner.json", zipOf(t, zipMember{"a.txt", []byte("a\n")})}), 415, "members[1]"},
	}
	for _, c := range refused {
		t.Run(c.name, func(t *testing.T) {
			r := wantRefusal(t, errOf(t, c.file, Options{Page: true, UnlintedBinaries: true}), c.status, "")
			if r.Field != c.field {
				t.Errorf("field %q, want %q: %s", r.Field, c.field, r.Detail)
			}
		})
	}
	t.Run("past 200 files", func(t *testing.T) {
		ms := []zipMember{index}
		for i := range MaxPageFiles {
			ms = append(ms, zipMember{fmt.Sprintf("f%d.txt", i), []byte("x\n")})
		}
		wantRefusal(t, errOf(t, zipOf(t, ms...), Options{Page: true}), 413, LimitPage)
	})
	t.Run("past 50 MB declared", func(t *testing.T) {
		big := []byte(strings.Repeat("a\n", (MaxPageExpanded/2)+1))
		wantRefusal(t, errOf(t, zipOf(t, index, zipMember{"big.txt", big}), Options{Page: true}), 413, LimitPage)
	})
	t.Run("past 50 MB declared, under 100 times its size", func(t *testing.T) {
		// Incompressible padding keeps the zip past a hundredth of what it
		// declares, so the page's own cap refuses it, not the ratio.
		pad := make([]byte, 700<<10)
		for i, x := 0, uint32(1); i < len(pad); i++ {
			x = x*1664525 + 1013904223
			pad[i] = byte(x >> 24)
		}
		big := []byte(strings.Repeat("a\n", (MaxPageExpanded/2)+1))
		wantRefusal(t, errOf(t, zipOf(t, index, zipMember{"big.txt", big}, zipMember{"pad.txt", pad}), Options{Page: true}), 413, LimitPage)
	})
}

// TestPagePath: the names the /pages route serves.
func TestPagePath(t *testing.T) {
	for name, want := range map[string]bool{"index.html": true, "js/app.js": true, "a b.css": true, "": false, "/x": false, "a//b": false,
		"../x": false, "a/../b": false, "./a": false, ".env": false, "a/.git/x": false, `a\b`: false, "c:x": false, "a\x00b": false, "a/": false} {
		if got := PagePath(name); got != want {
			t.Errorf("PagePath(%q) = %v, want %v", name, got, want)
		}
	}
}

func errOf(t testing.TB, b []byte, opt Options) error {
	t.Helper()
	_, err := read(t, b, opt)
	return err
}
