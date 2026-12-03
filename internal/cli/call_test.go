package cli_test

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/cli"
	"baton/internal/problem"
)

// baton call maps every answer to appendix A11's exit codes: 0 success; 1
// any other failure; 2 refused, with a fix (403, any 422 but the lint, and
// every other 4xx problem document); 3 a version or state conflict (409); 4
// authentication (401); 5 the lint; 6 retryable (429, 503, and a problem the
// server marks retryable), once the retries are spent; 7 a lost claim. It
// prints the answer, a refusal's problem document included, so a script can
// read it (plan section 7). An answer from something in front of Baton
// exits as the hosting step's plan, sections 3 and 5, says: Access's
// sign-in 4, its refusal 2, another redirect 1, an error page 6 on a read
// or a keyed write once its retries are spent, and 1 on a write without a
// key or as a 524 on a long-poll, and any other page, a 200 included, 1;
// such a page is never printed. Guard cli_exit_codes.
func TestCallExitCodes(t *testing.T) {
	cli.SetEdgeDelay(t, time.Millisecond)
	srv := newFake(t)
	signIn := map[string]string{"Location": "https://team.cloudflareaccess.com/cdn-cgi/access/login/baton-api.example.org?kid=x", "Cf-Ray": "8c1f2a3b4c5d6e7f-AMS"}
	ray := map[string]string{"Cf-Ray": "8c1f2a3b4c5d6e7f-AMS", "Server": "cloudflare"}
	get := []string{"ticket.get", "key=PA-7"}
	unkeyed := []string{"ticket.update", "key=PA-7", "--body", `{"expected_version":1,"title":"x"}`}
	keyed := []string{"entry.append", "key=PA-7", "--body", `{"idempotency_key":"PA-7:note:1","kind":"note","body":"x"}`}
	cases := []struct {
		name   string
		status int
		doc    map[string]any // nil: a 2xx JSON body, or a body that is no problem document
		want   int
		// args is the call, ticket.get by default; header is a page's.
		args   []string
		header map[string]string
	}{
		{name: "success", status: 200, want: cli.ExitOK},
		{name: "created", status: 201, want: cli.ExitOK},
		{"unauthenticated", 401, map[string]any{"code": "unauthenticated"}, cli.ExitAuth, nil, nil},
		{"session_ended", 401, map[string]any{"code": "session_ended", "end_reason": "connection_revoked"}, cli.ExitAuth, nil, nil},
		{"token_revoked", 401, map[string]any{"code": "token_revoked"}, cli.ExitAuth, nil, nil},
		{"human_only", 403, map[string]any{"code": "human_only", "who_can": map[string]any{"actors": []string{"lead"}}}, cli.ExitRefused, nil, nil},
		{"access_required", 403, map[string]any{"code": "access_required"}, cli.ExitRefused, nil, nil},
		{"connection_mismatch", 403, map[string]any{"code": "connection_mismatch"}, cli.ExitRefused, nil, nil},
		{"transition_not_allowed", 422, map[string]any{"code": "transition_not_allowed"}, cli.ExitRefused, nil, nil},
		{"required_fields_missing", 422, map[string]any{"code": "required_fields_missing"}, cli.ExitRefused, nil, nil},
		{"idempotency_key_required", 422, map[string]any{"code": "idempotency_key_required"}, cli.ExitRefused, nil, nil},
		{"redaction_lint", 422, map[string]any{"code": "redaction_lint"}, cli.ExitLint, nil, nil},
		{"version_conflict", 409, map[string]any{"code": "version_conflict"}, cli.ExitConflict, nil, nil},
		{"blocked", 409, map[string]any{"code": "blocked"}, cli.ExitConflict, nil, nil},
		{"a 409 marked retryable is still a conflict", 409, map[string]any{"code": "version_conflict", "retryable": true, "retry_after_ms": 1}, cli.ExitConflict, nil, nil},
		{"rate_limited", 429, map[string]any{"code": "rate_limited", "retryable": true, "retry_after_ms": 1}, cli.ExitRetryable, nil, nil},
		{"busy", 503, map[string]any{"code": "busy", "retryable": true, "retry_after_ms": 1}, cli.ExitRetryable, nil, nil},
		{"outcome_unknown under a key", 500, map[string]any{"code": "outcome_unknown", "retryable": true, "retry_after_ms": 1}, cli.ExitRetryable, nil, nil},
		{"outcome_unknown without a key", 500, map[string]any{"code": "outcome_unknown"}, cli.ExitFailure, nil, nil},
		{"internal", 500, map[string]any{"code": "internal"}, cli.ExitFailure, nil, nil},
		{"validation_failed", 400, map[string]any{"code": "validation_failed", "field": "title"}, cli.ExitRefused, nil, nil},
		{"not_found", 404, map[string]any{"code": "not_found"}, cli.ExitRefused, nil, nil},
		{"client_too_old", 426, map[string]any{"code": "client_too_old"}, cli.ExitRefused, nil, nil},
		{"version_required", 428, map[string]any{"code": "version_required"}, cli.ExitRefused, nil, nil},
		{"claim_lost", 409, map[string]any{"code": "claim_lost"}, cli.ExitClaimLost, nil, nil},
		{"not_holder", 403, map[string]any{"code": "not_holder"}, cli.ExitClaimLost, nil, nil},
		// Answers from something in front of Baton (plan sections 3 and 5).
		{"Access's sign-in redirect", 302, nil, cli.ExitAuth, get, signIn},
		{"Access's 401 page", 401, nil, cli.ExitAuth, get, ray},
		{"Access's 403 on a blocked path", 403, nil, cli.ExitRefused, []string{"enrolment.status"}, ray},
		{"Access's 403 on another path", 403, nil, cli.ExitRefused, []string{"workspace.list"}, ray},
		{"another redirect", 301, nil, cli.ExitFailure, get, map[string]string{"Location": "https://elsewhere.example.org/v1/tickets/PA-7"}},
		{"a proxy's error page on a read, retries spent", 502, nil, cli.ExitRetryable, get, ray},
		{"a 502 page on a write without a key", 502, nil, cli.ExitFailure, unkeyed, ray},
		{"a 502 page on a keyed write, retries spent", 502, nil, cli.ExitRetryable, keyed, ray},
		{"a 524 page on a long-poll", 524, nil, cli.ExitFailure, []string{"event.read", "ws=PA", "wait=30"}, ray},
		{"a 429 page", 429, nil, cli.ExitRetryable, get, ray},
		{"a proxy's 200 page", 200, nil, cli.ExitFailure, get, ray},
	}
	cfg := newConfigDir(t)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv.mu.Lock()
			srv.answer = func(w http.ResponseWriter, _ seen) {
				switch {
				case tc.doc != nil:
					doc := map[string]any{}
					for k, v := range tc.doc {
						doc[k] = v
					}
					writeProblem(w, tc.status, doc)
				case tc.status < 300 && tc.header == nil:
					writeJSON(w, tc.status, api.TicketRef{Key: "PA-7", Version: 1})
				default:
					for k, v := range tc.header {
						w.Header().Set(k, v)
					}
					w.Header().Set("Content-Type", "text/html")
					w.WriteHeader(tc.status)
					_, _ = w.Write([]byte("<html>a proxy's page</html>"))
				}
			}
			srv.mu.Unlock()
			args := tc.args
			if args == nil {
				args = get
			}
			r := run(t, append([]string{"--config-dir", cfg, "call", "--server", srv.URL}, args...)...)
			if r.code != tc.want {
				t.Fatalf("%d %v: exit %d, want %d\nstdout: %s\nstderr: %s", tc.status, tc.doc["code"], r.code, tc.want, r.stdout, r.stderr)
			}
			if tc.doc != nil {
				// The problem document is printed, for a script to read.
				var p map[string]any
				decode(t, r.stdout, &p)
				if p["code"] != tc.doc["code"] {
					t.Fatalf("printed %s", r.stdout)
				}
				if !strings.Contains(r.stderr, tc.doc["code"].(string)) {
					t.Fatalf("stderr does not name the code: %s", r.stderr)
				}
			}
			if tc.doc == nil && tc.header != nil && (r.stdout != "" || strings.Contains(r.stderr, "html")) {
				// A proxy's page is nothing a script can read: it is
				// neither printed nor quoted.
				t.Fatalf("a proxy's page was printed\nstdout: %s\nstderr: %s", r.stdout, r.stderr)
			}
		})
	}
}

