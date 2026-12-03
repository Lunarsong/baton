package main

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"

	"baton/internal/api"
	"baton/internal/check"
	"baton/internal/client"
)

// Slice 2b's part of the soak (slice 2b plan, section 7): decision
// requests raised by agents and humans, some blocking pool tickets, some
// superseding a decision in force, some with a default and a deadline the
// fake clock reaches; amends by their raisers; answers racing on the same
// requests, from agents (refused on every human-only request) and from
// humans on the web (option, change and other with words a normaliser
// would rewrite, delegations, finals, overrides and ratifications); batches
// of answers, some sent twice; agents' queues; and the deadline job, which
// runs with the other scheduled jobs. Moves of the pool's tickets into a
// closed state cancel their waits, making the requests that lose their
// last wait moot. After every round, checkDecisions checks one effective
// answer per decision, no open wait on a closed ticket, no wait open on a
// decision that no longer waits, no decision superseded twice, defaults by
// the system only, without words, where agents may answer and never before
// their deadline, no agent's answer to a human-only request, and every
// answer and decision entry byte-identical to the event and answer that
// wrote it.

// The decision kinds the soak raises: the seed's human-only scope and
// agent-answerable technical, and drill, an agent-answerable kind with no
// minimum deadline that applies its default, so that the fake clock
// reaches deadlines within a few rounds. reversal is stored when a request
// supersedes a human-backed decision.
var humanOnlyKinds = map[string]bool{"reversal": true, "product-direction": true, "merge": true, "scope": true}

// seedKinds is design 8's seed authority, which a workspace that names no
// decision kinds reads (ruling R36): the soak stores it with drill after it.
func seedKinds() []map[string]any {
	week := 7 * 24 * 60 * 60
	kinds := []map[string]any{
		{"name": "reversal", "answerable_by": []string{"human"}, "roles": []string{"owner"}},
		{"name": "product-direction", "answerable_by": []string{"human"}, "roles": []string{"owner"}, "delegable": true},
		{"name": "merge", "answerable_by": []string{"human"}},
		{"name": "scope", "answerable_by": []string{"human"}, "delegable": true},
		{"name": "process", "answerable_by": []string{"human", "role:coordinator"}, "ratification": "required", "auto_default": true,
			"min_deadline": 24 * 60 * 60},
		{"name": "technical", "answerable_by": []string{"any"}, "delegable": true, "auto_default": true, "min_deadline": 4 * 60 * 60,
			"ratification": "on_request"},
	}
	for _, k := range kinds {
		k["ratification_stands_after"] = week
	}
	return kinds
}

// withAuthority adds the drill kind to a config read from config.get, after
// the kinds it names or the seed's, and lets agents raise it.
func withAuthority(cfg map[string]any) {
	var kinds []any
	if have, _ := cfg["decision_kinds"].([]any); len(have) > 0 {
		kinds = have
	} else {
		for _, k := range seedKinds() {
			kinds = append(kinds, k)
		}
	}
	kinds = append(kinds, map[string]any{"name": "drill", "answerable_by": []string{"any"}, "delegable": true, "auto_default": true})
	cfg["decision_kinds"] = kinds
	cfg["raise_rules"] = map[string]any{"agent_default_kind": "scope", "agent_kinds": []string{"technical", "process", "drill"}}
}

// hostile are the words humans answer with: what a normaliser would
// rewrite (a combining mark beside its composed form, CRLF, U+200B, an
// emoji with a skin tone, quotes, U+2028).
var hostile = []string{
	"Discount first, but list it above the gift card.\r\nKeep é and é apart.",
	"Yes​, for new carts only \U0001F44D\U0001F3FD.",
	"Round before the gift card; \"to the cent\". Then the tax.",
	"  Leading spaces, a tab\tand a trailing space ",
}

// decisionFacts is what the soak reads of a decision before and after a
// request, in one read transaction.
type decisionFacts struct {
	id, key, ws                            string
	kind, state, addressee, addresseeKind  string
	raiser                                 string // the raiser's handle
	version                                int64
	delegatedTo                            string
	supersedes, supersededBy, reclassified string
	effective                              string
	effectiveBacked                        bool
	ratification, ratifiedBy, onDeadline   string
	deadline                               int64
	openWaits                              int
}

