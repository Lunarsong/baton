package client

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"baton/internal/problem"
)

// page is a proxy's HTML page with status, marked as Cloudflare's.
func page(status int, extra ...string) answer {
	a := answer{status: status, body: "<!DOCTYPE html><html><body>Cloudflare page</body></html>",
		header: map[string]string{"Content-Type": "text/html; charset=UTF-8", "Server": "cloudflare", "Cf-Ray": "8c1f2a3b4c5d6e7f-AMS"}}
	for i := 0; i+1 < len(extra); i += 2 {
		a.header[extra[i]] = extra[i+1]
	}
	return a
}

// TestEdgeClassified: each answer that is neither a success nor a problem
// document gets its Edge, read from its status and headers; a redirect's
// Location is resolved against the request and loses its query; a problem
// document, whatever its status, gets none (plan section 3).
func TestEdgeClassified(t *testing.T) {
	plain := func(status int, h ...string) answer {
		a := answer{status: status, body: "<html></html>", header: map[string]string{"Content-Type": "text/html"}}
		for i := 0; i+1 < len(h); i += 2 {
			a.header[h[i]] = h[i+1]
		}
		return a
	}
	for _, c := range []struct {
		name       string
		a          answer
		kind       EdgeKind
		cloudflare bool
		ray        string
		location   string
	}{
		{"Access's sign-in redirect", plain(302, "Location", "https://team.cloudflareaccess.com/cdn-cgi/access/login/baton-api.example.org?kid=abc&redirect_url=%2Fv1", "Cf-Ray", "8c1f-AMS"),
			EdgeSignIn, true, "8c1f-AMS", "https://team.cloudflareaccess.com/cdn-cgi/access/login/baton-api.example.org"},
		{"a sign-in path on the hostname itself", plain(302, "Location", "/cdn-cgi/access/login?x=1"),
			EdgeSignIn, false, "", "<server>/cdn-cgi/access/login"},
		{"Access's 401", plain(401, "Server", "cloudflare"), EdgeSignIn, true, "", ""},
		{"Access's 403", plain(403, "Cf-Ray", "8c1f2a3b4c5d6e7f-AMS"), EdgeRefused, true, "8c1f2a3b4c5d6e7f-AMS", ""},
		{"a 502 page", page(502), EdgeErrorPage, true, "8c1f2a3b4c5d6e7f-AMS", ""},
		{"a 530 page", page(530), EdgeErrorPage, true, "8c1f2a3b4c5d6e7f-AMS", ""},
		{"a 429 page", page(429), EdgeErrorPage, true, "8c1f2a3b4c5d6e7f-AMS", ""},
		{"a 520 with no marker", plain(520), EdgeErrorPage, false, "", ""},
		{"another redirect, relative", plain(301, "Location", "../elsewhere?token=x"), EdgeRedirect, false, "", "<server>/v1/elsewhere"},
		{"another redirect", plain(307, "Location", "https://elsewhere.example.org/v1/workspaces?a=b"), EdgeRedirect, false, "", "https://elsewhere.example.org/v1/workspaces"},
		{"Go's 431", plain(431), EdgeOther, false, "", ""},
		{"a Cf-Ray that is not an id", plain(502, "Cf-Ray", "x y\"<script>"), EdgeErrorPage, false, "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			cl, f, _ := newClient(t, Options{MaxAttempts: 1}, c.a)
			res, err := cl.Do(context.Background(), Request{Method: http.MethodGet, Path: "/v1/tickets/PA-7"})
			if err != nil {
				t.Fatal(err)
			}
			if f.requests() != 1 || res.Edge == nil {
				t.Fatalf("%d requests, edge %+v; want one, with an edge", f.requests(), res.Edge)
			}
			want := Edge{Kind: c.kind, Cloudflare: c.cloudflare, Ray: c.ray, Location: c.location}
			if c.location != "" && c.location[0] == '<' {
				want.Location = cl.Server() + c.location[len("<server>"):]
			}
			if *res.Edge != want {
				t.Fatalf("edge %+v; want %+v", *res.Edge, want)
			}
			if res.Method != http.MethodGet || res.Path != "/v1/tickets/PA-7" || res.Server != cl.Server() {
				t.Fatalf("the answer names %s %s at %s", res.Method, res.Path, res.Server)
			}
		})
	}
	for _, status := range []int{401, 403, 404, 429, 502, 503} {
		p := problem.New(problem.CodeNotFound, "x", "")
		p.Status = status
		cl, _, _ := newClient(t, Options{MaxAttempts: 1}, problemAnswer(p))
		if res := get(t, cl); res.Edge != nil || res.Problem == nil {
			t.Errorf("a problem document with %d: edge %+v, problem %v; want no edge", status, res.Edge, res.Problem)
		}
	}
	if res := get(t, mustClient(t, okAnswer(`{}`))); res.Edge != nil {
		t.Errorf("a success has an edge: %+v", res.Edge)
	}
	jsonUTF8 := answer{status: 201, body: `{}`, header: map[string]string{"Content-Type": "application/json; charset=utf-8"}}
	if res := get(t, mustClient(t, jsonUTF8)); res.Edge != nil || !res.OK() || res.Err() != nil {
		t.Errorf("a success in application/json with a charset: edge %+v, OK %v, Err %v; want Baton's success", res.Edge, res.OK(), res.Err())
	}
}

