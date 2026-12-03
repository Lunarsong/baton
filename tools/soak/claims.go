package main

// Slice 3's claims: the lease every agent write on an active or claimed
// ticket reads (stage 8), the claim operations racing each other, the
// reaper, session ends and the pool's moves, and the claim invariants
// checked after every round (I5, I7, I9 and I17).

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
)

// The soak's claim settings, on PA and PB: a lease short enough that the
// fake clock runs claims out within a short run, and limits low enough
// that claims are refused by them (I9).
const (
	claimLeaseS     = 300
	claimWSLimit    = 6
	claimAgentLimit = 2
	claimLimited    = "impl-2" // the agent the agent limit names
)

// withClaims sets the soak's lease and limits, and drops review_by_other:
// the soak's races are slice 3 plan section 4's, and the review's guard
// has tests of its own.
func withClaims(cfg map[string]any) {
	cfg["limits"] = map[string]any{"workspace": claimWSLimit, "agents": map[string]any{claimLimited: claimAgentLimit}}
	cfg["timings"] = map[string]any{"lease_s": claimLeaseS}
	wf, _ := cfg["workflow"].(map[string]any)
	trans, _ := wf["transitions"].([]any)
	for _, x := range trans {
		tr, _ := x.(map[string]any)
		if g, ok := tr["guards"].(map[string]any); ok {
			delete(g, "review_by_other")
		}
	}
}

// claimFact is one of a ticket's claims as the lease reads it.
type claimFact struct {
	id, session, state string
	version, expiresAt int64
	sessionEnded       bool
	sessionExpires     int64
}

// live is I7: active, its lease not run out, and its session open.
func (c claimFact) live(now int64) bool {
	return c.state == "active" && now < c.expiresAt && !c.sessionEnded && now < c.sessionExpires
}

