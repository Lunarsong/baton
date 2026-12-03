package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"baton/internal/api"
	"baton/internal/client"
)

// The slice 2a operations the soak sends (slice 2a plan, section 7's soak):
// contended summary edits, entries of every type (evidence appends racing
// on one key per ticket, and decision entries, which every caller is
// refused), and entry moves racing on the same entries. After every round
// the soak checks what no answer shows: one current evidence entry per key,
// every superseded_by naming a newer entry of the same ticket, and no
// decision entry.

// summaryUpdate sends a versioned summary.update to a pool ticket: a new
// status, next step or notes; a new goal; emptying the goal (refused
// required_fields_missing where the ticket's state requires one); a
// verified status without evidence (evidence_required); an edit that
// changes nothing (answered unchanged, recording nothing); or a stale
// version. A third are keyed.
func (s *soak) summaryUpdate(ctx context.Context, w *worker, ses session) string {
	sl := w.slot
	t := s.pool[w.rng.IntN(len(s.pool))]
	f, ok := s.readFacts(t)
	if !ok {
		return ""
	}
	w.next++
	body := map[string]any{}
	sent, kind, expect, unchanged := f.sumVersion, "edit", "", false
	switch n := w.rng.IntN(20); {
	case n < 3 && f.sumVersion > 1:
		body["status"] = fmt.Sprintf("Stale edit %d by worker %d", w.next, w.id)
		sent, kind, expect = f.sumVersion-1, "stale", "version_conflict"
	case n < 5:
		body["goal"], kind = "", "empty goal"
		switch {
		case s.model(t.ws).requiresGoal(f.state) && strings.TrimSpace(f.goal) != "":
			expect = "required_fields_missing"
		case f.goal == "":
			unchanged = true
		}
	case n < 7:
		body["status"], body["status_confidence"], kind, expect = fmt.Sprintf("All checks pass at step %d", w.next), "verified",
			"verified without evidence", "evidence_required"
	case n < 8:
		body["status"], kind, unchanged = f.status, "unchanged", true
	case n < 11:
		body["goal"], kind = fmt.Sprintf("Checkout totals stay right, as worker %d put it at step %d.", w.id, w.next), "goal"
	case n < 14:
		body["status"], body["status_confidence"] = fmt.Sprintf("Verified at step %d by worker %d", w.next, w.id), "verified"
		body["status_evidence"] = []map[string]any{{"url": fmt.Sprintf("https://ci.example.org/runs/%d", 10000+w.next), "url_kind": "ci_run"}}
		kind = "verified with evidence"
	default:
		body["status"] = fmt.Sprintf("Step %d by worker %d", w.next, w.id)
		body["next_step"] = fmt.Sprintf("Step %d", w.next+1)
		if w.rng.IntN(3) == 0 {
			body["notes"] = fmt.Sprintf("Notes from worker %d: the **discount** applies once; see `totals.go`.", w.id)
		}
	}
	body["expected_version"] = sent
	base := expect // the answer once the lease passes
	if !sl.human {
		if c := f.lease(ses.sid, false); c != "" {
			expect = c
		}
	}
	var res *client.Response
	var code string
	if w.rng.IntN(10) < 3 {
		body["idempotency_key"] = fmt.Sprintf("w%d:summary:%d", w.id, w.next)
		res, code = s.answerKeyed(ctx, ses.c, "summary.update", map[string]string{"key": t.key}, body)
	} else {
		a := s.send(ctx, ses.c, "summary.update", map[string]string{"key": t.key}, body)
		code, res = s.record("summary.update", "first", nil, &a), a.res
	}
	switch code {
	case "cancelled", "transport":
		return code
	case expect:
		if code != "" {
			s.checked("summary.update (" + kind + "): " + code)
			return code
		}
		s.appliedSummary(t, f, kind, sent, unchanged, res, sl, ses)
		return code
	}
	// Another writer's change may explain the answer: a change to the
	// ticket's claims (slice 3); a summary edit (a version conflict, or
	// the goal now empty or filled), or a move into or out of a state that
	// requires a goal.
	if !sl.human && s.leaseRaced(t, f, code, base) {
		if code == "" {
			s.appliedSummary(t, f, kind, sent, unchanged, res, sl, ses)
		}
		return code
	}
	post, ok := s.readFacts(t)
	if !ok {
		return code
	}
	allowed := []string{expect}
	if post.sumVersion != f.sumVersion {
		allowed = append(allowed, "version_conflict")
	}
	if code == "" {
		// Emptying the goal is refused only while the ticket's state
		// requires one: a move recorded between the reading and the edit
		// explains either answer. Another summary edit would have made
		// this one's version stale.
		var ack struct {
			EventSeq int64 `json:"event_seq"`
		}
		if kind == "empty goal" && s.unmarshal("summary.update", res.Body, &ack) && ack.EventSeq > 0 {
			for _, e := range s.eventsBetween(t.ws, f.head, ack.EventSeq) {
				if e.typ == "ticket.transitioned" && e.names(f.id) {
					s.checked("summary.update: applied after another writer's change")
					s.appliedSummary(t, f, kind, sent, false, res, sl, ses)
					return code
				}
			}
		}
		s.bad("summary.update (%s) of %s at version %d by %s: applied, but this case calls for %s", kind, t.key, sent, sl.handle, expect)
		return code
	}
	if kind == "empty goal" && post.state != f.state {
		allowed = append(allowed, "required_fields_missing")
	}
	s.want("summary.update", sl, code, res, allowed...)
	return code
}

