package decode

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"html"
	"io"
	"io/fs"
	"path"
	"strings"
	"unicode/utf8"

	"baton/internal/guard"
)

// An interactive page (R400): an agent's HTML with its CSS, scripts and
// pictures, kept as one zip with index.html at its root and served under
// /pages/ in a sandbox. A page's files are read as an archive's members
// are, each text linted and each name a field, but its markup is kept, and
// only the files a page may hold are: each named by its extension and
// checked against its bytes.
const (
	// MaxPageFiles and MaxPageExpanded bound a page: 200 files, 50 MB
	// expanded, inside an archive's caps.
	MaxPageFiles    = 200
	MaxPageExpanded = 50 << 20
	// MaxPageTitle is a page's title, in characters.
	MaxPageTitle = 200
	// PageIndex is the file a page opens on, and PageStill the picture its
	// card shows when its root holds one.
	PageIndex = "index.html"
	PageStill = "preview.png"
	// LimitPage names a page's caps in a refusal.
	LimitPage = "page"
)

var (
	guardPagePaths = guard.Declare("page_paths", "a page's file names are not checked, so a path with .., an absolute path, a dot-file or a link is kept")
	guardPageTypes = guard.Declare("page_types", "a page's files are not checked against the types a page may hold and their bytes, so any file is kept")
)

type pageClass int

const (
	pageText pageClass = iota
	pagePicture
	pageFont
)

type pageType struct {
	mediaType string
	class     pageClass
}

// pageTypes are the files a page may hold, by extension, and the type
// each is served as.
var pageTypes = map[string]pageType{
	".html":  {"text/html; charset=utf-8", pageText},
	".htm":   {"text/html; charset=utf-8", pageText},
	".css":   {"text/css; charset=utf-8", pageText},
	".js":    {"text/javascript; charset=utf-8", pageText},
	".mjs":   {"text/javascript; charset=utf-8", pageText},
	".json":  {"application/json", pageText},
	".svg":   {"image/svg+xml", pageText},
	".txt":   {"text/plain; charset=utf-8", pageText},
	".md":    {"text/markdown; charset=utf-8", pageText},
	".png":   {"image/png", pagePicture},
	".jpg":   {"image/jpeg", pagePicture},
	".jpeg":  {"image/jpeg", pagePicture},
	".gif":   {"image/gif", pagePicture},
	".webp":  {"image/webp", pagePicture},
	".woff2": {"font/woff2", pageFont},
}

// PageType is the type a page's file is served as, by its extension; ok
// is false for a file a page may not hold.
func PageType(name string) (mediaType string, ok bool) {
	t, ok := pageTypes[strings.ToLower(path.Ext(name))]
	return t.mediaType, ok
}

// PagePath reports whether name is a plain relative path a page may hold:
// valid UTF-8 of at most 255 bytes, no control character, backslash or
// colon, no leading slash, and no empty, ".", ".." or dot-file segment.
// The server's /pages route serves only names that pass it.
func PagePath(name string) bool {
	if name == "" || len(name) > 255 || !utf8.ValidString(name) || strings.HasPrefix(name, "/") {
		return false
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f || r == '\\' || r == ':' {
			return false
		}
	}
	for _, seg := range strings.Split(name, "/") {
		if seg == "" || strings.HasPrefix(seg, ".") {
			return false
		}
	}
	return true
}

