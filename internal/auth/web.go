package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// csrfLabel is the fixed text the CSRF token is derived from.
const csrfLabel = "baton-csrf-v1"

// CSRFToken derives a web session's CSRF token from its cookie value (plan
// section 4, decision 14): HMAC-SHA256 of "baton-csrf-v1" keyed by the
// session's secret, in base64url. It is never stored: auth.session computes
// it from the cookie on every call, so a reload or a second tab gets the
// same token. No server key is needed, since anyone who can compute it
// already holds the cookie, and a cross-site page holds neither.
func CSRFToken(cookie string) string {
	m := hmac.New(sha256.New, []byte(cookie))
	m.Write([]byte(csrfLabel))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// CSRFValid reports, in constant time, whether token is the CSRF token of
// the web session whose cookie value is cookie.
func CSRFValid(cookie, token string) bool {
	if cookie == "" || token == "" {
		return false
	}
	want := CSRFToken(cookie)
	return subtle.ConstantTimeCompare([]byte(want), []byte(token)) == 1
}

// The web session cookie's names (plan section 4): browsers refuse a
// __Host- cookie without Secure, so on a loopback origin served over plain
// HTTP it is named baton_session and is not Secure.
const (
	CookieName         = "__Host-baton_session"
	CookieNameLoopback = "baton_session"
)

// Web session limits (plan section 4).
const (
	WebIdle     = 12 * time.Hour
	WebAbsolute = 30 * 24 * time.Hour
)

// plainLoopback reports whether publicURL is http:// on a loopback host.
func plainLoopback(publicURL string) bool {
	u, err := url.Parse(publicURL)
	return err == nil && u.Scheme == "http" && loopbackHost(u.Hostname())
}

// loopbackHost reports whether a host name or address is loopback:
// localhost, 127.0.0.0/8 or ::1.
func loopbackHost(host string) bool {
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	a, err := netip.ParseAddr(host)
	return err == nil && a.IsLoopback()
}

// SessionCookie returns the Set-Cookie value that carries a web session for
// a server at publicURL: HttpOnly, SameSite=Lax, Path=/, for the session's
// absolute limit; __Host- and Secure except on a plain-HTTP loopback
// origin.
func SessionCookie(publicURL, value string) string {
	c := &http.Cookie{Name: CookieName, Value: value, Path: "/", MaxAge: int(WebAbsolute / time.Second),
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode}
	if plainLoopback(publicURL) {
		c.Name, c.Secure = CookieNameLoopback, false
	}
	return c.String()
}

// ClearCookie returns the Set-Cookie value that removes the web session
// cookie.
func ClearCookie(publicURL string) string {
	c := &http.Cookie{Name: CookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode}
	if plainLoopback(publicURL) {
		c.Name, c.Secure = CookieNameLoopback, false
	}
	return c.String()
}

// maxAgeSeconds is the cookie's Max-Age, for tests.
func maxAgeSeconds() string { return strconv.Itoa(int(WebAbsolute / time.Second)) }
