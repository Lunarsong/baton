package identity_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestSessionBoundPerConnection: a connection holds at most
// api.MaxConnectionSessions live sessions (R305). One more session.start is
// refused 422 too_many_sessions, saying how many it holds and how to end one,
// and starts nothing; once one ends, another starts (guard session_bound).
func TestSessionBoundPerConnection(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		a := w.Agent("impl-1", "box-a", "implementer")
		live := []*apitest.Client{a}
		for len(live) < api.MaxConnectionSessions {
			live = append(live, startSession(t, w, a, implementerInPA))
		}
		m := a.Connection()
		p := m.Call("session.start", nil, startBody(m, implementerInPA)).WantProblem(t, http.StatusUnprocessableEntity, "too_many_sessions")
		if want := fmt.Sprintf("holds %d live sessions", api.MaxConnectionSessions); !strings.Contains(p.Detail, want) || !strings.Contains(p.Fix, "baton session end") {
			t.Errorf("too_many_sessions: detail %q, fix %q; want %q and baton session end", p.Detail, p.Fix, want)
		}
		if n := count(t, w, "session WHERE connection_id = ? AND ended_at IS NULL", a.ConnectionID); n != api.MaxConnectionSessions {
			t.Errorf("%d live sessions after the refusal, want %d", n, api.MaxConnectionSessions)
		}
		live[1].Call("session.end", apitest.P{"id": live[1].SessionID}, body{}).WantStatus(t, http.StatusOK)
		startSession(t, w, a, implementerInPA)
		w.Check(t)
	})
}

// TestSessionBoundCountsUnexpired (R305; review round 1's F6): a session
// past its limit that nothing has ended yet does not count toward the
// bound, so one more starts; the bound still holds for the live ones, and
// its fix names --rotate.
func TestSessionBoundCountsUnexpired(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		a := w.Agent("impl-1", "box-a", "implementer")
		live := []*apitest.Client{a}
		for len(live) < api.MaxConnectionSessions {
			live = append(live, startSession(t, w, a, implementerInPA))
		}
		exec(t, w, "UPDATE session SET expires_at = ? WHERE id = ?", 1, live[1].SessionID)
		startSession(t, w, a, implementerInPA)
		m := a.Connection()
		p := m.Call("session.start", nil, startBody(m, implementerInPA)).WantProblem(t, http.StatusUnprocessableEntity, "too_many_sessions")
		if !strings.Contains(p.Fix, "baton session start --rotate") {
			t.Errorf("too_many_sessions: fix %q; want it to name baton session start --rotate", p.Fix)
		}
	})
}

// TestSessionStartLocksItsConnection (R305, F6, R311): on PostgreSQL a
// session.start locks its connection's row FOR UPDATE for its transaction,
// so starts on one connection take turns: a start waits while another
// transaction holds even a key share on the row, which the session's
// foreign key alone would not wait for; a start on another connection
// doesn't wait; and the row is free once the start commits. SQLite's one
// writer serialises starts.
func TestSessionStartLocksItsConnection(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		if engine != store.Postgres {
			t.Skip("PostgreSQL only")
		}
		w := realWorld(t, engine)
		a := w.Agent("impl-1", "box-a", "implementer")
		b := w.Agent("impl-2", "box-b", "implementer")
		ctx := context.Background()
		start := func(c *apitest.Client) chan int {
			ch := make(chan int, 1)
			m := c.Connection()
			go func() { ch <- m.Call("session.start", nil, startBody(m, implementerInPA)).Status }()
			return ch
		}
		var id string
		hold, err := w.Store().W.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := hold.QueryRowContext(ctx, "SELECT id FROM connection WHERE id = ? FOR KEY SHARE", a.ConnectionID).Scan(&id); err != nil {
			t.Fatal(err)
		}
		select {
		case s := <-start(b):
			if s != http.StatusCreated {
				t.Errorf("B's start while A's row is held: %d; want 201", s)
			}
		case <-time.After(10 * time.Second):
			t.Errorf("B's start waited on A's row")
		}
		ca := start(a)
		select {
		case s := <-ca:
			t.Errorf("A's start returned %d while A's row was held; want it to wait", s)
		case <-time.After(1500 * time.Millisecond):
		}
		if err := hold.Rollback(); err != nil {
			t.Fatal(err)
		}
		select {
		case s := <-ca:
			if s != http.StatusCreated {
				t.Errorf("A's start after the hold ended: %d; want 201", s)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("A's start never returned")
		}
		free, err := w.Store().W.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer free.Rollback()
		if err := free.QueryRowContext(ctx, "SELECT id FROM connection WHERE id = ? FOR UPDATE NOWAIT", a.ConnectionID).Scan(&id); err != nil {
			t.Errorf("A's row after A's start committed: %v; want it free", err)
		}
	})
}