// A retryable refusal is retried, honouring retry_after_ms, and a 409 never
// is (appendix A11); the client's own tests cover the rules, and this one
// shows that baton call uses them.
func TestCallRetriesOnlyRetryable(t *testing.T) {
	srv := newFake(t)
	cfg := newConfigDir(t)
	calls := 0
	srv.answer = func(w http.ResponseWriter, _ seen) {
		calls++
		if calls < 3 {
			writeProblem(w, 503, map[string]any{"code": "busy", "retryable": true, "retry_after_ms": 1})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true})
	}
	if r := run(t, "--config-dir", cfg, "call", "ticket.get", "key=PA-7", "--server", srv.URL); r.code != 0 || calls != 3 {
		t.Fatalf("busy twice, then success: exit %d after %d calls: %s", r.code, calls, r.stderr)
	}
	calls = 0
	srv.answer = func(w http.ResponseWriter, _ seen) {
		calls++
		writeProblem(w, 409, map[string]any{"code": "version_conflict", "retryable": true, "retry_after_ms": 1})
	}
	if r := run(t, "--config-dir", cfg, "call", "ticket.get", "key=PA-7", "--server", srv.URL); r.code != cli.ExitConflict || calls != 1 {
		t.Fatalf("a 409: exit %d after %d calls", r.code, calls)
	}
}

