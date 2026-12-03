package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"runtime/pprof"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"baton/internal/api"
	"baton/internal/client"
)

// worker is one concurrent sender: a slot and what it learnt of its own
// keyed creates.
type worker struct {
	id      int
	rng     *rand.Rand
	slot    *slot
	keys    []createReq          // creates that took effect, by their request
	created map[string]committed // ws/key -> the committed request and its first answer
	next    int                  // the worker's own counter, for keys and titles
}

// createReq is a keyed ticket.create's request.
type createReq struct {
	ws, key, title string
	labels         []string
}

// committed is what the soak learnt of a key's committed request.
type committed struct {
	title  string
	answer map[string]any
}

type weighted struct {
	op string
	w  int
}

var (
	agentOps = []weighted{{"ticket.create", 10}, {"ticket.update", 14}, {"ticket.transition", 30}, {"summary.update", 10}, {"entry.append", 16},
		{"entry.set_state", 8}, {"event.read", 5}, {"ticket.get", 3}, {"ticket.list", 2}, {"entry.list", 2}, {"session.end", 3},
		{"session.start", 1}, {"jobs", 2}, {"decision.raise", 5}, {"decision.answer", 8}, {"decision.amend", 1}, {"decision.list", 1},
		{"proposal.create", 2}, {"proposal.withdraw", 1}, {"enrolment.request", 1}, {"enrolment.pickup", 2}, {"provision.member_add", 3},
		{"wait.add", 5}, {"wait.close", 2}, {"wait.withdraw", 1}, {"item.add", 3}, {"item.update", 3}, {"link.add", 3},
		{"attachment.upload", 6}, {"attachment.withdraw", 2}, {"attach.cite", 3}, {"attach.raise", 2},
		{"pw.move", 14}, {"pw.handoff", 5}, {"claim.take", 12}, {"claim.renew", 8}, {"claim.release", 3},
		{"doc.propose", 4}, {"doc.comment", 3}}
	humanOps = []weighted{{"ticket.create", 8}, {"ticket.update", 14}, {"ticket.transition", 32}, {"summary.update", 10}, {"entry.append", 12},
		{"entry.set_state", 8}, {"event.read", 3}, {"ticket.get", 3}, {"ticket.list", 2}, {"entry.list", 2}, {"board.get", 1}, {"jobs", 2},
		{"connection.revoke", 1}, {"decision.raise", 3}, {"decision.answer", 7}, {"decision.answer_batch", 2}, {"proposal.decide", 6},
		{"enrolment.decide", 5}, {"grant.create", 2}, {"grant.revoke", 1},
		{"wait.add", 2}, {"wait.close", 2}, {"wait.cancel", 1}, {"item.add", 2}, {"item.update", 2}, {"link.add", 2},
		{"attach.cite", 3}, {"redaction.apply", 4}, {"lint_rule.change", 6},
		{"pw.config", 24}, {"pw.move", 12}, {"claim.takeover", 2}, {"claim.break", 2}, {"claim.release", 1}, {"focus.change", 8},
		{"doc.save", 4}, {"doc.approve", 4}, {"doc.comment", 3}}
)

func (w *worker) pick() string {
	ops := agentOps
	if w.slot.human {
		ops = humanOps
	}
	total := 0
	for _, o := range ops {
		total += o.w
	}
	n := w.rng.IntN(total)
	for _, o := range ops {
		if n < o.w {
			return o.op
		}
		n -= o.w
	}
	return ops[0].op
}

func (s *soak) bad(format string, args ...any) {
	s.mu.Lock()
	if len(s.unexpected) < 100 {
		s.unexpected = append(s.unexpected, fmt.Sprintf(format, args...))
	}
	s.mu.Unlock()
}

func (s *soak) checked(name string) {
	s.mu.Lock()
	s.checks[name]++
	s.mu.Unlock()
}

func (s *soak) unexpectedSnapshot() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.unexpected...)
}

// answer is one request's outcome as the client saw it.
type answer struct {
	res       *client.Response
	err       error
	cancelled bool
}

func (s *soak) send(ctx context.Context, c *client.Client, op string, params map[string]string, body any) answer {
	res, err := c.Call(ctx, op, params, body)
	return answer{res: res, err: err, cancelled: err != nil && ctx.Err() != nil}
}

// get sends a read whose input has query parameters, which Call does not
// fill.
func (s *soak) get(ctx context.Context, c *client.Client, path string, q url.Values) answer {
	res, err := c.Do(ctx, client.Request{Method: http.MethodGet, Path: path, Query: q})
	return answer{res: res, err: err, cancelled: err != nil && ctx.Err() != nil}
}

// implicit are the codes core may give any operation besides those it
// declares.
var implicit = map[string]bool{"busy": true, "outcome_unknown": true, "internal": true}

// record counts one answer to op and checks what holds for every answer:
// a refusal is a problem document with a code the operation declares;
// nothing is 5xx but a write's busy (core counts a busy before the budget,
// and the run fails on one) and a read's retryable busy, which a busy host
// gives (R394), counted as a busy read; every 403 names who_can. It returns the
// refusal's code, "" for a success, "cancelled" when the client gave up
// first, or "transport".
func (s *soak) record(op, attempt string, res *client.Response, a *answer) string {
	s.requests.Add(1)
	label := op
	if attempt != "first" {
		label += " " + attempt
	}
	if a != nil {
		if a.cancelled {
			s.cancelled.Add(1)
			s.mu.Lock()
			s.outcomes[label+": cancelled"]++
			s.mu.Unlock()
			return "cancelled"
		}
		if a.err != nil {
			s.bad("%s: transport: %v", label, a.err)
			return "transport"
		}
		res = a.res
	}
	key := strconv.Itoa(res.Status)
	code := ""
	if !res.OK() {
		sp := s.specs[op]
		switch {
		case res.Problem == nil:
			code = "?"
			s.bad("%s: %d without a problem document: %.200s", label, res.Status, res.Body)
		default:
			code = res.Problem.Code
			if !sp.errors[code] && !implicit[code] {
				s.bad("%s: %d %s, a code %s does not declare: %.300s", label, res.Status, code, op, res.Body)
			}
		}
		key += " " + code
		readBusy := code == "busy" && !sp.write && res.Problem.Retryable
		if readBusy {
			s.busyReads.Add(1)
		}
		if res.Status >= 500 && (code != "busy" || !sp.write && !readBusy) {
			s.bad("%s: %s: %.300s", label, key, res.Body)
		}
		if res.Status == http.StatusForbidden && !bytes.Contains(res.Body, []byte(`"who_can"`)) {
			s.bad("%s: 403 without who_can: %.300s", label, res.Body)
		}
	}
	s.mu.Lock()
	s.outcomes[label+": "+key]++
	s.statuses[key]++
	s.mu.Unlock()
	return code
}

