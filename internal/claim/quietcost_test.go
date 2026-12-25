package claim_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"baton/internal/apitest"
	"baton/internal/claim"
	"baton/internal/core"
	"baton/internal/digest"
	"baton/internal/identity"
	"baton/internal/notice"
	"baton/internal/store"
	"baton/internal/testenv"
)

// counted counts the statements read through it.
type counted struct {
	store.Queryer
	n int
}

func (c *counted) QueryContext(ctx context.Context, q string, a ...any) (*sql.Rows, error) {
	c.n++
	return c.Queryer.QueryContext(ctx, q, a...)
}

func (c *counted) QueryRowContext(ctx context.Context, q string, a ...any) *sql.Row {
	c.n++
	return c.Queryer.QueryRowContext(ctx, q, a...)
}

// TestQuietReadCosts: the digest, a call's notices and a reaper's tick run
// no more statements with 12 quiet tickets of the agent's, or 12 it lost,
// than with 6. TestNeedsReadCost counts needs.get's.
func TestQuietReadCosts(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		setQuietHours(t, w, 72)
		a, lead := w.Agent("impl-1", "host-1", "implementer"), w.Lead()
		s := identity.SessionRef{SessionID: a.SessionID, ActorID: w.ActorID("impl-1")}
		n := 0
		cost := func(what string) (out [3]int) {
			t.Helper()
			ctx, now := core.WithClock(context.Background(), w.Clock), w.Clock.NowMs()
			for i, read := range []func(q store.Queryer) error{
				func(q store.Queryer) error { _, err := digest.Read(ctx, q, s, map[string]int64{}, now); return err },
				func(q store.Queryer) error { _, err := notice.For(ctx, q, s, 200); return err },
				func(q store.Queryer) error { _, err := claim.Overdue(ctx, q, now); return err },
			} {
				if err := read(w.Store().R); err != nil { // moves the marks
					t.Fatal(err)
				}
				q := &counted{Queryer: w.Store().R}
				if err := read(q); err != nil {
					t.Fatal(err)
				}
				out[i] = q.n
			}
			t.Logf("%s: digest %d, notices %d, reaper's tick %d statements", what, out[0], out[1], out[2])
			return out
		}
		lose := func(more int) {
			for range more {
				n++
				key := newTicket(t, w, n)
				move(t, lead, key, 1, "ready")
				take(a, key, body{"move_to": "in-progress", "expected_version": 2}).WantSuccess(t)
				w.Clock.Advance(16 * time.Minute)
				w.RunJob(t, "claim.reap")
			}
		}
		cost("none lost")
		lose(6) // past the five rows a part of the digest shows
		six := cost("6 quiet")
		lose(6)
		if twelve := cost("12 quiet"); twelve != six {
			t.Errorf("12 quiet tickets take %v statements, 6 took %v", twelve, six)
		}
	})
}
