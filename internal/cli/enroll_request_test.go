package cli_test

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/cli"
)

// The request's code the fake server issues: the secret enroll --request
// keeps in memory only.
const fakeRequestCode = "bt_r_01JA6Z3E4M7Q8R2S5T6V7W8X9Y_SecretRequestCodeNeverStored"

// requestServer answers enrolment.request, enrolment.status (each poll by
// the next of status, the last repeated) and connection.enroll, recording when
// each status poll came.
type requestServer struct {
	*fakeServer
	mu     sync.Mutex
	status []func(w http.ResponseWriter)
	polls  []time.Time
	asked  api.EnrolmentRequestBody
	lives  time.Duration // until a request expires, as this computer's clock counts it
}

func newRequestServer(t *testing.T, status ...func(w http.ResponseWriter)) *requestServer {
	t.Helper()
	rs := &requestServer{fakeServer: newFake(t), status: status, lives: 10 * time.Minute}
	rs.answer = func(w http.ResponseWriter, r seen) {
		switch {
		case r.Method == http.MethodPost && r.Path == "/v1/enrolment-requests":
			rs.mu.Lock()
			_ = json.Unmarshal(r.Body, &rs.asked)
			rs.mu.Unlock()
			writeJSON(w, 201, api.EnrolmentRequestOut{Request: api.EnrolmentRequestRef{ID: "er_01JA6Z3E4M7Q8R2S5T6V7W8X9Y", Version: 1},
				UserCode: "WDJB-MJHT", VerificationURI: rs.URL + "/approve", VerificationURIComplete: rs.URL + "/approve?code=WDJB-MJHT",
				RequestCode: fakeRequestCode, ExpiresAt: time.Now().Add(rs.lives).UnixMilli(), Interval: 5, EventSeq: 1})
		case r.Method == http.MethodGet && r.Path == "/v1/enrolment-requests/self":
			rs.mu.Lock()
			rs.polls = append(rs.polls, time.Now())
			next := rs.status[0]
			if len(rs.status) > 1 {
				rs.status = rs.status[1:]
			}
			rs.mu.Unlock()
			next(w)
		case r.Method == http.MethodPost && r.Path == "/v1/enroll":
			var in api.ConnectionEnrollBody
			_ = json.Unmarshal(r.Body, &in)
			writeJSON(w, 201, api.ConnectionEnrollOut{
				Connection: api.ConnectionEnrolled{ID: "c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y", Agent: "coord-1", HostLabel: in.HostLabel,
					Workspaces: []string{"PA"}, Responsible: "lead", Version: 2},
				ConnectionToken: "bt_c_from_request", EventSeq: 9})
		default:
			writeProblem(w, 404, map[string]any{"code": "not_found"})
		}
	}
	return rs
}

func pending(interval int) func(w http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		writeJSON(w, 200, api.EnrolmentStatusOut{State: "pending", ExpiresAt: time.Now().Add(9 * time.Minute).UnixMilli(), Interval: interval})
	}
}

func approved(w http.ResponseWriter) {
	writeJSON(w, 200, api.EnrolmentStatusOut{State: "approved", ExpiresAt: time.Now().Add(2 * time.Minute).UnixMilli(), Connection: "c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"})
}

// requestArgs is demo step 1's command line.
func requestArgs(cfg, server string) []string {
	return []string{"--config-dir", cfg, "enroll", "--request", "--server", server, "--host-label", "box-k", "--agent", "coord-1",
		"--new-agent", "--workspace", "PA", "--role", "PA=coordinator", "--role", "BASIC=observer",
		"--scope", "read,write,decide,propose,provision", "--note", "Coordinator for Project A"}
}

