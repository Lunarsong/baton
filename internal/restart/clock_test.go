package restart_test

import (
	"context"
	"strings"
	"testing"

	"baton/internal/apitest"
	"baton/internal/restart"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestStartClockCheck: a start with the wall clock more than 60 s behind
// the newest event, here a workspace's, is refused naming the gap and the
// flag; at 60 s, ahead, or with the flag it serves (clock_behind).
func TestStartClockCheck(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		st := apitest.New(t, engine).Store()
		ctx := context.Background()
		const newest = 1_900_000_000_000
		if _, err := st.W.ExecContext(ctx, "UPDATE workspace SET last_now = ? WHERE key = 'PA'", newest); err != nil {
			t.Fatal(err)
		}
		if got, err := restart.Newest(ctx, st.R); err != nil || got != newest {
			t.Fatalf("Newest = %d, %v; want %d", got, err, int64(newest))
		}
		_, err := restart.CheckClock(ctx, st.R, newest-61_000, false)
		if err == nil || !strings.Contains(err.Error(), "1m1s behind") || !strings.Contains(err.Error(), restart.AcceptClockBehindFlag) {
			t.Fatalf("61 s behind: %v; want a refusal naming 1m1s and %s", err, restart.AcceptClockBehindFlag)
		}
		for _, c := range []struct {
			now    int64
			accept bool
		}{{newest - 60_000, false}, {newest + 5_000, false}, {newest - 3_600_000, true}} {
			if got, err := restart.CheckClock(ctx, st.R, c.now, c.accept); err != nil || got != newest {
				t.Errorf("now %d, accept %v: %d, %v; want a start, and the newest", c.now, c.accept, got, err)
			}
		}
	})
}
