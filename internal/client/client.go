// Package client is Baton's Go HTTP client, which the CLI and the soak use to
// call the API (plan section 1).
//
// A Client talks to one server as one credential: a token sent as
// "Authorization: Bearer" (a link, an enrolment code, a connection, personal
// or session token), or, through Options.Header, a web session's cookie,
// CSRF token and Origin. It sends "Baton-Client: <name>", and a Cloudflare
// Access service token's two headers when it holds one for its server's
// origin, over https only. It reads every refusal as a problem document
// (appendix B), and an answer that is neither a success in JSON nor a
// problem document as one from something in front of Baton (Response.Edge). It
// retries what the server marks retryable, honouring retry_after_ms, and
// never a 409, and a proxy's error page on a read or a keyed write
// (appendix A11).
package client

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"baton/internal/api"
	"baton/internal/guard"
	"baton/internal/problem"
)

var (
	guardRetry         = guard.Declare("client_retry", "the client never retries, not even a refusal the server marks retryable")
	guardRetryAfter    = guard.Declare("client_retry_after", "the client ignores retry_after_ms and Retry-After and retries at once")
	guardNoRetry409    = guard.Declare("client_no_retry_409", "the client retries a 409 that claims to be retryable")
	guardOnlyMarked    = guard.Declare("client_only_marked", "the client retries a 429 or 503 problem document the server did not mark retryable")
	guardNoRedirects   = guard.Declare("client_no_redirects", "the client follows redirects, resending the credential to wherever they point")
	guardPlainHTTP     = guard.Declare("client_plain_http", "the CLI accepts a plain-HTTP server on a host that is not this one, sending its tokens unencrypted")
	guardCtxError      = guard.Declare("client_ctx_error", "the client returns the last refusal with no error when the caller's context ends while it waits to retry")
	guardDeadlineError = guard.Declare("client_deadline_error", "a wait to retry that would outlast the caller's deadline is skipped and the refusal returned with no error, so a time-out looks like a retryable refusal whose retries were spent")
	guardAccessALPN    = guard.Declare("client_access_alpn", "a client that speaks HTTP/1.1 only for its Access token offers in the TLS handshake whatever protocols its transport's TLS configuration holds, h2 among them, so a server that picks h2 answers in frames the client reads as a malformed HTTP/1.1 response")
)

// MaxBody is the largest response body the client reads: a page of 500
// full events is far below it.
const MaxBody = 32 << 20

// Options configure New.
type Options struct {
	// Server is the server's public URL, an origin such as
	// https://baton.example.org or http://127.0.0.1:8080.
	Server string
	// CAFile names a PEM file of certificate authorities to trust besides
	// the system's: a server behind a private certificate authority
	// (`baton enroll --ca-file`).
	CAFile string
	// Name is sent as Baton-Client, such as "cli/0.1.0".
	Name string
	// Token is sent as "Authorization: Bearer"; empty sends none.
	Token string
	// Header holds further headers sent on every request: a web client's
	// Cookie, X-CSRF-Token and Origin, or a test's X-Forwarded-For.
	Header http.Header
	// MaxAttempts bounds the tries of a request the server refuses as
	// retryable (default 4; 1 never retries).
	MaxAttempts int
	// MaxRetryWait bounds the time spent waiting between tries of one
	// request (default 30 s). A wait that would pass it is not made.
	MaxRetryWait time.Duration
	// HTTP is the HTTP client; nil builds one for Server and CAFile.
	HTTP *http.Client
	// Access is a Cloudflare Access service token. The client keeps it only
	// when its Server is the same origin as Server, and then sends its two
	// headers on every https request, follows no redirect whatever HTTP
	// client it is given, and, building its own transport, speaks HTTP/1.1
	// only and offers only http/1.1 in the TLS handshake: Go's HTTP/2
	// transport prints every request header under GODEBUG=http2debug=2.
	// New refuses one whose Server is not an https origin.
	Access *Access
	// EdgeDelay is the first wait before retrying a proxy's error page
	// (default 1 s); it doubles per attempt, and a 429 page waits ten
	// times it, unless the page gives Retry-After.
	EdgeDelay time.Duration
	// Answered, when set, is told of each success but a file's bytes, as Do
	// returns it.
	Answered func(*Response)
}

