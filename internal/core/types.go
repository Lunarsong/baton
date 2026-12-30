// Package core is the write path: Execute, the one function every write
// passes (design 1.1). It runs the stages in the design's order around each
// operation's phases (load, authorize, version, rules, apply), takes the lock
// statement on the instance row or a workspace row, reads the clock after
// it, appends hash-chained events, keeps idempotency records without the
// secrets a response showed once, commits without ever cancelling COMMIT, and
// advances the feed's watermark. Reads run detached from the caller on the
// reader pool, in short transactions, under a server-side limit.
//
// core imports no feature package: identity and the security-event stream
// reach it through the Identifier and SecEvents interfaces declared here.
package core

import (
	"context"
	"log/slog"
	"net/netip"
	"sync"
	"time"

	"baton/internal/clock"
	"baton/internal/store"
)

// The credential kinds an Actor carries (Actor.Cred).
const (
	CredWebSession      = "web_session"
	CredSessionToken    = "session_token"
	CredConnectionToken = "connection_token"
	CredPersonalToken   = "personal_token"
	CredSetupLink       = "setup_link"
	CredInvitation      = "invitation"
	CredPasswordReset   = "password_reset"
	CredEnrolmentCode   = "enrolment_code"
	// CredEnrolmentRequest is an enrolment request's code (bt_r_;
	// follow-up plan, section 2): it polls its own request and, once
	// approved, is exchanged for a connection token by connection.enroll.
	CredEnrolmentRequest = "enrolment_request"
	CredSystem           = "system"
	CredSeed             = "seed"
	CredNone             = "none"
)

// The actor kinds (Actor.Kind).
const (
	KindHuman  = "human"
	KindAgent  = "agent"
	KindSystem = "system"
)

// Actor is the identity behind a command, with every layer design 3 names.
// Each event copies it, as at write time (I4).
type Actor struct {
	// ID is the person's or agent's id, or "system".
	ID     string
	Handle string
	// Kind is human, agent or system.
	Kind string
	// Cred is the credential kind (CredWebSession and so on) and
	// CredentialID its row.
	Cred         string
	CredentialID string
	SessionID    string
	ConnectionID string
	HostLabel    string
	// HostReported marks a host label the client reported rather than one
	// an admin enrolled: a human CLI session's ("lead via token on box-d").
	HostReported bool
	// Roles is the acting role per workspace id: an agent session's role in
	// each workspace it acts in. A human acts with all its labels there,
	// read from its membership.
	Roles map[int64]string
	// Operator is the actor's operator flag.
	Operator bool
	// Responsible is the handle of the responsible human (connections).
	Responsible string
	// Client, Model, Harness and HarnessVersion are reported by the client.
	Client, Model, Harness, HarnessVersion string
	// Scopes are a token's scopes ("read", "write"), which stage 2a checks
	// against the spec's Scope; "write" includes "read". nil means the
	// credential carries no scope limit (a web session, a link or a code);
	// an empty list means no scope at all. The identifier fills it for
	// connection, personal and session tokens.
	Scopes []string
	// Workspaces are the workspace ids a token is limited to; a workspace
	// outside them is outside the caller's scope (404). nil means no limit
	// beyond membership. The identifier fills it from the credential's
	// workspace list, and Recheck may refresh it, with Roles, under the lock.
	Workspaces []int64
	// Admin are the workspace ids where an agent holds Admin (BAT-D48 B):
	// there it is a full admin. The identifier fills it for an agent's
	// session and connection tokens, and Recheck refreshes it under the
	// lock. A person's is nil: a person's access is read where it is used.
	Admin map[int64]bool
}

// HoldsAdmin says the actor is an agent that holds Admin in workspace ws
// (BAT-D48 B).
func (a *Actor) HoldsAdmin(ws int64) bool {
	return a != nil && a.Kind == KindAgent && ws != 0 && a.Admin[ws]
}

// System returns the actor of a system write (expiry, the session sweep,
// first-start seeding): it never writes content (design 1.1).
func System(cred string) *Actor {
	if cred == "" {
		cred = CredSystem
	}
	return &Actor{ID: "system", Handle: "system", Kind: KindSystem, Cred: cred}
}

// IsSystem reports whether a is a system actor.
func (a *Actor) IsSystem() bool { return a != nil && a.Kind == KindSystem }

