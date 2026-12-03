package httpapi_test

import (
	"io"
	"mime"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"baton/internal/httpapi"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// Plan section 2: the UI's files are served for every path outside /v1/,
// with index.html for any path that names no file, so the UI's router reads
// it; /v1/ paths are the API's, and a path there that no operation serves
// is the API's 404, never the UI. Hashed assets are cached for good,
// index.html never without revalidation, a font is served as font/woff2
// whatever the host's MIME table holds, hidden files are not served, and
// a build without the UI serves a page that says so. Every response, the
// UI's included, carries the security headers; API responses are not
// cached; no CORS header is ever sent.
func TestUIServedWithIndexFallback(t *testing.T) {
	w := newWorld(t, store.SQLite)
	get := func(path string) resp {
		return w.do(req{method: http.MethodGet, path: path, header: map[string]string{"Origin": "http://evil.example"}})
	}
	httpapi.SetUI(nil)
	t.Cleanup(func() { httpapi.SetUI(nil) })
	for _, path := range []string{"/", "/w/PA/board"} {
		r := get(path).want(t, 200, "")
		if string(r.body) != httpapi.NotBuiltPage || !strings.HasPrefix(r.header.Get("Content-Type"), "text/html") {
			t.Errorf("%s without a UI: %s %q", path, r.body, r.header.Get("Content-Type"))
		}
	}

	index := `<!doctype html><title>Baton</title><script type="module" src="/assets/index-1a2b3c.js"></script>`
	httpapi.SetUI(fstest.MapFS{
		"index.html":                            {Data: []byte(index)},
		"assets/index-1a2b3c.js":                {Data: []byte("console.log(1)")},
		"assets/nunito-sans-latin-1a2b3c.woff2": {Data: []byte("a font")},
		"favicon.svg":                           {Data: []byte("<svg/>")},
		".keep":                                 {Data: []byte("")},
	})
	// A font is served as font/woff2 whatever the host's MIME table holds
	// (look step plan, ruling 7): here the table gives .woff2 another type.
	if prior := mime.TypeByExtension(".woff2"); prior != "" {
		t.Cleanup(func() { _ = mime.AddExtensionType(".woff2", prior) })
	}
	if err := mime.AddExtensionType(".woff2", "application/octet-stream"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ path, body, ctype, cache string }{
		{"/", index, "text/html", "no-cache"},
		{"/index.html", index, "text/html", "no-cache"},
		{"/w/PA/board", index, "text/html", "no-cache"},
		{"/t/PA-7", index, "text/html", "no-cache"},
		{"/setup", index, "text/html", "no-cache"},
		{"/.keep", index, "text/html", "no-cache"},
		{"/assets/../.keep", index, "text/html", "no-cache"},
		{"/assets/missing.js", index, "text/html", "no-cache"},
		{"/assets/index-1a2b3c.js", "console.log(1)", "text/javascript", "public, max-age=31536000, immutable"},
		{"/assets/nunito-sans-latin-1a2b3c.woff2", "a font", "font/woff2", "public, max-age=31536000, immutable"},
		{"/favicon.svg", "<svg/>", "image/svg+xml", "no-cache"},
	} {
		r := get(c.path).want(t, 200, "")
		if string(r.body) != c.body || !strings.HasPrefix(r.header.Get("Content-Type"), c.ctype) || r.header.Get("Cache-Control") != c.cache {
			t.Errorf("GET %s: %q, Content-Type %q, Cache-Control %q", c.path, r.body, r.header.Get("Content-Type"), r.header.Get("Cache-Control"))
		}
		checkHeaders(t, "GET "+c.path, r)
	}
	// Only GET and HEAD read the UI.
	w.do(req{method: http.MethodPost, path: "/w/PA/board", body: map[string]any{}}).want(t, 404, problem.CodeNotFound)
	// /v1/ is the API's: an unserved path there is the API's 404.
	for _, path := range []string{"/v1/nothing", "/v1", "/v1/"} {
		r := get(path).want(t, 404, problem.CodeNotFound)
		checkHeaders(t, "GET "+path, r)
		if r.header.Get("Cache-Control") != "no-store" {
			t.Errorf("GET %s: Cache-Control %q", path, r.header.Get("Cache-Control"))
		}
	}
	// An API response: no caching, the headers, no CORS.
	r := w.do(req{method: http.MethodGet, path: "/v1/workspaces", bearer: sessImpl, header: map[string]string{"Origin": "http://evil.example"}}).want(t, 200, "")
	checkHeaders(t, "workspace.list", r)
	if r.header.Get("Cache-Control") != "no-store" {
		t.Errorf("workspace.list: Cache-Control %q", r.header.Get("Cache-Control"))
	}
}

func checkHeaders(t *testing.T, what string, r resp) {
	t.Helper()
	for k, v := range map[string]string{
		"Content-Security-Policy":      httpapi.ContentSecurityPolicy,
		"Referrer-Policy":              "no-referrer",
		"X-Content-Type-Options":       "nosniff",
		"X-Frame-Options":              "DENY",
		"Cross-Origin-Opener-Policy":   "same-origin",
		"Cross-Origin-Resource-Policy": "same-origin",
	} {
		if got := r.header.Get(k); got != v {
			t.Errorf("%s: %s %q, want %q", what, k, got, v)
		}
	}
	for k := range r.header {
		if strings.HasPrefix(strings.ToLower(k), "access-control-") {
			t.Errorf("%s: a CORS header %s", what, k)
		}
	}
	if r.header.Get("Strict-Transport-Security") != "" {
		t.Errorf("%s: HSTS over plain HTTP", what)
	}
}

// A UI page asked for on a loopback name other than public_url's loopback
// host, on its port, is redirected (308) to public_url with its path and
// query, so that its writes come from the origin the origin check accepts
// (the browser keeps the fragment). The API, other ports, other methods,
// and a public_url that is not a loopback name are left as they were; the
// origin check is not loosened.
func TestLoopbackAliasRedirected(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		var public, port string
		w := newWorld(t, engine, withPublicURL(func(served string) string {
			port = served[strings.LastIndexByte(served, ':')+1:]
			public = "http://localhost:" + port
			return public
		}))
		httpapi.SetUI(fstest.MapFS{
			"index.html":             {Data: []byte("<!doctype html><title>Baton</title>")},
			"assets/index-1a2b3c.js": {Data: []byte("console.log(1)")},
		})
		t.Cleanup(func() { httpapi.SetUI(nil) })
		noFollow := &http.Client{Timeout: time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		send := func(w *world, method, host, path string, h map[string]string) resp {
			t.Helper()
			r, err := http.NewRequest(method, w.url+path, nil)
			if err != nil {
				t.Fatal(err)
			}
			r.Host = host
			for k, v := range h {
				r.Header.Set(k, v)
			}
			res, err := noFollow.Do(r)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			b, _ := io.ReadAll(res.Body)
			return resp{status: res.StatusCode, header: res.Header, body: b}
		}
		redirected := func(w *world, method, host, path, want string) {
			t.Helper()
			r := send(w, method, host, path, nil)
			if r.status != http.StatusPermanentRedirect || r.header.Get("Location") != want || r.header.Get("Cache-Control") != "no-store" {
				t.Errorf("%s %s on %s: %d, Location %q, Cache-Control %q; want 308 to %s, not cached",
					method, path, host, r.status, r.header.Get("Location"), r.header.Get("Cache-Control"), want)
			}
			checkHeaders(t, method+" "+path+" on "+host, r)
		}
		served := func(w *world, host, path string) {
			t.Helper()
			if r := send(w, http.MethodGet, host, path, nil); r.status != 200 {
				t.Errorf("GET %s on %s: %d %s, Location %q; want it served", path, host, r.status, r.body, r.header.Get("Location"))
			}
		}

		for _, host := range []string{"127.0.0.1:" + port, "[::1]:" + port, "127.0.0.2:" + port} {
			redirected(w, http.MethodGet, host, "/w/PA/board?lanes=assignee", public+"/w/PA/board?lanes=assignee")
			redirected(w, http.MethodHead, host, "/login?next=%2Ft%2FPA-7", public+"/login?next=%2Ft%2FPA-7")
			redirected(w, http.MethodGet, host, "/", public+"/")
			redirected(w, http.MethodGet, host, "/t/PA%2F7?q=a%20b", public+"/t/PA%2F7?q=a%20b")
			redirected(w, http.MethodGet, host, "/assets/index-1a2b3c.js", public+"/assets/index-1a2b3c.js")
			// Always under public_url's origin: a path that reads as a
			// host stays a path there.
			redirected(w, http.MethodGet, host, "//evil.example/x", public+"//evil.example/x")
		}
		// public_url's own host, in any case, is served; so is a loopback
		// name on another port, which is not this server's public origin.
		for _, host := range []string{"localhost:" + port, "LOCALHOST:" + port, "127.0.0.1:1", "localhost"} {
			served(w, host, "/w/PA/board")
		}
		// The API is never redirected: a bearer client on 127.0.0.1 is
		// answered there.
		alias := "127.0.0.1:" + port
		send(w, http.MethodGet, alias, "/v1/tickets/PA-1", map[string]string{"Authorization": "Bearer " + sessImpl}).want(t, 404, problem.CodeNotFound)
		send(w, http.MethodGet, alias, httpapi.OpenAPIPath+".json", nil).want(t, 200, "")
		// Only GET and HEAD read the UI; any other method is still 404.
		send(w, http.MethodPost, alias, "/w/PA/board", nil).want(t, 404, problem.CodeNotFound)
		// The origin check is not loosened: a cookie's write whose Origin
		// is the alias is still refused.
		send(w, http.MethodPost, alias, "/v1/workspaces/PA/tickets", map[string]string{
			"Cookie": cookieName + "=" + webDev, "X-CSRF-Token": "csrf:" + webDev, "Origin": "http://" + alias,
		}).want(t, 403, problem.CodeCSRFFailed)

		// public_url on 127.0.0.1: localhost and [::1] move there.
		w2 := newWorld(t, engine)
		port2 := w2.url[strings.LastIndexByte(w2.url, ':')+1:]
		redirected(w2, http.MethodGet, "localhost:"+port2, "/me", w2.url+"/me")
		redirected(w2, http.MethodGet, "[::1]:"+port2, "/me", w2.url+"/me")
		served(w2, "127.0.0.1:"+port2, "/me")

		// public_url not on loopback (behind a proxy): a loopback name is
		// served as before, not sent away.
		w3 := newWorld(t, engine, withPublicURL(func(string) string { return "https://baton.example.org" }))
		port3 := w3.url[strings.LastIndexByte(w3.url, ':')+1:]
		served(w3, "127.0.0.1:"+port3, "/w/PA/board")
		served(w3, "localhost:"+port3, "/w/PA/board")
	})
}
