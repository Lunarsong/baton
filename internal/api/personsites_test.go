package api_test

import (
	"bufio"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/registry"
	"baton/internal/workflow"
)

// personOnlyCallees are the calls that keep a place a person's: the floor's
// own checks, the human-only refusals built by hand, and ForPeople, which
// admits a coordinator to an operation whose spec admits a session.
var personOnlyCallees = []string{".RequireHuman", ".RequireHumanOr", ".ForPeople", "problem.HumanOnly", "problem.HumanOnlyDecision"}

// personOnlyKinds are the constants a check on the caller's kind or
// credential compares with: a person, or a web session.
var personOnlyKinds = []string{"KindHuman", "CredWebSession"}

// TestPersonOnlySitesClassified (coordinators, design section 7): every
// person-only site is listed in testdata/person_only_sites.txt with what
// opens it to a coordinator, so that a site added later is classified
// before it ships, and stays closed to coordinators unless a power opens
// it. A site is a call to one of personOnlyCallees, or an == or !=
// comparison of the caller's kind or credential with one of
// personOnlyKinds, counted per file and enclosing function; or an
// operation whose spec sets Floor or has Admin or Operator access. The
// caller is the command's actor (any selector ending .Actor.Kind or
// .Actor.Cred) or the workflow's Mover (a receiver or parameter of type
// Mover); an actor passed to a helper under another name, and a member's
// kind, are not scanned. A class is power:<key> (that power opens it;
// keys joined by / when one check serves several powers), power:edge (the
// move's own power, workflow.EdgePower), admin (Admin opens it, never
// being a coordinator), closed (it stays a person's), na (the comparison
// shapes a result or an agent's own rule, and keeps nothing a person's),
// or pending:<lane> (the lane that classifies it); a row counting several
// sites gives one class per site, joined by +, in source order.
func TestPersonOnlySitesClassified(t *testing.T) {
	scanned := map[string]bool{}
	for site, n := range personOnlyCalls(t) {
		scanned[fmt.Sprintf("%s %d", site, n)] = true
	}
	for _, s := range api.Specs() {
		switch {
		case s.Access == registry.Admin:
			scanned["spec "+s.Name+" admin"] = true
		case s.Access == registry.Operator:
			scanned["spec "+s.Name+" operator"] = true
		case s.Floor:
			scanned["spec "+s.Name+" floor "+strings.ToLower(s.Access.String())] = true
		}
	}
	table := personOnlyTable(t)
	// An operation is classed admin exactly when an agent holding Admin
	// calls it (BAT-D48 B): never an Operator or Self one.
	for _, s := range api.Specs() {
		for site, class := range table {
			if name, _, ok := strings.Cut(strings.TrimPrefix(site, "spec "), " "); ok && strings.HasPrefix(site, "spec ") && name == s.Name &&
				(class == "admin") != core.AdminAgentOpens(&s) {
				t.Errorf("person_only_sites.txt classes %s %s, but core.AdminAgentOpens says %v", site, class, core.AdminAgentOpens(&s))
			}
		}
	}
	var missing, stale []string
	for site := range scanned {
		if _, ok := table[site]; !ok {
			missing = append(missing, site)
		}
	}
	for site := range table {
		if !scanned[site] {
			stale = append(stale, site)
		}
	}
	slices.Sort(missing)
	slices.Sort(stale)
	if len(missing) > 0 {
		t.Errorf("person-only sites testdata/person_only_sites.txt does not classify (add each with its class):\n%s", strings.Join(missing, "\n"))
	}
	if len(stale) > 0 {
		t.Errorf("rows in testdata/person_only_sites.txt that name no site now (a call count changed, or the site moved):\n%s", strings.Join(stale, "\n"))
	}
}

