package core_test

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"baton/spike/internal/core"
	"baton/spike/internal/store"
	"baton/spike/internal/testenv"
)

// S1 (acceptance, G14): two sessions race for one ticket; exactly one wins and
// the other gets 409 claim_held, never anything else. 200 rounds per engine.
func TestS1TwoSessionsRace(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		_, ma := f.agent("impl-1", "implementer")
		_, mb := f.machine("impl-1", "box-b")
		a := f.session(ma, "implementer")
		b := f.session(mb, "implementer")
		for round := 0; round < 200; round++ {
			tk := f.ticket()
			errs := parallel(
				func() error { _, err := f.s.TakeClaim(ctx, a.SessionToken, tk, 900); return err },
				func() error { _, err := f.s.TakeClaim(ctx, b.SessionToken, tk, 900); return err },
			)
			got := codes(errs)
			if got != "ok,claim_held" && got != "claim_held,ok" {
				t.Fatalf("round %d: %s", round, got)
			}
			if n := len(f.activeClaims(tk)); n != 1 {
				t.Fatalf("round %d: %d active claims", round, n)
			}
		}
	})
}

// Takeover needs the current expected_claim_id and expected_claim_version; a
// stale one gets 409 claim_changed with the current claim (A4, F3).
func TestTakeoverStaleVersion(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		_, ma := f.agent("impl-1", "implementer")
		_, mb := f.machine("impl-1", "box-b")
		a := f.session(ma, "implementer")
		b := f.session(mb, "implementer")
		tk := f.ticket()
		c, err := f.s.TakeClaim(ctx, a.SessionToken, tk, 900)
		f.must(err)
		// The holder records progress: the claim moves to version 2.
		r, err := f.s.RenewClaim(ctx, a.SessionToken, tk, "reproduced; writing the fix")
		f.must(err)
		if r.Claim.Version != 2 {
			t.Fatalf("progress left version %d", r.Claim.Version)
		}
		// box-b read version 1 before the progress note.
		_, err = f.s.Takeover(ctx, b.SessionToken, tk, core.TakeoverIn{ExpectedClaimID: c.Claim.ID, ExpectedClaimVersion: 1,
			Reason: "box-a looks idle", Force: true})
		p := f.wantCode(err, "claim_changed")
		if cur := p.Extra["current"].(map[string]any); cur["version"] != int64(2) {
			t.Fatalf("current = %v", cur)
		}
		// A healthy holder is not taken over without force.
		_, err = f.s.Takeover(ctx, b.SessionToken, tk, core.TakeoverIn{ExpectedClaimID: c.Claim.ID, ExpectedClaimVersion: 2, Reason: "resume"})
		f.wantCode(err, "claim_held")
		// Two takeovers from the same version: one wins, the other is stale.
		_, mc := f.machine("impl-1", "box-c")
		cs := f.session(mc, "implementer")
		f.clock.Advance(11 * time.Minute) // box-a has missed two renewals
		errs := parallel(
			func() error {
				_, err := f.s.Takeover(ctx, b.SessionToken, tk, core.TakeoverIn{ExpectedClaimID: c.Claim.ID, ExpectedClaimVersion: 2, Reason: "box-a idle"})
				return err
			},
			func() error {
				_, err := f.s.Takeover(ctx, cs.SessionToken, tk, core.TakeoverIn{ExpectedClaimID: c.Claim.ID, ExpectedClaimVersion: 2, Reason: "box-a idle"})
				return err
			},
		)
		if got := codes(errs); got != "ok,claim_changed" && got != "claim_changed,ok" {
			t.Fatalf("racing takeovers: %s", got)
		}
		if f.count("SELECT COUNT(*) FROM event WHERE type = 'claim.taken_over'") != 1 {
			t.Fatal("expected exactly one claim.taken_over event")
		}
		if n := len(f.activeClaims(tk)); n != 1 {
			t.Fatalf("%d active claims", n)
		}
		// The old holder can no longer renew: its claim was lost (F15).
		_, err = f.s.RenewClaim(ctx, a.SessionToken, tk, "")
		f.wantCode(err, "claim_lost")
	})
}

