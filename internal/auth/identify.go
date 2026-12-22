package auth

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"baton/internal/api"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
)

// The guards of stage 1 and the recheck (plan section 9), each with the
// test that fails without it.
var (
	guardCSRF                = guard.Declare("csrf_token", "a cookie request other than GET is accepted without its CSRF token")
	guardAddressBinding      = guard.Declare("address_binding", "a session token is accepted from any client address")
	guardEndAnyAddress       = guard.Declare("end_any_address", "session.end is held to the session token's address binding, so an agent whose address changed cannot end its session and is stuck until a human revokes it")
	guardTwoAddress          = guard.Declare("two_address", "a connection token is accepted from a second address within a minute")
	guardSessionExpiry       = guard.Declare("session_expiry", "a session token is accepted after its 24 hours")
	guardWebIdle             = guard.Declare("web_idle", "a web session is accepted after 12 hours unseen")
	guardUnseenSparesHolders = guard.Declare("unseen_spares_holders",
		"a session unseen past its idle limit is refused though it holds a live claim, so a holder quiet in a long build cannot renew or release the claim that still blocks others")
	guardWebAbsolute   = guard.Declare("web_absolute", "a web session is accepted after its 30 days")
	guardCodeSingleUse = guard.Declare("code_single_use", "an enrolment code is accepted after it was used")
	guardCodeExpiry    = guard.Declare("code_expiry", "an enrolment code is accepted after its 15 minutes")
	guardCodeAttempts  = guard.Declare("code_attempts", "an enrolment code stays valid after 5 failed attempts")
	guardLinkSingleUse = guard.Declare("link_single_use", "a setup, invitation or reset link is accepted after it was used")
	guardLinkExpiry    = guard.Declare("link_expiry", "a setup, invitation or reset link is accepted after it expired")
	guardTokenRevoke   = guard.Declare("token_revoke", "a revoked personal token is still accepted")
	// The slice 2b follow-up (follow-up plan, section 4): an enrolment
	// request's code is exchanged once.
	guardRequestSingleUse = guard.Declare("request_single_use",
		"an enrolment request's code is accepted after its connection token was picked up")
)

// Credential lifetimes and limits (plan section 4, appendix A3).
const (
	// SessionLife is a session token's longest life, and Unseen ends a
	// session token's session after this long without a request; the CLI
	// states both, so they live in internal/api.
	SessionLife = api.SessionLife
	Unseen      = api.SessionUnseen
	// CodeLife is an enrolment code's life, and CodeAttempts how many
	// wrong secrets void it.
	CodeLife     = 15 * time.Minute
	CodeAttempts = 5
	// SetupLinkLife and PasswordLinkLife are the links' lives.
	SetupLinkLife    = time.Hour
	PasswordLinkLife = 24 * time.Hour
	// TwoAddressWindow is the connection token's two-address window.
	TwoAddressWindow = time.Minute
)

// The session ends' reasons (plan section 4).
const (
	EndEnded             = "ended"
	EndRevoked           = "revoked"
	EndConnectionRevoked = "connection_revoked"
	EndTokenRevoked      = "token_revoked"
	EndActorDisabled     = "actor_disabled"
	// EndScopesNarrowed: connection.update took a scope away from the
	// session's connection (ruling R82d).
	EndScopesNarrowed = "scopes_narrowed"
	EndUnseen         = "unseen"
	EndExpired        = "expired"
	// EndWorkspaceArchived: workspace.archive archived a workspace the
	// session acted in (R364).
	EndWorkspaceArchived = "workspace_archived"
)

// Auth identifies credentials (stage 1) and rechecks them under the lock
// (stage 5): it implements core.Identifier. It also keeps the touch tables'
// buffer and the login and enrolment throttles, which the identity
// operations share.
//
// Auth records in the security-event stream every refusal it returns, with
// what it knows of the actor and the client address (coordinator ruling:
// whoever originates a refusal records it).
type Auth struct {
	Store *store.Store
	Clock clock.Clock
	// PublicURL is the server's own origin: links and cookies use it.
	PublicURL string
	Sec       core.SecEvents
	Touches   *Touches
	// Login throttles sign-ins per account and per client address;
	// Enrol throttles enrolment attempts per client address. Known holds
	// the addresses each account signed in from, which its account
	// back-off lets through.
	Login *Throttle
	Enrol *Throttle
	Known *KnownAddresses
	// Requests admits enrolment requests per address prefix, Polls paces
	// each request's polls, and Misses backs off a web session whose user
	// codes and request ids name no request it can see (follow-up plan,
	// section 4).
	Requests *Window
	Polls    *Polls
	Misses   *Throttle
}

