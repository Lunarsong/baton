package cli_test

import (
	"reflect"
	"strings"
	"testing"

	"baton/internal/api"
)

// TestEnrollScopeHelpNamesEveryScope: `baton enroll --help` names, for
// --scope, every scope enrolment.request accepts, read from the enum its
// body's schema validates against, so the help cannot fall behind the
// server.
func TestEnrollScopeHelpNamesEveryScope(t *testing.T) {
	f, ok := reflect.TypeOf(api.EnrolmentRequestBody{}).FieldByName("Scopes")
	enum := f.Tag.Get("enum")
	if !ok || enum == "" {
		t.Fatal("enrolment.request's scopes carry no enum")
	}
	r := run(t, "enroll", "--help")
	if r.code != 0 {
		t.Fatalf("baton enroll --help: exit %d: %s", r.code, r.stderr)
	}
	var line string
	for l := range strings.SplitSeq(r.stdout, "\n") {
		if strings.Contains(l, "--scope") {
			line = l
		}
	}
	for _, s := range strings.Split(enum, ",") {
		if !strings.Contains(line, " "+s) {
			t.Errorf("--scope's help %q does not name %s", strings.TrimSpace(line), s)
		}
	}
}
