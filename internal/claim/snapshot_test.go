package claim_test

import (
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestSnapshotClaimCounts (R275, ticket-3.html's Progress and Claims): each
// note carries the quiet_until its renewal set; progress_count counts every
// note the live and the last claim reported, past the 3 shown; and
// claims_count every claim the ticket has had.
func TestSnapshotClaimCounts(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a := w.Agent("impl-1", "host-1", "implementer")
		b := w.Agent("impl-2", "host-2", "implementer")
		key := newTicket(t, w, 1)
		snap := func() api.SnapshotClaim {
			t.Helper()
			var s api.Snapshot
			a.CallQuery("snapshot.get", apitest.P{"key": key}, nil, nil).WantStatus(t, http.StatusOK).JSON(t, &s)
			return s.Claim
		}
		take(a, key, nil).WantSuccess(t)
		var quiet int64
		for i := 1; i <= 5; i++ {
			w.Clock.Advance(10 * time.Minute)
			p := body{"note": fmt.Sprintf("Step %d done.", i)}
			if i == 4 {
				quiet = w.Clock.NowMs() + int64(time.Hour/time.Millisecond)
				p["quiet_until"] = quiet
			}
			if i == 5 {
				p["work"] = body{"branch": "checkout-gift", "head": "9c1e2ab"}
			}
			renew(t, a, body{"tickets": []string{key}, "progress": p})
		}
		s := snap()
		if len(s.Progress) != 3 || s.Progress[1].Note != "Step 4 done." || s.Progress[1].QuietUntil != quiet || s.Progress[0].QuietUntil != 0 ||
			s.ProgressCount != 5 || s.ClaimsCount != 1 {
			t.Fatalf("one claim, 5 notes, the 4th quiet until %d: notes %+v, %d notes, %d claims", quiet, s.Progress, s.ProgressCount, s.ClaimsCount)
		}
		// Each note carries the work pointer its renewal reported, if any:
		// ticket-3.html draws it under each note (BAT-104).
		if wp := s.Progress[0].Work; wp == nil || wp.Branch != "checkout-gift" || wp.Head != "9c1e2ab" || s.Progress[1].Work != nil {
			t.Fatalf("the 5th note's work is checkout-gift at 9c1e2ab and the 4th's none: %+v, %+v", s.Progress[0].Work, s.Progress[1].Work)
		}
		a.Call("claim.release", apitest.P{"key": key}, body{}).WantSuccess(t)
		take(b, key, nil).WantSuccess(t)
		renew(t, b, body{"tickets": []string{key}, "progress": body{"note": "Picked it up."}})
		if s := snap(); s.ProgressCount != 6 || s.ClaimsCount != 2 || len(s.Progress) != 3 || s.Progress[0].Note != "Picked it up." {
			t.Fatalf("the live claim and the last: notes %+v, %d notes, %d claims", s.Progress, s.ProgressCount, s.ClaimsCount)
		}
	})
}