// readClaims reads a ticket's claims, newest first.
func readClaims(ctx context.Context, q queryer, ws int64, ticketID string) ([]claimFact, error) {
	rows, err := q.QueryContext(ctx, `SELECT c.id, c.session_id, c.state, c.version, c.expires_at, s.ended_at IS NOT NULL, s.expires_at
		FROM claim c JOIN session s ON s.id = c.session_id WHERE c.workspace_id = ? AND c.ticket_id = ?
		ORDER BY c.taken_at DESC, c.id DESC`, ws, ticketID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []claimFact
	for rows.Next() {
		var c claimFact
		if err := rows.Scan(&c.id, &c.session, &c.state, &c.version, &c.expiresAt, &c.sessionEnded, &c.sessionExpires); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// liveClaim is the ticket's live claim, nil when it has none.
func (f facts) liveClaim() *claimFact {
	for i := range f.claims {
		if f.claims[i].live(f.now) {
			return &f.claims[i]
		}
	}
	return nil
}

// holds reports whether session sid holds the ticket's live claim.
func (f facts) holds(sid string) bool {
	l := f.liveClaim()
	return l != nil && l.session == sid
}

// lease is stage 8 for an agent's write from session sid: "" when it
// passes, else its code. Another session's live claim answers not_holder,
// or claim_lost when the caller's own newest claim was taken over, broken
// or revoked; an active ticket with no live claim answers claim_expired or
// claim_lost from the caller's own newest claim; with none, a move goes on
// to stage 10 (claim_required there) and any other write is refused
// claim_required.
func (f facts) lease(sid string, move bool) string {
	live := f.liveClaim()
	if live != nil && live.session == sid || live == nil && !f.active {
		return ""
	}
	code := "not_holder"
	for _, c := range f.claims {
		if c.session != sid {
			continue
		}
		switch c.state {
		case "active", "expired":
			code = "claim_expired"
		case "taken_over", "broken", "revoked":
			code = "claim_lost"
		}
		break
	}
	switch {
	case live != nil && code == "claim_lost":
		return code
	case live != nil:
		return "not_holder"
	case code == "claim_expired" || code == "claim_lost":
		return code
	case move:
		return ""
	}
	return "claim_required"
}

// leaseCodes are the lease's refusals.
var leaseCodes = []string{"not_holder", "claim_lost", "claim_expired", "claim_required"}

// leaseRaced reports whether an agent write's answer, which the ticket as
// read in f did not call for, is one a change since explains, to the
// ticket's claims or by a move of it: a lease refusal, or
// base, the answer the write calls for once the lease passes.
func (s *soak) leaseRaced(t ticketRef, f facts, code, base string) bool {
	post, ok := s.readFacts(t)
	if !ok || slices.Equal(f.claims, post.claims) && f.enteredSeq == post.enteredSeq {
		return false
	}
	if code == base || slices.Contains(leaseCodes, code) {
		s.checked("an agent's write: an answer a claim's change explains")
		return true
	}
	return false
}

// heldTicket picks a pool ticket the session's active claim is on.
func (s *soak) heldTicket(w *worker, sid string) (ticketRef, bool) {
	rows, err := s.app.Deps.Store.R.QueryContext(context.Background(), `SELECT c.workspace_id, t.number FROM claim c
		JOIN ticket t ON t.workspace_id = c.workspace_id AND t.id = c.ticket_id WHERE c.session_id = ? AND c.state = 'active'`, sid)
	if err != nil {
		s.bad("reading a session's claims: %v", err)
		return ticketRef{}, false
	}
	defer rows.Close()
	var held []ticketRef
	for rows.Next() {
		var ws, n int64
		if err := rows.Scan(&ws, &n); err != nil {
			s.bad("reading a session's claims: %v", err)
			return ticketRef{}, false
		}
		for key, id := range s.ws {
			if id == ws {
				held = append(held, ticketRef{ws: key, number: n, key: fmt.Sprintf("%s-%d", key, n)})
			}
		}
	}
	if len(held) == 0 {
		return ticketRef{}, false
	}
	return held[w.rng.IntN(len(held))], true
}

// claimAck is a claim command's acknowledgement.
type claimAck struct {
	Claim     string `json:"claim"`
	Previous  string `json:"previous"`
	Ticket    int64  `json:"ticket_version"`
	Unchanged bool   `json:"unchanged"`
}

// claimRow reads a claim's session and state by its id.
func (s *soak) claimRow(id string) (session, state string) {
	if err := s.app.Deps.Store.R.QueryRowContext(context.Background(), "SELECT session_id, state FROM claim WHERE id = ?", id).
		Scan(&session, &state); err != nil {
		s.bad("reading claim %s: %v", id, err)
	}
	return session, state
}

// claimOp runs one of the claim operations: agents take (some with a
// move), renew and release (some parking); people take over (some
// forced), break and release. done is false for an op it does not run.
func (s *soak) claimOp(ctx context.Context, w *worker, ses session, op string) (string, bool) {
	switch op {
	case "claim.take":
		return s.claimTake(ctx, w, ses), true
	case "claim.renew":
		return s.claimRenew(ctx, w, ses), true
	case "claim.release":
		return s.claimRelease(ctx, w, ses), true
	case "claim.takeover", "claim.break":
		return s.claimEnd(ctx, w, ses, op), true
	}
	return "", false
}

// claimTake takes a pool ticket's claim, a third of the time with a move
// the agent may make.
func (s *soak) claimTake(ctx context.Context, w *worker, ses session) string {
	sl := w.slot
	t := s.pool[w.rng.IntN(len(s.pool))]
	f, ok := s.readFacts(t)
	if !ok {
		return ""
	}
	w.next++
	body := map[string]any{"idempotency_key": fmt.Sprintf("w%d:take:%d", w.id, w.next)}
	if legal := s.model(t.ws).targets(f.state, false); len(legal) > 0 && w.rng.IntN(3) == 0 {
		body["move_to"], body["expected_version"] = legal[w.rng.IntN(len(legal))], f.version
	}
	res, code := s.answerKeyed(ctx, ses.c, "claim.take", map[string]string{"key": t.key}, body)
	switch code {
	case "":
		var ack claimAck
		if !s.unmarshal("claim.take", res.Body, &ack) {
			return code
		}
		if holder, _ := s.claimRow(ack.Claim); holder != ses.sid {
			s.bad("claim.take of %s by %s: answered claim %s, held by session %s, not the caller's %s", t.key, sl.handle, ack.Claim, holder, ses.sid)
		}
		if l := f.liveClaim(); l != nil && l.session != ses.sid && !s.leaseRaced(t, f, "", "") {
			s.bad("claim.take of %s by %s: taken while session %s's claim %s was live, unchanged", t.key, sl.handle, l.session, l.id)
		}
		s.checked("claim.take: taken")
	case "claim_held":
		s.checked("claim.take: held by another session")
	case "wip_limit_reached":
		s.arcRefusal(t, sl, res)
	}
	return code
}

// claimRenew renews the session's claims, some with a progress note.
func (s *soak) claimRenew(ctx context.Context, w *worker, ses session) string {
	t, ok := s.heldTicket(w, ses.sid)
	if !ok {
		t = s.pool[w.rng.IntN(len(s.pool))]
	}
	body := map[string]any{"tickets": []string{t.key}}
	if w.rng.IntN(3) == 0 {
		body["progress"] = map[string]any{"note": fmt.Sprintf("Step %d of worker %d", w.next, w.id)}
	}
	a := s.send(ctx, ses.c, "claim.renew", nil, body)
	code, res := s.record("claim.renew", "first", nil, &a), a.res
	if code != "" {
		return code
	}
	var ack struct {
		Renewed []string `json:"renewed"`
		Failed  []struct {
			Ticket string `json:"ticket"`
			Code   string `json:"code"`
		} `json:"failed"`
	}
	if !s.unmarshal("claim.renew", res.Body, &ack) {
		return code
	}
	for _, k := range ack.Renewed {
		if k != t.key {
			s.bad("claim.renew of %s: renewed %s", t.key, k)
		}
	}
	for _, f := range ack.Failed {
		if !slices.Contains([]string{"not_holder", "claim_lost", "claim_expired"}, f.Code) {
			s.bad("claim.renew of %s: failed with %s", t.key, f.Code)
		}
	}
	s.checked(fmt.Sprintf("claim.renew: %d renewed, %d failed", len(ack.Renewed), len(ack.Failed)))
	return code
}

// claimRelease releases a claim the session holds: two times in three with
// a hand-off that releases it (an active ticket's claim is released with a
// hand-off under it), else by claim.release. Half park the ticket, after
// adding a wait for a member to it, so the pool's wait closes race the
// park's last wait.
func (s *soak) claimRelease(ctx context.Context, w *worker, ses session) string {
	t, ok := s.heldTicket(w, ses.sid)
	if !ok {
		return ""
	}
	w.next++
	park := w.rng.IntN(2) == 0
	if park {
		s.answerKeyed(ctx, ses.c, "wait.add", map[string]string{"key": t.key}, map[string]any{
			"idempotency_key": fmt.Sprintf("w%d:parkwait:%d", w.id, w.next), "reason": "The soak parks on it.",
			"kind": "actor", "target": s.members[w.rng.IntN(len(s.members))]})
	}
	op, body := "claim.release", map[string]any{"idempotency_key": fmt.Sprintf("w%d:release:%d", w.id, w.next), "park": park}
	if w.rng.IntN(3) > 0 {
		op = "handoff.write"
		body["stopped_at"], body["next"], body["release"] = fmt.Sprintf("Stopped at step %d of worker %d.", w.next, w.id),
			[]string{"Pick it up again"}, true
	}
	_, code := s.answerKeyed(ctx, ses.c, op, map[string]string{"key": t.key}, body)
	if code == "" {
		var n int
		if err := s.app.Deps.Store.R.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM claim c JOIN ticket t
			ON t.workspace_id = c.workspace_id AND t.id = c.ticket_id WHERE c.workspace_id = ? AND t.number = ? AND c.session_id = ?
			AND c.state = 'active'`, s.ws[t.ws], t.number, ses.sid).Scan(&n); err != nil || n > 0 {
			s.bad("%s of %s by %s releasing: %d active claims of the session after it (%v)", op, t.key, w.slot.handle, n, err)
		}
		s.checked(fmt.Sprintf("%s (park %v): released", op, park))
	}
	return code
}

// claimEnd is a person's takeover (some forced) or break of a live claim.
func (s *soak) claimEnd(ctx context.Context, w *worker, ses session, op string) string {
	var id, wsKey string
	var version, ws, number int64
	err := s.app.Deps.Store.R.QueryRowContext(context.Background(), `SELECT c.id, c.version, c.workspace_id, t.number FROM claim c
		JOIN ticket t ON t.workspace_id = c.workspace_id AND t.id = c.ticket_id WHERE c.state = 'active' ORDER BY c.id DESC LIMIT 1 OFFSET ?`,
		w.rng.IntN(4)).Scan(&id, &version, &ws, &number)
	if err != nil {
		return "" // no live claim to end
	}
	for key, v := range s.ws {
		if v == ws {
			wsKey = key
		}
	}
	if wsKey == "" {
		return "" // a PW claim: PW's races are its own
	}
	t := ticketRef{ws: wsKey, number: number, key: fmt.Sprintf("%s-%d", wsKey, number)}
	w.next++
	body := map[string]any{"idempotency_key": fmt.Sprintf("w%d:end:%d", w.id, w.next), "expected_claim_id": id,
		"expected_claim_version": version, "reason": "The soak's person takes the work on"}
	if op == "claim.takeover" && w.rng.IntN(2) == 0 {
		body["force"] = true
	}
	res, code := s.answerKeyed(ctx, ses.c, op, map[string]string{"key": t.key}, body)
	if code != "" {
		return code
	}
	var ack claimAck
	if !s.unmarshal(op, res.Body, &ack) {
		return code
	}
	_, state := s.claimRow(id)
	var holder string
	if op == "claim.takeover" {
		holder, _ = s.claimRow(ack.Claim)
	}
	kind, bad := endVerdict(op, t.key, id, state, holder, ses.sid, ack)
	for _, b := range bad {
		s.bad("%s", b)
	}
	switch kind {
	case "unchanged":
		s.checked("claim.takeover: the caller's own claim, unchanged")
	case "plain":
		s.checked("claim.takeover: the claim read had died, so a plain claim")
	default:
		s.checked(op + ": ended a live claim")
	}
	return code
}

// endVerdict reads a takeover's or break's answer against the claim read,
// id: state is id's state after the answer, holder the session holding the
// takeover's ack.Claim, caller the caller's session. It names the case and
// what disagrees, if anything:
//   - "unchanged": the caller's own session held the claim read, so the
//     takeover is a re-claim by its holder and records nothing (as
//     claim.take's re-claim does);
//   - "plain": a takeover finding no live claim, the one read having died
//     since, names in previous the dead claim it ended itself, expired or
//     revoked (plainClaim, as claim.take ends one), and none when another
//     command ended it first;
//   - "ended": the takeover or break ended the claim read.
func endVerdict(op, key, id, state, holder, caller string, ack claimAck) (string, []string) {
	var bad []string
	if op == "claim.takeover" && ack.Unchanged {
		if ack.Claim != id || ack.Previous != "" || holder != caller || state != "active" {
			bad = append(bad, fmt.Sprintf("claim.takeover of %s's claim %s: answered unchanged with claim %s (previous %q) held by %s, "+
				"the claim read %s; want the caller's %s, still active", key, id, ack.Claim, ack.Previous, holder, state, caller))
		}
		return "unchanged", bad
	}
	plain := op == "claim.takeover" && (ack.Previous == "" || ack.Previous == id && (state == "expired" || state == "revoked"))
	switch {
	case plain && state == "active", !plain && op == "claim.takeover" && state != "taken_over", op == "claim.break" && state != "broken":
		bad = append(bad, fmt.Sprintf("%s of %s's claim %s: answered (previous %q), but the claim is %s", op, key, id, ack.Previous, state))
	}
	if op == "claim.takeover" && (holder != caller || !plain && ack.Previous != id) {
		bad = append(bad, fmt.Sprintf("claim.takeover of %s: claim %s held by %s, previous %s; want the caller's %s replacing %s",
			key, ack.Claim, holder, ack.Previous, caller, id))
	}
	if plain {
		return "plain", bad
	}
	return "ended", bad
}

// checkClaims is I5, I7, I9 and I17 at the round's time, in the round's
// snapshot (R190): at most one active claim per ticket; every claim taken
// by one event and, once ended, ended by exactly one, an expiry at its
// expires_at; no active claim of an ended session; agents' live claims
// within the workspace's and the agent's limits; and no active claim on a ticket
// in a closed or done state.
func (s *soak) checkClaims(ctx context.Context, q queryer) []error {
	var errs []error
	now := s.clock.NowMs()
	taken, ends := map[string]int{}, map[string]int{}
	rows, err := q.QueryContext(ctx, `SELECT type, object_id, payload FROM event WHERE type LIKE 'claim.%' AND type <> 'claim.renewed'`)
	if err != nil {
		return []error{fmt.Errorf("claims: reading events: %w", err)}
	}
	for rows.Next() {
		var typ, obj, payload string
		if err := rows.Scan(&typ, &obj, &payload); err != nil {
			rows.Close()
			return []error{fmt.Errorf("claims: reading events: %w", err)}
		}
		switch typ {
		case "claim.taken":
			taken[obj]++
		case "claim.taken_over":
			taken[obj]++
			var p struct {
				Previous string `json:"previous"`
			}
			if err := json.Unmarshal([]byte(payload), &p); err != nil {
				errs = append(errs, fmt.Errorf("claims: claim.taken_over of %s: %w", obj, err))
			}
			ends[p.Previous]++
		case "claim.released", "claim.expired", "claim.revoked", "claim.broken":
			ends[obj]++
		}
	}
	rows.Close()
	type claimed struct {
		ws                 int64
		ticket, state      string
		expires            int64
		ended              *int64
		sessionEnded, live bool
		actor              string
		human              bool
	}
	rows, err = q.QueryContext(ctx, `SELECT c.id, c.workspace_id, c.ticket_id, c.state, c.expires_at, c.ended_at, s.ended_at IS NOT NULL,
		c.state = 'active' AND c.expires_at > ? AND s.ended_at IS NULL AND s.expires_at > ?, a.handle, c.human
		FROM claim c JOIN session s ON s.id = c.session_id JOIN actor a ON a.id = c.actor_id`, now, now)
	if err != nil {
		return append(errs, fmt.Errorf("claims: reading claims: %w", err))
	}
	activeOn := map[string]int{}
	liveIn, liveOf := map[int64]int{}, map[string]int{}
	n := 0
	for rows.Next() {
		var id string
		var c claimed
		if err := rows.Scan(&id, &c.ws, &c.ticket, &c.state, &c.expires, &c.ended, &c.sessionEnded, &c.live, &c.actor, &c.human); err != nil {
			rows.Close()
			return append(errs, fmt.Errorf("claims: reading claims: %w", err))
		}
		n++
		if taken[id] != 1 {
			errs = append(errs, fmt.Errorf("I7: claim %s was taken by %d events", id, taken[id]))
		}
		if c.state == "active" {
			activeOn[fmt.Sprintf("%d/%s", c.ws, c.ticket)]++
			if ends[id] != 0 || c.ended != nil {
				errs = append(errs, fmt.Errorf("I7: active claim %s has %d ending events, ended_at %v", id, ends[id], c.ended))
			}
			if c.sessionEnded {
				errs = append(errs, fmt.Errorf("I7: claim %s is active, its session ended", id))
			}
		} else {
			if ends[id] != 1 || c.ended == nil {
				errs = append(errs, fmt.Errorf("I7: %s claim %s has %d ending events, ended_at %v", c.state, id, ends[id], c.ended))
			}
			if c.state == "expired" && c.ended != nil && *c.ended != c.expires {
				errs = append(errs, fmt.Errorf("I7: claim %s expired at %d, its lease ran out at %d", id, *c.ended, c.expires))
			}
		}
		if c.live && !c.human { // a person's claim is shown, not counted (ruling 3, R229)
			liveIn[c.ws]++
			liveOf[fmt.Sprintf("%d/%s", c.ws, c.actor)]++
		}
	}
	rows.Close()
	for k, m := range activeOn {
		if m > 1 {
			errs = append(errs, fmt.Errorf("I5: ticket %s has %d active claims", k, m))
		}
	}
	for key, ws := range s.ws {
		if liveIn[ws] > claimWSLimit {
			errs = append(errs, fmt.Errorf("I9: %s holds %d live claims, over its limit of %d", key, liveIn[ws], claimWSLimit))
		}
		if m := liveOf[fmt.Sprintf("%d/%s", ws, claimLimited)]; m > claimAgentLimit {
			errs = append(errs, fmt.Errorf("I9: %s holds %d live claims in %s, over its limit of %d", claimLimited, m, key, claimAgentLimit))
		}
		closed, err := q.QueryContext(ctx, `SELECT t.number, t.state FROM claim c JOIN ticket t ON t.workspace_id = c.workspace_id
			AND t.id = c.ticket_id WHERE c.workspace_id = ? AND c.state = 'active'`, ws)
		if err != nil {
			return append(errs, fmt.Errorf("claims: reading claimed tickets: %w", err))
		}
		for closed.Next() {
			var num int64
			var state string
			if err := closed.Scan(&num, &state); err != nil {
				closed.Close()
				return append(errs, err)
			}
			open := s.model(key).isOpen(state)
			if s.arcs.known(fmt.Sprintf("%s-%d", key, num)) {
				open = arcOpen(state)
			}
			if !open {
				errs = append(errs, fmt.Errorf("I17: %s-%d is %s, with an active claim", key, num, state))
			}
		}
		closed.Close()
	}
	if s.rm.limit > 0 && liveIn[s.rm.id] > s.rm.limit {
		errs = append(errs, fmt.Errorf("I9: %s's agents hold %d live claims, over its limit of %d", remapWS, liveIn[s.rm.id], s.rm.limit))
	}
	if n > 0 {
		s.checked("claims: I5, I7, I9 and I17 after a round")
	}
	return errs
}