// Client calls one server as one credential. It is safe for concurrent use.
type Client struct {
	base        string
	name        string
	token       string
	header      http.Header
	http        *http.Client
	maxAttempts int
	maxWait     time.Duration
	edgeDelay   time.Duration
	// access is the Cloudflare Access token, kept only for its own origin.
	// A pointer, so formatting a Client prints an address, not the token.
	access   *Access
	answered func(*Response)
	// sleep waits between tries; tests replace it.
	sleep func(ctx context.Context, d time.Duration) error
}

// New returns a client for o.Server.
func New(o Options) (*Client, error) {
	base, err := ParseServer(o.Server)
	if err != nil {
		return nil, err
	}
	var access *Access
	if o.Access != nil {
		a := *o.Access
		as, err := ParseServer(a.Server)
		if err != nil || !strings.HasPrefix(as, "https://") {
			return nil, fmt.Errorf("the Cloudflare Access token's server %s is not an https origin", a.Server)
		}
		if SameOrigin(as, base) || guardAccessOrigin.Off() {
			access = &a
		}
	}
	hc := o.HTTP
	if hc == nil {
		tr, err := newTransport(o.CAFile)
		if err != nil {
			return nil, err
		}
		if access != nil && !guardAccessOrigin.Off() {
			http1Only(tr)
		}
		hc = newHTTPClient(tr)
	}
	if access != nil && !guardAccessOrigin.Off() {
		hc = noRedirects(hc)
	}
	c := &Client{
		base: base, name: o.Name, token: o.Token, header: o.Header.Clone(), http: hc,
		maxAttempts: o.MaxAttempts, maxWait: o.MaxRetryWait, edgeDelay: o.EdgeDelay, access: access, answered: o.Answered, sleep: sleepCtx,
	}
	if c.maxAttempts <= 0 {
		c.maxAttempts = 4
	}
	if c.maxWait <= 0 {
		c.maxWait = 30 * time.Second
	}
	if c.edgeDelay <= 0 {
		c.edgeDelay = time.Second
	}
	return c, nil
}

// String names the client's server, and nothing it holds: no token.
func (c Client) String() string { return "baton client for " + c.base }

// GoString is %#v's form, naming the server only.
func (c Client) GoString() string { return fmt.Sprintf("client.Client{Server: %q}", c.base) }

// Format makes every verb print String, or GoString for %#v, so no verb
// prints the bearer token or an Access token the client holds, whether it
// formats a Client or a pointer to one.
func (c Client) Format(f fmt.State, verb rune) {
	if verb == 'v' && f.Flag('#') {
		_, _ = io.WriteString(f, c.GoString())
		return
	}
	_, _ = io.WriteString(f, c.String())
}

// ParseServer checks that s is an http or https origin, with no path,
// query or fragment, and returns it in one form for each origin: without
// a trailing slash, the scheme and host in lower case, and without the
// scheme's default port (443 for https, 80 for http), so a server written
// two ways compares equal (R205).
func ParseServer(s string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return "", fmt.Errorf("server %q must be an origin such as https://baton.example.org or http://127.0.0.1:8080", s)
	}
	host := strings.ToLower(u.Host)
	if p := u.Port(); p != "" && p == map[string]string{"http": "80", "https": "443"}[u.Scheme] {
		host = strings.TrimSuffix(host, ":"+p)
	}
	return u.Scheme + "://" + host, nil
}

