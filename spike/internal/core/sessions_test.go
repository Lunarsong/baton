package core_test

import (
	"sync/atomic"
	"testing"
	"time"

	"baton/spike/internal/core"
	"baton/spike/internal/store"
	"baton/spike/internal/testenv"
)

// holdAt pauses the first command named op at a hook until release is closed.
func holdAt(hook *func(string), op string) (held, release chan struct{}) {
	held, release = make(chan struct{}), make(chan struct{})
	var armed atomic.Bool
	armed.Store(true)
	*hook = func(o string) {
		if o == op && armed.CompareAndSwap(true, false) {
			close(held)
			<-release
		}
	}
	return held, release
}

// The session-ending race (appendix A4, review finding invariants-05): no
// claim outlives its session.
func TestSessionEndRace(t *testing.T) {
	// A session ends while its claim is mid-transaction, holding the
	// workspace lock with its row inserted but not committed. The end locks
	// the instance row, then the workspace, before reading claims, so it
	// waits, then sees the claim and revokes it. Reading claims before taking
	// the workspace lock would miss the uncommitted claim on PostgreSQL.
	t.Run("EndWaitsForClaim", func(t *testing.T) {
		testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
			f := newFx(t, eng)
			_, m := f.agent("impl-1", "implementer")
			s := f.session(m, "implementer")
			tk := f.ticket()
			held, release := holdAt(&f.hooks.BeforeCommit, "claim.take")
			claimed := make(chan error, 1)
			go func() { _, err := f.s.TakeClaim(ctx, s.SessionToken, tk, 900); claimed <- err }()
			<-held
			ended := make(chan *core.SessionEnded, 1)
			go func() {
				r, err := f.s.EndSession(ctx, s.SessionToken, "")
				if err != nil {
					t.Error(err)
				}
				ended <- r
			}()
			var endRes *core.SessionEnded
			got := false
			select {
			case endRes = <-ended: // the end did not wait for the workspace
				got = true
			case <-time.After(300 * time.Millisecond):
			}
			close(release)
			if err := <-claimed; err != nil && code(err) != "session_ended" {
				t.Fatalf("claim: %v", err)
			}
			if !got {
				endRes = <-ended
			}
			t.Logf("end waited for the claim: %v; claims it revoked: %v", !got, endRes)
			if n := f.liveClaimsOfEndedSessions(); n != 0 {
				t.Fatalf("%d active claims belong to an ended session", n)
			}
		})
	})

	// A claim identifies its session as open, outside the lock; the session
	// ends before the claim gets the lock. The recheck under the lock refuses
	// the claim with 401 session_ended.
	t.Run("ClaimRechecksSession", func(t *testing.T) {
		testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
			f := newFx(t, eng)
			_, m := f.agent("impl-1", "implementer")
			s := f.session(m, "implementer")
			tk := f.ticket()
			held, release := holdAt(&f.hooks.BeforeLock, "claim.take")
			claimed := make(chan error, 1)
			go func() { _, err := f.s.TakeClaim(ctx, s.SessionToken, tk, 900); claimed <- err }()
			<-held
			_, err := f.s.EndSession(ctx, s.SessionToken, "")
			f.must(err)
			close(release)
			f.wantCode(<-claimed, "session_ended")
			if n := f.liveClaimsOfEndedSessions(); n != 0 {
				t.Fatalf("%d active claims belong to an ended session", n)
			}
		})
	})

	// The same with machine revocation, which ends every session of the
	// machine and revokes their claims in every workspace they act in.
	t.Run("MachineRevokedWhileClaiming", func(t *testing.T) {
		testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
			f := newFx(t, eng)
			mid, m := f.agent("impl-1", "implementer")
			s1 := f.session(m, "implementer")
			s2 := f.session(m, "implementer")
			tkA, tkB := f.ticket(), f.ticketIn("PB")
			_, err := f.s.TakeClaim(ctx, s2.SessionToken, tkB, 900)
			f.must(err)
			held, release := holdAt(&f.hooks.BeforeCommit, "claim.take")
			claimed := make(chan error, 1)
			go func() { _, err := f.s.TakeClaim(ctx, s1.SessionToken, tkA, 900); claimed <- err }()
			<-held
			revoked := make(chan *core.MachineRevoked, 1)
			go func() {
				r, err := f.s.RevokeMachine(ctx, mid)
				if err != nil {
					t.Error(err)
				}
				revoked <- r
			}()
			var r *core.MachineRevoked
			got := false
			select {
			case r = <-revoked:
				got = true
			case <-time.After(300 * time.Millisecond):
			}
			close(release)
			if err := <-claimed; err != nil && code(err) != "token_revoked" {
				t.Fatalf("claim: %v", err)
			}
			if !got {
				r = <-revoked
			}
			if r == nil || len(r.SessionsEnded) != 2 {
				t.Fatalf("revocation: %+v", r)
			}
			if n := f.liveClaimsOfEndedSessions(); n != 0 {
				t.Fatalf("%d active claims belong to an ended session", n)
			}
			if n := f.count("SELECT COUNT(*) FROM claim WHERE state = 'active'"); n != 0 {
				t.Fatalf("%d claims survived the revocation", n)
			}
		})
	})

	// Free-running: sessions end while claiming two tickets in two
	// workspaces, 100 rounds.
	t.Run("FreeRunning", func(t *testing.T) {
		testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
			f := newFx(t, eng)
			_, m := f.agent("impl-1", "implementer")
			for round := 0; round < 100; round++ {
				s := f.session(m, "implementer")
				tkA, tkB := f.ticket(), f.ticketIn("PB")
				errs := parallel(
					func() error { _, err := f.s.TakeClaim(ctx, s.SessionToken, tkA, 900); return err },
					func() error { _, err := f.s.EndSession(ctx, s.SessionToken, ""); return err },
					func() error { _, err := f.s.TakeClaim(ctx, s.SessionToken, tkB, 900); return err },
				)
				for _, e := range errs {
					if c := code(e); c != "" && c != "session_ended" {
						t.Fatalf("round %d: %s", round, codes(errs))
					}
				}
				if n := f.liveClaimsOfEndedSessions(); n != 0 {
					t.Fatalf("round %d: %d active claims belong to an ended session (%s)", round, n, codes(errs))
				}
			}
		})
	})

	// A session that reaches its 24-hour limit is not ended by anyone; the
	// reaper revokes its claims, recorded once. (TestRevokedOnce races it.)
	t.Run("ReaperRevokesExpiredSessions", func(t *testing.T) {
		testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
			f := newFx(t, eng)
			_, m := f.agent("impl-1", "implementer")
			s := f.session(m, "implementer")
			tk := f.ticket()
			c, err := f.s.TakeClaim(ctx, s.SessionToken, tk, 7200)
			f.must(err)
			for i := 1; i <= 17; i++ { // renew every 90 minutes, past the session's 24 hours
				f.clock.Advance(90 * time.Minute)
				_, err = f.s.RenewClaim(ctx, s.SessionToken, tk, "")
				if i < 16 {
					f.must(err)
				} else {
					f.wantCode(err, "session_ended")
				}
			}
			r, err := f.s.Reap(ctx)
			f.must(err)
			r2, err := f.s.Reap(ctx)
			f.must(err)
			if r.Revoked != 1 || r2.Revoked != 0 || f.events("claim.revoked", c.Claim.ID) != 1 {
				t.Fatalf("reaper: %+v then %+v", r, r2)
			}
		})
	})
}

