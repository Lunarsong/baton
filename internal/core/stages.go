package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"baton/internal/clock"
	"baton/internal/guard"
	"baton/internal/lint"
	"baton/internal/mdref"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
)

// The stages Execute runs before and around the operation's phases (design
// 1.1), each with the guard a test switches off to show it matters (plan
// section 9).
var (
	guardFloorOp        = guard.Declare("floor_op", "a floor operation accepts a token it lists instead of refusing all but a human's web session")
	guardTextValidation = guard.Declare("text_validation", "skip stage 2's NUL and UTF-8 checks on every string a request carries")
	guardKeyRequired    = guard.Declare("key_required", "an agent's write that requires an idempotency key (a create, or wait.withdraw) is accepted without one")
	guardTokenScope     = guard.Declare("token_scope", "a token's scopes are not checked against the operation's")
	guardScopeWayOut    = guard.Declare("scope_missing_way_out", "scope_missing names the operation and the scope only: not the connection and its host, that one added works at once, who may add it, nor what an agent asks its person")
	guardPreauthScope   = guard.Declare("preauth_scope", "a workspace outside the caller's membership or token passes stage 2a")
	guardAccessLevel    = guard.Declare("access_level", "the access an operation needs (writer, admin, operator) is not checked")
	guardLintHook       = guard.Declare("lint_hook", "stage 4 skips the redaction lint")
	guardRelint         = guard.Declare("relint_under_lock",
		"a write linted outside the lock is not linted again when the workspace's ruleset moved before the lock, so a rule added meanwhile lets it through")
	guardRoleRecheck    = guard.Declare("role_recheck", "membership, access and an agent's acting role are not rechecked under the lock")
	guardAnonymousLogin = guard.Declare("anonymous_login", "an operation that takes no credential asks the identifier about a cookie or token it carries")
	guardSecRecord      = guard.Declare("core_sec_events", "core records none of the security refusals it makes")
	guardLintMapKeys    = guard.Declare("lint_map_keys", "stage 4 lints map values but not map keys (a config's field names, the keys of a ticket's fields)")
	guardCredKind       = guard.Declare("cred_kind", "a live credential of a kind the operation does not list is admitted (a connection token writing, a personal token used directly)")
	guardFloorScope     = guard.Declare("floor_scope", "a floor refusal names a workspace outside the caller's scope, and looks up who_can there, unlike an unknown key's")
	guardAnswerLint     = guard.Declare("answer_lint",
		"stage 4 skips a decision answer's words (text, comment, reasoning), so a phone card or a batch item stores what the lint refuses")
	guardDecisionStream = guard.Declare("decision_stream",
		"a decision key's workspace is not checked at stage 2a: a caller outside it reaches the operation (ruling R40)")
	guardProposalStream = guard.Declare("proposal_stream",
		"a proposal key's workspace is not checked at stage 2a: a caller outside it reaches the operation (follow-up plan, section 2)")
)

// attempt is what one call learnt on its way through the stages, for the
// security-event stream: who it was, once identified, the refusals core
// itself made, and the rules a lint refusal matched. op and object name
// the operation and the key its path named (refusedObject).
type attempt struct {
	cred CredentialInput
	op   string
	// ws and key are a write's workspace and idempotency key, once known,
	// for the refusal recorder.
	ws        int64
	key       string
	object    string
	actor     *Actor
	limited   bool // the rate limiter counted it: a retried write counts once
	own       []*problem.Problem
	lintRules []string
	// lintFields are the strings stage 4 linted, and lintVersion the
	// workspace's ruleset version they passed, which the command checks
	// again under the lock (slice 4 plan, ruling 5).
	lintFields  []lint.Field
	lintVersion int64
	// hosts are the workspace's live connections' host labels, read when
	// the input takes host marks (markHosts).
	hosts []string
	// passed is set when the call opened an act for people under the
	// coordinators setting, recorded as floor_passed once it commits.
	passed bool
	// adminAgent is set when the floor gate let an agent that holds Admin
	// somewhere through to an operation an Admin agent may call: stage 2a
	// then requires Admin in the call's workspace (BAT-D48 B).
	adminAgent bool
}

// refuse marks p as a refusal core made, which the security-event stream
// records if the call ends with it, and returns it.
func (at *attempt) refuse(p *problem.Problem) *problem.Problem {
	if at != nil && p != nil {
		at.own = append(at.own, p)
	}
	return p
}

// owns reports whether p is a refusal core made in this call: the same
// value, or a copy of it (stage 10 copies the refusal it reports).
func (at *attempt) owns(p *problem.Problem) bool {
	for _, o := range at.own {
		if o == p || (o.Code == p.Code && o.Detail == p.Detail) {
			return true
		}
	}
	return false
}

// CredKindOf is the registry's credential kind an actor's credential is
// admitted as, or 0 for a kind no request carries (system, seed): what the
// human-only floor compares.
func CredKindOf(a *Actor) registry.Cred { return credKind(a) }

// credKind is the registry's credential kind of an actor's credential, or
// 0 for a kind no request carries (system, seed).
func credKind(a *Actor) registry.Cred {
	switch a.Cred {
	case CredWebSession:
		return registry.Web
	case CredSessionToken:
		if a.Kind == KindHuman {
			return registry.CLISession
		}
		return registry.AgentSession
	case CredConnectionToken:
		return registry.Connection
	case CredPersonalToken:
		return registry.Personal
	case CredSetupLink, CredInvitation, CredPasswordReset:
		return registry.Link
	case CredEnrolmentCode:
		return registry.Code
	case CredEnrolmentRequest:
		return registry.Request
	case CredNone:
		return registry.None
	}
	return 0
}

// credLabel names a credential kind in a refusal's detail.
func credLabel(k registry.Cred) string {
	switch k {
	case registry.Web:
		return "web session"
	case registry.AgentSession:
		return "agent session token"
	case registry.CLISession:
		return "human CLI session token"
	case registry.Connection:
		return "connection token"
	case registry.Personal:
		return "personal token"
	case registry.Link:
		return "setup, invitation or reset link"
	case registry.Code:
		return "enrolment code"
	case registry.Request:
		return "enrolment request code"
	}
	return "credential"
}

// credName names a credential kind in who_can.credential.
func credName(k registry.Cred) string {
	switch k {
	case registry.Web:
		return CredWebSession
	case registry.AgentSession, registry.CLISession:
		return CredSessionToken
	case registry.Connection:
		return CredConnectionToken
	case registry.Personal:
		return CredPersonalToken
	case registry.Link:
		return "link"
	case registry.Code:
		return CredEnrolmentCode
	case registry.Request:
		return CredEnrolmentRequest
	}
	return ""
}

// needsWeb reports whether only a human's web session passes: a floor
// operation, or one that lists no other credential.
func needsWeb(spec *registry.Spec) bool {
	return spec.IsFloor() || spec.Creds&^registry.None == registry.Web
}

