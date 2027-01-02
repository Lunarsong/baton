package cli_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/cli"
)

// fakeServer stands in for a Baton server in the client commands' tests. It
// records every request, answers connection.enroll, session.start, session.end,
// session.list and session.get as the server would, and anything else with
// {"ok":true}, unless answer is set.
type fakeServer struct {
	*httptest.Server

	mu   sync.Mutex
	reqs []seen
	n    int
	// answer, when set, answers every request instead of the defaults.
	answer func(w http.ResponseWriter, r seen)
	// ended lists sessions the server has ended, by id: ending one again,
	// or listing sessions with its token, gets 401 session_ended. A
	// session.end it answers adds to it.
	ended map[string]bool
	// sessions maps each session token the server issued to its session's
	// id.
	sessions map[string]string
	// startDelay holds each session.start this long before it answers.
	startDelay time.Duration
}

// seen is one request the fake server received.
type seen struct {
	Method, Path string
	Query        url.Values
	Auth         string
	Client       string
	Origin       string
	Body         []byte
	// AccessID and AccessSecret are the Cloudflare Access headers' values,
	// each line of each.
	AccessID, AccessSecret []string
	// Proto is the request's HTTP major version, and ALPN the protocol its
	// TLS handshake negotiated: "" over http, or when the client offered
	// none.
	Proto int
	ALPN  string
}

func newFake(t *testing.T) *fakeServer {
	t.Helper()
	f := &fakeServer{}
	f.Server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.Close)
	return f
}

func (f *fakeServer) serve(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	s := seen{Method: r.Method, Path: r.URL.Path, Query: r.URL.Query(), Auth: r.Header.Get("Authorization"),
		Client: r.Header.Get("Baton-Client"), Origin: r.Header.Get("Origin"), Body: b,
		AccessID: r.Header.Values("Cf-Access-Client-Id"), AccessSecret: r.Header.Values("Cf-Access-Client-Secret"),
		Proto: r.ProtoMajor}
	if r.TLS != nil {
		s.ALPN = r.TLS.NegotiatedProtocol
	}
	f.mu.Lock()
	f.reqs = append(f.reqs, s)
	f.n++
	n := f.n
	answer := f.answer
	ended := map[string]bool{}
	for id := range f.ended {
		ended[id] = true
	}
	held := f.sessions[strings.TrimPrefix(s.Auth, "Bearer ")]
	f.mu.Unlock()
	if answer != nil {
		answer(w, s)
		return
	}
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/v1/enroll":
		var in api.ConnectionEnrollBody
		_ = json.Unmarshal(b, &in)
		writeJSON(w, 201, api.ConnectionEnrollOut{
			Connection: api.ConnectionEnrolled{ID: "c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y", Agent: "impl-1", HostLabel: in.HostLabel,
				Workspaces: []string{"PA"}, Responsible: "lead", Version: 2},
			ConnectionToken: fmt.Sprintf("bt_c_conn%d", n), EventSeq: int64(n),
		})
	case r.Method == http.MethodPost && r.URL.Path == "/v1/sessions":
		f.mu.Lock()
		delay := f.startDelay
		f.mu.Unlock()
		time.Sleep(delay)
		var in api.SessionStartBody
		_ = json.Unmarshal(b, &in)
		kind, reported := "agent_run", false
		if strings.HasPrefix(strings.TrimPrefix(s.Auth, "Bearer "), "bt_p_") {
			kind, reported = "human_cli", true
		}
		id, token := fmt.Sprintf("s_01JA6Z3E4M7Q8R2S5T6V7W%04d", n), fmt.Sprintf("bt_s_session%d", n)
		f.mu.Lock()
		if f.sessions == nil {
			f.sessions = map[string]string{}
		}
		f.sessions[token] = id
		f.mu.Unlock()
		// An agent's session gets its workspaces' agent rules: PA's whole,
		// PB's cut with its fix (R298).
		var rules []api.SessionAgentRules
		if kind == "agent_run" {
			rules = []api.SessionAgentRules{{Workspace: "PA", Rules: "- Ask with a question entry, never in a note.\n- Cite each picture in the decision.\n"},
				{Workspace: "PB", Cut: true, Fix: "baton call config.get ws=PB gives its agent_rules whole"}}
		}
		// An agent acting in PA as coordinator gets coordinating's three
		// shapes: a coordinator, an Admin only and both (design section 8).
		var coord []api.SessionCoordinating
		if kind == "agent_run" && in.ActingRoles["PA"] == "coordinator" {
			coord = fakeCoordinating
		}
		writeJSON(w, 201, api.SessionStartOut{
			Coordinating: coord,
			AgentRules:   rules, ArcGuide: map[bool]string{true: "- A plan is 3 to 8 outcome steps.\n"}[kind == "agent_run"],
			Session: api.SessionView{ID: id, Kind: kind, Actor: "impl-1",
				HostLabel: in.HostLabel, HostLabelReported: reported, ActingRoles: in.ActingRoles, StartedAt: 1, ExpiresAt: 2},
			SessionToken: token, EventSeq: int64(n),
			Digest: &api.Digest{Header: api.DigestHeader{Workspaces: []api.DigestWindow{{Workspace: "PA", AsOfSeq: int64(n)}}}, UsedBytes: 90},
		})
	case r.Method == http.MethodGet && r.URL.Path == "/v1/sessions":
		// A session token authenticates only while its session is live.
		if held != "" && ended[held] {
			writeProblem(w, 401, map[string]any{"code": "session_ended", "end_reason": "revoked"})
			return
		}
		writeJSON(w, 200, api.SessionListOut{Sessions: []api.SessionRow{}})
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/sessions/"):
		// session.get, with a session token only while its session is live:
		// the session, with its connection's permissions, one of them added
		// after the session started.
		if held == "" || ended[held] {
			writeProblem(w, 401, map[string]any{"code": "session_ended", "end_reason": "revoked"})
			return
		}
		writeJSON(w, 200, api.SessionGetOut{Session: api.SessionDetail{
			SessionView: api.SessionView{ID: strings.TrimPrefix(r.URL.Path, "/v1/sessions/"), Kind: "agent_run", Actor: "impl-1", HostLabel: "box-a",
				ActingRoles: map[string]string{"PA": "implementer"}, StartedAt: 1, ExpiresAt: 2},
			Scopes: []string{"decide", "read", "write"}, SessionScopes: []string{"read", "write"}, OtherWorkspaces: []string{"PB", "QA"}}})
	case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/v1/sessions/") && strings.HasSuffix(r.URL.Path, "/end"):
		id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v1/sessions/"), "/end")
		if ended[id] {
			writeProblem(w, 401, map[string]any{"code": "session_ended", "end_reason": "connection_revoked"})
			return
		}
		f.endSession(id)
		writeJSON(w, 200, api.SessionEndOut{Session: api.SessionEnded{ID: id, EndReason: "ended"}, EventSeq: int64(n)})
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/workspaces/") && strings.HasSuffix(r.URL.Path, "/tickets"):
		writeJSON(w, 200, api.TicketListOut{Tickets: []api.TicketRow{}})
	default:
		writeJSON(w, 200, map[string]any{"ok": true})
	}
}

