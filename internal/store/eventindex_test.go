package store_test

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"baton/internal/store"
	"baton/internal/testenv"
)

// An event has two indexes that end in seq: event_object, one object's few
// events, and event_type, every event of a type in the workspace. SQLite,
// which has no statistics, takes event_type for a query that names both,
// and so reads thousands of rows for a handful. type || '' keeps it on
// event_object, and PostgreSQL, which has statistics, loses nothing by it.

// eventRead finds a read of event and its alias, if it has one.
var (
	eventRead = regexp.MustCompile(`\b(?:FROM|JOIN)\s+event\b(?:\s+(WHERE|ON|JOIN|LEFT|ORDER|[a-z]+)\b)?`)
	anyRead   = regexp.MustCompile(`\b(?:FROM|JOIN)\s`)
)

// byItsType reports whether s reads one object's events of a bare type: it
// names object_id and type, and neither the exact seq, which is a lookup of
// one row, nor another way in beside the object.
func byItsType(s string) bool {
	for _, m := range eventRead.FindAllStringSubmatchIndex(s, -1) {
		part, dot := s, ""
		if m[2] >= 0 && strings.ToLower(s[m[2]:m[3]]) == s[m[2]:m[3]] {
			dot = regexp.QuoteMeta(s[m[2]:m[3]]) + `\.`
		} else {
			// No alias: its columns are bare, up to the next table's read.
			part = s[m[0]:]
			if next := anyRead.FindStringIndex(part[1:]); next != nil {
				part = part[:next[0]+1]
			}
			dot = `(?:^|[^.\w])`
		}
		has := func(re string) bool { return regexp.MustCompile(dot + re).MatchString(part) }
		if has(`object_id (?:= |IN ?\()`) && has(`type (?:=|IN) ?[(?']`) && !has(`seq = `) && !strings.Contains(part, "OR ticket_ids LIKE") {
			return true
		}
	}
	return false
}

// byTypeAsMeant are the files whose read by a bare type is the faster one,
// as each says where it stands: how many there are.
var byTypeAsMeant = map[string]int{"ticket/read.go": 1}

// joined is the text of a string expression, a literal or several joined by
// +, with a ? for each part that is not a literal.
func joined(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.BasicLit:
		if s, err := strconv.Unquote(x.Value); err == nil && x.Kind == token.STRING {
			return s
		}
	case *ast.ParenExpr:
		return joined(x.X)
	case *ast.BinaryExpr:
		if x.Op == token.ADD {
			return joined(x.X) + joined(x.Y)
		}
	}
	return "?"
}