// A wait to retry that the command's context cuts short is not a retryable
// refusal whose retries were spent: baton call prints the last answer but
// exits with the time-out's code, 1, not 6, and says why (appendix A11 has
// no code of its own for a time-out). A cancellation ends the wait here;
// TestCallTimesOutBeforeAWaitToRetry covers --timeout. Guard
// client_ctx_error.
func TestCallCancelledWhileWaitingToRetry(t *testing.T) {
	srv := newFake(t)
	cfg := newConfigDir(t)
	answered := make(chan struct{}, 1)
	srv.answer = func(w http.ResponseWriter, _ seen) {
		writeProblem(w, 503, map[string]any{"code": "busy", "retryable": true, "retry_after_ms": 20_000})
		answered <- struct{}{}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-answered
		// Long enough for the client to read the answer and start its
		// 20-second wait.
		time.Sleep(200 * time.Millisecond)
		cancel()
	}()
	start := time.Now()
	r := runCtx(t, ctx, nil, "--config-dir", cfg, "call", "ticket.get", "key=PA-7", "--server", srv.URL)
	if r.code != cli.ExitTimeout {
		t.Fatalf("exit %d, want %d (not %d, retryable)\nstdout: %s\nstderr: %s", r.code, cli.ExitTimeout, cli.ExitRetryable, r.stdout, r.stderr)
	}
	if !strings.Contains(r.stderr, "cancelled") || !strings.Contains(r.stderr, "503 busy") {
		t.Fatalf("stderr does not say the wait to retry was cut short: %s", r.stderr)
	}
	var p map[string]any
	decode(t, r.stdout, &p)
	if p["code"] != "busy" {
		t.Fatalf("the last answer was not printed: %s", r.stdout)
	}
	if n := len(srv.requests()); n != 1 || time.Since(start) > 10*time.Second {
		t.Fatalf("%d requests in %s; want one, and no 20-second wait", n, time.Since(start))
	}
}