// want checks a refusal against the codes its case allows. Allowed in
// every case: busy on a write, busy and retryable on a read (record counts
// it), and session_ended for an agent's session token (another worker may
// end the session, its connection may be revoked, or it may reach its 24
// hours).
func (s *soak) want(op string, sl *slot, code string, res *client.Response, allowed ...string) {
	if code == "busy" && (s.specs[op].write || res != nil && res.Problem != nil && res.Problem.Retryable) || code == "session_ended" && !sl.human {
		return
	}
	for _, a := range allowed {
		if code == a {
			return
		}
	}
	body := []byte(nil)
	if res != nil {
		body = res.Body
	}
	s.bad("%s by %s: %s, not the answer this case calls for (%v): %.300s", op, sl.handle, code, allowed, body)
}

// answerKeyed sends a keyed request, then, while it is cancelled or busy,
// resends the identical request uncancelled after a short back-off (a
// client honouring retry_after_ms, shortened), until it is answered. One
// still unanswered after 30 s is reported, not retried for ever.
func (s *soak) answerKeyed(ctx context.Context, c *client.Client, op string, params map[string]string, body any) (*client.Response, string) {
	a := s.send(ctx, c, op, params, body)
	code := s.record(op, "first", nil, &a)
	deadline := time.Now().Add(30 * time.Second)
	for code == "cancelled" || code == "busy" {
		if time.Now().After(deadline) {
			s.bad("%s %v: still %s after resending for 30 s", op, params, code)
			dumpOnce.Do(func() { // what holds the lock: every goroutine, once, on standard error
				fmt.Fprintln(os.Stderr, "soak: a request was busy for 30 s; goroutines:")
				_ = pprof.Lookup("goroutine").WriteTo(os.Stderr, 2)
			})
			return a.res, code
		}
		if code == "busy" {
			time.Sleep(time.Duration(1+rand.IntN(20)) * time.Millisecond)
		}
		a = s.send(context.Background(), c, op, params, body)
		code = s.record(op, "retry", nil, &a)
	}
	return a.res, code
}

var dumpOnce sync.Once

// reqCtx is a request's context: a quarter are cancelled after 0 to 3 ms.
func (s *soak) reqCtx(w *worker) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())
	if w.rng.IntN(100) < s.cancelP {
		time.AfterFunc(time.Duration(w.rng.IntN(3000))*time.Microsecond, cancel)
	}
	return ctx, cancel
}

// session is an agent slot's live session, started if it has none: its
// client, token and id, and the connection it runs on.
type session struct {
	c             *client.Client
	tok, sid, mid string
	role          string // an agent's acting role
}

func (s *soak) ensureSession(w *worker) (session, bool) {
	sl := w.slot
	for attempt := 0; attempt < 3; attempt++ {
		if tok, sid, mid, role := sl.session(); tok != "" {
			return session{c: sl.m.c.WithToken(tok), tok: tok, sid: sid, mid: mid, role: role}, true
		}
		m := sl.m
		m.mu.Lock()
		mt, mid, install := m.token, m.id, m.install
		m.mu.Unlock()
		role := sl.roles[w.rng.IntN(len(sl.roles))]
		acting := map[string]string{}
		for _, k := range s.allKeys {
			acting[k] = role
		}
		ctx, cancel := s.reqCtx(w)
		a := s.send(ctx, m.c.WithToken(mt), "session.start", nil, map[string]any{"acting_roles": acting, "install_id": install,
			"host_label": m.host, "client_version": "1.0.0", "model": "model-x", "harness": "soak", "harness_version": "1"})
		cancel()
		switch code := s.record("session.start", "first", nil, &a); code {
		case "":
			var out api.SessionStartOut
			if !s.unmarshal("session.start", a.res.Body, &out) {
				return session{}, false
			}
			if out.Session.Connection != mid || out.Session.HostLabel != m.host || out.Session.Actor != sl.handle {
				s.bad("session.start on %s (%s): the session names connection %s, host %s, actor %s", m.host, mid, out.Session.Connection,
					out.Session.HostLabel, out.Session.Actor)
			}
			sl.mu.Lock()
			sl.tok, sl.sid, sl.mid, sl.role = out.SessionToken, out.Session.ID, mid, role
			sl.mu.Unlock()
		case "cancelled", "transport":
		case "too_many_sessions":
			// The connection holds its most live sessions (R305): starts
			// whose answers the soak cancelled, which the server committed.
			// The slot tries again once lead has revoked them.
			s.checked("session.start at the connection's bound: too_many_sessions")
			s.revokeUnheld(mid)
		default:
			s.want("session.start", sl, code, a.res, "token_revoked") // its connection was revoked meanwhile
		}
	}
	tok, sid, mid, role := sl.session()
	return session{c: sl.m.c.WithToken(tok), tok: tok, sid: sid, mid: mid, role: role}, tok != ""
}

// revokeUnheld revokes, as lead, each live session on connection mid that
// no slot holds. Each was started by a request the soak cancelled: the
// server committed it, as it commits a write whose client has gone, and the
// slot never learnt its token. As the CLI says of a start whose answer was
// lost, its human or an admin revokes it. A slot's start that commits
// meanwhile may be revoked before the slot records it; its next request is
// then answered session_ended, which every agent case allows.
func (s *soak) revokeUnheld(mid string) {
	held := map[string]bool{}
	for _, sl := range s.slots {
		if _, sid, _, _ := sl.session(); sid != "" {
			held[sid] = true
		}
	}
	q := url.Values{"connection": {mid}, "live": {"true"}, "limit": {"200"}}
	for {
		a := s.get(context.Background(), s.lead.c, "/v1/sessions", q)
		if code := s.record("session.list", "admin", nil, &a); code != "" {
			if code != "transport" && code != "busy" { // record checks a busy read
				s.bad("session.list of %s's live sessions as lead: %s: %.300s", mid, code, a.res.Body)
			}
			return
		}
		var out api.SessionListOut
		if !s.unmarshal("session.list", a.res.Body, &out) {
			return
		}
		for _, r := range out.Sessions {
			if held[r.ID] || r.EndedAt != 0 {
				continue
			}
			if s.until(s.lead.c, "session.revoke", map[string]string{"id": r.ID},
				map[string]any{"reason": "Started by a request the soak cancelled"}, http.StatusOK) != nil {
				s.checked("session.revoke as lead: a session whose start the soak cancelled")
			}
		}
		if out.NextCursor == "" {
			return
		}
		q.Set("cursor", out.NextCursor)
	}
}