// New returns an identifier over st. sec may be nil.
func New(st *store.Store, clk clock.Clock, publicURL string, sec core.SecEvents) *Auth {
	if clk == nil {
		clk = clock.Wall{}
	}
	if sec == nil {
		sec = core.NewMemSecEvents()
	}
	return &Auth{Store: st, Clock: clk, PublicURL: publicURL, Sec: sec, Touches: NewTouches(), Login: NewThrottle(), Enrol: NewThrottle(),
		Known: NewKnownAddresses(), Requests: NewRequestWindow(), Polls: NewPolls(), Misses: NewMisses()}
}

// Cred is a credential row as Identify and Recheck read it, joined with
// what it hangs from: its actor, connection, session and parent.
type Cred struct {
	ID, Kind, ActorID, ConnectionID, SessionID, ParentID string
	Scopes, Workspaces                                   string
	ExpiresAt, UsedAt, RevokedAt                         sql.NullInt64
	BoundAddress                                         string
	FailedAttempts                                       int64
	SecretHash                                           string

	Handle, ActorKind string
	Operator          bool
	DisabledAt        sql.NullInt64

	HostLabel, Binding, Responsible, InstallID string
	ConnectionRevokedAt                        sql.NullInt64

	SessionKind, ActingRoles, SessionResponsible string
	StartedAt, SessionExpiresAt                  int64
	EndedAt                                      sql.NullInt64
	EndReason                                    string
	Client, Model, Harness, HarnessVersion       string
	ReportedHostLabel                            string

	ParentKind                       string
	ParentRevokedAt, ParentExpiresAt sql.NullInt64
}

const credSelect = `SELECT c.id, c.kind, COALESCE(c.actor_id, ''), COALESCE(c.connection_id, ''), COALESCE(c.session_id, ''), c.parent_id,
	c.scopes, c.workspaces, c.expires_at, c.used_at, c.revoked_at, c.bound_address, c.failed_attempts, c.secret_hash,
	COALESCE(p.handle, ''), COALESCE(p.kind, ''), COALESCE(p.operator, 0), p.disabled_at,
	COALESCE(m.host_label, ''), COALESCE(m.address_binding, ''), COALESCE(mr.handle, ''), COALESCE(m.install_id, ''), m.revoked_at,
	COALESCE(s.kind, ''), COALESCE(s.acting_roles, '{}'), COALESCE(sr.handle, ''), COALESCE(s.started_at, 0), COALESCE(s.expires_at, 0),
	s.ended_at, COALESCE(s.end_reason, ''), COALESCE(s.client, ''), COALESCE(s.model, ''), COALESCE(s.harness, ''),
	COALESCE(s.harness_version, ''), COALESCE(s.reported_host_label, ''),
	COALESCE(pc.kind, ''), pc.revoked_at, pc.expires_at
	FROM credential c
	LEFT JOIN actor p ON p.id = c.actor_id
	LEFT JOIN connection m ON m.id = c.connection_id
	LEFT JOIN actor mr ON mr.id = m.responsible_human
	LEFT JOIN session s ON s.id = c.session_id
	LEFT JOIN actor sr ON sr.id = s.responsible_human
	LEFT JOIN credential pc ON pc.id = c.parent_id`

// ReadCred reads a credential by its id (where "c.id = ?") or by its
// secret's hash (where "c.secret_hash = ?"). A missing row is
// store.IsNoRows.
func ReadCred(ctx context.Context, q store.Queryer, where string, arg any) (*Cred, error) {
	return scanCred(q.QueryRowContext(ctx, credSelect+" WHERE "+where, arg))
}

