// Package edgetest stands in for Cloudflare's edge, Cloudflare Access and
// the tunnel in front of a Baton server, for the hosting step's tests and
// its confirmation (tools/fakeaccess). It is a non-test package, as
// internal/testenv is, so that tests and a command can share it; no
// product package imports it.
//
// A Proxy serves https on loopback with its own certificate. It admits
// only one fake service token: a request without both of its headers right
// gets Access's sign-in, and a request whose path the API hostname's block
// list covers (api.BlockedOnAPIHost) gets Access's 403 page, as the
// people-only application's Block policy answers everyone. It forwards the
// rest to Baton's loopback origin as the tunnel's API route does: the Host
// header becomes Baton's loopback host, CF-Connecting-IP is set to the
// client's address, and that address is appended to X-Forwarded-For,
// optionally followed by one more hop. The Access headers are passed on
// unchanged, so a scan of Baton's log shows Baton does not log them. Its
// pages look like Cloudflare's: text/html, Server: cloudflare and a Cf-Ray
// id. It injects error pages before or after forwarding, and cuts an
// answer slower than Cut with a 524, as Cloudflare's time limit does,
// shortened. Its log names each request's method and path and whether
// both headers were right, never their values.
package edgetest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"baton/internal/api"
)

// The headers a service token is sent in.
const (
	HeaderClientID     = "Cf-Access-Client-Id"
	HeaderClientSecret = "Cf-Access-Client-Secret"
)

// When says when an injected page answers: before the request is
// forwarded, or after it, with Baton's answer thrown away, as when the
// tunnel fails on the way back and the write's outcome is unknown.
type When string

const (
	Before When = "before"
	After  When = "after"
)

// Options configure a Proxy.
type Options struct {
	// Upstream is Baton's loopback origin, such as http://127.0.0.1:8080.
	Upstream string
	// Listen is the address to serve on; empty is 127.0.0.1:0.
	Listen string
	// ClientID and ClientSecret are the one service token admitted.
	ClientID, ClientSecret string
	// ClientAddr is the client's address: CF-Connecting-IP, and appended
	// to X-Forwarded-For.
	ClientAddr string
	// ExtraHop, when set, follows ClientAddr in X-Forwarded-For, as a
	// connector that built the header differently would add.
	ExtraHop string
	// SignIn401 answers a request without the token with a 401 page, as
	// Access does when its application is set to; otherwise with a 302 to
	// the team's sign-in page.
	SignIn401 bool
	// Team names the Access team in the sign-in redirect; "team" when
	// empty.
	Team string
	// Cut turns an answer slower than it into a 524; 0 never cuts.
	Cut time.Duration
}

// Entry is one request the proxy received.
type Entry struct {
	Method, Path string
	// TokenRight says both Access headers were present, once each, with
	// the admitted values.
	TokenRight bool
	// Answer is what the proxy did: "forwarded", "sign-in", "blocked",
	// "page <status> before", "page <status> after" or "cut".
	Answer string
	// Status is the status the proxy answered with.
	Status int
}

// Proxy is a running fake of Cloudflare in front of one Baton server.
type Proxy struct {
	// URL is the proxy's https origin.
	URL string

	o        Options
	srv      *httptest.Server
	upstream *url.URL
	rp       *httputil.ReverseProxy

	mu     sync.Mutex
	log    []Entry
	faults []fault
	cut    time.Duration
}

type fault struct {
	status int
	when   When
}

type ctxKey struct{}

// pending is what one request carries through the reverse proxy.
type pending struct {
	fault  *fault
	status int
	answer string
}

// Start serves a Proxy for o.
func Start(o Options) (*Proxy, error) {
	up, err := url.Parse(o.Upstream)
	if err != nil || up.Scheme == "" || up.Host == "" {
		return nil, fmt.Errorf("edgetest: upstream %q is not an origin", o.Upstream)
	}
	if o.Team == "" {
		o.Team = "team"
	}
	listen := o.Listen
	if listen == "" {
		listen = "127.0.0.1:0"
	}
	ln, err := net.Listen("tcp", listen)
	if err != nil {
		return nil, err
	}
	p := &Proxy{o: o, upstream: up, cut: o.Cut}
	p.rp = &httputil.ReverseProxy{
		Rewrite:        p.rewrite,
		ModifyResponse: p.modifyResponse,
		ErrorHandler:   p.errorHandler,
	}
	p.srv = httptest.NewUnstartedServer(http.HandlerFunc(p.serve))
	p.srv.Listener.Close()
	p.srv.Listener = ln
	p.srv.StartTLS()
	p.URL = p.srv.URL
	return p, nil
}

// Close stops the proxy.
func (p *Proxy) Close() { p.srv.Close() }

// CAPEM is the proxy's certificate, as PEM, for --ca-file.
func (p *Proxy) CAPEM() []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: p.srv.Certificate().Raw})
}

// WriteCA writes CAPEM to path, owner-only.
func (p *Proxy) WriteCA(path string) error { return os.WriteFile(path, p.CAPEM(), 0o600) }

// Fail makes the next count requests the proxy admits get a page with
// status, before or after forwarding.
func (p *Proxy) Fail(status, count int, when When) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for range count {
		p.faults = append(p.faults, fault{status: status, when: when})
	}
}

// SetCut sets how long an answer may take before the proxy answers 524
// instead; 0 never cuts.
func (p *Proxy) SetCut(d time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.cut = d
}

// SetToken sets the one service token the proxy admits.
func (p *Proxy) SetToken(id, secret string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.o.ClientID, p.o.ClientSecret = id, secret
}