// identify is stage 1: it resolves the credential, outside the lock, and
// admits its kind for the operation. An operation that takes no credential
// at all (spec.Creds is exactly registry.None: auth.login) runs anonymously
// without asking the identifier, and ignores any cookie or bearer token,
// since a browser sends its old cookie, which may have ended. A call with no
// credential at all is refused without asking the identifier. A system
// actor given to ExecuteAs skips both.
//
// The refusals follow plan section 9's order: a missing, unknown or dead
// credential, or a link or code presented to an operation that is not its
// own, is 401; a live token where only a human's web session passes is 403
// human_only; any other kind the operation does not list is 403
// access_required, whose fix names the credential that would pass.
//
// It returns the actor whenever one was identified, with any refusal of its
// kind, so the refusal is recorded with who made it.
func (e *Engine) identify(ctx context.Context, spec *registry.Spec, shape *registry.Shape, cred CredentialInput, given *Actor, in any, at *attempt) (*Actor, error) {
	if given != nil {
		if given.IsSystem() {
			return given, nil
		}
		if err := e.admit(ctx, spec, shape, given, in, at); err != nil {
			return given, err
		}
		return given, e.limit(spec, given, at)
	}
	if spec.Creds == registry.None && !guardAnonymousLogin.Off() {
		return Anonymous(), nil
	}
	if cred.Empty() {
		return nil, problem.Unauthenticated(spec.Name + " needs a credential: a web session's cookie, or a token sent as Authorization: Bearer.")
	}
	if e.id == nil {
		return nil, problem.Unauthenticated("")
	}
	cred.Operation = spec.Name
	a, err := e.id.Identify(ctx, e.st.R, cred)
	if err != nil {
		return nil, err
	}
	if a == nil {
		return nil, errors.New("the identifier returned no actor and no error")
	}
	if err := e.admit(ctx, spec, shape, a, in, at); err != nil {
		return a, err
	}
	return a, e.limit(spec, a, at)
}

var guardRateRecord = guard.Declare("rate_record",
	"a rate limit's refusal is not recorded in the security-event stream")

// limit asks the rate limiter (A13) about an admitted caller, once an
// attempt: a request, and a write when the operation is one. A batch is a
// request; its items count as they run, one write each. A refusal is
// core's own, so the security-event stream records it (plan section 2).
func (e *Engine) limit(spec *registry.Spec, a *Actor, at *attempt) error {
	if e.cfg.Limit == nil || at.limited {
		return nil
	}
	at.limited = true
	writes := 0
	if spec.IsWrite() && !spec.IsBatch() {
		writes = 1
	}
	err := e.cfg.Limit(a, writes, e.cfg.Clock.NowMs())
	if p := problem.As(err); p != nil && !guardRateRecord.Off() {
		at.refuse(p)
	}
	return err
}

// admit checks an identified credential's kind against the spec.
func (e *Engine) admit(ctx context.Context, spec *registry.Spec, shape *registry.Shape, a *Actor, in any, at *attempt) error {
	k := credKind(a)
	switch k {
	case 0:
		return problem.Unauthenticated("The credential is of no kind a request may carry.")
	case registry.None:
		if spec.Creds.Has(registry.None) {
			return nil
		}
		return problem.Unauthenticated(spec.Name + " needs a credential.")
	case registry.Link, registry.Code, registry.Request:
		if spec.Creds.Has(k) {
			return nil
		}
		return problem.Unauthenticated(fmt.Sprintf("%s is a credential only for its own operation, not for %s.", CapitalArticle(credLabel(k)), spec.Name))
	}
	if needsWeb(spec) && (k != registry.Web || a.Kind != KindHuman) && !guardFloorOp.Off() {
		if adminAgentOpens(spec, a, k) {
			at.adminAgent = true
			return nil
		}
		return at.refuse(e.floorRefusal(ctx, spec, shape, a, in))
	}
	if !spec.Creds.Has(k) && !guardCredKind.Off() {
		return at.refuse(kindRefusal(spec, k))
	}
	return nil
}

var guardAdminAgentGate = guard.Declare("admin_agent_gate",
	"the floor gate admits an agent without Admin in the call's workspace for an Admin-access or template operation")

// AdminAgentOpens says an agent holding Admin may call the operation
// (registry.Spec.AdminAgentOpens).
func AdminAgentOpens(spec *registry.Spec) bool { return spec.AdminAgentOpens() }

// adminAgentOpens says the floor gate lets caller a through to spec for
// stage 2a to check: an agent's session or connection token, the agent
// holding Admin in some workspace, and an operation it may call.
func adminAgentOpens(spec *registry.Spec, a *Actor, k registry.Cred) bool {
	return a.Kind == KindAgent && (k == registry.AgentSession || k == registry.Connection) && len(a.Admin) > 0 && AdminAgentOpens(spec)
}

// adminAgentIn says an agent the floor gate let through holds Admin where
// the call acts and its credential reaches: in its workspace, or, for an
// instance operation, in some workspace, whose handler then checks each
// workspace it names.
func adminAgentIn(spec *registry.Spec, a *Actor, sc *scope) bool {
	if guardAdminAgentGate.Off() {
		return true
	}
	if spec.Stream.Named() {
		return a.HoldsAdmin(sc.ws) && tokenAllows(a, sc.ws)
	}
	for ws := range a.Admin {
		if tokenAllows(a, ws) {
			return true
		}
	}
	return false
}

// floorRefusal is 403 human_only for a floor operation called with anything
// but a human's web session (I14). It names the operation's workspace, and
// who_can the humans there who could, only when the caller is a member and
// its token reaches it. A workspace outside the caller's scope gets exactly
// the refusal of an unknown key, from the same lookups, so the refusal never
// tells which keys exist (appendix B). who_can then names the operators for
// an admin operation, which a token is never shown (WhoCan).
func (e *Engine) floorRefusal(ctx context.Context, spec *registry.Spec, shape *registry.Shape, a *Actor, in any) *problem.Problem {
	q := WhoCanQuery{Kind: KindHuman, Credential: CredWebSession}
	switch spec.Access {
	case registry.Operator:
		q.Operators = true
	case registry.Admin:
		q.Access = []string{"admin"}
	case registry.Writer:
		q.Access = []string{"admin", "member"}
	case registry.Viewer:
		q.Access = []string{"admin", "member", "viewer"}
	}
	where := ""
	sc, err := e.locate(ctx, e.st.R, spec, shape, in)
	inScope := false
	if err == nil && sc.ws >= 0 && spec.Stream.Kind != registry.StreamInstance {
		// The same membership lookup for an unknown key (ws 0, which finds
		// none) as for a workspace that exists.
		m, merr := e.membershipOf(ctx, e.st.R, sc.ws, a.ID)
		inScope = merr == nil && sc.found && sc.ws > 0 && ((m.ok && tokenAllows(a, sc.ws)) || guardFloorScope.Off())
	}
	if inScope {
		q.Workspace, where = sc.ws, " in "+sc.key
	} else if spec.Access == registry.Admin {
		q.Operators = true
	}
	who := e.WhoCan(ctx, e.st.R, a, q)
	p := problem.HumanOnly(fmt.Sprintf("%s is human-only%s; %s.", spec.Name, where, a.Describe()), who)
	// An agent proposes a proposable workspace operation (BAT-155): for
	// whatever workspace key it named, so that the refusal still tells no
	// more of which keys exist (appendix B). An instance operation names
	// no workspace to propose it in; for a new workspace the fix says so in
	// words (BAT-4).
	if pi, ok := in.(ProposalInput); ok && spec.Proposable && pi.ProposalKey() == "" && shape != nil && offersProposal(in) {
		params := shape.PathParams(in)
		if spec.Name == "workspace.create" {
			if fix := proposeWorkspace(a); fix != "" {
				p.Fix = fix
			}
		} else if ws := params["ws"]; ws != "" {
			if h, err := ProposalHash(pi); err == nil {
				way := ProposeWay(a, ws, spec.Name, params, pi.ProposalBody(), fmt.Sprintf("%s:propose:%s:%x", ws, spec.Name, h[:4]), "")
				if way.Fix != "" {
					p.Fix, p.FixCall = way.Fix, way.Call
					fitProposal(p)
				}
			}
		}
	}
	return p
}

