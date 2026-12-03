package httpapi

import (
	"net"
	"net/http"
	"strings"

	"baton/internal/deps"
	"baton/internal/guard"
	"baton/internal/problem"
)

var guardHostCheck = guard.Declare("host_check", "a request is served whatever its Host names")

func init() {
	addLayer(Layer{Name: "host", Order: orderHost, Wrap: hostLayer})
}

// hostLayer refuses a request whose Host names neither public_url's host
// (with its port) nor a loopback name (G3, A3's public_url). A hostile
// site that points its own name at a server on this host (DNS
// rebinding) sends its own name as Host, so its requests never reach the
// API or the UI. The refusal is 400 validation_failed on the Host header.
func hostLayer(d deps.Deps, next http.Handler) http.Handler {
	public := parseOrigin(d.Config.PublicURL)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !hostAllowed(r.Host, public) && !guardHostCheck.Off() {
			p := problem.Validation("Host", "This server does not answer for the host this request names.")
			p.Fix = "Send the request to the server's public URL, or to a loopback address on this host."
			writeHTTPProblem(w, p)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// hostAllowed reports whether a Host header names public_url's host and
// port, or a loopback name on any port.
func hostAllowed(hostHeader string, public origin) bool {
	host, port := splitHostHeader(hostHeader, public.scheme)
	if host == "" {
		return false
	}
	if loopbackHost(host) {
		return true
	}
	if !public.valid() {
		return false
	}
	return host == bareHost(public.host) && port == public.port
}

// splitHostHeader reads a Host header's host, in lower case and without an
// IPv6 address's brackets, and its port, which is scheme's default when
// none is written.
func splitHostHeader(hostHeader, scheme string) (host, port string) {
	host = hostHeader
	if h, p, err := net.SplitHostPort(hostHeader); err == nil {
		host, port = h, p
	}
	host = strings.ToLower(bareHost(host))
	if port == "" {
		port = defaultPort(scheme)
	}
	return host, port
}

// bareHost is a host without an IPv6 address's brackets.
func bareHost(host string) string { return strings.TrimSuffix(strings.TrimPrefix(host, "["), "]") }