// Authority comes before the claim id and version (design 1.1): a session of
// another principal whose acting role may not take over gets 403 whatever id
// and version it sends, and learns nothing of the current claim. A coordinator
// gets claim_changed with the current claim; with no active claim,
// claim_changed carries no current claim.
func TestTakeoverAuthorityBeforeVersion(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		_, m1 := f.agent("impl-1", "implementer")
		_, m2 := f.agent("impl-2", "implementer", "coordinator")
		holder := f.session(m1, "implementer")
		other := f.session(m2, "implementer")
		_, m2b := f.machine("impl-2", "box-c")
		coord := f.session(m2b, "coordinator")
		tk := f.ticket()
		c, err := f.s.TakeClaim(ctx, holder.SessionToken, tk, 900)
		f.must(err)
		_, err = f.s.RenewClaim(ctx, holder.SessionToken, tk, "private progress note of impl-1")
		f.must(err)
		for _, in := range []core.TakeoverIn{
			{ExpectedClaimID: c.Claim.ID, ExpectedClaimVersion: 2, Reason: "right id and version", Force: true},
			{ExpectedClaimID: c.Claim.ID, ExpectedClaimVersion: 1, Reason: "stale version", Force: true},
			{ExpectedClaimID: "c_bogus", ExpectedClaimVersion: 1, Reason: "unknown id", Force: true},
		} {
			_, err := f.s.Takeover(ctx, other.SessionToken, tk, in)
			p := f.wantCode(err, "role_not_held")
			if _, leaked := p.Extra["current"]; leaked || strings.Contains(p.Detail, holder.SessionID) {
				t.Fatalf("%s: the refusal reveals the claim: %+v", in.Reason, p)
			}
		}
		_, err = f.s.Takeover(ctx, coord.SessionToken, tk, core.TakeoverIn{ExpectedClaimID: c.Claim.ID, ExpectedClaimVersion: 1, Reason: "stale", Force: true})
		p := f.wantCode(err, "claim_changed")
		if cur := p.Extra["current"].(map[string]any); cur["version"] != int64(2) {
			t.Fatalf("current = %v", cur)
		}
		_, err = f.s.ReleaseClaim(ctx, holder.SessionToken, tk)
		f.must(err)
		_, err = f.s.Takeover(ctx, other.SessionToken, tk, core.TakeoverIn{ExpectedClaimID: c.Claim.ID, ExpectedClaimVersion: 3, Reason: "gone", Force: true})
		if p := f.wantCode(err, "claim_changed"); p.Extra["current"] != nil {
			t.Fatalf("current = %v with no active claim", p.Extra["current"])
		}
	})
}

// A takeover naming a claim that is no longer the active one gets
// claim_changed, even when its version happens to equal the active claim's
// (A4, B): here box-c names box-a's claim c1 at version 1 after box-b's
// takeover made c2, also at version 1.
func TestTakeoverStaleClaimID(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		_, ma := f.agent("impl-1", "implementer")
		_, mb := f.machine("impl-1", "box-b")
		_, mc := f.machine("impl-1", "box-c")
		a, b, c := f.session(ma, "implementer"), f.session(mb, "implementer"), f.session(mc, "implementer")
		tk := f.ticket()
		c1, err := f.s.TakeClaim(ctx, a.SessionToken, tk, 900)
		f.must(err)
		c2, err := f.s.Takeover(ctx, b.SessionToken, tk, core.TakeoverIn{ExpectedClaimID: c1.Claim.ID, ExpectedClaimVersion: 1, Reason: "moving to box-b", Force: true})
		f.must(err)
		_, err = f.s.Takeover(ctx, c.SessionToken, tk, core.TakeoverIn{ExpectedClaimID: c1.Claim.ID, ExpectedClaimVersion: 1, Reason: "read before box-b", Force: true})
		p := f.wantCode(err, "claim_changed")
		if cur := p.Extra["current"].(map[string]any); cur["id"] != c2.Claim.ID {
			t.Fatalf("current = %v, want %s", cur, c2.Claim.ID)
		}
		if cs := f.activeClaims(tk); len(cs) != 1 || cs[0].ID != c2.Claim.ID || cs[0].SessionID != b.SessionID {
			t.Fatalf("active claims %+v", cs)
		}
	})
}