// CheckPlainHTTP refuses a server given as plain http:// on a host that is
// not this one, unless allow (the CLI's --allow-plain-http) is set: the
// connection, session and personal tokens the CLI sends would cross the
// network unencrypted. https, and http to a loopback address or to
// localhost, pass.
func CheckPlainHTTP(server string, allow bool) error {
	u, err := url.Parse(server)
	if err != nil {
		return err
	}
	if u.Scheme != "http" || allow || guardPlainHTTP.Off() {
		return nil
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return nil
	}
	if ip, err := netip.ParseAddr(host); err == nil && ip.IsLoopback() {
		return nil
	}
	return fmt.Errorf("server %s is plain HTTP on a host that is not this one, so its tokens would cross the network unencrypted: use https, or pass --allow-plain-http on a network you trust", server)
}

// NewHTTPClient returns the HTTP client a Client uses: the default
// transport, trusting the authorities in caFile as well as the system's,
// never following a redirect (an API answer never redirects, and following
// one would resend the credential), and with no overall time-out, since a
// long-poll may wait up to 600 s; callers bound each request with its
// context.
func NewHTTPClient(caFile string) (*http.Client, error) {
	tr, err := newTransport(caFile)
	if err != nil {
		return nil, err
	}
	return newHTTPClient(tr), nil
}

// newTransport is the default transport, trusting the authorities in
// caFile as well as the system's.
func newTransport(caFile string) (*http.Transport, error) {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if caFile != "" {
		pem, err := os.ReadFile(caFile)
		if err != nil {
			return nil, fmt.Errorf("--ca-file: %w", err)
		}
		pool, err := x509.SystemCertPool()
		if err != nil || pool == nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("--ca-file %s holds no PEM certificate", caFile)
		}
		tr.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	}
	return tr, nil
}

// http1Only makes tr speak HTTP/1.1 alone and offer only http/1.1 in the
// TLS handshake. Protocols alone does not change the offer: a clone of
// http.DefaultTransport offers h2 and http/1.1, and a server that picks h2,
// as Cloudflare's edge does, answers in HTTP/2 frames, which the HTTP/1.1
// reader takes for a malformed response. The offer is set on a copy of tr's
// TLS configuration, keeping the authorities --ca-file adds.
func http1Only(tr *http.Transport) {
	var p http.Protocols
	p.SetHTTP1(true)
	tr.Protocols = &p
	if guardAccessALPN.Off() {
		return
	}
	cfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if tr.TLSClientConfig != nil {
		cfg = tr.TLSClientConfig.Clone()
	}
	cfg.NextProtos = []string{"http/1.1"}
	tr.TLSClientConfig = cfg
}

func newHTTPClient(tr *http.Transport) *http.Client {
	hc := &http.Client{Transport: tr}
	if !guardNoRedirects.Off() {
		hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	}
	return hc
}

// Server returns the server's origin.
func (c *Client) Server() string { return c.base }

// WithToken returns a copy of the client that sends token as its bearer
// credential.
func (c *Client) WithToken(token string) *Client {
	cp := *c
	cp.token = token
	return &cp
}

// Request is one call.
type Request struct {
	Method string
	// Path is the path with its parameters filled, such as
	// /v1/tickets/PA-7.
	Path  string
	Query url.Values
	// Body is the JSON body; nil sends none.
	Body []byte
	// Header holds headers for this request alone.
	Header http.Header
	// File says the answer is a file's bytes (registry.RawFile): a 2xx
	// in any type is Baton's when it carries Baton's ETag, which the
	// file's bytes match (isBatonFile), and anything else is from
	// something in front of Baton, as a 2xx that is not JSON is for any
	// other request.
	File bool
}

// Response is the server's answer to a call: the last one, when the call
// was retried.
type Response struct {
	// Method, Path and Server name the request answered: its method, its
	// path without the query, and the server's origin.
	Method, Path, Server string

	Status int
	Header http.Header
	Body   []byte
	// Problem is the refusal, when the body is a problem document.
	Problem *problem.Problem
	// Edge is set on an answer that is neither a success in JSON nor a
	// problem document: one from something in front of Baton. Baton
	// answers every success with application/json, so a 2xx in any other
	// type, such as the page of a proxy that inspects https, is one too.
	Edge *Edge
	// EdgeRetryable says whether a proxy's error page on this request may
	// be retried: the request is a read or a keyed write, and the page is
	// not a 524 on a long-poll. Do sets it on every answer.
	EdgeRetryable bool
	// Attempts is how many times the request was sent.
	Attempts int
	// NotRetried says why a retryable refusal was not tried again before
	// the attempts ran out: the wait it asked for would pass the client's
	// retry budget (MaxRetryWait).
	NotRetried string
}