// CredentialInput is what the HTTP layer extracts from a request for stage 1:
// the bearer token, or the cookie with its CSRF token and the origin headers,
// and the client address after the trusted-proxy rule.
type CredentialInput struct {
	// Operation is the operation the request names, which core sets before
	// it calls Identify: a session token's address binding does not hold
	// for session.end, which ends only the token's own session.
	Operation    string
	Method       string
	Bearer       string
	Cookie       string
	CSRF         string
	Origin       string
	SecFetchSite string
	Host         string
	Addr         netip.Addr
	// Via is the local peer whose forwarding header gave Addr, when the
	// server trusts loopback only by default (no --trusted-proxy): any
	// local process could have written it, so Addr is no trust signal
	// (finding r-11). It is unset when Addr is the peer's own, or when a
	// proxy the operator named reported it.
	Via netip.Addr
	// ReadLimit is how long a GET asked that its read may take
	// (Baton-Read-Limit); 0 asks for nothing past the read limit.
	ReadLimit time.Duration
}

// Empty reports whether the request carried no credential at all.
func (c CredentialInput) Empty() bool { return c.Bearer == "" && c.Cookie == "" }

// Identifier resolves credentials (stage 1) and rechecks them under the
// lock (stage 5). The auth package implements it.
//
// Core does the rest of stage 1 and stage 2a itself, from the Actor: it
// never calls Identify for a request with no credential (401), nor for an
// operation whose spec.Creds is exactly registry.None (auth.login runs
// anonymously, ignoring any cookie or bearer token); it admits the
// credential's kind against the spec (a link or code used elsewhere is 401,
// a token on a floor operation 403 human_only, any other kind not listed 403
// access_required); it checks Actor.Scopes and Actor.Workspaces, the
// membership of the spec's workspace (404 when outside it) and the access
// the spec needs; and under the lock it rechecks membership and an agent
// session's acting role (Actor.Roles) after Recheck.
//
// Security events are recorded by whoever originates the refusal. The
// identifier records what Identify and Recheck refuse (authentication
// failures, a token used after revocation or session end, connection_mismatch,
// csrf_failed); core records only the refusals it makes itself (human_only,
// access_required, scope_missing, role_not_held, including those
// Cmd.RequireHuman and Cmd.RequireRole return) and lint refusals by rule id.
type Identifier interface {
	// Identify resolves a credential outside the lock, reading through q
	// (the reader pool). It returns a refusal (401, 403) when the
	// credential is unknown, ended or not trusted: a cookie request
	// without its CSRF token, or a token used from another address.
	Identify(ctx context.Context, q store.Queryer, in CredentialInput) (*Actor, error)
	// Recheck re-reads, through c.Q at c.Now, everything Identify relied
	// on: a credential revoked or a session ended while the command
	// waited is refused. It may refresh c.Actor's Roles, Scopes and
	// Workspaces from the rows it reads; core's membership and role
	// recheck follows it. Writes call it under the lock; a long-poll calls
	// it between waits (ReadCmd.Recheck).
	Recheck(ctx context.Context, c *Cmd) error
}

// UnknownHandle is what a failed sign-in records as its attempted handle
// when the handle names no actor: the text typed there is often a
// password, so it is never stored. No handle can take this form.
const UnknownHandle = "(unknown)"

// SecSignedIn is the code of a sign-in's own security event: the stream
// holds refusals, and each sign-in, so an account's sign-in activity and
// its failed sign-ins from new addresses read one table (R207, B3-G7).
const SecSignedIn = "signed_in"

// SecEvent is one entry for the security-event stream (appendix A3): a
// refusal, or a sign-in (SecSignedIn). AttemptedHandle is a failed
// sign-in's handle, when it names an actor, or UnknownHandle. Operation is
// the operation refused, and Object the key of the ticket, decision or
// workspace its path named, as the caller typed it (Check names it only to
// a person in its workspace).
type SecEvent struct {
	Code            string
	RuleID          string
	AttemptedHandle string
	Actor           *Actor
	Addr            netip.Addr
	Operation       string
	Object          string
}

// SecEvents receives security events. The secevent package implements it,
// aggregating per minute outside the lock and the feed; core, httpapi, auth
// and identity's handlers record through it, each the refusals it makes
// (see Identifier), and identity each sign-in.
type SecEvents interface {
	Record(ctx context.Context, e SecEvent)
}

// MemSecEvents keeps security events in memory, for tests and for a server
// with no secevent module.
type MemSecEvents struct {
	mu     sync.Mutex
	events []SecEvent
	max    int
}

// NewMemSecEvents returns an empty in-memory stream that keeps at most the
// latest 10,000 events.
func NewMemSecEvents() *MemSecEvents { return &MemSecEvents{max: 10000} }

// Record keeps e.
func (m *MemSecEvents) Record(_ context.Context, e SecEvent) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.events) >= m.max {
		m.events = append(m.events[:0], m.events[1:]...)
	}
	m.events = append(m.events, e)
}

// Events returns a copy of what was recorded.
func (m *MemSecEvents) Events() []SecEvent {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]SecEvent(nil), m.events...)
}

