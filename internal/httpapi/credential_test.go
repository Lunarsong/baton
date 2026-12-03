package httpapi_test

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"baton/internal/config"
	"baton/internal/httpapi"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// Plan section 4, ruling R12: a cookie-authenticated request other than GET
// must come from public_url's origin or a --dev-origin: Origin equal to one
// of them, or, without Origin, Sec-Fetch-Site same-origin. auth.login, which
// has no session yet, needs the same check. Anything else is 403
// csrf_failed, with who_can, recorded in the security-event stream, and
// nothing is stored. Reads and bearer-token requests are not checked.
func TestCookieWriteNeedsSameOrigin(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine, withDevOrigin("http://localhost:5173"), withDevOrigin("http://dev.example:5173"))
		refused := []map[string]string{
			{"Origin": "http://evil.example"},
			{"Origin": "null"},
			{"Origin": strings.Replace(w.url, "127.0.0.1", "127.0.0.2", 1)}, // another loopback origin is still another origin
			{"Origin": "http://dev.example:5173"},                           // a dev origin that is not loopback is ignored
			{"Origin": "", "Sec-Fetch-Site": "cross-site"},
			{"Origin": "", "Sec-Fetch-Site": "same-site"},
			{"Origin": ""},
		}
		for i, h := range refused {
			r := w.create("PA", req{cookie: webLead, header: h}, "Checkout flow", "")
			p := r.want(t, 403, problem.CodeCSRFFailed).problem(t)
			if p.WhoCan == nil || p.WhoCan.Credential != "web_session" {
				t.Errorf("case %d: who_can %+v", i, p.WhoCan)
			}
			if n := w.count("SELECT COUNT(*) FROM ticket"); n != 0 {
				t.Fatalf("case %d: %d tickets stored", i, n)
			}
		}
		recorded := 0
		for _, e := range w.sec.Events() {
			if e.Code == problem.CodeCSRFFailed {
				recorded++
			}
		}
		if recorded != len(refused) {
			t.Errorf("%d csrf_failed security events, want %d", recorded, len(refused))
		}
		for _, h := range []map[string]string{
			{},                                  // Origin: the server's own
			{"Origin": "http://localhost:5173"}, // a loopback --dev-origin
			{"Origin": "", "Sec-Fetch-Site": "same-origin"},
		} {
			w.create("PA", req{cookie: webLead, header: h}, "Checkout flow", "").want(t, 201, "")
		}
		// A read is not checked; nor is a bearer token's write.
		w.do(req{method: http.MethodGet, path: "/v1/tickets/PA-1", cookie: webLead, header: map[string]string{"Origin": "http://evil.example"}}).want(t, 200, "")
		w.create("PA", req{bearer: sessImpl, header: map[string]string{"Origin": "http://evil.example"}}, "Receipts: show the gift card that paid", "PA:origin:1").want(t, 201, "")

		// auth.login has no session yet: the origin check alone guards it.
		login := map[string]any{"handle": "lead", "password": "correct horse battery staple"}
		w.do(req{method: http.MethodPost, path: "/v1/auth/login", body: login, header: map[string]string{"Origin": "http://evil.example"}}).
			want(t, 403, problem.CodeCSRFFailed)
		w.do(req{method: http.MethodPost, path: "/v1/auth/login", body: login}).want(t, 403, problem.CodeCSRFFailed)
		w.do(req{method: http.MethodPost, path: "/v1/auth/login", body: login, header: map[string]string{"Origin": w.url}}).want(t, 200, "")
	})
}

// A device's enrolment.request takes no credential and is sent by a
// command-line client, which names no origin: it is accepted with neither
// Origin nor Sec-Fetch-Site (ruling R82f; guard device_origin). One naming
// another origin, as a cross-site page's would from a visitor's browser,
// is still refused, as is a browser's cross-site Sec-Fetch-Site; and
// auth.login keeps the full check (TestCookieWriteNeedsSameOrigin).
func TestDeviceRequestNeedsNoOrigin(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		ask := map[string]any{"install_id": "01JA6Z3E4M7Q8R2S5T6V7W8X9Y", "host_label": "box-k", "client_version": "1.0.0",
			"agent": "coord-1", "new_agent": true, "workspaces": []map[string]string{{"workspace": "PA", "role": "coordinator"}},
			"scopes": []string{"read"}}
		send := func(h map[string]string) resp {
			return w.do(req{method: http.MethodPost, path: "/v1/enrolment-requests", body: ask, header: h})
		}
		// The harness sends the server's origin unless told otherwise; ""
		// leaves the header out.
		r := send(map[string]string{"Origin": ""})
		if r.status != http.StatusCreated {
			t.Fatalf("a device's enrolment.request with no Origin: %d %s, want 201", r.status, r.body)
		}
		send(map[string]string{"Origin": "http://evil.example"}).want(t, 403, problem.CodeCSRFFailed)
		send(map[string]string{"Origin": "null"}).want(t, 403, problem.CodeCSRFFailed)
		send(map[string]string{"Origin": "", "Sec-Fetch-Site": "cross-site"}).want(t, 403, problem.CodeCSRFFailed)
		send(map[string]string{"Origin": w.url}).want(t, 201, "")
		// auth.login, which also takes no credential, is not a device's.
		login := map[string]any{"handle": "lead", "password": "correct horse battery staple"}
		w.do(req{method: http.MethodPost, path: "/v1/auth/login", body: login, header: map[string]string{"Origin": ""}}).
			want(t, 403, problem.CodeCSRFFailed)
	})
}