// scanCred reads one row of credSelect.
func scanCred(row interface{ Scan(...any) error }) (*Cred, error) {
	var r Cred
	var operator int64
	err := row.Scan(
		&r.ID, &r.Kind, &r.ActorID, &r.ConnectionID, &r.SessionID, &r.ParentID,
		&r.Scopes, &r.Workspaces, &r.ExpiresAt, &r.UsedAt, &r.RevokedAt, &r.BoundAddress, &r.FailedAttempts, &r.SecretHash,
		&r.Handle, &r.ActorKind, &operator, &r.DisabledAt,
		&r.HostLabel, &r.Binding, &r.Responsible, &r.InstallID, &r.ConnectionRevokedAt,
		&r.SessionKind, &r.ActingRoles, &r.SessionResponsible, &r.StartedAt, &r.SessionExpiresAt,
		&r.EndedAt, &r.EndReason, &r.Client, &r.Model, &r.Harness, &r.HarnessVersion, &r.ReportedHostLabel,
		&r.ParentKind, &r.ParentRevokedAt, &r.ParentExpiresAt)
	if err != nil {
		return nil, err
	}
	r.Operator = operator == 1
	return &r, nil
}

// sessioned reports whether the credential belongs to a session.
func (r *Cred) sessioned() bool { return r.Kind == "web_session" || r.Kind == "session_token" }

// link reports whether the credential is a single-use link.
func (r *Cred) link() bool {
	return r.Kind == "setup_link" || r.Kind == "invitation" || r.Kind == "password_reset"
}

// partial is what a refusal records of a credential's actor before it is
// accepted.
func (r *Cred) partial() *core.Actor {
	return &core.Actor{ID: r.ActorID, Handle: r.Handle, Kind: r.ActorKind, Cred: credKinds[r.Kind],
		CredentialID: r.ID, SessionID: r.SessionID, ConnectionID: r.ConnectionID, HostLabel: r.HostLabel}
}

// opSessionEnd is the one operation a session token may send from another
// address than the one its session started from.
const opSessionEnd = "session.end"

// Identify resolves the request's credential at the clock's now (stage 1).
// A bearer token wins over a cookie, which is then ignored. Every refusal
// is recorded in the security-event stream.
func (a *Auth) Identify(ctx context.Context, q store.Queryer, in core.CredentialInput) (*core.Actor, error) {
	now := a.Clock.NowMs()
	actor, known, err := a.identify(ctx, q, in, now)
	if err != nil {
		a.record(ctx, err, known, in.Addr, in.Operation)
		return nil, err
	}
	return actor, nil
}

func (a *Auth) identify(ctx context.Context, q store.Queryer, in core.CredentialInput, now int64) (*core.Actor, *core.Actor, error) {
	secret, cookie := in.Bearer, false
	if secret == "" {
		secret, cookie = in.Cookie, true
	}
	if secret == "" {
		return nil, nil, problem.Unauthenticated("The request carries no credential.")
	}
	kind := TokenKind(secret)
	switch {
	case cookie && kind != KindWeb:
		return nil, nil, problem.Unauthenticated("The session cookie holds no web session; sign in again.")
	case !cookie && kind == KindWeb:
		return nil, nil, problem.Unauthenticated("A web session travels only as its cookie, never as a bearer token.")
	case kind == "":
		return nil, nil, problem.Unauthenticated("The bearer token is not a Baton token.")
	case kind == KindCode, kind == KindRequest:
		return a.identifyCode(ctx, q, kind, secret, in.Addr, now)
	}
	r, err := ReadCred(ctx, q, "c.secret_hash = ?", clock.TokenHash(secret))
	if store.IsNoRows(err) {
		return nil, nil, problem.Unauthenticated("The credential is not known.")
	}
	if err != nil {
		return nil, nil, err
	}
	known := r.partial()
	if r.Kind != rowKinds[kind] {
		return nil, known, problem.Unauthenticated("The credential is not known.")
	}
	actor, err := a.resolve(ctx, q, r, now)
	if err != nil {
		return nil, known, err
	}
	switch r.Kind {
	case "web_session":
		if !safeMethod(in.Method) && !CSRFValid(secret, in.CSRF) && !guardCSRF.Off() {
			return nil, known, problem.CSRFFailed("A cookie-authenticated " + methodName(in.Method) +
				" needs the session's CSRF token in X-CSRF-Token; this one has none or another session's.")
		}
	case "session_token":
		binding := r.Binding
		if binding == "" {
			binding = BindSubnet // a human CLI session has no connection
		}
		// session.end is sent from any address: it ends only the token's
		// own session, which only lowers what the token can do, so an agent
		// whose address changed ends its session from the new one before
		// starting another there (appendix A3; finding
		// cli-address-change-strands).
		ending := in.Operation == opSessionEnd && !guardEndAnyAddress.Off()
		if !ending && !SameAddress(binding, r.BoundAddress, in.Addr) && !guardAddressBinding.Off() {
			p := problem.ConnectionMismatch(fmt.Sprintf("Session %s is bound to the address it started from; this request comes from %s (binding %s).",
				clock.ShortID(r.SessionID), addrText(in.Addr), binding),
				"End it from here with session.end, which any address may send, then start a new session from this address: baton session start --replace does both.",
				problem.WhoCan{Kind: actor.Kind, Credential: core.CredSessionToken, Actors: []string{}})
			return nil, known, p
		}
	case "connection_token":
		if err := a.twoAddress(ctx, q, r, in.Addr, now); err != nil {
			return nil, known, err
		}
	}
	a.touch(r, in.Addr, now)
	return actor, known, nil
}

