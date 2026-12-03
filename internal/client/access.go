package client

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"baton/internal/guard"
)

var guardAccessOrigin = guard.Declare("client_access_origin",
	"the client sends a Cloudflare Access token's headers to any server, over http too, and after a redirect")

// The headers a Cloudflare Access service token is sent in.
const (
	HeaderAccessClientID     = "CF-Access-Client-Id"
	HeaderAccessClientSecret = "CF-Access-Client-Secret"
)

// Access is a Cloudflare Access service token: Access admits a request to
// the API hostname in front of Baton only when it carries a Client ID and a
// Client Secret its policy names. The client sends the two headers to
// Server's origin alone, over https alone, and never after a redirect.
//
// Formatting an Access, with any verb, names its server and Client ID
// (ShownClientID) and never its secret; so does JSON.
type Access struct {
	// Server is the https origin the token is for: the API hostname.
	Server       string
	ClientID     string
	ClientSecret string
}

func (a Access) String() string {
	id, _ := ShownClientID(a.ClientID)
	return fmt.Sprintf("Cloudflare Access service token for %s (Client ID %s)", a.Server, id)
}

// GoString is %#v's form, without the secret.
func (a Access) GoString() string {
	id, _ := ShownClientID(a.ClientID)
	return fmt.Sprintf("client.Access{Server: %q, ClientID: %q}", a.Server, id)
}

// ShownClientID is a Client ID as any output shows it: in full when it
// ends in .access, as Cloudflare's Client IDs do; otherwise only its
// length, since such a value may be the secret, given first by mistake.
// ok says it is shown in full.
func ShownClientID(id string) (shown string, ok bool) {
	if strings.HasSuffix(id, ".access") {
		return id, true
	}
	return fmt.Sprintf("<hidden: %d characters, not ending in .access>", len(id)), false
}

// Format makes every verb print String, or GoString for %#v, so no verb
// prints the struct's fields, the secret among them.
func (a Access) Format(f fmt.State, verb rune) {
	if verb == 'v' && f.Flag('#') {
		_, _ = io.WriteString(f, a.GoString())
		return
	}
	_, _ = io.WriteString(f, a.String())
}

// MarshalJSON names the server and the Client ID (ShownClientID) only.
func (a Access) MarshalJSON() ([]byte, error) {
	id, _ := ShownClientID(a.ClientID)
	return json.Marshal(map[string]string{"server": a.Server, "client_id": id})
}

// isAccessHeader reports whether a header key is one of the two an Access
// token is sent in, whatever its case: a key set directly in a header map
// keeps the case it was given.
func isAccessHeader(key string) bool {
	return strings.EqualFold(key, HeaderAccessClientID) || strings.EqualFold(key, HeaderAccessClientSecret)
}

// SameOrigin reports whether two URLs name the same origin: the same
// scheme, the same host ignoring case, and the same port, a missing one
// being 443 for https and 80 for http.
func SameOrigin(a, b string) bool {
	ua, err := url.Parse(a)
	if err != nil {
		return false
	}
	ub, err := url.Parse(b)
	if err != nil {
		return false
	}
	sa, sb := strings.ToLower(ua.Scheme), strings.ToLower(ub.Scheme)
	return sa == sb && sa != "" && ua.Hostname() != "" &&
		strings.EqualFold(ua.Hostname(), ub.Hostname()) && port(ua, sa) == port(ub, sb)
}

func port(u *url.URL, scheme string) string {
	if p := u.Port(); p != "" {
		return p
	}
	switch scheme {
	case "https":
		return "443"
	case "http":
		return "80"
	}
	return ""
}

// noRedirects returns a copy of hc that never follows a redirect, whatever
// hc's own CheckRedirect does: Go's redirect code strips Authorization and
// cookies on a redirect to another host, but copies every other header,
// an Access token's among them, to wherever the redirect points.
func noRedirects(hc *http.Client) *http.Client {
	cp := *hc
	cp.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &cp
}