// TestEdge2xxNotJSON: a 2xx answer that is not application/json, such as
// the page of a proxy that inspects https, or of whatever a misrouted
// tunnel passes /v1/ to, is not Baton's success: it gets an EdgeOther, OK
// is false, Err is an *EdgeError that quotes nothing of the page, Decode
// refuses it, and it is not retried. Guard client_edge_2xx.
func TestEdge2xxNotJSON(t *testing.T) {
	for name, a := range map[string]answer{
		"an HTML 200 through Cloudflare": page(200),
		"a plain-text 200":               {status: 200, body: `{"session":{"id":"s_x"}}`, header: map[string]string{"Content-Type": "text/plain"}},
		"a 200 with no type":             {status: 200, body: "<html>proxy</html>"},
		"a 201 problem document":         {status: 201, body: `{"code":"busy"}`, header: map[string]string{"Content-Type": "application/problem+json"}},
	} {
		t.Run(name, func(t *testing.T) {
			c, f, _ := newClient(t, Options{}, a, okAnswer(`{}`))
			res := get(t, c)
			if res.Edge == nil || res.Edge.Kind != EdgeOther || res.OK() || res.Problem != nil {
				t.Fatalf("edge %+v, OK %v, problem %v; want an EdgeOther that is not OK", res.Edge, res.OK(), res.Problem)
			}
			if f.requests() != 1 || res.Attempts != 1 {
				t.Fatalf("%d requests; want one, not retried", f.requests())
			}
			err := res.Err()
			var ee *EdgeError
			if !errors.As(err, &ee) || ee.Status != a.status || strings.Contains(err.Error(), "html") || strings.Contains(err.Error(), "session") {
				t.Fatalf("Err() = %v; want an EdgeError quoting nothing of the page", err)
			}
			if _, err := Decode[map[string]any](res); !errors.As(err, &ee) {
				t.Fatalf("Decode = %v; want the EdgeError", err)
			}
		})
	}
	c, _, _ := newClient(t, Options{MaxAttempts: 1}, page(200))
	if err, want := get(t, c).Err(), "GET /v1/tickets/PA-7: 200 OK through Cloudflare, not an answer of Baton's API, Cf-Ray 8c1f2a3b4c5d6e7f-AMS"; err == nil || err.Error() != want {
		t.Fatalf("Err() = %v; want %q", err, want)
	}
}

func mustClient(t *testing.T, answers ...answer) *Client {
	c, _, _ := newClient(t, Options{}, answers...)
	return c
}