// appliedSummary checks a summary edit that answered 2xx: it applied from
// the version it named, once; an edit of nothing recorded nothing; an
// agent's edit of an active ticket records the lease as pending; and the
// event names the session that sent it.
func (s *soak) appliedSummary(t ticketRef, f facts, kind string, sent int64, unchanged bool, res *client.Response, sl *slot, ses session) {
	var ack struct {
		api.SummaryUpdateOut
		Replayed bool `json:"replayed"`
	}
	if !s.unmarshal("summary.update", res.Body, &ack) || ack.Replayed {
		return
	}
	if ack.Unchanged {
		if ack.EventSeq != 0 || ack.Summary.Version != sent {
			s.bad("summary.update (%s) of %s: unchanged, but event %d and version %d (sent %d)", kind, t.key, ack.EventSeq, ack.Summary.Version, sent)
		}
		if !unchanged {
			s.bad("summary.update (%s) of %s at version %d: answered unchanged, though it changes the summary: %s", kind, t.key, sent, res.Body)
		}
		s.checked("summary.update of nothing: unchanged, nothing recorded")
		return
	}
	if unchanged {
		s.bad("summary.update (%s) of %s at version %d: an edit of nothing recorded event %d", kind, t.key, sent, ack.EventSeq)
		return
	}
	s.checked("summary.update applied: from the version it named, once")
	if ack.Summary.Version != sent+1 {
		s.bad("summary.update of %s: sent version %d, the answer names version %d", t.key, sent, ack.Summary.Version)
	}
	win := fmt.Sprintf("summary:%s@%d", t.key, sent)
	s.mu.Lock()
	prior, seen := s.wins[win]
	if !seen {
		s.wins[win] = ack.EventSeq
	}
	s.mu.Unlock()
	if seen && prior != ack.EventSeq {
		s.bad("summary.update: two edits from version %d of %s's summary applied (events %d and %d)", sent, t.key, prior, ack.EventSeq)
	}
	if len(ack.PendingGuards) > 0 { // the lease is built (slice 3): nothing is pending
		s.bad("summary.update of %s in %s by %s: pending_guards %v", t.key, f.state, sl.handle, ack.PendingGuards)
	}
	s.attribute("summary.update", t.ws, ack.EventSeq, sl, ses)
}

// entryCandidate is an entry of a pool ticket as the database holds it.
type entryCandidate struct {
	id, typ, state, author string
	version, seq           int64
}

