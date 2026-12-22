package attach

import (
	"context"
	"time"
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

// SetLeftWatch sets how long the check of the stored files watches a young
// file no row needs, for a test, and returns what restores it.
func SetLeftWatch(d time.Duration) func() {
	was := leftWatch
	leftWatch = func() time.Duration { return d }
	return func() { leftWatch = was }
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