// readPage reads a zip as a page: at most MaxPageFiles files and
// MaxPageExpanded declared, each name a plain relative path, each file of
// a type a page holds and its bytes that type, index.html at the root.
func readPage(r io.ReaderAt, size int64, opt Options) (*File, error) {
	if n, ok := zipEntries(r, size); ok && n > MaxPageFiles {
		return nil, pageTooLarge(fmt.Sprintf("The page holds %d entries, past %d files.", n, MaxPageFiles))
	}
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, unsupported("file", "The page's zip could not be read: "+err.Error()+".", "Attach a whole zip file.")
	}
	if len(zr.File) > MaxPageFiles {
		return nil, pageTooLarge(fmt.Sprintf("The page holds %d entries, past %d files.", len(zr.File), MaxPageFiles))
	}
	var declared uint64
	for _, zf := range zr.File {
		declared += zf.UncompressedSize64
		if declared > MaxPageExpanded || declared > uint64(max(size, 1))*MaxRatio {
			return nil, pageTooLarge(fmt.Sprintf("The page declares more than %d MB expanded, or %d times its zip's size.", MaxPageExpanded>>20, MaxRatio))
		}
	}
	e := &expansion{size: size}
	f := &File{MediaType: "application/zip", Kind: KindPage, Linted: true}
	if zr.Comment != "" {
		f.Fields = append(f.Fields, Field{Field: "zip comment", Value: toUTF8([]byte(zr.Comment))})
	}
	seen := map[string]string{}
	var members []*member
	index := -1
	for i, zf := range zr.File {
		field := fmt.Sprintf("members[%d]", i)
		f.Fields = append(f.Fields, Field{Field: field + ".name", Value: toUTF8([]byte(zf.Name))})
		if zf.Comment != "" {
			f.Fields = append(f.Fields, Field{Field: field + ".comment", Value: toUTF8([]byte(zf.Comment))})
		}
		dir := strings.HasSuffix(zf.Name, "/")
		name := strings.TrimSuffix(zf.Name, "/")
		if !guardPagePaths.Off() {
			if !PagePath(name) || zf.Mode()&fs.ModeSymlink != 0 {
				return nil, pageRefused(field, fmt.Sprintf("The page's file %q is not a plain relative path: no .., no absolute path, no dot-file, no link.", toUTF8([]byte(zf.Name))),
					"Keep the page's files inside its folder, under plain names.")
			}
			low := strings.ToLower(name)
			if other, ok := seen[low]; ok {
				return nil, pageRefused(field, fmt.Sprintf("The page holds %s and %s, one name in two spellings.", other, name),
					"Keep one of them.")
			}
			seen[low] = name
		}
		if dir || zf.FileInfo().IsDir() {
			continue
		}
		if zf.Flags&0x1 != 0 {
			return nil, unsupported(field, fmt.Sprintf("The page's file %s is encrypted, so the lint cannot read it.", name), "Attach it unencrypted.")
		}
		m, err := readPageFile(zf, e, field, name, opt)
		if err != nil {
			return nil, archiveErr(err)
		}
		members = append(members, m)
		f.Files++
		switch name {
		case PageIndex:
			index = len(members) - 1
		case PageStill:
			if m.kind == KindImage {
				f.Still = PageStill
			}
		}
	}
	if index < 0 {
		return nil, unsupported("file", "The page has no index.html at its root.",
			"Put the page's first file at the folder's root as index.html.")
	}
	f.Title = members[index].title
	finishArchive(f, members)
	f.Inside = plural(f.Files, "file", "files") + ": " + f.Inside
	return f, nil
}