// ticketEntries reads up to n of a ticket's entries, newest first, in the
// given states (all when none is given).
func (s *soak) ticketEntries(t ticketRef, n int, states ...string) []entryCandidate {
	q := `SELECT e.id, e.type, e.state, e.version, e.created_seq, p.handle FROM entry e JOIN actor p ON p.id = e.author_id
		WHERE e.workspace_id = ? AND e.ticket_id = (SELECT id FROM ticket WHERE workspace_id = ? AND number = ?)`
	args := []any{s.ws[t.ws], s.ws[t.ws], t.number}
	if len(states) > 0 {
		q += " AND e.state IN (" + strings.TrimSuffix(strings.Repeat("?, ", len(states)), ", ") + ")"
		for _, st := range states {
			args = append(args, st)
		}
	}
	q += " ORDER BY e.created_seq DESC LIMIT ?"
	args = append(args, n)
	rows, err := s.app.Deps.Store.R.QueryContext(context.Background(), q, args...)
	if err != nil {
		s.bad("reading %s's entries: %v", t.key, err)
		return nil
	}
	defer rows.Close()
	var out []entryCandidate
	for rows.Next() {
		var c entryCandidate
		if err := rows.Scan(&c.id, &c.typ, &c.state, &c.version, &c.seq, &c.author); err != nil {
			s.bad("reading %s's entries: %v", t.key, err)
			return nil
		}
		out = append(out, c)
	}
	return out
}

// evidenceKeys are the keys evidence entries race on: two per ticket.
var evidenceKeys = []string{"checkout-runs", "lint"}

// severities are the Basic config's finding severities.
var severities = []string{"blocker", "major", "minor", "nit"}

