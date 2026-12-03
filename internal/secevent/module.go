// Package secevent is the security-event stream (appendix A3): refusals and
// authentication failures aggregated per minute in memory, flushed outside the
// workspace lock and the feed.
//
// Each refusal lands in one bucket: its minute, the credential (or, for a
// failed sign-in, the attempted handle), the client address, the code and the
// lint rule. A bucket is one security_event row with a count, so a flood of
// identical refusals costs one row a minute. The stream keeps its buckets in
// memory and upserts them every 30 seconds and when the server stops; rows
// older than 90 days are deleted then. Like the touch tables, the stream is
// bookkeeping outside the write path (appendix E2): it records no events.
package secevent

import (
	"context"
	"time"

	"baton/internal/deps"
)

// FlushEvery is how often the stream writes its buckets.
const FlushEvery = 30 * time.Second

// Module returns the package's plug-in for internal/app: it provides the
// stream as Deps.SecEvents, flushes it every 30 seconds, and once more when
// the server stops.
func Module() deps.Module {
	var s *Stream
	return deps.Module{
		Name: "secevent",
		Provide: func(d *deps.Deps) {
			s = New(d.Store, d.Clock)
			d.SecEvents = s
		},
		Bind: bind,
		Jobs: func(d deps.Deps) []deps.Job {
			return []deps.Job{{Name: "secevent.flush", Every: FlushEvery, Run: func(ctx context.Context) error {
				return s.Flush(ctx)
			}}}
		},
		// Stop runs after the HTTP server and the jobs have stopped, and
		// before the store closes: the last minute's buckets are written.
		Stop: func(ctx context.Context, d deps.Deps) error {
			if s == nil {
				return nil
			}
			return s.Flush(ctx)
		},
	}
}
