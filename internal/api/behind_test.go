package api_test

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"baton/internal/api"
)

// TestBehindCodesFixture (R292): testdata/behind_codes.json lists every
// Not moved code the server declares, each string constant of this
// package named Behind…, read from the source so that a code added there
// and not to the list fails here. The web's words are tested over the
// list, so the code then needs words there too.
func TestBehindCodesFixture(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	var declared []string
	fset := token.NewFileSet()
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok || g.Tok != token.CONST {
				continue
			}
			for _, s := range g.Specs {
				vs := s.(*ast.ValueSpec)
				for i, id := range vs.Names {
					if !strings.HasPrefix(id.Name, "Behind") {
						continue
					}
					lit, ok := vs.Values[i].(*ast.BasicLit)
					if !ok || lit.Kind != token.STRING {
						t.Fatalf("%s is not a string literal; this test reads the codes from the source", id.Name)
					}
					code, err := strconv.Unquote(lit.Value)
					if err != nil {
						t.Fatal(err)
					}
					declared = append(declared, code)
				}
			}
		}
	}
	for _, c := range []string{api.BehindWorking, api.BehindItemsSettled, api.BehindHandoff, api.BehindClaimed, api.BehindItemsUntouched, api.BehindUnheld, api.BehindDone, api.BehindApproved} {
		if !slices.Contains(declared, c) {
			t.Fatalf("the source's Behind constants %v lack %s", declared, c)
		}
	}

	raw, err := os.ReadFile("testdata/behind_codes.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Codes []string `json:"codes"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(fixture.Codes, declared) {
		t.Fatalf("testdata/behind_codes.json lists %v; the server declares %v, in that order", fixture.Codes, declared)
	}
}
