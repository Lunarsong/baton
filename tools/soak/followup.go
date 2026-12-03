package main

// The slice 2b follow-up's part of the soak (follow-up plan, section 7):
// proposals of admin operations, enrolment requests and their pickups,
// and provisioning grants, raced by every worker.
//
// Agents propose connection.update of a connection no slot uses (box-p, its
// scopes toggled) and agent.create of new agents, and withdraw their own;
// humans approve each by sending the operation itself with the proposal's
// key and body, or deny it, several at once on the same proposal (lead may;
// dev-1, a member, is refused). Agents' devices ask to enrol new
// connections for them, from address prefixes no slot's host uses
// (enrolment.request, throttled per prefix); humans approve or deny each,
// racing, with the code the device shows and the ticks its card calls for;
// agents poll and pick the connection token up, several at once on the same
// request, as the fake clock runs requests out. After every round: one
// approval, denial or withdrawal per proposal, and an approved one has
// exactly one proposal.approved; one decision per enrolment request, an
// approved one has exactly one connection, and no connection an approval
// added holds a token unless its request was picked up, once. lead grants
// an agent a few uses at a time in PA, whose switch the build turns on; the
// agent's sessions on every connection race to add new agents under it
// until it is used up; lead revokes some, with what they made or without,
// and dev-1, a member, is refused. After every round, no grant's uses pass
// its max_count, and each use is one grant.used.

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"

	"baton/internal/api"
	"baton/internal/client"
)

// followup is what the follow-up's operations share.
type followup struct {
	mu       sync.Mutex
	boxP     string // the connection proposals change
	requests []*enrolRequest
	next     int
}

// enrolRequest is one request a worker asked, as its device keeps it: the
// request's code stays in the device's memory only.
type enrolRequest struct {
	id, userCode, code string
	install, host      string
	agent              string
	c                  *client.Client // the device: its address, and the server's origin
	picked             bool
}

// followupBuild adds box-p, the connection the proposals change: impl-1's,
// in every workspace, with read only, never enrolled; and turns PA's
// provisioning grants on.
func (s *soak) followupBuild() {
	res := s.call(s.lead.c, "connection.add", map[string]string{"handle": agents[0].handle}, map[string]any{"idempotency_key": "followup:box-p",
		"host_label": "box-p", "workspaces": s.wsKeys, "scopes": []string{"read"}, "responsible": leadHandle}, http.StatusCreated)
	s.fu.boxP = decode[api.ConnectionAddOut](res).Connection.ID
	got := decode[struct {
		ConfigVersion int64          `json:"config_version"`
		Config        map[string]any `json:"config"`
	}](s.call(s.lead.c, "config.get", map[string]string{"ws": s.wsKeys[0]}, nil, http.StatusOK))
	got.Config["provisioning_grants"] = true
	s.call(s.lead.c, "config.change", map[string]string{"ws": s.wsKeys[0]}, map[string]any{"expected_version": got.ConfigVersion, "config": got.Config},
		http.StatusOK)
}

// liveGrant reads a live grant of the grantee's (an actor id) with uses
// left, or any live grant when grantee is ""; id is "" when there is none.
func (s *soak) liveGrant(w *worker, grantee string, usesLeft bool) (id string, version int64) {
	q := "SELECT id, version FROM provisioning_grant WHERE revoked_at IS NULL AND expires_at > ?"
	args := []any{s.clock.NowMs()}
	if grantee != "" {
		q += " AND grantee = ?"
		args = append(args, grantee)
	}
	if usesLeft {
		q += " AND used_count < max_count"
	}
	rows, err := s.app.Deps.Store.R.QueryContext(context.Background(), q+" ORDER BY created_at DESC LIMIT 3", args...)
	if err != nil {
		s.bad("reading live grants: %v", err)
		return "", 0
	}
	defer rows.Close()
	type g struct {
		id string
		v  int64
	}
	var all []g
	for rows.Next() {
		var x g
		if err := rows.Scan(&x.id, &x.v); err != nil {
			s.bad("reading live grants: %v", err)
			return "", 0
		}
		all = append(all, x)
	}
	if len(all) == 0 {
		return "", 0
	}
	x := all[w.rng.IntN(len(all))]
	return x.id, x.v
}

