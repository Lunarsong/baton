package client

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/guard"
	"baton/internal/problem"
)

func TestMain(m *testing.M) {
	// A misspelt guard name in BATON_GUARD_OFF would otherwise pass with
	// every guard on (scripts/guard-check.sh looks for this message).
	if err := guard.CheckEnv(); err != nil {
		fmt.Fprintln(os.Stderr, "guard:", err)
		os.Exit(3)
	}
	os.Exit(m.Run())
}

// answer is one canned answer of a fake server.
type answer struct {
	status int
	body   string
	header map[string]string
}

func problemAnswer(p *problem.Problem) answer {
	b, err := p.MarshalJSON()
	if err != nil {
		panic(err)
	}
	return answer{status: p.Status, body: string(b), header: map[string]string{"Content-Type": "application/problem+json"}}
}

func okAnswer(body string) answer {
	return answer{status: 200, body: body, header: map[string]string{"Content-Type": "application/json"}}
}

// fake serves its answers in order, repeating the last, and records what it
// received.
type fake struct {
	mu      sync.Mutex
	answers []answer
	got     []*http.Request
	bodies  []string
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	b := new(strings.Builder)
	if r.Body != nil {
		buf := make([]byte, 1<<16)
		n, _ := r.Body.Read(buf)
		b.Write(buf[:n])
	}
	f.got = append(f.got, r.Clone(context.Background()))
	f.bodies = append(f.bodies, b.String())
	a := f.answers[min(len(f.got)-1, len(f.answers)-1)]
	f.mu.Unlock()
	for k, v := range a.header {
		w.Header().Set(k, v)
	}
	w.WriteHeader(a.status)
	_, _ = w.Write([]byte(a.body))
}

func (f *fake) requests() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.got)
}

// newClient serves answers and returns a client for them whose waits are
// recorded instead of slept.
func newClient(t *testing.T, o Options, answers ...answer) (*Client, *fake, *[]time.Duration) {
	t.Helper()
	f := &fake{answers: answers}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	o.Server = srv.URL
	c, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	var waits []time.Duration
	c.sleep = func(ctx context.Context, d time.Duration) error {
		waits = append(waits, d)
		return ctx.Err()
	}
	return c, f, &waits
}