// passOrder lists, for each credential kind presented, the kinds to name in
// a refusal's fix, nearest first.
var passOrder = map[registry.Cred][]registry.Cred{
	registry.Connection:   {registry.AgentSession, registry.CLISession, registry.Web, registry.Personal},
	registry.Personal:     {registry.CLISession, registry.AgentSession, registry.Web, registry.Connection},
	registry.Web:          {registry.Personal, registry.CLISession, registry.AgentSession, registry.Connection},
	registry.AgentSession: {registry.Connection, registry.Web, registry.Personal, registry.CLISession},
	registry.CLISession:   {registry.Personal, registry.Web, registry.Connection, registry.AgentSession},
}

// kindRefusal is 403 access_required for a live credential of a kind the
// operation does not list, naming the credential that would pass.
func kindRefusal(spec *registry.Spec, k registry.Cred) *problem.Problem {
	var pass registry.Cred
	for _, c := range append(passOrder[k], registry.Link, registry.Code, registry.Request) {
		if spec.Creds.Has(c) {
			pass = c
			break
		}
	}
	fix := "Use " + Article(credLabel(pass)) + "."
	switch {
	case pass == registry.Link:
		fix = "Send the token of the setup, invitation or reset link you were given as Authorization: Bearer; the web UI's link page does this."
	case pass == registry.Code:
		fix = "Enrol with the code an admin gave you: baton enroll --server URL --code CODE --host-label LABEL."
	case pass == registry.Request:
		fix = "Only the client that asked to enrol sends its request code: baton enroll --request does this, and polls until a human decides."
	case k == registry.Connection && (pass == registry.AgentSession || pass == registry.CLISession):
		fix = "A connection token only starts sessions and reads: run baton session start, then send its session token."
	case k == registry.Personal && (pass == registry.CLISession || pass == registry.AgentSession):
		fix = "A personal token only starts human CLI sessions: run baton session start --token-file FILE, then send its session token."
	case pass == registry.Connection || pass == registry.Personal:
		fix = "Start a session with a connection token (baton session start) or a personal token (baton session start --token-file FILE)."
	case pass == registry.Web:
		fix = "A human does this signed in to the web UI."
	case pass == registry.AgentSession || pass == registry.CLISession:
		fix = "Send the session's own token as Authorization: Bearer."
	}
	p := problem.AccessRequired(fmt.Sprintf("%s does not accept %s.", spec.Name, Article(credLabel(k))),
		problem.WhoCan{Credential: credName(pass), Actors: []string{}})
	p.Fix = fix
	return p
}

// Article puts "a" or "an" before a word a refusal names: a credential's
// label, an entry's type or state, the kind of a wait or of an answer. It
// goes by the first letter, which is right for the server's own words; a
// workspace's (a ticket type "user story", "hourly") it may get wrong.
func Article(word string) string {
	if word != "" && strings.ContainsRune("aeiou", rune(word[0])) {
		return "an " + word
	}
	return "a " + word
}

// CapitalArticle is Article where a sentence starts: "An evidence".
func CapitalArticle(word string) string {
	return "A" + Article(word)[1:]
}

// validate is stage 2: every string the request carries, in its path, query
// and body, is valid UTF-8 without NUL (the schema, sizes and patterns were
// checked as the request was decoded; the HTTP layer refuses invalid bytes
// and unpaired surrogate escapes before decoding, which would otherwise
// turn them into U+FFFD); and an agent's create carries an idempotency key.
func (e *Engine) validate(spec *registry.Spec, shape *registry.Shape, a *Actor, in any) error {
	if !guardTextValidation.Off() {
		var bad *problem.Problem
		registry.EachString(in, func(path, _, v string) {
			if bad != nil {
				return
			}
			if path == "" {
				path = "body"
			}
			switch {
			case !utf8.ValidString(v):
				bad = problem.Validation(path, path+" is not valid UTF-8.")
			case strings.IndexByte(v, 0) >= 0:
				bad = problem.Validation(path, path+" contains NUL (U+0000), which Baton never stores.")
			}
		})
		if bad != nil {
			return bad
		}
	}
	if spec.IsWrite() && spec.Key == registry.KeyRequiredForAgents && a.Kind == KindAgent && shape.KeyValue(in) == "" && !guardKeyRequired.Off() {
		return problem.IdempotencyKeyRequired(spec.Name)
	}
	return nil
}

// scope is the workspace an operation's stream names, as stage 2a found it,
// and the caller's membership there.
type scope struct {
	// ws is the workspace's id; 0 for the instance stream, or for a key
	// that names no workspace (found false); -1 when the spec names no
	// stream.
	ws int64
	// key is the workspace's key as the caller named it.
	key string
	// missing names the object as the caller named it ("Workspace PA",
	// "Ticket PA-7"), so that a refusal of an object outside the caller's
	// scope is exactly the 404 of an unknown key.
	missing string
	found   bool
	member  membership
	// archived: an operator archived the workspace (R364).
	archived bool
}

// membership is an actor's place in a workspace.
type membership struct {
	ok     bool
	access string
	labels []string
}

// locate finds the workspace the spec's stream names. An unknown key is not
// an error here: found is false, and stage 2a refuses it with the same 404
// as a workspace outside the caller's scope, after the same lookups.
func (e *Engine) locate(ctx context.Context, q store.Queryer, spec *registry.Spec, shape *registry.Shape, in any) (*scope, error) {
	sc := &scope{}
	switch spec.Stream.Kind {
	case registry.StreamInstance:
		sc.found = true
		return sc, nil
	case registry.StreamWorkspace:
		sc.key = shape.ParamValue(in, "path", spec.Stream.Param)
		sc.missing = "Workspace " + sc.key
	case registry.StreamTicket:
		tk := shape.ParamValue(in, "path", spec.Stream.Param)
		sc.key, _, _ = SplitTicketKey(tk)
		sc.missing = "Ticket " + tk
	case registry.StreamDecision:
		// A malformed key names no workspace (""), which the same lookup
		// then fails to find, so it gets the 404 an unknown or unreachable
		// decision gets (ruling R40). The name is cut to what a key can be.
		dk := shape.ParamValue(in, "path", spec.Stream.Param)
		sc.key, _, _ = SplitDecisionKey(dk)
		sc.missing = "Decision " + cutName(dk, maxDecisionKey)
	case registry.StreamProposal:
		// As a decision key (ruling R40): a malformed key names no
		// workspace, so it gets the 404 an unknown or unreachable proposal
		// gets (follow-up plan, section 2).
		pk := shape.ParamValue(in, "path", spec.Stream.Param)
		sc.key, _, _ = SplitProposalKey(pk)
		sc.missing = "Proposal " + cutName(pk, maxDecisionKey)
	default:
		sc.ws, sc.found = -1, true
		return sc, nil
	}
	id, err := WorkspaceID(ctx, q, sc.key)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return sc, nil
	case err != nil:
		return nil, err
	}
	sc.ws, sc.found = id, true
	return sc, nil
}