// TestEdgeErrorsRetried: a proxy's error page on a read is retried within
// the client's limits, after its Retry-After, or ten times EdgeDelay for a
// 429, or EdgeDelay doubling (plan section 5). Guard client_edge_retry.
func TestEdgeErrorsRetried(t *testing.T) {
	for _, status := range []int{502, 520, 530} {
		c, f, waits := newClient(t, Options{}, page(status), okAnswer(`{"ok":true}`))
		res := get(t, c)
		if res.Status != 200 || res.Attempts != 2 || f.requests() != 2 {
			t.Errorf("%d then 200: status %d after %d attempts (%d requests); want 200 after 2", status, res.Status, res.Attempts, f.requests())
		}
		if fmt.Sprint(*waits) != fmt.Sprint([]time.Duration{time.Second}) {
			t.Errorf("%d: waited %v; want the default first wait of 1s", status, *waits)
		}
	}

	// Four in a row spend the attempts; the last page is the answer.
	c, f, waits := newClient(t, Options{EdgeDelay: 3 * time.Millisecond}, page(502))
	res := get(t, c)
	if res.Status != 502 || res.Attempts != 4 || f.requests() != 4 || res.Edge == nil || !res.EdgeRetryable {
		t.Fatalf("four 502s: status %d after %d attempts (%d requests), edge %+v, retryable %v; want the 502 after 4, retryable",
			res.Status, res.Attempts, f.requests(), res.Edge, res.EdgeRetryable)
	}
	if want := []time.Duration{3 * time.Millisecond, 6 * time.Millisecond, 12 * time.Millisecond}; fmt.Sprint(*waits) != fmt.Sprint(want) {
		t.Fatalf("waited %v; want EdgeDelay doubling: %v", *waits, want)
	}

	// A 429 page waits its Retry-After, or ten times EdgeDelay.
	c, _, waits = newClient(t, Options{}, page(429, "Retry-After", "1"), okAnswer(`{}`))
	if res := get(t, c); res.Status != 200 || fmt.Sprint(*waits) != fmt.Sprint([]time.Duration{time.Second}) {
		t.Fatalf("a 429 page with Retry-After 1: %d after waits %v; want 200 after 1s", res.Status, *waits)
	}
	c, _, waits = newClient(t, Options{EdgeDelay: 5 * time.Millisecond}, page(429), okAnswer(`{}`))
	if res := get(t, c); res.Status != 200 || fmt.Sprint(*waits) != fmt.Sprint([]time.Duration{50 * time.Millisecond}) {
		t.Fatalf("a 429 page: %d after waits %v; want 200 after 50ms", res.Status, *waits)
	}

	// Retry-After as an HTTP date (RFC 9110): one already past is no wait,
	// and one too far ahead passes the budget.
	past := time.Now().Add(-time.Hour).UTC().Format(http.TimeFormat)
	c, _, waits = newClient(t, Options{}, page(429, "Retry-After", past), okAnswer(`{}`))
	if res := get(t, c); res.Status != 200 || fmt.Sprint(*waits) != fmt.Sprint([]time.Duration{0}) {
		t.Fatalf("a 429 page with a Retry-After date past: %d after waits %v; want 200 after no wait", res.Status, *waits)
	}
	soon := time.Now().Add(3 * time.Second).UTC().Format(http.TimeFormat)
	c, _, waits = newClient(t, Options{}, page(503, "Retry-After", soon), okAnswer(`{}`))
	if res := get(t, c); res.Status != 200 || len(*waits) != 1 || (*waits)[0] <= time.Second || (*waits)[0] > 3*time.Second {
		t.Fatalf("a 503 page with a Retry-After date 3s ahead: %d after waits %v; want 200 after a wait over 1s and at most 3s", res.Status, *waits)
	}
	far := time.Now().Add(24 * time.Hour).UTC().Format(http.TimeFormat)
	c, f, waits = newClient(t, Options{}, page(429, "Retry-After", far), okAnswer(`{}`))
	if res := get(t, c); res.Status != 429 || f.requests() != 1 || len(*waits) != 0 || !strings.Contains(res.NotRetried, "retry budget") {
		t.Fatalf("a 429 page with a Retry-After date a day ahead: %d after %d requests, waits %v, %q; want it at once, saying why", res.Status, f.requests(), *waits, res.NotRetried)
	}

	// A page whose wait would pass the retry budget is the answer at once.
	c, f, _ = newClient(t, Options{}, page(503, "Retry-After", "40"), okAnswer(`{}`))
	if res := get(t, c); res.Status != 503 || f.requests() != 1 || res.NotRetried == "" {
		t.Fatalf("a 503 page asking 40s: %d after %d requests, %q; want it at once, saying why", res.Status, f.requests(), res.NotRetried)
	}
	// So is one whose Retry-After is too large for a time.Duration, or for
	// any integer: it never wraps into a wait that is retried at once.
	for _, ra := range []string{"9223372037", "99999999999999", "99999999999999999999999"} {
		c, f, waits := newClient(t, Options{}, page(429, "Retry-After", ra), okAnswer(`{}`))
		if res := get(t, c); res.Status != 429 || f.requests() != 1 || len(*waits) != 0 || !strings.Contains(res.NotRetried, "retry budget") {
			t.Fatalf("a 429 page asking %ss: %d after %d requests, waits %v, %q; want it at once, saying why", ra, res.Status, f.requests(), *waits, res.NotRetried)
		}
	}
	// Nor does such a wait, added to one already made, wrap the budget.
	c, f, waits = newClient(t, Options{}, page(502), page(429, "Retry-After", "9223372036"), okAnswer(`{}`))
	if res := get(t, c); res.Status != 429 || f.requests() != 2 || fmt.Sprint(*waits) != fmt.Sprint([]time.Duration{time.Second}) || res.NotRetried == "" {
		t.Fatalf("a 502, then a 429 page asking 9223372036s: %d after %d requests, waits %v, %q; want the 429 after one wait, saying why", res.Status, f.requests(), *waits, res.NotRetried)
	}

	// A sign-in or a refusal is not an error page, and is not retried.
	for _, a := range []answer{page(401), page(403), page(302, "Location", "https://team.cloudflareaccess.com/cdn-cgi/access/login/x")} {
		c, f, _ := newClient(t, Options{}, a, okAnswer(`{}`))
		if res := get(t, c); res.Status != a.status || f.requests() != 1 {
			t.Errorf("%d: status %d after %d requests; want no retry", a.status, res.Status, f.requests())
		}
	}
}

