package httpapi

import (
	"net"
	"net/http"
	"net/netip"
	"strings"

	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/registry"
)

var (
	guardBearerIgnoresCookie = guard.Declare("bearer_ignores_cookie", "a request carrying Authorization still passes its cookie on")
	guardCSRFOrigin          = guard.Declare("csrf_origin", "a cookie's write, and auth.login, skip the same-origin check")
	guardDeviceOrigin        = guard.Declare("device_origin", "enrolment.request sent with no Origin, as a command-line client sends it, is held to the same-origin check and refused csrf_failed")
	guardTrustedProxy        = guard.Declare("trusted_proxy", "Forwarded and X-Forwarded-For are believed from any peer, not only a trusted proxy")
	guardMarkVia             = guard.Declare("mark_via", "an address a local process names in a forwarding header, under the default loopback trust, is taken as the client's own, unmarked")
	guardProxyHeader         = guard.Declare("proxy_header", "a trusted proxy's Forwarded is read whenever present and X-Forwarded-For otherwise, instead of only the configured header")
	guardPathUnescaped       = guard.Declare("api_path_unescaped", "a /v1/ path with %-escapes is served as its unescaped form, so it can pass an Access block on the plain path")
)

// RulePathEscaped is the security event's rule for an API path refused
// because it holds a %-escape.
const RulePathEscaped = "path_escaped"

func init() {
	addLayer(Layer{Name: "credential", Order: orderCredential, Wrap: credentialLayer})
}

// credentialLayer extracts stage 1's credential from every API request and
// passes it to the handler through the request's context (plan section 4).
//
// First it refuses an API path that holds a %-escape, 400
// validation_failed on path, recorded in the security-event stream from
// the client's address. No API path needs one: keys, handles and ids are
// letters, digits, '.', '_' and '-'. The router unescapes each segment, so
// /v1/%61uth/login would reach auth.login, while Cloudflare Access, in
// front of the API hostname, may match its block list against the path as
// sent; refusing the difference makes the two read every path alike. The
// path is the decoded one, so an escaped /v1 counts as the API's.
//
// Then:
//
//   - a request carrying Authorization is identified by its bearer token
//     alone: its cookies are ignored, so a token can never borrow a
//     browser's web session;
//   - otherwise the web session's cookie, named for public_url (cookieName),
//     with its X-CSRF-Token, which auth checks;
//   - the client address is the direct peer's, or, when that peer is a
//     trusted proxy, the right-most untrusted hop of the one forwarding
//     header configured, X-Forwarded-For, Forwarded or CF-Connecting-IP
//     (clientAddr).
//
// It then makes the same-origin check: a cookie-authenticated request other
// than GET, and any call of an operation that takes no credential
// (auth.login, which has no session yet), must come from public_url's
// origin or a --dev-origin. One that does not is refused with 403
// csrf_failed (ruling R12), recorded in the security-event stream.
func credentialLayer(d deps.Deps, next http.Handler) http.Handler {
	public := parseOrigin(d.Config.PublicURL)
	cookie := cookieName(d.Config.PublicURL)
	allowed := []origin{}
	if public.valid() {
		allowed = append(allowed, public)
	}
	for _, o := range d.Config.DevOrigins {
		if do := parseOrigin(o); do.valid() && loopbackHost(do.host) {
			allowed = append(allowed, do)
		}
	}
	trusted := proxies{d.Config.TrustedProxies, d.Config.TrustedProxyHeader, !d.Config.TrustedProxiesExplicit}
	rt := newRoutes(registryOf(d))
	sec := secEvents(d)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isAPI(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		if strings.Contains(r.URL.EscapedPath(), "%") && !guardPathUnescaped.Off() {
			p := problem.Validation("path", "This path holds a %-escape; the API's paths never need one.")
			p.Fix = "Send the path as the API reference writes it."
			sec.Record(r.Context(), core.SecEvent{Code: p.Code, RuleID: RulePathEscaped, Addr: clientAddrOnly(r, trusted)})
			writeHTTPProblem(w, p)
			return
		}
		c := extractCredential(r, cookie, trusted)
		if needsSameOrigin(r, c, rt) && !sameOrigin(c, allowed) && !guardCSRFOrigin.Off() {
			p := problem.CSRFFailed(crossOriginDetail(c))
			sec.Record(r.Context(), core.SecEvent{Code: p.Code, Addr: c.Addr})
			writeHTTPProblem(w, p)
			return
		}
		next.ServeHTTP(w, r.WithContext(withCredential(r.Context(), c)))
	})
}

