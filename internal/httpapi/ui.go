package httpapi

import (
	"bytes"
	"io"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"sync/atomic"
	"time"

	"baton/internal/deps"
	"baton/internal/guard"
	"baton/internal/problem"
)

var guardLoopbackRedirect = guard.Declare("loopback_redirect", "a UI page asked for on a loopback name other than public_url's is served there, where its writes fail the origin check, instead of being redirected to public_url")

func init() {
	addLayer(Layer{Name: "ui", Order: orderUI, Wrap: uiLayer})
}

var uiFiles atomic.Pointer[fs.FS]

// SetUI gives the HTTP layer the built web UI's files, rooted where
// index.html is: internal/app passes web.Dist(), which the import graph
// keeps this package from importing. Without it, or when the files hold no
// index.html (a Go build without a UI build), every UI path answers a
// one-line page saying the UI was not built.
func SetUI(files fs.FS) {
	if files == nil {
		uiFiles.Store(nil)
		return
	}
	uiFiles.Store(&files)
}

// NotBuiltPage is what a server built without the UI serves in its place.
const NotBuiltPage = "<!doctype html><title>Baton</title><p>The web UI was not built into this binary: run npm ci and npm run build in web/, then build baton again. The API is served under /v1/.</p>\n"

// uiLayer serves the UI for every path outside /v1/ (plan section 2): a
// file the build holds, such as /assets/index-1a2b3c.js, as itself, and
// index.html for any other path, so the UI's own router reads it (/w/PA/board,
// /t/PA-7). Hashed assets are cached for good; index.html is revalidated on
// every load. Only GET and HEAD are served; any other method gets 404.
// /agents, /agents.css and /cli/ are the pages for agents (agents.go).
//
// When public_url's host is a loopback name, a page asked for on another
// loopback name on the same port (http://127.0.0.1:8080 or
// http://[::1]:8080 for http://localhost:8080) is redirected to public_url
// with its path and query; the browser keeps the fragment. A page left on
// the other name would send its writes, and its sign-in, with an Origin
// that is not public_url's, which the origin check refuses with 403
// csrf_failed. The origin check is not loosened: the page moves to the
// origin it accepts. The API and /healthz and /readyz are never redirected.
func uiLayer(d deps.Deps, next http.Handler) http.Handler {
	public := parseOrigin(d.Config.PublicURL)
	base := strings.TrimSuffix(d.Config.PublicURL, "/")
	download := cliDownloads(d)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isAPI(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			p := problem.NotFound("The path")
			p.Detail = "Only GET reads the web UI's pages; the API is under /v1/."
			p.Fix = "The API is described at GET " + OpenAPIPath + ".json."
			writeHTTPProblem(w, p)
			return
		}
		// An agent's pages are read under any name the server answers to.
		if agentPath(r.URL.Path) {
			serveAgentPages(w, r, d.Config.CLIDir, base, download)
			return
		}
		if loopbackAlias(r.Host, public) && !guardLoopbackRedirect.Off() {
			redirectToPublic(w, r, base)
			return
		}
		serveUI(w, r)
	})
}

// loopbackAlias reports whether a Host header names a loopback name other
// than public_url's host, on public_url's port, when public_url's host is
// itself a loopback name: the same server, reached under another name.
func loopbackAlias(hostHeader string, public origin) bool {
	if !public.valid() || !loopbackHost(public.host) {
		return false
	}
	host, port := splitHostHeader(hostHeader, public.scheme)
	return host != "" && loopbackHost(host) && host != bareHost(public.host) && port == public.port
}

// redirectToPublic answers 308 to the same path and query under base,
// public_url's origin. The answer is not cached, so that a later change of
// public_url is not hidden behind a redirect the browser kept.
func redirectToPublic(w http.ResponseWriter, r *http.Request, base string) {
	p := r.URL.EscapedPath()
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	loc := base + p
	if r.URL.RawQuery != "" {
		loc += "?" + r.URL.RawQuery
	}
	w.Header().Set("Location", loc)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusPermanentRedirect)
}

// uiTypes are the media types Baton gives the UI's files itself, by
// extension, whatever the host's MIME table holds. Go's built-in table has
// no .woff2, so a font's type would otherwise come from the host's table,
// which may lack it or give another (look step plan, ruling 7).
var uiTypes = map[string]string{".woff2": "font/woff2"}

func serveUI(w http.ResponseWriter, r *http.Request) {
	var files fs.FS
	if p := uiFiles.Load(); p != nil {
		files = *p
	}
	index, ok := readFile(files, "index.html")
	if !ok {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = io.WriteString(w, NotBuiltPage)
		return
	}
	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if name != "" && name != "index.html" && servable(name) {
		if b, ok := readFile(files, name); ok {
			if strings.HasPrefix(name, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				w.Header().Set("Cache-Control", "no-cache")
			}
			if t, ok := uiTypes[path.Ext(name)]; ok {
				w.Header().Set("Content-Type", t)
			}
			http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(b))
			return
		}
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(index))
}

// servable reports whether a path may name a file of the build: no
// segment of it is hidden (.keep and the like).
func servable(name string) bool {
	for _, seg := range strings.Split(name, "/") {
		if seg == "" || strings.HasPrefix(seg, ".") {
			return false
		}
	}
	return fs.ValidPath(name)
}

// readFile reads a regular file of the build.
func readFile(files fs.FS, name string) ([]byte, bool) {
	if files == nil {
		return nil, false
	}
	st, err := fs.Stat(files, name)
	if err != nil || !st.Mode().IsRegular() {
		return nil, false
	}
	b, err := fs.ReadFile(files, name)
	if err != nil {
		return nil, false
	}
	return b, true
}