// checkSessionBound checks, after every round, that no connection holds
// more than api.MaxConnectionSessions live sessions (R305), counted as
// session.start counts them: not ended and not past their limit at the
// round's time. Racing starts on one connection, some cancelled, must take
// turns at the bound: PostgreSQL's lock on the connection's row, SQLite's
// one writer.
func (s *soak) checkSessionBound(ctx context.Context, q queryer) []error {
	rows, err := q.QueryContext(ctx, `SELECT connection_id, COUNT(*) FROM session
		WHERE connection_id IS NOT NULL AND ended_at IS NULL AND expires_at > ?
		GROUP BY connection_id HAVING COUNT(*) > ?`, s.clock.NowMs(), api.MaxConnectionSessions)
	if err != nil {
		return []error{fmt.Errorf("session bound: %w", err)}
	}
	defer rows.Close()
	var errs []error
	for rows.Next() {
		var mid string
		var n int
		if err := rows.Scan(&mid, &n); err != nil {
			return append(errs, fmt.Errorf("session bound: %w", err))
		}
		errs = append(errs, fmt.Errorf("session bound: connection %s holds %d live sessions, past its %d", mid, n, api.MaxConnectionSessions))
	}
	if err := rows.Err(); err != nil {
		errs = append(errs, fmt.Errorf("session bound: %w", err))
	}
	return errs
}

func (s *soak) unmarshal(op string, b []byte, v any) bool {
	if err := json.Unmarshal(b, v); err != nil {
		s.bad("%s: decoding the answer: %v: %.200s", op, err, b)
		return false
	}
	return true
}

// step runs one operation for worker w.
func (s *soak) step(w *worker) {
	sl := w.slot
	op := w.pick()
	switch op {
	case "jobs":
		s.runJobs()
		return
	case "connection.revoke":
		if sl.handle != leadHandle {
			op = "ticket.get"
			break
		}
		s.revoke(w)
		return
	case "session.end":
		s.endSession(w)
		return
	case "session.start":
		s.roleNotHeld(w)
		return
	case "enrolment.request", "enrolment.pickup":
		// A device's own requests: no session, from its host's address.
		ctx, cancel := s.reqCtx(w)
		defer cancel()
		if op == "enrolment.request" {
			s.enrolmentAsk(ctx, w)
		} else {
			s.enrolmentPickup(ctx, w)
		}
		return
	}
	var ses session
	if sl.human {
		ses = session{c: sl.web.c, sid: sl.web.sessionID}
	} else {
		var ok bool
		if ses, ok = s.ensureSession(w); !ok {
			return
		}
	}
	ctx, cancel := s.reqCtx(w)
	defer cancel()
	var code string
	switch op {
	case "ticket.create":
		code = s.create(ctx, w, ses)
	case "ticket.update":
		code = s.update(ctx, w, ses)
	case "ticket.transition":
		code = s.transition(ctx, w, ses)
	case "summary.update":
		code = s.summaryUpdate(ctx, w, ses)
	case "entry.append":
		code = s.entryAppend(ctx, w, ses)
	case "entry.set_state":
		code = s.entrySetState(ctx, w, ses)
	case "event.read":
		code = s.readFeed(ctx, w, ses)
	case "decision.raise":
		code = s.decisionRaise(ctx, w, ses)
	case "decision.answer":
		code = s.decisionAnswer(ctx, w, ses)
	case "decision.answer_batch":
		code = s.decisionBatch(ctx, w, ses)
	case "decision.amend":
		code = s.decisionAmend(ctx, w, ses)
	case "decision.list":
		code = s.decisionQueue(ctx, w, ses)
	case "proposal.create":
		code = s.proposalCreate(ctx, w, ses)
	case "proposal.withdraw":
		code = s.proposalWithdraw(ctx, w, ses)
	case "proposal.decide":
		code = s.proposalDecide(ctx, w, ses)
	case "enrolment.decide":
		code = s.enrolmentDecide(ctx, w, ses)
	case "grant.create":
		code = s.grantCreate(ctx, w, ses)
	case "grant.revoke":
		code = s.grantRevoke(ctx, w, ses)
	case "provision.member_add":
		code = s.provisionMember(ctx, w, ses)
	case "focus.change":
		code = s.focusChange(ctx, w, ses)
	default:
		var done bool
		if code, done = s.waitOp(ctx, w, ses, op); !done {
			if code, done = s.attachOp(ctx, w, ses, op); !done {
				if code, done = s.remapOp(ctx, w, ses, op); !done {
					if code, done = s.claimOp(ctx, w, ses, op); !done {
						if code, done = s.docOp(ctx, w, ses, op); !done {
							code = s.read(ctx, w, ses, op)
						}
					}
				}
			}
		}
	}
	if code == "session_ended" && !sl.human {
		sl.dropSession(ses.tok)
	}
}

