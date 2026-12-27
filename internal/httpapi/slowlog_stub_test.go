package httpapi

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"baton/internal/registry"
)

// TestSlowLineWaitsByDesign: with stub operations, a slow read whose
// operation declares a wait with a default above 0 writes no line when the
// request leaves wait out, and neither does a slow event-stream answer; a
// slow request with wait=0, or with a wait its operation does not declare,
// writes one (R212 item 4).
func TestSlowLineWaitsByDesign(t *testing.T) {
	defer SetSlowAfter(20 * time.Millisecond)()
	type waitsIn struct {
		Wait int `query:"wait" minimum:"0" maximum:"600" default:"30"`
	}
	type embedsIn struct {
		waitsIn
		Limit int `query:"limit"`
	}
	type plainIn struct {
		Limit int `query:"limit"`
	}
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, nil))
	stub := func(spec *registry.Spec, stream bool) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			note(r.Context(), spec, "PA")
			if stream {
				w.Header().Set("Content-Type", "text/event-stream")
				w.WriteHeader(http.StatusOK)
				w.(http.Flusher).Flush()
			}
			time.Sleep(60 * time.Millisecond)
			_, _ = w.Write([]byte("{}"))
		})
	}
	waitsOp := registry.Spec{Name: "stub.waits", In: waitsIn{}}
	for _, c := range []struct {
		name   string
		spec   registry.Spec
		stream bool
		query  string
		line   bool
	}{
		{"wait left out, its default above 0", waitsOp, false, "", false},
		{"wait left out, declared in an embedded struct", registry.Spec{Name: "stub.embeds", In: &embedsIn{}}, false, "", false},
		{"wait=5", waitsOp, false, "wait=5", false},
		{"wait=0", waitsOp, false, "wait=0", true},
		{"a wait the operation does not declare", registry.Spec{Name: "stub.plain", In: plainIn{}}, false, "wait=5", true},
		{"an event stream", registry.Spec{Name: "stub.stream", In: plainIn{}}, true, "", false},
		{"neither", registry.Spec{Name: "stub.plain", In: plainIn{}}, false, "", true},
	} {
		buf.Reset()
		spec := c.spec
		slowLog(log, stub(&spec, c.stream)).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/v1/stub?"+c.query, nil))
		if got := strings.Contains(buf.String(), `msg="slow request" op=`+c.spec.Name+" "); got != c.line {
			t.Errorf("%s: wrote a line %v, want %v: %q", c.name, got, c.line, buf.String())
		}
	}
}

// A slow request whose caller left before it was answered, as one that
// closes a long read, says 499, never the 200 it did not get.
func TestSlowLineCallerLeft(t *testing.T) {
	defer SetSlowAfter(20 * time.Millisecond)()
	var buf bytes.Buffer
	spec := &registry.Spec{Name: "stub.left"}
	h := slowLog(slog.New(slog.NewTextHandler(&buf, nil)), http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		note(r.Context(), spec, "PA")
		<-r.Context().Done()
	}))
	ctx, leave := context.WithTimeout(context.Background(), 60*time.Millisecond)
	defer leave()
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/v1/stub", nil).WithContext(ctx))
	if !strings.Contains(buf.String(), "op=stub.left status=499 ") {
		t.Errorf("a slow request whose caller left wrote %q, want status=499", buf.String())
	}
}

// A slow needs.get says which of its reads it was, the whole Dashboard's, the
// counts' or one section's, and nothing a caller wrote; no other operation's
// line has the three.
func TestSlowLineNeedsAsk(t *testing.T) {
	defer SetSlowAfter(time.Millisecond)()
	for _, c := range []struct{ op, query, want string }{
		{"needs.get", "", ` pool_ms=0 fields="" section="" limit=0`},
		{"needs.get", "fields=counts", ` pool_ms=0 fields=counts section="" limit=0`},
		{"needs.get", "section=check&limit=50&workspace=PA", ` pool_ms=0 fields="" section=check limit=50`},
		{"needs.get", "fields=words&section=of,theirs&limit=mine", ` pool_ms=0 fields="" section="" limit=0`},
		{"stub.other", "fields=counts&section=check&limit=50", " pool_ms=0"},
	} {
		var buf bytes.Buffer
		slowLog(slog.New(slog.NewTextHandler(&buf, nil)), http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			note(r.Context(), &registry.Spec{Name: c.op}, "PA")
			time.Sleep(5 * time.Millisecond)
		})).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/v1/stub?"+c.query, nil))
		if got := usedPart.ReplaceAllString(strings.TrimSpace(buf.String()), ""); !strings.Contains(got, "op="+c.op+" ") || !strings.HasSuffix(got, c.want) {
			t.Errorf("%s?%s wrote %q, want it to end with %q", c.op, c.query, got, c.want)
		}
	}
}

// usedPart is what a slow line says the server used.
var usedPart = regexp.MustCompile(` cpu_ms=(\d+) disk_pages=(\d+)`)

// A slow line tells a request the server computed from one that waited: its
// cpu_ms is the processor time used while it ran, and no more.
func TestSlowLineUsed(t *testing.T) {
	if _, ok := readUsage(); !ok {
		t.Skip("this system does not say what a process used")
	}
	defer SetSlowAfter(time.Millisecond)()
	const busy = 60 * time.Millisecond
	cpuOf := func(run func()) (cpu, ms int) {
		t.Helper()
		var buf bytes.Buffer
		slowLog(slog.New(slog.NewTextHandler(&buf, nil)), http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			note(r.Context(), &registry.Spec{Name: "stub.read"}, "PA")
			run()
		})).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/v1/stub", nil))
		used := usedPart.FindStringSubmatch(buf.String())
		took := regexp.MustCompile(` ms=(\d+)`).FindStringSubmatch(buf.String())
		if used == nil || took == nil {
			t.Fatalf("the line %q lacks what the server used", buf.String())
		}
		cpu, _ = strconv.Atoi(used[1])
		ms, _ = strconv.Atoi(took[1])
		return cpu, ms
	}
	compute := func() {
		for from, _ := readUsage(); ; {
			if now, _ := readUsage(); now.cpu-from.cpu >= busy {
				return
			}
		}
	}
	for range 4 {
		compute() // what ran before a request is not the request's
	}
	if cpu, _ := cpuOf(compute); cpu < int(busy.Milliseconds()) {
		t.Errorf("a request that computed for %v says cpu_ms=%d", busy, cpu)
	}
	if cpu, ms := cpuOf(func() { time.Sleep(5 * busy) }); cpu >= ms/2 {
		t.Errorf("a request that waited %d ms says cpu_ms=%d", ms, cpu)
	}
}