// Instance names the instance stream in EventIn.Stream, where 0 means the
// spec's own stream.
const Instance int64 = -1

// EventIn is one event a command appends (c.Emit).
type EventIn struct {
	// Stream is 0 for the spec's stream, Instance for the instance stream,
	// or a workspace id, which the command must already have locked.
	Stream int64
	// Type is the past tense of the operation (appendix A10).
	Type       string
	ObjectType string
	ObjectID   string
	// VersionAfter is the object's version after the change.
	VersionAfter int64
	TicketIDs    []string
	// Payload is any value canonical JSON can encode: integers, never
	// floats.
	Payload any
	// Actor overrides the command's actor, for a system event.
	Actor *Actor
	// Audience names the parties the event is addressed to (slice 2c plan,
	// section 2; ruling 20): "actor:<id>", "role:<label>" or "any_human".
	// Emit writes one event_audience row for each, in the command, outside
	// the hash: a route, not history, which addressed_to=me reads. It only
	// narrows what a party may read, never grants a read. Only a
	// workspace's events carry one.
	Audience []string
	// Unaddressed names the tickets for whoever reads their events, and
	// tells no one: no AudienceFunc adds a party, so the event wakes neither
	// a ticket's assignees nor its holder.
	Unaddressed bool
}

// Reply is a command's response.
type Reply struct {
	// Status is the HTTP status: the spec's success status, or 200 for a
	// replay.
	Status int
	// Body is the response body as canonical JSON. A replay's body is the
	// stored response marked "replayed": true, with "withheld" naming any
	// secret field it lacks.
	Body []byte
	// Value is the handler's output (*O) for a fresh response; nil for a
	// replay.
	Value any
	// Replayed marks a committed retry answered from its idempotency record.
	Replayed bool
	// Withheld names the secret fields a replay lacks.
	Withheld []string
	// Caller is the actor the reply answers, as stage 1 resolved it, so the
	// HTTP layer adds a session token's notices to its reply (slice 3 plan,
	// section 2). nil when no actor was resolved.
	Caller *Actor
}

// Config configures an Engine.
type Config struct {
	// LockTimeout is the lock budget: it bounds a write's whole wait for the
	// right to write (design 1.3: 5 s).
	LockTimeout time.Duration
	// WriteTimeout is the server-side limit on a whole write (ruling R5:
	// 15 s). Its deadline is checked just before COMMIT, which it never
	// interrupts.
	WriteTimeout time.Duration
	// ReadTimeout bounds one short read (G16: 5 s).
	ReadTimeout time.Duration
	// LongRead bounds a read that asks for more than ReadTimeout (30 s;
	// longread.go).
	LongRead time.Duration
	// Clock is read once per write, after the lock. Defaults to the wall
	// clock.
	Clock clock.Clock
	// Limit is A13's rate limiter, which app sets (ratelimit): asked once
	// an operation's caller is identified, with the writes it counts (one
	// for a write, none for a read; a batch's items count as they run), and
	// a refusal stops the operation there. nil limits nothing.
	Limit func(a *Actor, writes int, now int64) error
	// Hooks are test-only pause points; nil in normal use.
	Hooks *Hooks
	// Logger is the server's log; nil logs to slog's default.
	Logger *slog.Logger
}

func (c *Config) defaults() {
	if c.LockTimeout <= 0 {
		c.LockTimeout = 5 * time.Second
	}
	if c.WriteTimeout <= 0 {
		c.WriteTimeout = 15 * time.Second
	}
	if c.ReadTimeout <= 0 {
		c.ReadTimeout = 5 * time.Second
	}
	if c.LongRead <= 0 {
		c.LongRead = 30 * time.Second
	}
	if c.Clock == nil {
		c.Clock = clock.Wall{}
	}
}

// Hooks let tests stop a command at a chosen point to force an
// interleaving. Each receives the operation's name.
type Hooks struct {
	// WriteTimeout gives an operation its own write time-out in place of
	// Config.WriteTimeout; zero keeps the configured one, and with one below
	// zero the time is over before the write starts. The soak gives its
	// timed remap at the cap a longer one than its other writes (R189).
	WriteTimeout func(op string) time.Duration

	BeforePrepare func(op string) // just before a write's Prepare phase (a handler without one runs nothing)
	BeforeLock    func(op string) // after identification, validation, the first idempotency lookup, the lint and Prepare
	AfterLock     func(op string) // after the lock statements and the clock read
	AfterRecheck  func(op string) // after the credential recheck under the lock
	BeforeCommit  func(op string) // after the phases and the event append
	AtCommit      func(op string) // after the deadline check, just before COMMIT
	BeforeAdvance func(op string) // after COMMIT returned, before the watermark moves
}