// A takeover retried by the session that made it, after a lost response,
// returns 200 with its result (A4): the same claim, the same previous claim
// and the same event, recorded once. The identical request from any other
// session is a stale takeover.
func TestTakeoverRetriedBySameSession(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		_, ma := f.agent("impl-1", "implementer")
		_, mb := f.machine("impl-1", "box-b")
		_, mc := f.machine("impl-1", "box-c")
		a, b, c := f.session(ma, "implementer"), f.session(mb, "implementer"), f.session(mc, "implementer")
		tk := f.ticket()
		c1, err := f.s.TakeClaim(ctx, a.SessionToken, tk, 900)
		f.must(err)
		in := core.TakeoverIn{ExpectedClaimID: c1.Claim.ID, ExpectedClaimVersion: 1, Reason: "box-a stuck", Force: true}
		r1, err := f.s.Takeover(ctx, b.SessionToken, tk, in)
		f.must(err)
		f.clock.Advance(5 * time.Second)
		r2, err := f.s.Takeover(ctx, b.SessionToken, tk, in)
		f.must(err)
		if !r2.Replayed || r2.Claim.ID != r1.Claim.ID || r2.EventSeq != r1.EventSeq || r2.Previous == nil ||
			r2.Previous.ID != c1.Claim.ID || r2.Previous.State != "taken_over" {
			t.Fatalf("retry: %+v, first: %+v", r2, r1)
		}
		if n := f.events("claim.taken_over", r1.Claim.ID); n != 1 {
			t.Fatalf("claim.taken_over recorded %d times", n)
		}
		_, err = f.s.Takeover(ctx, c.SessionToken, tk, in)
		f.wantCode(err, "claim_changed")
		// The same session naming the replaced claim at another version
		// sends a different request: not a retry, so not its result.
		other := in
		other.ExpectedClaimVersion = 2
		_, err = f.s.Takeover(ctx, b.SessionToken, tk, other)
		f.wantCode(err, "claim_changed")
	})
}

// A release retried by the session that made it, after a lost response,
// returns 200 with its result (A4), recorded once. A renewal after the
// release, or a release by a session that never held the claim, is still
// refused.
func TestReleaseRetriedBySameSession(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		_, ma := f.agent("impl-1", "implementer")
		_, mb := f.machine("impl-1", "box-b")
		a, b := f.session(ma, "implementer"), f.session(mb, "implementer")
		tk := f.ticket()
		_, err := f.s.TakeClaim(ctx, a.SessionToken, tk, 900)
		f.must(err)
		r1, err := f.s.ReleaseClaim(ctx, a.SessionToken, tk)
		f.must(err)
		r2, err := f.s.ReleaseClaim(ctx, a.SessionToken, tk)
		f.must(err)
		if !r2.Replayed || r2.Claim != r1.Claim || r2.EventSeq != r1.EventSeq {
			t.Fatalf("retry: %+v, first: %+v", r2, r1)
		}
		if n := f.events("claim.released", r1.Claim.ID); n != 1 {
			t.Fatalf("claim.released recorded %d times", n)
		}
		_, err = f.s.ReleaseClaim(ctx, b.SessionToken, tk)
		f.wantCode(err, "not_holder")
		_, err = f.s.RenewClaim(ctx, a.SessionToken, tk, "")
		f.wantCode(err, "not_holder")
	})
}