// recheckTickets are the tickets TestEveryWriteRechecksSession writes to: one
// the ending session holds, one another session of its principal holds, and
// one nobody holds.
type recheckTickets struct{ held, other, otherClaim, free string }

// Every write rechecks its session under the lock (design 1.1 step 5), not
// only claim.take: for each write, the session ends after the write
// identified it as open and before it locks. The write gets 401
// session_ended and changes nothing.
func TestEveryWriteRechecksSession(t *testing.T) {
	cases := []struct {
		op string
		// run sends the write as tok, on the tickets in k.
		run func(f *fx, tok string, k recheckTickets) error
	}{
		{"claim.take", func(f *fx, tok string, k recheckTickets) error {
			_, err := f.s.TakeClaim(ctx, tok, k.free, 900)
			return err
		}},
		{"claim.renew", func(f *fx, tok string, k recheckTickets) error {
			_, err := f.s.RenewClaim(ctx, tok, k.held, "progress")
			return err
		}},
		{"claim.release", func(f *fx, tok string, k recheckTickets) error {
			_, err := f.s.ReleaseClaim(ctx, tok, k.held)
			return err
		}},
		{"claim.takeover", func(f *fx, tok string, k recheckTickets) error {
			_, err := f.s.Takeover(ctx, tok, k.other, core.TakeoverIn{ExpectedClaimID: k.otherClaim, ExpectedClaimVersion: 1, Reason: "moving", Force: true})
			return err
		}},
		{"ticket.create", func(f *fx, tok string, k recheckTickets) error {
			_, err := f.s.CreateTicket(ctx, tok, "PA", core.CreateTicketIn{Title: "after the end", IdempotencyKey: "PA:recheck:create"})
			return err
		}},
		{"summary.update", func(f *fx, tok string, k recheckTickets) error {
			_, err := summaryUpdate(f, tok, k.held, 1, "after the end", "PA:recheck:summary")
			return err
		}},
	}
	for _, tc := range cases {
		t.Run(tc.op, func(t *testing.T) {
			testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
				f := newFx(t, eng)
				_, m := f.agent("impl-1", "implementer")
				_, m2 := f.machine("impl-1", "box-b")
				s, s2 := f.session(m, "implementer"), f.session(m2, "implementer")
				k := recheckTickets{held: f.ticket(), other: f.ticket(), free: f.ticket()}
				_, err := f.s.TakeClaim(ctx, s.SessionToken, k.held, 900)
				f.must(err)
				oc, err := f.s.TakeClaim(ctx, s2.SessionToken, k.other, 900)
				f.must(err)
				k.otherClaim = oc.Claim.ID
				eventsBefore := f.count("SELECT COUNT(*) FROM event WHERE workspace_id = 1")
				held, release := holdAt(&f.hooks.BeforeLock, tc.op)
				done := make(chan error, 1)
				go func() { done <- tc.run(f, s.SessionToken, k) }()
				<-held
				ended, err := f.s.EndSession(ctx, s.SessionToken, "")
				f.must(err)
				close(release)
				f.wantCode(<-done, "session_ended")
				if n := f.liveClaimsOfEndedSessions(); n != 0 {
					t.Fatalf("%d active claims belong to an ended session", n)
				}
				// The end revoked the one claim; the write added nothing.
				if n := f.count("SELECT COUNT(*) FROM event WHERE workspace_id = 1") - eventsBefore; n != len(ended.ClaimsRevoked) {
					t.Fatalf("%d events after the end, want only its %d revocations", n, len(ended.ClaimsRevoked))
				}
				if cs := f.activeClaims(k.other); len(cs) != 1 || cs[0].ID != oc.Claim.ID {
					t.Fatalf("the other session's claim changed: %+v", cs)
				}
			})
		})
	}
}

