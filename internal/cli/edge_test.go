package cli_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"baton/internal/cli"
)

// edgePage answers every request with a proxy's HTML page.
func edgePage(status int, header map[string]string) func(w http.ResponseWriter, _ seen) {
	return func(w http.ResponseWriter, _ seen) {
		for k, v := range header {
			w.Header().Set(k, v)
		}
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(status)
		_, _ = w.Write([]byte("<!DOCTYPE html><html><body>a page</body></html>"))
	}
}

// TestEdgeMessages: each answer from something in front of Baton gets the
// message of plan sections 3 and 5, naming the request and the server, the
// Cf-Ray id, what it means and the fix; the fix for a sign-in or a refusal
// follows what the Access file holds; and standard output stays empty.
func TestEdgeMessages(t *testing.T) {
	cli.SetEdgeDelay(t, time.Millisecond)
	const ray = "8c1f2a3b4c5d6e7f-AMS"
	cf := map[string]string{"Cf-Ray": ray, "Server": "cloudflare"}
	srv, ca := newTLSFake(t)
	s := srv.URL

	noFile := newConfigDir(t)
	otherFile := newConfigDir(t)
	setAccess(t, otherFile, "https://baton-api.example.org")
	thisFile := newConfigDir(t)
	setAccess(t, thisFile, s)
	f := func(dir string) string { return filepath.Join(dir, "cf-access.json") }

	signInLoc := map[string]string{"Location": "https://team.cloudflareaccess.com/cdn-cgi/access/login/baton-api.example.org?kid=x&redirect_url=%2Fv1", "Cf-Ray": ray}
	get := []string{"ticket.get", "key=PA-7"}
	unknown := ". Whether it took effect is unknown, so it was not sent again. Fix: read what it changes before sending it again; a change sent with expected_version that took effect is refused 409 if sent again"
	for _, c := range []struct {
		name   string
		dir    string
		status int
		header map[string]string
		args   []string
		code   int
		want   string
	}{
		{"a sign-in redirect, no token stored", noFile, 302, signInLoc, get, cli.ExitAuth,
			"Cloudflare Access answered GET /v1/tickets/PA-7 at " + s + " with its sign-in (302, Cf-Ray " + ray + "), not Baton: it did not accept this host's service token. Fix: no Cloudflare Access service token is stored in " + noFile + "; store this host's with baton cf-access set --server " + s + " (it reads standard input)"},
		{"Access's 401, a token for another server", otherFile, 401, cf, get, cli.ExitAuth,
			"Cloudflare Access answered GET /v1/tickets/PA-7 at " + s + " with its sign-in (401, Cf-Ray " + ray + "), not Baton: it did not accept this host's service token. Fix: " + f(otherFile) + " holds the token for https://baton-api.example.org, not " + s + "; use --server https://baton-api.example.org, or store this server's token with baton cf-access set --server " + s},
		{"Access's 401, this server's token", thisFile, 401, cf, get, cli.ExitAuth,
			"Cloudflare Access answered GET /v1/tickets/PA-7 at " + s + " with its sign-in (401, Cf-Ray " + ray + "), not Baton: it did not accept this host's service token. Fix: the token in " + f(thisFile) + " may be wrong, expired or revoked, or not named in the API hostname's policy; ask whoever manages the Cloudflare account for a new one and store it with baton cf-access set --server " + s},
		{"Access's 403 on a blocked path", thisFile, 403, cf, []string{"enrolment.status"}, cli.ExitRefused,
			"Cloudflare Access refused GET /v1/enrolment-requests/self at " + s + " (403, Cf-Ray " + ray + ") before Baton saw it: the API hostname blocks sign-in, setup, password links and enrolment requests, which are for people on the people's hostname. Fix: enrol with baton enroll --code"},
		{"Access's 403 on another path", thisFile, 403, cf, []string{"workspace.list"}, cli.ExitRefused,
			"Cloudflare refused GET /v1/workspaces at " + s + " (403, Cf-Ray " + ray + ") before Baton saw it: Access's policy for the API hostname did not admit this host's service token, or a Cloudflare firewall rule blocked the request; whoever manages the Cloudflare account can look up its Cf-Ray id to see which. Fix: the token in " + f(thisFile) + " may be wrong, expired or revoked, or not named in the API hostname's policy; ask whoever manages the Cloudflare account for a new one and store it with baton cf-access set --server " + s},
		{"a 403 on another path with no Cf-Ray", noFile, 403, map[string]string{"Server": "cloudflare"}, []string{"workspace.list"}, cli.ExitRefused,
			"Cloudflare refused GET /v1/workspaces at " + s + " (403) before Baton saw it: Access's policy for the API hostname did not admit this host's service token, or a Cloudflare firewall rule blocked the request. Fix: no Cloudflare Access service token is stored in " + noFile + "; store this host's with baton cf-access set --server " + s + " (it reads standard input)"},
		{"Cloudflare's 404 for a path no route passes", thisFile, 404, cf, get, cli.ExitFailure,
			s + " answered GET /v1/tickets/PA-7 with 404 Not Found through Cloudflare (Cf-Ray " + ray + "), not with a problem document, as Baton's API answers. Fix: check --server, which must be Baton's own origin, and that the tunnel's route, or any proxy in front of Baton, passes /v1/ to it"},
		{"a proxy's 200 page", thisFile, 200, cf, get, cli.ExitFailure,
			s + " answered GET /v1/tickets/PA-7 with 200 OK through Cloudflare (Cf-Ray " + ray + "), but not in JSON, as Baton's API answers: a proxy in front of Baton answered instead, such as one on this network that inspects https, or the tunnel's route passes /v1/ elsewhere. Fix: check --server, which must be Baton's own origin, and that any proxy in front of Baton, and the tunnel's route, pass /v1/ to it"},
		{"a proxy's 400 page", thisFile, 400, nil, get, cli.ExitFailure,
			s + " answered GET /v1/tickets/PA-7 with 400 Bad Request, not with a problem document, as Baton's API answers. Fix: check --server, which must be Baton's own origin, and that the tunnel's route, or any proxy in front of Baton, passes /v1/ to it"},
		{"another redirect", thisFile, 301, map[string]string{"Location": "https://elsewhere.example.org/v1/tickets/PA-7?x=1"}, get, cli.ExitFailure,
			s + " answered GET /v1/tickets/PA-7 with a redirect (301) to https://elsewhere.example.org/v1/tickets/PA-7, which Baton's API never sends, so it was not followed and no token went there. Fix: check --server; it must be Baton's own origin"},
		{"a 502 page on a read, retries spent", thisFile, 502, cf, get, cli.ExitRetryable,
			"Cloudflare answered GET /v1/tickets/PA-7 at " + s + " with its 502 page, Cf-Ray " + ray + ", not Baton, after 4 attempts: Baton did not answer through the tunnel: it may be stopped or restarting, or its host asleep"},
		{"a 530 page on a keyed write, retries spent", thisFile, 530, cf, []string{"entry.append", "key=PA-7", "--body", `{"idempotency_key":"PA-7:n:1","kind":"note","body":"x"}`}, cli.ExitRetryable,
			"Cloudflare answered POST /v1/tickets/PA-7/entries at " + s + " with its 530 page, Cf-Ray " + ray + ", not Baton, after 4 attempts: the tunnel to Baton is down: the server's host may be asleep or offline; sending it again with the same idempotency_key is safe: Baton applies it once"},
		{"a page whose wait would pass the budget", thisFile, 503, map[string]string{"Cf-Ray": ray, "Retry-After": "40"}, get, cli.ExitRetryable,
			"Cloudflare answered GET /v1/tickets/PA-7 at " + s + " with its 503 page, Cf-Ray " + ray + ", not Baton, after 1 attempt: Cloudflare could not pass the request to Baton (not retried: waiting 40s more would pass the client's 30s retry budget)"},
		{"a 429 page", thisFile, 429, map[string]string{"Cf-Ray": ray, "Retry-After": "0"}, get, cli.ExitRetryable,
			"Cloudflare answered GET /v1/tickets/PA-7 at " + s + " with its 429 page, Cf-Ray " + ray + ", not Baton, after 4 attempts: Cloudflare's rate rule refused it: too many requests from this address"},
		{"a 520 page on a write without a key", thisFile, 520, cf, []string{"ticket.update", "key=PA-7", "--body", `{"expected_version":1,"title":"x"}`}, cli.ExitFailure,
			"Cloudflare answered PATCH /v1/tickets/PA-7 at " + s + " with its 520 page, Cf-Ray " + ray + ", not Baton: Baton did not answer through the tunnel: it may be stopped or restarting, or its host asleep" + unknown},
		{"a 524 page on a long-poll", thisFile, 524, cf, []string{"event.read", "ws=PA", "wait=30"}, cli.ExitFailure,
			"Cloudflare cut the long-poll GET /v1/workspaces/PA/events at " + s + " at its time limit for an answer (524, Cf-Ray " + ray + "); it was not retried, since the same wait would be cut again. Fix: keep wait at 90 or less, and start the server with --max-poll-wait 90"},
		{"a 502 page with no Cloudflare marker", thisFile, 502, nil, get, cli.ExitRetryable,
			"a proxy in front of Baton answered GET /v1/tickets/PA-7 at " + s + " with its 502 page, not Baton, after 4 attempts: Baton did not answer through the tunnel: it may be stopped or restarting, or its host asleep"},
	} {
		t.Run(c.name, func(t *testing.T) {
			srv.mu.Lock()
			srv.answer = edgePage(c.status, c.header)
			srv.mu.Unlock()
			r := run(t, append([]string{"--config-dir", c.dir, "call", "--server", s, "--ca-file", ca}, c.args...)...)
			if r.code != c.code || strings.TrimSpace(r.stderr) != "baton: "+c.want {
				t.Fatalf("exit %d, want %d\n got: %s\nwant: baton: %s", r.code, c.code, strings.TrimSpace(r.stderr), c.want)
			}
			if r.stdout != "" {
				t.Fatalf("a proxy's page was printed: %q", r.stdout)
			}
		})
	}

	// baton enroll --code and baton session start add what an unknown
	// outcome leaves behind.
	cfg := newConfigDir(t)
	setAccess(t, cfg, s)
	srv.mu.Lock()
	srv.answer = edgePage(502, cf)
	srv.mu.Unlock()
	r := run(t, "--config-dir", cfg, "enroll", "--server", s, "--code", "bt_e_x_CODE", "--host-label", "box-w", "--ca-file", ca)
	if want := "baton: Cloudflare answered POST /v1/enroll at " + s + " with its 502 page, Cf-Ray " + ray + ", not Baton: Baton did not answer through the tunnel: it may be stopped or restarting, or its host asleep" + unknown +
		"; the enrolment code may be spent: if enrolling again is refused 401, ask an admin to add the connection again for a new code"; r.code != cli.ExitFailure || strings.TrimSpace(r.stderr) != want {
		t.Fatalf("enroll: exit %d\n got: %s\nwant: %s", r.code, strings.TrimSpace(r.stderr), want)
	}
	srv.mu.Lock()
	srv.answer = nil
	srv.mu.Unlock()
	mustRun(t, "--config-dir", cfg, "enroll", "--server", s, "--code", "bt_e_x_CODE", "--host-label", "box-w", "--ca-file", ca)
	srv.mu.Lock()
	srv.answer = edgePage(502, cf)
	srv.mu.Unlock()
	r = run(t, "--config-dir", cfg, "session", "start", "--role", "PA=implementer")
	if want := "baton: Cloudflare answered POST /v1/sessions at " + s + " with its 502 page, Cf-Ray " + ray + ", not Baton: Baton did not answer through the tunnel: it may be stopped or restarting, or its host asleep" + unknown +
		"; a session may have started with no record here: " + leftWords(); r.code != cli.ExitFailure || strings.TrimSpace(r.stderr) != want {
		t.Fatalf("session start: exit %d\n got: %s\nwant: %s", r.code, strings.TrimSpace(r.stderr), want)
	}
	if r.stdout != "" {
		t.Fatalf("session start printed %q", r.stdout)
	}

	// baton session end, whose outcome is unknown, may be run again: if the
	// end took effect, Baton's 401 clears the record.
	srv.mu.Lock()
	srv.answer = nil
	srv.mu.Unlock()
	mustRun(t, "--config-dir", cfg, "session", "start", "--role", "PA=implementer")
	id := heldSession(t, cfg)
	srv.mu.Lock()
	srv.answer = edgePage(502, cf)
	srv.mu.Unlock()
	r = run(t, "--config-dir", cfg, "session", "end")
	if want := "baton: Cloudflare answered POST /v1/sessions/" + id + "/end at " + s + " with its 502 page, Cf-Ray " + ray + ", not Baton: Baton did not answer through the tunnel: it may be stopped or restarting, or its host asleep. Whether it took effect is unknown, so it was not sent again. Fix: run baton session end: if the session has already ended, Baton's 401 clears the record here"; r.code != cli.ExitFailure || strings.TrimSpace(r.stderr) != want {
		t.Fatalf("session end: exit %d\n got: %s\nwant: %s", r.code, strings.TrimSpace(r.stderr), want)
	}
	if heldSession(t, cfg) != id {
		t.Fatalf("session end on a 502 page dropped the session it holds")
	}
}