// OK reports a success of Baton's: a 2xx status, with no Edge.
func (r *Response) OK() bool { return success(r.Status) && r.Edge == nil }

func success(status int) bool { return status >= 200 && status < 300 }

// Err returns nil for a success of Baton's, the problem for a refusal, and
// an *EdgeError for an answer from something in front of Baton, a 2xx one
// included.
func (r *Response) Err() error {
	switch {
	case r.OK():
		return nil
	case r.Problem != nil:
		return r.Problem
	}
	e := &EdgeError{Status: r.Status, Method: r.Method, Path: r.Path}
	if r.Edge != nil {
		e.Edge = *r.Edge
	}
	return e
}

// Do sends req, retrying it while the server refuses it as retryable (and
// never a 409), up to the attempt and wait limits and the context's
// deadline; the last refusal is the answer. A refusal is an answer, whose
// Problem says why, not an error. A refusal whose next wait would pass the
// retry budget (MaxRetryWait) is the answer at once, its retries spent,
// with NotRetried saying so. Do returns an error when no answer arrived
// (the network, or ctx), and when ctx's deadline or cancellation ends the
// retries: a wait to retry that would outlast the deadline is not made,
// and one under way when ctx ends is cut short. That error wraps
// context.DeadlineExceeded or ctx's, and comes with the last answer, which
// is then not a retryable refusal whose retries were spent (finding
// cli-timeout-exit-unreachable). A request that failed in transport is not
// retried, because a write may have taken effect.
func (c *Client) Do(ctx context.Context, req Request) (*Response, error) {
	var waited time.Duration
	for attempt := 1; ; attempt++ {
		res, err := c.once(ctx, req)
		if err != nil {
			return nil, err
		}
		res.Attempts = attempt
		res.EdgeRetryable = edgeRetryable(req, res.Status)
		if attempt >= c.maxAttempts || !c.retryable(res) {
			if c.answered != nil && res.OK() && !req.File {
				c.answered(res)
			}
			return res, nil
		}
		d := retryDelay(res, attempt, c.edgeDelay)
		// waited never passes maxWait, so this cannot wrap as waited+d
		// could, with d as large as maxDelay.
		if d > c.maxWait-waited {
			res.NotRetried = fmt.Sprintf("not retried: waiting %s more would pass the client's %s retry budget", d, c.maxWait)
			return res, nil
		}
		// A wait that would outlast the caller's deadline is not made: the
		// time-out ends the call at once, with the last answer.
		if dl, ok := ctx.Deadline(); ok && time.Until(dl) < d {
			if guardDeadlineError.Off() {
				return res, nil
			}
			return res, fmt.Errorf("not retried after attempt %d answered %s: waiting %s to retry would pass the deadline: %w",
				attempt, res.summary(), d, context.DeadlineExceeded)
		}
		if err := c.sleep(ctx, d); err != nil {
			if guardCtxError.Off() {
				return res, nil
			}
			return res, fmt.Errorf("stopped waiting to retry after attempt %d answered %s: %w", attempt, res.summary(), err)
		}
		waited += d
	}
}

// summary names an answer by its status and, for a refusal, its code:
// "503 busy".
func (r *Response) summary() string {
	if r.Problem != nil {
		return fmt.Sprintf("%d %s", r.Status, r.Problem.Code)
	}
	return fmt.Sprintf("%d %s", r.Status, http.StatusText(r.Status))
}