// grantCreate is a human granting an agent 1 to 3 uses in PA, new agents
// as implementers, when it holds none with uses left; dev-1, a member, is
// refused.
func (s *soak) grantCreate(ctx context.Context, w *worker, ses session) string {
	sl := w.slot
	grantee := agents[w.rng.IntN(len(agents))].handle
	if id, _ := s.liveGrant(w, s.actorID(grantee), true); id != "" && sl.handle == leadHandle {
		return ""
	}
	w.next++
	res, code := s.answerKeyed(ctx, ses.c, "grant.create", nil, map[string]any{"idempotency_key": fmt.Sprintf("w%d:grant:%d", w.id, w.next),
		"grantee": grantee, "workspaces": []string{s.wsKeys[0]}, "scopes": []string{"read"}, "roles": []string{agentRoles[0]},
		"new_agents": true, "max_count": 1 + w.rng.IntN(3), "expires_in_days": 1})
	switch {
	case code == "" && sl.handle == leadHandle:
		s.checked("grant.create")
	case sl.handle == leadHandle:
		s.want("grant.create", sl, code, res)
	default:
		s.want("grant.create", sl, code, res, "access_required")
	}
	return code
}

// grantRevoke is lead revoking a live grant, with what it made or without;
// another revocation may come first. dev-1 is refused.
func (s *soak) grantRevoke(ctx context.Context, w *worker, ses session) string {
	sl := w.slot
	id, _ := s.liveGrant(w, "", false)
	if id == "" {
		return ""
	}
	res, code := s.answerKeyed(ctx, ses.c, "grant.revoke", map[string]string{"id": id},
		map[string]any{"idempotency_key": fmt.Sprintf("w%d:revoke:%s:%d", w.id, id, w.rng.IntN(1<<30)), "reason": "The soak revokes it.",
			"cascade": w.rng.IntN(2) == 0})
	switch {
	case code == "" && sl.handle == leadHandle:
		s.checked("grant.revoke")
	case sl.handle == leadHandle:
		s.want("grant.revoke", sl, code, res, "request_closed")
	default:
		s.want("grant.revoke", sl, code, res, "access_required", "not_found")
	}
	return code
}

// provisionMember is an agent adding a new agent as an implementer in PA
// under its own newest grant; its other sessions race for the same uses,
// so the last are grant_exceeded, as is a use after a revocation or the
// expiry.
func (s *soak) provisionMember(ctx context.Context, w *worker, ses session) string {
	sl := w.slot
	id, _ := s.liveGrant(w, s.actorID(sl.handle), false)
	if id == "" {
		return ""
	}
	w.next++
	res, code := s.answerKeyed(ctx, ses.c, "provision.member_add", nil, map[string]any{"idempotency_key": fmt.Sprintf("w%d:provision:%d", w.id, w.next),
		"grant": id, "agent": fmt.Sprintf("g%d-%d", w.id, w.next), "new_agent": true, "workspace": s.wsKeys[0], "roles": []string{agentRoles[0]}})
	switch code {
	case "":
		out := decode[api.ProvisionMemberAddOut](res)
		if out.Grant.UsedCount > out.Grant.MaxCount || !out.AgentCreated {
			s.bad("provision.member_add under %s: %.300s", id, res.Body)
		}
		s.checked("provision.member_add")
	default:
		s.want("provision.member_add", sl, code, res, "grant_exceeded")
	}
	return code
}

// pendingProposal is a proposal as the database holds it.
type pendingProposal struct {
	key, operation string
	params         map[string]string
	body           map[string]any
	version        int64
	proposedBy     string
	open           bool // pending and unexpired when read
}

