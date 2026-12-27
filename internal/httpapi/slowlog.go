package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/registry"
)

// slowAfter is how long a request runs before the server's log notes it
// (R212 item 4).
var slowAfter = 500 * time.Millisecond

// slowNote is what the handler learns of a request for the slow-request
// line: its operation, the workspace it names and the operation's wait,
// and what core notes of it: the caller's kind and how long its reads
// waited for a reader connection.
type slowNote struct {
	op, ws string
	wait   waitParam
	req    core.RequestNote
}

type slowNoteKey struct{}

// waitParam is an operation's declared wait query parameter: whether it
// has one, and its schema default.
type waitParam struct {
	declared bool
	def      float64
}

// waitParams keeps each input type's waitParam, read once.
var waitParams sync.Map

// declaredWait finds the wait query parameter an operation's input
// declares, in the input or a struct it embeds.
func declaredWait(in any) waitParam {
	t := reflect.TypeOf(in)
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil || t.Kind() != reflect.Struct {
		return waitParam{}
	}
	if p, ok := waitParams.Load(t); ok {
		return p.(waitParam)
	}
	p := findWait(t)
	waitParams.Store(t, p)
	return p
}

func findWait(t reflect.Type) waitParam {
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if name, _, _ := strings.Cut(f.Tag.Get("query"), ","); name == "wait" {
			def, _ := strconv.ParseFloat(f.Tag.Get("default"), 64)
			return waitParam{declared: true, def: def}
		}
		ft := f.Type
		for ft.Kind() == reflect.Pointer {
			ft = ft.Elem()
		}
		if f.Anonymous && ft.Kind() == reflect.Struct {
			if p := findWait(ft); p.declared {
				return p
			}
		}
	}
	return waitParam{}
}

// noteRequest tells the slow-request line which operation ran and which
// workspace its path names, "" when it names none.
func noteRequest(ctx context.Context, hc huma.Context, spec *registry.Spec) {
	if ctx.Value(slowNoteKey{}) == nil {
		return
	}
	var ws string
	switch v := hc.Param(spec.Stream.Param); spec.Stream.Kind {
	case registry.StreamWorkspace:
		ws = v
	case registry.StreamTicket:
		ws, _, _ = core.SplitTicketKey(v)
	case registry.StreamDecision:
		ws, _, _ = core.SplitDecisionKey(v)
	case registry.StreamProposal:
		ws, _, _ = core.SplitProposalKey(v)
	}
	note(ctx, spec, ws)
}

// note records an operation and its workspace key on the request's
// slow-request note; a workspace that is not key-shaped is left out.
func note(ctx context.Context, spec *registry.Spec, ws string) {
	n, _ := ctx.Value(slowNoteKey{}).(*slowNote)
	if n == nil {
		return
	}
	n.op = spec.Name
	n.wait = declaredWait(spec.In)
	if keyShaped(ws) {
		n.ws = ws
	}
}

// keyShaped reports whether s looks like a workspace key: up to ten
// capital letters and digits, a letter first. Anything else is left out of
// the log.
func keyShaped(s string) bool {
	if s == "" || len(s) > 10 || s[0] < 'A' || s[0] > 'Z' {
		return false
	}
	for _, c := range s {
		if (c < 'A' || c > 'Z') && (c < '0' || c > '9') {
			return false
		}
	}
	return true
}

// statusCallerLeft is the slow line's status for a request whose caller left
// before it was answered: no answer has it.
const statusCallerLeft = 499

// usage is what the server's process has used since it started (readUsage).
type usage struct {
	cpu       time.Duration
	diskPages int64
}

// slowLog writes one line to the server's log for each request that runs
// longer than slowAfter: its operation, status, duration and workspace
// key, the caller's kind (person, agent, cli or anonymous; core.RequestNote)
// and the milliseconds its reads waited for a reader connection, a long
// read's and a search's wait for its turn included (pool_ms), and no id,
// path or text.
// cpu_ms and disk_pages are what the whole server used while the request
// ran, the requests beside it included, where the system tells: a line whose
// cpu_ms is far under its ms waited, and with no disk_pages and no pool_ms,
// for a busy computer, its turn to write, the system's own reads and writes
// or PostgreSQL. A needs.get's line says what it asked for too (needsAsk). A
// request whose caller left before its answer has status 499.
// Reads that wait by design are left out: a request whose wait is above 0,
// and an event stream.
func slowLog(log *slog.Logger, next http.Handler) http.Handler {
	if log == nil {
		log = slog.Default()
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		used, known := readUsage()
		n := &slowNote{}
		sw := &statusWriter{ResponseWriter: w}
		ctx := core.WithRequestNote(context.WithValue(r.Context(), slowNoteKey{}, n), &n.req)
		next.ServeHTTP(sw, r.WithContext(ctx))
		d := time.Since(start)
		if d <= slowAfter || n.op == "" || waits(r, n.wait) || strings.HasPrefix(sw.contentType, "text/event-stream") {
			return
		}
		status := sw.status
		if status == 0 {
			status = http.StatusOK
			if r.Context().Err() != nil {
				status = statusCallerLeft
			}
		}
		line := []any{"op", n.op, "status", status, "ms", d.Milliseconds(), "workspace", n.ws,
			"caller", n.req.Caller(), "pool_ms", n.req.PoolWait().Milliseconds()}
		if now, ok := readUsage(); known && ok {
			line = append(line, "cpu_ms", (now.cpu - used.cpu).Milliseconds(), "disk_pages", now.diskPages-used.diskPages)
		}
		if n.op == "needs.get" {
			line = append(line, needsAsk(r.URL.Query())...)
		}
		log.Info("slow request", line...)
	})
}

// needsAsk is what a needs.get asked for, for its slow line: its fields, its
// section and its limit, "" or 0 for one it left out. A line with neither
// fields nor section is the whole Dashboard's read. A value the operation
// does not list is "", so the line holds no text a caller sent.
func needsAsk(q url.Values) []any {
	listed := func(field, v string) string {
		f, _ := reflect.TypeFor[api.NeedsGetIn]().FieldByName(field)
		if !slices.Contains(strings.Split(f.Tag.Get("enum"), ","), v) {
			return ""
		}
		return v
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	return []any{"fields", listed("Fields", q.Get("fields")), "section", listed("Section", q.Get("section")), "limit", limit}
}

// waits reports whether a request is held by design: its operation
// declares a wait, and the request's wait, or the schema's default when the
// request leaves it out, is above 0.
func waits(r *http.Request, p waitParam) bool { return holds(r.URL.Query().Get("wait"), p) }

// holds is waits for the request's wait as it was sent, "" for none.
func holds(s string, p waitParam) bool {
	if !p.declared {
		return false
	}
	if s == "" {
		return p.def > 0
	}
	v, err := strconv.ParseFloat(s, 64)
	return err == nil && v > 0
}

// statusWriter keeps the status and content type a reply was sent with.
type statusWriter struct {
	http.ResponseWriter
	status      int
	contentType string
}

func (s *statusWriter) WriteHeader(code int) {
	if s.status == 0 {
		s.status = code
		s.contentType = s.Header().Get("Content-Type")
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusWriter) Write(b []byte) (int, error) {
	if s.status == 0 {
		s.WriteHeader(http.StatusOK)
	}
	return s.ResponseWriter.Write(b)
}

// Flush passes a stream's flush on.
func (s *statusWriter) Flush() {
	if s.status == 0 {
		s.WriteHeader(http.StatusOK)
	}
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap gives http.ResponseController the writer underneath.
func (s *statusWriter) Unwrap() http.ResponseWriter { return s.ResponseWriter }