// Expiry is recorded once (I7): the reaper scans without the lock, a claimer
// expires the dead claim first, and the reaper's conditional update then
// changes no row, so it records nothing.
func TestExpiryRecordedOnce(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		_, ma := f.agent("impl-1", "implementer")
		_, mb := f.agent("impl-2", "implementer")
		a := f.session(ma, "implementer")
		b := f.session(mb, "implementer")

		// Forced interleaving: the claimer runs between the reaper's scan and its lock.
		tk := f.ticket()
		c, err := f.s.TakeClaim(ctx, a.SessionToken, tk, 60)
		f.must(err)
		f.clock.Advance(61 * time.Second)
		var once sync.Once
		f.hooks.ReaperAfterScan = func(ids []string) {
			once.Do(func() {
				if len(ids) != 1 || ids[0] != c.Claim.ID {
					t.Errorf("reaper scanned %v", ids)
				}
				_, err := f.s.TakeClaim(ctx, b.SessionToken, tk, 60)
				if err != nil {
					t.Errorf("claimer: %v", err)
				}
			})
		}
		res, err := f.s.Reap(ctx)
		f.must(err)
		f.hooks.ReaperAfterScan = nil
		if res.Expired != 0 {
			t.Fatalf("reaper recorded %d expiries after the claimer had", res.Expired)
		}
		if n := f.events("claim.expired", c.Claim.ID); n != 1 {
			t.Fatalf("claim.expired recorded %d times", n)
		}
		if cs := f.activeClaims(tk); len(cs) != 1 || cs[0].SessionID != b.SessionID {
			t.Fatalf("active claims %+v", cs)
		}

		// Free-running races: reaper passes against claimers, 50 rounds.
		for round := 0; round < 50; round++ {
			tk := f.ticket()
			c, err := f.s.TakeClaim(ctx, a.SessionToken, tk, 60)
			f.must(err)
			f.clock.Advance(61 * time.Second)
			errs := parallel(
				func() error { _, err := f.s.Reap(ctx); return err },
				func() error { _, err := f.s.TakeClaim(ctx, b.SessionToken, tk, 60); return err },
				func() error { _, err := f.s.Reap(ctx); return err },
			)
			for _, e := range errs {
				f.must(e)
			}
			if n := f.events("claim.expired", c.Claim.ID); n != 1 {
				t.Fatalf("round %d: claim.expired recorded %d times", round, n)
			}
		}
		if n := f.count(`SELECT COUNT(*) FROM (SELECT object_id FROM event WHERE type = 'claim.expired'
			GROUP BY object_id HAVING COUNT(*) > 1) d`); n != 0 {
			t.Fatalf("%d claims have more than one claim.expired", n)
		}
	})
}

// S2: only the holding session renews or releases (I6); box-b gets 409
// not_holder and the claim is untouched.
func TestRenewFromAnotherSessionRefused(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		_, ma := f.agent("impl-1", "implementer")
		_, mb := f.machine("impl-1", "box-b")
		a := f.session(ma, "implementer")
		b := f.session(mb, "implementer")
		tk := f.ticket()
		_, err := f.s.TakeClaim(ctx, a.SessionToken, tk, 900)
		f.must(err)
		before := f.activeClaims(tk)[0]
		f.clock.Advance(time.Minute)
		_, err = f.s.RenewClaim(ctx, b.SessionToken, tk, "")
		f.wantCode(err, "not_holder")
		_, err = f.s.RenewClaim(ctx, b.SessionToken, tk, "my progress")
		f.wantCode(err, "not_holder")
		_, err = f.s.ReleaseClaim(ctx, b.SessionToken, tk)
		f.wantCode(err, "not_holder")
		after := f.activeClaims(tk)
		if len(after) != 1 || after[0].ExpiresAt != before.ExpiresAt || after[0].Version != before.Version || after[0].SessionID != a.SessionID {
			t.Fatalf("claim changed by another session: %+v -> %+v", before, after)
		}
		// The holder's plain renewal moves the expiry with no event or version.
		r, err := f.s.RenewClaim(ctx, a.SessionToken, tk, "")
		f.must(err)
		if !r.Unchanged || r.Claim.Version != 1 || f.activeClaims(tk)[0].ExpiresAt != before.ExpiresAt+60_000 {
			t.Fatalf("plain renewal: %+v", r)
		}
		_, err = f.s.ReleaseClaim(ctx, a.SessionToken, tk)
		f.must(err)
		_, err = f.s.RenewClaim(ctx, a.SessionToken, tk, "")
		f.wantCode(err, "not_holder")
	})
}

