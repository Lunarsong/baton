package httpapi

import (
	"fmt"
	"net/http"

	"baton/internal/deps"
	"baton/internal/guard"
	"baton/internal/problem"
)

var guardPanicRecover = guard.Declare("panic_recover", "a handler's panic is left to net/http, which logs it and drops the connection, uncounted")

func init() {
	addLayer(Layer{Name: "recover", Order: orderRecover, Wrap: recoverLayer})
}

// recoverLayer turns a panic anywhere below it into a counted internal
// error (core's Stats, which the tests and the soak fail on) and, when no
// response has started, a 500 internal problem. Without it net/http
// recovers the panic, logs it and closes the connection, and nothing counts
// it: a panic in a request whose client had already gone would go unseen.
// A write the panic interrupted rolls back, since core's transaction is
// ended by a deferred rollback, and the server goes on serving.
//
// It also puts the engine in the request's context, so that Huma's own 500s
// are counted (errors.go).
func recoverLayer(d deps.Deps, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = r.WithContext(withEngine(r.Context(), d.Core))
		if guardPanicRecover.Off() {
			next.ServeHTTP(w, r)
			return
		}
		tw := &trackingWriter{ResponseWriter: w}
		defer func() {
			v := recover()
			if v == nil {
				return
			}
			if v == http.ErrAbortHandler { // a deliberate abort, not a fault
				panic(v)
			}
			msg := fmt.Sprintf("panic serving %s %s: %v", r.Method, r.URL.Path, v)
			if d.Core != nil {
				d.Core.Stats.RecordInternal(msg)
			}
			if !tw.started && r.Context().Err() == nil {
				writeHTTPProblem(tw, problem.Internal("The request failed inside the server; a write it made was rolled back."))
			}
		}()
		next.ServeHTTP(tw, r)
	})
}

// trackingWriter records whether a response has started.
type trackingWriter struct {
	http.ResponseWriter
	started bool
}

func (t *trackingWriter) WriteHeader(code int) {
	t.started = true
	t.ResponseWriter.WriteHeader(code)
}

func (t *trackingWriter) Write(b []byte) (int, error) {
	t.started = true
	return t.ResponseWriter.Write(b)
}

// Flush passes a flush on, for a long-poll's or a stream's writer.
func (t *trackingWriter) Flush() {
	if f, ok := t.ResponseWriter.(http.Flusher); ok {
		t.started = true
		f.Flush()
	}
}

// Unwrap lets http.ResponseController reach the connection's writer.
func (t *trackingWriter) Unwrap() http.ResponseWriter { return t.ResponseWriter }
