package cli_test

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/cli"
)

var installIDRe = regexp.MustCompile(api.PatternInstallID)

// secretRe matches any token Baton issues: bt_, its kind, then _.
var secretRe = regexp.MustCompile(`bt_[a-z]+_`)

func skipOnWindows(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Windows keeps file permissions elsewhere")
	}
}

func mode(t *testing.T, path string) os.FileMode {
	t.Helper()
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return st.Mode().Perm()
}

// baton enroll refuses a configuration directory that other users can read,
// before it sends anything, since the directory would hold the connection
// token (plan section 4); so do session start and call. Guard
// cli_private_config_dir.
func TestEnrollRefusesAnOpenConfigDir(t *testing.T) {
	skipOnWindows(t)
	srv := newFake(t)
	cfg := newConfigDir(t)
	if err := os.Mkdir(cfg, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(cfg, 0o755); err != nil {
		t.Fatal(err)
	}
	r := run(t, "--config-dir", cfg, "enroll", "--server", srv.URL, "--code", "bt_e_x_CODE", "--host-label", "box-a")
	if r.code != cli.ExitRefused || !strings.Contains(r.stderr, "open to other users") || !strings.Contains(r.stderr, "chmod 700") {
		t.Fatalf("enroll into a directory others can read: exit %d: %s", r.code, r.stderr)
	}
	if _, err := os.Stat(filepath.Join(cfg, "credentials.json")); err == nil {
		t.Fatal("credentials.json was written")
	}
	tokenFile := filepath.Join(t.TempDir(), "token")
	writePrivate(t, tokenFile, "bt_p_personal\n")
	if r := run(t, "--config-dir", cfg, "session", "start", "--role", "PA=reviewer", "--token-file", tokenFile,
		"--host-label", "box-d", "--server", srv.URL); r.code != cli.ExitRefused {
		t.Fatalf("session start --token-file in a directory others can read: exit %d: %s", r.code, r.stderr)
	}
	if r := run(t, "--config-dir", cfg, "call", "ticket.get", "key=PA-7", "--server", srv.URL); r.code != cli.ExitRefused {
		t.Fatalf("call with a directory others can read: exit %d: %s", r.code, r.stderr)
	}
	if n := len(srv.requests()); n != 0 {
		t.Fatalf("%d requests were sent", n)
	}

	// Made owner-only, the same directory is used.
	if err := os.Chmod(cfg, 0o700); err != nil {
		t.Fatal(err)
	}
	mustRun(t, "--config-dir", cfg, "enroll", "--server", srv.URL, "--code", "bt_e_x_CODE", "--host-label", "box-a")
}

// The configuration directory is made owner-only, and every file in it
// (the connection token, the session token, the install id) is written
// owner-only; a token file others can read is refused, as is a personal
// token file. Guard cli_private_files.
func TestTokenFilesAreOwnerOnly(t *testing.T) {
	skipOnWindows(t)
	srv := newFake(t)
	cfg := newConfigDir(t)
	mustRun(t, "--config-dir", cfg, "enroll", "--server", srv.URL, "--code", "bt_e_x_CODE", "--host-label", "box-a")
	mustRun(t, "--config-dir", cfg, "session", "start", "--role", "PA=implementer")
	if m := mode(t, cfg); m != 0o700 {
		t.Fatalf("the configuration directory is %04o", m)
	}
	// .lock is the directory's lock (finding cli-concurrent-starts-orphan).
	for _, f := range []string{"credentials.json", "session.json", "install-id", ".lock"} {
		if m := mode(t, filepath.Join(cfg, f)); m != 0o600 {
			t.Fatalf("%s is %04o", f, m)
		}
	}
	entries, _ := os.ReadDir(cfg)
	if len(entries) != 4 {
		t.Fatalf("the directory holds %d entries, a temporary file left behind?", len(entries))
	}

	if err := os.Chmod(filepath.Join(cfg, "session.json"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := len(srv.requests())
	if r := run(t, "--config-dir", cfg, "call", "ticket.get", "key=PA-7"); r.code != cli.ExitRefused || !strings.Contains(r.stderr, "chmod 600") {
		t.Fatalf("a session file others can read: exit %d: %s", r.code, r.stderr)
	}
	tokenFile := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(tokenFile, []byte("bt_p_personal\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(tokenFile, 0o644)
	if r := run(t, "--config-dir", newConfigDir(t), "session", "start", "--role", "PA=reviewer", "--token-file", tokenFile,
		"--host-label", "box-d", "--server", srv.URL); r.code != cli.ExitRefused {
		t.Fatalf("a personal token file others can read: exit %d: %s", r.code, r.stderr)
	}
	if n := len(srv.requests()); n != before {
		t.Fatalf("%d requests were sent", n-before)
	}
}

// baton session start --token-file starts a human CLI session with the
// personal token, in a configuration directory that need not exist: it
// makes the directory and an install id, and reports the install id and
// host label (plan section 7). Guard cli_install_id_create.
func TestTokenFileSessionCreatesInstallID(t *testing.T) {
	srv := newFake(t)
	cfg := newConfigDir(t)
	tokenFile := filepath.Join(t.TempDir(), "token")
	writePrivate(t, tokenFile, "bt_p_personal\n")
	r := mustRun(t, "--config-dir", cfg, "session", "start", "--role", "PA=reviewer", "--token-file", tokenFile,
		"--host-label", "box-d", "--server", srv.URL, "--model", "model-x")
	b, err := os.ReadFile(filepath.Join(cfg, "install-id"))
	if err != nil {
		t.Fatalf("no install id was made: %v", err)
	}
	id := strings.TrimSpace(string(b))
	if !installIDRe.MatchString(id) {
		t.Fatalf("install id %q", id)
	}
	got := srv.last(t)
	var body api.SessionStartBody
	decode(t, string(got.Body), &body)
	if got.Path != "/v1/sessions" || got.Auth != "Bearer bt_p_personal" || body.InstallID != id || body.HostLabel != "box-d" ||
		body.ActingRoles["PA"] != "reviewer" || body.ClientVersion != cli.Version || body.Model != "model-x" {
		t.Fatalf("session start sent %s %s %s", got.Path, got.Auth, got.Body)
	}
	var shown struct {
		Session    api.SessionView `json:"session"`
		Credential string          `json:"credential"`
	}
	decode(t, r.stdout, &shown)
	if shown.Credential != "personal_token" || shown.Session.Kind != "human_cli" || strings.Contains(r.stdout, "bt_s_") {
		t.Fatalf("printed %s", r.stdout)
	}

	// The session is used by call, and its token kept owner-only.
	mustRun(t, "--config-dir", cfg, "call", "ticket.get", "key=PA-7")
	if got := srv.last(t); got.Auth != "Bearer bt_s_session1" {
		t.Fatalf("call sent %q", got.Auth)
	}
}

// The install id is made once, by whichever command needs it first, and
// kept: a second enrolment and a personal-token session report the same
// one. Guard cli_install_id_once.
func TestInstallIDMadeOnce(t *testing.T) {
	srv := newFake(t)
	cfg := newConfigDir(t)
	// sent is the install id of the last enrolment or session start.
	sent := func() string {
		reqs := srv.requests()
		for i := len(reqs) - 1; i >= 0; i-- {
			if reqs[i].Method == http.MethodPost && (reqs[i].Path == "/v1/enroll" || reqs[i].Path == "/v1/sessions") {
				var b struct {
					InstallID string `json:"install_id"`
				}
				decode(t, string(reqs[i].Body), &b)
				return b.InstallID
			}
		}
		t.Fatal("no enrolment or session start was sent")
		return ""
	}
	mustRun(t, "--config-dir", cfg, "enroll", "--server", srv.URL, "--code", "bt_e_x_ONE", "--host-label", "box-a")
	first := sent()
	if !installIDRe.MatchString(first) {
		t.Fatalf("install id %q", first)
	}
	mustRun(t, "--config-dir", cfg, "enroll", "--server", srv.URL, "--code", "bt_e_x_TWO", "--host-label", "box-a")
	if second := sent(); second != first {
		t.Fatalf("the second enrolment sent install id %s, the first %s", second, first)
	}
	mustRun(t, "--config-dir", cfg, "session", "start", "--role", "PA=implementer")
	if s := sent(); s != first {
		t.Fatalf("session start sent install id %s, the enrolment %s", s, first)
	}
	tokenFile := filepath.Join(t.TempDir(), "token")
	writePrivate(t, tokenFile, "bt_p_personal")
	mustRun(t, "--config-dir", cfg, "session", "start", "--role", "PA=reviewer", "--token-file", tokenFile, "--host-label", "box-a", "--replace")
	if s := sent(); s != first {
		t.Fatalf("a personal-token session sent install id %s, the enrolment %s", s, first)
	}

	// Two configuration directories on one host are two installs.
	other := newConfigDir(t)
	mustRun(t, "--config-dir", other, "enroll", "--server", srv.URL, "--code", "bt_e_x_THREE", "--host-label", "box-b")
	if s := sent(); s == first {
		t.Fatal("two configuration directories share an install id")
	}
}

// baton enroll sends the code as the bearer credential with the install id,
// host label and client version, keeps the connection token in
// credentials.json and never prints it; a refusal is printed, exits by its
// code and stores nothing; bad arguments are refused before anything is
// sent.
func TestEnroll(t *testing.T) {
	srv := newFake(t)
	cfg := newConfigDir(t)
	r := mustRun(t, "--config-dir", cfg, "enroll", "--server", srv.URL+"/", "--code", " bt_e_cr_X_CODE ", "--host-label", "box-b")
	got := srv.last(t)
	var body api.ConnectionEnrollBody
	decode(t, string(got.Body), &body)
	if got.Method != "POST" || got.Path != "/v1/enroll" || got.Auth != "Bearer bt_e_cr_X_CODE" || body.HostLabel != "box-b" || !installIDRe.MatchString(body.InstallID) || body.ClientVersion != cli.Version {
		t.Fatalf("enroll sent %s %s %q %s", got.Method, got.Path, got.Auth, got.Body)
	}
	var shown struct {
		Connection api.ConnectionEnrolled `json:"connection"`
		InstallID  string                 `json:"install_id"`
		Server     string                 `json:"server"`
	}
	decode(t, r.stdout, &shown)
	if shown.Connection.HostLabel != "box-b" || shown.InstallID != body.InstallID || shown.Server != srv.URL {
		t.Fatalf("printed %s", r.stdout)
	}
	var stored struct {
		ConnectionToken string `json:"connection_token"`
		InstallID       string `json:"install_id"`
		Server          string `json:"server"`
	}
	b, err := os.ReadFile(filepath.Join(cfg, "credentials.json"))
	if err != nil {
		t.Fatal(err)
	}
	decode(t, string(b), &stored)
	if stored.ConnectionToken != "bt_c_conn1" || stored.InstallID != body.InstallID || stored.Server != srv.URL {
		t.Fatalf("credentials.json holds %s", b)
	}
	// The token the fake issued, and any other secret, is never printed.
	if out := r.stdout + r.stderr; strings.Contains(out, stored.ConnectionToken) || secretRe.MatchString(out) {
		t.Fatalf("the connection token was printed: %s %s", r.stdout, r.stderr)
	}

	// A refusal: printed, exit 2, nothing stored.
	srv.answer = func(w http.ResponseWriter, _ seen) {
		writeProblem(w, 403, map[string]any{"code": "connection_mismatch", "detail": "This code is for box-a."})
	}
	fresh := newConfigDir(t)
	r = run(t, "--config-dir", fresh, "enroll", "--server", srv.URL, "--code", "bt_e_x_CODE", "--host-label", "box-c")
	var p map[string]any
	decode(t, r.stdout, &p)
	if r.code != cli.ExitRefused || p["code"] != "connection_mismatch" || !strings.Contains(r.stderr, "box-a") {
		t.Fatalf("a refused enrolment: exit %d\n%s\n%s", r.code, r.stdout, r.stderr)
	}
	if _, err := os.Stat(filepath.Join(fresh, "credentials.json")); err == nil {
		t.Fatal("a refused enrolment stored credentials")
	}
	srv.answer = nil

	before := len(srv.requests())
	for _, bad := range [][]string{
		{"enroll", "--server", srv.URL, "--host-label", "box-a"},
		{"enroll", "--server", srv.URL, "--code", "bt_e_x", "--host-label", "box a"},
		{"enroll", "--server", srv.URL, "--code", "bt_e_x"},
		{"enroll", "--server", srv.URL + "/v1", "--code", "bt_e_x", "--host-label", "box-a"},
		{"enroll", "--server", "ftp://example.org", "--code", "bt_e_x", "--host-label", "box-a"},
		{"enroll", "--code", "bt_e_x", "--host-label", "box-a"},
	} {
		if r := run(t, append([]string{"--config-dir", newConfigDir(t)}, bad...)...); r.code == 0 {
			t.Errorf("baton %s was accepted", strings.Join(bad, " "))
		}
	}
	if n := len(srv.requests()); n != before {
		t.Fatalf("bad arguments sent %d requests", n-before)
	}
}

// baton session start with the connection token reports the enrolled install
// id and host label; it needs an enrolment, and at least one --role, each
// WS=ROLE and one per workspace. show prints the session without its token;
// end ends it and forgets it, and an end refused because the session had
// already ended forgets it too.
func TestSessionStartShowEnd(t *testing.T) {
	srv := newFake(t)
	cfg := newConfigDir(t)
	if r := run(t, "--config-dir", cfg, "session", "start", "--role", "PA=implementer"); r.code == 0 {
		t.Fatal("session start before enrolment succeeded")
	}
	mustRun(t, "--config-dir", cfg, "enroll", "--server", srv.URL, "--code", "bt_e_x_CODE", "--host-label", "box-a")
	if r := run(t, "--config-dir", cfg, "session", "start", "--role", "PA=implementer"); r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	enrolment := srv.requests()[0]
	var eb, sb map[string]any
	decode(t, string(enrolment.Body), &eb)
	decode(t, string(srv.last(t).Body), &sb)
	if sb["install_id"] != eb["install_id"] || sb["host_label"] != "box-a" || srv.last(t).Auth != "Bearer bt_c_conn1" {
		t.Fatalf("session start sent %s with %q; enrolment sent %s", srv.last(t).Body, srv.last(t).Auth, enrolment.Body)
	}
	for _, bad := range [][]string{
		{"session", "start"},
		{"session", "start", "--role", "PA"},
		{"session", "start", "--role", "pa=implementer"},
		{"session", "start", "--role", "PA=implementer", "--role", "PA=reviewer"},
		{"session", "start", "--role", "PA=implementer", "--server", "http://127.0.0.1:1"},
	} {
		if r := run(t, append([]string{"--config-dir", cfg}, bad...)...); r.code == 0 {
			t.Errorf("baton %s was accepted", strings.Join(bad, " "))
		}
	}

	r := mustRun(t, "--config-dir", cfg, "session", "show")
	var shown struct {
		Session    api.SessionView `json:"session"`
		Credential string          `json:"credential"`
	}
	decode(t, r.stdout, &shown)
	if shown.Session.ID == "" || shown.Credential != "connection_token" || strings.Contains(r.stdout, "bt_s_") {
		t.Fatalf("session show printed %s", r.stdout)
	}

	mustRun(t, "--config-dir", cfg, "session", "end", "--reason", "done")
	got := srv.last(t)
	if got.Path != "/v1/sessions/"+shown.Session.ID+"/end" || got.Auth != "Bearer bt_s_session2" || !strings.Contains(string(got.Body), `"reason":"done"`) {
		t.Fatalf("session end sent %s %q %s", got.Path, got.Auth, got.Body)
	}
	if _, err := os.Stat(filepath.Join(cfg, "session.json")); err == nil {
		t.Fatal("the ended session is still held")
	}
	if r := run(t, "--config-dir", cfg, "session", "end"); r.code == 0 {
		t.Fatal("ending with no session held succeeded")
	}

	mustRun(t, "--config-dir", cfg, "session", "start", "--role", "PA=implementer")
	srv.answer = func(w http.ResponseWriter, _ seen) {
		writeProblem(w, 401, map[string]any{"code": "session_ended", "end_reason": "connection_revoked"})
	}
	r = mustRun(t, "--config-dir", cfg, "session", "end")
	var ended api.SessionEndOut
	decode(t, r.stdout, &ended)
	if ended.Session.EndReason != "session_ended, connection_revoked" {
		t.Fatalf("an end after the session had ended printed %s", r.stdout)
	}
	if _, err := os.Stat(filepath.Join(cfg, "session.json")); err == nil {
		t.Fatal("a session the server had ended is still held")
	}
}

// A damaged token file is reported, not used.
func TestDamagedFilesReported(t *testing.T) {
	srv := newFake(t)
	cfg := newConfigDir(t)
	mustRun(t, "--config-dir", cfg, "enroll", "--server", srv.URL, "--code", "bt_e_x_CODE", "--host-label", "box-a")
	writePrivate(t, filepath.Join(cfg, "credentials.json"), "{")
	if r := run(t, "--config-dir", cfg, "session", "start", "--role", "PA=implementer"); r.code == 0 || !strings.Contains(r.stderr, "damaged") {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	b, _ := json.Marshal(map[string]string{"server": srv.URL})
	writePrivate(t, filepath.Join(cfg, "credentials.json"), string(b))
	if r := run(t, "--config-dir", cfg, "session", "start", "--role", "PA=implementer"); r.code == 0 {
		t.Fatalf("a credentials file with no token was used: %s", r.stderr)
	}
	writePrivate(t, filepath.Join(cfg, "install-id"), "not an id\n")
	if r := run(t, "--config-dir", cfg, "enroll", "--server", srv.URL, "--code", "bt_e_x_CODE", "--host-label", "box-a"); r.code == 0 {
		t.Fatal("a damaged install id was used")
	}
}

// heldSession returns the session the directory holds, or "" for none.
func heldSession(t *testing.T, cfg string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(cfg, "session.json"))
	if os.IsNotExist(err) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	var st struct {
		Session api.SessionView `json:"session"`
	}
	decode(t, string(b), &st)
	return st.Session.ID
}

// sentSince lists the requests the server received after the first n, as
// "METHOD PATH (token)".
func sentSince(srv *fakeServer, n int) []string {
	var out []string
	for _, r := range srv.requests()[n:] {
		out = append(out, fmt.Sprintf("%s %s (%s)", r.Method, r.Path, strings.TrimPrefix(r.Auth, "Bearer ")))
	}
	return out
}

// The directory holds one session, and a new one never leaves the old
// one's token live with no local record (review of slice 1). session start
// asks the server whether the held session is still live: if it is, start
// refuses, naming baton session end and --replace, and starts nothing; with
// --replace it ends the held session first. A held session the server has
// ended is replaced without a word, and one that cannot be ended, or a
// session.json that cannot be read, is never replaced. Guard
// cli_session_replace.
// heldList is --replace's read, under the held session's token, of the
// tickets that session holds (ticket.list claimed_by=me), sent before it
// ends the session.
const heldList = "GET /v1/workspaces/PA/tickets (bt_s_session2)"

// afterHeldList is what was sent after that read, which a read refused does
// not stop: the end is tried as before.
func afterHeldList(got []string) []string {
	if len(got) > 0 && strings.HasPrefix(got[0], "GET /v1/workspaces/PA/tickets (") {
		return got[1:]
	}
	return got
}

func TestSessionStartRefusesALiveHeldSession(t *testing.T) {
	srv := newFake(t)
	cfg := newConfigDir(t)
	mustRun(t, "--config-dir", cfg, "enroll", "--server", srv.URL, "--code", "bt_e_x_CODE", "--host-label", "box-a")
	start := []string{"--config-dir", cfg, "session", "start", "--role", "PA=implementer"}
	var first struct {
		Session api.SessionView `json:"session"`
	}
	decode(t, mustRun(t, start...).stdout, &first)
	firstToken := "bt_s_session2"

	// Still live: refused, and nothing started.
	n := len(srv.requests())
	r := run(t, start...)
	if r.code != cli.ExitRefused || !strings.Contains(r.stderr, "baton session end") || !strings.Contains(r.stderr, "--replace") ||
		!strings.Contains(r.stderr, first.Session.ID) {
		t.Fatalf("a second start with a live session held: exit %d: %s", r.code, r.stderr)
	}
	if got, want := sentSince(srv, n), []string{"GET /v1/sessions (" + firstToken + ")"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("a refused start sent %v; want only %v", got, want)
	}
	if h := heldSession(t, cfg); h != first.Session.ID {
		t.Fatalf("the directory holds %q, not the live session %s", h, first.Session.ID)
	}

	// --replace ends it first, then starts the new one.
	n = len(srv.requests())
	var second struct {
		Session      api.SessionView `json:"session"`
		EndedSession string          `json:"ended_session"`
	}
	decode(t, mustRun(t, append(start, "--replace")...).stdout, &second)
	if got, want := sentSince(srv, n), []string{
		heldList,
		"POST /v1/sessions/" + first.Session.ID + "/end (" + firstToken + ")",
		"POST /v1/sessions (bt_c_conn1)",
	}; !reflect.DeepEqual(got, want) {
		t.Fatalf("start --replace sent %v; want %v", got, want)
	}
	if second.EndedSession != first.Session.ID || heldSession(t, cfg) != second.Session.ID {
		t.Fatalf("start --replace printed ended_session %q and holds %q; want %s and %s",
			second.EndedSession, heldSession(t, cfg), first.Session.ID, second.Session.ID)
	}

	// A held session the server has ended (revoked, say) is replaced
	// without a word.
	srv.endSession(second.Session.ID)
	n = len(srv.requests())
	r = mustRun(t, start...)
	if got := sentSince(srv, n); len(got) != 2 || !strings.HasPrefix(got[0], "GET /v1/sessions (bt_s_") || got[1] != "POST /v1/sessions (bt_c_conn1)" {
		t.Fatalf("a start with an ended session held sent %v", got)
	}
	if r.stderr != "" {
		t.Fatalf("replacing an ended session said %q", r.stderr)
	}
	third := heldSession(t, cfg)

	// A held session that cannot be ended (a server that refuses session.end
	// from another address, as none does since finding
	// cli-address-change-strands) is kept, and nothing is started.
	srv.mu.Lock()
	srv.answer = func(w http.ResponseWriter, _ seen) {
		writeProblem(w, 403, map[string]any{"code": "connection_mismatch", "detail": "Session " + third + " is bound to the address it started from."})
	}
	srv.mu.Unlock()
	n = len(srv.requests())
	r = run(t, append(start, "--replace")...)
	if r.code != cli.ExitRefused || !strings.Contains(r.stderr, "connection_mismatch") || !strings.Contains(r.stderr, "revoke") {
		t.Fatalf("start --replace when the held session cannot be ended: exit %d: %s", r.code, r.stderr)
	}
	if got := afterHeldList(sentSince(srv, n)); len(got) != 1 || !strings.HasPrefix(got[0], "POST /v1/sessions/"+third+"/end") {
		t.Fatalf("start --replace when the held session cannot be ended sent %v", got)
	}
	if h := heldSession(t, cfg); h != third {
		t.Fatalf("the directory holds %q, not the session that could not be ended, %s", h, third)
	}
	// Checking it from another address than it started from: the refusal
	// recommends --replace, since session.end is sent from any address.
	r = run(t, start...)
	if r.code != cli.ExitRefused || !strings.Contains(r.stderr, "pass --replace to end it from here, which any address may do") {
		t.Fatalf("start when the check is refused connection_mismatch: exit %d: %s", r.code, r.stderr)
	}
	srv.mu.Lock()
	srv.answer = nil
	srv.mu.Unlock()

	// Cloudflare Access's 401, a page with no problem document, says
	// nothing of the session, which may still be live: the check and
	// --replace's end both exit 4 with the sign-in's message, session.json
	// stays, and nothing is started (plan section 3). Guard
	// cli_edge_401_kept.
	srv.mu.Lock()
	srv.answer = access401
	srv.mu.Unlock()
	for _, args := range [][]string{start, append(start, "--replace")} {
		n = len(srv.requests())
		r = run(t, args...)
		if r.code != cli.ExitAuth || !strings.Contains(r.stderr, "holds session "+third+", which may still be live: Cloudflare Access answered") ||
			!strings.Contains(r.stderr, "no session was started") {
			t.Fatalf("%v on Access's 401: exit %d: %s", args, r.code, r.stderr)
		}
		if got := afterHeldList(sentSince(srv, n)); len(got) != 1 || strings.HasPrefix(got[0], "POST /v1/sessions (") {
			t.Fatalf("%v on Access's 401 sent %v; want the check or the end alone", args, got)
		}
		if h := heldSession(t, cfg); h != third {
			t.Fatalf("%v on Access's 401: the directory holds %q, not the session that may be live, %s", args, h, third)
		}
	}
	srv.mu.Lock()
	srv.answer = nil
	srv.mu.Unlock()

	// A session.json that cannot be read may hold a live token: it is not
	// replaced.
	writePrivate(t, filepath.Join(cfg, "session.json"), "{")
	n = len(srv.requests())
	if r := run(t, append(start, "--replace")...); r.code == 0 || !strings.Contains(r.stderr, "damaged") {
		t.Fatalf("a start over a damaged session.json: exit %d: %s", r.code, r.stderr)
	}
	if got := sentSince(srv, n); len(got) != 0 {
		t.Fatalf("a start over a damaged session.json sent %v", got)
	}
}

// baton enroll treats a held session as session start does, before it
// sends the code, which works once: one that is still live is refused,
// naming baton session end and --replace, and the code is not sent; with
// --replace it is ended first; one the server has ended is forgotten
// without a word; and one whose server cannot be reached is kept. Guard
// cli_session_replace.
func TestEnrollRefusesALiveHeldSession(t *testing.T) {
	srv := newFake(t)
	cfg := newConfigDir(t)
	enroll := func(code string, extra ...string) []string {
		return append([]string{"--config-dir", cfg, "enroll", "--server", srv.URL, "--code", code, "--host-label", "box-a"}, extra...)
	}
	mustRun(t, enroll("bt_e_x_ONE")...)
	creds, err := os.ReadFile(filepath.Join(cfg, "credentials.json"))
	if err != nil {
		t.Fatal(err)
	}
	mustRun(t, "--config-dir", cfg, "session", "start", "--role", "PA=implementer")
	live := heldSession(t, cfg)

	// Still live: refused before the code is sent.
	n := len(srv.requests())
	r := run(t, enroll("bt_e_x_TWO")...)
	if r.code != cli.ExitRefused || !strings.Contains(r.stderr, "baton session end") || !strings.Contains(r.stderr, "--replace") ||
		!strings.Contains(r.stderr, "code was not sent") {
		t.Fatalf("enrolling again with a live session held: exit %d: %s", r.code, r.stderr)
	}
	if got, want := sentSince(srv, n), []string{"GET /v1/sessions (bt_s_session2)"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("a refused enrolment sent %v; want only %v", got, want)
	}
	if now, _ := os.ReadFile(filepath.Join(cfg, "credentials.json")); string(now) != string(creds) || heldSession(t, cfg) != live {
		t.Fatal("a refused enrolment changed the credentials or the session held")
	}

	// --replace ends it, then enrols.
	n = len(srv.requests())
	var e struct {
		EndedSession string `json:"ended_session"`
	}
	decode(t, mustRun(t, enroll("bt_e_x_TWO", "--replace")...).stdout, &e)
	if got, want := sentSince(srv, n), []string{
		heldList,
		"POST /v1/sessions/" + live + "/end (bt_s_session2)",
		"POST /v1/enroll (bt_e_x_TWO)",
	}; !reflect.DeepEqual(got, want) {
		t.Fatalf("enroll --replace sent %v; want %v", got, want)
	}
	if e.EndedSession != live || heldSession(t, cfg) != "" {
		t.Fatalf("enroll --replace printed ended_session %q and holds %q", e.EndedSession, heldSession(t, cfg))
	}

	// A held session the server has ended is forgotten without a word.
	mustRun(t, "--config-dir", cfg, "session", "start", "--role", "PA=implementer")
	srv.endSession(heldSession(t, cfg))
	n = len(srv.requests())
	r = mustRun(t, enroll("bt_e_x_THREE")...)
	if got := sentSince(srv, n); len(got) != 2 || !strings.HasPrefix(got[0], "GET /v1/sessions ") || got[1] != "POST /v1/enroll (bt_e_x_THREE)" {
		t.Fatalf("enrolling with an ended session held sent %v", got)
	}
	if r.stderr != "" || heldSession(t, cfg) != "" {
		t.Fatalf("enrolling with an ended session held said %q and holds %q", r.stderr, heldSession(t, cfg))
	}

	// Cloudflare Access's 401, a page with no problem document, says
	// nothing of the session, which may still be live: enroll and enroll
	// --replace exit 4 with the sign-in's message, session.json stays, and
	// the code is not sent (plan section 3). Guard cli_edge_401_kept.
	mustRun(t, "--config-dir", cfg, "session", "start", "--role", "PA=implementer")
	live = heldSession(t, cfg)
	srv.mu.Lock()
	srv.answer = access401
	srv.mu.Unlock()
	for _, args := range [][]string{enroll("bt_e_x_THREE"), enroll("bt_e_x_THREE", "--replace")} {
		n = len(srv.requests())
		r = run(t, args...)
		if r.code != cli.ExitAuth || !strings.Contains(r.stderr, "holds session "+live+", which may still be live: Cloudflare Access answered") ||
			!strings.Contains(r.stderr, "code was not sent") {
			t.Fatalf("%v on Access's 401: exit %d: %s", args, r.code, r.stderr)
		}
		if got := afterHeldList(sentSince(srv, n)); len(got) != 1 || strings.HasPrefix(got[0], "POST /v1/enroll") {
			t.Fatalf("%v on Access's 401 sent %v; want the check or the end alone", args, got)
		}
		if heldSession(t, cfg) != live {
			t.Fatalf("%v on Access's 401: the directory holds %q, not %s", args, heldSession(t, cfg), live)
		}
	}
	srv.mu.Lock()
	srv.answer = nil
	srv.mu.Unlock()
	mustRun(t, "--config-dir", cfg, "session", "end")

	// A held session whose server cannot be reached may still be live: it
	// is kept, and the code is not sent.
	mustRun(t, "--config-dir", cfg, "session", "start", "--role", "PA=implementer")
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	b, err := os.ReadFile(filepath.Join(cfg, "session.json"))
	if err != nil {
		t.Fatal(err)
	}
	writePrivate(t, filepath.Join(cfg, "session.json"), strings.Replace(string(b), srv.URL, gone.URL, 1))
	n = len(srv.requests())
	r = run(t, enroll("bt_e_x_FOUR")...)
	if r.code == 0 || !strings.Contains(r.stderr, "session.json if that server is gone") {
		t.Fatalf("enrolling with a held session whose server is gone: exit %d: %s", r.code, r.stderr)
	}
	if got := sentSince(srv, n); len(got) != 0 {
		t.Fatalf("enrolling with a held session whose server is gone sent %v", got)
	}
}

// A personal-token session on an enrolled host uses the server and the
// certificate authority the host enrolled with, unless told otherwise.
func TestTokenFileSessionUsesTheEnrolledCA(t *testing.T) {
	f := &fakeServer{}
	f.Server = httptest.NewTLSServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.Close)
	ca := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: f.Certificate().Raw}), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := newConfigDir(t)
	if r := run(t, "--config-dir", cfg, "enroll", "--server", f.URL, "--code", "bt_e_x_CODE", "--host-label", "box-a"); r.code == 0 {
		t.Fatal("enrolled with a server whose certificate is not trusted")
	}
	mustRun(t, "--config-dir", cfg, "enroll", "--server", f.URL, "--code", "bt_e_x_CODE", "--host-label", "box-a", "--ca-file", ca)
	tokenFile := filepath.Join(t.TempDir(), "token")
	writePrivate(t, tokenFile, "bt_p_personal")
	mustRun(t, "--config-dir", cfg, "session", "start", "--role", "PA=reviewer", "--token-file", tokenFile, "--host-label", "box-a")
	if got := f.last(t); got.Path != "/v1/sessions" || got.Auth != "Bearer bt_p_personal" {
		t.Fatalf("sent %s %q", got.Path, got.Auth)
	}
	// And baton call reaches it with the session.
	mustRun(t, "--config-dir", cfg, "call", "ticket.get", "key=PA-7")
}

// A session start that cannot store the token of the session it started
// ends that session with the token it holds, and says so; an enrolment that
// cannot store its connection token names connection.revoke, since the code is
// spent (finding cli-write-failure-orphan). Guard cli_end_unstored.
func TestUnstoredTokenLeavesNothingLive(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs a directory its owner cannot write")
	}
	srv := newFake(t)
	cfg := newConfigDir(t)
	mustRun(t, "--config-dir", cfg, "enroll", "--server", srv.URL, "--code", "bt_e_x_CODE", "--host-label", "box-a")
	if err := os.Chmod(cfg, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(cfg, 0o700) })

	r := run(t, "--config-dir", cfg, "session", "start", "--role", "PA=implementer")
	var started []string
	for id := range srv.sessionsIssued() {
		started = append(started, id)
	}
	if r.code == 0 || len(started) != 1 || !strings.Contains(r.stderr, "was ended and no token is left live") {
		t.Fatalf("a start that cannot store its token: exit %d, %d sessions started: %s", r.code, len(started), r.stderr)
	}
	srv.mu.Lock()
	ended := srv.ended[started[0]]
	srv.mu.Unlock()
	if !ended || heldSession(t, cfg) != "" {
		t.Fatalf("session %s was left live (ended %v), or the directory holds %q", started[0], ended, heldSession(t, cfg))
	}

	r = run(t, "--config-dir", cfg, "enroll", "--server", srv.URL, "--code", "bt_e_y_CODE", "--host-label", "box-a")
	if r.code == 0 || !strings.Contains(r.stderr, "connection.revoke") || !strings.Contains(r.stderr, "c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y") {
		t.Fatalf("an enrolment that cannot store its token: exit %d: %s", r.code, r.stderr)
	}
}