func get(t *testing.T, c *Client) *Response {
	t.Helper()
	res, err := c.Do(context.Background(), Request{Method: http.MethodGet, Path: "/v1/tickets/PA-7"})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func busy(ms int64) *problem.Problem {
	p := problem.New(problem.CodeBusy, "PA's lock was not free within 5 s.", "")
	p.Retryable, p.RetryAfterMs = true, ms
	return p
}

// A refusal the server marks retryable is sent again, after the wait it
// names, until it succeeds (appendix A11).
func TestRetriesRetryable(t *testing.T) {
	c, f, waits := newClient(t, Options{}, problemAnswer(busy(7)), problemAnswer(busy(7)), okAnswer(`{"ok":true}`))
	res := get(t, c)
	if res.Status != 200 || res.Attempts != 3 || f.requests() != 3 {
		t.Fatalf("status %d after %d attempts (%d requests); want 200 after 3", res.Status, res.Attempts, f.requests())
	}
	if want := []time.Duration{7 * time.Millisecond, 7 * time.Millisecond}; fmt.Sprint(*waits) != fmt.Sprint(want) {
		t.Fatalf("waited %v; want retry_after_ms each time: %v", *waits, want)
	}
}

// Without retry_after_ms, Retry-After is honoured; without either, the wait
// doubles from 250 ms.
func TestRetryWaits(t *testing.T) {
	rl := problem.New(problem.CodeRateLimited, "Too many long-polls.", "")
	rl.Retryable = true
	withHeader := problemAnswer(rl)
	withHeader.header["Retry-After"] = "2"
	c, _, waits := newClient(t, Options{MaxAttempts: 2}, withHeader, okAnswer(`{}`))
	get(t, c)
	if fmt.Sprint(*waits) != fmt.Sprint([]time.Duration{2 * time.Second}) {
		t.Fatalf("waited %v; want the Retry-After of 2 s", *waits)
	}
	c, _, waits = newClient(t, Options{MaxAttempts: 4}, problemAnswer(rl))
	res := get(t, c)
	if want := []time.Duration{250 * time.Millisecond, 500 * time.Millisecond, time.Second}; fmt.Sprint(*waits) != fmt.Sprint(want) {
		t.Fatalf("waited %v; want %v", *waits, want)
	}
	if res.Attempts != 4 || res.Problem == nil || res.Problem.Code != problem.CodeRateLimited {
		t.Fatalf("after the last attempt: %d attempts, %+v; want 4 and the rate_limited refusal", res.Attempts, res.Problem)
	}
}

// A retry whose wait would pass MaxRetryWait is not made; the refusal is
// returned, its retries spent, saying why it was not tried again.
func TestRetryWaitBounded(t *testing.T) {
	c, f, waits := newClient(t, Options{MaxRetryWait: time.Second}, problemAnswer(busy(1500)), okAnswer(`{}`))
	res := get(t, c)
	if res.Status != 503 || f.requests() != 1 || len(*waits) != 0 || !strings.Contains(res.NotRetried, "retry budget") {
		t.Fatalf("status %d, %d requests, waits %v, %q; want the 503 at once, saying why", res.Status, f.requests(), *waits, res.NotRetried)
	}

	// A wait too large for a time.Duration passes the budget too: it
	// never wraps into one that is retried at once.
	rl := problem.New(problem.CodeRateLimited, "Too many long-polls.", "")
	rl.Retryable = true
	huge := problemAnswer(rl)
	huge.header["Retry-After"] = "9223372037"
	for name, a := range map[string]answer{"retry_after_ms": problemAnswer(busy(math.MaxInt64)), "Retry-After": huge} {
		c, f, waits := newClient(t, Options{}, a, okAnswer(`{}`))
		res := get(t, c)
		if res.Status != a.status || f.requests() != 1 || len(*waits) != 0 || !strings.Contains(res.NotRetried, "retry budget") {
			t.Fatalf("a %s too large: status %d, %d requests, waits %v, %q; want it at once, saying why", name, res.Status, f.requests(), *waits, res.NotRetried)
		}
	}
}

// A 409 is never retried, even one that claims to be retryable (A11).
func TestNeverRetries409(t *testing.T) {
	p := problem.New(problem.CodeVersionConflict, "PA-7 is at version 2.", "")
	p.Retryable = true
	c, f, _ := newClient(t, Options{}, problemAnswer(p), okAnswer(`{}`))
	res := get(t, c)
	if res.Status != 409 || f.requests() != 1 {
		t.Fatalf("status %d after %d requests; want the 409 at once", res.Status, f.requests())
	}
}

// Only what the server marks retryable is retried: not a 503 or 429
// problem document it did not mark, not outcome_unknown without a key, and
// not a proxy's 503 page on a write without an idempotency key, whose
// outcome is unknown (a read would be retried: TestEdgeErrorsRetried).
func TestRetriesOnlyMarked(t *testing.T) {
	unmarked := problem.New(problem.CodeBusy, "busy", "")
	unknown := problem.New(problem.CodeOutcomeUnknown, "The write may have committed.", "")
	rl := problem.New(problem.CodeRateLimited, "Too many.", "")
	read := Request{Method: http.MethodGet, Path: "/v1/tickets/PA-7"}
	unkeyed := Request{Method: http.MethodPost, Path: "/v1/workspaces/PA/tickets", Body: []byte(`{"title":"x"}`)}
	for _, c := range []struct {
		a   answer
		req Request
	}{
		{problemAnswer(unmarked), read}, {problemAnswer(unknown), read}, {problemAnswer(rl), read},
		{answer{status: 503, body: "<html>proxy</html>", header: map[string]string{"Content-Type": "text/html"}}, unkeyed},
	} {
		cl, f, _ := newClient(t, Options{}, c.a, okAnswer(`{}`))
		res, err := cl.Do(context.Background(), c.req)
		if err != nil {
			t.Fatal(err)
		}
		if res.Status != c.a.status || f.requests() != 1 {
			t.Errorf("%s, %d %.40s: status %d after %d requests; want no retry", c.req.Method, c.a.status, c.a.body, res.Status, f.requests())
		}
	}
}

// A transport failure is not retried: a write may have taken effect.
func TestTransportErrorNotRetried(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := srv.URL
	srv.Close()
	c, err := New(Options{Server: url})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Do(context.Background(), Request{Method: http.MethodPost, Path: "/v1/workspaces/PA/tickets", Body: []byte(`{}`)}); err == nil {
		t.Fatal("no error from a closed server")
	}
}

// The client never follows a redirect, so a credential never travels to
// wherever one points.
func TestNoRedirects(t *testing.T) {
	var hit sync.Map
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/tickets/PA-7", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/elsewhere", http.StatusFound)
	})
	mux.HandleFunc("/elsewhere", func(w http.ResponseWriter, r *http.Request) {
		hit.Store("auth", r.Header.Get("Authorization"))
		w.WriteHeader(200)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c, err := New(Options{Server: srv.URL, Token: "bt_s_secret"})
	if err != nil {
		t.Fatal(err)
	}
	res := get(t, c)
	if res.Status != http.StatusFound {
		t.Errorf("status %d; want the 302 itself", res.Status)
	}
	if v, ok := hit.Load("auth"); ok {
		t.Fatalf("the redirect was followed, with Authorization %q", v)
	}
}

// Every request carries Baton-Client and the bearer token, a body carries
// its content type, and a refusal is read as a problem document.
func TestRequestAndProblem(t *testing.T) {
	who := &problem.WhoCan{Kind: "human", Credential: "web_session", Actors: []string{"lead"}}
	p := problem.New(problem.CodeHumanOnly, "Moving PA-7 to wont-fix is human-only in PA.", "")
	p.WhoCan = who
	c, f, _ := newClient(t, Options{Name: "cli/1.2.3", Token: "bt_s_abc", Header: http.Header{"X-Forwarded-For": {"192.0.2.10"}}}, problemAnswer(p))
	res, err := c.Call(context.Background(), "ticket.transition", map[string]string{"key": "PA-7"}, map[string]any{"to": "wont-fix", "expected_version": 2})
	if err != nil {
		t.Fatal(err)
	}
	r := f.got[0]
	if r.Method != http.MethodPost || r.URL.Path != "/v1/tickets/PA-7/transition" {
		t.Errorf("sent %s %s", r.Method, r.URL.Path)
	}
	for h, want := range map[string]string{"Baton-Client": "cli/1.2.3", "Baton-Places": "marked", "Authorization": "Bearer bt_s_abc", "Content-Type": "application/json", "X-Forwarded-For": "192.0.2.10"} {
		if got := r.Header.Get(h); got != want {
			t.Errorf("%s: %q; want %q", h, got, want)
		}
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(f.bodies[0]), &body); err != nil || body["to"] != "wont-fix" {
		t.Errorf("body %q", f.bodies[0])
	}
	if res.Problem == nil || res.Problem.Code != problem.CodeHumanOnly || res.Problem.WhoCan == nil || res.Problem.WhoCan.Actors[0] != "lead" {
		t.Fatalf("problem %+v", res.Problem)
	}
	var got *problem.Problem
	if !errors.As(res.Err(), &got) || !IsCode(res.Err(), problem.CodeHumanOnly) {
		t.Fatalf("Err() = %v; want the problem", res.Err())
	}
}

// An answer that is neither a success nor a problem document is an
// EdgeError, whose message names the status, the kind, the request and the
// Cf-Ray id, and quotes nothing of the body.
func TestEdgeError(t *testing.T) {
	c, _, _ := newClient(t, Options{MaxAttempts: 1}, answer{status: 502, body: "<html>bad gateway page</html>",
		header: map[string]string{"Content-Type": "text/html", "Cf-Ray": "8c1f2a3b4c5d6e7f-AMS"}})
	err := get(t, c).Err()
	var ee *EdgeError
	if !errors.As(err, &ee) || ee.Status != 502 || ee.Edge.Kind != EdgeErrorPage {
		t.Fatalf("Err() = %v; want an EdgeError for a 502 error page", err)
	}
	if want := "GET /v1/tickets/PA-7: 502 Bad Gateway, Cloudflare's error page, not Baton's answer, Cf-Ray 8c1f2a3b4c5d6e7f-AMS"; err.Error() != want {
		t.Fatalf("Err() = %q; want %q", err, want)
	}
	if strings.Contains(err.Error(), "html") {
		t.Fatalf("Err() quotes the body: %q", err)
	}
	// Any other answer, and a refusal, which may be a Cloudflare firewall
	// rule's as well as Access's.
	for _, c := range []struct {
		a    answer
		want string
	}{
		{answer{status: 404, body: "<html>not found</html>", header: map[string]string{"Content-Type": "text/html", "Cf-Ray": "8c1f-AMS"}},
			"GET /v1/tickets/PA-7: 404 Not Found through Cloudflare, not an answer of Baton's API, Cf-Ray 8c1f-AMS"},
		{answer{status: 400, body: "<html>bad request</html>", header: map[string]string{"Content-Type": "text/html"}},
			"GET /v1/tickets/PA-7: 400 Bad Request, not an answer of Baton's API"},
		{answer{status: 403, body: "<html>blocked</html>", header: map[string]string{"Content-Type": "text/html", "Server": "cloudflare"}},
			"GET /v1/tickets/PA-7: 403 Forbidden, Cloudflare's refusal, not Baton's answer"},
	} {
		c2, _, _ := newClient(t, Options{MaxAttempts: 1}, c.a)
		if err := get(t, c2).Err(); err == nil || err.Error() != c.want {
			t.Errorf("Err() = %v; want %q", err, c.want)
		}
	}
}

// The typed helpers decode success and return refusals as errors with the
// answer.
func TestTypedHelpers(t *testing.T) {
	out := api.SessionStartOut{Session: api.SessionView{ID: "s_01JA6Z3E4M7Q8R2S5T6V7W7K2F", Actor: "impl-1"}, SessionToken: "bt_s_x", EventSeq: 9}
	b, _ := json.Marshal(out)
	c, f, _ := newClient(t, Options{Token: "bt_m_y"}, answer{status: 201, body: string(b), header: map[string]string{"Content-Type": "application/json"}})
	got, res, err := c.StartSession(context.Background(), api.SessionStartBody{ActingRoles: map[string]string{"PA": "implementer"}})
	if err != nil || res.Status != 201 || got.Session.ID != out.Session.ID || got.SessionToken != "bt_s_x" {
		t.Fatalf("StartSession: %+v %v", got, err)
	}
	if f.got[0].URL.Path != "/v1/sessions" || f.got[0].Header.Get("Authorization") != "Bearer bt_m_y" {
		t.Errorf("sent %s with %q", f.got[0].URL.Path, f.got[0].Header.Get("Authorization"))
	}

	revoked := problem.New(problem.CodeTokenRevoked, "The connection token was revoked.", "")
	c, f, _ = newClient(t, Options{}, problemAnswer(revoked))
	_, res, err = c.Enroll(context.Background(), "bt_e_cr_X_Y", api.ConnectionEnrollBody{InstallID: "01JA6Z3E4M7Q8R2S5T6V7W8X9Y", HostLabel: "box-b"})
	if !IsCode(err, problem.CodeTokenRevoked) || res == nil || res.Status != 401 {
		t.Fatalf("Enroll refused: %v, %+v", err, res)
	}
	if f.got[0].URL.Path != "/v1/enroll" || f.got[0].Header.Get("Authorization") != "Bearer bt_e_cr_X_Y" {
		t.Errorf("sent %s with %q", f.got[0].URL.Path, f.got[0].Header.Get("Authorization"))
	}
}

// TestFillPath: each path parameter is filled with its value, which holds
// only letters, digits, '.', '_' and '-'; a missing value, ".", "..", and
// any value with another character, which would need an escape, are
// refused, naming the parameter and quoting nothing of the value.
func TestFillPath(t *testing.T) {
	got, err := FillPath("/v1/workspaces/{ws}/members/{handle}", map[string]string{"ws": "PA", "handle": "impl-1.b_2"})
	if err != nil || got != "/v1/workspaces/PA/members/impl-1.b_2" {
		t.Fatalf("FillPath = %q, %v", got, err)
	}
	if _, err := FillPath("/v1/tickets/{key}", nil); err == nil || !strings.Contains(err.Error(), "key") {
		t.Fatalf("a missing value: %v", err)
	}
	for _, v := range []string{".", "..", "a/b", "a b", "a%2Fb", "PA-7?x", "PA-7#x", "Ünï", "a\\b", "x:y", "a;b"} {
		_, err := FillPath("/v1/tickets/{key}", map[string]string{"key": v})
		var pe *PathValueError
		if !errors.As(err, &pe) || pe.Name != "key" {
			t.Errorf("FillPath with key %q: %v; want a PathValueError naming key", v, err)
			continue
		}
		if want := "path parameter key may hold only letters, digits, '.', '_' and '-', and may not be . or ..; nothing was sent"; err.Error() != want {
			t.Errorf("FillPath with key %q: %q; want %q", v, err, want)
		}
	}
}

// TestParseServer: a server written two ways is one origin (R205): the
// scheme and host compare in lower case, and a default port (443 for
// https, 80 for http) is dropped. http and https stay apart, and so does
// a port that is not the scheme's default.
func TestParseServer(t *testing.T) {
	for in, want := range map[string]string{
		"http://127.0.0.1:8080":           "http://127.0.0.1:8080",
		"https://baton.example.org/":      "https://baton.example.org",
		" https://baton.example.org:8443": "https://baton.example.org:8443",
		"HTTPS://baton.example.org":       "https://baton.example.org",
		"https://Baton.Example.org":       "https://baton.example.org",
		"https://baton.example.org:443":   "https://baton.example.org",
		"http://baton.example.org:80/":    "http://baton.example.org",
		"http://baton.example.org":        "http://baton.example.org",
		"http://baton.example.org:443":    "http://baton.example.org:443",
		"https://baton.example.org:80":    "https://baton.example.org:80",
		"http://[::1]:80":                 "http://[::1]",
		"https://[FE80::1]:8443":          "https://[fe80::1]:8443",
	} {
		if got, err := ParseServer(in); err != nil || got != want {
			t.Errorf("ParseServer(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "baton.example.org", "ftp://x", "https://x/path", "https://x?q=1", "https://u:p@x", "https://x#f"} {
		if _, err := ParseServer(bad); err == nil {
			t.Errorf("ParseServer(%q) accepted", bad)
		}
	}
}

// --ca-file trusts a private certificate authority.
func TestCAFile(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	pemFile := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(pemFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := New(Options{Server: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Do(context.Background(), Request{Method: http.MethodGet, Path: "/v1/workspaces"}); err == nil {
		t.Fatal("an untrusted certificate was accepted")
	}
	c, err = New(Options{Server: srv.URL, CAFile: pemFile})
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.Do(context.Background(), Request{Method: http.MethodGet, Path: "/v1/workspaces"})
	if err != nil || res.Status != 200 {
		t.Fatalf("with --ca-file: %v %+v", err, res)
	}
	empty := filepath.Join(t.TempDir(), "empty.pem")
	_ = os.WriteFile(empty, []byte("not a certificate"), 0o600)
	if _, err := New(Options{Server: srv.URL, CAFile: empty}); err == nil {
		t.Fatal("a CA file with no certificate was accepted")
	}
}

// A retry whose wait would outlast the caller's deadline is not made: the
// time-out ends the call at once rather than when the deadline ends, with
// an error wrapping context.DeadlineExceeded and the last answer, so the
// caller can tell it from a refusal whose retries were spent (finding
// cli-timeout-exit-unreachable). Guard client_deadline_error.
func TestRetryStopsAtTheDeadline(t *testing.T) {
	c, f, waits := newClient(t, Options{}, problemAnswer(busy(10_000)), okAnswer(`{}`))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	res, err := c.Do(ctx, Request{Method: http.MethodGet, Path: "/v1/tickets/PA-7"})
	if !errors.Is(err, context.DeadlineExceeded) || res == nil || res.Status != 503 || f.requests() != 1 || len(*waits) != 0 {
		t.Fatalf("answer %v, err %v, %d requests, waits %v; want the 503 at once with a time-out", res, err, f.requests(), *waits)
	}
	if !strings.Contains(err.Error(), "503 busy") || !strings.Contains(err.Error(), "would pass the deadline") {
		t.Fatalf("err %q does not name the last answer and why it was not retried", err)
	}
}

// When the caller's context ends while the client waits to retry, Do
// returns the context's error, wrapped, with the last answer: the refusal
// is not one whose retries were spent, and the caller must be able to tell
// a time-out from it. Guard client_ctx_error.
func TestRetryWaitCutShort(t *testing.T) {
	for _, tc := range []struct {
		name string
		want error
		// ctx returns the call's context and the wait that ends it.
		ctx func() (context.Context, context.CancelFunc, func(context.Context, time.Duration) error)
	}{
		{"cancelled", context.Canceled, func() (context.Context, context.CancelFunc, func(context.Context, time.Duration) error) {
			ctx, cancel := context.WithCancel(context.Background())
			return ctx, cancel, func(ctx context.Context, _ time.Duration) error {
				cancel()
				return ctx.Err()
			}
		}},
		// The wait fits before the deadline when it starts, so Do makes it;
		// the deadline arrives during it.
		{"deadline", context.DeadlineExceeded, func() (context.Context, context.CancelFunc, func(context.Context, time.Duration) error) {
			ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
			return ctx, cancel, func(ctx context.Context, _ time.Duration) error {
				<-ctx.Done()
				return ctx.Err()
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, f, _ := newClient(t, Options{}, problemAnswer(busy(7)), okAnswer(`{}`))
			ctx, cancel, sleep := tc.ctx()
			defer cancel()
			c.sleep = sleep
			res, err := c.Do(ctx, Request{Method: http.MethodGet, Path: "/v1/tickets/PA-7"})
			if !errors.Is(err, tc.want) {
				t.Fatalf("err %v; want one wrapping %v", err, tc.want)
			}
			if res == nil || res.Status != 503 || res.Attempts != 1 || f.requests() != 1 {
				t.Fatalf("answer %+v after %d requests; want the 503 of the one attempt", res, f.requests())
			}
			if !strings.Contains(err.Error(), "503 busy") {
				t.Fatalf("err %q does not name the last answer", err)
			}
		})
	}
}

// Call sends an empty object to an operation that takes a body and was
// given none, sends no body to one that takes none, and refuses a body for
// it.
func TestCallBodies(t *testing.T) {
	c, f, _ := newClient(t, Options{}, okAnswer(`{}`))
	if _, err := c.Call(context.Background(), "session.end", map[string]string{"id": "s_01JA6Z3E4M7Q8R2S5T6V7W7K2F"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Call(context.Background(), "auth.logout", nil, nil); err != nil {
		t.Fatal(err)
	}
	if f.bodies[0] != "{}" || f.got[0].Header.Get("Content-Type") != "application/json" {
		t.Fatalf("session.end with no body sent %q (%s)", f.bodies[0], f.got[0].Header.Get("Content-Type"))
	}
	if f.bodies[1] != "" || f.got[1].Header.Get("Content-Type") != "" {
		t.Fatalf("auth.logout sent %q (%s)", f.bodies[1], f.got[1].Header.Get("Content-Type"))
	}
	if _, err := c.Call(context.Background(), "auth.logout", nil, map[string]any{"x": 1}); err == nil || f.requests() != 2 {
		t.Fatalf("a body for an operation that takes none: %v, %d requests", err, f.requests())
	}
	if _, err := c.Call(context.Background(), "no.such", nil, nil); err == nil {
		t.Fatal("an unknown operation was sent")
	}
}

// TestPlainHTTPRefused: the CLI refuses a plain-HTTP server on a host that
// is not this one, whose tokens would cross the network unencrypted,
// unless --allow-plain-http is given; https and loopback pass (guard
// client_plain_http; security review).
func TestPlainHTTPRefused(t *testing.T) {
	for _, c := range []struct {
		server string
		allow  bool
		ok     bool
	}{
		{"http://baton.example.org", false, false},
		{"http://192.0.2.10:8080", false, false},
		{"http://baton.example.org", true, true},
		{"https://baton.example.org", false, true},
		{"http://127.0.0.1:8080", false, true},
		{"http://[::1]:8080", false, true},
		{"http://localhost:8080", false, true},
	} {
		err := CheckPlainHTTP(c.server, c.allow)
		if (err == nil) != c.ok {
			t.Errorf("%s (allow %v): %v; want ok %v", c.server, c.allow, err, c.ok)
		}
	}
}