// access401 answers every request with Cloudflare Access's 401 page: no
// problem document.
var access401 = edgePage(http.StatusUnauthorized, map[string]string{"Cf-Ray": "8c1f2a3b4c5d6e7f-AMS", "Server": "cloudflare"})

// TestSessionEndKeepsTheFileOnAnAccess401: a 401 that is not Baton's,
// Access's sign-in, says nothing of the session, so baton session end exits
// 4 with the sign-in's message and keeps session.json; Baton's own 401
// still means the session had ended (plan section 3). Guard
// cli_edge_401_kept.
func TestSessionEndKeepsTheFileOnAnAccess401(t *testing.T) {
	srv := newFake(t)
	cfg := newConfigDir(t)
	mustRun(t, "--config-dir", cfg, "enroll", "--server", srv.URL, "--code", "bt_e_x_CODE", "--host-label", "box-a")
	mustRun(t, "--config-dir", cfg, "session", "start", "--role", "PA=implementer")
	held := filepath.Join(cfg, "session.json")
	before, err := os.ReadFile(held)
	if err != nil {
		t.Fatal(err)
	}
	srv.mu.Lock()
	srv.answer = access401
	srv.mu.Unlock()
	r := run(t, "--config-dir", cfg, "session", "end")
	if r.code != cli.ExitAuth || !strings.Contains(r.stderr, "Cloudflare Access answered POST /v1/sessions/") || !strings.Contains(r.stderr, "with its sign-in (401") {
		t.Fatalf("session end on Access's 401: exit %d: %s", r.code, r.stderr)
	}
	if now, err := os.ReadFile(held); err != nil || string(now) != string(before) {
		t.Fatalf("session end on Access's 401 changed session.json: %v", err)
	}
	// Baton's own 401 still means it had ended.
	srv.mu.Lock()
	srv.answer = nil
	srv.mu.Unlock()
	srv.endSession(heldSession(t, cfg))
	if r := run(t, "--config-dir", cfg, "session", "end"); r.code != 0 || heldSession(t, cfg) != "" {
		t.Fatalf("session end on Baton's 401: exit %d, holds %q: %s", r.code, heldSession(t, cfg), r.stderr)
	}
}

