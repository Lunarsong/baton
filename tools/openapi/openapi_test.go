// Package openapi writes api/openapi.json, Baton's OpenAPI 3.1 description
// (plan section 2): the Huma API internal/httpapi builds from the operation
// registry, without a database, as the server serves it at GET
// /v1/openapi.json, indented.
//
// It is a test rather than a command because the fixed import graph (plan
// section 12) lets a tool reach internal/httpapi only through internal/app,
// which does not yet expose the description; a test may import it directly.
// scripts/gen-api.sh runs it as
//
//	BATON_OPENAPI_OUT=<file> go test -count=1 -run '^TestWriteOpenAPI$' ./tools/openapi
//
// Without BATON_OPENAPI_OUT it writes nothing and skips; internal/api's
// TestOpenAPIMatchesCommit checks the committed file.
package openapi

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"baton/internal/api"
	"baton/internal/httpapi"
	"baton/internal/registry"
)

// OutEnv names the file TestWriteOpenAPI writes.
const OutEnv = "BATON_OPENAPI_OUT"

// TestWriteOpenAPI writes the description to the file BATON_OPENAPI_OUT
// names, as two-space-indented JSON with a final newline.
func TestWriteOpenAPI(t *testing.T) {
	out := os.Getenv(OutEnv)
	if out == "" {
		t.Skip(OutEnv + " is not set; scripts/gen-api.sh sets it")
	}
	if !filepath.IsAbs(out) {
		t.Fatalf("%s=%s: give an absolute path (go test runs in the package's directory)", OutEnv, out)
	}
	r := registry.New()
	api.Register(r)
	doc, err := httpapi.OpenAPI(r)
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := json.Indent(&b, doc, "", "  "); err != nil {
		t.Fatal(err)
	}
	b.WriteByte('\n')
	if err := os.WriteFile(out, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}
