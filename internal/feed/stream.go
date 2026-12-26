package feed

import (
	"context"
	"fmt"
	"strings"
	"time"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
)

// StreamKeepAlive is how long one read of event.stream waits for an event
// before it answers its empty page, on which the HTTP layer writes a
// comment (appendix A9: a comment every 15 s).
const StreamKeepAlive = 15 * time.Second

// StreamFirstRead is the wait the HTTP layer gives a stream's first read,
// which a client cannot send (wait is 0 to 600): that read answers at once,
// so the stream's headers, or its refusal, are not held for an event.
const StreamFirstRead = -1

var (
	streamResume = guard.Declare("stream_resume",
		"event.stream reads from after= and ignores Last-Event-ID, so a reconnecting stream repeats every event since it first opened")
	streamOpen = guard.Declare("stream_open",
		"event.stream's first read waits for an event like the others, so a quiet stream sends no headers for 15 s")
	streamStop = guard.Declare("stream_stop",
		"event.stream answers empty pages once the feed has stopped, so an open stream spins on them and holds the server's shutdown")
)

// stream is one read of event.stream (ruling 15): event.list's long-poll,
// from the cursor map Last-Event-ID names when the client resumes, held at
// most StreamKeepAlive, and not at all for the stream's first read. The
// HTTP layer calls it again with each page's next_after, writing a frame an
// event, until it refuses: a credential that ends refuses within the
// long-poll's recheck, and a stopped feed with 503 busy, so the client
// resumes elsewhere or later.
func (f *Feed) stream(ctx context.Context, c *core.ReadCmd, in *api.EventStreamIn) (*api.EventListOut, error) {
	lin := in.EventListIn
	if in.LastEventID != "" && !streamResume.Off() {
		lin.After = in.LastEventID
	}
	first := lin.Wait == StreamFirstRead
	if first {
		lin.Wait = 1
	}
	q, err := parseList(c, &lin)
	if err != nil {
		return nil, err
	}
	q.wait = f.keepAlive
	if f.maxWait > 0 && q.wait > f.maxWait && !pollWaitCap.Off() {
		q.wait = f.maxWait
	}
	if first && !streamOpen.Off() {
		q.wait = 0
	}
	if err := f.stopping(); err != nil {
		return nil, err
	}
	out, err := f.pollList(ctx, c, q)
	if err != nil {
		return nil, err
	}
	// A page of an old tab, and an EventSource, start again on a refusal; no
	// frame tells them more.
	if len(out.Restarted) > 0 {
		return nil, problem.Validation("after", fmt.Sprintf("The place of %s is not in the server's history: its data was put back from an older backup. Read the state again, and leave %s out of after to follow from its head.",
			strings.Join(out.Restarted, ", "), them(len(out.Restarted))))
	}
	if len(out.Events) == 0 {
		if err := f.stopping(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func them(n int) string {
	if n == 1 {
		return "it"
	}
	return "them"
}

// stopping refuses a stream's read once the feed has stopped.
func (f *Feed) stopping() error {
	if f.stopped.Err() == nil || streamStop.Off() {
		return nil
	}
	return problem.Busy("The server is stopping; resume the stream with Last-Event-ID.")
}