// Two session starts at once in one directory: the second waits for the
// first's lock, then finds its session live and refuses, so one session is
// started and none is left live unrecorded (finding
// cli-concurrent-starts-orphan). Guard cli_dir_lock.
func TestConcurrentStartsStartOne(t *testing.T) {
	srv := newFake(t)
	cfg := newConfigDir(t)
	mustRun(t, "--config-dir", cfg, "enroll", "--server", srv.URL, "--code", "bt_e_x_CODE", "--host-label", "box-a")
	srv.mu.Lock()
	srv.startDelay = 300 * time.Millisecond
	srv.mu.Unlock()
	var wg sync.WaitGroup
	results := make([]result, 2)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = run(t, "--config-dir", cfg, "session", "start", "--role", "PA=implementer")
		}()
	}
	wg.Wait()
	codes := []int{results[0].code, results[1].code}
	sort.Ints(codes)
	issued := srv.sessionsIssued()
	if !reflect.DeepEqual(codes, []int{0, cli.ExitRefused}) || len(issued) != 1 {
		t.Fatalf("two starts at once: exits %v, %d sessions started; want one started and one refused\n%s\n%s",
			codes, len(issued), results[0].stderr, results[1].stderr)
	}
	if h := heldSession(t, cfg); !issued[h] {
		t.Fatalf("the directory holds %q, not the session started", h)
	}
}