// identifyCode resolves an enrolment code, bt_e_<credential id>_<secret>,
// or an enrolment request's code, bt_r_<credential id>_<secret> (kind
// KindCode or KindRequest): the id names the code, so a wrong secret
// counts against it, and 5 void it. An unknown id, or a code that is not
// one, is throttled per client address.
func (a *Auth) identifyCode(ctx context.Context, q store.Queryer, kind, code string, addr netip.Addr, now int64) (*core.Actor, *core.Actor, error) {
	what := "enrolment code"
	if kind == KindRequest {
		what = "enrolment request's code"
	}
	key := "enrol:" + ThrottleKey(addr)
	if wait := a.Enrol.Wait(key, now); wait > 0 {
		p := problem.RateLimited("Too many failed enrolment attempts from this address.", wait)
		p.Fix = "Wait for retry_after_ms, then resend with the code exactly as shown; an admin can issue a new one with connection.reissue_code."
		return nil, nil, p
	}
	id, ok := credentialIDOf(code, kind)
	if !ok {
		a.Enrol.Fail(key, now)
		return nil, nil, problem.Unauthenticated(fmt.Sprintf("The %s is not well formed: it reads bt_%s_<id>_<secret>.", what, kind))
	}
	r, err := ReadCred(ctx, q, "c.id = ?", id)
	if store.IsNoRows(err) || (err == nil && r.Kind != rowKinds[kind]) {
		a.Enrol.Fail(key, now)
		return nil, nil, problem.Unauthenticated("The " + what + " is not known.")
	}
	if err != nil {
		return nil, nil, err
	}
	known := r.partial()
	if subtle.ConstantTimeCompare([]byte(clock.TokenHash(code)), []byte(r.SecretHash)) != 1 {
		a.Enrol.Fail(key, now)
		if r.FailedAttempts < CodeAttempts {
			if err := a.failAttempt(ctx, r.ID); err != nil {
				return nil, known, err
			}
		}
		left := CodeAttempts - r.FailedAttempts - 1
		detail := "The " + what + "'s secret is wrong."
		if left <= 0 {
			detail += " The code is now void after 5 failed attempts."
		}
		return nil, known, problem.Unauthenticated(detail)
	}
	actor, err := a.resolve(ctx, q, r, now)
	if err != nil {
		a.Enrol.Fail(key, now)
		return nil, known, err
	}
	return actor, known, nil
}

// failAttempt counts a wrong secret against an enrolment code, outside the
// write path: like the touch tables, a code's failed attempts are
// bookkeeping without an event (plan section 4).
func (a *Auth) failAttempt(ctx context.Context, id string) error {
	return Bookkeep(ctx, a.Store, func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE credential SET failed_attempts = failed_attempts + 1 WHERE id = ? AND failed_attempts < ?", id, CodeAttempts)
		return err
	})
}

// twoAddress refuses a connection token used from a second address within a
// minute of its last use, compared under the connection's binding (A3).
func (a *Auth) twoAddress(ctx context.Context, q store.Queryer, r *Cred, addr netip.Addr, now int64) error {
	if guardTwoAddress.Off() || r.Binding == BindOff {
		return nil
	}
	last, ok, err := a.Touches.LastUse(ctx, q, r.ID)
	if err != nil || !ok || last.Address == "" || now-last.At >= TwoAddressWindow.Milliseconds() {
		return err
	}
	if SameAddress(r.Binding, last.Address, addr) {
		return nil
	}
	return problem.ConnectionMismatch(fmt.Sprintf("The connection token of %s on %s was used from another address %ds ago; a copy in use elsewhere is refused.",
		r.Handle, r.HostLabel, (now-last.At)/1000),
		"Use the connection token from one place only; if this is its host, retry after a minute. If it was copied, ask the responsible human to revoke the connection.",
		problem.WhoCan{Kind: core.KindHuman, Credential: core.CredWebSession, Access: []string{"admin"}, Actors: nonEmpty(r.Responsible)})
}

