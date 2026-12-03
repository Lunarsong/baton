package apitest_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/netip"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/cli"
	"baton/internal/config"
	"baton/internal/edgetest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// Obviously fake values: never a real token.
const (
	e2eID     = "fake-id-for-tests.access"
	e2eSecret = "fake-secret-for-tests-not-a-token-0000"
)

// lockedBuffer is a log the server writes from several goroutines.
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// cliRun is one command line's outcome.
type cliRun struct {
	code           int
	stdout, stderr string
	took           time.Duration
}

// TestAgentThroughAccessProxy runs the hosting step end to end (plan
// section 11): a real server, configured as the owner's is behind
// Cloudflare (public URL https://baton.example.org, 127.0.0.1/32 named as
// the trusted proxy, cf-connecting-ip, and a long-poll cap of 2 s), with
// internal/edgetest's fake of Cloudflare and Access in front, and the CLI
// in process with its own configuration directory. The token is stored
// from standard input; enroll, session start and calls pass the fake
// Access with both headers right on every request; the session's address
// is CF-Connecting-IP's, not a later X-Forwarded-For hop; a long-poll ends
// at the cap; error pages are retried on reads and keyed writes and not on
// a write without a key, whose change lands once; a 524 on a long-poll is
// not retried; Access's sign-in and its block list are reported plainly;
// and the fake secret appears in no output and in no line of the server's
// log.
func TestAgentThroughAccessProxy(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		serverLog := &lockedBuffer{}
		w := apitest.New(t, engine, apitest.WithLog(serverLog), apitest.WithConfig(func(c *config.Config) {
			c.PublicURL = "https://baton.example.org"
			c.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}
			c.TrustedProxiesExplicit = true
			c.TrustedProxyHeader = config.HeaderCFConnectingIP
			c.MaxPollWait = 2
		}))
		p, err := edgetest.Start(edgetest.Options{Upstream: w.URL, ClientID: e2eID, ClientSecret: e2eSecret,
			ClientAddr: "198.51.100.7", ExtraHop: "203.0.113.9"})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(p.Close)
		ca := filepath.Join(t.TempDir(), "ca.pem")
		if err := p.WriteCA(ca); err != nil {
			t.Fatal(err)
		}

		var outputs []string
		baton := func(cfg, stdin string, args ...string) cliRun {
			t.Helper()
			var out, errb bytes.Buffer
			root := cli.NewRoot(&out, &errb)
			root.SetIn(strings.NewReader(stdin))
			root.SetArgs(append([]string{"--config-dir", cfg}, args...))
			start := time.Now()
			code := 0
			if err := root.ExecuteContext(context.Background()); err != nil {
				fmt.Fprintln(&errb, "baton:", err)
				code = cli.ExitCode(err)
			}
			r := cliRun{code: code, stdout: out.String(), stderr: errb.String(), took: time.Since(start)}
			outputs = append(outputs, r.stdout, r.stderr)
			return r
		}
		must := func(cfg, stdin string, args ...string) cliRun {
			t.Helper()
			r := baton(cfg, stdin, args...)
			if r.code != 0 {
				t.Fatalf("baton %s: exit %d\nstdout: %s\nstderr: %s", strings.Join(args, " "), r.code, r.stdout, r.stderr)
			}
			return r
		}
		allRight := func(what string, from int) {
			t.Helper()
			for _, e := range p.Log()[from:] {
				if !e.TokenRight {
					t.Fatalf("%s: %s %s reached the proxy without the token's two headers right", what, e.Method, e.Path)
				}
			}
		}

		// 1. An agent, and a connection for this host, with its code.
		w.Agent("impl-1", "box-a", "implementer")
		var added api.ConnectionAddOut
		w.Lead().Call("connection.add", apitest.P{"handle": "impl-1"}, map[string]any{"host_label": "box-w", "workspaces": []string{apitest.PA},
			"scopes": []string{"read", "write"}, "responsible": apitest.LeadHandle}).WantStatus(t, http.StatusCreated).JSON(t, &added)

		// 2. The token, from standard input, in the dashboard's form.
		cfg := filepath.Join(t.TempDir(), "baton")
		must(cfg, "CF-Access-Client-Id: "+e2eID+"\r\nCF-Access-Client-Secret: "+e2eSecret+"\r\n", "cf-access", "set", "--server", p.URL)

		// 3. Enrolment and a session through the proxy; the session's
		// address is CF-Connecting-IP's.
		from := len(p.Log())
		must(cfg, "", "enroll", "--server", p.URL, "--code", added.EnrolmentCode, "--host-label", "box-w", "--ca-file", ca)
		var started struct {
			Session api.SessionView `json:"session"`
		}
		if err := json.Unmarshal([]byte(must(cfg, "", "session", "start", "--role", "PA=implementer").stdout), &started); err != nil {
			t.Fatal(err)
		}
		allRight("enroll and session start", from)
		var addr string
		if err := w.Store().R.QueryRowContext(context.Background(), "SELECT address FROM session WHERE id = ?", started.Session.ID).Scan(&addr); err != nil {
			t.Fatal(err)
		}
		if addr != "198.51.100.7" {
			t.Fatalf("the session's address is %q; want CF-Connecting-IP's 198.51.100.7, not X-Forwarded-For's last hop", addr)
		}

		// 4. Reads, a keyed write, and a long-poll the cap ends.
		from = len(p.Log())
		must(cfg, "", "call", "ticket.list", "ws=PA")
		var created struct {
			Ticket api.TicketRef `json:"ticket"`
		}
		r := must(cfg, "", "call", "ticket.create", "ws=PA", "--body", `{"idempotency_key":"PA:access:ticket","title":"Through the fake edge"}`)
		if err := json.Unmarshal([]byte(r.stdout), &created); err != nil || created.Ticket.Key == "" {
			t.Fatalf("ticket.create printed %s (%v)", r.stdout, err)
		}
		key := created.Ticket.Key
		must(cfg, "", "call", "entry.append", "key="+key, "--body", `{"idempotency_key":"PA:access:note:1","type":"note","body":"Through the fake edge."}`)
		head := func() int64 {
			var page api.EventReadOut
			if err := json.Unmarshal([]byte(must(cfg, "", "call", "event.read", "ws=PA", "limit=1").stdout), &page); err != nil {
				t.Fatal(err)
			}
			return page.HeadSeq
		}
		var page api.EventReadOut
		r = must(cfg, "", "call", "event.read", "ws=PA", fmt.Sprintf("after=%d", head()), "wait=30")
		if err := json.Unmarshal([]byte(r.stdout), &page); err != nil || len(page.Events) != 0 || r.took < time.Second || r.took > 10*time.Second {
			t.Fatalf("a long-poll with wait=30 under a 2 s cap: %d events after %s (%v)", len(page.Events), r.took, err)
		}
		allRight("the calls", from)

		// 5. Error pages.
		entries := func() int {
			var n int
			if err := w.Store().R.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM event WHERE workspace_id = ? AND type = 'entry.appended'",
				w.WS(apitest.PA)).Scan(&n); err != nil {
				t.Fatal(err)
			}
			return n
		}
		p.Fail(502, 1, edgetest.Before)
		if r := must(cfg, "", "call", "ticket.get", "key="+key); !strings.Contains(r.stdout, key) {
			t.Fatalf("a read after one 502 page: %s", r.stdout)
		}
		p.Fail(502, 4, edgetest.Before)
		if r := baton(cfg, "", "call", "ticket.get", "key="+key); r.code != cli.ExitRetryable || !strings.Contains(r.stderr, "after 4 attempts") || r.stdout != "" {
			t.Fatalf("four 502 pages on a read: exit %d: %s %s", r.code, r.stdout, r.stderr)
		}
		before := entries()
		p.Fail(520, 1, edgetest.After)
		must(cfg, "", "call", "entry.append", "key="+key, "--body", `{"idempotency_key":"PA:access:note:2","type":"note","body":"Once, though answered twice."}`)
		if n := entries(); n != before+1 {
			t.Fatalf("a keyed write retried after a 520 page that followed Baton's answer: %d entry.appended events; want %d", n, before+1)
		}
		version := func() int64 {
			var s struct {
				Summary struct {
					Version int64 `json:"version"`
				} `json:"summary"`
			}
			if err := json.Unmarshal([]byte(must(cfg, "", "call", "summary.get", "key="+key).stdout), &s); err != nil {
				t.Fatal(err)
			}
			return s.Summary.Version
		}
		v := version()
		p.Fail(520, 1, edgetest.After)
		from = len(p.Log())
		r = baton(cfg, "", "call", "summary.update", "key="+key, "--body", fmt.Sprintf(`{"expected_version":%d,"notes":"Changed once."}`, v))
		if r.code != cli.ExitFailure || !strings.Contains(r.stderr, "Whether it took effect is unknown, so it was not sent again") {
			t.Fatalf("a write without a key after a 520 page: exit %d: %s", r.code, r.stderr)
		}
		if n := len(p.Log()) - from; n != 1 {
			t.Fatalf("a write without a key was sent %d times; want once", n)
		}
		if now := version(); now != v+1 {
			t.Fatalf("the summary's version is %d; want %d, moved by exactly one", now, v+1)
		}

		// 6. A long-poll Cloudflare cuts at its time limit: a 524, not
		// retried.
		after := fmt.Sprintf("after=%d", head())
		p.SetCut(time.Second)
		from = len(p.Log())
		r = baton(cfg, "", "call", "event.read", "ws=PA", after, "wait=5")
		p.SetCut(0)
		if r.code != cli.ExitFailure || !strings.Contains(r.stderr, "Cloudflare cut the long-poll") || !strings.Contains(r.stderr, "--max-poll-wait 90") {
			t.Fatalf("a long-poll cut at 1 s: exit %d: %s", r.code, r.stderr)
		}
		if log := p.Log()[from:]; len(log) != 1 || log[0].Answer != "cut" {
			t.Fatalf("a cut long-poll reached the proxy as %+v; want once, cut", log)
		}

		// 7. Refusals.
		must(cfg, "", "cf-access", "remove")
		if r := baton(cfg, "", "call", "ticket.list", "ws=PA"); r.code != cli.ExitAuth ||
			!strings.Contains(r.stderr, "Fix: no Cloudflare Access service token is stored in "+cfg) {
			t.Fatalf("a call with no token stored: exit %d: %s", r.code, r.stderr)
		}
		must(cfg, e2eID+"\nfake-secret-for-tests-wrong-0000\n", "cf-access", "set", "--server", p.URL)
		if r := baton(cfg, "", "call", "ticket.list", "ws=PA"); r.code != cli.ExitAuth ||
			!strings.Contains(r.stderr, "may be wrong, expired or revoked, or not named in the API hostname's policy") {
			t.Fatalf("a call with a wrong secret: exit %d: %s", r.code, r.stderr)
		}
		other := filepath.Join(t.TempDir(), "baton")
		must(other, "CF-Access-Client-Id: "+e2eID+"\nCF-Access-Client-Secret: "+e2eSecret+"\n", "cf-access", "set", "--server", p.URL)
		if r := baton(other, "", "enroll", "--request", "--server", p.URL, "--ca-file", ca, "--host-label", "box-x", "--agent", "impl-1", "--role", "PA=implementer"); r.code != cli.ExitRefused ||
			!strings.Contains(r.stderr, "refused POST /v1/enrolment-requests at "+p.URL) || !strings.Contains(r.stderr, "Fix: enrol with baton enroll --code") {
			t.Fatalf("enroll --request through the API hostname: exit %d: %s", r.code, r.stderr)
		}

		// 8. The secret appears in no output and no line of the server's
		// log.
		for _, o := range append(outputs, serverLog.String()) {
			if strings.Contains(o, e2eSecret) {
				t.Fatalf("the secret was shown: %s", o)
			}
		}
	})
}
