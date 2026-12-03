package main

// Slice 2c's part of the soak (slice 2c plan, section 7): waits, items and
// links, raced by every worker against the pool's tickets, whose moves,
// closes and reopens race with them.
//
// Agents and people add ticket waits between pool tickets (some closing a
// loop, refused 422 dependency_cycle), actor waits on the cast, role waits
// and external waits; close actor, role and external waits as either party
// or as a person, and withdraw their own; add items for themselves and the
// roles, tick them done with and without evidence, and drop them; and link
// pool tickets (relates-to, duplicates, supersedes, and a parent through
// child-of), some closing a loop. People cancel waits on the web. After
// every round, the app's wait, item and link checks run at the round's own
// time: every row against its events, one open approval wait per ticket in
// a state that awaits a person and none elsewhere, no open wait or item on
// a closed ticket, and no loop among open ticket waits, parents, or
// supersedes and duplicates.

import (
	"context"
	"fmt"

	"baton/internal/check"
	"baton/internal/client"
)

// The checks each round runs: the groups slice 2c's packages register.
var waitCheckGroups = map[string]bool{"wait": true, "item": true, "link": true}

// waitChecks are the app's checks of waitCheckGroups.
func (s *soak) waitChecks() []check.Check {
	var out []check.Check
	for _, c := range s.app.Checks() {
		if waitCheckGroups[c.Group] {
			out = append(out, c)
		}
	}
	return out
}

// checkWaits runs the round's wait, item and link checks.
func (s *soak) checkWaits(ctx context.Context, q queryer) []error {
	if err := check.Run(ctx, q, s.waitChecks()); err != nil {
		return []error{fmt.Errorf("waits, items and links: %w", err)}
	}
	return nil
}

// otherTicket picks a pool ticket of t's workspace other than t.
func (s *soak) otherTicket(w *worker, t ticketRef) (ticketRef, bool) {
	for range 8 {
		o := s.pool[w.rng.IntN(len(s.pool))]
		if o.ws == t.ws && o.key != t.key {
			return o, true
		}
	}
	return ticketRef{}, false
}

// waitAdd adds a wait to a pool ticket: on another pool ticket, an actor of
// the cast, a role, or an outside event.
func (s *soak) waitAdd(ctx context.Context, w *worker, ses session) string {
	sl := w.slot
	t := s.pool[w.rng.IntN(len(s.pool))]
	w.next++
	body := map[string]any{"idempotency_key": fmt.Sprintf("w%d:wait:%d", w.id, w.next), "reason": "The soak waits."}
	switch w.rng.IntN(4) {
	case 0:
		o, ok := s.otherTicket(w, t)
		if !ok {
			return ""
		}
		body["kind"], body["target"] = "ticket", o.key
	case 1:
		body["kind"], body["target"] = "actor", s.members[w.rng.IntN(len(s.members))]
	case 2:
		body["kind"], body["target"] = "role", agentRoles[w.rng.IntN(len(agentRoles))]
	default:
		body["kind"] = "external"
		body["condition"] = map[string]any{"ref": fmt.Sprintf("run-%d", w.rng.IntN(1000)), "event": "run.completed", "status": "success"}
	}
	res, code := s.answerKeyed(ctx, ses.c, "wait.add", map[string]string{"key": t.key}, body)
	if code == "" {
		s.checked("wait.add")
		return code
	}
	s.want("wait.add", sl, code, res, "dependency_cycle", "ticket_closed", "too_many_waits", "not_member", "no_eligible_answerer",
		"invalid_reference")
	return code
}

// openWait is an open wait the soak acts on.
type openWait struct {
	ticket, id, kind, createdBy string
	ws, version                 int64
}

// pickOpenWait reads an open actor, role or external wait of the pool's.
func (s *soak) pickOpenWait(w *worker) (openWait, bool) {
	rows, err := s.app.Deps.Store.R.QueryContext(context.Background(), `SELECT k.key, t.number, x.workspace_id, x.id, x.kind, x.created_by, x.version
		FROM wait x JOIN ticket t ON t.workspace_id = x.workspace_id AND t.id = x.ticket_id JOIN workspace k ON k.id = x.workspace_id
		WHERE x.state = 'open' AND x.kind IN ('actor', 'role', 'external') ORDER BY x.created_at DESC LIMIT 20`)
	if err != nil {
		s.bad("reading open waits: %v", err)
		return openWait{}, false
	}
	defer rows.Close()
	var all []openWait
	for rows.Next() {
		var o openWait
		var key string
		var n int64
		if err := rows.Scan(&key, &n, &o.ws, &o.id, &o.kind, &o.createdBy, &o.version); err != nil {
			s.bad("reading open waits: %v", err)
			return openWait{}, false
		}
		o.ticket = fmt.Sprintf("%s-%d", key, n)
		all = append(all, o)
	}
	if len(all) == 0 {
		return openWait{}, false
	}
	return all[w.rng.IntN(len(all))], true
}