// entryAppend appends an entry to a pool ticket: a note, status, evidence
// under one of two keys (racing with every other worker's), a finding, a
// question to a member or any human, an answer or a correction of one of
// the ticket's entries, a hand-off; verified evidence without evidence
// (evidence_required); a correction of another ticket's entry
// (invalid_reference); or a decision entry, which every caller is refused
// (reserved_entry_type). Agents always send a key; humans a third of the
// time.
func (s *soak) entryAppend(ctx context.Context, w *worker, ses session) string {
	sl := w.slot
	t := s.pool[w.rng.IntN(len(s.pool))]
	w.next++
	body := map[string]any{}
	fields := map[string]any{}
	kind, expect := "", ""
	switch n := w.rng.IntN(40); {
	case n < 5:
		kind, body["body"] = "note", fmt.Sprintf("Note %d from worker %d: tried a smaller basket.", w.next, w.id)
	case n < 9:
		kind, body["body"] = "status", fmt.Sprintf("Status %d from worker %d: the totals match.", w.next, w.id)
	case n < 16:
		kind = "evidence"
		body["body"] = fmt.Sprintf("Run %d: %d of 50 pass.", w.next, 40+w.rng.IntN(11))
		body["confidence"] = "verified"
		body["evidence"] = []map[string]any{{"url": fmt.Sprintf("https://ci.example.org/runs/%d", 20000+w.next), "url_kind": "ci_run"}}
		fields["evidence_key"] = evidenceKeys[w.rng.IntN(len(evidenceKeys))]
	case n < 18:
		kind, expect = "evidence", "evidence_required"
		body["body"], body["confidence"] = "Every run passes.", "verified"
		fields["evidence_key"] = evidenceKeys[0]
	case n < 23:
		kind = "finding"
		body["body"] = fmt.Sprintf("Finding from worker %d: the total is off by one cent at step %d.", w.id, w.next)
		fields["severity"] = severities[w.rng.IntN(len(severities))]
		fields["at"] = fmt.Sprintf("checkout/totals.go:%d", 10+w.rng.IntN(200))
	case n < 26:
		kind = "question"
		body["body"] = fmt.Sprintf("Question %d from worker %d: round before or after the gift card?", w.next, w.id)
		if w.rng.IntN(2) == 0 {
			fields["addressee"] = "any_human"
		} else {
			fields["addressee"] = s.members[w.rng.IntN(len(s.members))]
		}
	case n < 29:
		kind = "answer"
		qs := s.ticketEntriesOfType(t, "question")
		if len(qs) == 0 {
			kind, body["body"] = "note", "No question to answer yet."
			break
		}
		body["body"] = fmt.Sprintf("Answer from worker %d: before, to the cent.", w.id)
		fields["target"] = qs[w.rng.IntN(len(qs))]
	case n < 32:
		kind = "correction"
		cands := s.ticketEntries(t, 10)
		var targets []string
		for _, c := range cands {
			if c.typ != "decision" {
				targets = append(targets, c.id)
			}
		}
		if len(targets) == 0 {
			kind, body["body"] = "note", "Nothing to correct yet."
			break
		}
		body["body"] = fmt.Sprintf("Correction from worker %d: that was the old basket.", w.id)
		fields["target"] = targets[w.rng.IntN(len(targets))]
	case n < 33:
		kind, expect = "correction", "invalid_reference"
		other := s.pool[(w.rng.IntN(len(s.pool)-1)+1+indexOf(s.pool, t))%len(s.pool)]
		cands := s.ticketEntries(other, 5)
		if len(cands) == 0 || other.ws != t.ws {
			kind, expect, body["body"] = "note", "", "No other entry to point at."
			break
		}
		body["body"] = "Correction of another ticket's entry."
		fields["target"] = cands[0].id
	case n < 37:
		kind = "handoff"
		fields["stopped_at"] = fmt.Sprintf("Stopped at step %d of worker %d.", w.next, w.id)
		fields["next"] = []string{"Re-run the checkout suite"}
		fields["work"] = map[string]any{"branch": "fix/checkout-totals", "head": fmt.Sprintf("%07x", w.rng.Uint32()>>4)}
	default:
		kind, expect, body["body"] = "decision", "reserved_entry_type", "Round before the gift card."
	}
	body["type"] = kind
	if len(fields) > 0 {
		body["fields"] = fields
	}
	// An agent's hand-off is written under its claim (stage 8, slice 3).
	var pre facts
	lease := !sl.human && kind == "handoff"
	if lease {
		var ok bool
		if pre, ok = s.readFacts(t); !ok {
			return ""
		}
		expect = pre.lease(ses.sid, false)
	}
	var res *client.Response
	var code string
	if !sl.human || w.rng.IntN(3) == 0 {
		body["idempotency_key"] = fmt.Sprintf("w%d:entry:%d", w.id, w.next)
		res, code = s.answerKeyed(ctx, ses.c, "entry.append", map[string]string{"key": t.key}, body)
	} else {
		a := s.send(ctx, ses.c, "entry.append", map[string]string{"key": t.key}, body)
		code, res = s.record("entry.append", "first", nil, &a), a.res
	}
	switch code {
	case "cancelled", "transport":
	case "":
		if expect != "" && !(lease && s.leaseRaced(t, pre, code, "")) {
			s.bad("entry.append (%s) to %s by %s: appended, but this case calls for %s: %s", kind, t.key, sl.handle, expect, res.Body)
			break
		}
		var ack struct {
			api.EntryAppendOut
			Replayed bool `json:"replayed"`
		}
		if !s.unmarshal("entry.append", res.Body, &ack) {
			break
		}
		s.checked("entry.append (" + kind + "): appended")
		if ack.Entry.Type != kind || !strings.HasPrefix(ack.Entry.ID, "e_") {
			s.bad("entry.append (%s) to %s: the answer names %+v", kind, t.key, ack.Entry)
		}
		if kind == "finding" && (ack.Entry.State != "open" || !strings.HasPrefix(ack.Entry.Number, "F")) {
			s.bad("entry.append: a new finding is %s, numbered %q", ack.Entry.State, ack.Entry.Number)
		}
		if !ack.Replayed {
			s.attribute("entry.append", t.ws, ack.EventSeq, sl, ses)
		}
	default:
		if code != expect && lease && s.leaseRaced(t, pre, code, "") {
			break
		}
		s.want("entry.append", sl, code, res, expect)
		if code == expect {
			s.checked("entry.append (" + kind + "): " + code)
		}
		if code == "internal" {
			b, _ := json.Marshal(body)
			s.bad("entry.append (%s) to %s by %s that ended in 500: %s", kind, t.key, sl.handle, b)
		}
	}
	return code
}