// Revocation is recorded once (A4, I7), raced: sessions run past their
// lifetime (10 minutes here) with a claim whose lease is still running, then
// two reaper passes and a claim by another session race over each claim.
// Only the caller whose conditional update changed the row records
// claim.revoked.
func TestRevokedOnce(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng, func(c *core.Config) { c.SessionTTL = 10 * time.Minute })
		_, ma := f.agent("impl-1", "implementer")
		_, mb := f.agent("impl-2", "implementer")
		var claims []string
		for round := 0; round < 30; round++ {
			f.setup = f.session(ma, "implementer").SessionToken
			a := f.session(ma, "implementer")
			tk := f.ticket()
			c, err := f.s.TakeClaim(ctx, a.SessionToken, tk, 900)
			f.must(err)
			claims = append(claims, c.Claim.ID)
			f.clock.Advance(11 * time.Minute) // the session expired; the lease has 4 minutes left
			b := f.session(mb, "implementer")
			errs := parallel(
				func() error { _, err := f.s.Reap(ctx); return err },
				func() error { _, err := f.s.TakeClaim(ctx, b.SessionToken, tk, 900); return err },
				func() error { _, err := f.s.Reap(ctx); return err },
			)
			for _, e := range errs {
				f.must(e)
			}
		}
		for _, id := range claims {
			if n := f.events("claim.revoked", id); n != 1 {
				t.Fatalf("claim %s: claim.revoked recorded %d times", id, n)
			}
		}
	})
}

// A reaper pass that runs out of time before COMMIT gets 503 busy and leaves
// no transaction open: the next write gets the lock at once. (A pass that
// returned early once left its transaction open, holding SQLite's writer, or
// PostgreSQL's workspace row, for good.)
func TestReaperTimeOutLeavesNoTransaction(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng, func(c *core.Config) { c.WriteTimeout = 300 * time.Millisecond })
		_, m := f.agent("impl-1", "implementer")
		a := f.session(m, "implementer")
		tk := f.ticket()
		_, err := f.s.TakeClaim(ctx, a.SessionToken, tk, 60)
		f.must(err)
		f.clock.Advance(61 * time.Second)
		sleepAt(&f.hooks.BeforeCommit, "reaper", 400*time.Millisecond)
		_, err = f.s.Reap(ctx)
		f.wantCode(err, "busy")
		t0 := time.Now()
		_, err = f.s.TakeClaim(ctx, a.SessionToken, f.ticket(), 900)
		f.must(err)
		if d := time.Since(t0); d > 200*time.Millisecond {
			t.Fatalf("the next write waited %s for the lock", d)
		}
		r, err := f.s.Reap(ctx)
		f.must(err)
		if r.Expired != 1 {
			t.Fatalf("the retried pass expired %d claims", r.Expired)
		}
	})
}
