package ratelimit_test

import (
	"errors"
	"testing"

	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/ratelimit"
)

// refused is the wait a refusal names, or -1 when there was none.
func refused(t *testing.T, err error) int64 {
	t.Helper()
	if err == nil {
		return -1
	}
	var p *problem.Problem
	if !errors.As(err, &p) || p.Code != problem.CodeRateLimited || p.RetryAfterMs <= 0 {
		t.Fatalf("refusal %v, want 429 rate_limited with retry_after_ms", err)
	}
	return p.RetryAfterMs
}

// TestCredentialLimit: a credential has A13's 120 writes and 600 requests a
// minute, refilled evenly; two session tokens of one connection share its
// allowance; past it the refusal names the wait and counts nothing.
func TestCredentialLimit(t *testing.T) {
	l := ratelimit.New(ratelimit.Limits{Requests: 600, Writes: 120})
	const now = 1_000_000
	s1 := &core.Actor{ID: "impl", Handle: "impl-1", Kind: core.KindAgent, Cred: core.CredSessionToken, CredentialID: "s1", ConnectionID: "c1"}
	s2 := &core.Actor{ID: "impl", Handle: "impl-1", Kind: core.KindAgent, Cred: core.CredSessionToken, CredentialID: "s2", ConnectionID: "c1"}
	for i := 0; i < 120; i++ {
		s := s1
		if i%2 == 1 {
			s = s2
		}
		if w := refused(t, l.Allow(s, 1, now)); w >= 0 {
			t.Fatalf("write %d of the connection's 120 refused, waiting %d ms", i+1, w)
		}
	}
	if w := refused(t, l.Allow(s2, 1, now)); w != 500 {
		t.Fatalf("the connection's 121st write in a minute: wait %d ms, want 500 (a minute's share of 120)", w)
	}
	if w := refused(t, l.Allow(s1, 1, now+499)); w != 1 {
		t.Fatalf("at 499 ms: wait %d ms, want 1", w)
	}
	if w := refused(t, l.Allow(s1, 1, now+500)); w >= 0 {
		t.Fatalf("after its share's 500 ms, a write refused, waiting %d ms", w)
	}
	// Reads count as requests: 600 a minute, of which the 121 writes spent
	// none (a write counts against the writes only).
	reads := 0
	for refused(t, l.Allow(s1, 0, now+500)) < 0 && reads < 1000 {
		reads++
	}
	if reads != 600 {
		t.Fatalf("%d reads passed after the 121 writes, want 600", reads)
	}
	// Another credential of another actor is not touched.
	web := &core.Actor{ID: "lead", Handle: "lead", Kind: core.KindHuman, Cred: core.CredWebSession, CredentialID: "w1"}
	if w := refused(t, l.Allow(web, 1, now+500)); w >= 0 {
		t.Fatalf("lead's first write refused, waiting %d ms", w)
	}
	// A system actor and an anonymous caller are not limited here.
	for i := 0; i < 1000; i++ {
		if l.Allow(core.System(""), 1, now) != nil || l.Allow(core.Anonymous(), 1, now) != nil {
			t.Fatal("a system actor or an anonymous caller was refused")
		}
	}
}

// TestWriteNotStarvedByReads: a write counts against the writes a minute
// only, never the requests, so a person whose reads used up their
// credential's requests, or their requests across credentials, still
// writes; writes keep their own limit, and the next read still waits.
func TestWriteNotStarvedByReads(t *testing.T) {
	l := ratelimit.New(ratelimit.Limits{Requests: 600, Writes: 120})
	const now = 9_000_000
	web := &core.Actor{ID: "lead", Handle: "lead", Kind: core.KindHuman, Cred: core.CredWebSession, CredentialID: "w1"}
	for i := 0; i < 600; i++ {
		if w := refused(t, l.Allow(web, 0, now)); w >= 0 {
			t.Fatalf("read %d of the credential's 600 refused, waiting %d ms", i+1, w)
		}
	}
	if w := refused(t, l.Allow(web, 0, now)); w != 100 {
		t.Fatalf("the 601st read in a minute: wait %d ms, want 100 (a minute's share of 600)", w)
	}
	for i := 0; i < 120; i++ {
		if w := refused(t, l.Allow(web, 1, now)); w >= 0 {
			t.Fatalf("write %d of 120, after the reads used up the credential's requests, refused, waiting %d ms", i+1, w)
		}
	}
	if w := refused(t, l.Allow(web, 1, now)); w != 500 {
		t.Fatalf("the 121st write in a minute: wait %d ms, want 500 (a minute's share of 120)", w)
	}
	if w := refused(t, l.Allow(web, 0, now)); w != 100 {
		t.Fatalf("a read after the writes: wait %d ms, want 100 (the writes spent no requests)", w)
	}
	// Across credentials: three more use up the actor's 2,400 requests; a
	// fifth credential's write still passes.
	for c := 0; c < 3; c++ {
		a := &core.Actor{ID: "lead", Handle: "lead", Kind: core.KindHuman, Cred: core.CredPersonalToken, CredentialID: string(rune('a' + c))}
		for i := 0; i < 600; i++ {
			if w := refused(t, l.Allow(a, 0, now)); w >= 0 {
				t.Fatalf("credential %d's read %d refused, waiting %d ms", c, i+1, w)
			}
		}
	}
	fifth := &core.Actor{ID: "lead", Handle: "lead", Kind: core.KindHuman, Cred: core.CredPersonalToken, CredentialID: "e"}
	if w := refused(t, l.Allow(fifth, 0, now)); w != 25 {
		t.Fatalf("lead's 2,401st read in a minute, on a fresh credential: wait %d ms, want 25 (a minute's share of 2,400)", w)
	}
	if w := refused(t, l.Allow(fifth, 1, now)); w >= 0 {
		t.Fatalf("a write after lead's reads used up their requests across credentials refused, waiting %d ms", w)
	}
}

// TestActorLimit: an actor's writes across its credentials are four
// credentials' allowance, 480 a minute; a fifth credential's first write
// past it is refused.
func TestActorLimit(t *testing.T) {
	l := ratelimit.New(ratelimit.Limits{Requests: 600, Writes: 120})
	const now = 5_000_000
	for c := 0; c < 4; c++ {
		a := &core.Actor{ID: "lead", Handle: "lead", Kind: core.KindHuman, Cred: core.CredPersonalToken, CredentialID: string(rune('a' + c))}
		for i := 0; i < 120; i++ {
			if w := refused(t, l.Allow(a, 1, now)); w >= 0 {
				t.Fatalf("credential %d's write %d refused, waiting %d ms", c, i+1, w)
			}
		}
	}
	fifth := &core.Actor{ID: "lead", Handle: "lead", Kind: core.KindHuman, Cred: core.CredPersonalToken, CredentialID: "e"}
	if w := refused(t, l.Allow(fifth, 1, now)); w != 125 {
		t.Fatalf("lead's 481st write in a minute, on a fresh credential: wait %d ms, want 125 (a minute's share of 480)", w)
	}
}