// TestSnapshotClaims (appendix C1's claims row; guard snapshot_claims; B1-G29):
// snapshot.get's claims block holds the live claim with its holder, times,
// version and flags, the claim before it with who ended it and why, the 3
// newest progress notes across both, newest first, the newest work
// pointer, and the hand-off under the live claim as its checkpoint; a claim
// still active but dead shows the state the reaper records.
func TestSnapshotClaims(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a := w.Agent("impl-1", "host-1", "implementer")
		b := w.Agent("impl-2", "host-2", "implementer")
		coord := w.Agent("coord-1", "host-3", "coordinator")
		key := newTicket(t, w, 1)
		snap := func(c *apitest.Client) api.SnapshotClaim {
			t.Helper()
			var s api.Snapshot
			c.CallQuery("snapshot.get", apitest.P{"key": key}, nil, nil).WantStatus(t, http.StatusOK).JSON(t, &s)
			return s.Claim
		}
		notes := func(s api.SnapshotClaim) []string {
			var n []string
			for _, p := range s.Progress {
				n = append(n, p.Note)
			}
			return n
		}
		if s := snap(a); s.Active != nil || s.Last != nil || len(s.Progress) != 0 || s.CheckpointAgeS != nil {
			t.Fatalf("an unclaimed ticket's claims block: %+v", s)
		}

		var held api.ClaimOut
		take(a, key, nil).WantSuccess(t).JSON(t, &held)
		for i := 1; i <= 4; i++ {
			w.Clock.Advance(10 * time.Minute)
			p := body{"note": fmt.Sprintf("Step %d done.", i)}
			if i == 3 {
				p["work"] = body{"branch": "fix/totals", "head": "9c41e7a"}
			}
			renew(t, a, body{"tickets": []string{key}, "progress": p})
		}
		s := snap(b)
		if x := s.Active; x == nil || x.ID != held.Claim || x.Actor != "impl-1" || x.HostLabel != "host-1" || x.Session != a.SessionID ||
			x.Role != "implementer" || x.State != "active" || x.Version != 5 || x.ExpiresAt == 0 || x.ProgressAt == 0 || x.EndedBy != "" {
			t.Fatalf("the live claim: %+v", x)
		}
		if s.Last != nil || !slices.Equal(notes(s), []string{"Step 4 done.", "Step 3 done.", "Step 2 done."}) || s.Progress[0].Claim != held.Claim {
			t.Fatalf("the last claim %+v, the notes %v", s.Last, notes(s))
		}
		// The 4th renewal reported no work pointer, so the claim holds none.
		if s.Work != nil || s.HandoffSinceClaim || s.CheckpointAgeS == nil || *s.CheckpointAgeS != 40*60 {
			t.Fatalf("the work pointer %+v, the checkpoint %v %v", s.Work, s.HandoffSinceClaim, s.CheckpointAgeS)
		}
		if !slices.Equal(s.Active.Flags, []string{"checkpoint_behind"}) {
			t.Fatalf("40 minutes of progress with no hand-off: flags %v, want checkpoint_behind", s.Active.Flags)
		}
		renew(t, a, body{"tickets": []string{key}, "progress": body{"note": "Pushed.", "work": body{"branch": "fix/totals", "head": "1b2c3d4"}}})
		w.Clock.Advance(time.Minute)
		a.Call("handoff.write", apitest.P{"key": key}, body{"idempotency_key": "ho-a", "stopped_at": "The fix is pushed."}).WantSuccess(t)
		w.Clock.Advance(time.Minute)
		s = snap(a)
		if s.Work == nil || s.Work.Head != "1b2c3d4" || !s.HandoffSinceClaim || s.CheckpointAgeS == nil || *s.CheckpointAgeS != 60 ||
			len(s.Active.Flags) != 0 {
			t.Fatalf("after a hand-off: work %+v, checkpoint %v %v, flags %v", s.Work, s.HandoffSinceClaim, s.CheckpointAgeS, s.Active.Flags)
		}

		a.Call("claim.release", apitest.P{"key": key}, body{}).WantSuccess(t)
		s = snap(b)
		if s.Active != nil || s.Last == nil || s.Last.ID != held.Claim || s.Last.State != "released" || s.Last.EndedBy != "impl-1" ||
			s.Last.EndedAt == 0 || s.Last.ExpiresAt != 0 || s.Work == nil || s.CheckpointAgeS != nil || len(s.Progress) != 3 {
			t.Fatalf("after the release: %+v, last %+v", s, s.Last)
		}

		var next api.ClaimOut
		take(b, key, nil).WantSuccess(t).JSON(t, &next)
		var forced api.ClaimOut
		takeover(coord, key, body{"expected_claim_id": next.Claim, "expected_claim_version": 1, "force": true}).WantSuccess(t).JSON(t, &forced)
		s = snap(a)
		if s.Active == nil || s.Active.ID != forced.Claim || s.Active.Actor != "coord-1" || !slices.Equal(s.Active.Flags, []string{"forced"}) ||
			s.Last == nil || s.Last.ID != next.Claim || s.Last.State != "taken_over" || s.Last.EndedBy != "coord-1" || len(s.Progress) != 0 {
			t.Fatalf("after a forced takeover: active %+v, last %+v, notes %v", s.Active, s.Last, notes(s))
		}

		endSessionRow(t, w, coord.SessionID)
		s = snap(a)
		if s.Active != nil || s.Last == nil || s.Last.ID != forced.Claim || s.Last.State != "revoked" || s.Last.EndedBy != "system" ||
			s.Last.EndReason != "session_ended" || s.Last.EndedAt == 0 || len(s.Last.Flags) != 0 {
			t.Fatalf("a live claim whose session ended, not yet reaped: active %+v, last %+v", s.Active, s.Last)
		}
	})
}

// TestSnapshotLeaseS (R226 item 4, B2-G9): the claim block carries the
// claim's own lease, a ttl_s taken with it, not the workspace's.
func TestSnapshotLeaseS(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a := w.Agent("impl-1", "host-1", "implementer")
		key := newTicket(t, w, 1)
		take(a, key, body{"ttl_s": 300}).WantSuccess(t)
		var s struct {
			Claim struct {
				Active map[string]any `json:"active"`
			} `json:"claim"`
		}
		a.CallQuery("snapshot.get", apitest.P{"key": key}, nil, nil).WantStatus(t, http.StatusOK).JSON(t, &s)
		if s.Claim.Active["lease_s"] != float64(300) {
			t.Fatalf("the live claim's lease_s %v, want 300: %v", s.Claim.Active["lease_s"], s.Claim.Active)
		}
	})
}