// create sends a keyed ticket.create: a new key; an identical retry of an
// earlier one, which must get its first answer; an earlier key with
// another title, which must be refused idempotency_key_reused; or a new key
// naming an undeclared label, which must be refused invalid_reference and
// store nothing (I11, A8).
func (s *soak) create(ctx context.Context, w *worker, ses session) string {
	sl := w.slot
	var k createReq
	kind := "new"
	n := w.rng.IntN(20)
	switch {
	case n < 9 || len(w.keys) == 0 || n >= 18:
		w.next++
		k = createReq{ws: s.wsKeys[w.rng.IntN(len(s.wsKeys))], key: fmt.Sprintf("w%d:create:%d", w.id, w.next),
			title: fmt.Sprintf("Checkout flow ticket %d from worker %d", 1000+w.next, 100+w.id)} // three digits or more: the find check keeps them
		if w.rng.IntN(3) == 0 {
			k.labels = []string{labels[w.rng.IntN(len(labels))]}
		}
		if n >= 18 {
			k.labels, kind = []string{"undeclared-label"}, "undeclared label"
		}
	case n < 16:
		k, kind = w.keys[w.rng.IntN(len(w.keys))], "retry"
	default:
		k, kind = w.keys[w.rng.IntN(len(w.keys))], "other body"
		k.title = "A different request under the same key, " + strings.TrimPrefix(k.title, "Checkout flow ")
	}
	body := map[string]any{"idempotency_key": k.key, "title": k.title}
	if len(k.labels) > 0 {
		body["labels"] = k.labels
	}
	res, code := s.answerKeyed(ctx, ses.c, "ticket.create", map[string]string{"ws": k.ws}, body)
	id := k.ws + "/" + k.key
	prior, known := w.created[id]
	switch {
	case code == "cancelled" || code == "transport":
	case code == "" && kind == "undeclared label":
		s.bad("ticket.create: an undeclared label was accepted: %s", res.Body)
	case code == "" && !known:
		var ack map[string]any
		if !s.unmarshal("ticket.create", res.Body, &ack) {
			break
		}
		w.created[id] = committed{title: k.title, answer: ack}
		w.keys = append(w.keys, k)
		if ack["replayed"] != true {
			s.attribute("ticket.create", k.ws, number(ack, "event_seq"), sl, ses)
		}
	case code == "" && prior.title != k.title:
		s.bad("ticket.create: key %s, committed with %q, answered %d to %q", id, prior.title, res.Status, k.title)
	case code == "":
		var ack map[string]any
		s.unmarshal("ticket.create", res.Body, &ack)
		s.checked("identical keyed retry: its first answer")
		if !sameResult(prior.answer, ack) {
			s.bad("ticket.create: key %s answered %s, and first %v", id, res.Body, prior.answer)
		}
	case code == "idempotency_key_reused":
		if !known || prior.title == k.title {
			s.bad("ticket.create: key %s (%s) refused as reused: %s", id, kind, res.Body)
		} else {
			s.checked("a key reused with another body: refused")
		}
	case code == "invalid_reference" && kind == "undeclared label":
		s.checked("an undeclared label: refused")
	default:
		s.want("ticket.create", sl, code, res)
	}
	return code
}

// sameResult reports whether two answers carry the same result, apart from
// the "replayed" flag a replay adds (F7) and the notices that ride on a
// session token's answer, which are the session's, not the result's
// (slice 3).
func sameResult(a, b map[string]any) bool {
	strip := func(m map[string]any) map[string]any {
		out := map[string]any{}
		for k, v := range m {
			if k != "replayed" && k != "notices" {
				out[k] = v
			}
		}
		return out
	}
	return reflect.DeepEqual(strip(a), strip(b))
}

func number(m map[string]any, name string) int64 {
	f, _ := m[name].(float64)
	return int64(f)
}

// ticketRow is a pool ticket as the database holds it.
type ticketRow struct {
	state, priority string
	version         int64
	fields          map[string]any
}

func (s *soak) readTicket(t ticketRef) (ticketRow, bool) {
	var r ticketRow
	var fields string
	err := s.app.Deps.Store.R.QueryRowContext(context.Background(), "SELECT state, priority, version, fields FROM ticket WHERE workspace_id = ? AND number = ?",
		s.ws[t.ws], t.number).Scan(&r.state, &r.priority, &r.version, &fields)
	if err == nil {
		err = json.Unmarshal([]byte(fields), &r.fields)
	}
	if err != nil {
		s.bad("reading %s: %v", t.key, err)
		return r, false
	}
	return r, true
}

// raced reports whether t changed since it was read at version v: a
// refusal's case can then not be told from the read, and only the version
// conflict (or an agent's human_only, at stage 7 before the version) a
// change in between may cause is allowed besides it.
func (s *soak) raced(t ticketRef, v int64) bool {
	r, ok := s.readTicket(t)
	return !ok || r.version != v
}

// applied checks a write that answered 2xx: it applied from the version it
// named, and at most one write applied there (I10); and the event it
// recorded names the session that sent it.
func (s *soak) applied(op string, t ticketRef, sent int64, res *client.Response, sl *slot, ses session) {
	var ack struct {
		Ticket   api.TicketRef `json:"ticket"`
		EventSeq int64         `json:"event_seq"`
		Replayed bool          `json:"replayed"`
	}
	if !s.unmarshal(op, res.Body, &ack) {
		return
	}
	s.checked(op + " applied: from the version it named, once")
	if ack.Ticket.Key != t.key || ack.Ticket.Version != sent+1 {
		s.bad("%s: sent version %d of %s, the answer names %s at version %d", op, sent, t.key, ack.Ticket.Key, ack.Ticket.Version)
	}
	win := fmt.Sprintf("%s@%d", t.key, sent)
	s.mu.Lock()
	prior, seen := s.wins[win]
	if !seen {
		s.wins[win] = ack.EventSeq
	}
	s.mu.Unlock()
	if seen && prior != ack.EventSeq {
		s.bad("%s: two writes from version %d of %s applied (events %d and %d)", op, sent, t.key, prior, ack.EventSeq)
	}
	if !ack.Replayed {
		s.attribute(op, t.ws, ack.EventSeq, sl, ses)
	}
}

// attribute checks that the event a write recorded names the session that
// sent the request, its actor and, for an agent, the connection and host
// label the session runs on (the attribution the demo shows, under load).
func (s *soak) attribute(op, ws string, seq int64, sl *slot, ses session) {
	var sessionID, actorJSON string
	if err := s.app.Deps.Store.R.QueryRowContext(context.Background(), "SELECT actor_session_id, actor FROM event WHERE workspace_id = ? AND seq = ?",
		s.ws[ws], seq).Scan(&sessionID, &actorJSON); err != nil {
		s.bad("%s: reading event %s/%d: %v", op, ws, seq, err)
		return
	}
	var actor map[string]any
	if err := json.Unmarshal([]byte(actorJSON), &actor); err != nil {
		s.bad("%s: event %s/%d: actor: %v", op, ws, seq, err)
		return
	}
	want := map[string]string{"session": ses.sid, "handle": sl.handle}
	if sl.human {
		want["credential"], want["kind"] = "web_session", "human"
	} else {
		want["credential"], want["kind"], want["connection"], want["host_label"] = "session_token", "agent", ses.mid, sl.m.host
	}
	s.checked("the event names the session that sent the request")
	if sessionID != ses.sid {
		s.bad("%s: event %s/%d names session %s; %s sent it in session %s", op, ws, seq, sessionID, sl.handle, ses.sid)
	}
	for k, v := range want {
		if actor[k] != v {
			s.bad("%s: event %s/%d: actor %s is %v, want %s (%s)", op, ws, seq, k, actor[k], v, actorJSON)
		}
	}
}