// Baton ignores cookies on any request carrying Authorization (plan section
// 4): an agent's bearer token sent with a human's cookie is the agent, so a
// floor operation refuses it, and a request whose Authorization is not a
// bearer token carries no credential at all.
func TestAuthorizationHeaderIgnoresCookie(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		body := map[string]any{"key": "PC", "name": "Project C", "admin": "lead"}
		r := w.do(req{method: http.MethodPost, path: "/v1/workspaces", body: body, bearer: sessImpl, cookie: webLead})
		r.want(t, 403, problem.CodeHumanOnly)
		if got := w.id.last(); got.Cookie != "" || got.CSRF != "" || got.Bearer != sessImpl {
			t.Errorf("the identifier was given cookie %q, CSRF %q, bearer %q", got.Cookie, got.CSRF, got.Bearer)
		}
		w.do(req{method: http.MethodPost, path: "/v1/workspaces", body: body, cookie: webLead,
			header: map[string]string{"Authorization": "Basic bGVhZDpodW50ZXIy"}}).want(t, 401, problem.CodeUnauthenticated)
		// Without Authorization the cookie is the credential.
		w.do(req{method: http.MethodPost, path: "/v1/workspaces", body: body, cookie: webLead}).want(t, 201, "")
		// The bearer scheme's name is case-insensitive.
		w.do(req{method: http.MethodGet, path: "/v1/tickets/PA-1", header: map[string]string{"Authorization": "bearer " + sessImpl}}).
			want(t, 404, problem.CodeNotFound)
		if got := w.id.last(); got.Bearer != sessImpl {
			t.Errorf("bearer %q", got.Bearer)
		}
	})
}

// G3: a request whose Host names neither public_url's host and port nor a
// loopback name is refused before anything else runs, which also blocks DNS
// rebinding, for the API and the UI alike.
func TestUnknownHostRefused(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		host := func(h, path string) resp {
			r, err := http.NewRequest(http.MethodGet, w.url+path, nil)
			if err != nil {
				t.Fatal(err)
			}
			r.Host = h
			r.Header.Set("Authorization", "Bearer "+sessImpl)
			res, err := w.client.Do(r)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			b, _ := io.ReadAll(res.Body)
			return resp{status: res.StatusCode, header: res.Header, body: b}
		}
		port := w.url[strings.LastIndexByte(w.url, ':')+1:]
		before := w.id.count()
		for _, h := range []string{"evil.example", "evil.example:" + port, "rebind.example.com"} {
			for _, path := range []string{"/v1/tickets/PA-1", "/", "/w/PA/board"} {
				r := host(h, path)
				p := r.want(t, 400, problem.CodeValidationFailed).problem(t)
				if p.Field != "Host" {
					t.Errorf("%s %s: field %q", h, path, p.Field)
				}
			}
		}
		if n := w.id.count(); n != before {
			t.Errorf("the identifier ran %d times for refused hosts", n-before)
		}
		for _, h := range []string{"127.0.0.1:" + port, "localhost:" + port, "LOCALHOST:" + port, "[::1]:" + port} {
			host(h, "/v1/tickets/PA-1").want(t, 404, problem.CodeNotFound)
		}

		// Behind a proxy: public_url's host, with its port or the scheme's
		// default, and nothing else.
		w2 := newWorld(t, engine, withPublicURL(func(string) string { return "https://baton.example.org" }))
		w = w2
		for _, h := range []string{"baton.example.org", "Baton.Example.Org:443"} {
			host(h, "/v1/tickets/PA-1").want(t, 404, problem.CodeNotFound)
		}
		for _, h := range []string{"baton.example.org:8443", "other.example.org", "baton.example.org.evil.example"} {
			host(h, "/v1/tickets/PA-1").want(t, 400, problem.CodeValidationFailed)
		}
	})
}

