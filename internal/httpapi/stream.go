package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/registry"
)

// StreamFrameBudget bounds one frame of event.stream: its id: line with the
// cursor map of 50 workspaces and its data: line with a compact event at the
// identity limits (R200, CM3-G7). An event read with full=true carries its
// payload, which no budget bounds.
const StreamFrameBudget = 2048

// streamFirstRead is the wait a stream's first read is given, so that it
// answers at once (feed.StreamFirstRead; a client's wait is 1 to 600).
const streamFirstRead = -1

// keepAliveComment is written on each empty page, every 15 s at most.
const keepAliveComment = ": keep-alive\n\n"

// stream serves event.stream (ruling 15; appendix A9) as server-sent
// events. The first read answers at once and runs as any read does, so a
// refusal before the stream starts is an ordinary problem. After it, each read is event.list's
// long-poll from the last page's next_after: each event is a frame whose
// id: is the cursor map to resume after it (Last-Event-ID), each empty page
// a comment, and a refusal (a credential that ended, a cursor reset, the
// server stopping) a last frame, event: problem, before the stream closes.
func (s *server) stream(ctx context.Context, hc huma.Context, spec *registry.Spec, cred core.CredentialInput, in *api.EventStreamIn) {
	first := *in
	first.Wait = streamFirstRead
	rep, err := s.engine.Execute(ctx, spec.Name, cred, &first)
	if err != nil {
		s.refuse(ctx, hc, spec, err)
		return
	}
	hc.SetHeader("Content-Type", "text/event-stream")
	hc.SetHeader("Cache-Control", "no-store")
	hc.SetHeader("X-Accel-Buffering", "no")
	hc.SetStatus(http.StatusOK)
	w := hc.BodyWriter()
	_, rw := humago.Unwrap(hc)
	flush := http.NewResponseController(rw).Flush
	for {
		out, ok := rep.Value.(*api.EventListOut)
		if !ok {
			writeProblemFrame(ctx, w, problem.Internal("event.stream's read gave no page."))
			return
		}
		frames, err := streamFrames(out)
		if err != nil {
			writeProblemFrame(ctx, w, problem.Internal("An event could not be encoded."))
			return
		}
		if len(frames) == 0 {
			frames = []byte(keepAliveComment)
		}
		if _, err := w.Write(frames); err != nil {
			return // the client left
		}
		_ = flush()
		next := *in
		next.LastEventID, next.After = "", out.NextAfter
		in = &next
		if rep, err = s.engine.Execute(ctx, spec.Name, cred, in); err != nil {
			if ctx.Err() == nil {
				writeProblemFrame(ctx, w, problem.As(err))
				_ = flush()
			}
			return
		}
	}
}

// refuse writes a refusal as handle does.
func (s *server) refuse(ctx context.Context, hc huma.Context, spec *registry.Spec, err error) {
	if p := problem.As(err); p != nil {
		writeProblem(hc, p)
		return
	}
	if ctx.Err() != nil {
		return
	}
	writeProblem(hc, problem.Internal(spec.Name+" failed inside the server."))
}

// streamFrames writes a page's events as frames. An event's id: is the
// cursor map to resume after it: the page's next_after, with each workspace
// that has a later event in the page set to just before that event. A
// workspace's events in a page are its next matching ones in order, so
// nothing between the frame and that event matches; the last frame's id is
// next_after itself.
func streamFrames(out *api.EventListOut) ([]byte, error) {
	if len(out.Events) == 0 {
		return nil, nil
	}
	type cursor struct {
		key string
		seq string
	}
	var cursors []cursor
	for _, part := range strings.Split(out.NextAfter, ",") {
		if key, seq, ok := strings.Cut(part, ":"); ok {
			cursors = append(cursors, cursor{key, seq})
		}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	for i := range out.Events {
		next := map[string]int64{}
		for _, e := range out.Events[i+1:] {
			if _, seen := next[e.Workspace]; !seen {
				next[e.Workspace] = e.Seq - 1
			}
		}
		buf.WriteString("id: ")
		for j, c := range cursors {
			if j > 0 {
				buf.WriteByte(',')
			}
			buf.WriteString(c.key)
			buf.WriteByte(':')
			if seq, later := next[c.key]; later {
				buf.WriteString(strconv.FormatInt(seq, 10))
			} else {
				buf.WriteString(c.seq)
			}
		}
		buf.WriteString("\ndata: ")
		if err := enc.Encode(out.Events[i]); err != nil {
			return nil, err
		}
		buf.Truncate(buf.Len() - 1) // the encoder's newline
		buf.WriteString("\n\n")
	}
	return buf.Bytes(), nil
}

// writeProblemFrame writes a refusal as the stream's last frame. An
// internal problem httpapi built itself is counted here.
func writeProblemFrame(ctx context.Context, w io.Writer, p *problem.Problem) {
	if p == nil {
		p = problem.Internal("event.stream failed inside the server.")
	}
	countInternal(ctx, p)
	body, err := json.Marshal(p)
	if err != nil {
		return
	}
	_, _ = w.Write([]byte("event: problem\ndata: " + string(body) + "\n\n"))
}