// update sends a versioned ticket.update to a pool ticket: a new title,
// with declared labels, an undeclared label, a member or a non-member as
// assignee, another priority (human-only after creation: an agent is
// refused), or from a stale version. A third are keyed.
func (s *soak) update(ctx context.Context, w *worker, ses session) string {
	sl := w.slot
	t := s.pool[w.rng.IntN(len(s.pool))]
	row, ok := s.readTicket(t)
	if !ok {
		return ""
	}
	w.next++
	body := map[string]any{"title": fmt.Sprintf("Checkout flow case %s, edit %d by worker %d", t.key, w.next, w.id)}
	sent, kind, expect := row.version, "title", ""
	switch n := w.rng.IntN(20); {
	case n < 3 && row.version > 1:
		sent, kind, expect = row.version-1, "stale", "version_conflict"
	case n < 6:
		body["labels"], kind = labels[:1+w.rng.IntN(len(labels))], "labels"
	case n < 8:
		body["labels"], kind, expect = []string{"undeclared-label"}, "undeclared label", "invalid_reference"
	case n < 10:
		body["assignees"], kind = []string{s.members[w.rng.IntN(len(s.members))]}, "assignee"
	case n < 11:
		body["assignees"], kind, expect = []string{"nobody-here"}, "non-member", "invalid_reference"
	case n < 14:
		p := "high"
		if row.priority == p {
			p = "low"
		}
		body["priority"], kind = p, "priority"
		if !sl.human {
			expect = "human_only"
		}
	}
	body["expected_version"] = sent
	var res *client.Response
	var code string
	if w.rng.IntN(10) < 3 {
		body["idempotency_key"] = fmt.Sprintf("w%d:edit:%d", w.id, w.next)
		res, code = s.answerKeyed(ctx, ses.c, "ticket.update", map[string]string{"key": t.key}, body)
	} else {
		a := s.send(ctx, ses.c, "ticket.update", map[string]string{"key": t.key}, body)
		code, res = s.record("ticket.update", "first", nil, &a), a.res
	}
	s.judge("ticket.update", kind, t, row.version, sent, expect, code, res, sl, ses)
	return code
}

// judge checks a versioned write's answer against what its case calls for:
// expect ("" for success), computed from the ticket as read at version v.
// When the ticket changed after the read, a refusal may also be the
// version conflict, or an agent's human_only, that the change caused.
func (s *soak) judge(op, kind string, t ticketRef, v, sent int64, expect, code string, res *client.Response, sl *slot, ses session) {
	switch code {
	case "cancelled", "transport":
		return
	case "":
		if expect != "" {
			s.bad("%s (%s) of %s at version %d by %s: applied, but this case calls for %s", op, kind, t.key, sent, sl.handle, expect)
			return
		}
		s.applied(op, t, sent, res, sl, ses)
		return
	}
	who := "an agent"
	if sl.human {
		who = "a human"
	}
	if s.raced(t, v) {
		allowed := []string{"version_conflict"}
		if expect != "" {
			allowed = append(allowed, expect)
		}
		if !sl.human {
			allowed = append(allowed, "human_only")
		}
		s.want(op, sl, code, res, allowed...)
		s.checked(op + ": a refusal after another writer changed the ticket")
		return
	}
	s.want(op, sl, code, res, expect)
	if code == expect {
		kind, _, _ = strings.Cut(kind, ":") // the case, without its states
		s.checked(fmt.Sprintf("%s by %s (%s): %s", op, who, kind, code))
		if code == "human_only" && !bytes.Contains(res.Body, []byte(`"credential":"web_session"`)) {
			s.bad("%s: human_only whose who_can does not name a web session: %s", op, res.Body)
		}
	}
}

// fieldValue is a value of a config field's type, for a move that must
// fill it.
func (s *soak) fieldValue(w *worker, name string) any {
	switch name {
	case "verification":
		return []any{map[string]any{"check": "unit tests", "result": "pass", "evidence": fmt.Sprintf("soak run %d", w.next)}}
	case "wont_fix_reason":
		return "Duplicate of an earlier ticket"
	case "approval_comment":
		return "Looks right"
	}
	return fmt.Sprintf("%08x", w.rng.Uint32()) // a revision: 7 to 40 hexadecimal characters
}

// transition sends a ticket.transition to a pool ticket: a move the mover
// may make, with the fields its target requires and every field of one of
// its required_one_of sets (each one in ten left out); a
// move no edge allows; a human-only move (refused to an agent; a human
// fills its fields and reason); or a move from a stale version. A move into
// a state that requires a goal the summary lacks, and an agent's move along
// an edge that requires a summary edit it has not made in this state,
// carry a summary edit three times in four; any other move carries one one
// time in eight, a few from a stale summary version (slice 2a plan,
// section 4).
func (s *soak) transition(ctx context.Context, w *worker, ses session) string {
	sl := w.slot
	t := s.pool[w.rng.IntN(len(s.pool))]
	f, ok := s.readFacts(t)
	if !ok {
		return ""
	}
	wf := s.model(t.ws)
	w.next++
	from := f.state
	mv := move{human: sl.human, actor: sl.handle, role: ses.role, sid: ses.sid, set: map[string]any{}}
	pick := func(list []string) string { return list[w.rng.IntN(len(list))] }
	fill := func(to string) {
		for _, name := range wf.required[to] {
			if f.fields[name] == nil && w.rng.IntN(10) > 0 {
				mv.set[name] = s.fieldValue(w, name)
			}
		}
		if sets := wf.oneOf[to]; len(sets) > 0 && !wf.oneOfMet(to, f.fields, nil) && w.rng.IntN(10) > 0 {
			for _, name := range sets[w.rng.IntN(len(sets))] {
				if f.fields[name] == nil {
					mv.set[name] = s.fieldValue(w, name)
				}
			}
		}
		e := wf.edges[from][to]
		if e.needsReason && w.rng.IntN(10) > 0 {
			mv.reason = "Reopened by the soak: the fix did not hold"
		}
		needGoal := wf.requiresGoal(to) && strings.TrimSpace(f.goal) == ""
		needEdit := !sl.human && e.summaryEdit && !f.summaryEdited()
		switch {
		case (needGoal || needEdit) && w.rng.IntN(4) > 0, w.rng.IntN(8) == 0:
			mv.edit = map[string]string{"status": fmt.Sprintf("Moving to %s: soak worker %d, step %d", to, w.id, w.next)}
			if needGoal || w.rng.IntN(3) == 0 {
				mv.edit["goal"] = fmt.Sprintf("Checkout totals stay right through step %d of worker %d.", w.next, w.id)
			}
			mv.editStale = f.sumVersion > 1 && w.rng.IntN(15) == 0
		}
	}
	// The case: 55 in 100 a move the mover may make, 15 a move no edge
	// allows, 15 a human-only move, 15 a move from a stale version. A case
	// the ticket's state does not offer becomes a move no edge allows.
	humanOnly := wf.humanOnlyTargets(from)
	legal := wf.targets(from, sl.human)
	kind := "no edge"
	switch n := w.rng.IntN(100); {
	case n < 55 && len(legal) > 0:
		kind = "legal"
	case n >= 70 && n < 85 && len(humanOnly) > 0:
		kind = "human-only edge"
	case n >= 85 && len(legal) > 0 && f.version > 1:
		kind = "stale"
	}
	switch kind {
	case "no edge":
		mv.to = pick(wf.unreachable(from))
	case "human-only edge":
		mv.to = pick(humanOnly)
		if sl.human {
			fill(mv.to)
		}
	default:
		mv.to = pick(legal)
		fill(mv.to)
		mv.stale = kind == "stale"
	}
	sent := f.version
	if mv.stale {
		sent--
	}
	expect := wf.expectMove(f, mv)
	if l := wf.refusalLabel(f, mv); l != "" {
		kind += ", " + l
	}
	body := map[string]any{"expected_version": sent, "to": mv.to}
	if len(mv.set) > 0 {
		body["fields"] = mv.set
	}
	if mv.reason != "" {
		body["reason"] = mv.reason
	}
	if mv.edit != nil {
		sv := f.sumVersion
		if mv.editStale {
			sv--
		}
		edit := map[string]any{"expected_version": sv}
		for k, v := range mv.edit {
			edit[k] = v
		}
		body["summary"] = edit
		kind += ", with a summary edit"
	}
	var res *client.Response
	var code string
	if w.rng.IntN(10) < 3 {
		body["idempotency_key"] = fmt.Sprintf("w%d:move:%d", w.id, w.next)
		res, code = s.answerKeyed(ctx, ses.c, "ticket.transition", map[string]string{"key": t.key}, body)
	} else {
		a := s.send(ctx, ses.c, "ticket.transition", map[string]string{"key": t.key}, body)
		code, res = s.record("ticket.transition", "first", nil, &a), a.res
	}
	s.judgeMove(kind+": "+from+" to "+mv.to, t, f, mv, sent, expect, code, res, sl, ses)
	return code
}