// proxies are the trusted proxies and the one forwarding header read from
// them.
type proxies struct {
	prefixes []netip.Prefix
	// header is config.HeaderXForwardedFor, config.HeaderForwarded or
	// config.HeaderCFConnectingIP.
	header string
	// implicit: the prefixes are the default loopback, not ones the
	// operator named.
	implicit bool
}

// headerForwarded and headerCFConnectingIP are config.HeaderForwarded and
// config.HeaderCFConnectingIP, which httpapi does not import (plan section
// 12's import graph); a test pins each pair equal.
const (
	headerForwarded      = "forwarded"
	headerCFConnectingIP = "cf-connecting-ip"
)

// extractCredential reads a request's credential (see credentialLayer).
func extractCredential(r *http.Request, cookie string, trusted proxies) core.CredentialInput {
	c := core.CredentialInput{
		Method:       r.Method,
		Origin:       r.Header.Get("Origin"),
		SecFetchSite: r.Header.Get("Sec-Fetch-Site"),
		Host:         r.Host,
	}
	c.Addr, c.Via = clientAddr(r, trusted)
	authz := r.Header.Values("Authorization")
	for _, a := range authz {
		if tok, ok := cutBearer(a); ok {
			c.Bearer = tok
			break
		}
	}
	if len(authz) > 0 && !guardBearerIgnoresCookie.Off() {
		return c
	}
	if ck, err := r.Cookie(cookie); err == nil && ck.Value != "" {
		c.Cookie = ck.Value
		c.CSRF = r.Header.Get("X-CSRF-Token")
	}
	return c
}

// cutBearer returns the token of an Authorization header in the Bearer
// scheme, whose name is case-insensitive (RFC 9110).
func cutBearer(h string) (string, bool) {
	scheme, tok, ok := strings.Cut(strings.TrimSpace(h), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	tok = strings.TrimSpace(tok)
	return tok, tok != ""
}

// cookieName is the web session cookie's name for a server at publicURL:
// __Host-baton_session, which browsers accept only with Secure, except on a
// loopback origin served over plain HTTP, where it is baton_session (plan
// section 4). Only that name is read, so a cookie set by a sibling host
// under the other name is never believed.
func cookieName(publicURL string) string {
	if o := parseOrigin(publicURL); o.scheme == "http" && loopbackHost(o.host) {
		return SessionCookieLoopback
	}
	return SessionCookie
}

// needsSameOrigin reports whether the request must pass the same-origin
// check: a cookie's request other than GET (or HEAD), or a call of an
// operation that takes no credential at all (auth.login). A device's
// operation (registry.Spec.OriginOptional: enrolment.request) sent with
// neither Origin nor Sec-Fetch-Site, as a command-line client sends it,
// is not checked (ruling R82f); one naming an origin, as a browser's
// does, is (guard device_origin).
func needsSameOrigin(r *http.Request, c core.CredentialInput, rt *routes) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return false
	}
	if c.Cookie != "" {
		return true
	}
	if s := rt.spec(r); s != nil && s.Creds == registry.None {
		if s.OriginOptional && c.Origin == "" && c.SecFetchSite == "" && !guardDeviceOrigin.Off() {
			return false
		}
		return true
	}
	return false
}

// sameOrigin is plan section 4's rule: when Origin is present it equals
// public_url's origin or a --dev-origin; when it is absent, Sec-Fetch-Site
// is same-origin. Anything else, "Origin: null" included, fails.
func sameOrigin(c core.CredentialInput, allowed []origin) bool {
	if c.Origin == "" {
		return strings.EqualFold(strings.TrimSpace(c.SecFetchSite), "same-origin")
	}
	o := parseOrigin(c.Origin)
	if !o.valid() {
		return false
	}
	for _, a := range allowed {
		if o == a {
			return true
		}
	}
	return false
}