// A3: the client address comes from the configured forwarding header only
// when the direct peer is a trusted proxy (default loopback), taking the
// right-most untrusted hop. From any other peer those headers are ignored,
// so a client cannot choose the address its session is bound to.
func TestForgedForwardedForIgnored(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		addr := func(w *world, h map[string]string) string {
			t.Helper()
			w.do(req{method: http.MethodGet, path: "/v1/workspaces", bearer: sessImpl, header: h}).want(t, 200, "")
			return w.id.last().Addr.String()
		}
		// The test's own peer, loopback, is not trusted here.
		w := newWorld(t, engine, withTrusted("10.9.9.0/24"))
		for _, h := range []map[string]string{
			{"X-Forwarded-For": "203.0.113.9"},
			{"X-Forwarded-For": "198.51.100.1, 203.0.113.9"},
			{"Forwarded": "for=203.0.113.9"},
		} {
			if got := addr(w, h); got != "127.0.0.1" {
				t.Errorf("from an untrusted peer with %v: address %s, want the peer's, 127.0.0.1", h, got)
			}
		}

		// The default: the loopback peer is a trusted proxy, and only its
		// X-Forwarded-For is read.
		w = newWorld(t, engine)
		for _, c := range []struct {
			h    map[string]string
			want string
		}{
			{map[string]string{}, "127.0.0.1"},
			{map[string]string{"X-Forwarded-For": "203.0.113.9"}, "203.0.113.9"},
			{map[string]string{"X-Forwarded-For": "198.51.100.1, 203.0.113.9"}, "203.0.113.9"}, // the client wrote the left one
			{map[string]string{"X-Forwarded-For": "203.0.113.9, 127.0.0.5"}, "203.0.113.9"},    // a trusted hop is skipped
			{map[string]string{"X-Forwarded-For": "not-an-address, 203.0.113.9"}, "203.0.113.9"},
			{map[string]string{"X-Forwarded-For": "203.0.113.9, not-an-address"}, "127.0.0.1"},
		} {
			if got := addr(w, c.h); got != c.want {
				t.Errorf("%v: address %s, want %s", c.h, got, c.want)
			}
		}

		// CF-Connecting-IP from a peer that is not a trusted proxy is
		// ignored as the others are.
		w = newWorld(t, engine, withTrusted("10.9.9.0/24"), withProxyHeader(config.HeaderCFConnectingIP))
		if got := addr(w, map[string]string{"CF-Connecting-IP": "198.51.100.7"}); got != "127.0.0.1" {
			t.Errorf("CF-Connecting-IP from an untrusted peer: address %s, want the peer's, 127.0.0.1", got)
		}
	})
}

// TestOnlyTheConfiguredForwardingHeader: a trusted proxy's forwarding
// header is the one configured (--trusted-proxy-header, X-Forwarded-For by
// default, Forwarded or CF-Connecting-IP); the others are ignored, since a
// proxy that appends to one passes a client-sent copy of another through
// untouched, which would let the client choose its address (guard
// proxy_header; security review finding security-forwarded-overrides-xff).
func TestOnlyTheConfiguredForwardingHeader(t *testing.T) {
	if httpapi.HeaderForwarded != config.HeaderForwarded {
		t.Fatalf("httpapi's %q, config.HeaderForwarded %q", httpapi.HeaderForwarded, config.HeaderForwarded)
	}
	if httpapi.HeaderCFConnectingIP != config.HeaderCFConnectingIP {
		t.Fatalf("httpapi's %q, config.HeaderCFConnectingIP %q", httpapi.HeaderCFConnectingIP, config.HeaderCFConnectingIP)
	}
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		addr := func(w *world, h map[string]string, lines ...[2]string) string {
			t.Helper()
			w.do(req{method: http.MethodGet, path: "/v1/workspaces", bearer: sessImpl, header: h, lines: lines}).want(t, 200, "")
			return w.id.last().Addr.String()
		}
		// CF-Connecting-IP, Cloudflare's: its one value, beside forged
		// copies of the other two; never X-Forwarded-For or Forwarded; and
		// nothing but the peer's own address when the value is missing,
		// not an address, a list, or on two lines.
		cf := newWorld(t, engine, withProxyHeader(config.HeaderCFConnectingIP))
		for _, c := range []struct {
			h     map[string]string
			lines [][2]string
			want  string
		}{
			{map[string]string{"CF-Connecting-IP": "198.51.100.7", "X-Forwarded-For": "203.0.113.9", "Forwarded": "for=203.0.113.10"}, nil, "198.51.100.7"},
			{map[string]string{"X-Forwarded-For": "203.0.113.9"}, nil, "127.0.0.1"},
			{map[string]string{"Forwarded": "for=203.0.113.10"}, nil, "127.0.0.1"},
			{map[string]string{"CF-Connecting-IP": "2001:db8::7"}, nil, "2001:db8::7"},
			{map[string]string{"CF-Connecting-IP": "198.51.100.7, 203.0.113.9"}, nil, "127.0.0.1"},
			{map[string]string{"CF-Connecting-IP": "not-an-address"}, nil, "127.0.0.1"},
			{nil, [][2]string{{"CF-Connecting-IP", "198.51.100.7"}, {"CF-Connecting-IP", "203.0.113.9"}}, "127.0.0.1"},
		} {
			if got := addr(cf, c.h, c.lines...); got != c.want {
				t.Errorf("reading cf-connecting-ip, %v %v: address %s, want %s", c.h, c.lines, got, c.want)
			}
		}
		for _, c := range []struct {
			header string
			h      map[string]string
			want   string
		}{
			// X-Forwarded-For, the default: a client-sent Forwarded is
			// ignored, alone or beside the proxy's X-Forwarded-For.
			{config.HeaderXForwardedFor, map[string]string{"Forwarded": "for=203.0.113.9", "X-Forwarded-For": "198.51.100.1"}, "198.51.100.1"},
			{config.HeaderXForwardedFor, map[string]string{"Forwarded": "for=203.0.113.9"}, "127.0.0.1"},
			// Forwarded: a client-sent X-Forwarded-For is ignored.
			{config.HeaderForwarded, map[string]string{"Forwarded": "for=203.0.113.9", "X-Forwarded-For": "198.51.100.1"}, "203.0.113.9"},
			{config.HeaderForwarded, map[string]string{"X-Forwarded-For": "198.51.100.1"}, "127.0.0.1"},
			{config.HeaderForwarded, map[string]string{"Forwarded": `for=198.51.100.1, for="[2001:db8::7]:4711";proto=https`}, "2001:db8::7"},
		} {
			w := newWorld(t, engine, withProxyHeader(c.header))
			if got := addr(w, c.h); got != c.want {
				t.Errorf("reading %s, %v: address %s, want %s", c.header, c.h, got, c.want)
			}
		}
	})
}