// A claim is dead once now >= expires_at (design 4.1, I7). Its holder can no
// longer renew it back to life, which would skip the WIP check a new claim
// makes, nor release it: both get 409 claim_expired and the row is untouched.
func TestRenewAfterLeaseRefused(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		_, ma := f.agent("impl-1", "implementer")
		a := f.session(ma, "implementer")
		tk := f.ticket()
		_, err := f.s.TakeClaim(ctx, a.SessionToken, tk, 60)
		f.must(err)
		before := f.activeClaims(tk)[0]
		f.clock.Advance(60 * time.Second) // now == expires_at: dead
		_, err = f.s.RenewClaim(ctx, a.SessionToken, tk, "")
		f.wantCode(err, "claim_expired")
		_, err = f.s.RenewClaim(ctx, a.SessionToken, tk, "still here")
		f.wantCode(err, "claim_expired")
		_, err = f.s.ReleaseClaim(ctx, a.SessionToken, tk)
		f.wantCode(err, "claim_expired")
		after := f.activeClaims(tk)
		if len(after) != 1 || after[0].ExpiresAt != before.ExpiresAt || after[0].Version != before.Version {
			t.Fatalf("a dead claim changed: %+v -> %+v", before, after)
		}
	})
}

// WIP limits (I9) under concurrent claims: workspace 4, role implementer 3,
// principal impl-1 2, counted after the command. Afterwards no scope is over
// its limit and every refusal is wip_limit_reached.
func TestWIPUnderConcurrentClaims(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		f.must(f.s.SetWIP(ctx, 1, "workspace", "", 4))
		f.must(f.s.SetWIP(ctx, 1, "role", "implementer", 3))
		f.must(f.s.SetWIP(ctx, 1, "principal", "impl-1", 2))
		var sessions []*core.SessionStarted
		for i := 1; i <= 4; i++ {
			_, m := f.agent(fmt.Sprintf("impl-%d", i), "implementer", "reviewer")
			role := "implementer"
			if i == 4 {
				role = "reviewer"
			}
			sessions = append(sessions, f.session(m, role))
			if i == 1 {
				_, m2 := f.machine("impl-1", "box-b")
				sessions = append(sessions, f.session(m2, "implementer"))
			}
		}
		for round := 0; round < 20; round++ {
			var fns []func() error
			var tickets []string
			for i := 0; i < 12; i++ {
				tickets = append(tickets, f.ticket())
			}
			var refusals sync.Map
			for i, s := range sessions {
				for j := 0; j < 3; j++ {
					tk := tickets[(i*3+j)%len(tickets)]
					tok := s.SessionToken
					fns = append(fns, func() error {
						_, err := f.s.TakeClaim(ctx, tok, tk, 900)
						if c := code(err); c != "" {
							refusals.Store(c, true)
						}
						return nil
					})
				}
			}
			parallel(fns...)
			refusals.Range(func(k, _ any) bool {
				if k != "wip_limit_reached" && k != "claim_held" {
					t.Errorf("round %d: unexpected refusal %v", round, k)
				}
				return true
			})
			now := f.clock.NowMs()
			for _, q := range []struct {
				scope string
				where string
				arg   any
				lim   int
			}{
				{"workspace", "c.workspace_id = ?", int64(1), 4},
				{"role", "c.workspace_id = 1 AND c.acting_role = ?", "implementer", 3},
				{"principal", "c.workspace_id = 1 AND c.principal_id = ?", "impl-1", 2},
			} {
				cs, err := f.s.ClaimsWhere(ctx, q.where+" AND c.state = 'active'", q.arg)
				f.must(err)
				live := 0
				for _, c := range cs {
					if c.Live(now) {
						live++
					}
				}
				if live > q.lim {
					t.Fatalf("round %d: %s has %d live claims, limit %d", round, q.scope, live, q.lim)
				}
				if q.scope == "workspace" && live != 4 {
					t.Fatalf("round %d: only %d claims taken; the limit is 4", round, live)
				}
			}
			// Free the workspace for the next round.
			cs, err := f.s.ClaimsWhere(ctx, "c.workspace_id = 1 AND c.state = 'active'")
			f.must(err)
			for _, c := range cs {
				for _, s := range sessions {
					if s.SessionID == c.SessionID {
						_, err := f.s.ReleaseClaim(ctx, s.SessionToken, c.TicketID)
						f.must(err)
					}
				}
			}
		}
		// A takeover by the same principal and role never fails a limit.
		tk := f.ticket()
		tk2 := f.ticket()
		_, err := f.s.TakeClaim(ctx, sessions[0].SessionToken, tk, 900)
		f.must(err)
		c, err := f.s.TakeClaim(ctx, sessions[0].SessionToken, tk2, 900)
		f.must(err)
		_, err = f.s.TakeClaim(ctx, sessions[1].SessionToken, f.ticket(), 900)
		f.wantCode(err, "wip_limit_reached")
		_, err = f.s.Takeover(ctx, sessions[1].SessionToken, tk2, core.TakeoverIn{ExpectedClaimID: c.Claim.ID,
			ExpectedClaimVersion: 1, Reason: "moving to box-b", Force: true})
		f.must(err)
	})
}

