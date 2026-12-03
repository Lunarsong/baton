package cli

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"baton/internal/api"
	"baton/internal/decode"
)

// An interactive page (R400) from baton attach: a folder with index.html
// at its root is zipped, a lone HTML file becomes a one-file page, and a
// zip with index.html at its root is sent as one. --still puts a picture
// at the page's root as preview.png, which its card shows.

// pageUpload is a page ready to send: its zip, the name it is sent under,
// and the outside addresses its files name.
type pageUpload struct {
	data     []byte
	name     string
	warnings []string
}

// asPage reads path as a page when it is one: a directory, an .html or
// .htm file, or a zip whose root holds index.html. ok is false for any
// other file, which attaches as before. still names a picture to put at
// the page's root as preview.png.
func asPage(p string, still string) (pu *pageUpload, ok bool, err error) {
	st, err := os.Stat(p)
	if err != nil {
		return nil, false, err
	}
	files := map[string][]byte{}
	base := filepath.Base(p)
	ext := strings.ToLower(filepath.Ext(p))
	switch {
	case st.IsDir():
		if files, err = readPageFolder(p); err != nil {
			return nil, false, err
		}
		if _, ok := files[decode.PageIndex]; !ok {
			return nil, false, fmt.Errorf("%s has no index.html at its root, so it is no page. Fix: put the page's first file there as index.html", base)
		}
	case ext == ".html" || ext == ".htm":
		b, err := readCapped(p)
		if err != nil {
			return nil, false, err
		}
		files[decode.PageIndex] = b
		base = strings.TrimSuffix(base, filepath.Ext(base))
	case ext == ".zip":
		b, err := readCapped(p)
		if err != nil {
			return nil, false, err
		}
		zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
		if err != nil || !zipHas(zr, decode.PageIndex) {
			if still != "" {
				return nil, false, fmt.Errorf("--still names a page's preview, and %s is no page: it has no index.html at its root", base)
			}
			return nil, false, nil
		}
		if still != "" {
			return nil, false, fmt.Errorf("--still goes with a folder or an HTML file; put preview.png at the zip's root instead")
		}
		return &pageUpload{data: b, name: base, warnings: outsideAddresses(zipTexts(zr))}, true, nil
	default:
		if still != "" {
			return nil, false, fmt.Errorf("--still names a page's preview, and %s is no folder, HTML file or zip with index.html", base)
		}
		return nil, false, nil
	}
	if still != "" {
		b, err := readCapped(still)
		if err != nil {
			return nil, false, err
		}
		files[decode.PageStill] = b
	}
	data, err := zipPage(files)
	if err != nil {
		return nil, false, err
	}
	if len(data) > api.AttachmentMax {
		return nil, false, fmt.Errorf("the page zips to %d MB, over the %d MB upload limit. Fix: make its pictures smaller", len(data)>>20, api.AttachmentMax>>20)
	}
	return &pageUpload{data: data, name: base + ".zip", warnings: outsideAddresses(files)}, true, nil
}

// readPageFolder reads a folder's files by their slash-separated paths
// under it, leaving out dot-files and dot-directories and refusing a link.
func readPageFolder(dir string) (map[string][]byte, error) {
	files := map[string][]byte{}
	var total int64
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == dir {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("the page's folder holds a link, %s; a page holds plain files. Fix: copy the file into the folder", rel)
		}
		if d.IsDir() {
			return nil
		}
		if len(files) == decode.MaxPageFiles {
			return fmt.Errorf("the page's folder holds more than %d files", decode.MaxPageFiles)
		}
		b, err := readCapped(p)
		if err != nil {
			return err
		}
		if total += int64(len(b)); total > decode.MaxPageExpanded {
			return fmt.Errorf("the page's folder holds more than %d MB", decode.MaxPageExpanded>>20)
		}
		files[rel] = b
		return nil
	})
	return files, err
}

// zipPage zips a page's files in name order, with no times, so the same
// folder makes the same bytes and the same upload key.
func zipPage(files map[string][]byte) ([]byte, error) {
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, n := range names {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: n, Method: zip.Deflate})
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(files[n]); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func zipHas(zr *zip.Reader, name string) bool {
	for _, f := range zr.File {
		if f.Name == name {
			return true
		}
	}
	return false
}

// zipTexts reads a zip's text files, by extension, for the outside
// addresses they name.
func zipTexts(zr *zip.Reader) map[string][]byte {
	files := map[string][]byte{}
	for _, f := range zr.File {
		if !pageText(f.Name) || f.UncompressedSize64 > decode.MaxPageExpanded {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		b, _ := io.ReadAll(io.LimitReader(rc, decode.MaxPageExpanded))
		rc.Close()
		files[f.Name] = b
	}
	return files
}

func pageText(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".html", ".htm", ".css", ".js", ".mjs", ".json", ".svg", ".md", ".txt":
		return true
	}
	return false
}

var outsideURL = regexp.MustCompile(`(?i)\bhttps?://[^\s"'<>()\\]+`)

// outsideAddresses names each http(s) address a page's text files hold,
// once per file: a page's policy loads only its own files, so each is a
// file it will not load. XML's namespace names (www.w3.org) are names, not loads, and are
// left out. At most 20 lines, then a count of the rest.
func outsideAddresses(files map[string][]byte) []string {
	names := make([]string, 0, len(files))
	for n := range files {
		if pageText(n) {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	var out []string
	more := 0
	for _, n := range names {
		seen := map[string]bool{}
		for _, u := range outsideURL.FindAllString(string(files[n]), -1) {
			low := strings.ToLower(u)
			if seen[u] || strings.HasPrefix(low, "http://www.w3.org/") || strings.HasPrefix(low, "https://www.w3.org/") {
				continue
			}
			seen[u] = true
			if len(out) == 20 {
				more++
				continue
			}
			out = append(out, fmt.Sprintf("%s names %s: a page loads only its own files, so it will not load; copy the file into the folder", n, u))
		}
	}
	if more > 0 {
		out = append(out, fmt.Sprintf("and %d more outside addresses", more))
	}
	return out
}
