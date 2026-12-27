package core

import (
	"context"
	"sync/atomic"
	"time"

	"baton/internal/registry"
)

// RequestNote is what core tells the server of one request, for its
// slow-request line: the caller's kind, once the credential is identified,
// and how long the request's read transactions took to begin, which is the
// wait for a reader connection (on PostgreSQL, with its BEGIN's round
// trip), and how long they waited for a turn (Waited). A write's work runs on the writer, so its wait is 0. The reads of
// stages 1 and 2a, before the transaction, are not counted.
type RequestNote struct {
	caller   atomic.Pointer[string]
	poolWait atomic.Int64
}

type requestNoteKey struct{}

// WithRequestNote returns ctx carrying n, which core fills as it runs the
// request.
func WithRequestNote(ctx context.Context, n *RequestNote) context.Context {
	return context.WithValue(ctx, requestNoteKey{}, n)
}

// Caller is the caller's kind: person (a web session), agent (an agent's
// session or connection token), cli (a person's CLI session or personal
// token), or anonymous (no credential, one that identifies nobody, or a
// link, an enrolment code or an enrolment request's code); "" when no
// credential was looked at.
func (n *RequestNote) Caller() string {
	if s := n.caller.Load(); s != nil {
		return *s
	}
	return ""
}

// PoolWait is how long the request's read transactions took to begin.
func (n *RequestNote) PoolWait() time.Duration { return time.Duration(n.poolWait.Load()) }

// noteCaller records the kind of a, the actor a request's credential
// identified (nil when it identified nobody), on ctx's note.
func noteCaller(ctx context.Context, a *Actor) {
	n, _ := ctx.Value(requestNoteKey{}).(*RequestNote)
	if n == nil {
		return
	}
	kind := "anonymous"
	if a != nil {
		switch credKind(a) {
		case registry.Web:
			kind = "person"
		case registry.AgentSession, registry.Connection:
			kind = "agent"
		case registry.CLISession, registry.Personal:
			kind = "cli"
		}
	}
	n.caller.Store(&kind)
}

// Waited adds the time since begin, which c waited for a turn its operation
// gives before it read, to the request's note.
func (c *ReadCmd) Waited(ctx context.Context, begin time.Time) {
	notePoolWait(ctx, time.Since(begin))
}

// notePoolWait adds d, the time a read transaction took to begin, to
// ctx's note.
func notePoolWait(ctx context.Context, d time.Duration) {
	if n, _ := ctx.Value(requestNoteKey{}).(*RequestNote); n != nil {
		n.poolWait.Add(int64(d))
	}
}
