package main

import "testing"

// A person's takeover of a claim their own session holds is a re-claim by
// its holder: answered unchanged, the claim read still active and no
// previous (internal/api/claim.go's unchanged). The model reads it as that,
// not as a plain claim whose read claim should have died; and it still
// reads the other takeovers and breaks as before.
func TestEndVerdict(t *testing.T) {
	const id, other, me, them = "c_read", "c_new", "s_me", "s_them"
	for _, c := range []struct {
		name, op, state, holder string
		ack                     claimAck
		kind                    string
		bad                     int
	}{
		{"the caller's own claim", "claim.takeover", "active", me, claimAck{Claim: id, Unchanged: true}, "unchanged", 0},
		{"unchanged, held by another session", "claim.takeover", "active", them, claimAck{Claim: id, Unchanged: true}, "unchanged", 1},
		{"unchanged, the claim read ended", "claim.takeover", "taken_over", me, claimAck{Claim: id, Unchanged: true}, "unchanged", 1},
		{"a takeover of a live claim", "claim.takeover", "taken_over", me, claimAck{Claim: other, Previous: id}, "ended", 0},
		{"a plain claim after another ended it", "claim.takeover", "broken", me, claimAck{Claim: other}, "plain", 0},
		{"a plain claim, the claim read still active", "claim.takeover", "active", me, claimAck{Claim: other}, "plain", 1},
		{"a break", "claim.break", "broken", "", claimAck{Claim: id}, "ended", 0},
	} {
		kind, bad := endVerdict(c.op, "PB-8", id, c.state, c.holder, me, c.ack)
		if kind != c.kind || len(bad) != c.bad {
			t.Errorf("%s: %s with %d disagreements %q; want %s with %d", c.name, kind, len(bad), bad, c.kind, c.bad)
		}
	}
}