// waitClose closes an open actor, role or external wait: either party may
// close an actor or role wait, and only a person an external one.
func (s *soak) waitClose(ctx context.Context, w *worker, ses session) string {
	sl := w.slot
	o, ok := s.pickOpenWait(w)
	if !ok {
		return ""
	}
	res, code := s.answerKeyed(ctx, ses.c, "wait.close", map[string]string{"key": o.ticket, "id": o.id},
		map[string]any{"idempotency_key": fmt.Sprintf("w%d:close:%s:%d", w.id, o.id, w.rng.IntN(1<<30)), "expected_version": o.version,
			"reason": "The soak closes it."})
	if code == "" {
		s.checked("wait.close")
		return code
	}
	s.want("wait.close", sl, code, res, "not_wait_party", "version_conflict", "not_found", "ticket_closed")
	return code
}

// waitWithdraw withdraws an open wait, its adder's or another's (403
// not_raiser).
func (s *soak) waitWithdraw(ctx context.Context, w *worker, ses session) string {
	sl := w.slot
	o, ok := s.pickOpenWait(w)
	if !ok {
		return ""
	}
	key := fmt.Sprintf("w%d:withdraw:%s:%d", w.id, o.id, w.rng.IntN(1<<30))
	res, code := s.answerKeyed(ctx, ses.c, "wait.withdraw", map[string]string{"key": o.ticket, "id": o.id},
		map[string]any{"idempotency_key": key, "reason": "Added by mistake."})
	if code == "" {
		s.checked("wait.withdraw")
		return code
	}
	if code == "invalid_reference" {
		s.withdrawnMeanwhile(sl, o, key, res)
		return code
	}
	s.want("wait.withdraw", sl, code, res, "not_raiser", "version_conflict", "not_found")
	return code
}

// withdrawnMeanwhile checks a withdrawal's 422 invalid_reference, the
// answer for a wait no longer open. wait.withdraw sends no version, so
// when another writer closed the wait after it was read open (its party,
// a person cancelling it, another session of its adder, or its ticket's
// close), the rules find it closed. That writer's command, not this
// request's, must have taken it out of open: were it this request's own
// key, a retry would have run again instead of replaying its first answer.
func (s *soak) withdrawnMeanwhile(sl *slot, o openWait, key string, res *client.Response) {
	var state string
	var version int64
	if err := s.app.Deps.Store.R.QueryRowContext(context.Background(), "SELECT state, version FROM wait WHERE workspace_id = ? AND id = ?",
		o.ws, o.id).Scan(&state, &version); err != nil {
		s.bad("reading wait %s: %v", o.id, err)
		return
	}
	if state == "open" || version == o.version {
		s.want("wait.withdraw", sl, "invalid_reference", res, "not_raiser", "version_conflict", "not_found")
		return
	}
	var by string
	if err := s.app.Deps.Store.R.QueryRowContext(context.Background(), `SELECT idempotency_key FROM event
		WHERE workspace_id = ? AND object_type = 'wait' AND object_id = ? AND version_after = ?`, o.ws, o.id, o.version+1).Scan(&by); err != nil {
		s.bad("reading the event that closed wait %s from version %d: %v", o.id, o.version, err)
		return
	}
	if by == key {
		s.bad("wait.withdraw by %s: invalid_reference, though its own key %s closed wait %s: the retry ran again instead of replaying", sl.handle, key, o.id)
		return
	}
	s.checked("wait.withdraw: invalid_reference after another writer closed the wait")
}

// waitCancel is a person cancelling an open wait on the web; an agent is
// refused.
func (s *soak) waitCancel(ctx context.Context, w *worker, ses session) string {
	sl := w.slot
	o, ok := s.pickOpenWait(w)
	if !ok {
		return ""
	}
	res, code := s.answerKeyed(ctx, ses.c, "wait.cancel", map[string]string{"key": o.ticket, "id": o.id},
		map[string]any{"idempotency_key": fmt.Sprintf("w%d:cancel:%s:%d", w.id, o.id, w.rng.IntN(1<<30)), "expected_version": o.version,
			"reason": "Not needed after all."})
	if code == "" {
		s.checked("wait.cancel")
		return code
	}
	s.want("wait.cancel", sl, code, res, "version_conflict", "access_required", "human_only", "not_found")
	return code
}