// notBatons are two successes that are not Baton's answer: a proxy's 200
// page, which the client reads as not Baton's, and a 200 in JSON that does
// not decode as the operation's answer, which this CLI cannot read.
var notBatons = []struct {
	name   string
	answer func(w http.ResponseWriter, _ seen)
	// says is in the message.
	says string
}{
	{"a proxy's 200 page", edgePage(http.StatusOK, map[string]string{"Cf-Ray": "8c1f2a3b4c5d6e7f-AMS"}), "but not in JSON, as Baton's API answers"},
	{"a 200 in JSON that is not the answer", func(w http.ResponseWriter, _ seen) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("[]"))
	}, "which this CLI could not read as its answer"},
}

// TestSuccessNotBatonsKeepsTheSession: a success that is not Baton's
// answer, a proxy's page or JSON that does not decode, says nothing of the
// held session. baton session end, session start and enroll, with
// --replace or without, exit 1 naming it, keep session.json as it was, and
// send nothing after the end or the check; with no session held, session
// start and enroll exit 1 too, and baton call prints nothing of the page.
// Guards client_edge_2xx and cli_unreadable_kept.
func TestSuccessNotBatonsKeepsTheSession(t *testing.T) {
	for _, nb := range notBatons {
		t.Run(nb.name, func(t *testing.T) {
			srv := newFake(t)
			cfg := newConfigDir(t)
			enroll := func(code string, extra ...string) []string {
				return append([]string{"--config-dir", cfg, "enroll", "--server", srv.URL, "--code", code, "--host-label", "box-a"}, extra...)
			}
			start := []string{"--config-dir", cfg, "session", "start", "--role", "PA=implementer"}
			mustRun(t, enroll("bt_e_x_ONE")...)
			mustRun(t, start...)
			files := map[string][]byte{}
			for _, f := range []string{"session.json", "credentials.json"} {
				b, err := os.ReadFile(filepath.Join(cfg, f))
				if err != nil {
					t.Fatal(err)
				}
				files[f] = b
			}
			srv.mu.Lock()
			srv.answer = func(w http.ResponseWriter, r seen) {
				// The list is Baton's: without it, --replace sends no end.
				if strings.HasPrefix(heldList, r.Method+" "+r.Path+" ") {
					writeJSON(w, 200, map[string]any{"tickets": []any{}})
					return
				}
				nb.answer(w, r)
			}
			srv.mu.Unlock()
			for _, c := range []struct {
				name string
				args []string
				// sent is the one request the command may send after read,
				// --replace's list of the tickets the held session holds.
				sent, read string
			}{
				{"session end", []string{"--config-dir", cfg, "session", "end"}, "POST /v1/sessions/", ""},
				{"session start --replace", append(append([]string{}, start...), "--replace"), "POST /v1/sessions/", heldList},
				{"enroll --replace", enroll("bt_e_x_TWO", "--replace"), "POST /v1/sessions/", heldList},
				{"session start", start, "GET /v1/sessions", ""},
				{"enroll", enroll("bt_e_x_TWO"), "GET /v1/sessions", ""},
			} {
				n := len(srv.requests())
				r := run(t, c.args...)
				// Without --replace, a 200 in JSON to the check means the
				// held session is live: refused 2, as ever.
				code := cli.ExitFailure
				if c.sent == "GET /v1/sessions" && nb.name != notBatons[0].name {
					code = cli.ExitRefused
				} else if !strings.Contains(r.stderr, nb.says) {
					t.Errorf("%s: %s; want it to say %q", c.name, r.stderr, nb.says)
				}
				if r.code != code || r.stdout != "" || strings.Contains(r.stderr, "PANIC") {
					t.Errorf("%s: exit %d, stdout %q, stderr %s; want %d with nothing printed", c.name, r.code, r.stdout, r.stderr, code)
				}
				got := sentSince(srv, n)
				if c.read != "" && (len(got) == 0 || got[0] != c.read) {
					t.Errorf("%s sent %v; want %s first", c.name, got, c.read)
				} else if c.read != "" {
					got = got[1:]
				}
				if len(got) != 1 || !strings.HasPrefix(got[0], c.sent) {
					t.Errorf("%s sent %v; want %s alone", c.name, got, c.sent)
				}
				for f, before := range files {
					if now, err := os.ReadFile(filepath.Join(cfg, f)); err != nil || string(now) != string(before) {
						t.Errorf("%s changed %s: %v", c.name, f, err)
					}
				}
			}

			// With no session held, session start and enroll send their
			// request and exit 1, keeping nothing.
			srv.mu.Lock()
			srv.answer = nil
			srv.mu.Unlock()
			mustRun(t, "--config-dir", cfg, "session", "end")
			srv.mu.Lock()
			srv.answer = nb.answer
			srv.mu.Unlock()
			for name, args := range map[string][]string{"session start": start, "enroll": enroll("bt_e_x_THREE")} {
				r := run(t, args...)
				if r.code != cli.ExitFailure || r.stdout != "" || !strings.Contains(r.stderr, nb.says) || heldSession(t, cfg) != "" {
					t.Errorf("%s with none held: exit %d, stdout %q, stderr %s, holds %q; want 1, naming it, holding none", name, r.code, r.stdout, r.stderr, heldSession(t, cfg))
				}
			}
			if now, _ := os.ReadFile(filepath.Join(cfg, "credentials.json")); string(now) != string(files["credentials.json"]) {
				t.Error("enroll changed credentials.json")
			}
		})
	}
}

