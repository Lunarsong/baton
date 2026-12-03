package httpapi

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/problem"
	"baton/internal/registry"
)

// The order of the HTTP layer's checks, outermost first (New applies the
// layers by Order, lowest outermost). Every request but /healthz and
// /readyz, which internal/app serves itself, passes them in this order:
//
//  1. panic recovery, so a panic anywhere below is counted and answered;
//  2. the security headers, set on every response, refusals included;
//  3. the host check, which also blocks DNS rebinding;
//  4. the pages, which serve /pages/ by a page's token alone, reading no
//     credential (R400);
//  5. the UI, which serves every other path outside /v1/;
//  6. the credential: first the refusal of an API path holding a
//     %-escape; then the bearer token or the cookie, the client address
//     after the trusted-proxy rule, and the same-origin check for a
//     cookie's write and for auth.login;
//  7. the raw UTF-8 check on the body, before Huma decodes it.
//
// Then Huma decodes the input against its schema (its refusals go through
// the huma.NewError override in errors.go), and core.Execute runs the
// stages.
const (
	orderRecover = 10 + iota*10
	orderHeaders
	orderHost
	orderPages
	orderUI
	orderCredential
	orderRawUTF8
)

// isAPI reports whether a path is the API's: /v1 and below.
func isAPI(path string) bool { return path == "/v1" || strings.HasPrefix(path, "/v1/") }

// writeHTTPProblem writes a refusal from a layer, as huma.go's writeProblem
// does from a handler: application/problem+json, with Retry-After when it
// carries retry_after_ms.
func writeHTTPProblem(w http.ResponseWriter, p *problem.Problem) {
	body, err := p.MarshalJSON()
	if err != nil {
		p = problem.Internal("The refusal could not be encoded.")
		body, _ = p.MarshalJSON()
	}
	w.Header().Set("Content-Type", "application/problem+json")
	if p.RetryAfterMs > 0 {
		w.Header().Set("Retry-After", strconv.FormatInt((p.RetryAfterMs+999)/1000, 10))
	}
	w.WriteHeader(p.Status)
	_, _ = w.Write(body)
}

type engineKey struct{}

// withEngine returns ctx carrying the engine, so that Huma's own refusals,
// which reach errors.go without it, can count a 500.
func withEngine(ctx context.Context, e *core.Engine) context.Context {
	if e == nil {
		return ctx
	}
	return context.WithValue(ctx, engineKey{}, e)
}

func engineFrom(ctx context.Context) *core.Engine {
	e, _ := ctx.Value(engineKey{}).(*core.Engine)
	return e
}

// countInternal counts an internal problem httpapi built itself, through
// the engine in ctx, and marks it counted (BAT-95). One core answered is
// marked already: core counts every internal problem it answers.
func countInternal(ctx context.Context, p *problem.Problem) {
	if p == nil || p.Code != problem.CodeInternal || p.Counted() {
		return
	}
	if e := engineFrom(ctx); e != nil && e.Stats != nil {
		e.Stats.RecordInternal("httpapi: " + p.Detail)
		p.MarkCounted()
	}
}

// routes finds the operation a request names, by method and path, as the
// API's router will: the layers that run before it need the spec (the
// same-origin check of an operation that takes no credential).
type routes struct{ mux *http.ServeMux }

type specHandler struct{ spec *registry.Spec }

func (specHandler) ServeHTTP(http.ResponseWriter, *http.Request) {}

func newRoutes(r *registry.Registry) *routes {
	rt := &routes{mux: http.NewServeMux()}
	if r == nil {
		return rt
	}
	for _, s := range r.Specs() {
		rt.mux.Handle(s.Method+" "+s.Path, specHandler{s})
	}
	return rt
}

// spec returns the operation a request names, or nil.
func (rt *routes) spec(r *http.Request) *registry.Spec {
	h, pattern := rt.mux.Handler(r)
	if pattern == "" {
		return nil
	}
	if sh, ok := h.(specHandler); ok {
		return sh.spec
	}
	return nil
}

func registryOf(d deps.Deps) *registry.Registry {
	if d.Core == nil {
		return nil
	}
	return d.Core.Registry()
}

// secEvents returns where the HTTP layer records the refusals it makes.
func secEvents(d deps.Deps) core.SecEvents {
	if d.Core != nil {
		return d.Core.SecEvents()
	}
	if d.SecEvents != nil {
		return d.SecEvents
	}
	return core.NewMemSecEvents()
}

// origin is a URL's origin as the same-origin and host checks compare it:
// the scheme and host in lower case, and the port, the scheme's default
// when none is written.
type origin struct{ scheme, host, port string }

func (o origin) valid() bool { return o.scheme != "" && o.host != "" }

func (o origin) String() string { return o.scheme + "://" + o.host + ":" + o.port }

// parseOrigin reads an origin, such as an Origin header or public_url. A
// path, query or user information makes it no origin.
func parseOrigin(s string) origin {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || u.Opaque != "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return origin{}
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return origin{}
	}
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if port == "" {
		port = defaultPort(scheme)
	}
	return origin{scheme: scheme, host: host, port: port}
}

func defaultPort(scheme string) string {
	if scheme == "https" {
		return "443"
	}
	return "80"
}