// explains reports whether e, recorded by another writer between a move's
// reading and the move, can have removed refusal c, which the reading
// called for: a summary edit of the ticket (a goal, or the edit an agent
// owed); an entry of the ticket closed or written, or a decision wait
// satisfied or cancelled (slice 2b); an item of the ticket changed; a
// ticket leaving the full column, or a pause taking work in it out of the
// column's count: a focus change, or a parent link added or removed, which
// can put a ticket under a paused arc (columnCounts); another session's
// claim of the ticket ending, or another writer moving it out of an active
// state (slice 3).
func explains(c, ticketID, to string, e logged) bool {
	switch c {
	case "required_fields_missing", "summary_edit_required":
		return e.typ == "summary.updated" && e.names(ticketID)
	case "handoff_required", "blocked":
		switch e.typ {
		case "entry.state_set", "entry.appended", "wait.satisfied", "wait.cancelled", "decision.answered",
			"decision.defaulted", "decision.withdrawn", "decision.amended":
			return e.names(ticketID)
		}
	case "items_unsettled":
		// Any change to an item raises its touched_seq; a closed or
		// re-owned item is no longer the mover's open one.
		return e.typ == "item.updated" && e.names(ticketID)
	case "wip_limit_reached":
		switch e.typ {
		case "ticket.transitioned":
			return e.payload["from"] == to
		case "focus.changed":
			return true
		case "link.added", "link.removed":
			return e.payload["kind"] == "child-of"
		}
	case "not_holder", "claim_lost", "claim_expired", "claim_required":
		return (strings.HasPrefix(e.typ, "claim.") || e.typ == "ticket.transitioned") && e.names(ticketID)
	}
	return false
}

// judgeMove checks a move's answer against what the ticket's facts as read
// before it call for. When the answer differs, the facts are read again: a
// change by another writer in between may explain it (a version conflict,
// a goal or summary edit made by someone else, a finding resolved or
// raised, a hand-off written, the target column filling or emptying), and
// the answer must then be one the facts before or after call for. An
// answer no change explains is a violation.
func (s *soak) judgeMove(kind string, t ticketRef, pre facts, mv move, sent int64, expect, code string, res *client.Response, sl *slot,
	ses session) {
	if code == "cancelled" || code == "transport" {
		return
	}
	who := "an agent"
	if sl.human {
		who = "a human"
	}
	if code == expect {
		if code == "" {
			s.appliedMove(t, pre, mv, sent, res, sl, ses)
			return
		}
		caseName, _, _ := strings.Cut(kind, ":")
		s.checked(fmt.Sprintf("ticket.transition by %s (%s): %s", who, caseName, code))
		if code == "human_only" && !bytes.Contains(res.Body, []byte(`"credential":"web_session"`)) {
			s.bad("ticket.transition: human_only whose who_can does not name a web session: %s", res.Body)
		}
		return
	}
	post, ok := s.readFacts(t)
	if !ok {
		return
	}
	if code == "" {
		// Applied though the facts before it call for a refusal: each
		// reason must be one another writer removed between the reading
		// and this move, as the events recorded in between show: a summary
		// edit of the ticket (a goal, or the edit an agent owed); a
		// finding or question of the ticket closed, or a hand-off written;
		// an item of the ticket settled; a ticket leaving the full column,
		// or a pause taking work in it out of its count (explains).
		var ack struct {
			EventSeq int64 `json:"event_seq"`
		}
		if !s.unmarshal("ticket.transition", res.Body, &ack) {
			return
		}
		upTo := ack.EventSeq
		if mv.edit != nil {
			upTo-- // the move's own summary edit, recorded first
		}
		between := s.eventsBetween(t.ws, pre.head, upTo)
		var unexplained []string
		for _, c := range s.model(t.ws).moveCodes(pre, mv) {
			if !slices.ContainsFunc(between, func(e logged) bool { return explains(c, pre.id, mv.to, e) }) {
				unexplained = append(unexplained, c)
			}
		}
		if len(unexplained) > 0 {
			s.bad("ticket.transition (%s) of %s at version %d by %s: applied, but the ticket as read calls for %v, and no change since explains it",
				kind, t.key, sent, sl.handle, unexplained)
			return
		}
		s.checked("ticket.transition: applied after another writer removed what blocked it")
		s.appliedMove(t, pre, mv, sent, res, sl, ses)
		return
	}
	if sameFacts(pre, post) {
		s.want("ticket.transition", sl, code, res, expect)
		return
	}
	allowed := map[string]bool{}
	for _, c := range append(s.model(t.ws).moveCodes(pre, mv), s.model(t.ws).moveCodes(post, mv)...) {
		allowed[c] = true
	}
	if post.version != pre.version || (mv.edit != nil && post.sumVersion != pre.sumVersion) {
		allowed["version_conflict"] = true
		if !sl.human {
			allowed["human_only"] = true
		}
	}
	var list []string
	for c := range allowed {
		list = append(list, c)
	}
	s.want("ticket.transition", sl, code, res, list...)
	if allowed[code] {
		s.checked("ticket.transition: a refusal another writer's change explains")
	}
}

