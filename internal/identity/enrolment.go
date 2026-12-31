package identity

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"baton/internal/api"
	"baton/internal/auth"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
)

// Enrolment requests (follow-up plan, section 2 and rulings 1 to 4, R53
// and R54): a new connection asks to be let in, with no credential, and a
// human approves it on the web, as a TV is signed in to an account (RFC
// 8628).
//
// The floor holds (section 4). A request writes one row and one inert
// credential, the request code: no actor, member, connection or token.
// Only a human's web session approves, with the authority of what the
// approval creates: an admin of every workspace it grants (as connection.add
// and member.add), and an operator for a new agent (as agent.create).
// The approver types the code the device shows, ticks each warning the
// card showed, and may only narrow what was asked. The connection token is
// minted only when the client exchanges its request code through
// connection.enroll, once, from the install id and address that asked.
//
// Every write here locks the instance stream; an approval also locks each
// workspace it grants, in ascending id order, for the member events.

// requestPrefix is an enrolment request's id prefix (er_).
const requestPrefix = "er"

// The request's states as stored; expired is derived on read from
// expires_at, since nothing was granted and nothing is swept.
const (
	reqPending  = "pending"
	reqApproved = "approved"
	reqDenied   = "denied"
	reqExpired  = "expired"
)

// The approval's ticks (api.EnrolmentApproveBody.Confirm).
const (
	tickUserCode      = "user_code"
	tickPrefilled     = "user_code_prefilled"
	tickNewAddress    = "new_address"
	tickLabelInUse    = "label_in_use"
	tickNewAgent      = "new_agent"
	tickExistingAgent = "existing_agent"
	tickBindingOff    = "binding_off"
	tickLikeHandle    = "like_handle"
	tickDecide        = "decide"
	tickPropose       = "propose"
	tickArcsPropose   = "arcs_propose"
	tickArcs          = "arcs"
	tickArcsApprove   = "arcs_approve"
	tickProvision     = "provision"
)

// The card's caps (follow-up plan, section 5): 10 workspaces and 10 of
// the agent's connections, each list counted.
const cardListCap = 10

// maxRoleLabels is the most role labels a membership holds, as member.add
// and member.update's schemas allow.
const maxRoleLabels = 20

// RequestCardBudget is enrolment.get's budget: 4 KB.
const RequestCardBudget = 4 * 1024

// denyReasonSent is what a denial's reason is cut to, in bytes as sent, in
// enrolment.status's 403 enrolment_denied.
const denyReasonSent = 400

// StatusBudget is enrolment.status's budget, and StatusPendingBudget a
// pending request's (follow-up plan, section 5).
const (
	StatusBudget        = 200
	StatusPendingBudget = 100
)

var (
	guardCardDefaultRole = guard.Declare("enrol_card_default_role",
		"a request's card names no default role for a workspace the request names no role in, so the approver cannot see the role the approval gives")
	guardApproveDefaultRole = guard.Declare("enrol_default_role",
		"an approval of a request naming no role in a workspace gives the agent an empty role there instead of the workspace's default role")
	guardRequestInert = guard.Declare("request_inert",
		"connection.enroll goes on with a pending request's code, as if a human had approved it, instead of refusing it as pending")
	guardApproveAuthority = guard.Declare("approve_authority",
		"enrolment.approve needs no admin of every workspace it grants, nor an operator for a new agent")
	guardPickupBound = guard.Declare("pickup_bound",
		"an approved request's code is exchanged from any install id or address, not only the ones that asked")
	guardExtensionProof = guard.Declare("extension_proof",
		"a request or a replacing pickup claiming a live connection's install id needs no proof that the host holds its token, so another host can take the connection over")
	guardUserCodeConfirm = guard.Declare("user_code_confirm",
		"enrolment.approve needs no user code typed from the device, so a request passed off as the admin's is approved unseen")
	guardLabelInUse = guard.Declare("label_in_use",
		"a host label a live connection already uses is neither flagged on the request's card nor needs a tick to approve")
	guardNewAddress = guard.Declare("new_address",
		"an address prefix never seen before is neither flagged on the request's card nor needs a tick to approve")
	guardPendingCap = guard.Declare("pending_cap",
		"enrolment.request admits any number of pending requests, instead of 3 per address prefix and 50 in all")
	guardApproveOnce = guard.Declare("approve_once",
		"an approved or denied request is approved again, adding another connection")
	guardTokenAtPickup = guard.Declare("token_at_pickup",
		"an approval issues a credential for the connection at once, as connection.add does, rather than only at pickup")
	guardRequestExpiry = guard.Declare("request_expiry",
		"an enrolment request is polled, approved and picked up after its 10 minutes")
	guardNotNarrowing = guard.Declare("not_narrowing",
		"an approval may add workspaces or scopes, or loosen the binding, beyond what was asked")
	guardRequestNewFlag = guard.Declare("request_new_flag",
		"an approval whose new-agent flag disagrees with what exists silently creates or reuses the agent")
	guardPickupExpired = guard.Declare("pickup_expired",
		"a request approved but never picked up reads approved for good, with no deadline, though its device can no longer pick its token up")
	guardPendingReserve = guard.Declare("pending_reserve",
		"enrolment requests from unseen addresses may fill every pending place, so a flood blocks every legitimate device")
	guardRequestShape = guard.Declare("request_shape",
		"enrolment.request and enrolment.approve accept a workspace named twice, and a note with control characters or bidi overrides")
	guardDenierUnnamed = guard.Declare("denier_unnamed",
		"a denied request's device is told the handle of the admin who denied it")
	guardPickupSubnet = guard.Declare("pickup_subnet",
		"a request approved with the binding off is picked up from any address, not only from the subnet that asked")
	guardApproveVoid = guard.Declare("approve_void",
		"a request whose code is void (5 wrong secrets) is still approved, and its device's pickup then fails")
	guardApproveCodeMiss = guard.Declare("approve_code_miss",
		"a wrong user code sent to enrolment.approve counts as no miss, so approve may be tried at any rate")
	guardScopeTicks = guard.Declare("scope_ticks",
		"enrolment.approve grants decide, propose or provision without the tick each needs, because the device asked for it")
	guardFollowupFit = guard.Declare("followup_fit",
		"the follow-up's acknowledgements, rows and cards are sent whole, past their budgets at the write limits")
)

// requested is what a request asks for, as its client claims: the
// enrolment_request row's requested column.
type requested struct {
	Agent          string                   `json:"agent"`
	NewAgent       bool                     `json:"new_agent"`
	Workspaces     []api.EnrolmentWorkspace `json:"workspaces"`
	Scopes         []string                 `json:"scopes"`
	AddressBinding string                   `json:"address_binding"`
	Note           string                   `json:"note"`
	// ViaProxy is the local peer whose forwarding header named the
	// request's address under the default loopback trust (finding r-11):
	// the address is then no trust signal.
	ViaProxy string `json:"via_proxy,omitempty"`
	// Proves is the connection whose token the request sent as proof
	// (R202): only that connection is offered as one it extends. The
	// token itself is never kept.
	Proves string `json:"proves,omitempty"`
}

// key is what a request counts against in the throttles and pending caps:
// the local peer that named its address, or its address's network
// (auth.RequestKey; findings r-10, r-11).
func requestKey(addr, via string) string {
	if via != "" {
		return "via:" + via
	}
	a, err := netip.ParseAddr(addr)
	if err != nil {
		return addr
	}
	return auth.RequestKey(a)
}

// granted is what an approval gave: the row's granted column.
// Responsible is the responsible human's actor id.
type granted struct {
	Workspaces     []api.EnrolmentWorkspace `json:"workspaces"`
	Scopes         []string                 `json:"scopes"`
	AddressBinding string                   `json:"address_binding"`
	ExpiresAt      int64                    `json:"expires_at,omitempty"`
	Responsible    string                   `json:"responsible"`
	// Extended: the approval added to the connection the request's
	// install id already holds (BAT-25), whose scopes, binding, expiry and
	// responsible human these are.
	Extended bool `json:"extended,omitempty"`
}

// enrolRequest is an enrolment_request row.
type enrolRequest struct {
	ID, UserCode, CredentialID, InstallID, HostLabel string
	ClientAddress, ClientVersion                     string
	Requested                                        requested
	Granted                                          *granted
	State                                            string
	ExpiresAt                                        int64
	ConnectionID, DecidedBy, DenyReason              string
	DecidedAt                                        int64
	Version, CreatedAt                               int64
}

const requestCols = `id, user_code, credential_id, install_id, host_label, client_address, client_version, requested,
	COALESCE(granted, ''), state, expires_at, COALESCE(connection_id, ''), COALESCE(decided_by, ''), COALESCE(decided_at, 0),
	COALESCE(deny_reason, ''), version, created_at`

func scanRequest(row interface{ Scan(...any) error }) (*enrolRequest, error) {
	var r enrolRequest
	var req, grant string
	if err := row.Scan(&r.ID, &r.UserCode, &r.CredentialID, &r.InstallID, &r.HostLabel, &r.ClientAddress, &r.ClientVersion, &req,
		&grant, &r.State, &r.ExpiresAt, &r.ConnectionID, &r.DecidedBy, &r.DecidedAt, &r.DenyReason, &r.Version, &r.CreatedAt); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(req), &r.Requested); err != nil {
		return nil, fmt.Errorf("enrolment request %s: requested: %w", r.ID, err)
	}
	if grant != "" {
		r.Granted = &granted{}
		if err := json.Unmarshal([]byte(grant), r.Granted); err != nil {
			return nil, fmt.Errorf("enrolment request %s: granted: %w", r.ID, err)
		}
	}
	return &r, nil
}

// requestBy reads a request by "id" or "credential_id"; nil when there is
// none.
func requestBy(ctx context.Context, q store.Queryer, col, v string) (*enrolRequest, error) {
	r, err := scanRequest(q.QueryRowContext(ctx, "SELECT "+requestCols+" FROM enrolment_request WHERE "+col+" = ?", v))
	if store.IsNoRows(err) {
		return nil, nil
	}
	return r, err
}

// stateAt is the request's state at now: pending turns expired at its
// expiry (guard request_expiry).
func (r *enrolRequest) stateAt(now int64) string {
	if r.State == reqPending && now >= r.ExpiresAt && !guardRequestExpiry.Off() {
		return reqExpired
	}
	return r.State
}

// pickupBy is when an approved request's code stops being exchangeable:
// its expiry, or PickupGrace after its approval, whichever is later
// (follow-up plan, ruling 3).
func (r *enrolRequest) pickupBy() int64 {
	return max(r.ExpiresAt, r.DecidedAt+auth.PickupGrace.Milliseconds())
}

func (r *enrolRequest) ref() api.EnrolmentRequestRef {
	return api.EnrolmentRequestRef{ID: r.ID, Version: r.Version}
}

func (r *enrolRequest) keys() []string {
	out := make([]string, 0, len(r.Requested.Workspaces))
	for _, w := range r.Requested.Workspaces {
		out = append(out, w.Workspace)
	}
	return out
}

// The user code: 8 letters of RFC 8628's 20-consonant alphabet (section
// 6.1), shown as XXXX-XXXX and stored upper-case without the hyphen. A
// human types it, so case and hyphen are ignored.
const userCodeAlphabet = "BCDFGHJKLMNPQRSTVWXZ"