// A command that finds an enrolment request waiting in its directory says
// at once what it waits for and how to go on without it (BAT-304); once
// that request's command is stopped, the next one waits for nothing.
func TestSessionStartSaysWhatItWaitsFor(t *testing.T) {
	t.Run("one clock", func(t *testing.T) { sessionStartSaysWhatItWaitsFor(t, 10*time.Minute) })
	t.Run("the server's clock an hour behind", func(t *testing.T) { sessionStartSaysWhatItWaitsFor(t, -50*time.Minute) })
}

func sessionStartSaysWhatItWaitsFor(t *testing.T, lives time.Duration) {
	t.Helper()
	cli.SetPollUnit(t, 10*time.Millisecond)
	cli.SetLockWait(t, 500*time.Millisecond)
	polled := make(chan struct{}, 1)
	rs := newRequestServer(t, func(w http.ResponseWriter) {
		pending(5)(w)
		select {
		case polled <- struct{}{}:
		default:
		}
	})
	rs.lives = lives
	cfg := newConfigDir(t)
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	asked := make(chan result, 1)
	go func() { asked <- runCtx(t, ctx, nil, requestArgs(cfg, rs.URL)...) }()
	select {
	case <-polled:
	case r := <-asked:
		t.Fatalf("the request ended before it was polled: exit %d: %s", r.code, r.stderr)
	}
	// The note reads as a sentence as it stands: a baton that knows no time in it says it whole.
	if b, err := os.ReadFile(filepath.Join(cfg, ".lock-note")); err != nil || !regexp.MustCompile(`^until \d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(Z|[+-]\d\d:\d\d), baton enroll --request waits there for a human to approve coord-1 at `).Match(b) {
		t.Errorf("the note is %q, %v; want a sentence that starts with its time", b, err)
	}
	start := func() string {
		return run(t, "--config-dir", cfg, "session", "start", "--role", "PA=coordinator").stderr
	}
	said, _, _ := strings.Cut(start(), "\n")
	for _, want := range []string{"Waiting up to 500ms for " + cfg, "a human to approve coord-1 at " + rs.URL + "/approve", "stop that command", "--config-dir DIR"} {
		if !strings.Contains(said, want) {
			t.Errorf("a start beside a waiting request said %q first, want %q in it", said, want)
		}
	}
	stop()
	<-asked
	if said := start(); strings.Contains(said, "Waiting") {
		t.Errorf("a start after the request's command was stopped: %s", said)
	}
	// Ctrl-C kills that command, so its note stays: the next command removes it, and no later wait is told of it.
	note := filepath.Join(cfg, ".lock-note")
	if err := os.WriteFile(note, noteUntil(time.Now().Add(time.Minute)), 0o600); err != nil {
		t.Fatal(err)
	}
	start()
	if _, err := os.Stat(note); !os.IsNotExist(err) {
		t.Errorf("a killed command's note after the next one: %v, want it removed", err)
	}
}