// personOnlyCalls counts the calls to personOnlyCallees and the caller
// comparisons with personOnlyKinds in the server's non-test sources,
// keyed "<file under internal> <enclosing function> <callee or constant>".
func personOnlyCalls(t *testing.T) map[string]int {
	t.Helper()
	out := map[string]int{}
	fset := token.NewFileSet()
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		rel := filepath.ToSlash(strings.TrimPrefix(path, ".."+string(filepath.Separator)))
		for _, decl := range f.Decls {
			name := "var"
			if fd, ok := decl.(*ast.FuncDecl); ok {
				name = fd.Name.Name
				if fd.Recv != nil && len(fd.Recv.List) > 0 {
					name = recvName(fd.Recv.List[0].Type) + "." + name
				}
			}
			ast.Inspect(decl, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				callee := "." + sel.Sel.Name
				if id, ok := sel.X.(*ast.Ident); ok && id.Name == "problem" {
					callee = "problem." + sel.Sel.Name
				}
				if slices.Contains(personOnlyCallees, callee) {
					out[rel+" "+name+" "+callee]++
				}
				return true
			})
			movers := moverNames(decl)
			ast.Inspect(decl, func(n ast.Node) bool {
				b, ok := n.(*ast.BinaryExpr)
				if !ok || b.Op != token.EQL && b.Op != token.NEQ {
					return true
				}
				for _, pair := range [][2]ast.Expr{{b.X, b.Y}, {b.Y, b.X}} {
					if k := kindConst(pair[1]); k != "" && callerKind(pair[0], movers) {
						out[rel+" "+name+" "+k]++
					}
				}
				return true
			})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// kindConst names the personOnlyKinds constant e is, or "".
func kindConst(e ast.Expr) string {
	name := ""
	switch x := e.(type) {
	case *ast.Ident:
		name = x.Name
	case *ast.SelectorExpr:
		name = x.Sel.Name
	}
	if slices.Contains(personOnlyKinds, name) {
		return name
	}
	return ""
}

// callerKind says e reads the caller's kind or credential: X.Actor.Kind,
// X.Actor.Cred, or the Kind of a Mover named in movers.
func callerKind(e ast.Expr, movers map[string]bool) bool {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Kind" && sel.Sel.Name != "Cred" {
		return false
	}
	switch x := sel.X.(type) {
	case *ast.SelectorExpr:
		return x.Sel.Name == "Actor"
	case *ast.Ident:
		return movers[x.Name]
	}
	return false
}

// moverNames are the receivers and parameters of type Mover or Actor (or *Mover,
// or workflow.Mover) declared in decl, its function literals' included.
func moverNames(decl ast.Decl) map[string]bool {
	out := map[string]bool{}
	ast.Inspect(decl, func(n ast.Node) bool {
		var lists []*ast.FieldList
		switch f := n.(type) {
		case *ast.FuncDecl:
			lists = []*ast.FieldList{f.Recv, f.Type.Params}
		case *ast.FuncLit:
			lists = []*ast.FieldList{f.Type.Params}
		}
		for _, l := range lists {
			if l == nil {
				continue
			}
			for _, fld := range l.List {
				if n := typeName(fld.Type); n != "Mover" && n != "Actor" {
					continue
				}
				for _, id := range fld.Names {
					out[id.Name] = true
				}
			}
		}
		return true
	})
	return out
}

// typeName is a type's own name: T, *T, pkg.T or *pkg.T give T.
func typeName(e ast.Expr) string {
	if s, ok := e.(*ast.StarExpr); ok {
		e = s.X
	}
	if sel, ok := e.(*ast.SelectorExpr); ok {
		return sel.Sel.Name
	}
	if id, ok := e.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

func recvName(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.StarExpr:
		return recvName(x.X)
	case *ast.IndexExpr:
		return recvName(x.X)
	case *ast.Ident:
		return x.Name
	}
	return "?"
}

// personOnlyTable reads testdata/person_only_sites.txt: per line, a site
// (as TestPersonOnlySitesClassified keys it) and its class, the class
// last; # starts a comment.
func personOnlyTable(t *testing.T) map[string]string {
	t.Helper()
	f, err := os.Open("testdata/person_only_sites.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	powers := map[string]bool{"edge": true}
	for _, p := range workflow.CoordinatorPowers {
		powers[p.Key] = true
	}
	out := map[string]string{}
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if i := strings.Index(line, "#"); i >= 0 {
			line = strings.TrimSpace(line[:i])
		}
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		class := fields[len(fields)-1]
		site := strings.Join(fields[:len(fields)-1], " ")
		classes := strings.Split(class, "+")
		if c := fields[len(fields)-2]; !strings.HasPrefix(site, "spec ") && c != fmt.Sprint(len(classes)) {
			t.Fatalf("person_only_sites.txt:%d: %d classes for %s calls", n, len(classes), c)
		}
		for _, one := range classes {
			kind, arg, _ := strings.Cut(one, ":")
			switch {
			case kind == "power" && allKnown(powers, strings.Split(arg, "/")):
			case one == "admin" || one == "closed" || one == "na":
			default:
				t.Fatalf("person_only_sites.txt:%d: class %q is none of power:<key>[/<key>...], power:edge, admin, closed, na", n, one)
			}
		}
		if _, dup := out[site]; dup {
			t.Fatalf("person_only_sites.txt:%d: %s is listed twice", n, site)
		}
		out[site] = class
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func allKnown(known map[string]bool, keys []string) bool {
	for _, k := range keys {
		if !known[k] {
			return false
		}
	}
	return true
}