// appliedMove checks a move that answered 2xx: as applied does, and that a
// summary edit it carried raised the summary's version by one.
func (s *soak) appliedMove(t ticketRef, pre facts, mv move, sent int64, res *client.Response, sl *slot, ses session) {
	s.applied("ticket.transition", t, sent, res, sl, ses)
	if mv.edit == nil {
		return
	}
	var ack struct {
		api.TicketTransitionOut
		Replayed bool `json:"replayed"`
	}
	if !s.unmarshal("ticket.transition", res.Body, &ack) || ack.Replayed {
		return
	}
	s.checked("ticket.transition with a summary edit: the summary's version raised by one")
	if ack.Summary == nil || ack.Summary.Version != pre.sumVersion+1 {
		s.bad("ticket.transition of %s with a summary edit from version %d: the answer gives the summary %+v", t.key, pre.sumVersion, ack.Summary)
	}
}

// readFeed reads a page of a workspace's feed from behind its head, so it
// answers at once, and checks it: gap-free from the cursor, an epoch, and a
// head never behind the page.
func (s *soak) readFeed(ctx context.Context, w *worker, ses session) string {
	key := s.wsKeys[w.rng.IntN(len(s.wsKeys))]
	head := s.app.Deps.Watermark.Head(s.ws[key])
	after := max(0, head-1-int64(w.rng.IntN(60)))
	q := url.Values{"after": {strconv.FormatInt(after, 10)}, "limit": {"50"}}
	a := s.get(ctx, ses.c, "/v1/workspaces/"+key+"/events", q)
	code := s.record("event.read", "first", nil, &a)
	switch code {
	case "":
		var p api.EventReadOut
		if !s.unmarshal("event.read", a.res.Body, &p) {
			break
		}
		s.checked("feed page read: gap-free, with its epoch, head not behind")
		for i, e := range p.Events {
			if e.Seq != after+int64(i)+1 {
				s.bad("event.read %s after %d: event %d is seq %d", key, after, i, e.Seq)
				break
			}
		}
		if p.Epoch == "" || p.HeadSeq < p.NextAfter || (len(p.Events) > 0 && p.NextAfter != p.Events[len(p.Events)-1].Seq) {
			s.bad("event.read %s after %d: epoch %q, head_seq %d, next_after %d, %d events", key, after, p.Epoch, p.HeadSeq, p.NextAfter, len(p.Events))
		}
	case "cancelled", "transport":
	default:
		s.want("event.read", w.slot, code, a.res)
	}
	return code
}

// read sends ticket.get, ticket.list or board.get.
func (s *soak) read(ctx context.Context, w *worker, ses session, op string) string {
	var a answer
	t := s.pool[w.rng.IntN(len(s.pool))]
	switch op {
	case "ticket.get":
		if w.rng.IntN(2) == 0 {
			a = s.get(ctx, ses.c, "/v1/tickets/"+t.key, url.Values{"view": {"current"}})
		} else {
			a = s.send(ctx, ses.c, op, map[string]string{"key": t.key}, nil)
		}
	case "entry.list":
		q := url.Values{"limit": {"20"}}
		if w.rng.IntN(2) == 0 {
			q.Set("state", []string{"current", "collapsed", "all", "open"}[w.rng.IntN(4)])
		}
		a = s.get(ctx, ses.c, "/v1/tickets/"+t.key+"/entries", q)
	case "ticket.list":
		a = s.get(ctx, ses.c, "/v1/workspaces/"+t.ws+"/tickets", url.Values{"limit": {"20"}})
	case "board.get":
		a = s.send(ctx, ses.c, op, map[string]string{"ws": t.ws}, nil)
	}
	code := s.record(op, "first", nil, &a)
	switch code {
	case "":
		switch op {
		case "ticket.get":
			var out api.TicketGetOut
			if s.unmarshal(op, a.res.Body, &out) && out.Ticket.Key != t.key {
				s.bad("ticket.get %s: answered %s", t.key, out.Ticket.Key)
			}
			if out.Current != nil && len(a.res.Body) > 16384 {
				s.bad("ticket.get %s?view=current: %d bytes, over 16 KB", t.key, len(a.res.Body))
			}
		case "entry.list":
			var out api.EntryListOut
			if s.unmarshal(op, a.res.Body, &out) && (len(out.Entries) > 20 || len(a.res.Body) > 8192+512 || out.Total < len(out.Entries)) {
				s.bad("entry.list %s: %d rows of %d in %d bytes", t.key, len(out.Entries), out.Total, len(a.res.Body))
			}
		case "ticket.list":
			var out api.TicketListOut
			if s.unmarshal(op, a.res.Body, &out) && (len(out.Tickets) > 20 || out.Total < len(out.Tickets)) {
				s.bad("ticket.list %s: %d rows of %d", t.ws, len(out.Tickets), out.Total)
			}
		case "board.get":
			var out api.BoardGetOut
			if s.unmarshal(op, a.res.Body, &out) && len(out.Columns) != len(s.wf.states) {
				s.bad("board.get %s: %d columns, the workflow has %d states", t.ws, len(out.Columns), len(s.wf.states))
			}
		}
	case "cancelled", "transport":
	default:
		s.want(op, w.slot, code, a.res)
	}
	return code
}