// WIP is enforced at takeover too (I9, design 4.2), counted after the
// command: a coordinator of impl-2 taking over impl-1's claim would leave
// impl-2 over its limit of 1, and is refused; the claim stays where it was.
// Taking over its own principal's claim leaves the count unchanged and passes.
func TestWIPAtTakeover(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		f.must(f.s.SetWIP(ctx, 1, "principal", "impl-2", 1))
		_, m1 := f.agent("impl-1", "implementer")
		_, m2 := f.agent("impl-2", "implementer", "coordinator")
		_, m2c := f.machine("impl-2", "box-c")
		s1, s2, coord := f.session(m1, "implementer"), f.session(m2, "implementer"), f.session(m2c, "coordinator")
		t1, t2 := f.ticket(), f.ticket()
		c1, err := f.s.TakeClaim(ctx, s1.SessionToken, t1, 900)
		f.must(err)
		c2, err := f.s.TakeClaim(ctx, s2.SessionToken, t2, 900)
		f.must(err)
		_, err = f.s.Takeover(ctx, coord.SessionToken, t1, core.TakeoverIn{ExpectedClaimID: c1.Claim.ID, ExpectedClaimVersion: 1, Reason: "reassigning", Force: true})
		p := f.wantCode(err, "wip_limit_reached")
		if p.Extra["scope"] != "principal:impl-2" {
			t.Fatalf("scope %v", p.Extra["scope"])
		}
		if cs := f.activeClaims(t1); len(cs) != 1 || cs[0].ID != c1.Claim.ID {
			t.Fatalf("t1's claim changed: %+v", cs)
		}
		_, err = f.s.Takeover(ctx, coord.SessionToken, t2, core.TakeoverIn{ExpectedClaimID: c2.Claim.ID, ExpectedClaimVersion: 1, Reason: "moving to box-c", Force: true})
		f.must(err)
	})
}