// readPageFile reads one of a page's files: a text as text, its markup
// kept; a picture under ruling 33's rules, its bytes the type its
// extension names; a WOFF2 font only where unlinted binaries are on.
func readPageFile(zf *zip.File, e *expansion, field, name string, opt Options) (*member, error) {
	rc, err := zf.Open()
	if err != nil {
		return nil, unsupported(field, fmt.Sprintf("The page's file %s could not be read: %v.", name, err),
			"Attach a zip whose files are stored or deflated.")
	}
	head, err := readHead(rc)
	rc.Close()
	if err != nil {
		return nil, err
	}
	first := true
	open := func() io.Reader {
		rc, err := zf.Open()
		if err != nil {
			return errReader{err}
		}
		if first {
			first = false
			return &counted{r: rc, e: e}
		}
		return io.LimitReader(rc, MaxPageExpanded)
	}
	if guardPageTypes.Off() {
		return &member{kind: KindOther}, nil
	}
	t, ok := pageTypes[strings.ToLower(path.Ext(name))]
	if !ok {
		return nil, unsupported(field, fmt.Sprintf("The page's file %s is of a type a page does not hold.", name),
			"A page holds HTML, CSS, JavaScript, JSON, SVG, text, PNG, JPEG, GIF, WebP and WOFF2 files: remove it from the folder.")
	}
	notType := func(what string) *Refusal {
		return unsupported(field, fmt.Sprintf("The page's file %s is not %s, as its name says.", name, what),
			"Give the file the extension of what it holds, or remove it.")
	}
	switch t.class {
	case pagePicture:
		mt := isImage(head)
		if mt != t.mediaType {
			return nil, notType("a " + strings.TrimPrefix(t.mediaType, "image/") + " picture")
		}
		img, err := readImage(open(), field+": ", mt)
		if err != nil {
			return nil, err
		}
		return &member{kind: KindImage, fields: img.Fields}, nil
	case pageFont:
		if !bytes.HasPrefix(head, []byte("wOF2")) {
			return nil, notType("a WOFF2 font")
		}
		if !opt.UnlintedBinaries {
			return nil, unsupported(field, fmt.Sprintf("The page's font %s is no text, so the lint cannot read it.", name),
				"Remove it and let the page use the system's fonts; a workspace admin may turn on unlinted binaries.")
		}
		_, _ = io.Copy(io.Discard, open())
		return &member{kind: KindOther}, nil
	}
	if isImage(head) != "" || isArchive(head) {
		return nil, notType("text")
	}
	txt, err := readTextAs(head, open, field, name, "", true)
	if err != nil {
		return nil, err
	}
	m := &member{kind: KindText, texts: txt.Texts}
	if name == PageIndex {
		rd, err := txt.Texts[0].Open()
		if err != nil {
			return nil, err
		}
		m.title = pageTitle(rd)
		rd.Close()
	}
	return m, nil
}

// pageTitle is the text of the first <title> in an HTML file's first 64
// KB, its entities decoded and its spaces collapsed, at most MaxPageTitle
// characters; "" when it has none.
func pageTitle(r io.Reader) string {
	b, _ := io.ReadAll(io.LimitReader(r, 64<<10))
	low := bytes.ToLower(b)
	i := bytes.Index(low, []byte("<title"))
	if i < 0 {
		return ""
	}
	j := bytes.IndexByte(low[i:], '>')
	if j < 0 {
		return ""
	}
	start := i + j + 1
	end := bytes.Index(low[start:], []byte("</title"))
	if end < 0 {
		return ""
	}
	t := strings.Join(strings.Fields(html.UnescapeString(string(b[start:start+end]))), " ")
	if utf8.RuneCountInString(t) > MaxPageTitle {
		t = string([]rune(t)[:MaxPageTitle-1]) + "…"
	}
	return t
}

func pageTooLarge(detail string) *Refusal {
	return tooLarge(LimitPage, "file", detail, "Keep a page to 200 files and 50 MB.")
}

func pageRefused(field, detail, fix string) *Refusal {
	return unsupported(field, detail, fix)
}

// ErrNoPageFile is OpenPageFile's answer for a name the page does not
// hold as a file under the page's rules.
var ErrNoPageFile = errors.New("decode: the page holds no such file")

// OpenPageFile opens one of a stored page's files by its exact name, with
// its expanded size and the type it is served as. A name that is no plain
// relative path, a directory, a link or a type a page may not hold is
// ErrNoPageFile, as an absent one is.
func OpenPageFile(r io.ReaderAt, size int64, name string) (rc io.ReadCloser, n int64, mediaType string, err error) {
	mediaType, ok := PageType(name)
	if !PagePath(name) || !ok {
		return nil, 0, "", ErrNoPageFile
	}
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, 0, "", err
	}
	for _, zf := range zr.File {
		if zf.Name != name {
			continue
		}
		if zf.FileInfo().IsDir() || zf.Mode()&fs.ModeSymlink != 0 || zf.Flags&0x1 != 0 {
			return nil, 0, "", ErrNoPageFile
		}
		rc, err := zf.Open()
		if err != nil {
			return nil, 0, "", err
		}
		return rc, int64(zf.UncompressedSize64), mediaType, nil
	}
	return nil, 0, "", ErrNoPageFile
}