// noteUntil is a waiting request's lock note, whose request expires at t.
func noteUntil(t time.Time) []byte {
	return fmt.Appendf(nil, "until %s, baton enroll --request waits there.", t.Format(time.RFC3339))
}

// A killed enroll --request leaves its note where the next command cannot
// remove it. Past the request's expiry it is said of no other holder: the
// wait is said as any other, after a second. So is one whose
// time names no day.
func TestLockNotePastItsExpiryIsNotSaid(t *testing.T) {
	cli.SetLockWait(t, 1200*time.Millisecond)
	hour := time.Now().Add(time.Hour)
	for _, c := range []struct {
		name string
		note []byte
		said string
	}{
		{"before its expiry", noteUntil(hour.UTC()), "until " + hour.Local().Format("15:04:05") + ", baton enroll --request waits there."},
		{"past its expiry", noteUntil(time.Now().Add(-time.Second)), "another baton command is using it."},
		{"with a time of no day", []byte("until 12:00:00, baton enroll --request waits there."), "another baton command is using it."},
	} {
		t.Run(c.name, func(t *testing.T) {
			cfg := newConfigDir(t)
			if err := os.MkdirAll(cfg, 0o700); err != nil {
				t.Fatal(err)
			}
			cli.HoldLock(t, cfg)
			if err := os.WriteFile(filepath.Join(cfg, ".lock-note"), c.note, 0o600); err != nil {
				t.Fatal(err)
			}
			r := run(t, "--config-dir", cfg, "enroll", "--server", "http://127.0.0.1:1", "--code", "bt_e_x_CODE", "--host-label", "box-a")
			said, _, _ := strings.Cut(r.stderr, "\n")
			if !strings.HasPrefix(said, "Waiting up to 1.2s for "+cfg+": ") || !strings.HasSuffix(said, c.said) || strings.Count(r.stderr, "Waiting") != 1 {
				t.Errorf("the wait said %q, want %q once", r.stderr, c.said)
			}
		})
	}
}

// A request's expiry is by the server's clock: one this computer's puts in
// the past, or later than enroll waits, is not when the wait ends.
func TestWaitsUntilByThisComputersClock(t *testing.T) {
	now := time.Now()
	last := now.Add(cli.RequestWaitMax)
	for _, c := range []struct{ expires, want time.Time }{
		{now.Add(10 * time.Minute), now.Add(10 * time.Minute)},
		{last, last},
		{last.Add(time.Second), last},
		{now, last},
		{now.Add(-time.Hour), last},
	} {
		if got := cli.WaitsUntil(c.expires, now); !got.Equal(c.want) {
			t.Errorf("a request that expires %s from now is waited for until %s from now, want %s", c.expires.Sub(now), got.Sub(now), c.want.Sub(now))
		}
	}
}