func newUserCode() string {
	out := make([]byte, 0, 8)
	var b [16]byte
	for len(out) < 8 {
		if _, err := rand.Read(b[:]); err != nil {
			panic(err)
		}
		for _, x := range b {
			// 240 is the largest multiple of 20 below 256: no letter is
			// likelier than another.
			if x < 240 && len(out) < 8 {
				out = append(out, userCodeAlphabet[int(x)%len(userCodeAlphabet)])
			}
		}
	}
	return string(out)
}

func normUserCode(s string) string { return strings.ToUpper(strings.ReplaceAll(s, "-", "")) }

func showUserCode(s string) string {
	if len(s) != 8 {
		return s
	}
	return s[:4] + "-" + s[4:]
}

// bindingRank orders the address bindings from tightest to loosest.
var bindingRank = map[string]int{auth.BindExact: 0, auth.BindSubnet: 1, auth.BindOff: 2}

func bindingOr(b string) string {
	if b == "" {
		return auth.BindSubnet
	}
	return b
}

// requestVisible reports whether a web caller may see a request: an
// operator every one, an admin those naming a workspace it administers,
// which it may approve narrowed to its own (for a new agent, to one of
// them, and only as a person: authorizeApprovedAgent).
func requestVisible(cs *callerScope, all map[int64]workspace, r *enrolRequest) bool {
	if cs.operator {
		return true
	}
	ids, _ := byKey(all, r.keys())
	for _, id := range ids {
		if cs.admin[id] {
			return true
		}
	}
	return false
}

// requestFacts are what the server knows of a request besides the
// device's claims (the card's warnings, follow-up plan section 4), as one
// viewer may see them (finding r-13): agent is the actor the handle
// names, whoever may see it, which the approval's rules use; visible says
// the viewer may see that it is an agent (an operator, or an admin of a
// workspace it is a member of; never a human's handle); the agent's
// connections and the label in use are those listing a workspace the viewer
// administers, the rest of the agent's only counted.
type requestFacts struct {
	agent            *actorRow
	visible          bool
	agentConnections []api.ConnectionBrief
	hidden           int
	labelInUse       bool
	addressSeen      bool
	// extends is the agent's live connection enrolled from the request's
	// install id, which an approval adds to (BAT-25), when the request
	// proved it holds that connection's token (R202); unproved is that
	// connection when it did not, which no approval may then make a second
	// connection beside.
	extends, unproved *connection
}

// installHolder is the agent's live connection enrolled from an install
// id, other than one the request rid itself made; nil when there is none.
func installHolder(ctx context.Context, q store.Queryer, agentID, installID, rid string) (*connection, error) {
	m, err := scanConnection(q.QueryRowContext(ctx, "SELECT "+connectionCols+` FROM connection
		WHERE agent_id = ? AND install_id = ? AND revoked_at IS NULL AND (request_id IS NULL OR request_id <> ?)`, agentID, installID, rid))
	if store.IsNoRows(err) {
		return nil, nil
	}
	return m, err
}

// proves reports whether proof is the live token of connection m (R202),
// sent from addr, an address m's binding accepts it from (R205): a
// connection token, not revoked or expired, of m itself, whose bound
// address (where it was picked up) matches addr under m's binding, as a
// session token's does; a binding of off matches any address. Nothing of
// proof is kept or logged.
func proves(ctx context.Context, q store.Queryer, m *connection, proof string, addr netip.Addr, now int64) (bool, error) {
	if k := auth.TokenKind(proof); k != auth.KindConnection && k != auth.KindConnectionM {
		return false, nil
	}
	var bound string
	err := q.QueryRowContext(ctx, `SELECT COALESCE(bound_address, '') FROM credential WHERE secret_hash = ? AND kind = 'connection_token' AND connection_id = ?
		AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > ?)`, clock.TokenHash(proof), m.ID, now).Scan(&bound)
	if store.IsNoRows(err) {
		return false, nil
	}
	return err == nil && auth.SameAddress(bindingOr(m.Binding), bound, addr), err
}

// unprovedHolder refuses, with 409 install_id_in_use, a request or a
// replacing pickup that claims the install id of the agent's live
// connection m without its token as proof (R202), or with it from an
// address m's binding refuses (R205). Each case gets the same words, so
// the answer tells nothing of a token sent.
func unprovedHolder(agent string, m *connection, what, fix string) *problem.Problem {
	return problem.InstallIDInUse(fmt.Sprintf("This install id belongs to a live connection of %s; %s needs that connection's live token as proof, sent from an address the connection's address binding accepts. None was sent, it is not that token, or this address is outside the binding.",
		agent, what), fix)
}

var guardCardScope = guard.Declare("card_scope",
	"a request's card tells any admin whether a handle is an agent, its connections and the labels in use across the instance, beyond the workspaces it administers")

