package cli_test

import (
	"reflect"
	"slices"
	"testing"

	"baton/internal/api"
	"baton/internal/cli"
	"baton/internal/client"
	"baton/internal/registry"
)

// TestCLIAndClientTablesAgree (slice 2b follow-up plan, section 7: the
// pin): the CLI's operation registry and the Go client's table are each
// built from the one contract (owner sync, 2026-10-11), and this pins that
// they agree. Each operation in the CLI's registry has the same method,
// path and body in client.Lookup, a multipart body marked as one; the two
// name sets are equal; and the
// operations only the server's own jobs run (SystemOnly) are in neither.
// Guards cli_routed_only and client_routed_only.
func TestCLIAndClientTablesAgree(t *testing.T) {
	reg := cli.Operations()
	var cliNames []string
	for _, s := range reg.Specs() {
		cliNames = append(cliNames, s.Name)
		if s.SystemOnly {
			t.Errorf("the CLI's registry declares %s, which only the server's own jobs run", s.Name)
		}
		op, ok := client.Lookup(s.Name)
		if !ok {
			t.Errorf("%s is in the CLI's registry, not in the client's table", s.Name)
			continue
		}
		shape, err := registry.InputShape(reflect.TypeOf(s.In))
		if err != nil {
			t.Fatalf("%s: %v", s.Name, err)
		}
		if op.Method != s.Method || op.Path != s.Path || op.TakesBody != (shape.Body != nil) {
			t.Errorf("%s: the CLI sends %s %s (body %v); the client %s %s (body %v)", s.Name, s.Method, s.Path, shape.Body != nil,
				op.Method, op.Path, op.TakesBody)
		}
		// A multipart body (slice 4 plan, section 10): attachment.upload
		// is in both tables, its body a form the client sends through its
		// own request path, never JSON.
		if op.Multipart != (s.Raw == registry.RawMultipart) {
			t.Errorf("%s: the CLI's body is %q; the client's multipart flag is %v", s.Name, s.Raw, op.Multipart)
		}
	}
	var clientNames []string
	for _, op := range client.Ops() {
		clientNames = append(clientNames, op.Name)
	}
	slices.Sort(cliNames)
	if !slices.Equal(cliNames, clientNames) {
		t.Errorf("the CLI's registry has %d operations, the client's table %d:\nCLI    %v\nclient %v", len(cliNames), len(clientNames), cliNames, clientNames)
	}
	if len(cliNames) != len(api.Specs()) {
		t.Errorf("the CLI's registry has %d operations; the contract routes %d", len(cliNames), len(api.Specs()))
	}
	system := api.SystemSpecs()
	if len(system) == 0 {
		t.Fatal("the contract declares no SystemOnly operation, so the test checks nothing of them")
	}
	for _, s := range system {
		if _, ok := reg.Spec(s.Name); ok {
			t.Errorf("the CLI's registry declares %s, which only the server's own jobs run", s.Name)
		}
		if _, ok := client.Lookup(s.Name); ok {
			t.Errorf("the client's table holds %s, which only the server's own jobs run", s.Name)
		}
	}
}