// retryable reports whether the answer may be sent again: a problem the
// server marks retryable (busy, rate_limited, and outcome_unknown under an
// idempotency key), and never a 409; and a proxy's error page on a read or
// a keyed write, never on a write without a key and never a 524 on a
// long-poll (appendix A11).
func (c *Client) retryable(res *Response) bool {
	if guardRetry.Off() {
		return false
	}
	if res.Edge != nil {
		return res.Edge.Kind == EdgeErrorPage && res.EdgeRetryable && !guardEdgeRetry.Off()
	}
	if res.Status == http.StatusConflict && !guardNoRetry409.Off() {
		return false
	}
	if guardOnlyMarked.Off() && (res.Status == http.StatusTooManyRequests || res.Status == http.StatusServiceUnavailable) {
		return true
	}
	return res.Problem != nil && res.Problem.Retryable
}

// retryDelay is how long to wait before trying again: for a proxy's error
// page, edgeDelay's wait from edgeFirst; otherwise the problem's
// retry_after_ms, else the Retry-After header, in seconds or as a date,
// else 250 ms doubling per attempt, at most 5 s. A wait too large for a
// time.Duration is maxDelay.
func retryDelay(res *Response, attempt int, edgeFirst time.Duration) time.Duration {
	if guardRetryAfter.Off() {
		return 0
	}
	if res.Edge != nil {
		return edgeDelay(res, attempt, edgeFirst)
	}
	if res.Problem != nil && res.Problem.RetryAfterMs > 0 {
		ms := res.Problem.RetryAfterMs
		if ms > int64(maxDelay/time.Millisecond) {
			return maxDelay
		}
		return time.Duration(ms) * time.Millisecond
	}
	if d, ok := retryAfter(res.Header); ok {
		return d
	}
	d := 250 * time.Millisecond << min(attempt-1, 5)
	return min(d, 5*time.Second)
}

// maxDelay is the longest wait, in whole seconds, that a time.Duration
// holds.
const maxDelay = time.Duration(math.MaxInt64) / time.Second * time.Second

// retryAfter reads a Retry-After header's delay, in seconds or as an HTTP
// date (RFC 9110); ok is false when it holds neither. A delay too large for
// a time.Duration, or for any integer, is read as maxDelay: it then passes
// every retry budget, where converting it would wrap into a negative wait,
// retried at once. A date already past is no wait.
func retryAfter(h http.Header) (d time.Duration, ok bool) {
	v := strings.TrimSpace(h.Get("Retry-After"))
	n, err := strconv.ParseUint(v, 10, 64)
	switch {
	case err == nil && n <= uint64(maxDelay/time.Second):
		return time.Duration(n) * time.Second, true
	case err == nil || errors.Is(err, strconv.ErrRange):
		return maxDelay, true
	}
	if t, err := http.ParseTime(v); err == nil {
		return min(max(time.Until(t), 0), maxDelay), true
	}
	return 0, false
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func (c *Client) once(ctx context.Context, req Request) (*Response, error) {
	if !strings.HasPrefix(req.Path, "/") {
		return nil, fmt.Errorf("path %q does not start with /", req.Path)
	}
	u := c.base + req.Path
	if len(req.Query) > 0 {
		u += "?" + req.Query.Encode()
	}
	var body io.Reader
	if req.Body != nil {
		body = bytes.NewReader(req.Body)
	}
	hr, err := http.NewRequestWithContext(ctx, req.Method, u, body)
	if err != nil {
		return nil, err
	}
	hr.Header.Set("Accept", "application/json, application/problem+json")
	if req.Body != nil {
		hr.Header.Set("Content-Type", "application/json")
	}
	if c.name != "" {
		hr.Header.Set("Baton-Client", c.name)
		hr.Header.Set(api.PlacesHeader, api.PlacesMarked)
	}
	if c.token != "" {
		hr.Header.Set("Authorization", "Bearer "+c.token)
	}
	// The Access headers come from the client's own token alone, never
	// from a caller's headers, in any case.
	for k, vs := range c.header {
		if !isAccessHeader(k) {
			hr.Header[k] = append([]string(nil), vs...)
		}
	}
	for k, vs := range req.Header {
		if !isAccessHeader(k) {
			hr.Header[k] = append([]string(nil), vs...)
		}
	}
	if c.access != nil && (hr.URL.Scheme == "https" || guardAccessOrigin.Off()) {
		hr.Header.Set(HeaderAccessClientID, c.access.ClientID)
		hr.Header.Set(HeaderAccessClientSecret, c.access.ClientSecret)
	}
	resp, err := c.http.Do(hr)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, MaxBody+1))
	if err != nil {
		return nil, fmt.Errorf("%s %s: reading the answer: %w", req.Method, req.Path, err)
	}
	if len(b) > MaxBody {
		return nil, fmt.Errorf("%s %s: the answer is over %d bytes", req.Method, req.Path, MaxBody)
	}
	res := &Response{Method: req.Method, Path: req.Path, Server: c.base, Status: resp.StatusCode, Header: resp.Header, Body: b}
	ct := mediaType(resp.Header.Get("Content-Type"))
	switch {
	case success(res.Status):
		if req.File {
			if !isBatonFile(resp.Header, b) {
				res.Edge = classify(resp)
			}
		} else if ct != "application/json" && !guardEdge2xx.Off() {
			res.Edge = classify(resp)
		}
	case ct == "application/problem+json":
		var p problem.Problem
		if json.Unmarshal(b, &p) == nil && p.Code != "" {
			res.Problem = &p
		}
	}
	if !success(res.Status) && res.Problem == nil {
		res.Edge = classify(resp)
	}
	return res, nil
}