// itemAdd adds an item to a pool ticket, for the sender or a role, some
// identical to one already open.
func (s *soak) itemAdd(ctx context.Context, w *worker, ses session) string {
	sl := w.slot
	t := s.pool[w.rng.IntN(len(s.pool))]
	w.next++
	owner := sl.handle
	if w.rng.IntN(3) == 0 {
		owner = "role:" + agentRoles[w.rng.IntN(len(agentRoles))]
	}
	text := fmt.Sprintf("Check case %d", w.rng.IntN(20))
	body := map[string]any{"idempotency_key": fmt.Sprintf("w%d:item:%d", w.id, w.next), "text": text, "owner": owner}
	if w.rng.IntN(2) == 0 {
		body["done_when"] = "The case passes on both engines."
	}
	res, code := s.answerKeyed(ctx, ses.c, "item.add", map[string]string{"key": t.key}, body)
	if code == "" {
		s.checked("item.add")
		return code
	}
	s.want("item.add", sl, code, res, "too_many_items", "ticket_closed", "not_member")
	return code
}

// itemUpdate ticks, drops or reopens an item of the pool's: its owner, a
// holder of its role or a person may, anyone else is refused.
func (s *soak) itemUpdate(ctx context.Context, w *worker, ses session) string {
	sl := w.slot
	rows, err := s.app.Deps.Store.R.QueryContext(context.Background(), `SELECT k.key, t.number, i.id, i.version, i.state FROM item i
		JOIN ticket t ON t.workspace_id = i.workspace_id AND t.id = i.ticket_id JOIN workspace k ON k.id = i.workspace_id
		ORDER BY i.created_at DESC LIMIT 20`)
	if err != nil {
		s.bad("reading items: %v", err)
		return ""
	}
	type it struct {
		ticket, id, state string
		version           int64
	}
	var all []it
	for rows.Next() {
		var x it
		var key string
		var n int64
		if err := rows.Scan(&key, &n, &x.id, &x.version, &x.state); err != nil {
			rows.Close()
			s.bad("reading items: %v", err)
			return ""
		}
		x.ticket = fmt.Sprintf("%s-%d", key, n)
		all = append(all, x)
	}
	rows.Close()
	if len(all) == 0 {
		return ""
	}
	x := all[w.rng.IntN(len(all))]
	body := map[string]any{"idempotency_key": fmt.Sprintf("w%d:tick:%s:%d", w.id, x.id, w.rng.IntN(1<<30)), "expected_version": x.version}
	switch w.rng.IntN(4) {
	case 0:
		body["state"] = "done"
	case 1:
		body["state"] = "done"
		body["fields"] = map[string]any{"confidence": "verified", "evidence": []any{map[string]any{"url": "https://ci.example.org/runs/1",
			"url_kind": "ci_run"}}}
	case 2:
		body["state"], body["reason"] = "dropped", "Not needed."
	default:
		body["state"] = "open"
	}
	res, code := s.answerKeyed(ctx, ses.c, "item.update", map[string]string{"key": x.ticket, "id": x.id}, body)
	if code == "" {
		s.checked("item.update")
		return code
	}
	s.want("item.update", sl, code, res, "not_item_owner", "version_conflict", "evidence_required", "ticket_closed",
		"required_fields_missing", "request_closed")
	return code
}

// linkAdd links two pool tickets, or sets one's parent: some close a loop.
func (s *soak) linkAdd(ctx context.Context, w *worker, ses session) string {
	sl := w.slot
	t := s.pool[w.rng.IntN(len(s.pool))]
	o, ok := s.otherTicket(w, t)
	if !ok {
		return ""
	}
	kinds := []string{"relates-to", "duplicates", "supersedes", "child-of", "blocked-by"}
	kind := kinds[w.rng.IntN(len(kinds))]
	w.next++
	res, code := s.answerKeyed(ctx, ses.c, "link.add", map[string]string{"key": t.key},
		map[string]any{"idempotency_key": fmt.Sprintf("w%d:link:%d", w.id, w.next), "kind": kind, "target": o.key})
	if code == "" {
		s.checked("link.add " + kind)
		return code
	}
	s.want("link.add", sl, code, res, "dependency_cycle", "too_many_links", "ticket_closed", "too_many_waits", "invalid_reference",
		"version_conflict")
	return code
}

// waitOp runs one of slice 2c's operations.
func (s *soak) waitOp(ctx context.Context, w *worker, ses session, op string) (string, bool) {
	switch op {
	case "wait.add":
		return s.waitAdd(ctx, w, ses), true
	case "wait.close":
		return s.waitClose(ctx, w, ses), true
	case "wait.withdraw":
		return s.waitWithdraw(ctx, w, ses), true
	case "wait.cancel":
		return s.waitCancel(ctx, w, ses), true
	case "item.add":
		return s.itemAdd(ctx, w, ses), true
	case "item.update":
		return s.itemUpdate(ctx, w, ses), true
	case "link.add":
		return s.linkAdd(ctx, w, ses), true
	}
	return "", false
}