// maxDecisionKey is the longest decision or proposal key: a 10-character
// workspace key, "-D" or "-P" and 18 digits. A 404 names a longer path
// parameter cut to it.
const maxDecisionKey = 30

// cutName cuts a name a caller sent to at most n bytes on a character
// boundary, marking the cut with "…".
func cutName(s string, n int) string {
	if len(s) <= n {
		return s
	}
	i := n
	for i > 0 && !utf8.RuneStart(s[i]) {
		i--
	}
	return s[:i] + "…"
}

// membershipOf reads an actor's membership of a workspace. A workspace
// id of 0 finds none, by the same query.
func (e *Engine) membershipOf(ctx context.Context, q store.Queryer, ws int64, actor string) (membership, error) {
	var m membership
	var labels string
	err := q.QueryRowContext(ctx, "SELECT access, role_labels FROM membership WHERE workspace_id = ? AND actor_id = ?", ws, actor).
		Scan(&m.access, &labels)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return m, nil
	case err != nil:
		return m, err
	}
	if err := json.Unmarshal([]byte(labels), &m.labels); err != nil {
		return m, fmt.Errorf("membership role_labels: %w", err)
	}
	m.ok = true
	return m, nil
}

// tokenAllows reports whether the caller's credential reaches a workspace.
func tokenAllows(a *Actor, ws int64) bool {
	if a.Workspaces == nil {
		return true
	}
	for _, id := range a.Workspaces {
		if id == ws {
			return true
		}
	}
	return false
}

// guardNotInSession is ruling R224's (BAT-71).
var guardNotInSession = guard.Declare("workspace_not_in_session",
	"a member whose session does not act in a workspace its connection holds gets the 404 of an unknown workspace, which says neither that the session is why nor how to add the workspace")

