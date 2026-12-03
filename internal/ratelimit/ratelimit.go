// Package ratelimit holds A13's limits on requests and writes: a minute's
// allowance per credential, where a session token shares its connection's,
// and four times that per actor across its credentials. Each allowance
// refills evenly across the minute, so a caller past it waits only for the
// next request's share. Core asks the limiter once an operation's caller is
// identified, before anything is read or written for it.
package ratelimit

import (
	"fmt"
	"sync"

	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
)

var (
	guardCredential = guard.Declare("rate_credential",
		"a credential's requests and writes a minute are not limited")
	guardActor = guard.Declare("rate_actor",
		"an actor's requests and writes a minute across its credentials are not limited")
	guardWriteBucket = guard.Declare("rate_write_bucket",
		"a write counts against the requests a minute too, so a caller's reads can refuse its write")
)

// ActorFactor is how many credentials' allowance an actor has across its
// credentials (A13: 2,400 requests and 480 writes a minute).
const ActorFactor = 4

// minute is the window an allowance is for, in milliseconds.
const minute = 60_000

// Limits are a credential's allowance a minute; zero in either is no limit
// on it.
type Limits struct {
	Requests, Writes int
}

// Limiter counts every caller's requests and writes in memory.
type Limiter struct {
	lim   Limits
	mu    sync.Mutex
	tats  map[string]int64
	swept int64
}

// New returns a limiter of lim.
func New(lim Limits) *Limiter {
	return &Limiter{lim: lim, tats: map[string]int64{}}
}

// bucket is one allowance a request is checked against.
type bucket struct {
	key   string
	limit int
	cost  int
	what  string
}

// Allow counts a request by a, or writes writes, at now in milliseconds,
// or refuses it with 429 rate_limited and the wait until it would pass,
// counting nothing. A write counts against the writes only, never the
// requests, so a caller's reads never refuse its write. A system actor and
// a caller with no credential are not limited here: login and enrolment
// have their own throttles.
func (l *Limiter) Allow(a *core.Actor, writes int, now int64) error {
	if a == nil || a.IsSystem() || a.Cred == core.CredNone {
		return nil
	}
	var bs []bucket
	add := func(key, who string, factor int) {
		if l.lim.Requests > 0 && (writes == 0 || guardWriteBucket.Off()) {
			bs = append(bs, bucket{key + "/r", l.lim.Requests * factor, 1, fmt.Sprintf("%s passed %d requests a minute", who, l.lim.Requests*factor)})
		}
		if l.lim.Writes > 0 && writes > 0 {
			bs = append(bs, bucket{key + "/w", l.lim.Writes * factor, writes, fmt.Sprintf("%s passed %d writes a minute", who, l.lim.Writes*factor)})
		}
	}
	if cred := credentialKey(a); cred != "" && !guardCredential.Off() {
		add(cred, "This credential", 1)
	}
	if a.ID != "" && !guardActor.Off() {
		add("a:"+a.ID, a.Handle+", across its credentials,", ActorFactor)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.sweep(now)
	var wait int64
	why := ""
	next := make([]int64, len(bs))
	for i, b := range bs {
		step := int64(minute) / int64(b.limit)
		tat := max(l.tats[b.key], now) + step*int64(b.cost)
		next[i] = tat
		if over := tat - now - minute; over > wait {
			wait, why = over, b.what
		}
	}
	if wait > 0 {
		return problem.RateLimited(why+"; nothing was done.", wait)
	}
	for i, b := range bs {
		l.tats[b.key] = next[i]
	}
	return nil
}

// credentialKey is the bucket of a's credential: a session token's
// connection's, or the credential's own.
func credentialKey(a *core.Actor) string {
	if a.Cred == core.CredSessionToken && a.ConnectionID != "" {
		return "c:" + a.ConnectionID
	}
	if a.CredentialID != "" {
		return "k:" + a.Cred + ":" + a.CredentialID
	}
	return ""
}

// sweep drops, once a minute, the buckets a minute has refilled.
func (l *Limiter) sweep(now int64) {
	if now-l.swept < minute {
		return
	}
	l.swept = now
	for k, tat := range l.tats {
		if tat <= now {
			delete(l.tats, k)
		}
	}
}
