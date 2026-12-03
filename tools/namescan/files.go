package namescan

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
)

// The scans of what Baton serves and shows, besides its source (RS-C02;
// RC2-06): the built UI bundle, and what the pages sent and showed
// in a recorded browser run.

// ScanDir reads every regular file under dir, its path below dir and its
// content, and returns every match, each path prefixed with name and "/".
// A file named .keep is left out: it marks an empty build directory. A
// missing dir reads nothing.
func ScanDir(dir, name string, m *Matcher) ([]Finding, int, error) {
	var rels []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !d.Type().IsRegular() || d.Name() == ".keep" {
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		rels = append(rels, filepath.ToSlash(rel))
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	sort.Strings(rels)
	var out []Finding
	for _, rel := range rels {
		shown := path.Join(name, rel)
		for _, x := range m.Find([]byte(rel)) {
			out = append(out, Finding{Path: shown, Line: 0, Col: x.Offset + 1, Word: x.Word})
		}
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			return nil, 0, err
		}
		out = append(out, findLines(shown, b, m)...)
	}
	return out, len(rels), nil
}

// ScanFile reads one file and returns every match, by line and column,
// under name.
func ScanFile(p, name string, m *Matcher) ([]Finding, int64, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, 0, err
	}
	return findLines(name, b, m), int64(len(b)), nil
}
