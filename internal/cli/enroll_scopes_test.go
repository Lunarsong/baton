package cli_test

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/cli"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestEnrollRequestAsksForAttach (BAT-D120): with no --scope, baton enroll
// --request asks for read, write and attach, which its card shows and the
// approval gives; a --scope asks for exactly what it names. Asked for
// another workspace, the connection a host has keeps its own permissions,
// so one without attach gains none.
func TestEnrollRequestAsksForAttach(t *testing.T) {
	cli.SetPollUnit(t, 10*time.Millisecond)
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		scopes := func(agent string) (s string) {
			t.Helper()
			if err := w.Store().R.QueryRowContext(context.Background(), `SELECT scopes FROM connection WHERE revoked_at IS NULL
				AND agent_id = (SELECT id FROM actor WHERE handle = ?)`, agent).Scan(&s); err != nil {
				t.Fatal(err)
			}
			return strings.ReplaceAll(s, " ", "")
		}
		enrol := func(cfg, label, agent string, args ...string) {
			t.Helper()
			if r := enrolByRequest(t, w, cfg, append([]string{"--host-label", label, "--agent", agent}, args...)...); r.code != 0 {
				t.Fatalf("%s %v: exit %d\nstdout: %s\nstderr: %s", agent, args, r.code, r.stdout, r.stderr)
			}
		}
		enrol(newConfigDir(t), "box-k", "impl-8", "--new-agent", "--role", "PA=implementer")
		if got := scopes("impl-8"); got != `["attach","read","write"]` {
			t.Errorf("with no --scope the connection holds %s, want read, write and attach", got)
		}
		cfg := newConfigDir(t)
		enrol(cfg, "box-m", "impl-9", "--new-agent", "--role", "PA=implementer", "--scope", "read,write")
		if got := scopes("impl-9"); got != `["read","write"]` {
			t.Errorf("with --scope read,write the connection holds %s", got)
		}
		enrol(cfg, "box-m", "impl-9", "--role", "PB=implementer")
		if got := scopes("impl-9"); got != `["read","write"]` {
			t.Errorf("a connection asked into another workspace holds %s, want its own read and write", got)
		}
	})
}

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
