package httpapi

import (
	"net/http"

	"baton/internal/deps"
)

func init() {
	addLayer(Layer{Name: "headers", Order: orderHeaders, Wrap: headersLayer})
}

// ContentSecurityPolicy is the policy every response carries (G10): the UI
// loads only its own files, with no inline script or style, connects only
// to its own origin, posts forms only to it (default-src does not cover
// form-action), and is framed by no one.
const ContentSecurityPolicy = "default-src 'self'; img-src 'self' data: blob:; connect-src 'self'; form-action 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'"

// headersLayer sets the security headers on every response the HTTP layer
// writes, refusals included (G10, A3): the content security policy, no
// referrer, no type sniffing, no framing, and an opener and resources kept
// to this origin. Behind https, HSTS tells browsers to refuse plain HTTP. API
// responses are never cached, since some carry a secret shown once. Baton
// sends no CORS headers, so no other origin can read a response.
func headersLayer(d deps.Deps, next http.Handler) http.Handler { return SecurityHeaders(d, next) }

// SecurityHeaders wraps next with the security headers every response
// carries. internal/app serves /healthz and /readyz through it, outside the
// rest of the layers (see app.routes).
func SecurityHeaders(d deps.Deps, next http.Handler) http.Handler {
	hsts := parseOrigin(d.Config.PublicURL).scheme == "https"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", ContentSecurityPolicy)
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		if hsts {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		if isAPI(r.URL.Path) {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}