// humanOnly reports whether only humans may answer the decision: its kind
// is human-only, or it is addressed to a human, any_human or role:owner
// (its effective authority, appendix A6).
func (d decisionFacts) humanOnly() bool {
	return humanOnlyKinds[d.kind] || d.addresseeKind == "human" || d.addressee == "any_human" || d.addressee == "role:owner"
}

// open reports whether the decision takes a plain answer.
func (d decisionFacts) open() bool {
	return d.state == api.DecisionOpen || d.state == api.DecisionDelegated
}

const decisionColumns = `d.id, d.number, d.kind, d.state, d.addressee, COALESCE(ad.kind, ''), p.handle, d.version,
	COALESCE(d.delegated_to, ''), COALESCE(d.supersedes_id, ''), COALESCE(d.superseded_by_id, ''), COALESCE(d.reclassified_to_id, ''),
	COALESCE(d.effective_answer_id, ''), COALESCE(a.human_backed, 0), COALESCE(d.ratification, ''), COALESCE(d.ratified_by, ''),
	COALESCE(d.on_deadline, ''), COALESCE(d.deadline, 0),
	(SELECT COUNT(*) FROM wait w WHERE w.workspace_id = d.workspace_id AND w.kind = 'decision' AND w.target = d.id AND w.state = 'open')
	FROM decision d JOIN actor p ON p.id = d.raised_by LEFT JOIN actor ad ON (ad.id = d.addressee OR ad.handle = d.addressee)
	LEFT JOIN decision_answer a ON a.workspace_id = d.workspace_id AND a.id = d.effective_answer_id`

func scanDecision(sc interface{ Scan(...any) error }, ws string) (decisionFacts, error) {
	var d decisionFacts
	var n, backed int64
	err := sc.Scan(&d.id, &n, &d.kind, &d.state, &d.addressee, &d.addresseeKind, &d.raiser, &d.version, &d.delegatedTo,
		&d.supersedes, &d.supersededBy, &d.reclassified, &d.effective, &backed, &d.ratification, &d.ratifiedBy, &d.onDeadline,
		&d.deadline, &d.openWaits)
	d.ws, d.key, d.effectiveBacked = ws, ws+"-D"+strconv.FormatInt(n, 10), backed == 1
	return d, err
}

// readDecision reads one decision of ws by its key.
func (s *soak) readDecision(ws, key string) (decisionFacts, bool) {
	n, err := strconv.ParseInt(key[strings.LastIndex(key, "-D")+2:], 10, 64)
	if err != nil {
		s.bad("decision key %q: %v", key, err)
		return decisionFacts{}, false
	}
	d, err := scanDecision(s.app.Deps.Store.R.QueryRowContext(context.Background(), "SELECT "+decisionColumns+
		" WHERE d.workspace_id = ? AND d.number = ?", s.ws[ws], n), ws)
	if err != nil {
		s.bad("reading %s: %v", key, err)
		return d, false
	}
	return d, true
}

// pickDecision reads up to 30 of a workspace's newest decisions and picks
// one: in states when any are named and one is, otherwise any.
func (s *soak) pickDecision(w *worker, ws string, states ...string) (decisionFacts, bool) {
	rows, err := s.app.Deps.Store.R.QueryContext(context.Background(), "SELECT "+decisionColumns+
		" WHERE d.workspace_id = ? ORDER BY d.number DESC LIMIT 30", s.ws[ws])
	if err != nil {
		s.bad("reading %s's decisions: %v", ws, err)
		return decisionFacts{}, false
	}
	defer rows.Close()
	var all, in []decisionFacts
	for rows.Next() {
		d, err := scanDecision(rows, ws)
		if err != nil {
			s.bad("reading %s's decisions: %v", ws, err)
			return decisionFacts{}, false
		}
		all = append(all, d)
		for _, st := range states {
			if d.state == st {
				in = append(in, d)
			}
		}
	}
	if len(in) > 0 {
		return in[w.rng.IntN(len(in))], true
	}
	if len(all) > 0 {
		return all[w.rng.IntN(len(all))], true
	}
	return decisionFacts{}, false
}

// actorHandle is the slot's handle: a person's or an agent's.
func actorHandle(sl *slot) string { return sl.handle }