func crossOriginDetail(c core.CredentialInput) string {
	switch {
	case c.Origin != "":
		return "This request comes from another origin (" + truncate(c.Origin, 100) + "); a web session's writes are accepted only from the server's own origin."
	case c.SecFetchSite != "":
		return "This request is " + truncate(c.SecFetchSite, 40) + " (Sec-Fetch-Site); a web session's writes are accepted only from the server's own origin."
	}
	return "This request names no origin (neither Origin nor Sec-Fetch-Site); a web session's writes are accepted only from the server's own origin."
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// clientAddr is the client's address (A3): the direct peer's, unless the
// peer is a trusted proxy (by default loopback), in which case the hops of
// the one configured forwarding header (X-Forwarded-For by default,
// Forwarded, or CF-Connecting-IP's one hop) are read from the right and the
// first hop that is not a trusted proxy is the client. The other headers
// are ignored: a proxy that appends to one passes a client-sent copy of
// another through, so reading it would let the client choose its own
// address. A hop that is not an address ends the walk at the last trusted
// hop. When every hop is trusted, the left-most is the client.
// It also returns, as via, the peer whose forwarding header named the
// address when that peer is trusted only by default (finding r-11).
func clientAddr(r *http.Request, trusted proxies) (addr, via netip.Addr) {
	a := clientAddrOnly(r, trusted)
	peer := parseHostAddr(r.RemoteAddr)
	if trusted.implicit && a.IsValid() && peer.IsValid() && a != peer && !guardMarkVia.Off() {
		return a, peer
	}
	return a, netip.Addr{}
}

func clientAddrOnly(r *http.Request, trusted proxies) netip.Addr {
	peer := parseHostAddr(r.RemoteAddr)
	if !peer.IsValid() {
		return peer
	}
	if !inPrefixes(peer, trusted.prefixes) && !guardTrustedProxy.Off() {
		return peer
	}
	hops := forwardedFor(r.Header, trusted.header)
	if len(hops) == 0 {
		return peer
	}
	if guardTrustedProxy.Off() {
		// The guard's absence: the first hop is believed, as a naive
		// server believes the client-supplied end of the list.
		if a := parseHostAddr(hops[0]); a.IsValid() {
			return a
		}
		return peer
	}
	client := peer
	for i := len(hops) - 1; i >= 0; i-- {
		a := parseHostAddr(hops[i])
		if !a.IsValid() {
			return client
		}
		client = a
		if !inPrefixes(a, trusted.prefixes) {
			return a
		}
	}
	return client
}

// forwardedFor lists the client hops a proxy chain reported, left to right,
// from the one header named: the for= parameters of Forwarded (RFC 7239),
// X-Forwarded-For, or CF-Connecting-IP. Cloudflare's edge sets
// CF-Connecting-IP to the one address that connected to it, overwriting
// any copy a visitor sent, so it is read as a single hop: none at all when
// it is missing, sent on more than one line, or holds a list.
func forwardedFor(h http.Header, header string) []string {
	if header == headerCFConnectingIP && !guardProxyHeader.Off() {
		vs := h.Values("Cf-Connecting-Ip")
		if len(vs) != 1 || strings.Contains(vs[0], ",") || strings.TrimSpace(vs[0]) == "" {
			return nil
		}
		return []string{strings.TrimSpace(vs[0])}
	}
	var hops []string
	if header == headerForwarded || guardProxyHeader.Off() {
		for _, line := range h.Values("Forwarded") {
			for _, elem := range strings.Split(line, ",") {
				for _, pair := range strings.Split(elem, ";") {
					k, v, ok := strings.Cut(strings.TrimSpace(pair), "=")
					if ok && strings.EqualFold(strings.TrimSpace(k), "for") {
						hops = append(hops, strings.Trim(strings.TrimSpace(v), `"`))
					}
				}
			}
		}
		if header == headerForwarded || len(hops) > 0 {
			return hops
		}
	}
	for _, line := range h.Values("X-Forwarded-For") {
		for _, hop := range strings.Split(line, ",") {
			if hop = strings.TrimSpace(hop); hop != "" {
				hops = append(hops, hop)
			}
		}
	}
	return hops
}

// parseHostAddr reads an address with or without a port: 192.0.2.1,
// 192.0.2.1:4711, 2001:db8::1, [2001:db8::1]:4711. IPv4-mapped IPv6
// addresses are unmapped.
func parseHostAddr(s string) netip.Addr {
	s = strings.TrimSpace(s)
	if ap, err := netip.ParseAddrPort(s); err == nil {
		return ap.Addr().Unmap()
	}
	if host, _, err := net.SplitHostPort(s); err == nil {
		s = host
	}
	a, err := netip.ParseAddr(strings.TrimSuffix(strings.TrimPrefix(s, "["), "]"))
	if err != nil {
		return netip.Addr{}
	}
	return a.Unmap().WithZone("")
}

func inPrefixes(a netip.Addr, ps []netip.Prefix) bool {
	for _, p := range ps {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// loopbackHost reports whether a host name or address is loopback:
// localhost, 127.0.0.0/8 or ::1.
func loopbackHost(host string) bool {
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	a, err := netip.ParseAddr(host)
	return err == nil && a.Unmap().IsLoopback()
}
