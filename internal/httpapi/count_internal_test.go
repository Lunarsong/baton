package httpapi

import (
	"bytes"
	"context"
	"net/http/httptest"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"baton/internal/core"
	"baton/internal/problem"
)

// An internal problem httpapi builds itself, written as a refusal or as an
// event stream's last frame, is counted once through the engine in the
// request's context (BAT-95); one core counted already, and any other
// refusal, is not counted again.
func TestOwnInternalProblemsCounted(t *testing.T) {
	e := &core.Engine{Stats: &core.Stats{}}
	ctx := withEngine(context.Background(), e)
	internal := func() int {
		var n int
		e.Stats.Read(func(st *core.Stats) { n = int(st.Internal) })
		return n
	}
	write := func(p *problem.Problem) {
		r := httptest.NewRequest("GET", "/v1/events", nil).WithContext(ctx)
		writeProblem(humago.NewContext(&huma.Operation{}, r, httptest.NewRecorder()), p)
	}
	frame := func(p *problem.Problem) { writeProblemFrame(ctx, &bytes.Buffer{}, p) }
	for _, c := range []struct {
		name  string
		write func()
		want  int
	}{
		{"a refusal httpapi built", func() { write(problem.Internal("A file answer had no file to send.")) }, 1},
		{"a refusal core counted", func() { write(problem.Internal("x failed inside the server.").MarkCounted()) }, 0},
		{"a 404", func() { write(problem.NotFound("The ticket PA-9")) }, 0},
		{"a frame httpapi built", func() { frame(problem.Internal("An event could not be encoded.")) }, 1},
		{"a frame with no problem", func() { frame(nil) }, 1},
		{"a frame core counted", func() { frame(problem.Internal("x failed inside the server.").MarkCounted()) }, 0},
	} {
		before := internal()
		c.write()
		if n := internal() - before; n != c.want {
			t.Errorf("%s: counted %d internal errors, want %d", c.name, n, c.want)
		}
	}
	// The same problem written twice is one error.
	p, before := problem.Internal("A file answer had no file to send."), internal()
	write(p)
	write(p)
	if n := internal() - before; n != 1 || !p.Counted() {
		t.Errorf("one problem written twice: counted %d internal errors, marked %v; want 1, true", n, p.Counted())
	}
}
