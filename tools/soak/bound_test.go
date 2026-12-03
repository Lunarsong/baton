package main

import (
	"strings"
	"testing"
	"time"

	"baton/internal/store"
	"baton/internal/testenv"
)

// boundRefused is the case count of a session.start the bound refused.
const boundRefused = "session.start at the connection's bound: too_many_sessions"

// The gate's soak, at its 25% cancel rate, never puts a ninth live session
// on a connection, so a bound that let one through would pass it (R318).
// At 75% a short run reaches the bound on both engines: the bound refuses
// a start, the round check that counts each connection's live sessions
// stays silent, and the run passes.
func TestSessionBoundReached(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		o := defaults()
		o.engine, o.rounds, o.cancelPct, o.seed, o.nonDurable = string(engine), 10, 75, 1, true
		o.remapAtCap = false // its thousand tickets are no part of the bound
		// Under -race a set-up write can run past the 500 ms write
		// time-out; stalls, which last up to twice it, are no part of the
		// bound either.
		o.writeTimeout, o.stallPermille = 5*time.Second, 0
		if engine == store.Postgres {
			o.databaseURL = testenv.DSN(t, engine)
		}
		rep, err := run(o)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%d rounds, %d starts refused at the bound, %.1f s of rounds", rep.Rounds, rep.Checks[boundRefused], rep.DurationS)
		for _, v := range rep.Violations {
			if strings.Contains(v, "session bound: ") {
				t.Errorf("the round check found a connection past the bound: %s", v)
			}
		}
		if rep.Checks[boundRefused] == 0 {
			t.Errorf("the bound refused no start in %d rounds at a %d%% cancel rate", rep.Rounds, o.cancelPct)
		}
		if !rep.Pass {
			t.Errorf("the run failed after %d of %d rounds:\nviolations: %q\nunexpected: %q", rep.Rounds, o.rounds, rep.Violations, rep.Unexpected)
		}
	})
}
