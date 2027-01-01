// Package identity holds the setup, account, connection, enrolment, session,
// token and revocation operations (plan section 4): every identity
// operation of plan section 2's first and third tables, the setup link made
// at start and renewed while no operator exists, the session sweep, and the
// identity rows-against-events checks.
//
// Every operation here locks the instance stream; those that end sessions
// also lock each workspace the sessions act in, by ascending id, so that a
// write a session has in flight commits before its end.
package identity

import (
	"context"
	"slices"
	"sync"
	"time"

	"baton/internal/auth"
	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/registry"
)

// The scheduled jobs' intervals (plan section 4).
const (
	SweepEvery     = time.Minute
	SetupLinkEvery = time.Minute
	// RequestSweepEvery is how often expired enrolment requests are swept,
	// RequestRetention after they expired (finding r-12).
	RequestSweepEvery = time.Hour
	RequestRetention  = 24 * time.Hour
)

// svc is the identity operations' shared state.
type svc struct {
	once sync.Once
	d    deps.Deps
	a    *auth.Auth
	// startedAt is when this process took the identity module up, on the
	// server's clock: the session sweep counts a lapse in listening from
	// no earlier, so a restart after downtime tells no one before each
	// agent's baton wait has had its chance to reconnect.
	startedAt int64
}

func (s *svc) init(d deps.Deps) {
	s.once.Do(func() {
		s.d = d
		s.a = auth.From(d)
		s.startedAt = d.Clock.NowMs()
	})
}

func (s *svc) engine() *core.Engine { return s.d.Core }

func (s *svc) publicURL() string { return s.d.Config.PublicURL }

// Module returns the package's plug-in for internal/app.
func Module() deps.Module {
	s := &svc{}
	return deps.Module{
		Name: "identity",
		Bind: func(r *registry.Registry, d deps.Deps) {
			s.init(d)
			s.bind(r)
		},
		Jobs: func(d deps.Deps) []deps.Job {
			s.init(d)
			return []deps.Job{
				{Name: "identity.session_sweep", Every: SweepEvery, Run: s.sweep},
				{Name: "identity.setup_link", Every: SetupLinkEvery, Run: s.renewSetupLink},
				{Name: "identity.request_sweep", Every: RequestSweepEvery, Run: s.sweepRequests},
			}
		},
		Checks: slices.Concat(checks(), grantAudit(), workspaceGrantAudit(), makerAudit(), archiveAudit()),
		Start: func(ctx context.Context, d deps.Deps) error {
			s.init(d)
			return s.startSetupLink(ctx)
		},
	}
}

// bind binds every identity operation.
func (s *svc) bind(r *registry.Registry) {
	s.bindAccount(r)
	s.bindPerson(r)
	s.bindAgent(r)
	s.bindConnection(r)
	s.bindAddWorkspace(r)
	s.bindSession(r)
	s.bindToken(r)
	s.bindEnrolment(r)
	s.bindGrant(r)
	s.bindWorkspaceGrant(r)
	s.bindProvisionWorkspace(r)
	s.bindArchive(r)
}