// pickProposal reads a pending, unexpired proposal, or with decided one
// decided already (or expired): one of the actor's own when actor is set.
func (s *soak) pickProposal(w *worker, actor string, decided ...bool) (pendingProposal, bool) {
	q := `SELECT w.key, p.number, p.operation, p.params, p.body, p.version, p.proposed_by, p.state = 'pending' AND p.expires_at > ?
		FROM proposal p JOIN workspace w ON w.id = p.workspace_id WHERE (p.state = 'pending' AND p.expires_at > ?)`
	// A document's proposed edits are docs.go's: any person who may write
	// approves one, through doc.save with what the side by side shows.
	q += " AND p.operation <> 'doc.save'"
	if len(decided) > 0 && decided[0] {
		q = strings.Replace(q, "WHERE (", "WHERE NOT (", 1)
	}
	args := []any{s.clock.NowMs(), s.clock.NowMs()}
	if actor != "" {
		q += " AND p.proposed_by = ?"
		args = append(args, actor)
	}
	// The newest few, so that workers often race for the same proposal.
	rows, err := s.app.Deps.Store.R.QueryContext(context.Background(), q+" ORDER BY p.created_at DESC LIMIT 4", args...)
	if err != nil {
		s.bad("reading pending proposals: %v", err)
		return pendingProposal{}, false
	}
	defer rows.Close()
	var all []pendingProposal
	for rows.Next() {
		var p pendingProposal
		var ws, params, body string
		var n int64
		if err := rows.Scan(&ws, &n, &p.operation, &params, &body, &p.version, &p.proposedBy, &p.open); err != nil {
			s.bad("reading pending proposals: %v", err)
			return pendingProposal{}, false
		}
		p.key = fmt.Sprintf("%s-P%d", ws, n)
		if json.Unmarshal([]byte(params), &p.params) != nil || json.Unmarshal([]byte(body), &p.body) != nil {
			s.bad("proposal %s: its params or body is not JSON", p.key)
			return pendingProposal{}, false
		}
		all = append(all, p)
	}
	if len(all) == 0 {
		return pendingProposal{}, false
	}
	return all[w.rng.IntN(len(all))], true
}

// actorID reads a handle's actor id.
func (s *soak) actorID(handle string) string {
	var id string
	if err := s.app.Deps.Store.R.QueryRowContext(context.Background(), "SELECT id FROM actor WHERE handle = ?", handle).Scan(&id); err != nil {
		s.bad("actor %s: %v", handle, err)
	}
	return id
}

// proposalCreate is an agent's proposal: box-p's scopes at the version it
// reads (three in four), or a new agent.
func (s *soak) proposalCreate(ctx context.Context, w *worker, ses session) string {
	sl := w.slot
	w.next++
	ws := s.wsKeys[w.rng.IntN(len(s.wsKeys))]
	req := map[string]any{"idempotency_key": fmt.Sprintf("w%d:propose:%d", w.id, w.next), "reason": "The soak's proposal."}
	if w.rng.IntN(4) > 0 {
		var v int64
		if err := s.app.Deps.Store.R.QueryRowContext(context.Background(), "SELECT version FROM connection WHERE id = ?", s.fu.boxP).Scan(&v); err != nil {
			s.bad("box-p's version: %v", err)
			return "?"
		}
		scopes := []string{"read"}
		if w.rng.IntN(2) == 0 {
			scopes = []string{"read", "write"}
		}
		req["operation"], req["params"] = "connection.update", map[string]string{"handle": agents[0].handle, "id": s.fu.boxP}
		req["body"] = map[string]any{"expected_version": v, "scopes": scopes}
	} else {
		req["operation"] = "agent.create"
		req["body"] = map[string]any{"handle": fmt.Sprintf("p%d-%d", w.id, w.next)}
	}
	res, code := s.answerKeyed(ctx, ses.c, "proposal.create", map[string]string{"ws": ws}, req)
	switch code {
	case "":
		s.checked("proposal.create")
	default:
		s.want("proposal.create", sl, code, res)
	}
	return code
}

