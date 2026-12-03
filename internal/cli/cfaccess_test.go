package cli_test

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/spf13/pflag"

	"baton/internal/cli"
	"baton/internal/client"
)

// Obviously fake values: never a real token.
const (
	fakeID     = "fake-id-for-tests.access"
	fakeSecret = "fake-secret-for-tests-not-a-token-0000"
)

// headerForm is the dashboard's two lines; bareForm is the two values.
var (
	headerForm = "CF-Access-Client-Id: " + fakeID + "\nCF-Access-Client-Secret: " + fakeSecret + "\n"
	bareForm   = fakeID + "\n" + fakeSecret + "\n"
)

// setAccess stores the fake token for server in cfg.
func setAccess(t *testing.T, cfg, server string) {
	t.Helper()
	if r := runIn(t, strings.NewReader(headerForm), "--config-dir", cfg, "cf-access", "set", "--server", server); r.code != 0 {
		t.Fatalf("cf-access set: exit %d: %s", r.code, r.stderr)
	}
}

// storedAccess reads cf-access.json as written.
func storedAccess(t *testing.T, cfg string) map[string]string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(cfg, "cf-access.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]string
	decode(t, string(b), &m)
	return m
}

// TestCFAccessSet: cf-access set reads the dashboard's two lines in either
// order, or the two bare values, with a byte-order mark, CRLF and blank
// lines dropped; it stores them owner-only for one https server, prints
// neither the secret nor a line of its input, and says when it replaced a
// token for another server. Every refusal of plan section 2.2 stores
// nothing.
func TestCFAccessSet(t *testing.T) {
	const server = "https://baton-api.example.org"
	for name, in := range map[string]string{
		"header form":                        headerForm,
		"header form, the other order, CRLF": "\ufeffcf-access-client-secret:" + fakeSecret + "\r\n\r\nCF-ACCESS-CLIENT-ID :  " + fakeID + "\r\n",
		"bare form":                          bareForm,
		"bare form, CRLF and a mark":         "\ufeff\r\n" + fakeID + "\r\n" + fakeSecret + "\r\n\r\n",
		"bare form, no final newline":        fakeID + "\n" + fakeSecret,
		"a Client ID not ending in .access":  "some-other-id\n" + fakeSecret + "\n",
	} {
		t.Run(name, func(t *testing.T) {
			cfg := newConfigDir(t)
			r := runIn(t, strings.NewReader(in), "--config-dir", cfg, "cf-access", "set", "--server", server+"/")
			if r.code != 0 || r.stderr != "" {
				t.Fatalf("exit %d: %s", r.code, r.stderr)
			}
			if strings.Contains(r.stdout+r.stderr, fakeSecret) {
				t.Fatalf("the secret was shown: %s %s", r.stdout, r.stderr)
			}
			var shown map[string]any
			decode(t, r.stdout, &shown)
			wantID, shownID := fakeID, fakeID
			if strings.HasPrefix(in, "some-other-id") {
				wantID, shownID = "some-other-id", "<hidden: 13 characters, not ending in .access>"
			}
			file := filepath.Join(cfg, "cf-access.json")
			if shown["server"] != server || shown["client_id"] != shownID || shown["file"] != file || len(shown) != 3 {
				t.Fatalf("printed %v", shown)
			}
			if got := storedAccess(t, cfg); got["server"] != server || got["client_id"] != wantID || got["client_secret"] != fakeSecret || len(got) != 3 {
				t.Fatalf("stored %v", got)
			}
			if runtime.GOOS != "windows" && (mode(t, file) != 0o600 || mode(t, cfg) != 0o700) {
				t.Fatalf("modes %o and %o; want 600 and 700", mode(t, file), mode(t, cfg))
			}
		})
	}

	t.Run("the text form, and replacing a token for another server", func(t *testing.T) {
		cfg := newConfigDir(t)
		setAccess(t, cfg, "https://first.example.org")
		r := runIn(t, strings.NewReader(bareForm), "--config-dir", cfg, "--json=false", "cf-access", "set", "--server", server)
		file := filepath.Join(cfg, "cf-access.json")
		want := "Stored the Cloudflare Access service token for " + server + " (Client ID " + fakeID + ") owner-only in " + file + ".\n" +
			"baton enroll, session and call send it to that server only, over https.\n" +
			"It replaces the token stored for https://first.example.org; replacing the file does not revoke that token in Access.\n"
		if r.code != 0 || r.stdout != want {
			t.Fatalf("exit %d\n got: %q\nwant: %q\nstderr: %s", r.code, r.stdout, want, r.stderr)
		}
		r = runIn(t, strings.NewReader(bareForm), "--config-dir", cfg, "cf-access", "set", "--server", server)
		var shown map[string]any
		decode(t, r.stdout, &shown)
		if _, ok := shown["replaced_server"]; ok {
			t.Fatalf("storing the same server's token again names a replaced server: %v", shown)
		}
		r = runIn(t, strings.NewReader(bareForm), "--config-dir", cfg, "cf-access", "set", "--server", "https://first.example.org")
		decode(t, r.stdout, &shown)
		if shown["replaced_server"] != server {
			t.Fatalf("printed %v; want replaced_server %s", shown, server)
		}
	})

	// The Client Secret first, with a Client ID that does not end in
	// .access, passes the swap check: it is stored as given, and no output
	// shows either line, since a Client ID without .access is shown only by
	// its length.
	t.Run("swapped, the Client ID not ending in .access", func(t *testing.T) {
		cfg := newConfigDir(t)
		in := fakeSecret + "\nsome-other-id\n"
		var out []string
		for _, json := range []string{"--json=true", "--json=false"} {
			r := runIn(t, strings.NewReader(in), "--config-dir", cfg, json, "cf-access", "set", "--server", server)
			if r.code != 0 {
				t.Fatalf("set %s: exit %d: %s", json, r.code, r.stderr)
			}
			out = append(out, r.stdout, r.stderr)
			r = run(t, "--config-dir", cfg, json, "cf-access", "show")
			if r.code != 0 {
				t.Fatalf("show %s: exit %d: %s", json, r.code, r.stderr)
			}
			out = append(out, r.stdout, r.stderr)
		}
		hidden := "<hidden: " + fmt.Sprint(len(fakeSecret)) + " characters, not ending in .access>"
		for _, o := range out {
			if strings.Contains(o, fakeSecret) || strings.Contains(o, "some-other-id") {
				t.Fatalf("a line of standard input is shown: %s", o)
			}
		}
		if !strings.Contains(out[4], "Stored the Cloudflare Access service token for "+server+" (Client ID "+hidden+")") ||
			!strings.Contains(out[4], "Its Client ID does not end in .access, as Cloudflare's do, so it is not shown: if the Client Secret came first, store the two again, the Client ID first.") {
			t.Fatalf("set's text: %q", out[4])
		}
		if got := storedAccess(t, cfg); got["client_id"] != fakeSecret || got["client_secret"] != "some-other-id" {
			t.Fatal("stored other than as given")
		}
	})

	// Standard input that does not end at once, as when Git Bash's mintty
	// runs baton.exe without winpty, gets a line saying what it waits for.
	t.Run("standard input that does not end at once", func(t *testing.T) {
		cli.SetAccessWaitHint(t, 20*time.Millisecond)
		pr, pw := io.Pipe()
		go func() {
			time.Sleep(300 * time.Millisecond)
			_, _ = pw.Write([]byte(bareForm))
			_ = pw.Close()
		}()
		cfg := newConfigDir(t)
		r := runIn(t, pr, "--config-dir", cfg, "cf-access", "set", "--server", server)
		want := "baton: reading the Client ID and the Client Secret from standard input until it ends. If a pipe is still producing them, as a secret store waiting to be unlocked may, wait. If you are typing them here, they are shown, since this is not a terminal: press Ctrl-C, then run it at a terminal (in Git Bash, winpty baton.exe cf-access set) or pipe the two values in\n"
		if r.code != 0 || r.stderr != want {
			t.Fatalf("exit %d\n got: %q\nwant: %q", r.code, r.stderr, want)
		}
		if got := storedAccess(t, cfg); got["client_id"] != fakeID || got["client_secret"] != fakeSecret {
			t.Fatal("not stored as given")
		}
	})

	// utf16 is s in UTF-16LE, as Notepad's "Unicode" writes it.
	utf16 := func(s string) string {
		var b strings.Builder
		for i := 0; i < len(s); i++ {
			b.WriteByte(s[i])
			b.WriteByte(0)
		}
		return b.String()
	}
	long := strings.Repeat("x", 1025)
	for _, c := range []struct {
		name, in string
		args     []string
		want     string
	}{
		{"no --server", headerForm, []string{}, "--server is required: the https URL of the API hostname, such as https://baton-api.example.org"},
		{"not an origin", headerForm, []string{"--server", "https://baton-api.example.org/v1"}, `--server: server "https://baton-api.example.org/v1" must be an origin`},
		{"plain http", headerForm, []string{"--server", "http://baton-api.example.org"}, "--server http://baton-api.example.org is not https: Cloudflare Access headers are sent only over https, so a token is stored only for an https server"},
		{"empty input", "", nil, "standard input must hold the service token's Client ID and Client Secret: two lines, or the dashboard's CF-Access-Client-Id: and CF-Access-Client-Secret: lines; nothing was stored"},
		{"one line", fakeID + "\n", nil, "standard input must hold the service token's Client ID and Client Secret"},
		{"three lines", bareForm + "more\n", nil, "standard input must hold the service token's Client ID and Client Secret"},
		{"a header and a bare line", "CF-Access-Client-Id: " + fakeID + "\n" + fakeSecret + "\n", nil, "standard input must hold the service token's Client ID and Client Secret"},
		{"two Client ID headers", "CF-Access-Client-Id: a\nCF-Access-Client-Id: b\n", nil, "standard input must hold the service token's Client ID and Client Secret"},
		{"swapped", fakeSecret + "\n" + fakeID + "\n", nil, "the second line ends in .access, as a Client ID does, and the first does not: give the Client ID first; nothing was stored"},
		{"a value too long", fakeID + "\n" + long + "\n", nil, "the Client ID and the Client Secret must each be 1 to 1,024 visible ASCII characters, with no space; nothing was stored"},
		{"a space in a value", fakeID + "\nfake secret\n", nil, "the Client ID and the Client Secret must each be 1 to 1,024 visible ASCII characters"},
		{"not ASCII", fakeID + "\n" + fakeSecret + "é\n", nil, "the Client ID and the Client Secret must each be 1 to 1,024 visible ASCII characters"},
		{"an empty header value", "CF-Access-Client-Id:\nCF-Access-Client-Secret: " + fakeSecret + "\n", nil, "the Client ID and the Client Secret must each be 1 to 1,024 visible ASCII characters"},
		{"over 4 KiB", strings.Repeat(fakeSecret+"\n", 120), nil, "standard input is over 4,096 bytes: it must hold only the Client ID and the Client Secret; nothing was stored"},
		{"UTF-16 with its mark", "\xff\xfe" + utf16(bareForm), nil, `standard input is UTF-16, as Notepad's "Unicode" and Windows PowerShell's > write a file: give the two lines as UTF-8 or ASCII; nothing was stored`},
		{"UTF-16, big-endian", "\xfe\xff\x00" + utf16(bareForm)[:len(utf16(bareForm))-1], nil, "standard input is UTF-16"},
		{"UTF-16 without a mark", utf16(bareForm), nil, "standard input is UTF-16"},
	} {
		t.Run(c.name, func(t *testing.T) {
			cfg := newConfigDir(t)
			args := c.args
			if args == nil {
				args = []string{"--server", server}
			}
			r := runIn(t, strings.NewReader(c.in), append([]string{"--config-dir", cfg, "cf-access", "set"}, args...)...)
			if r.code != cli.ExitFailure || !strings.Contains(r.stderr, "baton: "+c.want) {
				t.Fatalf("exit %d: %s; want 1: %s", r.code, r.stderr, c.want)
			}
			if strings.Contains(r.stdout+r.stderr, fakeSecret) {
				t.Fatalf("the refusal shows the secret: %s", r.stderr)
			}
			if _, err := os.Stat(filepath.Join(cfg, "cf-access.json")); err == nil {
				t.Fatal("a refused set stored a file")
			}
		})
	}

	t.Run("/dev/null as standard input", func(t *testing.T) {
		devnull, err := os.Open(os.DevNull)
		if err != nil {
			t.Fatal(err)
		}
		defer devnull.Close()
		r := runIn(t, devnull, "--config-dir", newConfigDir(t), "cf-access", "set", "--server", server)
		if r.code != cli.ExitFailure || !strings.Contains(r.stderr, "standard input must hold the service token's Client ID and Client Secret") {
			t.Fatalf("exit %d: %s", r.code, r.stderr)
		}
	})

	t.Run("a directory open to other users", func(t *testing.T) {
		skipOnWindows(t)
		cfg := newConfigDir(t)
		if err := os.MkdirAll(cfg, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(cfg, 0o755); err != nil {
			t.Fatal(err)
		}
		r := runIn(t, strings.NewReader(headerForm), "--config-dir", cfg, "cf-access", "set", "--server", server)
		if r.code != cli.ExitRefused || !strings.Contains(r.stderr, "is open to other users (mode 0755)") {
			t.Fatalf("exit %d: %s", r.code, r.stderr)
		}
		if _, err := os.Stat(filepath.Join(cfg, "cf-access.json")); err == nil {
			t.Fatal("stored a file in an open directory")
		}
	})
}

// TestCFAccessSetTakesNoArgument: the secret never rides on a command line,
// so set refuses any positional argument and has no flag but --server.
func TestCFAccessSetTakesNoArgument(t *testing.T) {
	cfg := newConfigDir(t)
	r := runIn(t, strings.NewReader(headerForm), "--config-dir", cfg, "cf-access", "set", "--server", "https://baton-api.example.org", fakeSecret)
	want := "baton: baton cf-access set takes no argument: it reads the Client ID and Client Secret from standard input, so that the secret is never on a command line"
	if r.code != cli.ExitFailure || strings.TrimSpace(r.stderr) != want {
		t.Fatalf("exit %d: %q; want %q", r.code, r.stderr, want)
	}
	if _, err := os.Stat(filepath.Join(cfg, "cf-access.json")); err == nil {
		t.Fatal("stored a file")
	}
	root := cli.NewRoot(os.Stdout, os.Stderr)
	set, _, err := root.Find([]string{"cf-access", "set"})
	if err != nil {
		t.Fatal(err)
	}
	var flags []string
	set.LocalNonPersistentFlags().VisitAll(func(f *pflag.Flag) { flags = append(flags, f.Name) })
	if fmt.Sprint(flags) != "[server]" {
		t.Fatalf("cf-access set's own flags are %v; want exactly --server", flags)
	}
}

// TestCFAccessShowAndRemove: show names the server and the Client ID,
// never the secret; it refuses an open file (exit 2) and reports a damaged
// one without quoting it. remove removes the file whatever its state, and
// says that removing does not revoke.
func TestCFAccessShowAndRemove(t *testing.T) {
	const server = "https://baton-api.example.org"
	cfg := newConfigDir(t)
	file := filepath.Join(cfg, "cf-access.json")
	none := "baton: no Cloudflare Access service token is stored in " + cfg + ": baton cf-access set --server URL stores one from standard input"
	if r := run(t, "--config-dir", cfg, "cf-access", "show"); r.code != cli.ExitFailure || strings.TrimSpace(r.stderr) != none {
		t.Fatalf("show with no directory: exit %d: %q", r.code, r.stderr)
	}
	if r := run(t, "--config-dir", cfg, "--json=false", "cf-access", "remove"); r.code != 0 || r.stdout != "No Cloudflare Access service token is stored in "+cfg+".\n" {
		t.Fatalf("remove with none: exit %d: %q", r.code, r.stdout)
	}
	setAccess(t, cfg, server)
	r := run(t, "--config-dir", cfg, "--json=false", "cf-access", "show")
	if want := "Cloudflare Access service token for " + server + " (Client ID " + fakeID + "), stored in " + file + ". Its secret is not shown.\n"; r.code != 0 || r.stdout != want {
		t.Fatalf("show: exit %d\n got: %q\nwant: %q", r.code, r.stdout, want)
	}
	var shown map[string]any
	decode(t, run(t, "--config-dir", cfg, "cf-access", "show").stdout, &shown)
	if shown["server"] != server || shown["client_id"] != fakeID || shown["file"] != file || len(shown) != 3 {
		t.Fatalf("show --json: %v", shown)
	}
	if r := run(t, "--config-dir", cfg, "--json=false", "cf-access", "remove"); r.code != 0 ||
		r.stdout != "Removed the Cloudflare Access service token for "+server+" from "+cfg+". Removing it does not revoke it: if it may have leaked, revoke it in Access.\n" {
		t.Fatalf("remove: exit %d: %q", r.code, r.stdout)
	}
	if _, err := os.Stat(file); err == nil {
		t.Fatal("remove left the file")
	}
	if r := run(t, "--config-dir", cfg, "cf-access", "show"); r.code != cli.ExitFailure || strings.TrimSpace(r.stderr) != none {
		t.Fatalf("show after remove: exit %d: %q", r.code, r.stderr)
	}

	// A damaged file: reported without its content, and removed.
	writePrivate(t, file, `{"server":"`+server+`","client_id":"`+fakeID+`","client_secret":"`+fakeSecret+`"`)
	r = run(t, "--config-dir", cfg, "cf-access", "show")
	if r.code != cli.ExitFailure || strings.TrimSpace(r.stderr) != "baton: "+file+" is damaged: store the token again with baton cf-access set" {
		t.Fatalf("show on a damaged file: exit %d: %q", r.code, r.stderr)
	}
	for _, bad := range []string{
		`{"server":"http://baton-api.example.org","client_id":"a","client_secret":"b"}`,
		`{"server":"` + server + `","client_id":"","client_secret":"b"}`,
		`{"server":"` + server + `","client_id":"a","client_secret":"b c"}`,
	} {
		writePrivate(t, file, bad)
		if r := run(t, "--config-dir", cfg, "cf-access", "show"); r.code != cli.ExitFailure || !strings.Contains(r.stderr, "is damaged") {
			t.Fatalf("show on %s: exit %d: %q", bad, r.code, r.stderr)
		}
	}
	writePrivate(t, file, `{"client_secret":"`+fakeSecret+`"`)
	if r := run(t, "--config-dir", cfg, "--json=false", "cf-access", "remove"); r.code != 0 ||
		r.stdout != "Removed "+file+". Removing it does not revoke it: if it may have leaked, revoke it in Access.\n" {
		t.Fatalf("remove on a damaged file: exit %d: %q", r.code, r.stdout)
	}

	if runtime.GOOS == "windows" {
		return
	}
	// A file open to other users: refused by show, removed by remove.
	setAccess(t, cfg, server)
	if err := os.Chmod(file, 0o644); err != nil {
		t.Fatal(err)
	}
	if r := run(t, "--config-dir", cfg, "cf-access", "show"); r.code != cli.ExitRefused || !strings.Contains(r.stderr, file+" is open to other users (mode 0644)") {
		t.Fatalf("show on an open file: exit %d: %q", r.code, r.stderr)
	}
	if r := run(t, "--config-dir", cfg, "cf-access", "remove"); r.code != 0 {
		t.Fatalf("remove on an open file: exit %d: %q", r.code, r.stderr)
	}
	if _, err := os.Stat(file); err == nil {
		t.Fatal("remove left an open file")
	}
}

// accessSent reports whether every request in reqs carried the fake
// token's two headers exactly once each, and whether any carried either.
func accessSent(reqs []seen) (all, any bool) {
	all = len(reqs) > 0
	for _, r := range reqs {
		right := fmt.Sprint(r.AccessID) == "["+fakeID+"]" && fmt.Sprint(r.AccessSecret) == "["+fakeSecret+"]"
		all = all && right
		any = any || len(r.AccessID) > 0 || len(r.AccessSecret) > 0
	}
	return all, any
}

// TestAccessHeadersOnEveryCommand: once cf-access set has stored a token,
// every request of every client command to that https server carries its
// two headers: a call before enrolling, enroll, session start, a read and
// a keyed write, session end, the ends that start --replace and enroll
// --replace send, and the end of a session whose token could not be
// stored. A call to another https server, to another host on the token's
// port, or over http to the token's host and port, carries neither, and
// each of those servers shows it received the request (plan section 2.3).
// Guard cli_access_headers.
func TestAccessHeadersOnEveryCommand(t *testing.T) {
	srv, ca := newTLSFake(t)
	cfg := newConfigDir(t)
	setAccess(t, cfg, srv.URL)
	step := func(name string, args ...string) {
		t.Helper()
		n := len(srv.requests())
		r := run(t, append([]string{"--config-dir", cfg}, args...)...)
		if r.code != 0 {
			t.Fatalf("%s: exit %d: %s", name, r.code, r.stderr)
		}
		got := srv.requests()[n:]
		if all, _ := accessSent(got); !all {
			t.Fatalf("%s: %d requests; want each to carry the token's two headers once: %+v", name, len(got), got)
		}
	}
	step("call before enrolling", "call", "--server", srv.URL, "--ca-file", ca, "ticket.get", "key=PA-7")
	step("enroll", "enroll", "--server", srv.URL, "--code", "bt_e_x_CODE", "--host-label", "box-w", "--ca-file", ca)
	step("session start", "session", "start", "--role", "PA=implementer")
	step("a read", "call", "ticket.get", "key=PA-7")
	step("a keyed write", "call", "entry.append", "key=PA-7", "--body", `{"idempotency_key":"PA-7:note:1","kind":"note","body":"x"}`)
	step("session end", "session", "end")
	step("session start", "session", "start", "--role", "PA=implementer")
	step("session start --replace", "session", "start", "--role", "PA=implementer", "--replace")
	step("enroll --replace", "enroll", "--server", srv.URL, "--code", "bt_e_x_TWO", "--host-label", "box-w", "--ca-file", ca, "--replace")
	if n := len(srv.requests()); n < 10 {
		t.Fatalf("the server received %d requests; want every step's", n)
	}

	// The end of a session whose token could not be stored.
	if runtime.GOOS != "windows" && os.Getuid() != 0 {
		if err := os.Chmod(cfg, 0o500); err != nil {
			t.Fatal(err)
		}
		n := len(srv.requests())
		r := run(t, "--config-dir", cfg, "session", "start", "--role", "PA=implementer")
		_ = os.Chmod(cfg, 0o700)
		got := srv.requests()[n:]
		if r.code == 0 || len(got) != 2 || !strings.HasSuffix(got[1].Path, "/end") {
			t.Fatalf("a start that cannot store its token: exit %d, sent %+v: %s", r.code, got, r.stderr)
		}
		if all, _ := accessSent(got); !all {
			t.Fatalf("a start that cannot store its token sent %+v; want the token's headers on both", got)
		}
	}

	// From a directory that holds only the first server's token: another
	// https server, and a plain http one, get neither header.
	only := newConfigDir(t)
	setAccess(t, only, srv.URL)
	other, _ := newTLSFake(t)
	if r := run(t, "--config-dir", only, "call", "--server", other.URL, "--ca-file", ca, "ticket.get", "key=PA-7"); r.code != 0 {
		t.Fatalf("a call to another https server: exit %d: %s", r.code, r.stderr)
	}
	if got := other.requests(); len(got) != 1 {
		t.Fatalf("the other https server received %d requests; want 1", len(got))
	} else if _, any := accessSent(got); any {
		t.Fatalf("the other https server received the Access headers: %+v", got)
	}
	// Another host on the token's port: every https server listens on 443,
	// so the host alone tells the API hostname from any other. The token
	// names localhost; the call dials 127.0.0.1, which the fake's
	// certificate covers.
	third, _ := newTLSFake(t)
	byName := newConfigDir(t)
	setAccess(t, byName, "https://localhost:"+third.URL[strings.LastIndex(third.URL, ":")+1:])
	if r := run(t, "--config-dir", byName, "call", "--server", third.URL, "--ca-file", ca, "ticket.get", "key=PA-7"); r.code != 0 {
		t.Fatalf("a call to another host on the token's port: exit %d: %s", r.code, r.stderr)
	}
	if got := third.requests(); len(got) != 1 {
		t.Fatalf("127.0.0.1 on the token's port received %d requests; want 1", len(got))
	} else if _, any := accessSent(got); any {
		t.Fatalf("127.0.0.1 on the token's port received the Access headers: %+v", got)
	}
	// Plain http on the token's own host and port.
	plain := newFake(t)
	sameHostPort := newConfigDir(t)
	setAccess(t, sameHostPort, "https://"+strings.TrimPrefix(plain.URL, "http://"))
	if r := run(t, "--config-dir", sameHostPort, "call", "--server", plain.URL, "ticket.get", "key=PA-7"); r.code != 0 {
		t.Fatalf("a call to an http server: exit %d: %s", r.code, r.stderr)
	}
	if got := plain.requests(); len(got) != 1 {
		t.Fatalf("the http server received %d requests; want 1", len(got))
	} else if _, any := accessSent(got); any {
		t.Fatalf("the http server received the Access headers: %+v", got)
	}

	// --ca-file is for a call with no credential held.
	if r := run(t, "--config-dir", cfg, "call", "--ca-file", ca, "ticket.get", "key=PA-7"); r.code != cli.ExitFailure ||
		!strings.Contains(r.stderr, "--ca-file is for a call with no credential held; the connection token in "+cfg+" names its server's own") {
		t.Fatalf("--ca-file with a credential held: exit %d: %s", r.code, r.stderr)
	}
}

// TestAccessCommandsSpeakHTTP1: commands holding a Cloudflare Access token
// for their server offer only http/1.1 in the TLS handshake and speak
// HTTP/1.1, to a server that prefers h2 as Cloudflare's edge does; the same
// call without a token speaks HTTP/2 there. The commands trust the fake
// through --ca-file, so this covers that branch of the client's transport;
// internal/client's TestAccessClientSpeaksHTTP1 covers the system's
// authorities too. Guard client_access_alpn.
func TestAccessCommandsSpeakHTTP1(t *testing.T) {
	srv, ca := newH2TLSFake(t)
	if r := run(t, "--config-dir", newConfigDir(t), "call", "--server", srv.URL, "--ca-file", ca, "ticket.get", "key=PA-7"); r.code != 0 {
		t.Fatalf("a call without a token: exit %d: %s", r.code, r.stderr)
	}
	if got := srv.requests(); len(got) != 1 || got[0].Proto != 2 || got[0].ALPN != "h2" {
		t.Fatalf("a call without a token sent %+v; want one request over HTTP/2, negotiated as h2", got)
	}
	cfg := newConfigDir(t)
	setAccess(t, cfg, srv.URL)
	for _, args := range [][]string{
		{"call", "--server", srv.URL, "--ca-file", ca, "ticket.get", "key=PA-7"},
		{"enroll", "--server", srv.URL, "--code", "bt_e_x_CODE", "--host-label", "box-w", "--ca-file", ca},
		{"session", "start", "--role", "PA=implementer"},
		{"call", "ticket.get", "key=PA-7"},
		{"session", "end"},
	} {
		n := len(srv.requests())
		if r := run(t, append([]string{"--config-dir", cfg}, args...)...); r.code != 0 {
			t.Fatalf("%v: exit %d: %s", args, r.code, r.stderr)
		}
		got := srv.requests()[n:]
		if all, _ := accessSent(got); !all {
			t.Fatalf("%v: %d requests; want each to carry the token's two headers once", args, len(got))
		}
		for _, s := range got {
			if s.Proto != 1 || s.ALPN != "http/1.1" {
				t.Fatalf("%v: %s %s over HTTP/%d, negotiated %q in the TLS handshake; want HTTP/1.1, negotiated as http/1.1", args, s.Method, s.Path, s.Proto, s.ALPN)
			}
		}
	}
}

// TestAccessFileMustBeOwnerOnly: a cf-access.json other users can read is
// refused, exit 2, by enroll, session start, call and cf-access show,
// before anything is sent; cf-access remove removes it. Guard
// cli_access_private.
func TestAccessFileMustBeOwnerOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows keeps file permissions in ACLs, which checkPrivate does not read; stage 17 checks the profile's ACL with icacls")
	}
	srv, ca := newTLSFake(t)
	cfg := newConfigDir(t)
	setAccess(t, cfg, srv.URL)
	mustRun(t, "--config-dir", cfg, "enroll", "--server", srv.URL, "--code", "bt_e_x_CODE", "--host-label", "box-w", "--ca-file", ca)
	file := filepath.Join(cfg, "cf-access.json")
	if err := os.Chmod(file, 0o644); err != nil {
		t.Fatal(err)
	}
	n := len(srv.requests())
	for _, args := range [][]string{
		{"enroll", "--server", srv.URL, "--code", "bt_e_x_TWO", "--host-label", "box-w", "--ca-file", ca},
		{"session", "start", "--role", "PA=implementer"},
		{"call", "ticket.get", "key=PA-7"},
		{"cf-access", "show"},
	} {
		r := run(t, append([]string{"--config-dir", cfg}, args...)...)
		if r.code != cli.ExitRefused || !strings.Contains(r.stderr, file+" is open to other users (mode 0644) and Baton keeps tokens there, so it refuses to use it: run chmod 600 "+file) {
			t.Fatalf("%v with an open cf-access.json: exit %d: %s", args, r.code, r.stderr)
		}
	}
	if got := sentSince(srv, n); len(got) != 0 {
		t.Fatalf("sent %v with an open cf-access.json; want nothing", got)
	}
	if r := run(t, "--config-dir", cfg, "cf-access", "remove"); r.code != 0 {
		t.Fatalf("remove: exit %d: %s", r.code, r.stderr)
	}
	if _, err := os.Stat(file); err == nil {
		t.Fatal("remove left the open file")
	}
}