// mediaType is a Content-Type's media type, without its parameters; "" when
// there is none to read.
func mediaType(contentType string) string {
	mt, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return ""
	}
	return mt
}

// Decode decodes a 2xx answer's body into a T, or returns the answer's
// error.
func Decode[T any](res *Response) (*T, error) {
	if err := res.Err(); err != nil {
		return nil, err
	}
	var v T
	if err := json.Unmarshal(res.Body, &v); err != nil {
		return nil, fmt.Errorf("decoding the answer: %w", err)
	}
	return &v, nil
}

// pathValue is what a path parameter holds: every one of the API's, a
// workspace or ticket key, an id or a handle, is letters, digits, '.', '_'
// and '-'.
var pathValue = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// FillPath replaces each {name} in tmpl with params[name], and returns an
// error naming any placeholder left without a value, or given one that is
// not a path parameter's: anything but letters, digits, '.', '_' and '-',
// or "." or "..", which a server's router would read as a step in the path
// rather than a value. Nothing is escaped, since no value needs it.
func FillPath(tmpl string, params map[string]string) (string, error) {
	var b strings.Builder
	rest := tmpl
	for {
		i := strings.IndexByte(rest, '{')
		if i < 0 {
			b.WriteString(rest)
			return b.String(), nil
		}
		j := strings.IndexByte(rest[i:], '}')
		if j < 0 {
			return "", fmt.Errorf("path %q has an unclosed {", tmpl)
		}
		name := rest[i+1 : i+j]
		v, ok := params[name]
		if !ok || v == "" {
			return "", fmt.Errorf("no value for %s in %s", name, tmpl)
		}
		if !pathValue.MatchString(v) || v == "." || v == ".." {
			return "", &PathValueError{Name: name}
		}
		b.WriteString(rest[:i])
		b.WriteString(v)
		rest = rest[i+j+1:]
	}
}

// PathValueError refuses a path parameter's value that is not one: it
// names the parameter, and quotes nothing of the value.
type PathValueError struct{ Name string }

func (e *PathValueError) Error() string {
	return fmt.Sprintf("path parameter %s may hold only letters, digits, '.', '_' and '-', and may not be . or ..; nothing was sent", e.Name)
}

// IsCode reports whether err is a problem with code.
func IsCode(err error, code string) bool {
	var p *problem.Problem
	return errors.As(err, &p) && p.Code == code
}