// proposalWithdraw is an agent withdrawing one of its own pending
// proposals; another of its sessions, or a human, may decide it first.
func (s *soak) proposalWithdraw(ctx context.Context, w *worker, ses session) string {
	sl := w.slot
	p, ok := s.pickProposal(w, s.actorID(sl.handle))
	if !ok {
		return ""
	}
	res, code := s.answerKeyed(ctx, ses.c, "proposal.withdraw", map[string]string{"key": p.key},
		map[string]any{"idempotency_key": fmt.Sprintf("w%d:withdraw:%s:%d", w.id, p.key, w.rng.IntN(1<<30)), "expected_version": p.version})
	switch code {
	case "":
		s.checked("proposal.withdraw")
	default:
		s.want("proposal.withdraw", sl, code, res, "request_closed", "version_conflict")
	}
	return code
}

// proposalDecide is a human approving a pending proposal, by sending its
// operation with the proposal's key and its body as stored, or denying it.
// lead may do either; dev-1, a member, neither.
//
// One time in four it picks a proposal decided already (or expired):
// approving or denying it must be 409 request_closed, whatever has moved
// since.
func (s *soak) proposalDecide(ctx context.Context, w *worker, ses session) string {
	sl := w.slot
	p, ok := s.pickProposal(w, "", w.rng.IntN(4) == 0)
	if !ok {
		return ""
	}
	lead := sl.handle == leadHandle
	if w.rng.IntN(5) < 3 {
		body := map[string]any{}
		for k, v := range p.body {
			body[k] = v
		}
		body["proposal"] = p.key
		body["idempotency_key"] = fmt.Sprintf("w%d:approve:%s:%d", w.id, p.key, w.rng.IntN(1<<30))
		res, code := s.answerKeyed(ctx, ses.c, p.operation, p.params, body)
		switch {
		case code == "" && lead && !p.open:
			s.bad("%s approving %s, decided already when read: applied: %.300s", p.operation, p.key, res.Body)
		case code == "" && lead:
			s.checked("proposal approved")
		case lead && p.operation == "agent.create":
			// The operation's own checks come before the proposal's: once
			// another approval, decided already or racing this one, has
			// created the agent, its handle is taken (400) before the
			// proposal is found closed (409).
			s.want(p.operation+" approving "+p.key, sl, code, res, "request_closed", "validation_failed")
		case lead && !p.open:
			s.want(p.operation+" approving "+p.key+", decided already", sl, code, res, "request_closed")
		case lead:
			// Another human decided it first, the proposer withdrew it, or
			// box-p moved since it was proposed.
			s.want(p.operation+" approving "+p.key, sl, code, res, "request_closed", "version_conflict")
		default:
			s.want(p.operation+" approving "+p.key, sl, code, res, "access_required")
		}
		return code
	}
	res, code := s.answerKeyed(ctx, ses.c, "proposal.deny", map[string]string{"key": p.key},
		map[string]any{"idempotency_key": fmt.Sprintf("w%d:deny:%s:%d", w.id, p.key, w.rng.IntN(1<<30)), "reason": "The soak denies it."})
	switch {
	case code == "" && lead && !p.open:
		s.bad("proposal.deny of %s, decided already when read: applied: %.300s", p.key, res.Body)
	case code == "" && lead:
		s.checked("proposal.deny")
	case lead:
		s.want("proposal.deny", sl, code, res, "request_closed")
	default:
		// Whoever may not read a proposal is denied it as an unknown key,
		// not_found; access_required is for one who may read it but not
		// deny it (R251). dev-1, a member and no operator, may read neither
		// kind the soak proposes: connection.update is an operator's or an
		// admin's of every workspace the connection lists, agent.create an
		// operator's. So the exact answer is not_found, decided already or
		// not, since who may deny is judged before the proposal's state.
		s.want("proposal.deny", sl, code, res, "not_found")
	}
	return code
}

