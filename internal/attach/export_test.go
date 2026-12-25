package attach

import (
	"context"
	"io"
	"time"

	"baton/internal/thumb"
)

func contextWithTimeout(d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), d)
}

// SetRates sets the upload rates for a test and returns what restores
// them.
func SetRates(actor, workspace int64) func() {
	a, w := actorRate, workspaceRate
	actorRate, workspaceRate = actor, workspace
	return func() { actorRate, workspaceRate = a, w }
}

// GateHeld reports whether a job could take a hash's gate alone within d:
// false while an upload shares it.
func GateHeld(ws int64, sha string, d time.Duration) bool {
	ctx, cancel := contextWithTimeout(d)
	defer cancel()
	release, err := bytesGate.hold(ctx, gateKey(ws, sha))
	if err != nil {
		return false
	}
	release()
	return true
}

// ShareGate shares a hash's gate as an upload does, until the returned
// leave.
func ShareGate(ws int64, sha string) func() { return bytesGate.share(gateKey(ws, sha), time.Minute) }

// SlowTries is how often a picture too slow to draw is tried again.
const SlowTries = slowTries

// SetDraws puts f in the place of a picture's drawing, which it is given,
// and returns what restores it.
func SetDraws(f func(ctx context.Context, draw func() (*thumb.Thumbs, error)) (*thumb.Thumbs, error)) func() {
	was := draw
	draw = func(p *thumb.Pool, ctx context.Context, src *io.SectionReader, s thumb.Source) (*thumb.Thumbs, error) {
		return f(ctx, func() (*thumb.Thumbs, error) { return was(p, ctx, src, s) })
	}
	return func() { draw = was }
}

// SetSlowDraws makes a picture's drawing run past its time while slow says
// so, and returns what restores it.
func SetSlowDraws(slow func() bool) func() {
	was := draw
	draw = func(p *thumb.Pool, ctx context.Context, src *io.SectionReader, s thumb.Source) (*thumb.Thumbs, error) {
		if slow() {
			return nil, thumb.ErrSlow
		}
		return was(p, ctx, src, s)
	}
	return func() { draw = was }
}

// SetDrawsOf puts f in the place of every picture's drawing, given its width,
// and returns what restores it.
func SetDrawsOf(f func(width int) error) func() {
	was := draw
	draw = func(_ *thumb.Pool, _ context.Context, _ *io.SectionReader, s thumb.Source) (*thumb.Thumbs, error) {
		return nil, f(s.Width)
	}
	return func() { draw = was }
}

// SetRoundTime sets how long a round goes on starting to draw, and returns
// what restores it.
func SetRoundTime(d time.Duration) func() {
	was := roundTime
	roundTime = d
	return func() { roundTime = was }
}
