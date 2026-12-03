package httpapi_test

import (
	"bytes"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"baton/internal/httpapi"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/testenv"
)

// lockedBuffer is a log the server writes while the test reads it.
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

// TestSlowRequestLine: a request that runs past the threshold writes one
// line to the server's log, with its operation, status, duration and
// workspace key, the caller's kind and its reads' wait for a reader
// connection, and no id, path or text; a fast one writes none, and so does
// a read that waits by design (R212 item 4, hotfix 46b). The kind is
// person for a web session, agent for an agent's session or connection
// token, cli for a person's CLI session and anonymous with no credential.
func TestSlowRequestLine(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		defer httpapi.SetSlowAfter(80 * time.Millisecond)()
		var log lockedBuffer
		w := newWorld(t, engine, withLogger(slog.New(slog.NewTextHandler(&log, nil))), withAnswer(func(s *registry.Spec) error {
			if s.Name == "config.get" || s.Name == "event.read" || s.Name == "event.list" || s.Name == "auth.login" {
				time.Sleep(200 * time.Millisecond)
			}
			return nil
		}))
		lines := func() []string {
			var out []string
			for _, l := range strings.Split(log.String(), "\n") {
				if strings.Contains(l, "slow request") {
					out = append(out, l)
				}
			}
			return out
		}
		// The line is written once the reply is sent: wait for it a little.
		settle := func(want int) []string {
			for end := time.Now().Add(2 * time.Second); len(lines()) < want && time.Now().Before(end); {
				time.Sleep(10 * time.Millisecond)
			}
			time.Sleep(50 * time.Millisecond)
			return lines()
		}

		w.do(req{method: "GET", path: "/v1/workspaces/PA", cookie: webLead})
		if got := settle(0); len(got) != 0 {
			t.Fatalf("a fast request wrote %q", got)
		}
		w.do(req{method: "GET", path: "/v1/workspaces/PA/events?after=0&wait=5", cookie: webLead})
		if got := settle(0); len(got) != 0 {
			t.Fatalf("a read that waits by design wrote %q", got)
		}
		// event.list's wait defaults to 60: left out, the read still waits.
		if r := w.do(req{method: "GET", path: "/v1/events", cookie: webLead}); r.status != 200 {
			t.Fatalf("event.list answered %d", r.status)
		}
		if got := settle(0); len(got) != 0 {
			t.Fatalf("event.list with its default wait wrote %q", got)
		}
		r := w.do(req{method: "GET", path: "/v1/workspaces/PA/config", cookie: webLead})
		got := settle(1)
		if len(got) != 1 {
			t.Fatalf("a slow request (status %d) wrote %d lines: %q", r.status, len(got), got)
		}
		line := got[0]
		for _, want := range []string{"op=config.get", "status=200", "workspace=PA", "ms=", " caller=person ", "pool_ms="} {
			if !strings.Contains(line, want) {
				t.Errorf("the line %q lacks %s", line, want)
			}
		}
		for _, not := range []string{"/v1/", "config\"", webLead, "lead"} {
			if strings.Contains(line, not) {
				t.Errorf("the line %q holds %q", line, not)
			}
		}
		login := map[string]any{"handle": "lead", "password": "correct horse battery staple"}
		for i, c := range []struct {
			r    req
			kind string
		}{
			{req{method: "GET", path: "/v1/workspaces/PA/config", bearer: sessImpl}, "agent"},
			{req{method: "GET", path: "/v1/workspaces/PA/config", bearer: connectionImpl}, "agent"},
			{req{method: "GET", path: "/v1/workspaces/PA/config", bearer: cliLead}, "cli"},
			{req{method: "POST", path: "/v1/auth/login", body: login, header: map[string]string{"Origin": w.url}}, "anonymous"},
		} {
			r := w.do(c.r)
			got := settle(2 + i)
			if len(got) != 2+i || !strings.Contains(got[1+i], " caller="+c.kind+" pool_ms=") {
				t.Errorf("a slow request (status %d) as %s wrote %q", r.status, c.kind, got)
			}
		}
	})
}