// enrolmentAsk is an agent's device asking to enrol a new connection for
// its agent. The devices share four address prefixes of their own,
// 10.100.0.0/24 to 10.100.3.0/24, each device an address in one: the
// throttle refuses a sixth request in ten minutes, or a fourth pending,
// from a prefix, and a device's failed pickups (a spent code) count
// against its own address only, never against the slots' hosts', which
// re-enrol after a revocation.
func (s *soak) enrolmentAsk(ctx context.Context, w *worker) string {
	sl := w.slot
	w.next++
	h := http.Header{}
	h.Set("X-Forwarded-For", fmt.Sprintf("10.100.%d.%d", w.id%4, 1+(w.id*31+w.next)%250))
	h.Set("Origin", s.url)
	dev := &enrolRequest{install: secret(26), host: fmt.Sprintf("rq%d-%d", w.id, w.next), agent: sl.handle, c: s.newClient("cli/soak", h)}
	a := s.send(ctx, dev.c, "enrolment.request", nil, map[string]any{"install_id": dev.install, "host_label": dev.host, "client_version": "1.0.0",
		"agent": sl.handle, "workspaces": []map[string]string{{"workspace": s.wsKeys[0], "role": agentRoles[0]}}, "scopes": []string{"read"}})
	code := s.record("enrolment.request", "first", nil, &a)
	switch code {
	case "":
		out := decode[api.EnrolmentRequestOut](a.res)
		dev.id, dev.userCode, dev.code = out.Request.ID, out.UserCode, out.RequestCode
		s.fu.mu.Lock()
		s.fu.requests = append(s.fu.requests, dev)
		s.fu.mu.Unlock()
		s.checked("enrolment.request")
	case "cancelled", "transport":
	default:
		s.want("enrolment.request", sl, code, a.res, "rate_limited")
	}
	return code
}

// pickRequest returns one of the soak's requests in state, as the
// database holds it, with its version: with state "", one a human approved
// or denied already; with again, also one picked up already.
func (s *soak) pickRequest(w *worker, state string, again bool) (*enrolRequest, int64, bool) {
	// The newest few, so that workers often race for the same request.
	s.fu.mu.Lock()
	var all []*enrolRequest
	for i := len(s.fu.requests) - 1; i >= 0 && len(all) < 6; i-- {
		if r := s.fu.requests[i]; again || !r.picked {
			all = append(all, r)
		}
	}
	s.fu.mu.Unlock()
	for range 4 {
		if len(all) == 0 {
			return nil, 0, false
		}
		r := all[w.rng.IntN(len(all))]
		var st string
		var v, expires int64
		var conn sql.NullString
		err := s.app.Deps.Store.R.QueryRowContext(context.Background(), "SELECT state, version, expires_at, connection_id FROM enrolment_request WHERE id = ?",
			r.id).Scan(&st, &v, &expires, &conn)
		if err != nil {
			s.bad("enrolment request %s: %v", r.id, err)
			return nil, 0, false
		}
		open := st == "pending" && expires > s.clock.NowMs()
		if state == "" && (st == "approved" || st == "denied") || st == state && (state != "pending" || open) {
			return r, v, true
		}
	}
	return nil, 0, false
}