// TestEventQueriesOfOneObject reads the source: a query on one object's
// events of a type, or a few objects', says type || ”, so that SQLite reads
// the objects'.
func TestEventQueriesOfOneObject(t *testing.T) {
	root := filepath.Join("..", "..", "internal")
	seen, meant := 0, map[string]int{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			e, ok := n.(ast.Expr)
			if !ok {
				return true
			}
			s := joined(e)
			if !eventRead.MatchString(s) || !strings.Contains(s, "object_id ") {
				return true
			}
			seen++
			// Each SELECT of a UNION is read by itself: they may share an alias.
			if slices.ContainsFunc(strings.Split(s, "UNION ALL"), byItsType) {
				if meant[rel]++; meant[rel] <= byTypeAsMeant[rel] {
					return false
				}
				t.Errorf("%s:%d reads one object's events by a bare type, so SQLite reads every event of that type in the workspace: say type || '' (%.200s)",
					rel, fset.Position(e.Pos()).Line, strings.Join(strings.Fields(s), " "))
			}
			// The parts of a joined query are read with it.
			return false
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if seen < 20 {
		t.Fatalf("the scan found %d queries on one object's events; it no longer reads the source", seen)
	}
}

// TestEventQueryScan is the scan's own test: what it reports, and what not.
func TestEventQueryScan(t *testing.T) {
	for s, want := range map[string]bool{
		`SELECT seq FROM event WHERE workspace_id = ? AND object_id = ? AND type = ?`:                                                true,
		`SELECT seq FROM event WHERE workspace_id = ? AND type IN (?, ?) AND object_id = ?`:                                          true,
		`SELECT e.seq FROM event e LEFT JOIN actor a ON a.id = e.actor_id WHERE e.object_id = ? AND e.type = ?`:                      true,
		`SELECT t.id FROM ticket t WHERE EXISTS (SELECT 1 FROM event e WHERE e.object_id = t.id AND e.type = 'x')`:                   true,
		`SELECT seq FROM event WHERE workspace_id = ? AND object_id IN (?) AND type IN (?, ?)`:                                       true,
		`SELECT seq FROM event WHERE workspace_id = ? AND object_id IN (?) AND type || '' IN (?, ?)`:                                 false,
		`SELECT seq FROM event WHERE workspace_id = ? AND object_id = ? AND type || '' = ?`:                                          false,
		`SELECT COUNT(*) FROM event WHERE workspace_id = ? AND seq = ? AND object_id = ? AND type = ?`:                               false,
		`SELECT seq FROM event WHERE workspace_id = ? AND type = ?`:                                                                  false,
		`SELECT q.id FROM entry q WHERE q.type = ? AND EXISTS (SELECT 1 FROM event e WHERE e.object_id = q.id AND e.type || '' = ?)`: false,
		`SELECT e.seq FROM event e LEFT JOIN event m ON m.seq = e.seq - 1 AND m.type = ? WHERE e.object_id = ? AND e.type || '' = ?`: false,
	} {
		if got := byItsType(s); got != want {
			t.Errorf("%s: reported %v, want %v", s, got, want)
		}
	}
}

// TestEventObjectIndex asks SQLite itself: with the bare type it takes
// event_type, and with type || ” event_object, in each form the source uses.
func TestEventObjectIndex(t *testing.T) {
	st := testenv.OpenEmpty(t, store.SQLite)
	for _, form := range []string{
		`SELECT seq, payload FROM event WHERE workspace_id = 1 AND object_id = 'a' AND %s = 'x' ORDER BY seq DESC`,
		`SELECT seq FROM event WHERE workspace_id = 1 AND object_id = 'a' AND %s = 'x' ORDER BY seq LIMIT 1`,
		`SELECT COALESCE(MAX(seq), 0) FROM event WHERE workspace_id = 1 AND object_id = 'a' AND %s IN ('x', 'y')`,
		`SELECT payload FROM event WHERE workspace_id = 1 AND object_id = 'a' AND %s = 'x' AND seq > 5`,
		`SELECT seq, at FROM event WHERE workspace_id = 1 AND object_id IN ('a', 'b', 'c') AND seq > 5 AND %s IN ('x', 'y')`,
		`SELECT seq, payload FROM event WHERE workspace_id = 1 AND object_id IN ('a', 'b', 'c') AND %s IN ('x', 'y') ORDER BY +seq DESC`,
		`SELECT (SELECT MIN(e.seq) FROM event e WHERE e.workspace_id = t.workspace_id AND e.object_id = t.id AND e.%s = 'x') FROM ticket t WHERE t.workspace_id = 1`,
	} {
		for typ, want := range map[string]string{"type": "event_type", "type || ''": "event_object"} {
			q := fmt.Sprintf(form, typ)
			if got := sqlitePlan(t, st, q); !strings.Contains(got, "INDEX "+want+" ") {
				t.Errorf("%s\nreads %s, want %s", q, got, want)
			}
		}
	}
}

func sqlitePlan(t *testing.T, st *store.Store, q string) string {
	t.Helper()
	rows, err := st.R.QueryContext(context.Background(), "EXPLAIN QUERY PLAN "+q)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		out = append(out, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return strings.Join(out, "; ")
}
