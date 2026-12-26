package apitest

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"baton/internal/api"
	"baton/internal/problem"
)

// Client calls operations as one credential: a human's web session (cookie,
// CSRF token and the server's own Origin), or a token sent as
// "Authorization: Bearer". An agent's client sends its connection's client
// address as X-Forwarded-For, which the server believes because the
// harness's loopback peer is a trusted proxy.
type Client struct {
	w *World
	// Handle and Kind name the actor.
	Handle, Kind string
	// SessionID, ConnectionID, InstallID, HostLabel and CredentialID identify
	// the credential, where it has them.
	SessionID, ConnectionID, InstallID, HostLabel, CredentialID string
	// Addr is the client address sent as X-Forwarded-For; empty sends none.
	Addr string
	// Password is a human's password, in a world built by NewReal.
	Password string

	web        bool
	secret     string
	csrf       *atomic.Pointer[string] // the CSRF token sent, nil until read; a web client's, which several goroutines may share
	readLimit  int                     // sent as Baton-Read-Limit when above 0 (AskingFor)
	program    *string                 // sent as Baton-Client, without Baton-Places (Program)
	connection *Client
}

// CSRF returns the CSRF token a web client sends, fetching it from
// auth.session first if it has none yet.
func (c *Client) CSRF() string {
	c.w.T.Helper()
	if c.csrf == nil {
		return ""
	}
	if c.csrf.Load() == nil {
		c.fetchCSRF()
	}
	if token := c.csrf.Load(); token != nil {
		return *token
	}
	return ""
}

// csrfToken holds token for a web client, or none yet when it is empty.
func csrfToken(token string) *atomic.Pointer[string] {
	held := &atomic.Pointer[string]{}
	if token != "" {
		held.Store(&token)
	}
	return held
}

// WithCSRF returns a copy of a web client that sends token as its CSRF
// token, or none when token is empty.
func (c *Client) WithCSRF(token string) *Client {
	cp := *c
	cp.csrf = &atomic.Pointer[string]{}
	cp.csrf.Store(&token) // sent as it is, an empty one too
	return &cp
}

// AskingFor returns a copy whose GETs ask for a read of up to seconds, as
// the web's quiet retry of a busy read does (Baton-Read-Limit).
func (c *Client) AskingFor(seconds int) *Client {
	cp := *c
	cp.readLimit = seconds
	return &cp
}

// Program returns a copy of a token's client that names itself as given in
// Baton-Client, or not at all when name is empty, and does not say that it
// takes marked places.
func (c *Client) Program(name string) *Client {
	cp := *c
	cp.program = &name
	return &cp
}

// Tab returns a copy of a web client with the same cookie and no CSRF
// token yet: a reload, or a second tab, which fetches the token again from
// auth.session.
func (c *Client) Tab() *Client {
	cp := *c
	cp.csrf = csrfToken("")
	return &cp
}

// Connection returns the client of the agent's connection token, which starts
// sessions and reads.
func (c *Client) Connection() *Client {
	if c.connection == nil {
		c.w.T.Fatalf("apitest: %s's client has no connection token", c.Handle)
	}
	return c.connection
}

// Secret returns the client's cookie value or token.
func (c *Client) Secret() string { return c.secret }

// From returns a copy of the client that sends addr as its client address.
func (c *Client) From(addr string) *Client {
	cp := *c
	cp.Addr = addr
	return &cp
}

// WithToken returns a client that sends token as the bearer credential: a
// link, a code or a token another operation returned.
func (c *Client) WithToken(token string) *Client {
	return &Client{w: c.w, Handle: c.Handle, Kind: c.Kind, secret: token, Addr: c.Addr}
}

// Anonymous returns a client that sends no credential.
func (w *World) Anonymous() *Client { return &Client{w: w} }

// Token returns a client that sends token as the bearer credential.
func (w *World) Token(token string) *Client { return &Client{w: w, secret: token} }

// Response is one call's answer.
type Response struct {
	Op     string
	Status int
	Header http.Header
	Body   []byte
}