// name=value fills the operation's path parameters and adds its query
// parameters (repeatable); a name the operation does not take is refused
// before anything is sent. The body comes from --body, --body-file or
// standard input, must be one JSON object, and is refused on an operation
// that takes none.
func TestCallBuildsTheRequest(t *testing.T) {
	srv := newFake(t)
	cfg := newConfigDir(t)

	mustRun(t, "--config-dir", cfg, "call", "ticket.list", "ws=PA", "state=ready", "state=in-review", "limit=5", "--server", srv.URL)
	got := srv.last(t)
	if got.Method != "GET" || got.Path != "/v1/workspaces/PA/tickets" ||
		!reflect.DeepEqual(got.Query["state"], []string{"ready", "in-review"}) || got.Query.Get("limit") != "5" {
		t.Fatalf("ticket.list sent %+v", got)
	}
	if got.Auth != "" {
		t.Fatalf("with no credential held, it sent %q", got.Auth)
	}
	if !strings.HasPrefix(got.Client, "cli/") {
		t.Fatalf("Baton-Client: %q", got.Client)
	}

	body := `{"expected_version":1,"labels":["checkout"]}`
	mustRun(t, "--config-dir", cfg, "call", "ticket.update", "key=PA-7", "--body", body, "--server", srv.URL)
	if got := srv.last(t); got.Method != "PATCH" || got.Path != "/v1/tickets/PA-7" || string(got.Body) != body {
		t.Fatalf("ticket.update sent %s %s %s", got.Method, got.Path, got.Body)
	}

	file := filepath.Join(t.TempDir(), "body.json")
	if err := os.WriteFile(file, []byte(`{"to":"ready","expected_version":2}`), 0o600); err != nil {
		t.Fatal(err)
	}
	mustRun(t, "--config-dir", cfg, "call", "ticket.transition", "key=PA-7", "--body-file", file, "--server", srv.URL)
	if got := srv.last(t); got.Method != "POST" || got.Path != "/v1/tickets/PA-7/transition" || !strings.Contains(string(got.Body), `"to":"ready"`) {
		t.Fatalf("ticket.transition sent %s %s %s", got.Method, got.Path, got.Body)
	}

	r := runIn(t, strings.NewReader(`{"title":"Checkout flow"}`), "--config-dir", cfg, "call", "ticket.create", "ws=PA", "--body", "-", "--server", srv.URL)
	if r.code != 0 {
		t.Fatalf("--body -: exit %d: %s", r.code, r.stderr)
	}
	if got := srv.last(t); got.Path != "/v1/workspaces/PA/tickets" || string(got.Body) != `{"title":"Checkout flow"}` {
		t.Fatalf("ticket.create sent %s %s", got.Path, got.Body)
	}

	// An operation that takes a body, given none, sends an empty object;
	// one that takes no body sends none.
	mustRun(t, "--config-dir", cfg, "call", "session.end", "id=s_01JA6Z3E4M7Q8R2S5T6V7W7K2F", "--server", srv.URL)
	if got := srv.last(t); got.Method != "POST" || got.Path != "/v1/sessions/s_01JA6Z3E4M7Q8R2S5T6V7W7K2F/end" || string(got.Body) != "{}" {
		t.Fatalf("session.end sent %s %s %q", got.Method, got.Path, got.Body)
	}
	mustRun(t, "--config-dir", cfg, "call", "auth.logout", "--server", srv.URL)
	if got := srv.last(t); got.Method != "POST" || len(got.Body) != 0 {
		t.Fatalf("auth.logout sent %s %q", got.Method, got.Body)
	}

	// A body over the server's 1 MiB limit is refused before it is sent.
	big := `{"title":"` + strings.Repeat("a", 1<<20) + `"}`
	bigFile := filepath.Join(t.TempDir(), "big.json")
	if err := os.WriteFile(bigFile, []byte(big), 0o600); err != nil {
		t.Fatal(err)
	}
	before := len(srv.requests())
	if r := runIn(t, strings.NewReader(big), "--config-dir", cfg, "call", "ticket.create", "ws=PA", "--body", "-", "--server", srv.URL); r.code != cli.ExitFailure || !strings.Contains(r.stderr, "over") {
		t.Fatalf("a body over 1 MiB on standard input: exit %d: %s", r.code, r.stderr)
	}
	if r := run(t, "--config-dir", cfg, "call", "ticket.create", "ws=PA", "--body-file", bigFile, "--server", srv.URL); r.code != cli.ExitFailure || !strings.Contains(r.stderr, "over") {
		t.Fatalf("a body file over 1 MiB: exit %d: %s", r.code, r.stderr)
	}
	for _, bad := range [][]string{
		{"call", "no.such_operation"},
		{"call", "ticket.get"},                      // no key
		{"call", "ticket.get", "key=PA-7", "ws=PA"}, // ticket.get takes no ws
		{"call", "ticket.get", "key=PA-7", "nokey"}, // not name=value
		{"call", "ticket.get", "key=PA-7", "--body", `{}`},
		{"call", "ticket.update", "key=PA-7", "--body", `[1]`},
		{"call", "ticket.update", "key=PA-7", "--body", `null`},
		{"call", "ticket.update", "key=PA-7", "--body", `{"a":`},
		{"call", "ticket.update", "key=PA-7", "--body", `{}`, "--body-file", file},
	} {
		args := append(append([]string{"--config-dir", cfg}, bad...), "--server", srv.URL)
		if r := run(t, args...); r.code != cli.ExitFailure {
			t.Errorf("baton %s: exit %d, want 1: %s", strings.Join(bad, " "), r.code, r.stderr)
		}
	}
	if n := len(srv.requests()); n != before {
		t.Fatalf("refused arguments still sent %d requests", n-before)
	}
}