// touch records a use of the credential (and of the token a session token
// was started from) and a sighting of its session, in memory.
func (a *Auth) touch(r *Cred, addr netip.Addr, now int64) {
	u := Use{At: now, Address: AddrString(addr)}
	a.Touches.Used(r.ID, u)
	if r.ParentID != "" {
		a.Touches.Used(r.ParentID, u)
	}
	if r.SessionID != "" {
		a.Touches.Seen(r.SessionID, now)
	}
}

// Recheck re-reads the command's credential through c.Q at c.Now, under
// the lock for a write and on the reader pool for a long-poll: a credential
// revoked or a session ended while the command waited is refused. It
// refreshes the actor's roles, scopes and workspaces from the rows.
func (a *Auth) Recheck(ctx context.Context, c *core.Cmd) error {
	actor := c.Actor
	if actor == nil || actor.CredentialID == "" {
		return nil
	}
	r, err := ReadCred(ctx, c.Q, "c.id = ?", actor.CredentialID)
	if store.IsNoRows(err) {
		err = problem.Unauthenticated("The credential no longer exists.")
	}
	if err == nil {
		var fresh *core.Actor
		if fresh, err = a.resolve(ctx, c.Q, r, c.Now); err == nil {
			actor.Roles, actor.Scopes, actor.Workspaces, actor.Operator = fresh.Roles, fresh.Scopes, fresh.Workspaces, fresh.Operator
			actor.Admin = fresh.Admin
			return nil
		}
	}
	if problem.As(err) != nil {
		a.record(ctx, err, actor, c.Cred.Addr, c.Cred.Operation)
	}
	return err
}

// resolve checks that a credential is live at now, with everything it
// hangs from, and builds its actor. A session token or web session whose
// session has ended gets 401 session_ended with the end reason; a revoked or
// expired connection or personal token gets 401 token_revoked; any other dead
// credential 401 unauthenticated.
func (a *Auth) resolve(ctx context.Context, q store.Queryer, r *Cred, now int64) (*core.Actor, error) {
	cred, ok := credKinds[r.Kind]
	if !ok {
		return nil, problem.Unauthenticated("The credential is of no kind a request carries.")
	}
	actor := &core.Actor{ID: r.ActorID, Handle: r.Handle, Kind: r.ActorKind, Cred: cred, CredentialID: r.ID,
		Operator: r.Operator && r.ActorKind == core.KindHuman}
	if r.link() {
		return actor, a.checkLink(r, now, actor)
	}
	if r.Kind == "enrolment_code" {
		actor.ConnectionID, actor.HostLabel, actor.Responsible = r.ConnectionID, r.HostLabel, r.Responsible
		return actor, checkCode(r, now)
	}
	if r.Kind == "enrolment_request" {
		// A pending request's code names no actor or connection: it is
		// inert until a human approves it, which fills both (follow-up
		// plan, section 4).
		actor.ConnectionID, actor.HostLabel, actor.Responsible = r.ConnectionID, r.HostLabel, r.Responsible
		return actor, checkRequest(r)
	}
	if r.sessioned() {
		if err := a.checkSession(ctx, q, r, now); err != nil {
			return nil, err
		}
		actor.SessionID = r.SessionID
		actor.Client, actor.Model, actor.Harness, actor.HarnessVersion = r.Client, r.Model, r.Harness, r.HarnessVersion
		actor.Responsible = r.SessionResponsible
		if r.Kind == "web_session" {
			actor.Client = "web"
		}
	} else {
		if err := r.tokenDead(now); err != nil {
			return nil, err
		}
		actor.Responsible = r.Responsible
	}
	if r.ConnectionID != "" {
		actor.ConnectionID, actor.HostLabel = r.ConnectionID, r.HostLabel
	} else if r.ReportedHostLabel != "" {
		actor.HostLabel, actor.HostReported = r.ReportedHostLabel, true
	}
	if r.Kind != "web_session" {
		if err := r.limit(actor); err != nil {
			return nil, err
		}
	}
	if r.Kind == "session_token" {
		roles, err := ActingRoles(r.ActingRoles)
		if err != nil {
			return nil, fmt.Errorf("session %s acting_roles: %w", r.SessionID, err)
		}
		actor.Roles = roles
	}
	if r.ActorKind == core.KindAgent {
		var err error
		if actor.Admin, err = AgentAdmin(ctx, q, r.ActorID); err != nil {
			return nil, err
		}
		actor.Admin = withinToken(actor.Admin, actor.Workspaces)
	}
	return actor, nil
}