// NotInSession is ruling R224's 403 workspace_not_in_session, or nil where
// it does not apply: the caller, in a session token on a connection, is a
// member of workspace ws, which the connection holds and the session does
// not act in. The detail names the workspaces the session acts in, and the
// fix starts the session again with its roles and one in ws. Every other
// caller and workspace keeps its 404; this one tells the caller nothing new
// (appendix B), since it holds the connection and knows its workspaces.
func NotInSession(ctx context.Context, q store.Queryer, a *Actor, ws int64) (*problem.Problem, error) {
	if guardNotInSession.Off() || a == nil || a.Cred != CredSessionToken || a.ConnectionID == "" || tokenAllows(a, ws) {
		return nil, nil
	}
	var text string
	if err := q.QueryRowContext(ctx, "SELECT workspaces FROM connection WHERE id = ?", a.ConnectionID).Scan(&text); err != nil {
		if store.IsNoRows(err) {
			return nil, nil
		}
		return nil, err
	}
	var held []int64
	if err := json.Unmarshal([]byte(text), &held); err != nil {
		return nil, fmt.Errorf("connection %s workspaces: %w", a.ConnectionID, err)
	}
	if !slices.Contains(held, ws) {
		return nil, nil
	}
	err := q.QueryRowContext(ctx, "SELECT role_labels FROM membership WHERE workspace_id = ? AND actor_id = ?", ws, a.ID).Scan(&text)
	if store.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var labels []string
	if err := json.Unmarshal([]byte(text), &labels); err != nil {
		return nil, fmt.Errorf("membership role_labels: %w", err)
	}
	ids := append(slices.Clone(a.Workspaces), ws)
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := q.QueryContext(ctx, "SELECT id, key FROM workspace WHERE id IN ("+strings.Repeat(",?", len(ids))[1:]+")", args...)
	if err != nil {
		return nil, err
	}
	keys := map[int64]string{}
	for rows.Next() {
		var id int64
		var key string
		if err := rows.Scan(&id, &key); err != nil {
			rows.Close()
			return nil, err
		}
		keys[id] = key
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var acts, flags []string
	for _, id := range a.Workspaces {
		if k := keys[id]; k != "" {
			role := a.Roles[id]
			if role == "" {
				role = "ROLE"
			}
			acts, flags = append(acts, k), append(flags, "--role "+k+"="+role)
		}
	}
	sort.Strings(acts)
	sort.Strings(flags)
	key := keys[ws]
	role, note := "ROLE", " (ROLE: a role an admin gives you in "+key+")"
	switch {
	case len(labels) == 1:
		role, note = labels[0], ""
	case len(labels) > 1:
		note = " (ROLE: one of " + strings.Join(labels, ", ") + ")"
	}
	return notInSession(a.Handle, a.Kind, acts, flags, key, role, note), nil
}

// notInSession is NotInSession's refusal from what it read: acts are the
// keys of the workspaces the session acts in and flags their --role
// flags, both sorted; key is the workspace to add, role its --role's ROLE
// and note what ROLE may be. It fits the refusal budget (appendix C2), as
// session_ended's way back does: the note goes first, then the session's
// flags from the last, counted; then the detail's names from the last,
// counted. The workspace to add and its own --role always stay, and
// session_workspaces lists every workspace the session acts in.
func notInSession(handle, kind string, acts, flags []string, key, role, note string) *problem.Problem {
	build := func(names, kept int, note string) *problem.Problem {
		in := "no workspace"
		switch {
		case names == 0 && len(acts) > 0:
			in = fmt.Sprintf("%d workspaces", len(acts))
		case names > 0:
			in = strings.Join(acts[:names], ", ")
			if more := len(acts) - names; more > 0 {
				in += fmt.Sprintf(" and %d other workspaces", more)
			}
		}
		start := "baton session start --replace " + strings.Join(append(slices.Clone(flags[:kept]), "--role "+key+"="+role), " ")
		if more := len(flags) - kept; more > 0 {
			start += fmt.Sprintf(" and a --role for each of this session's %d other workspaces (baton session show lists them)", more)
		}
		return problem.WorkspaceNotInSession(fmt.Sprintf("%s's session acts in %s, not in %s.", handle, in, key),
			fmt.Sprintf("Start a session that also acts in %s: %s%s.", key, start, note), acts,
			problem.WhoCan{Kind: kind, Credential: CredConnectionToken, Actors: []string{handle}})
	}
	names, kept := len(acts), len(flags)
	p := build(names, kept, note)
	if note != "" && refusalSize(p) > RefusalBudget {
		note = ""
		p = build(names, kept, note)
	}
	for kept > 0 && refusalSize(p) > RefusalBudget {
		kept--
		p = build(names, kept, note)
	}
	for names > 0 && refusalSize(p) > RefusalBudget {
		names--
		p = build(names, kept, note)
	}
	return p
}

// hasScope reports whether a token's scopes cover the one an operation
// needs: "write" includes "read" and "claim" (R85c); "decide" is implied
// by none (slice 2b plan, ruling 5), and neither are "propose" and
// "provision" (follow-up plan, ruling 9) or "attach" (slice 4 plan, ruling
// 36). The arcs permission's levels each include those below them:
// "arcs_approve" includes "arcs", and both include "arcs_propose" (arcs
// plan, ruling 6).
func hasScope(scopes []string, need registry.Scope) bool {
	for _, s := range scopes {
		if s == need.String() || ((need == registry.Read || need == registry.Claim) && s == registry.Write.String()) {
			return true
		}
		switch {
		case need == registry.Arcs && s == registry.ArcsApprove.String(),
			need == registry.ArcsPropose && (s == registry.Arcs.String() || s == registry.ArcsApprove.String()):
			return true
		}
	}
	return false
}

// preauthorize is stage 2a, before the lock: the token's scope, the one
// the input names when it is a registry.ScopedInput (R256), and none when
// it is a registry.LoadScopedInput, whose Load checks it (R257); then the
// workspace the stream names, which must exist, be one the caller's token
// reaches and one the caller is a member of, or the call gets exactly the
// 404 of an unknown key from the same lookups in the same order; then the
// access the operation needs (writer, admin, operator). An operator in a
// web session reaches an operation marked OperatorReach in any workspace
// (ruling R88). q is the reader pool.
func (e *Engine) preauthorize(ctx context.Context, q store.Queryer, spec *registry.Spec, shape *registry.Shape, a *Actor, in any, at *attempt) (*scope, error) {
	sys := a.IsSystem()
	need, what := spec.Scope, spec.Name
	if s, ok := in.(registry.ScopedInput); ok {
		need, what = s.InputScope(spec.Scope)
	}
	if _, onLoad := in.(registry.LoadScopedInput); !onLoad {
		if p := scopeRefusal(ctx, q, a, what, need); p != nil {
			return nil, at.refuse(p)
		}
	}
	sc, err := e.locate(ctx, q, spec, shape, in)
	if err != nil {
		return nil, err
	}
	named := spec.Stream.Named()
	if named && !sys {
		if sc.member, err = e.membershipOf(ctx, q, sc.ws, a.ID); err != nil {
			return nil, err
		}
	}
	// An agent the floor gate let through for its Admin holds Admin here,
	// or hears the gate's refusal, word for word (BAT-D48 B).
	if at.adminAgent && !sys && !adminAgentIn(spec, a, sc) {
		return nil, at.refuse(e.floorRefusal(ctx, spec, shape, a, in))
	}
	// Its admin write needs the write scope: a read-only token makes none.
	if at.adminAgent && !sys && spec.IsWrite() {
		if p := scopeRefusal(ctx, q, a, spec.Name, registry.Write); p != nil {
			return nil, at.refuse(p)
		}
	}
	if named && !sc.found {
		return nil, problem.NotFound(sc.missing)
	}
	if named && !sys && (!sc.member.ok || !tokenAllows(a, sc.ws)) && !operatorReach(spec, a) && !guardPreauthScope.Off() &&
		(spec.Stream.Kind != registry.StreamDecision || !guardDecisionStream.Off()) &&
		(spec.Stream.Kind != registry.StreamProposal || !guardProposalStream.Off()) {
		if sc.member.ok {
			if p, err := NotInSession(ctx, q, a, sc.ws); err != nil || p != nil {
				if err != nil {
					return nil, err
				}
				return nil, p
			}
		}
		return nil, problem.NotFound(sc.missing)
	}
	if err := e.checkAccess(ctx, q, spec, a, sc, at); err != nil {
		return nil, err
	}
	// An archived workspace (R364) takes no write, and only an operator
	// reads it; a caller it was already hidden from got the 404 above.
	if named && sc.found && sc.ws > 0 {
		if sc.archived, err = WorkspaceArchived(ctx, q, sc.ws); err != nil {
			return nil, err
		}
		if sc.archived && (spec.IsWrite() || !a.ReadsArchived()) && !guardArchivedRefused.Off() {
			return nil, problem.WorkspaceArchived(sc.key)
		}
	}
	return sc, nil
}

// guardOperatorProposals is ruling R88's: an operator in a web session
// reads and denies any proposal in any workspace.
var guardOperatorProposals = guard.Declare("operator_proposals",
	"an operator in a web session who is not an admin of a proposal's workspace neither lists, reads nor denies it: proposal.get and proposal.deny answer as for an unknown proposal, or refuse access")

// ActsOnAnyProposal reports whether the actor reads and denies any
// proposal, in any workspace, a member there or not: an operator in a web
// session (ruling R88), since proposals are of admin operations and
// operators act at instance level. Approving one is the operation itself,
// whose access is unchanged. Guard operator_proposals.
func (a *Actor) ActsOnAnyProposal() bool {
	return a != nil && a.Operator && a.Kind == KindHuman && a.Cred == CredWebSession && !guardOperatorProposals.Off()
}

// operatorReach reports whether the caller reaches the workspace an
// operation marked OperatorReach names as an operator rather than as a
// member (registry.Spec.OperatorReach: proposal.get and proposal.deny):
// stage 2a's membership check, the access check and their recheck under
// the lock let it past, and the handler decides.
func operatorReach(spec *registry.Spec, a *Actor) bool {
	return spec.OperatorReach && a.ActsOnAnyProposal()
}

// guardDecideScope is the decide scope's own guard (slice 2b plan, ruling
// 5): write does not imply decide.
var guardDecideScope = guard.Declare("decide_scope",
	"a token without the decide scope answers and takes decisions, as if write implied decide")

// The follow-up's scopes have their own guards too (follow-up plan, ruling
// 9): no other scope implies propose or provision.
var (
	guardProposeScope = guard.Declare("propose_scope",
		"a token without the propose scope proposes, withdraws and collects, as if write implied propose")
	guardProvisionScope = guard.Declare("provision_scope",
		"a token without the provision scope uses a provisioning grant, as if write implied provision")
)

// guardAttachScope is the attach scope's own guard (slice 4 plan, ruling
// 36): no other scope implies attach.
var guardAttachScope = guard.Declare("attach_scope",
	"a token without the attach scope uploads and withdraws attachments, as if write implied attach")

// scopeGuardOff reports whether the check of the scope an operation needs
// is switched off: token_scope for every scope, decide_scope,
// propose_scope, provision_scope and attach_scope for their own.
func scopeGuardOff(need registry.Scope) bool {
	return guardTokenScope.Off() || (need == registry.Decide && guardDecideScope.Off()) ||
		(need == registry.Propose && guardProposeScope.Off()) || (need == registry.Provision && guardProvisionScope.Off()) ||
		(need == registry.Attach && guardAttachScope.Off())
}

// holdsScope says a's credential passes the check of the scope need.
func holdsScope(a *Actor, need registry.Scope) bool {
	return a.IsSystem() || a.Scopes == nil || !need.Token() || hasScope(a.Scopes, need) || scopeGuardOff(need)
}

// Reaches says a's credential reaches workspace ws and holds the scope
// need, as stage 2a judges each on a call: what a read asks before it says
// a may act there.
func Reaches(a *Actor, ws int64, need registry.Scope) bool {
	return tokenAllows(a, ws) && holdsScope(a, need)
}

// scopeRefusal is scope_missing when a's token lacks the scope need that
// what (an operation, or a part of one) needs, else nil.
func scopeRefusal(ctx context.Context, q store.Queryer, a *Actor, what string, need registry.Scope) *problem.Problem {
	if holdsScope(a, need) {
		return nil
	}
	return scopeMissing(ctx, q, what, need, a)
}

// NeedScope refuses scope_missing when the caller's token lacks the scope
// need that a part of the command needs beyond the operation's own:
// claim.take's move_to needs write, as ticket.transition does. The
// security-event stream records it as stage 2a's.
func (c *Cmd) NeedScope(what string, need registry.Scope) error {
	if p := scopeRefusal(c.Ctx, c.Q, c.Actor, what, need); p != nil {
		return c.Refuse(p)
	}
	return nil
}

func scopeList(scopes []string) string {
	if len(scopes) == 0 {
		return "none"
	}
	return strings.Join(scopes, " and ")
}

// scopeMissing is stage 2a's 403 scope_missing: what needs the scope (an
// operation, or a part of one), the scope and what the token has. A
// connection's (R223.4) also names the connection by id and host label
// (connection, host_label), says a scope added works at once, in this
// session (BAT-D123), names in who_can who may add it (an admin, on the
// web, of every workspace the connection lists, its person first), and
// gives an agent the sentence to ask its person (ask).
func scopeMissing(ctx context.Context, q store.Queryer, what string, need registry.Scope, a *Actor) *problem.Problem {
	scope := need.String()
	who := problem.WhoCan{Kind: KindHuman, Credential: CredWebSession, Access: []string{"admin"}, Actors: []string{}}
	if a.ConnectionID == "" || guardScopeWayOut.Off() {
		if a.Responsible != "" {
			who.Actors = []string{a.Responsible}
		}
		p := problem.ScopeMissing(scope, who)
		p.Detail = fmt.Sprintf("%s needs the %s scope; the token has %s.", what, scope, scopeList(a.Scopes))
		return p
	}
	// With no admin found (a connection listing no workspace), its person
	// is still the one to ask.
	if who.Actors = connectionAdmins(ctx, q, a); len(who.Actors) == 0 && a.Responsible != "" {
		who.Actors = []string{a.Responsible}
	}
	short := clock.ShortID(a.ConnectionID)
	p := problem.ScopeMissing(scope, who)
	p.Detail = fmt.Sprintf("%s needs the %s scope; connection %s on %s has %s.", what, scope, short, a.HostLabel, scopeList(a.Scopes))
	asked := "an operator, or an admin of every workspace it lists,"
	if n := len(who.Actors); n > 0 {
		asked = strings.Join(who.Actors[:min(n, 2)], " or ")
	}
	p.Fix = fmt.Sprintf("Ask %s to add %s to connection %s, on the web: Team, then %s, then its connections; a scope added works at once, in this session.",
		asked, scope, short, a.Handle)
	p = p.With("connection", a.ConnectionID).With("host_label", a.HostLabel)
	if a.Kind == KindAgent {
		p = p.With("ask", fmt.Sprintf("Please add the %s permission to my Baton connection %s on %s (Team, my connections); I can use it as soon as you save.",
			scope, short, a.HostLabel))
	}
	return p
}

// connectionAdmins names who may add a scope to the caller's connection
// (connection.update): the humans who are admins of every workspace it
// lists, its person first, at most MaxWhoCan.
func connectionAdmins(ctx context.Context, q store.Queryer, a *Actor) []string {
	out := []string{}
	if len(a.Workspaces) == 0 {
		return out
	}
	args := make([]any, 0, len(a.Workspaces)+2)
	marks := make([]string, 0, len(a.Workspaces))
	for _, ws := range a.Workspaces {
		args = append(args, ws)
		marks = append(marks, "?")
	}
	args = append(args, len(a.Workspaces))
	rows, err := q.QueryContext(ctx, `SELECT p.handle FROM membership m JOIN actor p ON p.id = m.actor_id
		WHERE m.workspace_id IN (`+strings.Join(marks, ", ")+`) AND m.access = 'admin' AND p.kind = 'human' AND p.disabled_at IS NULL
		GROUP BY p.handle HAVING COUNT(DISTINCT m.workspace_id) = ? ORDER BY p.handle`, args...)
	if err != nil {
		return out
	}
	defer rows.Close()
	var all []string
	for rows.Next() {
		var h string
		if rows.Scan(&h) == nil {
			all = append(all, h)
		}
	}
	if slices.Contains(all, a.Responsible) {
		out = append(out, a.Responsible)
	}
	for _, h := range all {
		if h != a.Responsible && len(out) < MaxWhoCan {
			out = append(out, h)
		}
	}
	return out
}

// writeAccess is the membership access that may write.
var writeAccess = map[string]bool{"admin": true, "member": true, "agent": true}

// checkAccess refuses a caller whose access is below what the operation
// needs: 403 access_required, with who_can naming the admins or operators
// who can act. A workspace admin operation needs admin there; an admin
// operation on the instance stream (connections, actors) needs an
// operator or an admin of some workspace, and its handler checks which
// workspaces at stage 7.
func (e *Engine) checkAccess(ctx context.Context, q store.Queryer, spec *registry.Spec, a *Actor, sc *scope, at *attempt) error {
	if a.IsSystem() || guardAccessLevel.Off() || operatorReach(spec, a) {
		return nil
	}
	refuse := func(detail string, wq WhoCanQuery) error {
		return at.refuse(problem.AccessRequired(detail, e.WhoCan(ctx, q, a, wq)))
	}
	has := "no access"
	if sc.member.ok {
		has = sc.member.access + " access"
	}
	switch spec.Access {
	case registry.Writer:
		if sc.ws > 0 && !writeAccess[sc.member.access] {
			return refuse(fmt.Sprintf("Writing in %s needs member, agent or admin access; %s has %s there.", sc.key, a.Handle, has),
				WhoCanQuery{Workspace: sc.ws, Kind: KindHuman, Access: []string{"admin", "member"}})
		}
	case registry.Admin:
		if sc.ws > 0 {
			if sc.member.access != "admin" {
				return refuse(fmt.Sprintf("%s needs admin access to %s; %s has %s there.", spec.Name, sc.key, a.Handle, has),
					WhoCanQuery{Workspace: sc.ws, Kind: KindHuman, Credential: CredWebSession, Access: []string{"admin"}})
			}
			return nil
		}
		if a.Operator {
			return nil
		}
		var n int
		if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM membership WHERE actor_id = ? AND access = 'admin'", a.ID).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return refuse(fmt.Sprintf("%s needs an operator or a workspace admin; %s is neither.", spec.Name, a.Handle),
				WhoCanQuery{Operators: true, Credential: CredWebSession})
		}
	case registry.Operator:
		if !a.Operator {
			return refuse(fmt.Sprintf("%s needs an operator; %s is not one.", spec.Name, a.Handle),
				WhoCanQuery{Operators: true, Credential: CredWebSession})
		}
	}
	return nil
}

