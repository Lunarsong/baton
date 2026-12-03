package client

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"baton/internal/guard"
)

var (
	guardEdgeRetry        = guard.Declare("client_edge_retry", "the client never retries a proxy's error page on a read")
	guardEdgeUnkeyedWrite = guard.Declare("client_edge_unkeyed_write", "the client resends a write without an idempotency key after a proxy's error page")
	guardEdgePoll524      = guard.Declare("client_edge_poll_524", "the client retries a 524 on a long-poll, which Cloudflare would cut again")
	guardEdge2xx          = guard.Declare("client_edge_2xx", "the client reads a 2xx answer that is not application/json, such as the page of a proxy that inspects https, as Baton's success")
)

// EdgeKind says what kind of answer something in front of Baton sent.
type EdgeKind int

const (
	// EdgeOther is any other answer that is not Baton's, such as Go's own
	// 431 for headers over its limit, or a 2xx that is not JSON.
	EdgeOther EdgeKind = iota
	// EdgeSignIn is Cloudflare Access's sign-in: a redirect to the team's
	// cloudflareaccess.com domain or to a /cdn-cgi/access/ path, or a 401,
	// which Access sends instead when its application is set to.
	EdgeSignIn
	// EdgeRefused is a 403: Access's Block policy, a Service Auth policy
	// that does not name the token, or a Cloudflare firewall rule.
	EdgeRefused
	// EdgeErrorPage is one of Cloudflare's error pages: 429, 502, 503, 504,
	// 520 to 527 and 530.
	EdgeErrorPage
	// EdgeRedirect is any other redirect, which Baton's API never sends.
	EdgeRedirect
)

func (k EdgeKind) String() string {
	switch k {
	case EdgeSignIn:
		return "sign-in"
	case EdgeRefused:
		return "refusal"
	case EdgeErrorPage:
		return "error page"
	case EdgeRedirect:
		return "redirect"
	}
	return "other"
}

// Edge says that an answer came from something in front of Baton, not
// from Baton: Cloudflare Access's sign-in or refusal, one of Cloudflare's
// error pages, a redirect, which Baton's API never sends, or any other
// page. Baton answers every success under /v1/ in JSON and every refusal
// with a problem document, so an answer that is neither is one.
type Edge struct {
	Kind EdgeKind
	// Cloudflare says the answer has a Cf-Ray header, or Server: cloudflare.
	Cloudflare bool
	// Ray is the Cf-Ray header, for Cloudflare's logs: an id, not a secret.
	Ray string
	// Location is a redirect's target, resolved against the request's URL:
	// its scheme, host and path, without its query.
	Location string
}

// errorPages are the statuses of Cloudflare's error pages.
var errorPages = map[int]bool{429: true, 502: true, 503: true, 504: true, 520: true, 521: true, 522: true,
	523: true, 524: true, 525: true, 526: true, 527: true, 530: true}

// IsErrorPage reports whether status is one of Cloudflare's error pages'.
func IsErrorPage(status int) bool { return errorPages[status] }

// classify reads an answer that is neither a success in JSON nor a problem
// document.
func classify(resp *http.Response) *Edge {
	e := &Edge{Ray: rayID(resp.Header.Get("Cf-Ray"))}
	e.Cloudflare = e.Ray != "" || strings.EqualFold(strings.TrimSpace(resp.Header.Get("Server")), "cloudflare")
	switch s := resp.StatusCode; {
	case s >= 300 && s < 400:
		e.Kind = EdgeRedirect
		if loc, err := resp.Location(); err == nil {
			e.Location = (&url.URL{Scheme: loc.Scheme, Host: loc.Host, Path: loc.Path}).String()
			host := strings.ToLower(loc.Hostname())
			if host == "cloudflareaccess.com" || strings.HasSuffix(host, ".cloudflareaccess.com") || strings.Contains(loc.Path, "/cdn-cgi/access/") {
				e.Kind = EdgeSignIn
			}
		}
	case s == http.StatusUnauthorized:
		e.Kind = EdgeSignIn
	case s == http.StatusForbidden:
		e.Kind = EdgeRefused
	case errorPages[s]:
		e.Kind = EdgeErrorPage
	}
	return e
}

// rayID keeps a Cf-Ray value that looks like one, letters, digits and
// '-', at most 64, so that a message never quotes whatever else a header
// holds.
func rayID(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 64 {
		return ""
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-') {
			return ""
		}
	}
	return s
}

// EdgeError is the error of an answer from something in front of Baton.
// Its message names the status, the kind of answer, the request and the
// Cf-Ray id, and quotes nothing of the body, which is a proxy's HTML.
type EdgeError struct {
	Status       int
	Edge         Edge
	Method, Path string
}

func (e *EdgeError) Error() string {
	var msg string
	if e.Edge.Kind == EdgeOther {
		via := ""
		if e.Edge.Cloudflare {
			via = " through Cloudflare"
		}
		msg = fmt.Sprintf("%s %s: %d %s%s, not an answer of Baton's API", e.Method, e.Path, e.Status, http.StatusText(e.Status), via)
	} else {
		// A refusal may be Access's or a Cloudflare firewall rule's, so only
		// a sign-in is named as Access's.
		who := "a proxy in front of Baton"
		if e.Edge.Cloudflare {
			who = "Cloudflare"
			if e.Edge.Kind == EdgeSignIn {
				who = "Cloudflare Access"
			}
		}
		msg = fmt.Sprintf("%s %s: %d %s, %s's %s, not Baton's answer", e.Method, e.Path, e.Status, http.StatusText(e.Status), who, e.Edge.Kind)
	}
	if e.Edge.Location != "" {
		msg += ", to " + e.Edge.Location
	}
	if e.Edge.Ray != "" {
		msg += ", Cf-Ray " + e.Edge.Ray
	}
	return msg
}

// edgeRetryable reports whether a proxy's error page on req may be
// retried: req is a read (GET or HEAD), or a write whose body carries an
// idempotency key, which Baton applies once; and the page is not a 524 on
// a long-poll, which Cloudflare cut at its time limit and would cut again.
// A write without a key is never resent: the page may have come after
// Baton committed it.
func edgeRetryable(req Request, status int) bool {
	if status == 524 && longPoll(req) && !guardEdgePoll524.Off() {
		return false
	}
	switch req.Method {
	case http.MethodGet, http.MethodHead:
		return true
	}
	return keyed(req.Body) || guardEdgeUnkeyedWrite.Off()
}

// longPoll reports whether req waits: a query with wait over 0.
func longPoll(req Request) bool {
	n, err := strconv.Atoi(req.Query.Get("wait"))
	return err == nil && n > 0
}

// keyed reports whether body is a JSON object with a non-empty top-level
// idempotency_key string. The key is matched exactly; a body the client
// cannot read as keyed is taken as unkeyed, which is never resent.
func keyed(body []byte) bool {
	var obj map[string]json.RawMessage
	if json.Unmarshal(body, &obj) != nil {
		return false
	}
	var key string
	return json.Unmarshal(obj["idempotency_key"], &key) == nil && key != ""
}

// edgeDelay is how long to wait before retrying a proxy's error page: its
// Retry-After when it gives one; otherwise ten times first for a 429,
// which is the zone's rate rule's block; otherwise first, doubling per
// attempt.
func edgeDelay(res *Response, attempt int, first time.Duration) time.Duration {
	if d, ok := retryAfter(res.Header); ok {
		return d
	}
	if res.Status == http.StatusTooManyRequests {
		return 10 * first
	}
	return first << min(attempt-1, 5)
}