// tokenDead refuses a connection or personal token that no longer signs
// in at now: its actor disabled, its connection or itself revoked, or past
// its expiry. Nil while it does.
func (r *Cred) tokenDead(now int64) error {
	switch {
	case r.DisabledAt.Valid:
		return problem.TokenRevoked(r.Handle + ", whose token this is, is disabled.")
	case r.ConnectionRevokedAt.Valid:
		return problem.TokenRevoked(fmt.Sprintf("Connection %s (%s) was revoked.", clock.ShortID(r.ConnectionID), r.HostLabel))
	case r.RevokedAt.Valid && (r.Kind != "personal_token" || !guardTokenRevoke.Off()):
		return problem.TokenRevoked("")
	case r.ExpiresAt.Valid && now >= r.ExpiresAt.Int64:
		return problem.TokenRevoked("The token expired.")
	}
	return nil
}

// limit gives actor the scopes and workspaces the credential lists.
func (r *Cred) limit(actor *core.Actor) (err error) {
	if actor.Scopes, err = stringList(r.Scopes); err != nil {
		return fmt.Errorf("credential %s scopes: %w", r.ID, err)
	}
	if actor.Workspaces, err = idList(r.Workspaces); err != nil {
		return fmt.Errorf("credential %s workspaces: %w", r.ID, err)
	}
	return nil
}