// recheckMember is the rest of stage 5's recheck, under the lock, after the
// identifier's: the caller is still a member of the spec's workspace with
// the access the operation needs, and an agent session still holds its
// acting role there (A3: rechecked on every write). Removal while the
// command waited gets the 404 of stage 2a; a lost role, 403 role_not_held.
func (e *Engine) recheckMember(c *Cmd) error {
	// Under the lock, so a write that raced workspace.archive is refused.
	if c.scope != nil && c.WS > 0 && c.Spec.IsWrite() && !guardArchivedRefused.Off() {
		archived, err := WorkspaceArchived(c.Ctx, c.Q, c.WS)
		if err != nil {
			return err
		}
		if archived {
			return problem.WorkspaceArchived(c.WSKey)
		}
	}
	if guardRoleRecheck.Off() || c.Actor.IsSystem() || c.scope == nil || c.WS <= 0 || operatorReach(c.Spec, c.Actor) {
		return nil
	}
	m, err := e.membershipOf(c.Ctx, c.Q, c.WS, c.Actor.ID)
	if err != nil {
		return err
	}
	sc := *c.scope
	sc.member = m
	if !m.ok || !tokenAllows(c.Actor, c.WS) {
		return problem.NotFound(sc.missing)
	}
	if err := e.checkAccess(c.Ctx, c.Q, c.Spec, c.Actor, &sc, c.at); err != nil {
		return err
	}
	if c.Actor.Kind == KindAgent && c.Actor.Cred == CredSessionToken {
		role := c.Actor.Roles[c.WS]
		if role == "" || !contains(m.labels, role) {
			acts := "acts with no role"
			if role != "" {
				acts = "acts as " + role + ", a role it does not hold"
			}
			who := c.WhoCan(WhoCanQuery{Workspace: c.WS, Kind: KindHuman, Credential: CredWebSession, Access: []string{"admin"}})
			return c.at.refuse(problem.RoleNotHeld(fmt.Sprintf("%s's session %s in %s.", c.Actor.Handle, acts, c.WSKey), who))
		}
	}
	return nil
}