// baton call sends the session token when one is held, and the connection
// token only to an operation that takes a connection token and no session;
// with only the connection token held, it sends that (plan section 7). Guard
// cli_session_first.
func TestCallPrefersTheSessionToken(t *testing.T) {
	srv := newFake(t)
	cfg := newConfigDir(t)
	mustRun(t, "--config-dir", cfg, "enroll", "--server", srv.URL, "--code", "bt_e_cr_01JA6Z3E4M7Q8R2S5T6V7W8X9Y_CODE", "--host-label", "box-a")
	enrolment := srv.last(t)

	// Only the connection token is held: a read sends it.
	mustRun(t, "--config-dir", cfg, "call", "ticket.get", "key=PA-7")
	if got := srv.last(t); got.Auth != "Bearer bt_c_conn1" {
		t.Fatalf("with only the connection token held, ticket.get sent %q (enrol sent %q)", got.Auth, enrolment.Auth)
	}

	mustRun(t, "--config-dir", cfg, "session", "start", "--role", "PA=implementer")
	if got := srv.last(t); got.Auth != "Bearer bt_c_conn1" {
		t.Fatalf("session start sent %q", got.Auth)
	}
	for _, op := range [][]string{
		{"call", "ticket.get", "key=PA-7"},
		{"call", "ticket.update", "key=PA-7", "--body", `{"expected_version":1}`},
		{"call", "event.read", "ws=PA", "after=0"},
	} {
		mustRun(t, append([]string{"--config-dir", cfg}, op...)...)
		if got := srv.last(t); got.Auth != "Bearer bt_s_session3" {
			t.Fatalf("baton %s with a session held sent %q", strings.Join(op, " "), got.Auth)
		}
	}
}