// TestEscapedAPIPathRefused: an API path holding a %-escape is refused 400
// validation_failed on path before its credential is read or any handler
// runs, and recorded as a security event from the client's address (plan
// section 2.5). The router would serve each as its plain form, so a path
// Cloudflare Access does not read as a blocked one could reach sign-in,
// setup or enrolment requests on the API hostname. An escaped /v1 counts
// too. The plain paths answer as before, and the UI's paths outside /v1/
// are not affected. Guard api_path_unescaped.
func TestEscapedAPIPathRefused(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine, withProxyHeader(config.HeaderCFConnectingIP))
		via := map[string]string{"CF-Connecting-IP": "198.51.100.7"}
		login := map[string]any{"handle": "lead", "password": "correct horse battery staple"}
		for _, c := range []struct {
			method, path string
			body         any
		}{
			{http.MethodGet, "/v1/%61uth/session", nil},
			{http.MethodPost, "/v1/%61uth/login", login},
			{http.MethodGet, "/v1/enrolment-requests/%73elf", nil},
			{http.MethodPost, "/v1/s%65tup", map[string]any{"handle": "lead", "password": "correct horse battery staple"}},
			{http.MethodGet, "/%76%31/auth/session", nil},
			{http.MethodPost, "/v1%2Fauth%2Flogin", login},
			{http.MethodGet, "/v1/tickets/PA%2D1", nil},
		} {
			before, events := w.id.count(), len(w.sec.Events())
			r := w.do(req{method: c.method, path: c.path, body: c.body, bearer: sessImpl, header: via})
			p := r.want(t, http.StatusBadRequest, problem.CodeValidationFailed).problem(t)
			if p.Field != "path" || p.Detail != "This path holds a %-escape; the API's paths never need one." || p.Fix != "Send the path as the API reference writes it." {
				t.Errorf("%s %s: %+v", c.method, c.path, p)
			}
			if n := w.id.count(); n != before {
				t.Errorf("%s %s: the identifier ran", c.method, c.path)
			}
			got := w.sec.Events()[events:]
			if len(got) != 1 || got[0].Code != problem.CodeValidationFailed || got[0].RuleID != httpapi.RulePathEscaped || got[0].Addr.String() != "198.51.100.7" {
				t.Errorf("%s %s: security events %+v; want one %s, rule %s, from 198.51.100.7", c.method, c.path, got, problem.CodeValidationFailed, httpapi.RulePathEscaped)
			}
		}
		// The plain paths answer as before.
		w.do(req{method: http.MethodGet, path: "/v1/tickets/PA-1", bearer: sessImpl}).want(t, http.StatusNotFound, problem.CodeNotFound)
		w.do(req{method: http.MethodGet, path: "/v1/auth/session"}).want(t, http.StatusUnauthorized, problem.CodeUnauthenticated)
		// A UI path outside /v1/ is the UI's, escaped or not.
		if r := w.do(req{method: http.MethodGet, path: "/w/PA%2Dx/board"}); r.status == http.StatusBadRequest {
			t.Errorf("a UI path with an escape: %d %s", r.status, r.body)
		}
	})
}
