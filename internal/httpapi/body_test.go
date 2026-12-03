package httpapi_test

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"baton/internal/httpapi"
	"baton/internal/store"
)

// TestSlowBodyCut: a request body that arrives slowly is cut once
// httpapi.BodyTimeout has passed since its headers, with 400 and the
// connection closed, before any credential is checked; an anonymous
// client cannot hold a connection open by sending a byte at a time
// (guard body_timeout; finding security-no-body-timeout). The deadline is
// per request, so it is not the server's ReadTimeout, which would also cut
// a long-poll. The behaviour does not depend on the engine.
func TestSlowBodyCut(t *testing.T) {
	old := httpapi.BodyTimeout
	httpapi.BodyTimeout = 300 * time.Millisecond
	t.Cleanup(func() { httpapi.BodyTimeout = old })
	w := newWorld(t, store.SQLite)
	host := strings.TrimPrefix(w.url, "http://")
	conn, err := net.Dial("tcp", host)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	start := time.Now()
	head := "POST /v1/auth/login HTTP/1.1\r\nHost: " + host + "\r\nOrigin: " + w.url + "\r\nContent-Type: application/json\r\nContent-Length: 100000\r\n\r\n{"
	if _, err := io.WriteString(conn, head); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	res, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatalf("no answer to a body that stopped arriving, after %s: %v", time.Since(start).Round(time.Millisecond), err)
	}
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusBadRequest || !strings.Contains(string(body), "did not arrive") {
		t.Errorf("%d %s", res.StatusCode, body)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("cut after %s; the body time-out is %s", d, httpapi.BodyTimeout)
	}
}