// TestAccessSecretNeverShown: the fake secret appears in no output and no
// error of cf-access set, in either form or in any refusal, of show, on a
// damaged file too, or of enroll, session start, session end and call
// against servers that answer 200, a problem document, Access's sign-in,
// Access's 403 page and a 502 page; cf-access.json is the only file that
// holds it; and formatting client.Access, a *client.Client holding it, or
// the CLI's file struct never shows it (plan section 2.4).
func TestAccessSecretNeverShown(t *testing.T) {
	cli.SetEdgeDelay(t, time.Millisecond)
	var outputs []string
	keep := func(r result) result {
		outputs = append(outputs, r.stdout, r.stderr)
		return r
	}
	set := func(cfg, server, in string, extra ...string) result {
		return keep(runIn(t, strings.NewReader(in), append([]string{"--config-dir", cfg, "cf-access", "set", "--server", server}, extra...)...))
	}
	srv, ca := newTLSFake(t)
	scratch := newConfigDir(t)
	for _, in := range []string{headerForm, bareForm, fakeSecret + "\n" + fakeID + "\n", bareForm + fakeSecret + "\n",
		fakeID + "\n" + fakeSecret + "é\n", "CF-Access-Client-Id: " + fakeID + "\n" + fakeSecret + "\n", strings.Repeat(fakeSecret+"\n", 200),
		fakeID + "\n" + fakeSecret + " " + fakeSecret + "\n", fakeSecret + "\nsome-other-id\n"} {
		set(scratch, srv.URL, in)
		set(scratch, srv.URL, in, "--json=false")
		set(scratch, "http://"+strings.TrimPrefix(srv.URL, "https://"), in)
		set(scratch, srv.URL, in, fakeSecret)
	}
	keep(run(t, "--config-dir", scratch, "cf-access", "show"))
	keep(run(t, "--config-dir", scratch, "--json=false", "cf-access", "show"))
	damaged := newConfigDir(t)
	set(damaged, srv.URL, headerForm)
	writePrivate(t, filepath.Join(damaged, "cf-access.json"), `{"server":"`+srv.URL+`","client_id":"`+fakeID+`","client_secret":"`+fakeSecret+`"`)
	keep(run(t, "--config-dir", damaged, "cf-access", "show"))
	writePrivate(t, filepath.Join(damaged, "cf-access.json"), `{"server":"`+srv.URL+`","client_id":"`+fakeID+`","client_secret":"`+fakeSecret+` x"}`)
	keep(run(t, "--config-dir", damaged, "cf-access", "show"))
	keep(run(t, "--config-dir", damaged, "call", "ticket.get", "key=PA-7", "--server", srv.URL, "--ca-file", ca))

	page := func(status int, h map[string]string) func(w http.ResponseWriter, _ seen) {
		return func(w http.ResponseWriter, _ seen) {
			for k, v := range h {
				w.Header().Set(k, v)
			}
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(status)
			_, _ = w.Write([]byte("<html>page</html>"))
		}
	}
	answers := map[string]func(w http.ResponseWriter, _ seen){
		"200":     nil,
		"problem": func(w http.ResponseWriter, _ seen) { writeProblem(w, 403, map[string]any{"code": "human_only"}) },
		"sign-in": page(302, map[string]string{"Location": "https://team.cloudflareaccess.com/cdn-cgi/access/login/x", "Cf-Ray": "8c1f-AMS"}),
		"403":     page(403, map[string]string{"Cf-Ray": "8c1f-AMS"}),
		"502":     page(502, map[string]string{"Cf-Ray": "8c1f-AMS"}),
	}
	cfg := newConfigDir(t)
	set(cfg, srv.URL, headerForm)
	for _, name := range []string{"200", "problem", "sign-in", "403", "502"} {
		// Each round starts enrolled with a session held, as the answers
		// allow.
		srv.mu.Lock()
		srv.answer = nil
		srv.mu.Unlock()
		_ = os.Remove(filepath.Join(cfg, "session.json"))
		keep(run(t, "--config-dir", cfg, "enroll", "--server", srv.URL, "--code", "bt_e_x_CODE", "--host-label", "box-w", "--ca-file", ca))
		keep(run(t, "--config-dir", cfg, "session", "start", "--role", "PA=implementer"))
		srv.mu.Lock()
		srv.answer = answers[name]
		srv.mu.Unlock()
		keep(run(t, "--config-dir", cfg, "call", "ticket.get", "key=PA-7"))
		keep(run(t, "--config-dir", cfg, "call", "entry.append", "key=PA-7", "--body", `{"idempotency_key":"k1","kind":"note","body":"x"}`))
		keep(run(t, "--config-dir", cfg, "session", "end"))
		keep(run(t, "--config-dir", cfg, "session", "start", "--role", "PA=implementer", "--replace"))
		keep(run(t, "--config-dir", cfg, "enroll", "--server", srv.URL, "--code", "bt_e_x_TWO", "--host-label", "box-w", "--ca-file", ca, "--replace"))
	}
	for _, o := range outputs {
		if strings.Contains(o, fakeSecret) {
			t.Fatalf("the secret was shown: %s", o)
		}
	}

	// cf-access.json is the only file that holds it.
	for _, dir := range []string{cfg, scratch} {
		err := filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
			if err != nil || e.IsDir() {
				return err
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			if strings.Contains(string(b), fakeSecret) != (e.Name() == "cf-access.json") {
				t.Errorf("%s holds the secret: %v", p, strings.Contains(string(b), fakeSecret))
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	tok := client.Access{Server: srv.URL, ClientID: fakeID, ClientSecret: fakeSecret}
	c, err := client.New(client.Options{Server: srv.URL, CAFile: ca, Access: &tok})
	if err != nil {
		t.Fatal(err)
	}
	swapped := client.Access{Server: srv.URL, ClientID: fakeSecret, ClientSecret: "some-other-id"}
	for _, v := range []any{tok, &tok, c, cli.AccessFileForTest(srv.URL, fakeID, fakeSecret), swapped, cli.AccessFileForTest(srv.URL, fakeSecret, "some-other-id")} {
		for _, verb := range []string{"%v", "%+v", "%#v"} {
			if s := fmt.Sprintf(verb, v); strings.Contains(s, fakeSecret) {
				t.Fatalf("%s of %T shows the secret: %s", verb, v, s)
			}
		}
	}
	for _, a := range []client.Access{tok, swapped} {
		if b, _ := json.Marshal(a); strings.Contains(string(b), fakeSecret) {
			t.Fatalf("JSON of client.Access shows the secret: %s", b)
		}
	}
}