// Log returns every request received so far.
func (p *Proxy) Log() []Entry {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]Entry(nil), p.log...)
}

func (p *Proxy) record(r *http.Request, right bool, answer string, status int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.log = append(p.log, Entry{Method: r.Method, Path: r.URL.EscapedPath(), TokenRight: right, Answer: answer, Status: status})
}

// tokenRight reports whether r carries both headers, once each, with the
// admitted values.
func (p *Proxy) tokenRight(r *http.Request) bool {
	p.mu.Lock()
	id, secret := p.o.ClientID, p.o.ClientSecret
	p.mu.Unlock()
	ids, secrets := r.Header.Values(HeaderClientID), r.Header.Values(HeaderClientSecret)
	return id != "" && secret != "" && len(ids) == 1 && len(secrets) == 1 && ids[0] == id && secrets[0] == secret
}

func (p *Proxy) serve(w http.ResponseWriter, r *http.Request) {
	right := p.tokenRight(r)
	// Access matches its applications against the path as sent: the
	// people-only paths' Block policy answers everyone first.
	if api.BlockedOnAPIHost(r.URL.EscapedPath()) {
		page(w, http.StatusForbidden, "Access denied", nil)
		p.record(r, right, "blocked", http.StatusForbidden)
		return
	}
	if !right {
		if p.o.SignIn401 {
			page(w, http.StatusUnauthorized, "Unauthorized", nil)
			p.record(r, false, "sign-in", http.StatusUnauthorized)
			return
		}
		loc := fmt.Sprintf("https://%s.cloudflareaccess.com/cdn-cgi/access/login/%s?kid=fake&redirect_url=%s",
			p.o.Team, r.Host, url.QueryEscape(r.URL.RequestURI()))
		page(w, http.StatusFound, "Sign in", map[string]string{"Location": loc})
		p.record(r, false, "sign-in", http.StatusFound)
		return
	}
	p.mu.Lock()
	var f *fault
	if len(p.faults) > 0 {
		f = &p.faults[0]
		p.faults = p.faults[1:]
	}
	cut := p.cut
	p.mu.Unlock()
	if f != nil && f.when == Before {
		page(w, f.status, "Error", nil)
		p.record(r, true, fmt.Sprintf("page %d before", f.status), f.status)
		return
	}
	pd := &pending{fault: f, status: http.StatusBadGateway, answer: "forwarded"}
	ctx := context.WithValue(r.Context(), ctxKey{}, pd)
	if cut > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, cut)
		defer cancel()
	}
	rec := &statusWriter{ResponseWriter: w}
	p.rp.ServeHTTP(rec, r.WithContext(ctx))
	p.record(r, true, pd.answer, rec.status)
}

func (p *Proxy) rewrite(pr *httputil.ProxyRequest) {
	pr.SetURL(p.upstream)
	pr.Out.Host = p.upstream.Host
	pr.Out.Header.Set("Cf-Connecting-Ip", p.o.ClientAddr)
	hops := pr.In.Header.Values("X-Forwarded-For")
	hops = append(hops, p.o.ClientAddr)
	if p.o.ExtraHop != "" {
		hops = append(hops, p.o.ExtraHop)
	}
	pr.Out.Header.Set("X-Forwarded-For", strings.Join(hops, ", "))
	pr.Out.Header.Set("Cf-Ray", rayID())
}

// errAfter is a page injected after Baton answered.
type errAfter struct{ status int }

func (e errAfter) Error() string { return fmt.Sprintf("an injected %d after forwarding", e.status) }

func (p *Proxy) modifyResponse(resp *http.Response) error {
	pd, _ := resp.Request.Context().Value(ctxKey{}).(*pending)
	if pd != nil && pd.fault != nil && pd.fault.when == After {
		_ = resp.Body.Close()
		return errAfter{status: pd.fault.status}
	}
	return nil
}

func (p *Proxy) errorHandler(w http.ResponseWriter, r *http.Request, err error) {
	pd, _ := r.Context().Value(ctxKey{}).(*pending)
	var ea errAfter
	switch {
	case errors.As(err, &ea):
		page(w, ea.status, "Error", nil)
		if pd != nil {
			pd.answer = fmt.Sprintf("page %d after", ea.status)
		}
	case errors.Is(err, context.DeadlineExceeded):
		page(w, 524, "A timeout occurred", nil)
		if pd != nil {
			pd.answer = "cut"
		}
	default:
		page(w, http.StatusBadGateway, "Bad gateway", nil)
		if pd != nil {
			pd.answer = "page 502, no answer from Baton"
		}
	}
}

// statusWriter records the status written.
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (s *statusWriter) WriteHeader(code int) {
	if s.status == 0 {
		s.status = code
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusWriter) Write(b []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	return s.ResponseWriter.Write(b)
}

func (s *statusWriter) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// page writes one of Cloudflare's pages: HTML, Server: cloudflare and a
// Cf-Ray id.
func page(w http.ResponseWriter, status int, title string, header map[string]string) {
	for k, v := range header {
		w.Header().Set(k, v)
	}
	w.Header().Set("Content-Type", "text/html; charset=UTF-8")
	w.Header().Set("Server", "cloudflare")
	w.Header().Set("Cf-Ray", rayID())
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	fmt.Fprintf(w, "<!DOCTYPE html>\n<html><head><title>%d: %s</title></head><body><h1>%s</h1><p>A page from the fake edge.</p></body></html>\n",
		status, title, title)
}

// rayID is a Cf-Ray id: sixteen hex digits and a data centre's code.
func rayID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:]) + "-LHR"
}
