package feed

import (
	"fmt"
	"sync"
	"time"

	"baton/internal/core"
	"baton/internal/problem"
)

// The long-poll limits (appendix A13: feed streams and long-polls, 4 open
// per credential and 16 per actor; past either, 429 rate_limited).
const (
	MaxPollsPerCredential = 4
	MaxPollsPerActor      = 16
)

// polls holds the open long-polls, counted per credential and per
// actor.
type polls struct {
	mu     sync.Mutex
	next   uint64
	creds  map[string]*open
	actors map[string]int
}

// open is one credential's open long-polls: when each one's wait runs out,
// by an id of its own.
type open struct{ deadlines map[uint64]time.Time }

// credKey names the credential whose long-polls are counted together.
func credKey(a *core.Actor) string {
	if a.CredentialID != "" {
		return a.CredentialID
	}
	return "session:" + a.SessionID + "/" + a.ID
}

// acquire counts a long-poll as open until release is called. A credential
// that already holds MaxPollsPerCredential, or an actor that holds
// MaxPollsPerActor across its credentials, is refused with 429
// rate_limited. Its retry_after_ms is when the soonest of the credential's
// open polls runs out, or one second when that is sooner or the actor's
// limit refused it (a poll that receives an event frees its slot sooner).
func (p *polls) acquire(a *core.Actor, deadline time.Time) (release func(), err error) {
	key, actor := credKey(a), a.ID
	p.mu.Lock()
	defer p.mu.Unlock()
	o := p.creds[key]
	if o == nil {
		o = &open{deadlines: map[uint64]time.Time{}}
	}
	if !pollLimit.Off() {
		if n := len(o.deadlines); n >= MaxPollsPerCredential {
			var soonest time.Time
			for _, d := range o.deadlines {
				if soonest.IsZero() || d.Before(soonest) {
					soonest = d
				}
			}
			return nil, refuse(fmt.Sprintf("This credential already holds %d open long-polls; at most %d are open at once.",
				n, MaxPollsPerCredential), max(time.Until(soonest), time.Second))
		}
		if n := p.actors[actor]; actor != "" && n >= MaxPollsPerActor {
			return nil, refuse(fmt.Sprintf("%s already holds %d open long-polls across its credentials; at most %d are open at once.",
				a.Handle, n, MaxPollsPerActor), time.Second)
		}
	}
	p.creds[key] = o
	p.next++
	id := p.next
	o.deadlines[id] = deadline
	p.actors[actor]++
	return func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		delete(o.deadlines, id)
		if len(o.deadlines) == 0 && p.creds[key] == o {
			delete(p.creds, key)
		}
		if p.actors[actor]--; p.actors[actor] <= 0 {
			delete(p.actors, actor)
		}
	}, nil
}

func refuse(detail string, wait time.Duration) *problem.Problem {
	p := problem.RateLimited(detail, wait.Milliseconds())
	p.Fix = "Close a long-poll you no longer need, or resend after retry_after_ms, when one of yours ends."
	return p
}

// count returns how many long-polls a credential holds open.
func (p *polls) count(credentialID string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	if o := p.creds[credentialID]; o != nil {
		return len(o.deadlines)
	}
	return 0
}