// baton call does not send session.start or connection.enroll, whose answer is
// a token it would print and not keep, past the check that a held session
// is ended first: it names baton session start and baton enroll, which keep
// it, and sends nothing (finding cli-call-session-start-bypass). Guard
// cli_call_own_command.
func TestCallLeavesTokensToTheirCommands(t *testing.T) {
	srv := newFake(t)
	cfg := newConfigDir(t)
	mustRun(t, "--config-dir", cfg, "enroll", "--server", srv.URL, "--code", "bt_e_x_CODE", "--host-label", "box-a")
	mustRun(t, "--config-dir", cfg, "session", "start", "--role", "PA=implementer")
	held := heldSession(t, cfg)
	n := len(srv.requests())
	for op, cmd := range map[string]string{"session.start": "baton session start", "connection.enroll": "baton enroll",
		"enrolment.request": "baton enroll --request"} {
		r := run(t, "--config-dir", cfg, "call", op, "--body",
			`{"acting_roles":{"PA":"implementer"},"install_id":"01JA6Z3E4M7Q8R2S5T6V7W8X9Y","host_label":"box-a","client_version":"0.1.0"}`)
		if r.code != cli.ExitRefused || !strings.Contains(r.stderr, cmd) || strings.Contains(r.stdout, "bt_") {
			t.Fatalf("baton call %s: exit %d\nstdout: %s\nstderr: %s", op, r.code, r.stdout, r.stderr)
		}
	}
	if got := sentSince(srv, n); len(got) != 0 || heldSession(t, cfg) != held {
		t.Fatalf("baton call of a token operation sent %v, or replaced the held session", got)
	}
}

// baton call sends JSON, so it does not send an upload, whose body is a
// multipart form (slice 4 plan, section 10): it says so and sends nothing.
func TestCallLeavesMultipartAlone(t *testing.T) {
	srv := newFake(t)
	cfg := newConfigDir(t)
	mustRun(t, "--config-dir", cfg, "enroll", "--server", srv.URL, "--code", "bt_e_x_CODE", "--host-label", "box-a")
	n := len(srv.requests())
	r := run(t, "--config-dir", cfg, "call", "attachment.upload", "key=PA-7", "--body", `{"filename":"build.log"}`)
	if r.code != cli.ExitRefused || !strings.Contains(r.stderr, "multipart/form-data") {
		t.Fatalf("baton call attachment.upload: exit %d\nstdout: %s\nstderr: %s", r.code, r.stdout, r.stderr)
	}
	if got := sentSince(srv, n); len(got) != 0 {
		t.Fatalf("baton call of an upload sent %v", got)
	}
}

// --server must agree with the server the held credential is for, so a
// token is never sent to another server.
func TestCallKeepsTokensToTheirServer(t *testing.T) {
	srv, other := newFake(t), newFake(t)
	cfg := newConfigDir(t)
	mustRun(t, "--config-dir", cfg, "enroll", "--server", srv.URL, "--code", "bt_e_x_CODE", "--host-label", "box-a")
	if r := run(t, "--config-dir", cfg, "call", "ticket.get", "key=PA-7", "--server", other.URL); r.code == 0 {
		t.Fatalf("a call to another server than the token's was sent")
	}
	if n := len(other.requests()); n != 0 {
		t.Fatalf("the other server received %d requests", n)
	}
}

// baton ops lists every operation of the contract it was built with.
func TestOpsListsEveryOperation(t *testing.T) {
	r := mustRun(t, "ops", "--json")
	var ops []struct {
		Name, Method, Path string
		Credentials        []string
	}
	decode(t, r.stdout, &ops)
	var got, want []string
	for _, o := range ops {
		if o.Method == "" || !strings.HasPrefix(o.Path, "/v1/") || len(o.Credentials) == 0 {
			t.Errorf("%+v", o)
		}
		got = append(got, o.Name)
	}
	for _, s := range api.Specs() {
		want = append(want, s.Name)
	}
	sort.Strings(got)
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("baton ops lists %v\nthe contract has %v", got, want)
	}
	if r := mustRun(t, "ops", "--json=false"); !strings.Contains(r.stdout, "OPERATION") || !strings.Contains(r.stdout, "ticket.transition") {
		t.Fatalf("baton ops as a table:\n%s", r.stdout)
	}
}

