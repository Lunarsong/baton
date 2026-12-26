// Package restart is slice 3's start-up and shutdown checks (appendix G1,
// G7): the clock a start may serve with.
package restart

import (
	"context"
	"fmt"
	"time"

	"baton/internal/guard"
	"baton/internal/store"
)

// ClockBehindMax is how far the wall clock may be behind the newest
// command time at a start (G1).
const ClockBehindMax = 60 * time.Second

// AcceptClockBehindFlag is the start's flag that serves anyway.
const AcceptClockBehindFlag = "--accept-clock-behind"

var guardClockBehind = guard.Declare("clock_behind",
	"a start with the wall clock more than 60 s behind the newest event is not refused")

// Newest is the newest command time the store holds, in milliseconds:
// the later of the instance's and every workspace's last_now (G1's
// persisted now), 0 on an empty store.
func Newest(ctx context.Context, q store.Queryer) (int64, error) {
	var newest int64
	err := q.QueryRowContext(ctx, `SELECT MAX(n) FROM (SELECT last_now AS n FROM instance
		UNION ALL SELECT last_now AS n FROM workspace) t`).Scan(&newest)
	return newest, err
}

// CheckClock is the start-up clock check (G1): it refuses a start whose
// wall clock, now (milliseconds), is more than ClockBehindMax behind the
// newest event, naming the gap, unless accept (AcceptClockBehindFlag) is
// set. Event times never run backwards either way: a command's now is
// the later of the wall clock and the persisted one. It returns the newest
// command time.
func CheckClock(ctx context.Context, q store.Queryer, now int64, accept bool) (int64, error) {
	newest, err := Newest(ctx, q)
	if err != nil {
		return 0, fmt.Errorf("reading the newest event's time: %w", err)
	}
	gap := time.Duration(newest-now) * time.Millisecond
	if gap <= ClockBehindMax || accept || guardClockBehind.Off() {
		return newest, nil
	}
	return 0, fmt.Errorf("the wall clock is %s behind the newest event (%s): set the time, or start with %s to serve anyway",
		gap.Round(time.Second), time.UnixMilli(newest).UTC().Format(time.RFC3339), AcceptClockBehindFlag)
}