// ConnectionActors are the agents' live connections at now, by agent id,
// oldest first, each as the actor its token signs in as (resolve), with
// its scopes and workspaces, no role and no Admin. A connection never
// enrolled has no token and is none; one its person has not confirmed
// signs in. It is one read, for a read that says who may act.
func ConnectionActors(ctx context.Context, q store.Queryer, agents []string, now int64) (map[string][]*core.Actor, error) {
	out := map[string][]*core.Actor{}
	if len(agents) == 0 {
		return out, nil
	}
	args := make([]any, len(agents))
	for i, id := range agents {
		args[i] = id
	}
	rows, err := q.QueryContext(ctx, credSelect+` WHERE c.kind = 'connection_token' AND c.revoked_at IS NULL AND c.actor_id IN (?`+
		strings.Repeat(", ?", len(agents)-1)+`) ORDER BY c.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		r, err := scanCred(rows)
		if err != nil {
			return nil, err
		}
		if r.tokenDead(now) != nil {
			continue
		}
		a := &core.Actor{ID: r.ActorID, Handle: r.Handle, Kind: r.ActorKind, Cred: credKinds[r.Kind], CredentialID: r.ID,
			ConnectionID: r.ConnectionID, HostLabel: r.HostLabel, Responsible: r.Responsible}
		if err := r.limit(a); err != nil {
			return nil, err
		}
		out[a.ID] = append(out[a.ID], a)
	}
	return out, rows.Err()
}

// withinToken keeps the workspaces of admin that a token listing ws
// reaches: an agent is a full admin only where it holds Admin and its
// credential acts. A nil ws, which no agent's credential stores, reaches
// none.
func withinToken(admin map[int64]bool, ws []int64) map[int64]bool {
	var out map[int64]bool
	for _, id := range ws {
		if admin[id] {
			if out == nil {
				out = map[int64]bool{}
			}
			out[id] = true
		}
	}
	return out
}

// AgentAdmin reads the workspaces where an agent holds Admin (BAT-D48 B),
// nil when none.
func AgentAdmin(ctx context.Context, q store.Queryer, actor string) (map[int64]bool, error) {
	rows, err := q.QueryContext(ctx, "SELECT workspace_id FROM membership WHERE actor_id = ? AND access = 'admin'", actor)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out map[int64]bool
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		if out == nil {
			out = map[int64]bool{}
		}
		out[id] = true
	}
	return out, rows.Err()
}

// checkSession refuses a session that has ended, or that has passed its
// limits: 24 hours and 30 minutes unseen for a session token, 30 days and
// 12 hours unseen for a web session. A session unseen past its idle limit
// while it holds a live claim is not refused.
func (a *Auth) checkSession(ctx context.Context, q store.Queryer, r *Cred, now int64) error {
	ended := func(reason string) error { return sessionEnded(ctx, q, r, reason) }
	switch {
	case r.SessionKind == "":
		return problem.Unauthenticated("The credential's session no longer exists.")
	case r.EndedAt.Valid:
		return ended(r.EndReason)
	case r.DisabledAt.Valid:
		return ended(EndActorDisabled)
	case r.ConnectionRevokedAt.Valid:
		return ended(EndConnectionRevoked)
	case r.ParentRevokedAt.Valid:
		return ended(EndTokenRevoked)
	case r.RevokedAt.Valid:
		return ended(EndRevoked)
	}
	web := r.Kind == "web_session"
	if now >= r.SessionExpiresAt && (web && !guardWebAbsolute.Off() || !web && !guardSessionExpiry.Off()) {
		return ended(EndExpired)
	}
	idle := Unseen
	if web {
		if guardWebIdle.Off() {
			return nil
		}
		idle = WebIdle
	}
	seen, err := a.Touches.LastSeen(ctx, q, r.SessionID, r.StartedAt)
	if err != nil {
		return err
	}
	if now-seen < idle.Milliseconds() {
		return nil
	}
	if !guardUnseenSparesHolders.Off() {
		// Design 1.3: as the sweep does, a holder quiet in a long build
		// keeps its session while its lease runs, so it can renew or
		// release its claim.
		held, err := HoldsClaim(ctx, q, r.SessionID, now)
		if err != nil || held {
			return err
		}
	}
	return ended(EndUnseen)
}

// HoldsClaim reports whether the session holds a live claim at now: an
// active claim whose lease has not run out (migration 11000). A session
// that does is neither refused nor ended for being unseen (design 1.3).
func HoldsClaim(ctx context.Context, q store.Queryer, session string, now int64) (bool, error) {
	var held int
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM claim WHERE session_id = ? AND state = 'active' AND expires_at > ?`,
		session, now).Scan(&held); err != nil {
		return false, err
	}
	return held > 0, nil
}

// checkLink refuses a setup, invitation or reset link that was used,
// revoked or has expired: each is single use.
func (a *Auth) checkLink(r *Cred, now int64, actor *core.Actor) error {
	if r.Kind == "setup_link" {
		actor.Kind = core.KindHuman // the operator it creates
	}
	what := map[string]string{"setup_link": "setup link", "invitation": "invitation link", "password_reset": "password-reset link"}[r.Kind]
	switch {
	case r.UsedAt.Valid && !guardLinkSingleUse.Off():
		return problem.Unauthenticated("This " + what + " was already used; each link works once.")
	case r.RevokedAt.Valid:
		return problem.Unauthenticated("This " + what + " was replaced by a newer one.")
	case r.ExpiresAt.Valid && now >= r.ExpiresAt.Int64 && !guardLinkExpiry.Off():
		return problem.Unauthenticated("This " + what + " has expired.")
	case r.DisabledAt.Valid:
		return problem.Unauthenticated("The account of this " + what + " is disabled.")
	}
	return nil
}

// SingleUse reports whether a single-use credential of the actor's kind (a
// link or an enrolment code) is refused once used. The identity operations'
// conditional update under the lock follows it too, so that switching off
// link_single_use or code_single_use switches off the whole rule.
func SingleUse(cred string) bool {
	switch cred {
	case core.CredSetupLink, core.CredInvitation, core.CredPasswordReset:
		return !guardLinkSingleUse.Off()
	case core.CredEnrolmentCode:
		return !guardCodeSingleUse.Off()
	case core.CredEnrolmentRequest:
		return !guardRequestSingleUse.Off()
	}
	return true
}

