// Package deps is what feature packages receive from the wiring: the store,
// the engine, the clock, the config and the watermark, and the slots for the
// identifier and the security-event stream. Each feature package exports
// one Module; internal/app calls them in a fixed order (secevent, auth,
// identity, workspace, seed, ticket, feed): every Provide, then it builds
// core, then every Bind, then every Start, then it serves and runs the jobs.
// So the wiring never changes when a feature arrives.
//
// deps sits below app, so a feature never imports app (plan section 12).
package deps

import (
	"context"
	"log/slog"
	"net/http"
	"net/netip"
	"time"

	"baton/internal/check"
	"baton/internal/clock"
	"baton/internal/config"
	"baton/internal/core"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/watermark"
)

// Deps is what a feature package's Module receives.
type Deps struct {
	Store *store.Store
	Core  *core.Engine
	Clock clock.Clock
	// Uptime is when the server was away, from its start on (app.New).
	Uptime    *clock.Uptime
	Config    config.Config
	Watermark *watermark.Hub
	// Identifier is filled by auth's Provide.
	Identifier core.Identifier
	// SecEvents is filled by secevent's Provide.
	SecEvents core.SecEvents
	// Logger is the server's log (app.Options.Logger); nil means
	// slog.Default.
	Logger *slog.Logger
	// CLIDownload is filled by app: how many milliseconds the client at
	// addr waits before it may download one more CLI build from /cli/, zero
	// to serve it now (--cli-download-rate an hour for each client address).
	// nil limits nothing.
	CLIDownload func(addr netip.Addr, nowMs int64) (waitMs int64)
	// Pages is filled by attach's Provide: the handler of /pages/, which
	// serves a page's files (R400). nil serves no page.
	Pages http.Handler
}

// Job is a scheduled task: the session sweep, the touch-table flush, the
// setup-link renewal.
type Job struct {
	Name  string
	Every time.Duration
	Run   func(ctx context.Context) error
}

// Module is how a feature package plugs in. Every field but Name may be nil.
type Module struct {
	Name string
	// Provide fills the Deps slot the package implements, before core is
	// built.
	Provide func(d *Deps)
	// Bind binds the package's operations' handlers.
	Bind func(r *registry.Registry, d Deps)
	// Jobs returns the package's scheduled jobs.
	Jobs func(d Deps) []Job
	// Checks are the package's rows-against-events checks.
	Checks []check.Check
	// Start runs after migrating, before serving: the first-start seed, the
	// setup link and its file.
	Start func(ctx context.Context, d Deps) error
	// Stop runs at shutdown, in reverse module order, after the HTTP server
	// and the jobs have stopped and before the store closes: the final flush
	// of aggregated security events and of the touch tables.
	Stop func(ctx context.Context, d Deps) error
	// Ready reports, for /readyz, whether what the package needs to serve
	// answers: nil when it does, else why not, in words safe to show.
	Ready func(ctx context.Context) error
}
