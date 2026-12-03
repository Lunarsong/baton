package client

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// Obviously fake values: never a real token.
const (
	fakeID     = "fake-id-for-tests.access"
	fakeSecret = "fake-secret-for-tests-not-a-token-0000"
)

// recorder records the Access headers of each request it receives, its
// HTTP version and the protocol its TLS handshake negotiated, and answers
// with handle, or 200 {}.
type recorder struct {
	*httptest.Server
	mu     sync.Mutex
	ids    [][]string
	secs   [][]string
	protos []int
	alpn   []string
	handle func(w http.ResponseWriter, r *http.Request)
}

func (rc *recorder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	rc.mu.Lock()
	rc.ids = append(rc.ids, r.Header.Values(HeaderAccessClientID))
	rc.secs = append(rc.secs, r.Header.Values(HeaderAccessClientSecret))
	rc.protos = append(rc.protos, r.ProtoMajor)
	negotiated := ""
	if r.TLS != nil {
		negotiated = r.TLS.NegotiatedProtocol
	}
	rc.alpn = append(rc.alpn, negotiated)
	h := rc.handle
	rc.mu.Unlock()
	if h != nil {
		h(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{}`))
}

// got returns how many requests arrived, and whether any carried either
// header.
func (rc *recorder) got() (n int, any bool) {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	for i := range rc.ids {
		any = any || len(rc.ids[i]) > 0 || len(rc.secs[i]) > 0
	}
	return len(rc.ids), any
}

// newRecorder starts a recorder over https or http. One with http2 offers
// h2 before http/1.1 in the TLS handshake, as Cloudflare's edge does, so it
// speaks HTTP/2 to any client that offers h2.
func newRecorder(t *testing.T, https, http2 bool) *recorder {
	t.Helper()
	rc := &recorder{}
	rc.Server = httptest.NewUnstartedServer(rc)
	switch {
	case https:
		if http2 {
			rc.EnableHTTP2 = true
			rc.TLS = &tls.Config{NextProtos: []string{"h2", "http/1.1"}}
		}
		rc.StartTLS()
	default:
		rc.Start()
	}
	t.Cleanup(rc.Close)
	return rc
}

// caFile writes srv's certificate as a PEM file to trust. httptest's TLS
// servers share one certificate, so it trusts every one of them.
func caFile(t *testing.T, srv *httptest.Server) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(p, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func doGet(t *testing.T, c *Client, h http.Header) *Response {
	t.Helper()
	res, err := c.Do(context.Background(), Request{Method: http.MethodGet, Path: "/v1/workspaces", Header: h})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// TestAccessHeadersOnlyToTheirOrigin: a Cloudflare Access token's two
// headers go to its own https origin on every request, and nowhere else:
// not to another server, not over http, not from a caller's headers, and
// never after a redirect, whatever HTTP client the caller passes. Each
// "neither" case checks that its server received the request (plan section
// 2.3). Guard client_access_origin.
func TestAccessHeadersOnlyToTheirOrigin(t *testing.T) {
	a := newRecorder(t, true, false)
	b := newRecorder(t, true, false)
	plain := newRecorder(t, false, false)
	ca := caFile(t, a.Server)
	tokenA := &Access{Server: a.URL, ClientID: fakeID, ClientSecret: fakeSecret}

	t.Run("its own origin, on every request", func(t *testing.T) {
		c, err := New(Options{Server: a.URL, CAFile: ca, Access: tokenA})
		if err != nil {
			t.Fatal(err)
		}
		doGet(t, c, nil)
		doGet(t, c, nil)
		a.mu.Lock()
		defer a.mu.Unlock()
		if len(a.ids) != 2 {
			t.Fatalf("A received %d requests; want 2", len(a.ids))
		}
		for i := range a.ids {
			if fmt.Sprint(a.ids[i]) != "["+fakeID+"]" || fmt.Sprint(a.secs[i]) != "["+fakeSecret+"]" {
				t.Fatalf("request %d carried the Client ID %d times and the secret %d times; want each once", i, len(a.ids[i]), len(a.secs[i]))
			}
		}
	})

	t.Run("another server", func(t *testing.T) {
		c, err := New(Options{Server: b.URL, CAFile: ca, Access: tokenA})
		if err != nil {
			t.Fatal(err)
		}
		doGet(t, c, nil)
		if n, any := b.got(); n != 1 || any {
			t.Fatalf("B received %d requests, with Access headers %v; want 1, with neither", n, any)
		}
	})

	t.Run("another host on the token's port", func(t *testing.T) {
		// Every https server listens on 443, so the host alone tells the
		// API hostname from any other. The token names localhost; the
		// client dials 127.0.0.1, which httptest's certificate covers, on
		// the same port.
		rc := newRecorder(t, true, false)
		port := rc.Listener.Addr().String()
		port = port[strings.LastIndex(port, ":")+1:]
		tok := &Access{Server: "https://localhost:" + port, ClientID: fakeID, ClientSecret: fakeSecret}
		c, err := New(Options{Server: "https://127.0.0.1:" + port, CAFile: ca, Access: tok})
		if err != nil {
			t.Fatal(err)
		}
		doGet(t, c, nil)
		if n, any := rc.got(); n != 1 || any {
			t.Fatalf("127.0.0.1 received %d requests, with Access headers %v; want 1, with neither", n, any)
		}
	})

	t.Run("plain http on the token's host and port", func(t *testing.T) {
		port := plain.Listener.Addr().String()
		port = port[strings.LastIndex(port, ":")+1:]
		tok := &Access{Server: "https://127.0.0.1:" + port, ClientID: fakeID, ClientSecret: fakeSecret}
		c, err := New(Options{Server: "http://127.0.0.1:" + port, Access: tok})
		if err != nil {
			t.Fatal(err)
		}
		// New drops the token, and once sends it over https only: two
		// locks, so this one alone is checked here.
		if c.access != nil {
			t.Fatal("a client for an http server holds the token for https on its host and port")
		}
		doGet(t, c, nil)
		if n, any := plain.got(); n != 1 || any {
			t.Fatalf("the plain recorder received %d requests, with Access headers %v; want 1, with neither", n, any)
		}
	})

	t.Run("a token for an http server is refused", func(t *testing.T) {
		_, err := New(Options{Server: plain.URL, Access: &Access{Server: plain.URL, ClientID: fakeID, ClientSecret: fakeSecret}})
		if err == nil || !strings.Contains(err.Error(), "is not an https origin") {
			t.Fatalf("New: %v; want the token refused", err)
		}
	})

	t.Run("forged headers without a token", func(t *testing.T) {
		rc := newRecorder(t, true, false)
		forged := http.Header{HeaderAccessClientID: {"forged-id"}, "cf-access-client-secret": {"forged-secret"}}
		c, err := New(Options{Server: rc.URL, CAFile: ca, Header: forged})
		if err != nil {
			t.Fatal(err)
		}
		doGet(t, c, http.Header{"cf-access-client-id": {"forged-id-2"}, HeaderAccessClientSecret: {"forged-secret-2"}})
		if n, any := rc.got(); n != 1 || any {
			t.Fatalf("received %d requests, with Access headers %v; want 1, with neither", n, any)
		}
	})

	t.Run("forged headers beside the token", func(t *testing.T) {
		rc := newRecorder(t, true, false)
		tok := &Access{Server: rc.URL, ClientID: fakeID, ClientSecret: fakeSecret}
		forged := http.Header{"cf-access-client-id": {"forged-id"}, HeaderAccessClientSecret: {"forged-secret"}}
		c, err := New(Options{Server: rc.URL, CAFile: ca, Header: forged, Access: tok})
		if err != nil {
			t.Fatal(err)
		}
		doGet(t, c, http.Header{HeaderAccessClientID: {"forged-id-2"}, "cf-access-client-secret": {"forged-secret-2"}})
		rc.mu.Lock()
		defer rc.mu.Unlock()
		if len(rc.ids) != 1 || fmt.Sprint(rc.ids[0]) != "["+fakeID+"]" || fmt.Sprint(rc.secs[0]) != "["+fakeSecret+"]" {
			t.Fatalf("received %d requests, Client IDs %v; want 1, with exactly the token's two values", len(rc.ids), rc.ids)
		}
	})

	t.Run("a caller's client that follows redirects", func(t *testing.T) {
		src := newRecorder(t, true, false)
		mid := newRecorder(t, true, false)
		end := newRecorder(t, false, false)
		src.handle = func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, mid.URL+r.URL.Path, http.StatusFound)
		}
		mid.handle = func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, end.URL+r.URL.Path, http.StatusFound)
		}
		pool := x509.NewCertPool()
		pool.AddCert(src.Certificate())
		follows := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}}
		tok := &Access{Server: src.URL, ClientID: fakeID, ClientSecret: fakeSecret}
		c, err := New(Options{Server: src.URL, HTTP: follows, Access: tok})
		if err != nil {
			t.Fatal(err)
		}
		res := doGet(t, c, nil)
		if n, _ := src.got(); n != 1 {
			t.Fatalf("the token's server received %d requests; want 1", n)
		}
		if n, _ := mid.got(); n != 0 {
			t.Fatalf("the redirect was followed to a second https server (%d requests), with the token's headers", n)
		}
		if n, _ := end.got(); n != 0 {
			t.Fatalf("the redirect was followed to a plain http server (%d requests)", n)
		}
		if res.Status != http.StatusFound || res.Edge == nil || res.Edge.Kind != EdgeRedirect {
			t.Fatalf("answer %d, edge %+v; want the 302 itself, read as a redirect", res.Status, res.Edge)
		}
		if follows.CheckRedirect != nil {
			t.Fatal("New changed the caller's own HTTP client")
		}
	})
}

// TestSameOrigin: two URLs are the same origin only with the same scheme,
// the same host ignoring case, and the same port, a missing one being 443
// for https and 80 for http. Every https server listens on 443, so the host
// is what tells the API hostname from any other; a trailing dot makes
// another host, as it does for a browser's origin.
func TestSameOrigin(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"https://baton-api.example.org", "https://baton-api.example.org", true},
		{"https://Baton-API.Example.ORG", "https://baton-api.example.org", true},
		{"HTTPS://baton-api.example.org", "https://baton-api.example.org", true},
		{"https://baton-api.example.org", "https://baton-api.example.org:443", true},
		{"http://127.0.0.1", "http://127.0.0.1:80", true},
		{"https://[::1]", "https://[::1]:443", true},
		{"https://baton-api.example.org", "https://baton.example.org", false},
		{"https://baton-api.example.org:443", "https://elsewhere.example.org:443", false},
		{"https://localhost:8443", "https://127.0.0.1:8443", false},
		{"https://baton-api.example.org", "https://baton-api.example.org:8443", false},
		{"https://baton-api.example.org", "https://baton-api.example.org:80", false},
		{"https://baton-api.example.org", "http://baton-api.example.org", false},
		{"https://baton-api.example.org:8080", "http://baton-api.example.org:8080", false},
		{"https://baton-api.example.org.", "https://baton-api.example.org", false},
		{"https://localhost.:8443", "https://localhost:8443", false},
		{"", "", false},
		{"https://", "https://", false},
		{"baton-api.example.org", "baton-api.example.org", false},
		{"https://baton-api.example.org:%zz", "https://baton-api.example.org:%zz", false},
	} {
		if got := SameOrigin(c.a, c.b); got != c.want {
			t.Errorf("SameOrigin(%q, %q) = %v; want %v", c.a, c.b, got, c.want)
		}
		if got := SameOrigin(c.b, c.a); got != c.want {
			t.Errorf("SameOrigin(%q, %q) = %v; want %v", c.b, c.a, got, c.want)
		}
	}
}

// TestAccessClientSpeaksHTTP1: a client holding an Access token, building
// its own transport, offers only http/1.1 in the TLS handshake and speaks
// HTTP/1.1, to a server that prefers h2 as Cloudflare's edge does, whether
// it trusts the system's authorities or a --ca-file's. Go's HTTP/2
// transport prints every request header under GODEBUG=http2debug=2; and a
// client that offered h2 as well would be answered in HTTP/2 frames, which
// its HTTP/1.1 reader takes for a malformed response. A client without a
// token speaks HTTP/2 there. Guard client_access_alpn.
func TestAccessClientSpeaksHTTP1(t *testing.T) {
	rc := newRecorder(t, true, true)
	ca := caFile(t, rc.Server)
	pool := x509.NewCertPool()
	pool.AddCert(rc.Certificate())
	tok := &Access{Server: rc.URL, ClientID: fakeID, ClientSecret: fakeSecret}
	for _, c := range []struct {
		name   string
		caFile string
		access *Access
		proto  int
		alpn   string
	}{
		{"the system's authorities, without a token", "", nil, 2, "h2"},
		{"the system's authorities, with a token", "", tok, 1, "http/1.1"},
		{"--ca-file, without a token", ca, nil, 2, "h2"},
		{"--ca-file, with a token", ca, tok, 1, "http/1.1"},
	} {
		t.Run(c.name, func(t *testing.T) {
			cl, err := New(Options{Server: rc.URL, CAFile: c.caFile, Access: c.access})
			if err != nil {
				t.Fatal(err)
			}
			if c.caFile == "" {
				// httptest's certificate is in no system pool: trust it on
				// the transport New built, leaving the rest of its TLS
				// configuration, the protocols it offers among it, as New
				// made it.
				tr := cl.http.Transport.(*http.Transport)
				if tr.TLSClientConfig == nil {
					tr.TLSClientConfig = &tls.Config{}
				}
				tr.TLSClientConfig.RootCAs = pool
			}
			rc.mu.Lock()
			n := len(rc.protos)
			rc.mu.Unlock()
			doGet(t, cl, nil)
			rc.mu.Lock()
			defer rc.mu.Unlock()
			if len(rc.protos) != n+1 {
				t.Fatalf("the server received %d requests; want 1", len(rc.protos)-n)
			}
			if rc.protos[n] != c.proto || rc.alpn[n] != c.alpn {
				t.Fatalf("HTTP/%d, negotiated %q in the TLS handshake; want HTTP/%d, negotiated %q", rc.protos[n], rc.alpn[n], c.proto, c.alpn)
			}
		})
	}
}

// TestAccessNeverFormatted: an Access token, and a Client holding one and
// a bearer token, print neither secret under any verb, nor in JSON; nor
// does a token whose Client ID, not ending in .access, may be its secret.
func TestAccessNeverFormatted(t *testing.T) {
	tok := Access{Server: "https://baton-api.example.org", ClientID: fakeID, ClientSecret: fakeSecret}
	c, err := New(Options{Server: tok.Server, Token: "bt_s_fake-bearer-for-tests", Access: &tok})
	if err != nil {
		t.Fatal(err)
	}
	// A Client ID that does not end in .access may be the secret, given
	// first by mistake: it is shown only by its length.
	swapped := Access{Server: tok.Server, ClientID: fakeSecret, ClientSecret: "fake-id-without-its-suffix"}
	var shown []string
	for _, v := range []any{tok, &tok, c, *c, Options{Access: &tok}, []any{tok, c}, map[string]any{"a": tok}, swapped, &swapped} {
		for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%d"} {
			shown = append(shown, fmt.Sprintf(verb, v))
		}
	}
	for _, a := range []Access{tok, swapped} {
		b, err := json.Marshal(a)
		if err != nil {
			t.Fatal(err)
		}
		shown = append(shown, string(b))
	}
	for _, s := range shown {
		if strings.Contains(s, fakeSecret) || strings.Contains(s, "fake-bearer") {
			t.Fatalf("a secret is shown: %s", s)
		}
	}
	if got := fmt.Sprint(tok); got != "Cloudflare Access service token for https://baton-api.example.org (Client ID "+fakeID+")" {
		t.Fatalf("String: %q", got)
	}
	if got := fmt.Sprintf("%v", c); got != "baton client for https://baton-api.example.org" {
		t.Fatalf("a client: %q", got)
	}
	if got := fmt.Sprint(swapped); got != "Cloudflare Access service token for https://baton-api.example.org (Client ID <hidden: 38 characters, not ending in .access>)" {
		t.Fatalf("String of a Client ID without .access: %q", got)
	}
}