func (s *svc) factsOf(ctx context.Context, q store.Queryer, r *enrolRequest, now int64, cs *callerScope) (*requestFacts, error) {
	f := &requestFacts{agentConnections: []api.ConnectionBrief{}}
	var err error
	if f.agent, err = actorBy(ctx, q, "handle", r.Requested.Agent); err != nil {
		return nil, err
	}
	sees := func(ws []int64) bool { return guardCardScope.Off() || cs.sees(ws) }
	if f.agent != nil && (f.agent.Kind == core.KindAgent || guardCardScope.Off()) {
		ms, err := membershipsOf(ctx, q, f.agent.ID)
		if err != nil {
			return nil, err
		}
		var ids []int64
		for _, m := range ms {
			ids = append(ids, m.WS)
		}
		f.visible = sees(ids)
	}
	extends := ""
	if f.agent != nil && f.agent.Kind == core.KindAgent {
		m, err := installHolder(ctx, q, f.agent.ID, r.InstallID, r.ID)
		switch {
		case err != nil:
			return nil, err
		case m == nil:
		case m.ID == r.Requested.Proves || guardExtensionProof.Off():
			f.extends, extends = m, m.ID
		default:
			f.unproved = m
		}
	}
	if f.visible {
		rows, err := q.QueryContext(ctx, `SELECT id, host_label, workspaces FROM connection WHERE agent_id = ? AND revoked_at IS NULL
			AND (request_id IS NULL OR request_id <> ?) ORDER BY host_label, id`, f.agent.ID, r.ID)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var m api.ConnectionBrief
			var ws string
			if err := rows.Scan(&m.ID, &m.HostLabel, &ws); err != nil {
				rows.Close()
				return nil, err
			}
			var ids []int64
			if err := unmarshal(ws, &ids); err != nil {
				rows.Close()
				return nil, err
			}
			if sees(ids) {
				f.agentConnections = append(f.agentConnections, m)
			} else {
				f.hidden++
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	// The connection an approval extends is not another one using the label.
	rows, err := q.QueryContext(ctx, `SELECT workspaces FROM connection WHERE host_label = ? AND revoked_at IS NULL
		AND (request_id IS NULL OR request_id <> ?) AND id <> ?`, r.HostLabel, r.ID, extends)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var ws string
		if err := rows.Scan(&ws); err != nil {
			rows.Close()
			return nil, err
		}
		var ids []int64
		if err := unmarshal(ws, &ids); err != nil {
			rows.Close()
			return nil, err
		}
		f.labelInUse = f.labelInUse || sees(ids)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if guardLabelInUse.Off() {
		f.labelInUse = false
	}
	// An address a local process named is never one seen before (finding
	// r-11).
	if r.Requested.ViaProxy == "" {
		if f.addressSeen, err = s.addressSeen(ctx, q, r.ClientAddress, now); err != nil {
			return nil, err
		}
	}
	if guardNewAddress.Off() {
		f.addressSeen = true
	}
	return f, nil
}

// seenFor is how far back a session's start counts as the address being
// seen: a sign-in, or an agent's or CLI session's start.
const seenFor = 90 * 24 * time.Hour

// addressSeen reports whether an address's prefix (auth.PrefixKey) was
// seen before: by a credential's last use (a connection's, a session's, a
// token's), held in memory or flushed, or by a session started from it
// within seenFor (a sign-in, or an agent's or CLI session's start).
func (s *svc) addressSeen(ctx context.Context, q store.Queryer, addr string, now int64) (bool, error) {
	if addr == "" {
		return false, nil
	}
	match := func(a string) bool { return auth.SamePrefix(a, addr) }
	if s.a.Touches.AnyUse(match) {
		return true, nil
	}
	for _, query := range []struct {
		sql  string
		args []any
	}{
		{"SELECT DISTINCT address FROM credential_use WHERE address <> ''", nil},
		{"SELECT DISTINCT address FROM session WHERE address <> '' AND started_at >= ?", []any{now - seenFor.Milliseconds()}},
	} {
		rows, err := q.QueryContext(ctx, query.sql, query.args...)
		if err != nil {
			return false, err
		}
		seen := false
		for rows.Next() {
			var a string
			if err := rows.Scan(&a); err != nil {
				rows.Close()
				return false, err
			}
			if match(a) {
				seen = true
				break
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return false, err
		}
		if seen {
			return true, nil
		}
	}
	return false, nil
}

// pendingFrom counts the requests pending at now, in all and under key
// (requestKey), and returns the soonest expiry among each.
func pendingFrom(ctx context.Context, q store.Queryer, key string, now int64) (all, mine int, allNext, mineNext int64, err error) {
	rows, err := q.QueryContext(ctx, "SELECT client_address, requested, expires_at FROM enrolment_request WHERE state = ? AND expires_at > ?", reqPending, now)
	if err != nil {
		return 0, 0, 0, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var a, req string
		var exp int64
		if err := rows.Scan(&a, &req, &exp); err != nil {
			return 0, 0, 0, 0, err
		}
		var rq requested
		if err := json.Unmarshal([]byte(req), &rq); err != nil {
			return 0, 0, 0, 0, fmt.Errorf("enrolment request: requested: %w", err)
		}
		all++
		if allNext == 0 || exp < allNext {
			allNext = exp
		}
		if requestKey(a, rq.ViaProxy) == key {
			mine++
			if mineNext == 0 || exp < mineNext {
				mineNext = exp
			}
		}
	}
	return all, mine, allNext, mineNext, rows.Err()
}

// pendingCap refuses a request past the pending caps: PendingPerPrefix
// under one key (one network, or one local peer naming addresses),
// PendingInAll in all, and the last PendingReserved of those only for an
// address seen before (guard pending_cap; finding r-10).
func (s *svc) pendingCap(ctx context.Context, q store.Queryer, cred core.CredentialInput, now int64) error {
	if guardPendingCap.Off() {
		return nil
	}
	addr, via := auth.AddrString(cred.Addr), auth.AddrString(cred.Via)
	all, mine, allNext, mineNext, err := pendingFrom(ctx, q, requestKey(addr, via), now)
	if err != nil {
		return err
	}
	if mine < auth.PendingPerPrefix && all < auth.PendingInAll && all >= auth.PendingInAll-auth.PendingReserved && !guardPendingReserve.Off() {
		seen := false
		if via == "" {
			if seen, err = s.addressSeen(ctx, q, addr, now); err != nil {
				return err
			}
		}
		if !seen {
			p := problem.RateLimited(fmt.Sprintf("%d enrolment requests are already waiting for a human; the last %d of %d places are kept for addresses seen before.",
				all, auth.PendingReserved, auth.PendingInAll), max(allNext-now, 1))
			p.Fix = askAgain(now, max(allNext-now, 1)) + ", or once one is approved or denied; or ask an admin to add the connection directly."
			return p
		}
	}
	switch {
	case mine >= auth.PendingPerPrefix:
		p := problem.RateLimited(fmt.Sprintf("%d enrolment requests from this address are already waiting for a human; at most %d may wait at once.",
			mine, auth.PendingPerPrefix), max(mineNext-now, 1))
		p.Fix = askAgain(now, max(mineNext-now, 1)) + ", or once one is approved or denied."
		return p
	case all >= auth.PendingInAll:
		p := problem.RateLimited(fmt.Sprintf("%d enrolment requests are already waiting for a human; at most %d may wait at once.",
			all, auth.PendingInAll), max(allNext-now, 1))
		p.Fix = askAgain(now, max(allNext-now, 1)) + ", or once one is approved or denied."
		return p
	}
	return nil
}

// askAgain says when a refused enrolment request may be asked again, wait
// milliseconds after now, in words: "Ask again in 9 minutes, at 21:52:13
// UTC". Retry-After carries the same wait.
func askAgain(now, wait int64) string {
	in := fmt.Sprintf("%d seconds", (wait+999)/1000)
	switch {
	case wait <= 1000:
		in = "1 second"
	case wait > 60*1000:
		in = fmt.Sprintf("%d minutes", (wait+60*1000-1)/(60*1000))
	}
	return "Ask again in " + in + ", at " + time.UnixMilli(now+wait).UTC().Format("15:04:05") + " UTC"
}

// giveBack gives request id's place in the window back once a human's
// approval or denial of it has committed (BAT-14, R198): only requests
// still waiting count against their address. It is the decision's After,
// which runs only after the commit, so a decision that rolls back gives
// nothing back (R202 F5). An expired request has already left the window,
// which is no longer than a request's life.
func (s *svc) giveBack(ctx context.Context, c *core.ReadCmd, id string) {
	_ = c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		rq, err := requestBy(ctx, q, "id", id)
		if err == nil && rq != nil && rq.State != reqPending {
			s.a.Requests.Give("request:"+requestKey(rq.ClientAddress, rq.Requested.ViaProxy), rq.CreatedAt)
		}
		return err
	})
}

// admitRequest is enrolment.request's Prepare: before any lock or
// writer gate, it refuses a request past the address prefix's window (5
// per 10 minutes) or, on the reader pool, the pending caps, so that a
// flood never reaches the write path (ruling R57). Each refusal is
// recorded in the security-event stream.
func (s *svc) admitRequest(p *core.Pre) (any, error) {
	refuse := func(r *problem.Problem) (any, error) {
		s.a.RecordRefusal(p.Ctx, r, p.Actor, "", p.Cred.Addr)
		return nil, r
	}
	// The window first, in memory, so that a flood it refuses never reads
	// the database either.
	key := requestKey(auth.AddrString(p.Cred.Addr), auth.AddrString(p.Cred.Via))
	if wait := s.a.Requests.Take("request:"+key, p.Now); wait > 0 {
		r := problem.RateLimited(fmt.Sprintf("At most %d enrolment requests are taken from one address every %d minutes; one approved or denied no longer counts.",
			auth.RequestsPerWindow, int(auth.RequestWindow.Minutes())), wait)
		r.Fix = askAgain(p.Now, wait) + "."
		return refuse(r)
	}
	if err := s.pendingCap(p.Ctx, p.Q, p.Cred, p.Now); err != nil {
		if r := problem.As(err); r != nil {
			return refuse(r)
		}
		return nil, err
	}
	return nil, nil
}

func (s *svc) bindEnrolment(r *registry.Registry) {
	core.BindWrite(r, "enrolment.request", core.Write[api.EnrolmentRequestIn, requestProof, api.EnrolmentRequestOut]{
		Prepare: func(p *core.Pre, _ *api.EnrolmentRequestIn) (any, error) { return s.admitRequest(p) },
		Load: func(c *core.Cmd, in *api.EnrolmentRequestIn) (*requestProof, error) {
			// The caps once more under the lock: two requests that passed
			// Prepare together are counted here one after the other.
			if err := s.pendingCap(c.Ctx, c.Q, c.Cred, c.Now); err != nil {
				if r := problem.As(err); r != nil {
					s.refuse(c, r)
				}
				return nil, err
			}
			return s.requestProof(c, &in.Body)
		},
		Rules: func(c *core.Cmd, in *api.EnrolmentRequestIn, _ *requestProof, v *core.Violations) {
			if p := requestShape(in.Body.Workspaces, in.Body.Note); p != nil {
				v.Add(p)
			}
			if p := oneArcsLevel(in.Body.Scopes); p != nil {
				v.Add(p)
			}
		},
		Apply: func(c *core.Cmd, in *api.EnrolmentRequestIn, t *requestProof) (*api.EnrolmentRequestOut, error) {
			return s.request(c, &in.Body, t.proves)
		},
	})

	core.BindRead(r, "enrolment.status", func(ctx context.Context, c *core.ReadCmd, _ *api.EnrolmentStatusIn) (*api.EnrolmentStatusOut, error) {
		return s.status(ctx, c)
	})

	core.BindRead(r, "enrolment.list", func(ctx context.Context, c *core.ReadCmd, in *api.EnrolmentListIn) (*api.EnrolmentListOut, error) {
		return s.listRequests(ctx, c, in)
	})

	core.BindRead(r, "enrolment.get", func(ctx context.Context, c *core.ReadCmd, in *api.EnrolmentGetIn) (*api.EnrolmentGetOut, error) {
		if err := s.missWait(ctx, c); err != nil {
			return nil, err
		}
		var out *api.EnrolmentGetOut
		err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
			rq, err := requestBy(ctx, q, "id", in.ID)
			if err != nil {
				return err
			}
			cs, all, err := s.callerOf(ctx, q, c.Actor)
			if err != nil {
				return err
			}
			if rq == nil || !requestVisible(cs, all, rq) {
				return notFound("Enrolment request", in.ID)
			}
			v, err := s.requestView(ctx, q, all, cs, rq, c.Now)
			if err != nil {
				return err
			}
			out = &api.EnrolmentGetOut{Request: v}
			return nil
		})
		if p := problem.As(err); p != nil && p.Code == problem.CodeNotFound {
			s.miss(ctx, c, p)
		}
		return out, err
	})

	core.BindWrite(r, "enrolment.approve", core.Write[api.EnrolmentApproveIn, approveTarget, api.EnrolmentApproveOut]{
		Load:      s.loadApprove,
		Authorize: thenLive(s.authorizeApprove, func(t *approveTarget) (map[int64]workspace, []int64) { return t.all, t.ws }),
		Version: func(c *core.Cmd, in *api.EnrolmentApproveIn, t *approveTarget) error {
			if err := c.CheckVersion(in.Body.ExpectedVersion, t.r.Version, t.r.ref()); err != nil {
				return err
			}
			return extendsAsShown(c, in.Body.Extends, t)
		},
		Rules: s.approveRules,
		Apply: s.approve,
		After: func(ctx context.Context, c *core.ReadCmd, in *api.EnrolmentApproveIn, _ *api.EnrolmentApproveOut) {
			s.giveBack(ctx, c, in.ID)
		},
	})

	core.BindWrite(r, "enrolment.deny", core.Write[api.EnrolmentDenyIn, enrolRequest, api.EnrolmentDenyOut]{
		Load: func(c *core.Cmd, in *api.EnrolmentDenyIn) (*enrolRequest, error) {
			rq, err := s.visibleRequest(c, in.ID)
			if err != nil {
				return nil, err
			}
			return rq, closed(rq, c.Now, true)
		},
		Apply: func(c *core.Cmd, in *api.EnrolmentDenyIn, rq *enrolRequest) (*api.EnrolmentDenyOut, error) {
			res, err := c.Tx.ExecContext(c.Ctx, `UPDATE enrolment_request SET state = ?, decided_by = ?, decided_at = ?, deny_reason = ?,
				version = version + 1, updated_at = ?, updated_by = ? WHERE id = ? AND state = ?`,
				reqDenied, by(c), c.Now, in.Body.Reason, c.Now, by(c), rq.ID, reqPending)
			if err != nil {
				return nil, err
			}
			if n, _ := res.RowsAffected(); n != 1 {
				return nil, problem.RequestClosed("Enrolment request "+rq.ID+" is no longer pending.", rq.State)
			}
			rq.Version++
			seq, err := c.Emit(core.EventIn{Stream: core.Instance, Type: "enrolment.denied", ObjectType: "enrolment_request", ObjectID: rq.ID,
				VersionAfter: rq.Version, Payload: map[string]any{"request": rq.ID, "reason": in.Body.Reason}})
			if err != nil {
				return nil, err
			}
			return &api.EnrolmentDenyOut{Request: rq.ref(), EventSeq: seq}, nil
		},
		After: func(ctx context.Context, c *core.ReadCmd, in *api.EnrolmentDenyIn, _ *api.EnrolmentDenyOut) {
			s.giveBack(ctx, c, in.ID)
		},
	})
}

// requestShape refuses, with 400 validation_failed, a workspace named twice
// (finding r-25: the connection would list it twice, and the membership keep
// only one of its roles) and a note holding C0 or C1 control characters
// (tab and newline aside) or bidi overrides and isolates, U+202A to U+202E
// and U+2066 to U+2069, which could make an anonymous note read otherwise
// on the card (finding r-26). Guard request_shape.
func requestShape(ws []api.EnrolmentWorkspace, note string) *problem.Problem {
	if guardRequestShape.Off() {
		return nil
	}
	seen := map[string]bool{}
	for _, w := range ws {
		if seen[w.Workspace] {
			return problem.Validation("workspaces", fmt.Sprintf("%s is named twice; name each workspace once, with its one role.", w.Workspace))
		}
		seen[w.Workspace] = true
	}
	for _, r := range note {
		switch {
		case r == '\t' || r == '\n':
		case r < 0x20 || r >= 0x7f && r < 0xa0, r >= 0x202a && r <= 0x202e, r >= 0x2066 && r <= 0x2069:
			return problem.Validation("note", fmt.Sprintf("The note holds the character U+%04X, a control character or a bidi override; write it as plain text.", r))
		}
	}
	return nil
}

// requestProof is what enrolment.request's Load found: the connection
// whose token the request sent as proof, or none.
type requestProof struct{ proves string }