// ticketEntriesOfType lists the ids of a ticket's entries of a type, newest
// first, at most 10.
func (s *soak) ticketEntriesOfType(t ticketRef, typ string) []string {
	var out []string
	for _, c := range s.ticketEntries(t, 30) {
		if c.typ == typ && len(out) < 10 {
			out = append(out, c.id)
		}
	}
	return out
}

func indexOf(pool []ticketRef, t ticketRef) int {
	for i, p := range pool {
		if p == t {
			return i
		}
	}
	return 0
}

// checkEntries checks what no single answer shows (slice 2a plan, section
// 7's soak): at most one current evidence entry per ticket and key, even
// when appends race on the key; and every superseded_by names a newer entry
// of the same ticket, and every superseded entry names one. Decision
// entries come only from answers, though every worker tries to append one:
// checkDecisions checks each against its answer (slice 2b).
func (s *soak) checkEntries(ctx context.Context, db queryer) []error {
	var errs []error
	count := func(what, q string) {
		var n int64
		if err := db.QueryRowContext(ctx, q).Scan(&n); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", what, err))
			return
		}
		if n != 0 {
			errs = append(errs, fmt.Errorf("%s: %d", what, n))
		}
	}
	count("tickets with two current evidence entries of one key", `SELECT COUNT(*) FROM (SELECT ticket_id, evidence_key FROM entry
		WHERE type = 'evidence' AND state = 'current' GROUP BY ticket_id, evidence_key HAVING COUNT(*) > 1) d`)
	count("entries superseded by an entry that is not a newer one of the same ticket", `SELECT COUNT(*) FROM entry e
		LEFT JOIN entry n ON n.workspace_id = e.workspace_id AND n.id = e.superseded_by
		WHERE e.superseded_by IS NOT NULL AND (n.id IS NULL OR n.ticket_id <> e.ticket_id OR n.created_seq <= e.created_seq)`)
	count("superseded entries that name no superseder", `SELECT COUNT(*) FROM entry WHERE state = 'superseded' AND superseded_by IS NULL`)
	return errs
}