// TestClientCommandsUseNewClient: every client command makes its client
// through newClient, so each sends the Access token the configuration
// directory holds. client.New is named in internal/cli's code only there:
// a call or a function value, under whatever name the file imports
// internal/client as, a dot import refused. No file but cfaccess.go names
// client.NewHTTPClient.
func TestClientCommandsUseNewClient(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	var sites []string
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		local := ""
		for _, imp := range f.Imports {
			if imp.Path.Value != `"baton/internal/client"` {
				continue
			}
			local = "client"
			if imp.Name != nil {
				local = imp.Name.Name
			}
			if local == "." {
				t.Errorf("%s imports internal/client with a dot, so its New would be named New", name)
			}
		}
		if local == "" || local == "_" {
			continue
		}
		for _, decl := range f.Decls {
			where := "a declaration outside any function"
			if fd, ok := decl.(*ast.FuncDecl); ok {
				where = "func " + fd.Name.Name
			}
			ast.Inspect(decl, func(n ast.Node) bool {
				sel, ok := n.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				if x, ok := sel.X.(*ast.Ident); !ok || x.Name != local {
					return true
				}
				switch sel.Sel.Name {
				case "New":
					sites = append(sites, name+": "+where)
				case "NewHTTPClient":
					if name != "cfaccess.go" {
						t.Errorf("%s: %s builds an HTTP client of its own (%s)", name, where, fset.Position(sel.Pos()))
					}
				}
				return true
			})
		}
	}
	if len(sites) != 1 || sites[0] != "cfaccess.go: func newClient" {
		t.Fatalf("client.New is named at %v; want once, in cfaccess.go's newClient", sites)
	}
}

// TestClientReadsNoEnvironment: Baton's own code in internal/cli and
// internal/client reads no token, secret or file path from the
// environment; the one read is root.go's BATON_CONFIG_DIR, which picks the
// configuration directory. What Go's standard library reads, such as
// HTTPS_PROXY, is outside this check.
func TestClientReadsNoEnvironment(t *testing.T) {
	reads := regexp.MustCompile(`\b(os\.Getenv|os\.LookupEnv|os\.Environ|syscall\.Getenv)\(([^)]*)\)`)
	var found []string
	for _, dir := range []string{".", filepath.Join("..", "client")} {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range reads.FindAllStringSubmatch(string(b), -1) {
				found = append(found, f+": "+m[0])
			}
		}
	}
	if len(found) != 1 || !strings.HasSuffix(found[0], "root.go: os.Getenv(EnvConfigDir)") {
		t.Fatalf("environment reads %v; want only root.go's os.Getenv(EnvConfigDir)", found)
	}
}