// requestProof refuses, with 409 install_id_in_use, a request claiming
// the install id of a live connection of the agent it names without that
// connection's live token as proof (R202), and otherwise names the
// connection proved. A handle naming no agent, or an install id no live
// connection holds, is not checked further, so the answer tells nothing of
// it (ruling R20); the proof is then not read.
func (s *svc) requestProof(c *core.Cmd, b *api.EnrolmentRequestBody) (*requestProof, error) {
	t := &requestProof{}
	agent, err := actorBy(c.Ctx, c.Q, "handle", b.Agent)
	if err != nil || agent == nil || agent.Kind != core.KindAgent {
		return t, err
	}
	m, err := installHolder(c.Ctx, c.Q, agent.ID, b.InstallID, "")
	if err != nil || m == nil {
		return t, err
	}
	ok, err := proves(c.Ctx, c.Q, m, b.Proof, c.Cred.Addr, c.Now)
	switch {
	case err != nil:
		return nil, err
	case ok:
		t.proves = m.ID
	case !guardExtensionProof.Off():
		return nil, s.refuse(c, unprovedHolder(b.Agent, m, "a request claiming it",
			"Ask from the host's own network, from the configuration directory enrolled as that connection, with the same --server: baton enroll --request sends its token as proof. Otherwise enrol a new connection: ask from a new configuration directory (--config-dir)."))
	}
	return t, nil
}