// entrySetState moves one of a pool ticket's entries: resolving an open
// finding (any writer), declining it (its author or a human; another agent
// is refused not_author; without a reason, required_fields_missing),
// withdrawing an entry (its author only), superseding one with a newer
// entry of its type (its author or a human), a move its type does not
// have, or a move of an entry already closed (transition_not_allowed, for
// its author and anyone else alike); or from a stale version. Workers race
// on the same entries, so a move another worker made first answers
// version_conflict, and a supersede whose newer entry another worker
// withdrew first answers invalid_reference. A decision entry, which only
// answers write (slice 2b), is refused reserved_entry_type to every
// caller, for every move.
func (s *soak) entrySetState(ctx context.Context, w *worker, ses session) string {
	sl := w.slot
	t := s.pool[w.rng.IntN(len(s.pool))]
	live := s.ticketEntries(t, 20, "open", "current")
	closed := s.ticketEntries(t, 5, "resolved", "declined", "withdrawn", "superseded", "answered")
	w.next++
	var c entryCandidate
	body := map[string]any{}
	kind, expect := "", ""
	author := func() bool { return c.author == sl.handle }
	switch n := w.rng.IntN(20); {
	case n < 2 && len(closed) > 0:
		c = closed[w.rng.IntN(len(closed))]
		kind = "a closed entry"
		body["state"], body["reason"] = "withdrawn", "No longer needed"
		expect = "transition_not_allowed"
	case len(live) == 0:
		return ""
	default:
		c = live[w.rng.IntN(len(live))]
		switch {
		case c.typ == "finding" && n < 8:
			kind = "resolve a finding"
			body["state"], body["resolution"] = "resolved", map[string]any{"revision": fmt.Sprintf("%07x", w.rng.Uint32()>>4)}
		case c.typ == "finding" && n < 12:
			kind = "decline a finding"
			body["state"] = "declined"
			if w.rng.IntN(5) > 0 {
				body["reason"] = "Not a defect: the rounding is as decided"
			} else {
				kind += " without a reason"
			}
			switch {
			case !author() && !sl.human:
				expect = "not_author"
			case body["reason"] == nil:
				expect = "required_fields_missing"
			}
		case n < 15:
			kind = "withdraw"
			body["state"], body["reason"] = "withdrawn", "Written in error"
			if !author() {
				expect = "not_author"
			}
		case n < 17 && c.typ != "question":
			kind = "resolve a " + c.typ
			body["state"], body["resolution"] = "resolved", map[string]any{"revision": "9c41e7a"}
			if c.typ != "finding" {
				expect = "transition_not_allowed"
			}
		default:
			newer := ""
			for _, o := range live {
				if o.seq > c.seq && o.typ == c.typ {
					newer = o.id
				}
			}
			if newer == "" {
				return ""
			}
			kind = "supersede"
			body["state"], body["superseded_by"] = "superseded", newer
			if !author() && !sl.human {
				expect = "not_author"
			}
		}
	}
	if c.typ == "decision" {
		// Only a later decision or an override moves a decision entry
		// (I13): every caller's move is refused, whatever its state.
		kind, expect = kind+", a decision entry", "reserved_entry_type"
	}
	sent := c.version
	if expect == "" && w.rng.IntN(12) == 0 {
		sent, kind, expect = c.version+1, kind+", stale", "version_conflict"
	}
	body["expected_version"] = sent
	var res *client.Response
	var code string
	params := map[string]string{"key": t.key, "id": c.id}
	if w.rng.IntN(10) < 3 {
		body["idempotency_key"] = fmt.Sprintf("w%d:entry-state:%d", w.id, w.next)
		res, code = s.answerKeyed(ctx, ses.c, "entry.set_state", params, body)
	} else {
		a := s.send(ctx, ses.c, "entry.set_state", params, body)
		code, res = s.record("entry.set_state", "first", nil, &a), a.res
	}
	switch code {
	case "cancelled", "transport":
		return code
	case expect:
		s.checked(fmt.Sprintf("entry.set_state (%s): %q", kind, code))
		if code == "" {
			var ack struct {
				api.EntrySetStateOut
				Replayed bool `json:"replayed"`
			}
			if s.unmarshal("entry.set_state", res.Body, &ack) && !ack.Replayed {
				if ack.Entry.Version != sent+1 || ack.Entry.State != body["state"] {
					s.bad("entry.set_state (%s) of %s from version %d: the answer names %+v", kind, c.id, sent, ack.Entry)
				}
				s.attribute("entry.set_state", t.ws, ack.EventSeq, sl, ses)
			}
		}
		return code
	}
	// Another worker may have moved the entry first: then a version
	// conflict explains the answer; or, when that move closed the entry and
	// this request sent the version it then reached (the stale case sends
	// the version read plus one), the version check passes and the rules
	// find the entry closed: transition_not_allowed.
	var version int64
	var state string
	if err := s.app.Deps.Store.R.QueryRowContext(context.Background(), "SELECT version, state FROM entry WHERE workspace_id = ? AND id = ?",
		s.ws[t.ws], c.id).Scan(&version, &state); err != nil {
		s.bad("reading entry %s: %v", c.id, err)
		return code
	}
	if version != c.version {
		allowed := []string{expect, "version_conflict"}
		if state != "open" && state != "current" && sent == version {
			allowed = append(allowed, "transition_not_allowed")
		}
		s.want("entry.set_state", sl, code, res, allowed...)
		return code
	}
	if kind == "supersede" && code == "invalid_reference" {
		// An open finding or question is superseded only by a newer one
		// that stands: another worker may have withdrawn it meanwhile.
		var by string
		if err := s.app.Deps.Store.R.QueryRowContext(context.Background(), "SELECT state FROM entry WHERE workspace_id = ? AND id = ?",
			s.ws[t.ws], body["superseded_by"]).Scan(&by); err == nil && by == "withdrawn" {
			s.checked("entry.set_state (supersede): invalid_reference after another writer withdrew the newer entry")
			return code
		}
	}
	s.want("entry.set_state", sl, code, res, expect)
	return code
}