// decisionRaise raises a request in one of the workspaces: technical to
// role:reviewer; scope to lead, any_human or role:owner (human-only); drill
// with a default and a deadline a few fake seconds to minutes away, to
// role:reviewer (where the default applies) or to lead (where it is
// stored as escalate); blocking up to two pool tickets of the workspace;
// one in eight superseding one of its decisions in force. Agents always
// send a key.
func (s *soak) decisionRaise(ctx context.Context, w *worker, ses session) string {
	sl := w.slot
	ws := s.wsKeys[w.rng.IntN(len(s.wsKeys))]
	w.next++
	options := []map[string]any{{"key": "A", "label": "The smaller change", "trade_off": "Fast"},
		{"key": "B", "label": "The larger change", "trade_off": "Thorough"}}
	body := map[string]any{"question": fmt.Sprintf("Worker %d, request %d: the smaller change or the larger?", w.id, w.next),
		"options": options, "recommendation": map[string]any{"option": "A", "reason": "It ships sooner."}}
	fields := map[string]any{}
	kind, addressee := "technical", "role:reviewer"
	switch n := w.rng.IntN(10); {
	case n < 3:
	case n < 6:
		kind, addressee = "scope", []string{leadHandle, "any_human", "role:owner"}[w.rng.IntN(3)]
	default:
		kind = "drill"
		if n == 9 {
			addressee = leadHandle
		}
		action := []string{"apply_default", "apply_default", "apply_default", "escalate", "keep_waiting"}[w.rng.IntN(5)]
		fields["default"] = map[string]any{"option": "B", "deadline": s.clock.NowMs() + int64(1000+w.rng.IntN(120_000)), "on_deadline": action}
	}
	body["kind"], body["addressee"] = kind, addressee
	var blocks []ticketRef
	for i := w.rng.IntN(3); i > 0; i-- {
		t := s.pool[w.rng.IntN(len(s.pool))]
		if t.ws == ws && (len(blocks) == 0 || blocks[0] != t) {
			blocks = append(blocks, t)
		}
	}
	if len(blocks) > 0 {
		var keys []string
		for _, t := range blocks {
			keys = append(keys, t.key)
		}
		fields["blocks"] = keys
	}
	var superseded decisionFacts
	if w.rng.IntN(8) == 0 {
		if d, ok := s.pickDecision(w, ws, api.DecisionAnswered, api.DecisionDefaulted); ok && (d.state == api.DecisionAnswered ||
			d.state == api.DecisionDefaulted) {
			superseded = d
			fields["supersedes"] = d.key
		}
	}
	if len(fields) > 0 {
		body["fields"] = fields
	}
	pre := map[string]facts{}
	for _, t := range blocks {
		if f, ok := s.readFacts(t); ok {
			pre[t.key] = f
		}
	}
	var res *client.Response
	var code string
	if !sl.human || w.rng.IntN(2) == 0 {
		body["idempotency_key"] = fmt.Sprintf("w%d:raise:%d", w.id, w.next)
		res, code = s.answerKeyed(ctx, ses.c, "decision.raise", map[string]string{"ws": ws}, body)
	} else {
		a := s.send(ctx, ses.c, "decision.raise", map[string]string{"ws": ws}, body)
		code, res = s.record("decision.raise", "first", nil, &a), a.res
	}
	closedBefore := false
	for _, f := range pre {
		if !s.model(ws).isOpen(f.state) {
			closedBefore = true
		}
	}
	switch code {
	case "cancelled", "transport":
	case "":
		var ack struct {
			api.DecisionRaiseOut
			Replayed bool `json:"replayed"`
		}
		if !s.unmarshal("decision.raise", res.Body, &ack) {
			break
		}
		s.checked("decision.raise: raised")
		d, ok := s.readDecision(ws, ack.Decision.Key)
		if !ok {
			break
		}
		if ack.Replayed {
			break
		}
		if superseded.id == "" && d.kind != kind {
			s.bad("decision.raise by %s: %s was sent %s and stored %s, superseding nothing", sl.handle, d.key, kind, d.kind)
		}
		if kind == "drill" && addressee == leadHandle && d.onDeadline == "apply_default" {
			s.bad("decision.raise by %s: %s, to a human, kept apply_default; it must be stored as escalate", sl.handle, d.key)
		}
		if closedBefore {
			// Every blocked ticket must be open now, or have been opened
			// again by another writer.
			for _, t := range blocks {
				if post, ok := s.readFacts(t); ok && !s.model(ws).isOpen(post.state) && !s.model(ws).isOpen(pre[t.key].state) {
					s.bad("decision.raise by %s: %s blocks %s, which was closed before and after", sl.handle, d.key, t.key)
				}
			}
		}
	default:
		allowed := []string{"ticket_closed", "supersedes_or_unrelated_required", "too_many_waits"}
		if superseded.id != "" {
			allowed = append(allowed, "supersession_conflict")
		}
		s.want("decision.raise", sl, code, res, allowed...)
		if code == "ticket_closed" {
			closedAfter := false
			for _, t := range blocks {
				if post, ok := s.readFacts(t); ok && !s.model(ws).isOpen(post.state) {
					closedAfter = true
				}
			}
			if !closedBefore && !closedAfter {
				s.bad("decision.raise by %s: ticket_closed, but every ticket it blocks was open before and after: %s", sl.handle, res.Body)
			}
		}
		s.checked("decision.raise: " + code)
	}
	return code
}

