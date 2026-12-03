package focus

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	invariant "baton/internal/check"
	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/workflow"
)

// GroupFocus is the check group of the focus's checks.
const GroupFocus = "focus"

var (
	guardFocusValid = guard.Declare("focus_valid",
		"baton audit verify passes a stored focus that focus.Validate refuses")
	guardArcStateKnown = guard.Declare("arc_state_known",
		"baton audit verify passes an arc in a state its workspace's arc workflow does not have")
	guardFocusAfterApproval = guard.Declare("focus_after_approval",
		"baton audit verify passes a focus.changed with a place that no approval or reopen of its arc comes right before")
)

// Checks returns the focus's checks (arcs plan, section 3; R252), which
// baton audit verify and the worlds' Check run with every module's:
// replaying each workspace's focus.changed events rebuilds its focus row;
// every stored focus passes Validate but for warnings (focus_valid);
// every arc is in a state of its workspace's arc workflow
// (arc_state_known); and every focus.changed with a place follows its
// arc's approval or reopen at the seq before (focus_after_approval; R255).
func Checks() []invariant.Check {
	return []invariant.Check{
		{Name: "a focus row that its focus.changed events do not rebuild (focus replay)", Group: GroupFocus, Run: replayFocus},
		{Name: "a stored focus that focus.Validate refuses (focus_valid)", Group: GroupFocus, Run: focusValid},
		{Name: "an arc in a state its workspace's arc workflow does not have (arc_state_known)", Group: GroupFocus, Run: arcStatesKnown},
		{Name: "a focus.changed with a place that its arc's approval or reopen does not come right before (focus_after_approval)",
			Group: GroupFocus, Run: focusAfterApproval},
	}
}