// enrolmentDecide is a human approving a pending request with the code
// its device shows and the ticks its card calls for, or denying it. lead
// may do either; dev-1, a member, neither.
//
// One time in four it picks a request a human approved or denied already;
// its card then says so, and approving it must be 409 request_closed.
func (s *soak) enrolmentDecide(ctx context.Context, w *worker, ses session) string {
	sl := w.slot
	state := "pending"
	if w.rng.IntN(4) == 0 {
		state = ""
	}
	r, v, ok := s.pickRequest(w, state, state == "")
	if !ok {
		return ""
	}
	lead := sl.handle == leadHandle
	if w.rng.IntN(4) == 0 {
		res, code := s.answerKeyed(ctx, ses.c, "enrolment.deny", map[string]string{"id": r.id},
			map[string]any{"idempotency_key": fmt.Sprintf("w%d:deny:%s:%d", w.id, r.id, w.rng.IntN(1<<30)), "reason": "Not now"})
		switch {
		case code == "" && lead:
			s.checked("enrolment.deny")
		case lead:
			s.want("enrolment.deny", sl, code, res, "request_closed")
		default:
			// A member sees no request, and a web session that keeps naming
			// requests it cannot see is backed off.
			s.want("enrolment.deny", sl, code, res, "access_required", "not_found", "rate_limited")
		}
		return code
	}
	// The card says which ticks it calls for.
	a := s.send(context.Background(), ses.c, "enrolment.get", map[string]string{"id": r.id}, nil)
	switch code := s.record("enrolment.get", "first", nil, &a); {
	case code == "" && lead:
	case code == "cancelled" || code == "transport":
		return code
	case lead:
		s.want("enrolment.get", sl, code, a.res)
		return code
	default:
		// A member sees no request, and a web session that keeps naming
		// requests it cannot see is backed off after 10 misses.
		s.want("enrolment.get", sl, code, a.res, "not_found", "access_required", "rate_limited")
		return code
	}
	card := decode[api.EnrolmentGetOut](a.res).Request
	open := card.State == "pending"
	ticks := []string{"existing_agent"}
	if !card.AddressSeen {
		ticks = append(ticks, "new_address")
	}
	if card.LabelInUse {
		ticks = append(ticks, "label_in_use")
	}
	res, code := s.answerKeyed(ctx, ses.c, "enrolment.approve", map[string]string{"id": r.id},
		map[string]any{"idempotency_key": fmt.Sprintf("w%d:approve:%s:%d", w.id, r.id, w.rng.IntN(1<<30)), "expected_version": card.Version,
			"user_code": strings.ToLower(r.userCode), "confirm": ticks})
	switch {
	case code == "" && !open:
		s.bad("enrolment.approve of %s, %s already on its card: applied: %.300s", r.id, card.State, res.Body)
	case code == "":
		if strings.Contains(string(res.Body), "bt_") {
			s.bad("enrolment.approve of %s answered a secret: %.300s", r.id, res.Body)
		}
		s.checked("enrolment.approve")
	case !open:
		s.want("enrolment.approve", sl, code, res, "request_closed")
	default:
		// Another human decided it first, it expired, or a fact on its
		// card changed since it was read.
		s.want("enrolment.approve", sl, code, res, "request_closed", "version_conflict", "confirmation_required")
	}
	_ = v
	return code
}

// enrolmentPickup is a device polling its approved request and picking
// the connection token up with the request's code, from its own address and
// install id; two workers may race for one request, and the fake clock may
// run its pickup out first.
//
// One time in four it picks among requests picked up already too: their
// code is spent, so the pickup must be refused.
func (s *soak) enrolmentPickup(ctx context.Context, w *worker) string {
	sl := w.slot
	r, _, ok := s.pickRequest(w, "approved", w.rng.IntN(4) == 0)
	if !ok {
		return ""
	}
	a := s.send(ctx, r.c.WithToken(r.code), "enrolment.status", nil, nil)
	code := s.record("enrolment.status", "first", nil, &a)
	switch code {
	case "":
	case "cancelled", "transport":
		return code
	default:
		// Polled before its interval, picked up already (the code is
		// spent), or its pickup ran out.
		s.want("enrolment.status", sl, code, a.res, "rate_limited", "unauthenticated", "request_closed")
		return code
	}
	a = s.send(ctx, r.c.WithToken(r.code), "connection.enroll", nil, map[string]any{"install_id": r.install, "host_label": r.host, "client_version": "1.0.0"})
	code = s.record("connection.enroll", "first", nil, &a)
	switch code {
	case "":
		s.fu.mu.Lock()
		if r.picked {
			s.bad("enrolment request %s was picked up twice", r.id)
		}
		r.picked = true
		s.fu.mu.Unlock()
		out := decode[api.ConnectionEnrollOut](a.res)
		if out.ConnectionToken == "" || out.Connection.HostLabel != r.host || out.Connection.Agent != r.agent {
			s.bad("the pickup of %s: %.300s", r.id, a.res.Body)
		}
		s.checked("enrolment pickup")
	case "cancelled", "transport":
	default:
		s.want("connection.enroll", sl, code, a.res, "unauthenticated", "request_closed")
	}
	return code
}