// newTLSFake is newFake over https, with a PEM file of its certificate to
// pass as --ca-file. httptest's TLS servers share one certificate, so the
// file trusts every one of them.
func newTLSFake(t *testing.T) (*fakeServer, string) {
	t.Helper()
	return startTLSFake(t, false)
}

// newH2TLSFake is newTLSFake offering h2 before http/1.1 in the TLS
// handshake, as Cloudflare's edge does, so it speaks HTTP/2 to any client
// that offers h2.
func newH2TLSFake(t *testing.T) (*fakeServer, string) {
	t.Helper()
	return startTLSFake(t, true)
}

func startTLSFake(t *testing.T, http2 bool) (*fakeServer, string) {
	t.Helper()
	f := &fakeServer{}
	f.Server = httptest.NewUnstartedServer(http.HandlerFunc(f.serve))
	if http2 {
		f.EnableHTTP2 = true
		f.TLS = &tls.Config{NextProtos: []string{"h2", "http/1.1"}}
	}
	f.StartTLS()
	t.Cleanup(f.Close)
	ca := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: f.Certificate().Raw}), 0o600); err != nil {
		t.Fatal(err)
	}
	return f, ca
}

// endSession records that the server has ended session id, as an end or a
// revocation does.
func (f *fakeServer) endSession(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ended == nil {
		f.ended = map[string]bool{}
	}
	f.ended[id] = true
}

// requests returns what the server has received so far.
func (f *fakeServer) requests() []seen {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]seen(nil), f.reqs...)
}

// last returns the last request received; the test fails if there is none.
func (f *fakeServer) last(t *testing.T) seen {
	t.Helper()
	r := f.requests()
	if len(r) == 0 {
		t.Fatal("the server received no request")
	}
	return r[len(r)-1]
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeProblem answers with a problem document.
func writeProblem(w http.ResponseWriter, status int, doc map[string]any) {
	doc["status"] = status
	if _, ok := doc["fix"]; !ok {
		doc["fix"] = "A fix."
	}
	if _, ok := doc["detail"]; !ok {
		doc["detail"] = "Refused."
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(doc)
}

// result is one command's outcome.
type result struct {
	code           int
	stdout, stderr string
}

// run runs the command line in this process with args.
func run(t *testing.T, args ...string) result {
	t.Helper()
	return runIn(t, nil, args...)
}

// runIn runs the command line with stdin.
func runIn(t *testing.T, stdin io.Reader, args ...string) result {
	t.Helper()
	return runCtx(t, context.Background(), stdin, args...)
}

// runCtx runs the command line with ctx as the command's context, as a
// signal handler would cancel it.
func runCtx(t *testing.T, ctx context.Context, stdin io.Reader, args ...string) result {
	t.Helper()
	var out, errb bytes.Buffer
	root := cli.NewRoot(&out, &errb)
	if stdin != nil {
		root.SetIn(stdin)
	}
	root.SetArgs(args)
	code := 0
	if err := root.ExecuteContext(ctx); err != nil {
		fmt.Fprintln(&errb, "baton:", err)
		code = cli.ExitCode(err)
	}
	return result{code: code, stdout: out.String(), stderr: errb.String()}
}

// mustRun runs args and fails the test unless they exit 0.
func mustRun(t *testing.T, args ...string) result {
	t.Helper()
	r := run(t, args...)
	if r.code != 0 {
		t.Fatalf("baton %s: exit %d\nstdout: %s\nstderr: %s", strings.Join(args, " "), r.code, r.stdout, r.stderr)
	}
	return r
}

// newConfigDir returns a configuration directory path that does not exist
// yet, inside an owner-only temporary directory.
func newConfigDir(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "baton")
}

// writePrivate writes a file owner-only.
func writePrivate(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
}

// decode reads JSON output into v.
func decode(t *testing.T, s string, v any) {
	t.Helper()
	if err := json.Unmarshal([]byte(s), v); err != nil {
		t.Fatalf("decoding %q: %v", s, err)
	}
}

// sessionsIssued returns the ids of the sessions the server has started.
func (f *fakeServer) sessionsIssued() map[string]bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[string]bool{}
	for _, id := range f.sessions {
		out[id] = true
	}
	return out
}