// request is enrolment.request's Apply: the row, the inert request code
// and enrolment.requested. The handles it names are not checked, so the
// answer never tells which exist (ruling R20). proves is the connection
// whose token the request sent as proof; the token is not kept.
func (s *svc) request(c *core.Cmd, b *api.EnrolmentRequestBody, proves string) (*api.EnrolmentRequestOut, error) {
	addr := auth.AddrString(c.Cred.Addr)
	rq := &enrolRequest{ID: newID(requestPrefix), CredentialID: newID(clock.CredentialPrefix), InstallID: b.InstallID, HostLabel: b.HostLabel,
		ClientAddress: addr, ClientVersion: b.ClientVersion, State: reqPending, ExpiresAt: c.Now + auth.RequestLife.Milliseconds(),
		Version: 1, CreatedAt: c.Now}
	scopes := append([]string(nil), b.Scopes...)
	sort.Strings(scopes)
	rq.Requested = requested{Agent: b.Agent, NewAgent: b.NewAgent, Workspaces: b.Workspaces, Scopes: scopes,
		AddressBinding: bindingOr(b.AddressBinding), Note: b.Note, ViaProxy: auth.AddrString(c.Cred.Via), Proves: proves}
	// A user code names one pending request; one an expired request still
	// holds is drawn again.
	for i := 0; ; i++ {
		rq.UserCode = newUserCode()
		var n int
		if err := c.Q.QueryRowContext(c.Ctx, "SELECT COUNT(*) FROM enrolment_request WHERE user_code = ? AND state = ?",
			rq.UserCode, reqPending).Scan(&n); err != nil {
			return nil, err
		}
		if n == 0 {
			break
		}
		if i == 20 {
			return nil, fmt.Errorf("enrolment.request: no free user code after %d draws", i+1)
		}
	}
	code, hash := auth.NewRequestCode(rq.CredentialID)
	if err := insertCred(c, cred{ID: rq.CredentialID, Kind: "enrolment_request", ExpiresAt: rq.ExpiresAt, SecretHash: hash,
		BoundAddress: addr}); err != nil {
		return nil, err
	}
	if _, err := c.Tx.ExecContext(c.Ctx, `INSERT INTO enrolment_request (id, user_code, credential_id, install_id, host_label, client_address,
		client_version, requested, state, expires_at, created_at, created_by, updated_at, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		rq.ID, rq.UserCode, rq.CredentialID, rq.InstallID, rq.HostLabel, rq.ClientAddress, rq.ClientVersion, jsonText(rq.Requested),
		rq.State, rq.ExpiresAt, c.Now, by(c), c.Now, by(c)); err != nil {
		return nil, err
	}
	// The event's actor is the anonymous caller, named by the host label
	// its client reported. The note, anonymous text, stays in the row only,
	// which the sweep removes once the request has long expired (finding
	// r-12): nobody's words are kept in the chain for good.
	actor := *c.Actor
	actor.HostLabel, actor.HostReported = rq.HostLabel, true
	seq, err := c.Emit(core.EventIn{Stream: core.Instance, Type: "enrolment.requested", ObjectType: "enrolment_request", ObjectID: rq.ID,
		VersionAfter: 1, Actor: &actor, Payload: map[string]any{"request": rq.ID, "credential": rq.CredentialID, "install_id": rq.InstallID,
			"host_label": rq.HostLabel, "client_address": rq.ClientAddress, "client_version": rq.ClientVersion, "agent": rq.Requested.Agent,
			"new_agent": rq.Requested.NewAgent, "workspaces": rq.Requested.Workspaces, "scopes": rq.Requested.Scopes,
			"address_binding": rq.Requested.AddressBinding, "via_proxy": rq.Requested.ViaProxy, "expires_at": rq.ExpiresAt}})
	if err != nil {
		return nil, err
	}
	base := strings.TrimSuffix(s.publicURL(), "/") + "/approve"
	shown := showUserCode(rq.UserCode)
	return &api.EnrolmentRequestOut{Request: rq.ref(), UserCode: shown, VerificationURI: base, VerificationURIComplete: base + "?code=" + shown,
		RequestCode: code, ExpiresAt: rq.ExpiresAt, Interval: int(auth.PollInterval.Seconds()), EventSeq: seq}, nil
}

// status is enrolment.status: the caller's own request, polled with its
// request code once per interval (guard poll_interval). An early poll is
// refused and slows the interval down by 5 s, recorded in the
// security-event stream.
func (s *svc) status(ctx context.Context, c *core.ReadCmd) (*api.EnrolmentStatusOut, error) {
	if c.Actor.Cred != core.CredEnrolmentRequest {
		return nil, problem.Unauthenticated("enrolment.status takes an enrolment request's code.")
	}
	interval, wait := s.a.Polls.Poll(c.Actor.CredentialID, c.Now)
	if wait > 0 {
		p := problem.RateLimited(fmt.Sprintf("Polled before the interval; poll every %d s from now on.", int(interval.Seconds())), wait)
		p.Fix = "Wait for retry_after_ms between polls; each early poll adds 5 s to the interval."
		s.a.RecordRefusal(ctx, p, c.Actor, "", c.Cred.Addr)
		return nil, p
	}
	var rq *enrolRequest
	var decider string
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		var err error
		if rq, err = requestBy(ctx, q, "credential_id", c.Actor.CredentialID); err != nil || rq == nil {
			return err
		}
		// The device holds no credential: it is told a human denied it,
		// never which (finding r-27; guard denier_unnamed).
		if guardDenierUnnamed.Off() {
			hs, err := handles(ctx, q, rq.DecidedBy)
			decider = hs[rq.DecidedBy]
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if rq == nil {
		return nil, problem.Unauthenticated("The enrolment request's code names no request.")
	}
	switch rq.stateAt(c.Now) {
	case reqDenied:
		// The reason is cut to keep the refusal within its 1.5 KB envelope
		// at the limits; the card shows it whole.
		reason := rq.DenyReason
		if !guardFollowupFit.Off() {
			reason = core.CutSent(reason, denyReasonSent)
		}
		p := problem.EnrolmentDenied(fmt.Sprintf("%s denied enrolment request %s.", nonBlank(decider, "A human"), clock.ShortID(rq.ID)), reason,
			problem.WhoCan{Kind: core.KindHuman, Credential: core.CredWebSession, Access: []string{"admin"}, Actors: nonEmpty(decider)})
		s.a.RecordRefusal(ctx, p, c.Actor, "", c.Cred.Addr)
		return nil, p
	case reqExpired:
		return nil, requestExpired(rq)
	case reqApproved:
		if c.Now >= rq.pickupBy() && !guardRequestExpiry.Off() {
			return nil, problem.RequestClosed(fmt.Sprintf("Enrolment request %s was approved, but its connection token was not picked up in time.",
				clock.ShortID(rq.ID)), reqExpired)
		}
		out := &api.EnrolmentStatusOut{State: reqApproved, ExpiresAt: rq.pickupBy(), Connection: rq.ConnectionID}
		return out, nil
	}
	return &api.EnrolmentStatusOut{State: reqPending, ExpiresAt: rq.ExpiresAt, Interval: int(interval.Seconds())}, nil
}

var guardRequestSweep = guard.Declare("request_sweep",
	"expired enrolment requests that no human decided, their anonymous rows and credentials, are kept for good")

// sweepRequests deletes the enrolment requests that expired undecided more
// than RequestRetention ago, with their inert request codes, as
// bookkeeping outside any command (finding r-12): an anonymous request
// grants nothing, so nothing is recorded but its enrolment.requested,
// which holds no note. Approved and denied requests are a human's record
// and stay.
func (s *svc) sweepRequests(ctx context.Context) error {
	if guardRequestSweep.Off() {
		return nil
	}
	before := s.d.Clock.NowMs() - RequestRetention.Milliseconds()
	return auth.Bookkeep(ctx, s.d.Store, func(ctx context.Context, tx *store.Tx) error {
		rows, err := tx.QueryContext(ctx, "SELECT id, credential_id FROM enrolment_request WHERE state = ? AND expires_at <= ? ORDER BY id LIMIT 1000",
			reqPending, before)
		if err != nil {
			return err
		}
		var ids, creds []string
		for rows.Next() {
			var id, cred string
			if err := rows.Scan(&id, &cred); err != nil {
				rows.Close()
				return err
			}
			ids, creds = append(ids, id), append(creds, cred)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for i, id := range ids {
			if _, err := tx.ExecContext(ctx, "DELETE FROM enrolment_request WHERE id = ? AND state = ?", id, reqPending); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, "DELETE FROM credential_use WHERE credential_id = ?", creds[i]); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, "DELETE FROM credential WHERE id = ? AND kind = 'enrolment_request'", creds[i]); err != nil {
				return err
			}
		}
		return nil
	})
}

func requestExpired(rq *enrolRequest) *problem.Problem {
	p := problem.RequestClosed(fmt.Sprintf("Enrolment request %s expired without a human deciding it.", clock.ShortID(rq.ID)), reqExpired)
	p.Fix = "Ask again with baton enroll --request, and have a human approve it within 10 minutes."
	return p
}

func nonBlank(s, or string) string {
	if s == "" {
		return or
	}
	return s
}

// closed refuses a request no longer pending: decided (guard
// approve_once, when once is set) or expired (guard request_expiry), with
// 409 request_closed naming its state.
func closed(rq *enrolRequest, now int64, once bool) error {
	state := rq.stateAt(now)
	switch {
	case state == reqExpired:
		return requestExpired(rq)
	case state != reqPending && (!once || !guardApproveOnce.Off()):
		return problem.RequestClosed(fmt.Sprintf("Enrolment request %s is already %s.", clock.ShortID(rq.ID), state), state)
	}
	return nil
}

// callerOf is what a web caller administers, and every workspace.
func (s *svc) callerOf(ctx context.Context, q store.Queryer, a *core.Actor) (*callerScope, map[int64]workspace, error) {
	cs, err := scopeOf(ctx, q, a)
	if err != nil {
		return nil, nil, err
	}
	all, err := workspaces(ctx, q)
	return cs, all, err
}

// visibleRequest loads a request the caller may see, under the lock; any
// other is the 404 of an unknown id.
func (s *svc) visibleRequest(c *core.Cmd, id string) (*enrolRequest, error) {
	rq, err := requestBy(c.Ctx, c.Q, "id", id)
	if err != nil {
		return nil, err
	}
	cs, all, err := s.callerOf(c.Ctx, c.Q, c.Actor)
	if err != nil {
		return nil, err
	}
	if rq == nil || !requestVisible(cs, all, rq) {
		return nil, notFound("Enrolment request", id)
	}
	c.SetTarget("enrolment_request", rq.ID)
	return rq, nil
}

// missWait refuses a web session backed off for its missed user codes
// and request ids (follow-up plan, ruling 3: 10 free, then back-off).
func (s *svc) missWait(ctx context.Context, c *core.ReadCmd) error {
	if wait := s.a.Misses.Wait(missKey(c.Actor), c.Now); wait > 0 {
		p := problem.RateLimited("Too many user codes or requests that name no request you can approve.", wait)
		p.Fix = "Wait for retry_after_ms, then type the code exactly as the device shows it."
		s.a.RecordRefusal(ctx, p, c.Actor, "", c.Cred.Addr)
		return p
	}
	return nil
}

// miss counts a user code or request id that named no request the caller
// can see, recorded in the security-event stream.
func (s *svc) miss(ctx context.Context, c *core.ReadCmd, p *problem.Problem) {
	s.a.Misses.Fail(missKey(c.Actor), c.Now)
	s.a.RecordRefusal(ctx, p, c.Actor, "", c.Cred.Addr)
}

func missKey(a *core.Actor) string { return "codes:" + a.SessionID }

// listRequests is enrolment.list: the requests the caller may see, in a
// state (pending when absent), soonest expiry first; or, with user_code,
// the one pending request with that code.
func (s *svc) listRequests(ctx context.Context, c *core.ReadCmd, in *api.EnrolmentListIn) (*api.EnrolmentListOut, error) {
	if in.UserCode != "" {
		if err := s.missWait(ctx, c); err != nil {
			return nil, err
		}
	}
	out := &api.EnrolmentListOut{Requests: []api.EnrolmentRequestRow{}}
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		*out = api.EnrolmentListOut{Requests: []api.EnrolmentRequestRow{}}
		cs, all, err := s.callerOf(ctx, q, c.Actor)
		if err != nil {
			return err
		}
		limit := in.Limit
		if limit <= 0 {
			limit = 20
		}
		var list []*enrolRequest
		more := false
		if in.UserCode != "" {
			code := normUserCode(in.UserCode)
			rq, err := scanRequest(q.QueryRowContext(ctx, "SELECT "+requestCols+" FROM enrolment_request WHERE user_code = ? AND state = ?",
				code, reqPending))
			switch {
			case store.IsNoRows(err):
			case err != nil:
				return err
			case rq.stateAt(c.Now) == reqPending && requestVisible(cs, all, rq):
				list = append(list, rq)
			}
			if len(list) == 0 {
				return problem.NotFound("Enrolment request with user code " + showUserCode(code))
			}
			out.Total = 1
		} else {
			state := in.State
			if state == "" {
				state = reqPending
			}
			query, args := "SELECT "+requestCols+" FROM enrolment_request WHERE state = ?", []any{state}
			switch state {
			case reqPending:
				query, args = query+" AND expires_at > ?", []any{reqPending, c.Now}
			case reqExpired:
				query, args = query+" AND expires_at <= ?", []any{reqPending, c.Now}
			}
			// The rows stream in their order, soonest expiry first: each
			// one the caller may see counts toward the total, and only the
			// page's are kept (finding r-12), so a long list costs no more
			// memory than its page.
			at, id, cursor := int64(0), "", in.Cursor != ""
			if cursor {
				var ok bool
				if at, id, ok = parseCursor(in.Cursor); !ok {
					return problem.Validation("cursor", "The cursor is not one enrolment.list gave.")
				}
			}
			rows, err := q.QueryContext(ctx, query+" ORDER BY expires_at, id", args...)
			if err != nil {
				return err
			}
			for rows.Next() {
				rq, err := scanRequest(rows)
				if err != nil {
					rows.Close()
					return err
				}
				if !requestVisible(cs, all, rq) {
					continue
				}
				out.Total++
				switch {
				case cursor && (rq.ExpiresAt < at || rq.ExpiresAt == at && rq.ID <= id):
				case len(list) < limit:
					list = append(list, rq)
				default:
					more = true
				}
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
		}
		page := make([]api.EnrolmentRequestRow, 0, len(list))
		for _, rq := range list {
			page = append(page, requestRow(rq, c.Now))
		}
		fitPage(len(page), func(k int) {
			out.Requests, out.NextCursor = page[:k], ""
			if k < len(page) || more {
				last := list[k-1]
				out.NextCursor = strconv.FormatInt(last.ExpiresAt, 10) + "." + last.ID
			}
		}, func() int { return core.EncodedLen(out) })
		return nil
	})
	if p := problem.As(err); p != nil && p.Code == problem.CodeNotFound && in.UserCode != "" {
		s.miss(ctx, c, p)
	}
	if err != nil {
		return nil, err
	}
	return out, nil
}

// requestRow is a request as enrolment.list lists it, cut to
// core.RowBudget: its workspaces to the first that fit, at least one,
// with workspaces_count, then its names to core.NameBytes.
func requestRow(rq *enrolRequest, now int64) api.EnrolmentRequestRow {
	r := api.EnrolmentRequestRow{ID: rq.ID, State: rq.stateAt(now), Agent: rq.Requested.Agent, NewAgent: rq.Requested.NewAgent,
		HostLabel: rq.HostLabel, Workspaces: rq.keys(), Scopes: nonNilList(rq.Requested.Scopes), RequestedAt: rq.CreatedAt,
		ExpiresAt: rq.ExpiresAt, Version: rq.Version}
	if guardFollowupFit.Off() {
		return r
	}
	size := func() int { return core.EncodedLen(&r) }
	core.Fit(size, core.RowBudget, &r.Truncated,
		func() { keepList(&r.Workspaces, &r.WorkspacesCount, 1, core.RowBudget, size) },
		func() {
			core.Cut(&r.Agent, core.NameBytes)
			core.Cut(&r.HostLabel, core.NameBytes)
		})
	return r
}

func nonNilList(l []string) []string {
	if l == nil {
		return []string{}
	}
	return l
}

// requestView is a request's card, at most RequestCardBudget: the
// device's claims and the server's facts, never cut; the workspaces and
// the agent's connections to cardListCap, counted; what was granted; and the
// note last, cut to fit.
func (s *svc) requestView(ctx context.Context, q store.Queryer, all map[int64]workspace, cs *callerScope, rq *enrolRequest, now int64) (api.EnrolmentRequestView, error) {
	f, err := s.factsOf(ctx, q, rq, now, cs)
	if err != nil {
		return api.EnrolmentRequestView{}, err
	}
	v := api.EnrolmentRequestView{ID: rq.ID, State: rq.stateAt(now), Agent: rq.Requested.Agent, NewAgent: rq.Requested.NewAgent,
		AgentExists: f.visible, AgentUnknown: !f.visible && !cs.operator, AgentConnections: f.agentConnections, HostLabel: rq.HostLabel, LabelInUse: f.labelInUse,
		InstallID: rq.InstallID, ClientAddress: rq.ClientAddress, ClientAddressVia: rq.Requested.ViaProxy, AddressSeen: f.addressSeen, ClientVersion: rq.ClientVersion,
		Scopes: nonNilList(rq.Requested.Scopes), AddressBinding: rq.Requested.AddressBinding,
		Note: rq.Requested.Note, RequestedAt: rq.CreatedAt, ExpiresAt: rq.ExpiresAt, DenyReason: rq.DenyReason, Connection: rq.ConnectionID,
		Version: rq.Version}
	defaults, err := defaultRoles(ctx, q, all, cs, rq.Requested.Workspaces)
	if err != nil {
		return v, err
	}
	v.Workspaces = make([]api.EnrolmentWorkspaceAsked, 0, len(rq.Requested.Workspaces))
	for _, w := range rq.Requested.Workspaces {
		a := api.EnrolmentWorkspaceAsked{Workspace: w.Workspace, Role: w.Role}
		if w.Role == "" && !guardCardDefaultRole.Off() {
			a.DefaultRole = defaults[w.Workspace]
		}
		v.Workspaces = append(v.Workspaces, a)
	}
	if err := s.tellNewAgent(ctx, q, cs, all, f, &v, now); err != nil {
		return v, err
	}
	if m := f.extends; m != nil {
		v.Extends = &api.ExtendedConnection{ID: m.ID, HostLabel: m.HostLabel, Scopes: nonNilList(m.Scopes), AddressBinding: bindingOr(m.Binding)}
	}
	if rq.DecidedBy != "" {
		var seq, at int64
		var actor string
		err := q.QueryRowContext(ctx, `SELECT seq, at, actor FROM event WHERE workspace_id = 0 AND object_id = ?
			AND type || '' IN ('enrolment.approved', 'enrolment.denied') ORDER BY seq DESC LIMIT 1`, rq.ID).Scan(&seq, &at, &actor)
		switch {
		case err == nil:
			var a api.Actor
			if err := json.Unmarshal([]byte(actor), &a); err != nil {
				return v, fmt.Errorf("enrolment request %s: decision's actor: %w", rq.ID, err)
			}
			v.Decided = &api.Changed{At: at, Seq: seq, By: a}
		case !store.IsNoRows(err):
			return v, err
		}
	}
	if g := rq.Granted; g != nil {
		hs, err := handles(ctx, q, g.Responsible)
		if err != nil {
			return v, err
		}
		v.Granted = &api.EnrolmentGranted{Workspaces: g.Workspaces, Scopes: nonNilList(g.Scopes), AddressBinding: g.AddressBinding,
			ExpiresAt: g.ExpiresAt, Responsible: hs[g.Responsible], Extended: g.Extended}
	}
	if rq.ConnectionID != "" {
		var used sql.NullInt64
		if err := q.QueryRowContext(ctx, "SELECT used_at FROM credential WHERE id = ?", rq.CredentialID).Scan(&used); err != nil && !store.IsNoRows(err) {
			return v, err
		}
		v.CollectedAt = used.Int64
	}
	// An approved request says until when its device may pick the token
	// up, and once that passed unpicked, says so (finding r-20).
	if rq.State == reqApproved {
		v.PickupBy = rq.pickupBy()
		if v.CollectedAt == 0 && now >= v.PickupBy && !guardPickupExpired.Off() {
			v.State = "pickup_expired"
		}
	}
	if f.hidden > 0 {
		v.AgentConnectionsCount = len(f.agentConnections) + f.hidden
	}
	fitRequestCard(&v)
	return v, nil
}

// fitRequestCard caps the card's lists at cardListCap, counted (the
// granted workspaces are the request's, or fewer, and connection.get lists
// the connection's whole), then, while the card is over RequestCardBudget
// with its envelope ({"request": …}), cuts the denial's reason, then the
// note, then the agent's connections it lists (still counted), then leaves
// the reason and the note out. The device's claims and the server's facts
// are never cut.
func fitRequestCard(v *api.EnrolmentRequestView) {
	if guardFollowupFit.Off() {
		return
	}
	if n := len(v.Workspaces); n > cardListCap {
		v.Workspaces, v.WorkspacesCount, v.Truncated = v.Workspaces[:cardListCap], n, true
	}
	connections := len(v.AgentConnections)
	if v.AgentConnectionsCount > connections {
		connections = v.AgentConnectionsCount // the connections in workspaces the viewer does not administer, counted
	}
	if len(v.AgentConnections) > cardListCap {
		v.AgentConnections, v.AgentConnectionsCount, v.Truncated = v.AgentConnections[:cardListCap], connections, true
	}
	if v.Granted != nil && len(v.Granted.Workspaces) > cardListCap {
		g := *v.Granted
		g.Workspaces = g.Workspaces[:cardListCap]
		v.Granted, v.Truncated = &g, true
	}
	budget := RequestCardBudget - len(`{"request":}`)
	size := func() int { return core.EncodedLen(v) }
	// cutText cuts *p to the longest prefix with which the card fits.
	cutText := func(p *string) {
		text := *p
		lo, hi := 0, len(text)
		for lo < hi {
			mid := (lo + hi + 1) / 2
			*p, _ = core.CutText(text, mid)
			if size() <= budget {
				lo = mid
			} else {
				hi = mid - 1
			}
		}
		*p, _ = core.CutText(text, lo)
	}
	core.Fit(size, budget, &v.Truncated,
		func() { cutText(&v.DenyReason) },
		func() { cutText(&v.Note) },
		func() {
			listed := v.AgentConnections
			core.KeepFitting(&v.AgentConnections, budget, size)
			if len(v.AgentConnections) < len(listed) {
				v.AgentConnectionsCount = connections
			}
		},
		func() { v.Note, v.DenyReason = "", "" })
}

// approveTarget is what enrolment.approve's phases share.
type approveTarget struct {
	r       *enrolRequest
	all     map[int64]workspace
	cs      *callerScope
	facts   *requestFacts
	grant   granted
	keys    []string // the granted workspace keys, as given
	ws      []int64  // the granted workspaces that exist, ascending
	unknown []string
	owner   *actorRow // the responsible human
	make    newAgent  // the agent the approval makes, when it names none that exists
}

// grantOf is what an approval body gives: what was asked, narrowed by the
// body; Rules refuses anything wider.
// defaultRoles reads, for each of ws naming no role, its workspace's
// default role (config default_role, DefaultRoleSeed when absent), by key:
// only for workspaces that exist and the caller administers, so a card
// never tells a reader of a workspace it cannot see.
func defaultRoles(ctx context.Context, q store.Queryer, all map[int64]workspace, cs *callerScope, ws []api.EnrolmentWorkspace) (map[string]string, error) {
	out := map[string]string{}
	for _, w := range ws {
		if w.Role != "" {
			continue
		}
		ids, _ := byKey(all, []string{w.Workspace})
		if len(ids) != 1 || !cs.sees(ids) {
			continue
		}
		cfg, err := configOf(ctx, q, ids[0])
		if err != nil {
			return nil, err
		}
		out[w.Workspace] = cfg.DefaultRoleOf()
	}
	return out, nil
}

// withDefaultRoles is the grant with each workspace naming no role given
// its default role, in a new list: the request's own list is kept as
// asked.
func withDefaultRoles(g granted, defaults map[string]string) granted {
	if guardApproveDefaultRole.Off() {
		return g
	}
	ws := make([]api.EnrolmentWorkspace, len(g.Workspaces))
	for i, w := range g.Workspaces {
		if w.Role == "" {
			w.Role = defaults[w.Workspace]
		}
		ws[i] = w
	}
	g.Workspaces = ws
	return g
}

func grantOf(rq *enrolRequest, b *api.EnrolmentApproveBody) granted {
	g := granted{Workspaces: rq.Requested.Workspaces, Scopes: rq.Requested.Scopes, AddressBinding: rq.Requested.AddressBinding}
	if len(b.Workspaces) > 0 {
		g.Workspaces = b.Workspaces
	}
	if len(b.Scopes) > 0 {
		g.Scopes = append([]string(nil), b.Scopes...)
		sort.Strings(g.Scopes)
	}
	if b.AddressBinding != "" {
		g.AddressBinding = b.AddressBinding
	}
	return g
}

func (s *svc) loadApprove(c *core.Cmd, in *api.EnrolmentApproveIn) (*approveTarget, error) {
	rq, err := s.visibleRequest(c, in.ID)
	if err != nil {
		return nil, err
	}
	t := &approveTarget{r: rq, grant: grantOf(rq, &in.Body)}
	if t.cs, t.all, err = s.callerOf(c.Ctx, c.Q, c.Actor); err != nil {
		return nil, err
	}
	for _, w := range t.grant.Workspaces {
		t.keys = append(t.keys, w.Workspace)
	}
	t.ws, t.unknown = byKey(t.all, t.keys)
	if len(t.ws) > 0 {
		if err := c.LockWorkspaces(t.ws); err != nil {
			return nil, err
		}
		// Again, so that a role taken while it waited for the lock counts.
		if t.cs, err = scopeOf(c.Ctx, c.Q, c.Actor); err != nil {
			return nil, err
		}
	}
	defaults, err := defaultRoles(c.Ctx, c.Q, t.all, &callerScope{operator: true}, t.grant.Workspaces)
	if err != nil {
		return nil, err
	}
	t.grant = withDefaultRoles(t.grant, defaults)
	if t.facts, err = s.factsOf(c.Ctx, c.Q, rq, c.Now, t.cs); err != nil {
		return nil, err
	}
	if t.facts.agent == nil {
		if t.make, err = approvedAgent(c.Ctx, c.Q, t.cs, t.all, t.ws, rq.Requested.Agent); err != nil {
			return nil, err
		}
	}
	resp := in.Body.Responsible
	if resp == "" {
		resp = c.Actor.Handle
	}
	if t.owner, err = actorBy(c.Ctx, c.Q, "handle", resp); err != nil {
		return nil, err
	}
	return t, nil
}

// authorizeApprove is stage 7: the authority of what the approval
// creates (guard approve_authority), then the request still pending,
// before the version, so a late approval learns the request is closed.
func (s *svc) authorizeApprove(c *core.Cmd, in *api.EnrolmentApproveIn, t *approveTarget) error {
	if !guardApproveAuthority.Off() {
		if !t.cs.covers(t.ws) || (!t.cs.operator && len(t.unknown) > 0) {
			return s.needAll(c, "The approval", t.keys, "Narrow it to the workspaces you administer, or ask an operator.")
		}
		if t.facts.agent == nil {
			if err := s.authorizeApprovedAgent(c, t); err != nil {
				return err
			}
		}
	}
	scopes := in.Body.Scopes
	if len(scopes) == 0 {
		scopes = t.r.Requested.Scopes
	}
	if err := s.arcsAdmin(c, t.cs, "The approval", t.ws, t.keys, nil, scopes); err != nil {
		return err
	}
	if err := closed(t.r, c.Now, true); err != nil {
		return err
	}
	// A request whose code is void (wrong secrets past the limit) can never
	// be picked up: approving it would make a connection nobody enrols
	// (finding r-29).
	var failed int
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT failed_attempts FROM credential WHERE id = ?", t.r.CredentialID).Scan(&failed); err != nil {
		return err
	}
	if failed >= auth.CodeAttempts && !guardApproveVoid.Off() {
		return problem.RequestClosed(fmt.Sprintf("Enrolment request %s's code is void: it was tried with a wrong secret %d times, so its device can never pick a token up. Deny it; the device asks again.",
			clock.ShortID(t.r.ID), failed), "void")
	}
	// A session that named too many codes that were not the device's waits,
	// as on enrolment.get and enrolment.list (finding r-31).
	if wait := s.a.Misses.Wait(missKey(c.Actor), c.Now); wait > 0 && !guardApproveCodeMiss.Off() {
		p := problem.RateLimited("Too many user codes or requests that name no request you can approve.", wait)
		p.Fix = "Wait for retry_after_ms, then type the code exactly as the device shows it."
		return s.refuse(c, p)
	}
	if t.facts.agent == nil {
		return s.overLimit(c, &t.make)
	}
	return nil
}

// approveRules is stage 10, in this order: the typed user code; ruling
// R54's new flag against what exists; narrowing; the ticks; references.
// Each group is reported alone, since what follows depends on it.
func (s *svc) approveRules(c *core.Cmd, in *api.EnrolmentApproveIn, t *approveTarget, v *core.Violations) {
	b, rq, g := &in.Body, t.r, &t.grant
	if p := requestShape(b.Workspaces, ""); p != nil {
		v.Add(p)
		return
	}
	typed := normUserCode(b.UserCode)
	if subtle.ConstantTimeCompare([]byte(typed), []byte(rq.UserCode)) != 1 && !guardUserCodeConfirm.Off() {
		detail := "Type the code the device shows: approving without it could approve a request passed off as yours."
		if b.UserCode != "" {
			detail = "The code typed is not this request's: check the device shows this request, and type its code."
			// A wrong code counts against the session, as a miss on
			// enrolment.get does (finding r-31).
			if !guardApproveCodeMiss.Off() {
				s.a.Misses.Fail(missKey(c.Actor), c.Now)
			}
		}
		v.Add(s.refuse(c, problem.ConfirmationRequired(detail, []string{tickUserCode})))
		return
	}
	agent := t.facts.agent
	if !guardRequestNewFlag.Off() {
		switch {
		case rq.Requested.NewAgent && agent != nil:
			p := problem.AgentExists(fmt.Sprintf("The request asks to create the agent %s, but %s already exists; approving would add a connection to it.",
				rq.Requested.Agent, rq.Requested.Agent), rq.Requested.Agent)
			p.Fix = "Deny it and have the device ask again without --new-agent, if this host is for the existing agent."
			v.Add(p)
			return
		case !rq.Requested.NewAgent && agent == nil:
			p := problem.NotFound("Agent " + rq.Requested.Agent)
			p.Fix = "Deny it and have the device ask again with --new-agent, if it is a new agent."
			v.Add(p)
			return
		}
	}
	if agent != nil && (agent.Kind != core.KindAgent || agent.DisabledAt.Valid) {
		v.Add(problem.InvalidReference(rq.Requested.Agent+" is not an agent that can be given a connection.", "Deny the request."))
		return
	}
	if agent == nil && reservedHandles[rq.Requested.Agent] {
		v.Add(problem.InvalidReference(fmt.Sprintf("The handle %q is reserved.", rq.Requested.Agent), "Deny the request."))
		return
	}
	if agent == nil && t.make.admin {
		if p := s.refuseLike(c, &t.make, "agent", rq.Requested.Agent, "Deny it, and have the device ask again with a handle"); p != nil {
			v.Add(p)
			return
		}
	}
	// A live connection of the agent took the install id after the request
	// was made, so the request never proved it holds it (R202): approving
	// would make a second connection its host could never pick up.
	if m := t.facts.unproved; m != nil {
		v.Add(s.refuse(c, unprovedHolder(rq.Requested.Agent, m, "approving a request from it",
			"Deny it, and have the host ask again from the configuration directory enrolled as that connection: baton enroll --request sends its token as proof.")))
		return
	}
	if m := t.facts.extends; m != nil {
		// The approval adds to the connection this install id holds
		// (BAT-25): under the request's label, and leaving its
		// permissions, binding, expiry and responsible human as they are,
		// which change only on Team.
		if rq.HostLabel != m.HostLabel {
			p := problem.Validation("host_label", fmt.Sprintf("The host asking is %s's connection %s, labelled %s; the request says %s.",
				rq.Requested.Agent, clock.ShortID(m.ID), m.HostLabel, rq.HostLabel))
			p.Fix = fmt.Sprintf("Deny it and have the host ask again with --host-label %s.", m.HostLabel)
			v.Add(p)
			return
		}
		n := 0
		for _, f := range []struct {
			field, what string
			set         bool
		}{{"scopes", "permissions", len(b.Scopes) > 0}, {"address_binding", "address binding", b.AddressBinding != ""},
			{"expires_in_days", "expiry", b.ExpiresInDays > 0}, {"responsible", "responsible human", b.Responsible != ""}} {
			if f.set {
				p := problem.Validation(f.field, fmt.Sprintf("Approving adds the workspaces to %s's connection %s on %s, whose %s stays as it is.",
					rq.Requested.Agent, clock.ShortID(m.ID), m.HostLabel, f.what))
				p.Fix = "Leave " + f.field + " out; change the connection on Team (Edit permissions)."
				v.Add(p)
				n++
			}
		}
		if n > 0 {
			return
		}
	}
	if !guardNotNarrowing.Off() {
		asked := map[string]bool{}
		for _, w := range rq.Requested.Workspaces {
			asked[w.Workspace] = true
		}
		var wider []string
		for _, w := range g.Workspaces {
			if !asked[w.Workspace] {
				wider = append(wider, w.Workspace)
			}
		}
		n := 0
		if len(wider) > 0 {
			list, _ := core.KeyList(wider, 200)
			v.Add(s.refuse(c, problem.NotNarrowing("workspaces", "The request did not ask for "+list+".")))
			n++
		}
		var more []string
		for _, sc := range g.Scopes {
			if !contains(rq.Requested.Scopes, sc) && !arcsWithin(sc, rq.Requested.Scopes) {
				more = append(more, sc)
			}
		}
		if len(more) > 0 {
			v.Add(s.refuse(c, problem.NotNarrowing("scopes", "The request did not ask for the scopes "+strings.Join(more, ", ")+".")))
			n++
		}
		if bindingRank[g.AddressBinding] > bindingRank[rq.Requested.AddressBinding] {
			v.Add(s.refuse(c, problem.NotNarrowing("address_binding", fmt.Sprintf("The binding %s is looser than the %s asked for.",
				g.AddressBinding, rq.Requested.AddressBinding))))
			n++
		}
		if n > 0 {
			return
		}
	}
	var needed []string
	need := func(tick string, when bool) {
		if when && !contains(b.Confirm, tick) {
			needed = append(needed, tick)
		}
	}
	need(tickNewAddress, !t.facts.addressSeen)
	need(tickLabelInUse, t.facts.labelInUse)
	need(tickNewAgent, agent == nil)
	need(tickLikeHandle, agent == nil && t.make.like != "")
	need(tickExistingAgent, agent != nil)
	// An approval that extends a connection grants none of the request's
	// scopes or binding: the connection keeps its own, which applies in the
	// workspaces added, so its binding of off asks the tick too (R202 F2).
	m := t.facts.extends
	binding := g.AddressBinding
	if m != nil {
		binding = bindingOr(m.Binding)
	}
	need(tickBindingOff, binding == auth.BindOff)
	// decide, propose, provision and an arcs level each need their own
	// tick (ruling 4; R82e; the arcs plan, section 2): they start unticked
	// on the card, and a grant of one is the approver's choice, not the
	// device's (guard scope_ticks). A connection's permissions apply in
	// every workspace it holds, so an approval extending one asks a tick
	// for each it already holds.
	powers := g.Scopes
	if m != nil {
		powers = m.Scopes
	}
	var held []string
	for _, sc := range []struct{ tick, scope string }{{tickDecide, registry.Decide.String()}, {tickPropose, registry.Propose.String()},
		{tickProvision, registry.Provision.String()}, {tickArcsPropose, registry.ArcsPropose.String()}, {tickArcs, registry.Arcs.String()},
		{tickArcsApprove, registry.ArcsApprove.String()}} {
		on := contains(powers, sc.scope) && !guardScopeTicks.Off()
		if on && m != nil && !contains(b.Confirm, sc.tick) {
			held = append(held, sc.scope)
		}
		need(sc.tick, on)
	}
	if len(needed) > 0 {
		detail := "Tick each warning the request's card shows: " + strings.Join(needed, ", ") + "."
		if len(held) > 0 {
			list, _ := core.KeyList(t.keys, 200)
			detail += fmt.Sprintf(" %s's connection %s on %s already holds %s, which will apply in %s too.",
				rq.Requested.Agent, clock.ShortID(m.ID), m.HostLabel, strings.Join(held, ", "), list)
		}
		v.Add(s.refuse(c, problem.ConfirmationRequired(detail, needed)))
		return
	}
	const rest = "workspace.list (GET /v1/workspaces) lists every workspace you can see, and member.list (GET /v1/workspaces/{ws}/members) each one's members."
	var ownerNot, notAgent, full []string
	if t.owner == nil || t.owner.Kind != core.KindHuman || t.owner.DisabledAt.Valid {
		v.Add(problem.InvalidReference(nonBlank(b.Responsible, c.Actor.Handle)+" is not a human who can be responsible for the connection.",
			"Name a human member as responsible."))
	} else {
		for _, id := range t.ws {
			if accessIn(c, id, t.owner.ID) == "" {
				ownerNot = append(ownerNot, t.all[id].Key)
			}
		}
	}
	// A membership holds at most maxRoleLabels role labels, as
	// member.update's schema allows: an approval adding a role the agent
	// lacks where it already holds that many is refused.
	if agent != nil {
		ms, err := membershipsOf(c.Ctx, c.Q, agent.ID)
		if err != nil {
			v.Add(problem.Internal("enrolment.approve: " + err.Error()))
			return
		}
		roles := map[string]string{}
		for _, w := range g.Workspaces {
			roles[w.Workspace] = w.Role
		}
		for _, id := range t.ws {
			for _, m := range ms {
				switch {
				case m.WS != id:
				case m.Access != "agent":
					notAgent = append(notAgent, t.all[id].Key)
				case len(m.Roles) >= maxRoleLabels && !contains(m.Roles, roles[m.Key]):
					full = append(full, m.Key)
				}
			}
		}
	}
	// The groups share the refusal's envelope.
	n := 0
	for _, l := range [][]string{t.unknown, ownerNot, notAgent, full} {
		if len(l) > 0 {
			n++
		}
	}
	kb := groupKeyBytes(n)
	v.Add(groupedRefusal(problem.CodeInvalidReference, "workspaces", t.unknown, kb, func(list string, count int) string {
		if count == 1 {
			return "Workspace " + list + " does not exist."
		}
		return fmt.Sprintf("%d of the workspaces named do not exist: %s.", count, list)
	}, "Leave them out; "+rest))
	v.Add(groupedRefusal(problem.CodeInvalidReference, "responsible", ownerNot, kb, func(list string, count int) string {
		return fmt.Sprintf("%s is not a member of %s.", t.owner.Handle, list)
	}, "Name a human member of every workspace granted as responsible; "+rest))
	v.Add(groupedRefusal(problem.CodeInvalidReference, "agent", notAgent, kb, func(list string, count int) string {
		return fmt.Sprintf("%s is a member of %s with access other than agent.", rq.Requested.Agent, list)
	}, "Leave those workspaces out; "+rest))
	v.Add(groupedRefusal(problem.CodeInvalidReference, "workspaces", full, kb, func(list string, count int) string {
		return fmt.Sprintf("%s already holds %d role labels in %s.", rq.Requested.Agent, maxRoleLabels, list)
	}, "Give it a role it already holds there, or leave those workspaces out; "+rest))
	v.Rest(rest)
}

// approve is enrolment.approve's Apply, one command in the approver's
// name: agent.create for a new agent, member.add or a role per
// workspace, connection.add with the request's label, the request code
// becoming the connection's code. No token, code or secret is made: the
// client picks the token up through connection.enroll (guard
// token_at_pickup).
func (s *svc) approve(c *core.Cmd, in *api.EnrolmentApproveIn, t *approveTarget) (*api.EnrolmentApproveOut, error) {
	rq, g := t.r, t.grant
	out := &api.EnrolmentApproveOut{}
	agent := t.facts.agent
	if agent == nil {
		p, _, err := s.makeAgent(c, rq.Requested.Agent, "", &t.make, map[string]any{"request": rq.ID})
		if err != nil {
			return nil, err
		}
		agent, out.AgentCreated = p, true
	}
	roles := map[string]string{}
	for _, w := range g.Workspaces {
		roles[w.Workspace] = w.Role
	}
	for _, id := range t.ws {
		added, updated, _, err := s.grantMembership(c, id, agent, []string{roles[t.all[id].Key]}, "", rq.ID)
		if err != nil {
			return nil, err
		}
		if added {
			out.MembersAdded++
		}
		if updated {
			out.MembersUpdated++
		}
	}
	m := t.facts.extends
	if m != nil {
		if err := s.extendConnection(c, m, t); err != nil {
			return nil, err
		}
		g.Scopes, g.AddressBinding, g.ExpiresAt, g.Responsible, g.Extended = nonNilList(m.Scopes), m.Binding, m.ExpiresAt.Int64, m.Responsible, true
		out.Extended = true
	} else {
		m = &connection{ID: newID(clock.ConnectionPrefix), AgentID: agent.ID, HostLabel: rq.HostLabel, Binding: g.AddressBinding,
			Workspaces: t.ws, Scopes: g.Scopes, Responsible: t.owner.ID, Version: 1}
		if b := in.Body.ExpiresInDays; b > 0 {
			m.ExpiresAt = sql.NullInt64{Int64: c.Now + int64(b)*24*3600*1000, Valid: true}
			g.ExpiresAt = m.ExpiresAt.Int64
		}
		g.Responsible = t.owner.ID
		if err := s.insertConnection(c, m, "", rq.ID); err != nil {
			return nil, err
		}
		payload := map[string]any{"connection": m.ID, "agent": agent.ID, "host_label": m.HostLabel, "workspaces": keysOf(t.all, m.Workspaces),
			"scopes": m.Scopes, "address_binding": m.Binding, "responsible": t.owner.ID, "request": rq.ID}
		if _, err := c.Emit(core.EventIn{Stream: core.Instance, Type: "connection.added", ObjectType: "connection", ObjectID: m.ID, VersionAfter: 1,
			Payload: payload}); err != nil {
			return nil, err
		}
	}
	// The request code becomes the connection's code: it names the connection
	// and its agent from now on, until the pickup's deadline.
	rq.DecidedAt = c.Now
	if _, err := c.Tx.ExecContext(c.Ctx, `UPDATE credential SET actor_id = ?, connection_id = ?, expires_at = ?, version = version + 1,
		updated_at = ?, updated_by = ? WHERE id = ?`, agent.ID, m.ID, rq.pickupBy(), c.Now, by(c), rq.CredentialID); err != nil {
		return nil, err
	}
	if guardTokenAtPickup.Off() && !g.Extended {
		if _, _, _, err := s.issueCode(c, m); err != nil {
			return nil, err
		}
	}
	cond := " AND state = '" + reqPending + "'"
	if guardApproveOnce.Off() {
		cond = ""
	}
	res, err := c.Tx.ExecContext(c.Ctx, `UPDATE enrolment_request SET state = ?, granted = ?, connection_id = ?, decided_by = ?, decided_at = ?,
		version = version + 1, updated_at = ?, updated_by = ? WHERE id = ?`+cond,
		reqApproved, jsonText(g), m.ID, by(c), c.Now, c.Now, by(c), rq.ID)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return nil, problem.RequestClosed("Enrolment request "+rq.ID+" is no longer pending.", rq.State)
	}
	rq.Version++
	approved := map[string]any{"request": rq.ID, "connection": m.ID, "agent": agent.ID,
		"agent_created": out.AgentCreated, "workspaces": g.Workspaces, "scopes": g.Scopes, "address_binding": g.AddressBinding,
		"expires_at": g.ExpiresAt, "responsible": g.Responsible, "confirmed": nonNilList(in.Body.Confirm), "pickup_by": rq.pickupBy()}
	if g.Extended {
		approved["extended"] = true
	}
	out.EventSeq, err = c.Emit(core.EventIn{Stream: core.Instance, Type: "enrolment.approved", ObjectType: "enrolment_request", ObjectID: rq.ID,
		VersionAfter: rq.Version, Payload: approved})
	if err != nil {
		return nil, err
	}
	out.Request, out.Connection = rq.ref(), m.ref()
	return out, nil
}

// extendsAsShown refuses an approval whose card showed another connection
// extended than the one the request's install id holds now (BAT-25): shown
// is the body's extends, empty when the card showed none. A revoke leaves
// the request's version as it was, so expected_version cannot tell.
func extendsAsShown(c *core.Cmd, shown string, t *approveTarget) error {
	now, agent := "", t.r.Requested.Agent
	if m := t.facts.extends; m != nil {
		now = m.ID
	}
	// A connection the request never proved it holds is the rules' to
	// refuse, as install_id_in_use, whatever the card showed (R202).
	if shown == now || t.facts.unproved != nil {
		return nil
	}
	var detail string
	switch {
	case shown == "":
		m := t.facts.extends
		detail = fmt.Sprintf("The card showed a new connection, but %s's connection %s on %s now holds this host's install id: approving adds to it instead.",
			agent, clock.ShortID(m.ID), m.HostLabel)
	case now != "":
		detail = fmt.Sprintf("The card showed %s's connection %s extended, but connection %s now holds this host's install id: approving adds to it instead.",
			agent, clock.ShortID(shown), clock.ShortID(now))
	default:
		var owner string
		var revoked sql.NullInt64
		err := c.Q.QueryRowContext(c.Ctx, "SELECT agent_id, revoked_at FROM connection WHERE id = ?", shown).Scan(&owner, &revoked)
		switch {
		case err == nil && revoked.Valid && t.facts.agent != nil && owner == t.facts.agent.ID:
			detail = fmt.Sprintf("%s's connection %s, which the card showed this approval extending, was revoked: approving now makes a new connection.",
				agent, clock.ShortID(shown))
		case err == nil || store.IsNoRows(err):
			detail = fmt.Sprintf("Connection %s, which the approval names, is not one %s holds from this host: approving now makes a new connection.",
				clock.ShortID(shown), agent)
		default:
			return err
		}
	}
	current := map[string]any{"extends": nil}
	if now != "" {
		current["extends"] = now
	}
	return problem.VersionConflict(detail, current, nil, "Read the request again: its card shows what approving does now.")
}

// beforeExtend, set only by tests (SetBeforeExtend), runs in an approval's
// transaction just before it extends the connection, so a test can change
// the connection between the approval's read of it and its update.
var beforeExtend atomic.Pointer[func(*core.Cmd)]

// extendConnection adds an approval's workspaces to the connection the
// request's install id already holds (BAT-25), and to its live token, so
// that the token the host keeps starts sessions in them; connection.updated
// records it. The connection's scopes, binding, expiry and responsible
// human stay as they are: an approval never changes them.
func (s *svc) extendConnection(c *core.Cmd, m *connection, t *approveTarget) error {
	if f := beforeExtend.Load(); f != nil {
		(*f)(c)
	}
	_, err := holdWorkspaces(c, m, t.all, t.ws, map[string]any{"request": t.r.ID}, func() *problem.Problem {
		return problem.VersionConflict(fmt.Sprintf("%s's connection %s on %s, which this request extends, was revoked or changed while the approval ran.",
			t.r.Requested.Agent, clock.ShortID(m.ID), m.HostLabel), map[string]any{"connection": m.ID, "read_version": m.Version}, nil,
			"Read the request again: its card shows what approving does now.")
	})
	return err
}

// holdWorkspaces adds the workspaces ws to connection m and to its live
// token, so that the token the host keeps starts sessions in them, and
// records connection.updated with the workspaces it held before and extra.
// It changes the connection only while it is live at the version read, and
// otherwise answers conflict's refusal. It returns the event's sequence.
func holdWorkspaces(c *core.Cmd, m *connection, all map[int64]workspace, ws []int64, extra map[string]any, conflict func() *problem.Problem) (int64, error) {
	was := m.Workspaces
	set := map[int64]bool{}
	for _, id := range append(append([]int64(nil), was...), ws...) {
		set[id] = true
	}
	m.Workspaces = make([]int64, 0, len(set))
	for id := range set {
		m.Workspaces = append(m.Workspaces, id)
	}
	sortIDs(m.Workspaces)
	res, err := c.Tx.ExecContext(c.Ctx, `UPDATE connection SET workspaces = ?, version = version + 1, updated_at = ?, updated_by = ?
		WHERE id = ? AND version = ? AND revoked_at IS NULL`, jsonText(m.Workspaces), c.Now, by(c), m.ID, m.Version)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return 0, conflict()
	}
	if _, err := c.Tx.ExecContext(c.Ctx, `UPDATE credential SET workspaces = ?, version = version + 1, updated_at = ?, updated_by = ?
		WHERE connection_id = ? AND kind = 'connection_token' AND revoked_at IS NULL`, jsonText(m.Workspaces), c.Now, by(c), m.ID); err != nil {
		return 0, err
	}
	m.Version++
	payload := map[string]any{"connection": m.ID, "workspaces": keysOf(all, m.Workspaces), "was": map[string]any{"workspaces": keysOf(all, was)}}
	for k, v := range extra {
		payload[k] = v
	}
	return c.Emit(core.EventIn{Stream: core.Instance, Type: "connection.updated", ObjectType: "connection", ObjectID: m.ID, VersionAfter: m.Version,
		Payload: payload})
}

// insertConnection inserts a connection row at version 1, made by the command's
// actor, under a grant or for a request when either is given.
func (s *svc) insertConnection(c *core.Cmd, m *connection, grantID, requestID string) error {
	var expires any
	if m.ExpiresAt.Valid {
		expires = m.ExpiresAt.Int64
	}
	_, err := c.Tx.ExecContext(c.Ctx, `INSERT INTO connection (id, agent_id, host_label, address_binding, workspaces, scopes,
		expires_at, responsible_human, grant_id, request_id, created_at, created_by, updated_at, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, m.AgentID, m.HostLabel, m.Binding, jsonText(m.Workspaces), jsonText(nonNilList(m.Scopes)), expires, m.Responsible,
		nullable(grantID), nullable(requestID), c.Now, by(c), c.Now, by(c))
	return err
}

// grantMembership makes an agent a member of workspace ws with roles, or
// adds the roles it lacks to its agent membership, recording member.added
// or member.updated on the workspace's stream in the shape the workspace
// package records and replays (workspace.MemberAdded, MemberUpdated). The
// command must hold ws's lock. grantID marks a membership a provisioning
// grant made; request names the enrolment request whose approval made it.
// It returns whether it made the membership or updated it, and the roles
// it added to one that existed.
func (s *svc) grantMembership(c *core.Cmd, ws int64, p *actorRow, roles []string, grantID, request string) (added, updated bool, rolesAdded []string, err error) {
	var access, labels string
	var version int64
	err = c.Q.QueryRowContext(c.Ctx, "SELECT access, role_labels, version FROM membership WHERE workspace_id = ? AND actor_id = ?",
		ws, p.ID).Scan(&access, &labels, &version)
	switch {
	case store.IsNoRows(err):
		var last int64
		if err := c.Q.QueryRowContext(c.Ctx, `SELECT COALESCE(MAX(version_after), 0) FROM event WHERE workspace_id = ? AND object_type = 'member'
			AND object_id = ?`, ws, p.ID).Scan(&last); err != nil {
			return false, false, nil, err
		}
		version = last + 1
		payload := map[string]any{"member": p.ID, "handle": p.Handle, "kind": p.Kind, "access": "agent", "roles": roles}
		if grantID != "" {
			payload["grant"] = grantID
		}
		if request != "" {
			payload["request"] = request
		}
		if _, err := c.Emit(core.EventIn{Stream: ws, Type: "member.added", ObjectType: "member", ObjectID: p.ID, VersionAfter: version,
			Payload: payload}); err != nil {
			return false, false, nil, err
		}
		_, err = c.Tx.ExecContext(c.Ctx, `INSERT INTO membership (workspace_id, actor_id, access, role_labels, version, grant_id,
			created_at, created_by, updated_at, updated_by) VALUES (?, ?, 'agent', ?, ?, ?, ?, ?, ?, ?)`,
			ws, p.ID, jsonText(roles), version, nullable(grantID), c.Now, by(c), c.Now, by(c))
		return err == nil, false, nil, err
	case err != nil:
		return false, false, nil, err
	}
	var have []string
	if err := unmarshal(labels, &have); err != nil {
		return false, false, nil, err
	}
	if have == nil {
		have = []string{}
	}
	next := append([]string(nil), have...)
	for _, r := range roles {
		if !contains(next, r) {
			next = append(next, r)
			rolesAdded = append(rolesAdded, r)
		}
	}
	if len(next) == len(have) {
		return false, false, nil, nil
	}
	payload := map[string]any{"member": p.ID, "handle": p.Handle, "access": access, "roles": next,
		"was": map[string]any{"access": access, "roles": have}}
	if grantID != "" {
		payload["grant"] = grantID
	}
	if request != "" {
		payload["request"] = request
	}
	if _, err := c.Emit(core.EventIn{Stream: ws, Type: "member.updated", ObjectType: "member", ObjectID: p.ID, VersionAfter: version + 1,
		Payload: payload}); err != nil {
		return false, false, nil, err
	}
	_, err = c.Tx.ExecContext(c.Ctx, `UPDATE membership SET role_labels = ?, version = version + 1, updated_at = ?, updated_by = ?
		WHERE workspace_id = ? AND actor_id = ?`, jsonText(next), c.Now, by(c), ws, p.ID)
	return false, err == nil, rolesAdded, err
}