// decisionAmend amends a request: its raiser's question, from the
// version read (one in six stale); another's, refused not_raiser.
func (s *soak) decisionAmend(ctx context.Context, w *worker, ses session) string {
	sl := w.slot
	ws := s.wsKeys[w.rng.IntN(len(s.wsKeys))]
	d, ok := s.pickDecision(w, ws, api.DecisionOpen)
	if !ok {
		return ""
	}
	w.next++
	sent := d.version
	if sent > 1 && w.rng.IntN(6) == 0 {
		sent--
	}
	body := map[string]any{"expected_version": sent, "idempotency_key": fmt.Sprintf("w%d:amend:%d", w.id, w.next),
		"question": fmt.Sprintf("Worker %d, amended %d: the smaller change, or the larger?", w.id, w.next)}
	res, code := s.answerKeyed(ctx, ses.c, "decision.amend", map[string]string{"key": d.key}, body)
	switch code {
	case "cancelled", "transport":
	case "":
		if d.raiser != actorHandle(sl) {
			s.bad("decision.amend by %s of %s, raised by %s: applied", sl.handle, d.key, d.raiser)
		}
		s.checked("decision.amend: amended")
	default:
		allowed := []string{"version_conflict", "decision_closed"}
		if d.raiser != actorHandle(sl) {
			allowed = append(allowed, "not_raiser")
		}
		s.want("decision.amend", sl, code, res, allowed...)
		s.checked("decision.amend: " + code)
	}
	return code
}

// answerBody is one answer the soak sends for a decision as read, and
// what it expects of it.
type answerBody struct {
	body     map[string]any
	kind     string
	text     string
	comment  string
	allowed  map[string]bool
	mustFail bool   // a success breaks the authority rules
	role     string // the role an agent's session acts in
}