// Call sends the operation named op, looked up in the registry: params fill
// the path's {name} placeholders, and the rest become the query; body is
// sent as JSON (a []byte or string as it is; nil sends no body). A
// connection's path, /v1/agents/{handle}/connections/{id}, takes its
// agent's handle from params, or, when params name only the id, the
// handle of the agent the connection is for, read from the store (an
// unknown id gets "-"), so a test that is not about the path names the
// connection alone.
func (c *Client) Call(op string, params P, body any) *Response {
	c.w.T.Helper()
	return c.CallQuery(op, params, nil, body)
}

// CallQuery is Call with extra query values, for repeated parameters.
func (c *Client) CallQuery(op string, params P, query url.Values, body any) *Response {
	t := c.w.T
	t.Helper()
	spec, ok := c.w.registry.Spec(op)
	if !ok {
		t.Fatalf("apitest: no operation %q is declared", op)
	}
	path := spec.Path
	if strings.Contains(path, "/connections/{id}") && params["id"] != "" && params["handle"] == "" {
		params = c.w.connectionPath(params)
	}
	q := url.Values{}
	for k, v := range query {
		q[k] = append(q[k], v...)
	}
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		ph := "{" + k + "}"
		if strings.Contains(path, ph) {
			path = strings.ReplaceAll(path, ph, url.PathEscape(params[k]))
		} else {
			q.Add(k, params[k])
		}
	}
	if i := strings.Index(path, "{"); i >= 0 {
		t.Fatalf("apitest: %s: no value for %s", op, path[i:])
	}
	if len(q) > 0 {
		path += "?" + q.Encode()
	}
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case []byte:
		rd = bytes.NewReader(b)
	case string:
		rd = strings.NewReader(b)
	default:
		enc, err := json.Marshal(b)
		if err != nil {
			t.Fatalf("apitest: %s: body: %v", op, err)
		}
		rd = bytes.NewReader(enc)
	}
	if c.web && spec.HasBody() {
		c.CSRF()
	}
	res := c.do(spec.Method, path, rd)
	res.Op = op
	return res
}

// connectionPath is params with the handle of the agent the connection
// params["id"] is for, or "-" when there is no such connection.
func (w *World) connectionPath(params P) P {
	out := P{"handle": "-"}
	for k, v := range params {
		out[k] = v
	}
	var h string
	err := w.store.R.QueryRowContext(context.Background(), `SELECT a.handle FROM connection c JOIN actor a ON a.id = c.agent_id
		WHERE c.id = ?`, params["id"]).Scan(&h)
	if err == nil {
		out["handle"] = h
	}
	return out
}

// fetchCSRF reads the session's CSRF token from auth.session, which
// computes it from the cookie.
func (c *Client) fetchCSRF() {
	c.w.T.Helper()
	res := c.do(http.MethodGet, "/v1/auth/session", nil)
	if res.Status != http.StatusOK {
		return
	}
	var s struct {
		CSRFToken string `json:"csrf_token"`
	}
	if json.Unmarshal(res.Body, &s) == nil && s.CSRFToken != "" {
		c.csrf.Store(&s.CSRFToken)
	}
}