// lintStage is stage 4: the redaction lint on every string field of a
// write's input, outside the lock (appendix D), with the rules of the
// operation's workspace: Baton's defaults at its ruleset's version, its own
// rules and its allow entries (appendix D3; slice 4 plan, ruling 6). Text,
// identifier and json fields are linted, each string inside a json field
// as text, and every map key under its map's class; secret fields are
// exempt by type. Any match refuses the write with 422 redaction_lint,
// listing up to 20 matches and the count per rule; nothing is stored. The
// ruleset's version is kept, so the command lints again under the lock if
// it moved (relint).
func (e *Engine) lintStage(ctx context.Context, at *attempt, in any, ws int64) error {
	if guardLintHook.Off() {
		return nil
	}
	rules, err := lint.ForWorkspace(ctx, e.st.R, ws)
	if errors.Is(err, lint.ErrNoWorkspace) {
		rules, err = lint.Defaults(), nil
	}
	if err != nil {
		return err
	}
	at.lintFields, at.lintVersion = e.lintFieldsOf(in), rules.Version
	now := e.cfg.Clock.NowMs()
	if guardMarkHostLive.Off() {
		now = math.MinInt64
	}
	if rules, err = markHosts(ctx, e.st.R, at, in, ws, now, rules); err != nil {
		return err
	}
	return lintRefusal(at, rules.Check(at.lintFields))
}

// guardMarkHostLive: a host mark names a live connection's host label,
// never an expired one's (R209).
var guardMarkHostLive = guard.Declare("mark_host_live",
	"a host mark may name an expired connection's host label")

// hostMarked is a write's input whose fields take host marks (R209,
// BAT-29): entry.append's body.
type hostMarked interface{ HostMarkFields() []string }

// markHosts marks the input's fields that take host marks, and gives the
// rules the host labels a mark may name: the workspace's live
// connections', and an agent's own connection's, which is always
// accepted. The attempt keeps the workspace's labels, which a refusal
// lists for a person to choose one.
func markHosts(ctx context.Context, q store.Queryer, at *attempt, in any, ws, now int64, rules *lint.Rules) (*lint.Rules, error) {
	hm, ok := in.(hostMarked)
	if !ok || ws <= 0 {
		return rules, nil
	}
	marked := map[string]bool{}
	for _, f := range hm.HostMarkFields() {
		marked[f] = true
	}
	for i := range at.lintFields {
		f := &at.lintFields[i]
		if f.Marks = marked[f.Name]; f.Marks {
			f.Code = mdref.Code(f.Value)
		}
	}
	hosts, err := lint.HostLabels(ctx, q, ws, now)
	if err != nil {
		return nil, err
	}
	at.hosts = hosts
	return rules.WithHosts(hosts, selfHost(at.actor)), nil
}

// MarkHosts are the host labels a host mark in the write's input may name
// (R209, BAT-29): the workspace's live connections', which stage 4 read,
// and an agent's own connection's. ok is false when the input takes no
// marks, or stage 4 did not read them.
func (c *Cmd) MarkHosts() (hosts []string, ok bool) {
	if c.at == nil || c.at.hosts == nil {
		return nil, false
	}
	return withSelf(c.at.hosts, c.at.actor), true
}

// withSelf is hosts with an agent's own host label, once.
func withSelf(hosts []string, a *Actor) []string {
	out := append([]string{}, hosts...)
	if self := selfHost(a); self != "" && !slices.Contains(out, self) {
		out = append(out, self)
	}
	return out
}

// proposedInput is a proposal's input: the operation it proposes and that
// operation's body.
type proposedInput interface {
	ProposedOperation() string
	ProposedBody() map[string]any
	WithoutProposedBody() any
}

// lintFieldsOf lists the strings stage 4 lints. A proposal's body is read
// as its operation's own input, so each string in it is linted under the
// class that operation gives it, under body.; a body that does not decode
// as that input is linted as json, every string as text.
func (e *Engine) lintFieldsOf(in any) []lint.Field {
	p, ok := in.(proposedInput)
	if !ok || e.reg == nil {
		return lintFields(in)
	}
	spec, found := e.reg.Spec(p.ProposedOperation())
	if !found || spec.In == nil {
		return lintFields(in)
	}
	target := reflect.New(reflect.TypeOf(spec.In))
	body := target.Elem().FieldByName("Body")
	raw, err := json.Marshal(p.ProposedBody())
	if !body.IsValid() || err != nil || json.Unmarshal(raw, body.Addr().Interface()) != nil {
		return lintFields(in)
	}
	fields := lintFields(p.WithoutProposedBody())
	for _, f := range lintFields(body.Interface()) {
		f.Name = "body." + f.Name
		fields = append(fields, f)
	}
	return fields
}