// baton version prints the version, and the CLI sends it as Baton-Client.
func TestVersion(t *testing.T) {
	var v struct{ Version, Go string }
	decode(t, mustRun(t, "version", "--json").stdout, &v)
	if v.Version != cli.Version || v.Go == "" {
		t.Fatalf("%+v", v)
	}
}

// TestCallPrintsTheLintsMarkedForm: a lint refusal of a path reaches the
// agent whole on standard output, each match with its fix, which offers
// the path marked on the agent's own host; the call exits 5.
func TestCallPrintsTheLintsMarkedForm(t *testing.T) {
	srv := newFake(t)
	cfg := newConfigDir(t)
	const marked = `Mark it as a path on its host: [D:\captures\run-3](host:win-1). Or attach the file.`
	srv.answer = func(w http.ResponseWriter, _ seen) {
		writeProblem(w, 422, map[string]any{"code": "redaction_lint", "hosts": []string{"win-1"},
			"matches": []map[string]any{{"field": "body", "start": 11, "end": 28, "rule": "abs-path", "match": `D:\captures\run-3`, "fix": marked}}})
	}
	var out, errb bytes.Buffer
	code := cli.Main(context.Background(), []string{"--config-dir", cfg, "call", "entry.append", "key=PA-7", "--server", srv.URL,
		"--body", `{"idempotency_key":"PA-7:note:1","kind":"note","body":"It empties D:\\captures\\run-3."}`}, &out, &errb)
	if code != cli.ExitLint {
		t.Fatalf("a lint refusal: exit %d, want %d: %s", code, cli.ExitLint, errb.String())
	}
	var p struct {
		Matches []struct{ Fix string } `json:"matches"`
	}
	decode(t, out.String(), &p)
	if len(p.Matches) != 1 || p.Matches[0].Fix != marked {
		t.Fatalf("printed %s; want the match with its marked form on host:win-1", out.String())
	}
}

// TestCallPrintsWarnings (R408): baton call prints the answer, whole, to
// standard output, and as text also a success's warnings to standard
// error, one line each with its code and field; as JSON the warnings are
// in the answer alone.
func TestCallPrintsWarnings(t *testing.T) {
	srv := newFake(t)
	cfg := newConfigDir(t)
	srv.answer = func(w http.ResponseWriter, _ seen) {
		writeJSON(w, http.StatusOK, map[string]any{"ticket": map[string]any{"key": "PA-2", "version": 4}, "warnings": []map[string]any{
			{"code": "plan_long", "detail": "12 steps; a plan is about 3 to 8 outcome steps."},
			{"code": "outside_tracker", "field": "title", "detail": "It names an issue outside Baton."}}})
	}
	for mode, want := range map[string]string{
		"--json=false": "warning plan_long: 12 steps; a plan is about 3 to 8 outcome steps.\nwarning outside_tracker (title): It names an issue outside Baton.\n",
		"--json":       "",
	} {
		var out, errb bytes.Buffer
		code := cli.Main(context.Background(), []string{"--config-dir", cfg, mode, "call", "ticket.transition", "key=PA-2", "--server", srv.URL,
			"--body", `{"expected_version":3,"to":"plan-review"}`}, &out, &errb)
		if code != 0 || errb.String() != want {
			t.Fatalf("%s: exit %d, stderr %q; want 0 and %q", mode, code, errb.String(), want)
		}
		var reply struct {
			Warnings []any `json:"warnings"`
		}
		if decode(t, out.String(), &reply); len(reply.Warnings) != 2 {
			t.Errorf("%s: stdout %s; want the answer whole", mode, out.String())
		}
	}
}