func (c *Client) do(method, path string, body io.Reader) *Response {
	t := c.w.T
	t.Helper()
	req, err := http.NewRequest(method, c.w.URL+path, body)
	if err != nil {
		t.Fatalf("apitest: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	switch {
	case c.web:
		req.AddCookie(&http.Cookie{Name: c.w.cookieName(), Value: c.secret})
		req.Header.Set("Origin", c.w.origin())
		req.Header.Set("Baton-Client", "web")
		if token := c.csrf.Load(); token != nil && *token != "" {
			req.Header.Set("X-CSRF-Token", *token)
		}
	case c.secret != "":
		req.Header.Set("Authorization", "Bearer "+c.secret)
		if c.program == nil {
			req.Header.Set("Baton-Client", "cli/apitest")
			req.Header.Set(api.PlacesHeader, api.PlacesMarked)
		} else if *c.program != "" {
			req.Header.Set("Baton-Client", *c.program)
		}
	default:
		// No credential: the sign-in page, which a browser sends from the
		// server's own origin (auth.login needs only the origin check).
		req.Header.Set("Origin", c.w.origin())
		req.Header.Set("Baton-Client", "web")
	}
	if c.Addr != "" {
		req.Header.Set("X-Forwarded-For", c.Addr)
	}
	if c.readLimit > 0 && method == http.MethodGet {
		req.Header.Set("Baton-Read-Limit", strconv.Itoa(c.readLimit))
	}
	res, err := c.w.server.Client().Do(req)
	if err != nil {
		t.Fatalf("apitest: %s %s: %v", method, path, err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("apitest: %s %s: %v", method, path, err)
	}
	return &Response{Status: res.StatusCode, Header: res.Header, Body: b}
}

// JSON decodes the body into v.
func (r *Response) JSON(t testing.TB, v any) {
	t.Helper()
	if err := json.Unmarshal(r.Body, v); err != nil {
		t.Fatalf("%s: %d: decoding %s: %v", r.Op, r.Status, r.Body, err)
	}
}

// WantStatus fails the test unless the response has status.
func (r *Response) WantStatus(t testing.TB, status int) *Response {
	t.Helper()
	if r.Status != status {
		t.Fatalf("%s: %d %s; want %d", r.Op, r.Status, r.Body, status)
	}
	return r
}

// WantSuccess fails the test unless the response has a 2xx status.
func (r *Response) WantSuccess(t testing.TB) *Response {
	t.Helper()
	if r.Status/100 != 2 {
		t.Fatalf("%s: %d %s; want a success", r.Op, r.Status, r.Body)
	}
	return r
}

// WantProblem fails the test unless the response is a problem document with
// status and code that follows appendix B's rules: it carries a fix, every
// 403 carries who_can, and retryable is true only for busy, rate_limited
// and outcome_unknown. It returns the problem.
func (r *Response) WantProblem(t testing.TB, status int, code string) *problem.Problem {
	t.Helper()
	if ct := r.Header.Get("Content-Type"); ct != "application/problem+json" {
		t.Fatalf("%s: %d with Content-Type %q, want a problem document: %s", r.Op, r.Status, ct, r.Body)
	}
	var p problem.Problem
	if err := json.Unmarshal(r.Body, &p); err != nil {
		t.Fatalf("%s: %d: decoding %s: %v", r.Op, r.Status, r.Body, err)
	}
	if r.Status != status || p.Code != code {
		t.Fatalf("%s: %d %s %s; want %d %s", r.Op, r.Status, p.Code, r.Body, status, code)
	}
	if p.Status != r.Status {
		t.Errorf("%s: the document says status %d, the response %d", r.Op, p.Status, r.Status)
	}
	if p.Fix == "" {
		t.Errorf("%s: %s carries no fix", r.Op, code)
	}
	if status == http.StatusForbidden && p.WhoCan == nil {
		t.Errorf("%s: a 403 without who_can: %s", r.Op, r.Body)
	}
	switch code {
	case problem.CodeBusy, problem.CodeRateLimited, problem.CodeOutcomeUnknown:
	default:
		if p.Retryable {
			t.Errorf("%s: %s is marked retryable", r.Op, code)
		}
	}
	return &p
}

// origin is the server's public origin, which a browser's requests name.
func (w *World) origin() string {
	u, err := url.Parse(w.cfg.PublicURL)
	if err != nil || u.Host == "" {
		return w.URL
	}
	return u.Scheme + "://" + u.Host
}

// cookieName is the web session cookie's name for the server's public URL:
// baton_session on a loopback origin over plain HTTP, and
// __Host-baton_session otherwise.
func (w *World) cookieName() string {
	u, err := url.Parse(w.cfg.PublicURL)
	if err == nil && u.Scheme == "http" {
		if h := u.Hostname(); h == "localhost" || h == "127.0.0.1" || h == "::1" {
			return "baton_session"
		}
	}
	return "__Host-baton_session"
}