// TestEdgeErrorOnUnkeyedWriteNotRetried: a write without an idempotency
// key is sent once whatever page answers it, since it may have taken
// effect before the page; a keyed one is retried, since Baton applies it
// once (plan section 5). Guard client_edge_unkeyed_write.
func TestEdgeErrorOnUnkeyedWriteNotRetried(t *testing.T) {
	for _, c := range []struct {
		method, body string
		retried      bool
	}{
		{http.MethodPost, `{"title":"x"}`, false},
		{http.MethodPatch, `{"expected_version":3,"title":"x"}`, false},
		{http.MethodDelete, ``, false},
		{http.MethodPost, `{"idempotency_key":"","body":"x"}`, false},
		{http.MethodPost, `{"idempotency_key":7}`, false},
		{http.MethodPost, `{"nested":{"idempotency_key":"k1"}}`, false},
		{http.MethodPost, `{"Idempotency_Key":"k1"}`, false},
		{http.MethodPost, `not json`, false},
		{http.MethodPost, `{"idempotency_key":"k1","body":"x"}`, true},
		{http.MethodPatch, `{"idempotency_key":"k2"}`, true},
	} {
		cl, f, _ := newClient(t, Options{}, page(502), okAnswer(`{}`))
		req := Request{Method: c.method, Path: "/v1/tickets/PA-7/entries"}
		if c.body != "" {
			req.Body = []byte(c.body)
		}
		res, err := cl.Do(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		want := 1
		if c.retried {
			want = 2
		}
		if f.requests() != want || res.EdgeRetryable != c.retried {
			t.Errorf("%s %s: %d requests, retryable %v; want %d, %v", c.method, c.body, f.requests(), res.EdgeRetryable, want, c.retried)
		}
	}
}

// TestEdge524OnLongPollNotRetried: Cloudflare's 524 on a long-poll means
// it cut the wait at its time limit, and would cut the same wait again; a
// 524 on any other read is retried (plan section 5). Guard
// client_edge_poll_524.
func TestEdge524OnLongPollNotRetried(t *testing.T) {
	c, f, _ := newClient(t, Options{}, page(524), okAnswer(`{}`))
	res, err := c.Do(context.Background(), Request{Method: http.MethodGet, Path: "/v1/workspaces/PA/events", Query: url.Values{"wait": {"30"}}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != 524 || f.requests() != 1 || res.EdgeRetryable {
		t.Fatalf("a 524 on a long-poll: %d after %d requests, retryable %v; want it once, not retryable", res.Status, f.requests(), res.EdgeRetryable)
	}
	c, f, _ = newClient(t, Options{}, page(524), okAnswer(`{}`))
	res, err = c.Do(context.Background(), Request{Method: http.MethodGet, Path: "/v1/workspaces/PA/events", Query: url.Values{"wait": {"0"}}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != 200 || f.requests() != 2 {
		t.Fatalf("a 524 on a read that does not wait: %d after %d requests; want it retried", res.Status, f.requests())
	}
}
