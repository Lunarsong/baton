package cli_test

import (
	"errors"
	"strings"
	"testing"

	"baton/internal/cli"
)

// TestGroupingCommandsNeedOne: a command that only groups others, run with
// none of them or a mistyped one, exits 1 with a usage error, so that a
// script piping a token into a mistyped cf-access set does not read the
// help's exit 0 as success; --help still prints the help and exits 0. A
// mistyped command is quoted only when it looks like a command's name.
func TestGroupingCommandsNeedOne(t *testing.T) {
	for parent, list := range map[string]string{
		"cf-access": "remove, set or show",
		"session":   "end, show or start",
		"admin":     "setup-link",
		"audit":     "verify",
		"seed":      "dump",
		"step":      "ticket",
	} {
		r := runIn(t, strings.NewReader(""), parent)
		if want := "baton: baton " + parent + " needs a command: " + list + " (baton " + parent + " --help says more)"; r.code != cli.ExitFailure || strings.TrimSpace(r.stderr) != want || r.stdout != "" {
			t.Errorf("baton %s: exit %d, %q, stdout %q; want 1: %s", parent, r.code, r.stderr, r.stdout, want)
		}
		r = runIn(t, strings.NewReader(bareForm), parent, "sett")
		if want := `baton: unknown command "sett" for baton ` + parent + ": it takes " + list; r.code != cli.ExitFailure || strings.TrimSpace(r.stderr) != want || r.stdout != "" {
			t.Errorf("baton %s sett: exit %d, %q, stdout %q; want 1: %s", parent, r.code, r.stderr, r.stdout, want)
		}
		if r := run(t, parent, "--help"); r.code != 0 || !strings.Contains(r.stdout, "baton "+parent) {
			t.Errorf("baton %s --help: exit %d, %q", parent, r.code, r.stdout)
		}
	}
	cfg := newConfigDir(t)
	r := runIn(t, strings.NewReader(bareForm), "--config-dir", cfg, "cf-access", "sett", "--server", "https://baton-api.example.org")
	if r.code != cli.ExitFailure {
		t.Fatalf("cf-access sett --server: exit %d: %s; want 1", r.code, r.stderr)
	}
	// A value given where a command belongs, such as the Client Secret or
	// the Client ID after cf-access, is not quoted back.
	for _, v := range []string{fakeSecret, fakeID, "0123456789abcdef0123456789abcdef", "bt_s_" + "x"} {
		r := run(t, "cf-access", v)
		if want := "baton: unknown command for baton cf-access: it takes remove, set or show"; r.code != cli.ExitFailure || strings.TrimSpace(r.stderr) != want || r.stdout != "" {
			t.Errorf("baton cf-access <value>: exit %d, %q; want 1: %s", r.code, r.stderr, want)
		}
		if strings.Contains(r.stderr, v) {
			t.Errorf("baton cf-access <value> quoted the value: %q", r.stderr)
		}
	}
}

// TestExitErrors: an error never exits 0, whatever code it carries, and an
// Exit error with no error says its code rather than failing to print.
func TestExitErrors(t *testing.T) {
	for _, c := range []struct {
		err  error
		code int
		msg  string
	}{
		{cli.Exit(cli.ExitOK, nil), cli.ExitFailure, "failed (exit 0)"},
		{cli.Exit(cli.ExitAuth, nil), cli.ExitAuth, "failed (exit 4)"},
		{cli.Exit(cli.ExitRefused, errors.New("refused")), cli.ExitRefused, "refused"},
		{cli.Exit(cli.ExitOK, errors.New("x")), cli.ExitFailure, "x"},
	} {
		if got := cli.ExitCode(c.err); got != c.code || c.err.Error() != c.msg {
			t.Errorf("ExitCode = %d, Error = %q; want %d, %q", got, c.err.Error(), c.code, c.msg)
		}
	}
}
