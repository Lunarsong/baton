package claim

import (
	"context"

	"baton/internal/store"
)

// LastEventBefore is lastEventBefore, for a test.
var LastEventBefore = lastEventBefore

// Passing is passing, for a test.
var Passing = passing

// Overdue is the reaper's reads of a tick, dead claims and tickets to move
// back, and how many tickets it found, for a test.
func Overdue(ctx context.Context, q store.Queryer, now int64) (int, error) {
	if _, err := dueClaims(ctx, q, now); err != nil {
		return 0, err
	}
	over, err := overdue(ctx, q, now)
	return len(over), err
}