// endSession ends any agent slot's session with its own token, from its
// host's address.
func (s *soak) endSession(w *worker) {
	var agentSlots []*slot
	for _, sl := range s.slots {
		if !sl.human {
			agentSlots = append(agentSlots, sl)
		}
	}
	target := agentSlots[w.rng.IntN(len(agentSlots))]
	tok, sid, _, _ := target.session()
	if tok == "" {
		return
	}
	ctx, cancel := s.reqCtx(w)
	defer cancel()
	// A session holding a claim on an active ticket with no hand-off under
	// it ends only abandoning it (slice 3); a third of the ends abandon.
	body := map[string]any{"reason": "soak"}
	abandon := w.rng.IntN(3) == 0
	if abandon {
		body["abandon"] = true
	}
	a := s.send(ctx, target.m.c.WithToken(tok), "session.end", map[string]string{"id": sid}, body)
	switch code := s.record("session.end", "first", nil, &a); code {
	case "", "session_ended":
		target.dropSession(tok)
	case "cancelled", "transport":
	case "handoff_required":
		if abandon {
			s.bad("session.end abandoning its claims: refused handoff_required: %.300s", a.res.Body)
		}
		s.checked("session.end: refused while a claim's hand-off is owed")
	default:
		s.want("session.end", target, code, a.res)
	}
}

// roleNotHeld starts a session with an acting role the agent does not
// hold: 403 role_not_held, unless its connection was revoked meanwhile.
func (s *soak) roleNotHeld(w *worker) {
	sl := w.slot
	m := sl.m
	m.mu.Lock()
	mt, install := m.token, m.install
	m.mu.Unlock()
	ctx, cancel := s.reqCtx(w)
	defer cancel()
	a := s.send(ctx, m.c.WithToken(mt), "session.start", nil, map[string]any{"acting_roles": map[string]string{s.wsKeys[0]: "coordinator"},
		"install_id": install, "host_label": m.host, "client_version": "1.0.0"})
	switch code := s.record("session.start", "first", nil, &a); code {
	case "":
		s.bad("session.start with a role %s does not hold: %s", sl.handle, a.res.Body)
	case "role_not_held":
		s.checked("session.start with a role not held: refused")
	case "cancelled", "transport":
	default:
		s.want("session.start", sl, code, a.res, "token_revoked")
	}
}

// revoke revokes a connection as lead, then adds, enrols and confirms its
// replacement on the same host and address. Its slots' sessions end
// (connection_revoked), and they start new ones with the new connection
// token.
func (s *soak) revoke(w *worker) {
	m := s.connections[w.rng.IntN(len(s.connections))]
	m.mu.Lock()
	defer m.mu.Unlock()
	res := s.until(s.lead.c, "connection.revoke", map[string]string{"handle": m.agent, "id": m.id},
		map[string]any{"idempotency_key": "revoke:" + m.id, "reason": "Host retired by the soak"}, http.StatusOK)
	if res == nil {
		return
	}
	var out api.ConnectionRevokeOut
	if s.unmarshal("connection.revoke", res.Body, &out) && !out.Connection.Revoked {
		s.bad("connection.revoke by an operator left %s unrevoked: %s", m.id, res.Body)
	}
	s.revocations.Add(1)
	// The revoked connection token starts no session: 401 token_revoked.
	a := s.send(context.Background(), m.c.WithToken(m.token), "session.start", nil, map[string]any{
		"acting_roles": map[string]string{s.wsKeys[0]: agentRoles[0]}, "install_id": m.install, "host_label": m.host, "client_version": "1.0.0"})
	switch code := s.record("session.start", "revoked token", nil, &a); code {
	case "token_revoked":
		s.checked("a revoked connection's token: token_revoked")
	case "busy":
	default:
		s.bad("session.start with %s's revoked connection token: %s: %.300s", m.host, code, a.res.Body)
	}
	s.enrol(m)
}

var jobsMu sync.Mutex

// runJobs runs the server's scheduled jobs once, as the scheduler would:
// the unseen-session sweep, the touch-table and security-event flushes and
// the setup-link renewal. Another worker already running them is left to
// it.
func (s *soak) runJobs() {
	if !jobsMu.TryLock() {
		return
	}
	defer jobsMu.Unlock()
	s.jobRuns.Add(1)
	for _, j := range s.jobs {
		if err := j.run(context.Background()); err != nil && !strings.Contains(err.Error(), "busy") {
			s.bad("job %s: %v", j.name, err)
		}
	}
}

// follow long-polls one workspace's feed as lead and checks that every
// sequence number arrives once and in order.
func (s *soak) follow(ctx context.Context, key string, at interface{ Store(int64) }) {
	s.followFeed(ctx, key, at, func(ctx context.Context, q url.Values) answer {
		return s.get(ctx, s.follower.c, "/v1/workspaces/"+key+"/events", q)
	})
}

// busyWaits are the waits before a read answered 503 busy is sent again,
// as the web's (R394): the answer's retry_after held between 250 ms and
// 2.5 s (1 s when it gives none), then 2.5 s, then 5 s.
func busyWaits(retryAfterMs int64) []time.Duration {
	first := time.Second
	if retryAfterMs > 0 {
		first = min(max(time.Duration(retryAfterMs)*time.Millisecond, 250*time.Millisecond), 2500*time.Millisecond)
	}
	return []time.Duration{first, 2500 * time.Millisecond, 5 * time.Second}
}

// pause waits d, or until ctx ends; it reports whether d ran out.
var pause = func(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// followFeed is follow over read, which sends one feed read. A read
// answered 503 busy and retryable is sent again after busyWaits, as the
// web sends one (R394); one still busy after them is a failure.
func (s *soak) followFeed(ctx context.Context, key string, at interface{ Store(int64) }, read func(ctx context.Context, q url.Values) answer) {
	var after int64
	tries := 0
	for ctx.Err() == nil {
		q := url.Values{"after": {strconv.FormatInt(after, 10)}, "wait": {"2"}, "limit": {"500"}}
		a := read(ctx, q)
		if a.err != nil {
			if ctx.Err() == nil {
				s.bad("feed %s: %v", key, a.err)
			}
			return
		}
		if p := a.res.Problem; a.res.Status == http.StatusServiceUnavailable && p != nil && p.Code == "busy" && p.Retryable {
			if waits := busyWaits(p.RetryAfterMs); tries < len(waits) {
				if !pause(ctx, waits[tries]) {
					return
				}
				tries++
				s.retries.Add(1)
				continue
			}
		}
		if !a.res.OK() {
			s.bad("feed %s: %d %s (after %d tries)", key, a.res.Status, a.res.Body, tries)
			return
		}
		tries = 0
		var p api.EventReadOut
		if !s.unmarshal("event.read", a.res.Body, &p) {
			return
		}
		for _, e := range p.Events {
			if e.Seq != after+1 {
				s.bad("feed %s: seq %d after %d", key, e.Seq, after)
			}
			after = e.Seq
		}
		at.Store(after)
	}
}