// relint lints the strings stage 4 linted again, under the lock, when the
// workspace's ruleset moved since (slice 4 plan, ruling 5): a rule added
// while the write waited applies to it, and its events record the version
// it passed.
func (e *Engine) relint(c *Cmd) error {
	if guardLintHook.Off() || guardRelint.Off() || c.at == nil || c.WS <= 0 || c.at.lintVersion == 0 {
		return nil
	}
	var v int64
	err := c.Q.QueryRowContext(c.Ctx, "SELECT lint_version FROM workspace WHERE id = ?", c.WS).Scan(&v)
	if store.IsNoRows(err) || (err == nil && v == c.at.lintVersion) {
		return nil
	}
	if err != nil {
		return err
	}
	rules, err := lint.ForWorkspace(c.Ctx, c.Q, c.WS)
	if err != nil {
		return err
	}
	c.at.lintVersion = rules.Version
	if c.at.hosts != nil {
		rules = rules.WithHosts(c.at.hosts, selfHost(c.at.actor))
	}
	return lintRefusal(c.at, rules.Check(c.at.lintFields))
}

// markableHosts are the host labels a refusal lists when one of its
// matches is a path rule's in a field that takes host marks: the
// workspace's, and an agent's own; nil when there is none to mark.
func markableHosts(at *attempt, listed []lint.Match) []string {
	marks := map[string]bool{}
	for _, f := range at.lintFields {
		if f.Marks {
			marks[f.Name] = true
		}
	}
	for _, m := range listed {
		if marks[m.Field] && lint.IsPathRule(m.Rule) {
			return withSelf(at.hosts, at.actor)
		}
	}
	return nil
}

// selfHost is the host label a host mark may always name: an agent's own
// connection's, never a label a client reported.
func selfHost(a *Actor) string {
	if a != nil && a.Kind == KindAgent && !a.HostReported {
		return a.HostLabel
	}
	return ""
}

// lintFields lists the strings of a write's input stage 4 lints.
func lintFields(in any) []lint.Field {
	var fields []lint.Field
	registry.EachString(in, func(path, class, value string) {
		if class == registry.LintSecret || value == "" {
			return
		}
		if strings.HasSuffix(path, registry.KeySuffix) && guardLintMapKeys.Off() {
			return
		}
		if guardAnswerLint.Off() && (path == "text" || path == "comment" || path == "reasoning") {
			return
		}
		c := lint.Class(class)
		if c == "" {
			c = lint.Text
		}
		fields = append(fields, lint.Field{Name: path, Value: value, Class: c})
	})
	return fields
}

// guardLintFit is the lint refusal's envelope (appendix C2; slice 4 plan,
// section 5: lint_fit).
var guardLintFit = guard.Declare("lint_fit",
	"a write's lint refusal lists its first 20 matches whole, past the 1.5 KB refusal envelope")

// lintRefusal is the 422 redaction_lint for a write's matches, or nil when
// there are none; the attempt records the rules matched. It lists the
// first matches, at most 20 (appendix D4), that fit the 1.5 KB refusal
// envelope, one at least, and counts every match by rule; when it lists
// fewer than all, omitted counts the rest and its fix says where each is
// found (appendix C2).
func lintRefusal(at *attempt, matches []lint.Match) error {
	if len(matches) == 0 {
		return nil
	}
	listed, counts := lint.Summarise(matches)
	for rule := range counts {
		at.lintRules = append(at.lintRules, rule)
	}
	sort.Strings(at.lintRules)
	detail := fmt.Sprintf("%d %s matched the redaction lint; nothing was stored.", len(matches), plural(len(matches), "string", "strings"))
	refusal := func(n int) *problem.Problem {
		p := problem.RedactionLint(listed[:n], counts)
		p.Detail = detail
		if n < len(matches) {
			p.Fix += fmt.Sprintf(" It lists %d of the %d matches; counts has every one by rule, and lint.check finds each.", n, len(matches))
			p = p.With("omitted", map[string]int{"matches": len(matches) - n})
		}
		if hosts := markableHosts(at, listed[:n]); hosts != nil {
			// The hosts a person may mark a refused path with (R209).
			p = p.With("hosts", hosts)
		}
		return p
	}
	n := len(listed)
	for !guardLintFit.Off() && n > 1 && refusalSize(refusal(n)) > RefusalBudget {
		n--
	}
	return refusal(n)
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// securityCodes are the codes of the refusals core records in the
// security-event stream (appendix A3), when core itself, or a handler
// through Cmd.Refuse, made the refusal:
// stage 1's admission of the credential's kind (human_only,
// access_required), stage 2a's scope and access checks (scope_missing,
// access_required), the recheck under the lock (role_not_held,
// access_required), and Cmd.RequireHuman and Cmd.RequireRole, which handlers
// call at stage 7. Whoever else originates a security refusal records it:
// the identifier what Identify and Recheck refuse, a handler the refusals it
// builds itself.
var securityCodes = map[string]bool{
	problem.CodeHumanOnly: true, problem.CodeAccessRequired: true, problem.CodeScopeMissing: true, problem.CodeRoleNotHeld: true,
	// Slice 2b (appendix A3; slice 2b plan, section 4): an answer outside
	// the effective authority, addressed elsewhere, or by the raiser's
	// actor, which handlers mark with Cmd.Refuse.
	problem.CodeHumanOnlyDecision: true, problem.CodeNotAddressee: true, problem.CodeSelfAnswer: true,
	// The slice 2b follow-up (follow-up plan, section 2): a denied
	// enrolment request polled, an approval without its code or ticks, or
	// widening what was asked, an approval's body other than the one
	// proposed, and a grant used beyond its ceiling.
	problem.CodeEnrolmentDenied: true, problem.CodeConfirmationRequired: true, problem.CodeNotNarrowing: true,
	problem.CodeProposalMismatch: true, problem.CodeGrantExceeded: true,
	// Slice 3 (A13; plan section 2): a rate limit's refusal, which limit
	// marks. The sign-in throttle's are the identifier's to record.
	problem.CodeRateLimited: true,
}

// recordRefusal records a refusal in the security-event stream: one core
// made with a security code, with the actor and the client address; or a
// lint refusal, once per rule id matched, never with the text.
func (e *Engine) recordRefusal(ctx context.Context, at *attempt, err error) {
	p := problem.As(err)
	if p == nil {
		return
	}
	switch {
	case p.Code == problem.CodeRedactionLint:
		for _, r := range at.lintRules {
			e.sec.Record(ctx, SecEvent{Code: p.Code, RuleID: r, Actor: at.actor, Addr: at.cred.Addr})
		}
	case securityCodes[p.Code] && at.owns(p) && !guardSecRecord.Off():
		e.sec.Record(ctx, SecEvent{Code: p.Code, Actor: at.actor, Addr: at.cred.Addr, Operation: at.op, Object: at.object})
	}
	// Any refusal of a write once stage 2a has found its workspace reaches
	// the refusal recorder, a handler's as well as core's (R414); one
	// before it, the credential's, the schema's or the scope's, does not.
	if r := refusalRecorder; r != nil && at.ws > 0 {
		r(withClock(ctx, e.cfg.Clock), at.ws, at.actor, at.key, p)
	}
}

// refusedObject is the key of the ticket, decision or workspace a call's
// path names, cut to what a key can be, for the security-event stream; ""
// for any other operation.
func refusedObject(spec *registry.Spec, shape *registry.Shape, in any) string {
	switch spec.Stream.Kind {
	case registry.StreamWorkspace, registry.StreamTicket, registry.StreamDecision:
		return cutName(shape.ParamValue(in, "path", spec.Stream.Param), maxDecisionKey)
	}
	return ""
}