// checkRequest refuses an enrolment request's code that was exchanged for
// its connection token, voided by a pickup from elsewhere or 5 wrong secrets,
// or revoked. Its expiry and its request's state are the operations' to
// judge: enrolment.status answers an expired request 409 request_closed
// and a denied one 403 enrolment_denied, with the reason.
func checkRequest(r *Cred) error {
	switch {
	case r.UsedAt.Valid && !guardRequestSingleUse.Off():
		return problem.Unauthenticated("This enrolment request's code was already exchanged for its connection token; each code works once.")
	case r.FailedAttempts >= CodeAttempts && !guardCodeAttempts.Off():
		return problem.Unauthenticated("This enrolment request's code is void: it was presented from another install id or address, or with a wrong secret 5 times. Ask again with baton enroll --request.")
	case r.RevokedAt.Valid || r.ConnectionRevokedAt.Valid:
		return problem.Unauthenticated("This enrolment request's code was revoked, or its connection was.")
	}
	return nil
}

// checkCode refuses an enrolment code that was used, voided, revoked or has
// expired.
func checkCode(r *Cred, now int64) error {
	switch {
	case r.UsedAt.Valid && !guardCodeSingleUse.Off():
		return problem.Unauthenticated("This enrolment code was already used; each code works once.")
	case r.FailedAttempts >= CodeAttempts && !guardCodeAttempts.Off():
		return problem.Unauthenticated("This enrolment code is void after 5 failed attempts; an admin can issue a new one with connection.reissue_code.")
	case r.RevokedAt.Valid || r.ConnectionRevokedAt.Valid:
		return problem.Unauthenticated("This enrolment code was replaced or its connection revoked.")
	case r.ExpiresAt.Valid && now >= r.ExpiresAt.Int64 && !guardCodeExpiry.Off():
		return problem.Unauthenticated("This enrolment code has expired; an admin can issue a new one with connection.reissue_code.")
	}
	return nil
}

// record writes a refusal to the security-event stream, with the operation
// the request named.
func (a *Auth) record(ctx context.Context, err error, actor *core.Actor, addr netip.Addr, op string) {
	p := problem.As(err)
	if p == nil || a.Sec == nil {
		return
	}
	a.Sec.Record(context.WithoutCancel(ctx), core.SecEvent{Code: p.Code, Actor: actor, Addr: addr, Operation: op})
}

// RecordRefusal writes a refusal the identity operations return to the
// security-event stream: a failed sign-in with the handle it tried, or a
// connection mismatch or role not held at session start.
func (a *Auth) RecordRefusal(ctx context.Context, err error, actor *core.Actor, attemptedHandle string, addr netip.Addr) {
	p := problem.As(err)
	if p == nil || a.Sec == nil {
		return
	}
	a.Sec.Record(context.WithoutCancel(ctx), core.SecEvent{Code: p.Code, Actor: actor, AttemptedHandle: attemptedHandle, Addr: addr})
}

// ActingRoles decodes a session's acting roles: workspace id to role.
func ActingRoles(s string) (map[int64]string, error) {
	var m map[string]string
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		return nil, err
	}
	out := make(map[int64]string, len(m))
	for k, v := range m {
		id, err := strconv.ParseInt(k, 10, 64)
		if err != nil {
			return nil, err
		}
		out[id] = v
	}
	return out, nil
}

// stringList reads a credential's scopes list. An empty value or a JSON null
// is an empty list, never nil: a token's nil Scopes would hold every scope
// (core's scopeRefusal), so a stored null holds none (BAT-250).
func stringList(s string) ([]string, error) {
	out := []string{}
	if s == "" {
		return out, nil
	}
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []string{}
	}
	return out, nil
}

// idList reads a credential's workspace list. An empty value or a JSON null
// is an empty list, never nil: a token's nil Workspaces would reach every
// workspace (core's tokenAllows), so a stored null reaches none (BAT-250).
func idList(s string) ([]int64, error) {
	out := []int64{}
	if s == "" {
		return out, nil
	}
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []int64{}
	}
	return out, nil
}

func safeMethod(m string) bool { return m == "GET" || m == "HEAD" }

func methodName(m string) string {
	if m == "" {
		return "request"
	}
	return m
}

func addrText(a netip.Addr) string {
	if !a.IsValid() {
		return "an unknown address"
	}
	return a.Unmap().String()
}

func nonEmpty(s ...string) []string {
	out := []string{}
	for _, x := range s {
		if x != "" {
			out = append(out, x)
		}
	}
	return out
}
