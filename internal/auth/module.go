// Package auth identifies credentials (stage 1) and rechecks them under the
// lock: cookies and CSRF tokens, address binding, passwords and throttles.
//
// Its Auth implements core.Identifier for every credential kind plan
// section 4 names: a web session (cookie and CSRF token), an agent or human
// CLI session token bound to its client address, a connection token under the
// two-address rule, a personal token, the setup, invitation and reset
// links, and the enrolment code. It keeps the touch tables (appendix E2) in
// memory and flushes them every 30 s and at shutdown.
package auth

import (
	"context"
	"time"

	"baton/internal/deps"
)

// FlushEvery is how often the touch tables are written (appendix E2).
const FlushEvery = 30 * time.Second

// Module returns the package's plug-in for internal/app: it provides the
// identifier as Deps.Identifier, flushes the touch tables every 30 s, and
// once more when the server stops.
func Module() deps.Module {
	var a *Auth
	return deps.Module{
		Name: "auth",
		Provide: func(d *deps.Deps) {
			a = New(d.Store, d.Clock, d.Config.PublicURL, d.SecEvents)
			d.Identifier = a
		},
		Jobs: func(d deps.Deps) []deps.Job {
			return []deps.Job{{Name: "auth.touch_flush", Every: FlushEvery, Run: func(ctx context.Context) error {
				return a.Touches.Flush(ctx, d.Store)
			}}}
		},
		Stop: func(ctx context.Context, d deps.Deps) error {
			if a == nil {
				return nil
			}
			return a.Touches.Flush(ctx, d.Store)
		},
	}
}

// From returns the Auth the deps hold as their identifier, or, when a test
// installed another identifier, a new one over the same store, so that the
// identity operations always have the touch tables and throttles.
func From(d deps.Deps) *Auth {
	if a, ok := d.Identifier.(*Auth); ok {
		return a
	}
	return New(d.Store, d.Clock, d.Config.PublicURL, d.SecEvents)
}