// checkFollowup holds the follow-up's invariants after a round.
func (s *soak) checkFollowup(ctx context.Context, db queryer) []error {
	var errs []error
	count := func(what, q string, args ...any) {
		var n int64
		if err := db.QueryRowContext(ctx, q, args...).Scan(&n); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", what, err))
			return
		}
		if n != 0 {
			errs = append(errs, fmt.Errorf("%s: %d", what, n))
		}
	}
	count("proposals approved, denied or withdrawn more than once", `SELECT COUNT(*) FROM (SELECT e.object_id FROM event e
		WHERE e.object_type = 'proposal' AND e.type IN ('proposal.approved', 'proposal.denied', 'proposal.withdrawn')
		GROUP BY e.workspace_id, e.object_id HAVING COUNT(*) > 1) x`)
	count("approved proposals without exactly one proposal.approved", `SELECT COUNT(*) FROM proposal p WHERE p.state = 'approved'
		AND (SELECT COUNT(*) FROM event e WHERE e.workspace_id = p.workspace_id AND e.object_id = p.id AND e.type = 'proposal.approved') <> 1`)
	count("pending proposals with a decision", `SELECT COUNT(*) FROM proposal p WHERE p.state = 'pending'
		AND (p.decided_by IS NOT NULL OR EXISTS (SELECT 1 FROM event e WHERE e.workspace_id = p.workspace_id AND e.object_id = p.id
		AND e.type IN ('proposal.approved', 'proposal.denied', 'proposal.withdrawn')))`)
	count("enrolment requests approved or denied more than once", `SELECT COUNT(*) FROM (SELECT object_id FROM event
		WHERE workspace_id = 0 AND type IN ('enrolment.approved', 'enrolment.denied') GROUP BY object_id HAVING COUNT(*) > 1) x`)
	count("approved requests without exactly one connection", `SELECT COUNT(*) FROM enrolment_request r WHERE r.state = 'approved'
		AND (r.connection_id IS NULL OR (SELECT COUNT(*) FROM connection m WHERE m.request_id = r.id) <> 1)`)
	count("requests not approved with a connection", `SELECT COUNT(*) FROM enrolment_request r WHERE r.state <> 'approved'
		AND (r.connection_id IS NOT NULL OR EXISTS (SELECT 1 FROM connection m WHERE m.request_id = r.id))`)
	count("connections an approval added with a token but no pickup", `SELECT COUNT(*) FROM connection m WHERE m.request_id IS NOT NULL
		AND EXISTS (SELECT 1 FROM credential c WHERE c.connection_id = m.id AND c.kind = 'connection_token')
		AND (m.enrolled_at IS NULL OR NOT EXISTS (SELECT 1 FROM event e WHERE e.workspace_id = 0 AND e.type = 'connection.enrolled'
		AND e.object_id = m.id AND e.payload LIKE '%"request":"' || m.request_id || '"%'))`)
	count("grants used past their max_count", `SELECT COUNT(*) FROM provisioning_grant WHERE used_count > max_count`)
	count("grants whose used_count is not their grant.used events", `SELECT COUNT(*) FROM provisioning_grant g
		WHERE g.used_count <> (SELECT COUNT(*) FROM event e WHERE e.workspace_id = 0 AND e.type = 'grant.used' AND e.object_id = g.id)`)
	count("connections an approval added with more than one token", `SELECT COUNT(*) FROM (SELECT c.connection_id FROM credential c
		JOIN connection m ON m.id = c.connection_id WHERE m.request_id IS NOT NULL AND c.kind = 'connection_token'
		GROUP BY c.connection_id HAVING COUNT(*) > 1) x`)
	return errs
}