// focusAfterApproval is focus_after_approval (R255, B1-G32): the event
// right before every focus.changed that carries a place, in its
// workspace's stream, is ticket.transitioned of the arc it names, moving
// out of the arcs approvers' state or out of a done state into an open
// one (ticket's arcPlace), or, at later, from an open state into a done
// or closed one (a finished arc's leave, R409), judged with the
// workspace's arc workflow. A
// state that workflow no longer has is left to arc_state_known, and a
// redacted event to the redaction's own record. A focus.changed with no
// place is focus.change's, and nothing is read from what comes before it.
func focusAfterApproval(ctx context.Context, q store.Queryer) error {
	if guardFocusAfterApproval.Off() {
		return nil
	}
	type placed struct {
		ws, seq              int64
		key, arc, at         string
		prevType, prevRaw    string
		redacted, prevHidden bool
	}
	var list []placed
	rows, err := q.QueryContext(ctx, `SELECT e.workspace_id, w.key, e.seq, e.payload, e.redacted, COALESCE(p.type, ''), COALESCE(p.payload, ''), COALESCE(p.redacted, 0)
		FROM event e JOIN workspace w ON w.id = e.workspace_id LEFT JOIN event p ON p.workspace_id = e.workspace_id AND p.seq = e.seq - 1
		WHERE e.type = ? ORDER BY e.workspace_id, e.seq`, EventChanged)
	if err != nil {
		return err
	}
	var bad violations
	for rows.Next() {
		var r placed
		var raw string
		var redacted, prevRedacted int64
		if err := rows.Scan(&r.ws, &r.key, &r.seq, &raw, &redacted, &r.prevType, &r.prevRaw, &prevRedacted); err != nil {
			rows.Close()
			return err
		}
		if redacted != 0 {
			continue
		}
		var p ChangedPayload
		if json.Unmarshal([]byte(raw), &p) != nil || p.Place == "" && p.Arc == "" {
			continue // the focus replay reports a payload that does not decode
		}
		r.arc, r.at, r.prevHidden = p.Arc, p.Place, prevRedacted != 0
		list = append(list, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	configs := map[int64]*workflow.Config{}
	for _, r := range list {
		if r.prevHidden {
			continue
		}
		var move struct{ Key, From, To string }
		if r.prevType != "ticket.transitioned" || json.Unmarshal([]byte(r.prevRaw), &move) != nil || r.arc == "" || move.Key != r.arc {
			bad.add("%s: focus.changed at seq %d places %q at %q, and the event before it is %s, not that arc's move",
				r.key, r.seq, r.arc, r.at, r.prevType)
			continue
		}
		cfg := configs[r.ws]
		if cfg == nil {
			if cfg, err = config(ctx, q, r.ws); err != nil {
				return err
			}
			configs[r.ws] = cfg
		}
		arcs := cfg.ForType(cfg.ArcType())
		from, okFrom := arcs.StateByName(move.From)
		to, okTo := arcs.StateByName(move.To)
		if !okFrom || !okTo {
			continue
		}
		open := to.Category != workflow.CategoryDone && to.Category != workflow.CategoryClosed
		wasOpen := from.Category != workflow.CategoryDone && from.Category != workflow.CategoryClosed
		finished := !open && wasOpen && r.at == SectionLater
		if !finished && (!open || from.Approvers != workflow.ApproversArcs && from.Category != workflow.CategoryDone) {
			bad.add("%s: focus.changed at seq %d places %s at %q after its move from %s to %s, which is neither its plan's approval, a reopen nor its finish",
				r.key, r.seq, r.arc, r.at, move.From, move.To)
		}
	}
	return bad.err()
}

// violations collects at most 20 violations.
type violations struct{ errs []error }

func (v *violations) add(format string, args ...any) {
	if len(v.errs) < 20 {
		v.errs = append(v.errs, fmt.Errorf(format, args...))
	}
}

func (v *violations) err() error { return errors.Join(v.errs...) }

// replayFocus: each workspace's focus.changed events, in sequence order,
// write versions 1, 2, 3 and so on, each applied to the version before it
// (Apply) or carrying the whole body (Decode); the last one's focus, its
// version and its proposal are the focus row's, byte for byte. A row with
// no events, or events with no row, is a violation. A workspace with a
// redacted focus.changed is left to the redaction's own record.
func replayFocus(ctx context.Context, q store.Queryer) error {
	type rebuilt struct {
		key      string
		f        Focus
		version  int64
		proposal string
		broken   bool
	}
	var bad violations
	got := map[int64]*rebuilt{}
	rows, err := q.QueryContext(ctx, `SELECT e.workspace_id, w.key, e.seq, e.payload, e.redacted FROM event e JOIN workspace w ON w.id = e.workspace_id
		WHERE e.type = ? ORDER BY e.workspace_id, e.seq`, EventChanged)
	if err != nil {
		return err
	}
	for rows.Next() {
		var ws, seq, redacted int64
		var key, payload string
		if err := rows.Scan(&ws, &key, &seq, &payload, &redacted); err != nil {
			rows.Close()
			return err
		}
		r := got[ws]
		if r == nil {
			r = &rebuilt{key: key}
			got[ws] = r
		}
		if r.broken {
			continue
		}
		if redacted != 0 {
			r.broken = true
			continue
		}
		var p ChangedPayload
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			bad.add("%s: focus.changed at seq %d: %v", key, seq, err)
			r.broken = true
			continue
		}
		if p.Version != r.version+1 {
			bad.add("%s: focus.changed at seq %d writes version %d after version %d", key, seq, p.Version, r.version)
			r.broken = true
			continue
		}
		var f Focus
		if len(p.Body) > 0 {
			f, err = Decode(p.Body, p.Version)
		} else {
			f, err = Apply(r.f, p.Changes)
		}
		if err != nil {
			bad.add("%s: focus.changed at seq %d does not apply to version %d: %v", key, seq, r.version, err)
			r.broken = true
			continue
		}
		r.f, r.version, r.proposal = f, p.Version, p.Proposal
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	rows, err = q.QueryContext(ctx, `SELECT f.workspace_id, COALESCE(w.key, ''), f.body, f.version, f.proposal FROM focus f
		LEFT JOIN workspace w ON w.id = f.workspace_id ORDER BY f.workspace_id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var ws, version int64
		var key, body, proposal string
		if err := rows.Scan(&ws, &key, &body, &version, &proposal); err != nil {
			return err
		}
		r := got[ws]
		delete(got, ws)
		switch {
		case r == nil:
			bad.add("%s: a focus row at version %d that no focus.changed wrote", key, version)
		case r.broken:
		case r.version != version || string(Encode(r.f)) != body || r.proposal != proposal:
			bad.add("%s: the focus.changed events rebuild version %d, %s, proposal %q; the row holds version %d, %s, proposal %q",
				key, r.version, Encode(r.f), r.proposal, version, body, proposal)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, r := range got {
		if !r.broken {
			bad.add("%s: focus.changed events write version %d and there is no focus row", r.key, r.version)
		}
	}
	return bad.err()
}

// focusValid is focus_valid: every stored focus, read with its
// workspace's capacity as focus.change reads it, passes Validate but for
// its warnings.
func focusValid(ctx context.Context, q store.Queryer) error {
	if guardFocusValid.Off() {
		return nil
	}
	type row struct {
		ws, version int64
		key, body   string
	}
	var list []row
	rows, err := q.QueryContext(ctx, `SELECT f.workspace_id, w.key, f.body, f.version FROM focus f JOIN workspace w ON w.id = f.workspace_id
		ORDER BY w.key`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.ws, &r.key, &r.body, &r.version); err != nil {
			rows.Close()
			return err
		}
		list = append(list, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var bad violations
	for _, r := range list {
		f, err := Decode([]byte(r.body), r.version)
		if err != nil {
			bad.add("%s: the focus row's body does not decode: %v", r.key, err)
			continue
		}
		cfg, err := config(ctx, q, r.ws)
		if err != nil {
			return err
		}
		f.Capacity = cfg.ClaimLimits().Workspace
		arcs, err := refs(ctx, q, r.ws, r.key, cfg, named(f))
		if err != nil {
			return err
		}
		// What other writes cause is a warning, and left out (R255).
		problems, warnings := Validate(f, arcs)
		problems, _ = Carried(f, f, f.Capacity, problems, warnings)
		for _, p := range problems {
			bad.add("%s: focus version %d: %s at %s: %s", r.key, r.version, p.Code, p.Field, p.Detail)
		}
	}
	return bad.err()
}

// arcStatesKnown is arc_state_known: every arc is in a state of its
// workspace's arc workflow. ticket_state_known judges every other ticket
// against the config's workflow.
func arcStatesKnown(ctx context.Context, q store.Queryer) error {
	if guardArcStateKnown.Off() {
		return nil
	}
	rows, err := q.QueryContext(ctx, `SELECT w.key, w.config, t.number, t.type, t.state FROM ticket t JOIN workspace w ON w.id = t.workspace_id
		ORDER BY w.key, t.number`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var bad violations
	configs := map[string]*workflow.Config{}
	for rows.Next() {
		var key, raw, typ, state string
		var number int64
		if err := rows.Scan(&key, &raw, &number, &typ, &state); err != nil {
			return err
		}
		cfg := configs[key]
		if cfg == nil {
			cfg = &workflow.Config{}
			if json.Unmarshal([]byte(raw), cfg) != nil {
				continue // the config replay reports a config that does not decode
			}
			configs[key] = cfg
		}
		if typ != cfg.ArcType() {
			continue
		}
		if _, ok := cfg.ForType(typ).StateByName(state); !ok {
			bad.add("%s-%d is an arc in %q, which the workspace's arc workflow does not have", key, number, state)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return bad.err()
}