// planAnswer chooses an answer to d for the slot and the codes it may get.
func (s *soak) planAnswer(w *worker, sl *slot, d decisionFacts) answerBody {
	a := answerBody{body: map[string]any{"expected_version": d.version}, allowed: map[string]bool{"": true}}
	set := func(codes ...string) {
		for _, c := range codes {
			a.allowed[c] = true
		}
	}
	// A losing racer, an amended request and a rival supersession are
	// always possible: another worker may answer, amend or supersede first.
	set("decision_closed", "version_conflict", "supersession_conflict", "transition_not_allowed")
	option := []string{"A", "B"}[w.rng.IntN(2)]
	if !sl.human {
		switch {
		case d.state == api.DecisionDelegated:
			a.kind = "final"
			a.body["option"] = option
			a.body["reasoning"] = fmt.Sprintf("Worker %d measured both; %s passes every case.", w.id, option)
			a.body["evidence"] = []map[string]any{{"url": fmt.Sprintf("https://ci.example.org/runs/%d", 30000+w.next), "url_kind": "ci_run"}}
		default:
			a.kind = "option"
			a.body["option"] = option
			if w.rng.IntN(3) == 0 {
				a.comment = fmt.Sprintf("Agent worker %d agrees.", w.id)
			}
		}
		set("not_addressee", "reasoning_required")
		if d.supersedes != "" {
			// The reversal authority is checked again at answer time: the
			// decision it supersedes may have become human-backed since
			// the raise (appendix A6).
			set("human_only_decision")
		}
		if d.humanOnly() && d.state != api.DecisionDelegated {
			// The effective authority admits no agent: whatever its
			// state, the answer is refused, and changes nothing.
			a.allowed = map[string]bool{"human_only_decision": true}
			a.mustFail = true
		} else if d.raiser == actorHandle(sl) {
			// No session of an agent that raised a request answers its
			// request (appendix A6).
			a.allowed = map[string]bool{"self_answer": true}
			a.mustFail = true
		}
		// The authority precedes the version stage (design 1.1), so a
		// request closed before or during the call refuses such an agent
		// the same way: never decision_closed, which quotes the answer.
	} else {
		set("human_only_decision", "not_delegable", "reasoning_required")
		switch {
		case d.state == api.DecisionAnswered && d.ratification == api.RatificationPending && w.rng.IntN(2) == 0:
			a.kind = "ratify"
		case (d.state == api.DecisionAnswered || d.state == api.DecisionDefaulted) && !d.effectiveBacked && w.rng.IntN(2) == 0:
			a.kind = "override"
			a.body["option"] = option
			a.text = hostile[w.rng.IntN(len(hostile))]
		case d.state == api.DecisionOpen && w.rng.IntN(6) == 0:
			a.kind = "delegate"
			a.body["delegate_to"] = "role:reviewer"
		default:
			switch w.rng.IntN(3) {
			case 0:
				a.kind = "option"
				a.body["option"] = option
			case 1:
				a.kind = "change"
				a.body["option"] = option
				a.text = hostile[w.rng.IntN(len(hostile))]
			default:
				a.kind = "other"
				a.text = hostile[w.rng.IntN(len(hostile))]
			}
		}
		if w.rng.IntN(2) == 0 {
			a.comment = hostile[w.rng.IntN(len(hostile))]
		}
	}
	a.body["kind"] = a.kind
	if a.text != "" {
		a.body["text"] = a.text
	}
	if a.comment != "" {
		a.body["comment"] = a.comment
	}
	return a
}

// judgeAnswer checks one answer's outcome: a refusal the case allows; a
// success the authority rules allow, whose words the answer row holds byte
// for byte.
func (s *soak) judgeAnswer(op string, sl *slot, d decisionFacts, a answerBody, code string, res *client.Response, answerID string) {
	switch code {
	case "cancelled", "transport":
		return
	case "":
		if a.mustFail {
			s.bad("%s by %s of %s (%s, addressed to %s, raised by %s): %s accepted, which the authority rules refuse", op, sl.handle, d.key,
				d.kind, d.addressee, d.raiser, a.kind)
			return
		}
		s.checked(fmt.Sprintf("%s by a %s: %s accepted", op, map[bool]string{true: "human", false: "agent"}[sl.human], a.kind))
		var text, comment sql.NullString
		if err := s.app.Deps.Store.R.QueryRowContext(context.Background(), "SELECT text, comment FROM decision_answer WHERE id = ?",
			answerID).Scan(&text, &comment); err != nil {
			s.bad("%s of %s: reading answer %s: %v", op, d.key, answerID, err)
			return
		}
		if text.String != a.text || comment.String != a.comment {
			s.bad("%s of %s by %s: answer %s holds text %q and comment %q; sent %q and %q", op, d.key, sl.handle, answerID, text.String,
				comment.String, a.text, a.comment)
		}
	default:
		if !a.allowed[code] && !a.mustFail && (code == "decision_closed" || code == "version_conflict") {
			// Another writer may have answered or amended the request
			// between the reading and this answer: read it again.
			if post, ok := s.readDecision(d.ws, d.key); ok && (code == "decision_closed" && !post.open() ||
				code == "version_conflict" && post.version != d.version) {
				a.allowed[code] = true
			}
		}
		if !a.allowed[code] && code == "transition_not_allowed" && !sl.human && a.role != "" && d.raiser != actorHandle(sl) {
			// A human may delegate the request to the role this session
			// acts in between the reading and this answer: the server then
			// tells the delegate to send a final (R59). Read it again, and
			// accept that only for a delegation to that role recorded
			// after the version read.
			if post, ok := s.readDecision(d.ws, d.key); ok && post.delegatedTo == "role:"+a.role && s.delegatedSince(d, post.delegatedTo) {
				a.allowed[code] = true
				s.checked(fmt.Sprintf("%s by an agent, of a request delegated to its role since the reading: transition_not_allowed", op))
			}
		}
		if !a.allowed[code] {
			var list []string
			for c := range a.allowed {
				if c != "" {
					list = append(list, c)
				}
			}
			s.want(op, sl, code, res, list...)
			return
		}
		s.checked(fmt.Sprintf("%s by a %s: %s", op, map[bool]string{true: "human", false: "agent"}[sl.human], code))
		if a.mustFail && !d.open() {
			s.checked(fmt.Sprintf("%s by an agent the authority refuses, of a request read closed: %s", op, code))
		}
	}
}

