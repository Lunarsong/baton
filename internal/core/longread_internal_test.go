package core

import (
	"context"
	"testing"
	"time"

	"baton/internal/problem"
)

// Only a caller who is signed in gets a long read, whatever it asked for,
// and a server whose read limit is as long gives every read that.
func TestLongLimit(t *testing.T) {
	cfg := Config{}
	cfg.defaults()
	e := &Engine{cfg: cfg, long: newLongReads(context.Background(), nil)}
	ask := CredentialInput{ReadLimit: 30 * time.Second}
	for _, c := range []struct {
		cred, kind string
		want       time.Duration
	}{
		{CredWebSession, KindHuman, 30 * time.Second},
		{CredSessionToken, KindHuman, 30 * time.Second},
		{CredPersonalToken, KindHuman, 30 * time.Second},
		{CredSessionToken, KindAgent, 30 * time.Second},
		{CredConnectionToken, KindAgent, 30 * time.Second},
		{CredSetupLink, KindHuman, 0},
		{CredInvitation, KindHuman, 0},
		{CredPasswordReset, KindHuman, 0},
		{CredEnrolmentCode, KindAgent, 0},
		{CredEnrolmentRequest, KindAgent, 0},
		{CredNone, "", 0},
		{CredSystem, KindSystem, 0},
	} {
		if got := e.longLimit(&Actor{ID: "a", Kind: c.kind, Cred: c.cred}, ask); got != c.want {
			t.Errorf("%s %s: a long read of %v, want %v", c.kind, c.cred, got, c.want)
		}
	}
	a := &Actor{ID: "a", Kind: KindHuman, Cred: CredWebSession}
	for limit, want := range map[time.Duration]time.Duration{20 * time.Second: 30 * time.Second, 30 * time.Second: 0, 60 * time.Second: 0} {
		e.cfg.ReadTimeout = limit
		if got := e.longLimit(a, ask); got != want {
			t.Errorf("a read limit of %v: a long read of %v, want %v", limit, got, want)
		}
	}
}

// A read that waits for its turn in a queue of its operation's own is told
// at once when the server stops, and leaves the queue.
func TestTakeTurnStops(t *testing.T) {
	serving, stop := context.WithCancel(context.Background())
	c := &ReadCmd{e: &Engine{long: newLongReads(serving, nil)}}
	turns := NewTurns(1)
	done, err := c.TakeTurn(context.Background(), turns, "one")
	if err != nil {
		t.Fatal(err)
	}
	waiting := make(chan error, 1)
	go func() {
		_, err := c.TakeTurn(context.Background(), turns, "two")
		waiting <- err
	}()
	stop()
	select {
	case err := <-waiting:
		if p := problem.As(err); p == nil || p.Code != problem.CodeBusy {
			t.Errorf("a read waiting for its turn as the server stops: %v; want busy", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("a server that stops leaves a read waiting for its turn")
	}
	if done(); turns.long.n != 0 || len(turns.long.waiting) != 0 {
		t.Errorf("%d turns are taken and %d reads wait after the last one", turns.long.n, len(turns.long.waiting))
	}
}