// filesHolding lists the files under dir whose bytes contain secret.
func filesHolding(t *testing.T, dir, secret string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(b), secret) {
			out = append(out, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// baton enroll --request (slice 2b follow-up plan, 1a and section 10): it
// asks with demo step 1's body, prints the user code and the approval
// page at once, polls with the request's code until approved, picks the
// connection token up with that code from this directory's install id, and
// stores the token as enroll does. The request's code is kept in memory
// only: no file in the configuration directory holds it, and neither
// output shows it. Guard cli_request_code_memory.
func TestEnrollRequestPicksUpTheToken(t *testing.T) {
	cli.SetPollUnit(t, 10*time.Millisecond)
	rs := newRequestServer(t, pending(5), pending(5), approved)
	cfg := newConfigDir(t)
	r := mustRun(t, requestArgs(cfg, rs.URL)...)

	// The first line, printed at once: the code and the page, no secret.
	first, rest, _ := strings.Cut(r.stdout, "\n")
	var w struct {
		UserCode                string `json:"user_code"`
		VerificationURI         string `json:"verification_uri"`
		VerificationURIComplete string `json:"verification_uri_complete"`
	}
	decode(t, first, &w)
	if w.UserCode != "WDJB-MJHT" || w.VerificationURI != rs.URL+"/approve" || w.VerificationURIComplete != rs.URL+"/approve?code=WDJB-MJHT" {
		t.Fatalf("the first line: %s", first)
	}
	var e struct {
		Connection api.ConnectionEnrolled `json:"connection"`
		InstallID  string                 `json:"install_id"`
	}
	decode(t, rest, &e)
	if e.Connection.ID != "c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y" || e.Connection.Agent != "coord-1" {
		t.Fatalf("the enrolment: %s", rest)
	}
	if strings.Contains(r.stdout+r.stderr, fakeRequestCode) || strings.Contains(r.stdout+r.stderr, "bt_c_from_request") || secretRe.MatchString(r.stdout+r.stderr) {
		t.Fatalf("enroll printed a secret:\n%s\n%s", r.stdout, r.stderr)
	}

	// What it asked for.
	rs.mu.Lock()
	asked := rs.asked
	rs.mu.Unlock()
	want := api.EnrolmentRequestBody{InstallID: e.InstallID, HostLabel: "box-k", ClientVersion: cli.Version, Agent: "coord-1", NewAgent: true,
		Workspaces: []api.EnrolmentWorkspace{{Workspace: "PA", Role: "coordinator"}, {Workspace: "BASIC", Role: "observer"}},
		Scopes:     []string{"read", "write", "decide", "propose", "provision"}, Note: "Coordinator for Project A"}
	if b1, b2 := mustJSON(t, asked), mustJSON(t, want); b1 != b2 {
		t.Fatalf("asked %s\nwant  %s", b1, b2)
	}

	// The polls and the pickup carry the request's code; the pickup the
	// install id that asked.
	var polls, pickups int
	for _, s := range rs.requests() {
		switch s.Path {
		case "/v1/enrolment-requests":
			// No credential, and no origin: a device's request names
			// none (ruling R82f).
			if s.Auth != "" || s.Origin != "" {
				t.Errorf("enrolment.request sent the credential %q and the origin %q", s.Auth, s.Origin)
			}
		case "/v1/enrolment-requests/self":
			polls++
			if s.Auth != "Bearer "+fakeRequestCode {
				t.Errorf("a poll sent %q", s.Auth)
			}
		case "/v1/enroll":
			pickups++
			var in api.ConnectionEnrollBody
			_ = json.Unmarshal(s.Body, &in)
			if s.Auth != "Bearer "+fakeRequestCode || in.InstallID != e.InstallID || in.HostLabel != "box-k" {
				t.Errorf("the pickup sent %q with %+v", s.Auth, in)
			}
		}
	}
	if polls != 3 || pickups != 1 {
		t.Fatalf("%d polls and %d pickups; want 3 and 1", polls, pickups)
	}

	// The token is stored as enroll stores it; the request's code nowhere.
	var creds struct {
		ConnectionToken string `json:"connection_token"`
		InstallID       string `json:"install_id"`
	}
	b, err := os.ReadFile(filepath.Join(cfg, "credentials.json"))
	if err != nil {
		t.Fatal(err)
	}
	decode(t, string(b), &creds)
	if creds.ConnectionToken != "bt_c_from_request" || creds.InstallID != e.InstallID {
		t.Fatalf("credentials.json: %s", b)
	}
	if held := filesHolding(t, cfg, fakeRequestCode); len(held) != 0 {
		t.Fatalf("the request's code is stored in %v", held)
	}
	if held := filesHolding(t, cfg, strings.TrimPrefix(fakeRequestCode, "bt_r_")); len(held) != 0 {
		t.Fatalf("the request's secret is stored in %v", held)
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// enroll --request polls at the interval the server gives, and a poll
// refused as early (429 rate_limited, RFC 8628's slow_down) adds 5 s to it
// from then on (slice 2b follow-up plan, section 2). Guard cli_poll_wait.
func TestEnrollRequestPollsAtTheInterval(t *testing.T) {
	unit := 20 * time.Millisecond
	cli.SetPollUnit(t, unit)
	slow := func(w http.ResponseWriter) {
		writeProblem(w, 429, map[string]any{"code": "rate_limited", "retryable": true, "retry_after_ms": 7000})
	}
	rs := newRequestServer(t, pending(2), slow, pending(0), approved)
	cfg := newConfigDir(t)
	start := time.Now()
	mustRun(t, requestArgs(cfg, rs.URL)...)
	rs.mu.Lock()
	polls := append([]time.Time(nil), rs.polls...)
	rs.mu.Unlock()
	if len(polls) != 4 {
		t.Fatalf("%d polls; want 4", len(polls))
	}
	// The request's interval (5), then the status's (2), then 2+5 after
	// the early poll, kept by the next status that names none.
	wants := []int{5, 2, 7, 7}
	prev := start
	for i, at := range polls {
		if gap := at.Sub(prev); gap < time.Duration(wants[i])*unit {
			t.Errorf("poll %d came %s after the last; want at least %s", i+1, gap, time.Duration(wants[i])*unit)
		}
		prev = at
	}
}

// A denied request exits 2 with the reason, and an expired one 3; neither
// stores a token (slice 2b follow-up plan, section 2; demo step 3).
func TestEnrollRequestDeniedOrExpired(t *testing.T) {
	cli.SetPollUnit(t, time.Millisecond)
	for _, c := range []struct {
		name   string
		status int
		doc    map[string]any
		exit   int
	}{
		{"denied", 403, map[string]any{"code": "enrolment_denied", "detail": "lead denied enrolment request er_01JA6Z3E.", "reason": "Not this host"}, cli.ExitRefused},
		{"expired", 409, map[string]any{"code": "request_closed", "detail": "Enrolment request er_01JA6Z3E is expired.", "state": "expired"}, cli.ExitConflict},
	} {
		t.Run(c.name, func(t *testing.T) {
			rs := newRequestServer(t, pending(1), func(w http.ResponseWriter) { writeProblem(w, c.status, c.doc) })
			cfg := newConfigDir(t)
			r := run(t, requestArgs(cfg, rs.URL)...)
			if r.code != c.exit || !strings.Contains(r.stdout+r.stderr, c.doc["code"].(string)) {
				t.Fatalf("exit %d, want %d\nstdout: %s\nstderr: %s", r.code, c.exit, r.stdout, r.stderr)
			}
			if c.name == "denied" && !strings.Contains(r.stdout, "Not this host") {
				t.Fatalf("the reason is not shown:\n%s", r.stdout)
			}
			if _, err := os.Stat(filepath.Join(cfg, "credentials.json")); !os.IsNotExist(err) {
				t.Fatalf("credentials.json after a %s request: %v", c.name, err)
			}
			for _, s := range rs.requests() {
				if s.Path == "/v1/enroll" {
					t.Fatalf("a %s request was picked up", c.name)
				}
			}
		})
	}
}

// --request takes the flags it needs and refuses what does not fit, before
// asking anything.
func TestEnrollRequestFlags(t *testing.T) {
	rs := newRequestServer(t, approved)
	cfg := newConfigDir(t)
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--request", "--code", "bt_e_x"}, "two ways"},
		{[]string{"--request", "--role", "PA=coordinator"}, "--agent"},
		{[]string{"--request", "--agent", "coord-1"}, "--workspace WS"},
		{[]string{"--request", "--agent", "coord-1", "--role", "PA"}, "WS=ROLE"},
		{[]string{"--request", "--agent", "coord-1", "--role", "PA=a", "--role", "PA=b"}, "two roles"},
		{[]string{"--code", "bt_e_x", "--agent", "coord-1"}, "go with --request"},
	} {
		args := append([]string{"--config-dir", cfg, "enroll", "--server", rs.URL, "--host-label", "box-k"}, c.args...)
		r := run(t, args...)
		if r.code == 0 || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%v: exit %d, stderr %q; want %q", c.args, r.code, r.stderr, c.want)
		}
	}
	if n := len(rs.requests()); n != 0 {
		t.Fatalf("%d requests sent", n)
	}
}

// TestEnrollRequestDefaultRole: --workspace with no --role there asks for
// the workspace's default role, sending the workspace with no role.
func TestEnrollRequestDefaultRole(t *testing.T) {
	cli.SetPollUnit(t, 10*time.Millisecond)
	rs := newRequestServer(t, approved)
	cfg := newConfigDir(t)
	mustRun(t, "--config-dir", cfg, "enroll", "--request", "--server", rs.URL, "--host-label", "box-k", "--agent", "coord-1",
		"--new-agent", "--workspace", "PA", "--role", "BASIC=observer", "--scope", "read")
	rs.mu.Lock()
	asked := rs.asked
	rs.mu.Unlock()
	want := []api.EnrolmentWorkspace{{Workspace: "PA"}, {Workspace: "BASIC", Role: "observer"}}
	if len(asked.Workspaces) != 2 || asked.Workspaces[0] != want[0] || asked.Workspaces[1] != want[1] {
		t.Errorf("the request asked for %+v; want %+v", asked.Workspaces, want)
	}
}