// delegatedSince reports whether a delegation of d to party was recorded
// after the version of d the soak read.
func (s *soak) delegatedSince(d decisionFacts, party string) bool {
	var n int
	err := s.app.Deps.Store.R.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM decision_answer a
		JOIN event e ON e.workspace_id = a.workspace_id AND e.seq = a.seq
		WHERE a.workspace_id = ? AND a.decision_id = ? AND a.kind = 'delegate' AND a.delegate_to = ? AND e.version_after > ?`,
		s.ws[d.ws], d.id, party, d.version).Scan(&n)
	if err != nil {
		s.bad("reading %s's delegations: %v", d.key, err)
		return false
	}
	return n > 0
}

// decisionAnswer answers a decision of either workspace, open ones three
// times in four, so that workers race on them.
func (s *soak) decisionAnswer(ctx context.Context, w *worker, ses session) string {
	sl := w.slot
	ws := s.wsKeys[w.rng.IntN(len(s.wsKeys))]
	states := []string{api.DecisionOpen, api.DecisionDelegated}
	if w.rng.IntN(4) == 0 {
		states = nil
	}
	d, ok := s.pickDecision(w, ws, states...)
	if !ok {
		return ""
	}
	w.next++
	a := s.planAnswer(w, sl, d)
	a.role = ses.role
	a.body["idempotency_key"] = fmt.Sprintf("w%d:answer:%d", w.id, w.next)
	res, code := s.answerKeyed(ctx, ses.c, "decision.answer", map[string]string{"key": d.key}, a.body)
	var ack api.DecisionAnswerOut
	if code == "" && !s.unmarshal("decision.answer", res.Body, &ack) {
		return code
	}
	s.judgeAnswer("decision.answer", sl, d, a, code, res, ack.Answer)
	return code
}

// decisionBatch sends a human's batch of two to four answers (ruling R45):
// 200, a result per item in order, each item judged as a single answer;
// and one batch in four is sent again, whose applied items must replay
// with the same answer (200, replayed), never answered twice.
func (s *soak) decisionBatch(ctx context.Context, w *worker, ses session) string {
	sl := w.slot
	ws := s.wsKeys[w.rng.IntN(len(s.wsKeys))]
	w.next++
	var items []map[string]any
	var plans []answerBody
	var facts []decisionFacts
	for i := 2 + w.rng.IntN(3); i > 0; i-- {
		d, ok := s.pickDecision(w, ws, api.DecisionOpen, api.DecisionDelegated)
		if !ok {
			return ""
		}
		a := s.planAnswer(w, sl, d)
		item := map[string]any{"decision": d.key}
		for k, v := range a.body {
			item[k] = v
		}
		items = append(items, item)
		plans = append(plans, a)
		facts = append(facts, d)
	}
	body := map[string]any{"idempotency_key": fmt.Sprintf("w%d:batch:%d", w.id, w.next), "answers": items}
	res, code := s.answerKeyed(ctx, ses.c, "decision.answer_batch", nil, body)
	if code != "" {
		if code != "cancelled" && code != "transport" {
			s.want("decision.answer_batch", sl, code, res)
		}
		return code
	}
	var out api.DecisionAnswerBatchOut
	if !s.unmarshal("decision.answer_batch", res.Body, &out) {
		return code
	}
	if res.Status != 200 || len(out.Results) != len(items) {
		s.bad("decision.answer_batch by %s: %d with %d results for %d items: %.300s", sl.handle, res.Status, len(out.Results), len(items), res.Body)
		return code
	}
	applied := map[int]string{}
	for i, r := range out.Results {
		if r.Index != i || r.Key != facts[i].key {
			s.bad("decision.answer_batch: result %d names item %d, %s; sent %s", i, r.Index, r.Key, facts[i].key)
			continue
		}
		c, answerID := "", ""
		switch {
		case (r.Status == 201 || r.Status == 200) && r.Ack != nil: // 200: an item a retry replayed
			answerID = r.Ack.Answer
			applied[i] = answerID
		case r.Problem != nil:
			if p, ok := r.Problem.(map[string]any); ok {
				c, _ = p["code"].(string)
			}
			if c == "" {
				s.bad("decision.answer_batch: item %d's problem has no code: %v", i, r.Problem)
				continue
			}
		default:
			s.bad("decision.answer_batch: item %d answered %d with neither an acknowledgement nor a problem", i, r.Status)
			continue
		}
		s.judgeAnswer("decision.answer_batch", sl, facts[i], plans[i], c, nil, answerID)
	}
	s.checked("decision.answer_batch: 200, a result per item")
	if w.rng.IntN(4) != 0 {
		return code
	}
	res, code = s.answerKeyed(ctx, ses.c, "decision.answer_batch", nil, body)
	if code != "" {
		if code != "cancelled" && code != "transport" {
			s.want("decision.answer_batch", sl, code, res)
		}
		return code
	}
	var again api.DecisionAnswerBatchOut
	if !s.unmarshal("decision.answer_batch", res.Body, &again) || len(again.Results) != len(items) {
		s.bad("decision.answer_batch sent again: %.300s", res.Body)
		return code
	}
	for i, id := range applied {
		if r := again.Results[i]; (r.Status != 200 && r.Status != 201) || r.Ack == nil || r.Ack.Answer != id {
			s.bad("decision.answer_batch sent again: item %d, applied as %s, answered %d %+v: not replayed", i, id, r.Status, r.Ack)
		}
	}
	s.checked("decision.answer_batch sent again: the applied items replayed")
	return code
}

// decisionQueue reads an agent's queue (waiting_on=me), which never lists
// a request only humans may answer, unless delegated for the agent to
// finalise, nor one its own agent raised.
func (s *soak) decisionQueue(ctx context.Context, w *worker, ses session) string {
	sl := w.slot
	a := s.get(ctx, ses.c, "/v1/decisions", map[string][]string{"waiting_on": {"me"}, "limit": {"50"}})
	code := s.record("decision.list", "first", nil, &a)
	if code != "" {
		if code != "cancelled" && code != "transport" {
			s.want("decision.list", sl, code, a.res)
		}
		return code
	}
	var out api.DecisionListOut
	if !s.unmarshal("decision.list", a.res.Body, &out) {
		return code
	}
	if sl.human {
		return code
	}
	for _, row := range out.Decisions {
		d, ok := s.readDecision(row.Workspace, row.Key)
		if !ok {
			continue
		}
		// A delegated request is the delegate's to finalise, whatever
		// its kind; any other human-only request is not an agent's.
		finalise := d.state == api.DecisionDelegated && row.WaitingFor == "final"
		if d.humanOnly() && !finalise || d.raiser == sl.handle {
			s.bad("decision.list waiting_on=me for %s lists %s (%s, to %s, raised by %s)", sl.handle, d.key, d.kind, d.addressee, d.raiser)
		}
	}
	s.checked("decision.list waiting_on=me: an agent's queue")
	return code
}

// checkDecisions checks, after every round, what no single answer shows
// (slice 2b plan, section 7's soak).
func (s *soak) checkDecisions(ctx context.Context, db queryer) []error {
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
	count("decisions with more than one answer of their own (option, change, other, final or default)", `SELECT COUNT(*) FROM
		(SELECT decision_id FROM decision_answer WHERE kind IN ('option', 'change', 'other', 'final', 'default')
		GROUP BY workspace_id, decision_id HAVING COUNT(*) > 1) d`)
	count("answered or defaulted decisions without an effective answer of their own", `SELECT COUNT(*) FROM decision d
		WHERE d.state IN ('answered', 'defaulted') AND NOT EXISTS (SELECT 1 FROM decision_answer a
		WHERE a.workspace_id = d.workspace_id AND a.id = d.effective_answer_id AND a.decision_id = d.id)`)
	count("open decisions with an effective answer", `SELECT COUNT(*) FROM decision WHERE state = 'open' AND effective_answer_id IS NOT NULL`)
	var closed []string
	for _, m := range s.wfs {
		for _, st := range m.states {
			if !m.isOpen(st) {
				closed = append(closed, st)
			}
		}
		break // every workspace shares the Basic states
	}
	args := make([]any, len(closed))
	for i, st := range closed {
		args[i] = st
	}
	count("open waits on a done or closed ticket (I17)", `SELECT COUNT(*) FROM wait w JOIN ticket t ON t.workspace_id = w.workspace_id AND t.id = w.ticket_id
		WHERE w.state = 'open' AND t.state IN (?`+strings.Repeat(", ?", len(closed)-1)+`)`, args...)
	count("open decision waits on a decision that no longer waits", `SELECT COUNT(*) FROM wait w JOIN decision d ON d.workspace_id = w.workspace_id
		AND d.id = w.target WHERE w.kind = 'decision' AND w.state = 'open' AND d.state NOT IN ('open', 'delegated')`)
	count("moot decisions that never blocked a ticket", `SELECT COUNT(*) FROM decision d WHERE d.state = 'moot' AND NOT EXISTS
		(SELECT 1 FROM wait w WHERE w.workspace_id = d.workspace_id AND w.kind = 'decision' AND w.target = d.id AND w.state = 'cancelled')`)
	count("decisions superseded by more than one answered decision (E6)", `SELECT COUNT(*) FROM (SELECT supersedes_id FROM decision
		WHERE supersedes_id IS NOT NULL AND state IN ('answered', 'defaulted') GROUP BY workspace_id, supersedes_id HAVING COUNT(*) > 1) d`)
	count("superseded_by naming a decision that does not supersede it, answered", `SELECT COUNT(*) FROM decision d
		LEFT JOIN decision n ON n.workspace_id = d.workspace_id AND n.id = d.superseded_by_id
		WHERE d.superseded_by_id IS NOT NULL AND (n.id IS NULL OR n.supersedes_id <> d.id OR n.state NOT IN ('answered', 'defaulted'))`)
	count("defaults not by the system, or with words", `SELECT COUNT(*) FROM decision_answer WHERE kind = 'default'
		AND (answered_by_kind <> 'system' OR COALESCE(text, '') <> '' OR COALESCE(comment, '') <> '' OR COALESCE(reasoning, '') <> '')`)
	count("defaults applied before their deadline, or to a request only humans may answer", `SELECT COUNT(*) FROM decision_answer a
		JOIN decision d ON d.workspace_id = a.workspace_id AND d.id = a.decision_id LEFT JOIN actor ad ON (ad.id = d.addressee OR ad.handle = d.addressee)
		WHERE a.kind = 'default' AND (d.deadline IS NULL OR a.at < d.deadline OR d.kind IN ('reversal', 'product-direction', 'merge', 'scope')
		OR ad.kind = 'human' OR d.addressee IN ('any_human', 'role:owner'))`)
	count("agents' answers to requests only humans may answer, but a delegate's final", `SELECT COUNT(*) FROM decision_answer a
		JOIN decision d ON d.workspace_id = a.workspace_id AND d.id = a.decision_id LEFT JOIN actor ad ON (ad.id = d.addressee OR ad.handle = d.addressee)
		WHERE a.answered_by_kind = 'agent' AND a.kind <> 'final' AND (d.kind IN ('reversal', 'product-direction', 'merge', 'scope')
		OR ad.kind = 'human' OR d.addressee IN ('any_human', 'role:owner'))`)
	count("finals on a decision no human delegated", `SELECT COUNT(*) FROM decision_answer a WHERE a.kind = 'final' AND NOT EXISTS
		(SELECT 1 FROM decision_answer g WHERE g.workspace_id = a.workspace_id AND g.decision_id = a.decision_id AND g.kind = 'delegate'
		AND g.answered_by_kind = 'human' AND g.seq < a.seq)`)
	if err := check.VerifyDecisionAnswers(ctx, db); err != nil {
		errs = append(errs, fmt.Errorf("answers against their events: %w", err))
	}
	if err := check.VerifyDecisionEntries(ctx, db); err != nil {
		errs = append(errs, fmt.Errorf("decision entries against their answers: %w", err))
	}
	return errs
}