// The exit codes name the lint's code, and baton step ticket a create's
// missing goal, without importing internal/problem; this pins the copies.
func TestLintCodeMatchesProblem(t *testing.T) {
	if cli.CodeRedactionLint != problem.CodeRedactionLint {
		t.Fatalf("the CLI maps %q to exit 5; the lint refuses with %q", cli.CodeRedactionLint, problem.CodeRedactionLint)
	}
	if cli.CodeRequiredFieldsMissing != problem.CodeRequiredFieldsMissing {
		t.Fatalf("baton step ticket reads %q; a create needing a goal is refused %q", cli.CodeRequiredFieldsMissing, problem.CodeRequiredFieldsMissing)
	}
}

// --timeout ends a call whose next wait to retry would pass it: through
// cli.Main, as the binary runs it, baton call prints the last answer and
// exits 1, saying it timed out and why, with no wait; a wait that would
// pass the client's 30-second retry budget instead ends the retries, exit
// 6, saying so (finding cli-timeout-exit-unreachable). Guard
// client_deadline_error.
func TestCallTimesOutBeforeAWaitToRetry(t *testing.T) {
	srv := newFake(t)
	cfg := newConfigDir(t)
	after := 20_000
	srv.answer = func(w http.ResponseWriter, _ seen) {
		writeProblem(w, 503, map[string]any{"code": "busy", "retryable": true, "retry_after_ms": after})
	}
	var out, errb bytes.Buffer
	start := time.Now()
	code := cli.Main(context.Background(), []string{"--config-dir", cfg, "call", "ticket.get", "key=PA-7", "--server", srv.URL, "--timeout", "2s"}, &out, &errb)
	if code != cli.ExitTimeout || !strings.Contains(errb.String(), "timed out after 2s") || !strings.Contains(errb.String(), "would pass the deadline") {
		t.Fatalf("retry_after_ms 20000 with --timeout 2s: exit %d, want %d: %s", code, cli.ExitTimeout, errb.String())
	}
	var p map[string]any
	decode(t, out.String(), &p)
	if p["code"] != "busy" || len(srv.requests()) != 1 || time.Since(start) > 10*time.Second {
		t.Fatalf("printed %s after %d requests in %s; want the last answer, one request, no wait", out.String(), len(srv.requests()), time.Since(start))
	}

	after = 35_000
	out.Reset()
	errb.Reset()
	code = cli.Main(context.Background(), []string{"--config-dir", cfg, "call", "ticket.get", "key=PA-7", "--server", srv.URL}, &out, &errb)
	if code != cli.ExitRetryable || !strings.Contains(errb.String(), "retry budget") {
		t.Fatalf("retry_after_ms 35000: exit %d, want %d, saying why it was not retried: %s", code, cli.ExitRetryable, errb.String())
	}
}

// TestCallRefusesPathValues: a path parameter's value that is not one,
// "." or "..", which a router reads as a step in the path, or one that
// would need an escape, is refused before anything is sent, naming the
// parameter and quoting nothing of the value.
func TestCallRefusesPathValues(t *testing.T) {
	srv := newFake(t)
	cfg := newConfigDir(t)
	for _, v := range []string{".", "..", "a/b", "PA-7/entries", "a b", "PA%2D7", "PA-7?x=1"} {
		r := run(t, "--config-dir", cfg, "call", "--server", srv.URL, "ticket.get", "key="+v)
		if want := "baton: ticket.get: path parameter key may hold only letters, digits, '.', '_' and '-', and may not be . or ..; nothing was sent"; r.code != cli.ExitFailure || strings.TrimSpace(r.stderr) != want || r.stdout != "" {
			t.Errorf("key=%s: exit %d, %q; want 1: %s", v, r.code, r.stderr, want)
		}
	}
	if n := len(srv.requests()); n != 0 {
		t.Fatalf("the server received %d requests; want none", n)
	}
	mustRun(t, "--config-dir", cfg, "call", "--server", srv.URL, "ticket.get", "key=PA-7")
}
