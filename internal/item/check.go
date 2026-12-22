package item

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"

	"baton/internal/api"
	"baton/internal/check"
	"baton/internal/store"
	"baton/internal/workflow"
)

// CheckGroup is the group of the item rows-against-events checks.
const CheckGroup = "item"

// Checks returns the item checks (slice 2c plan, section 3): every item
// event names an item of its workspace; every item has exactly one
// item.added; no done or closed ticket has an open item (F1); and
// replaying each workspace's item events rebuilds every item row.
func Checks() []check.Check {
	return []check.Check{
		check.CountZero("an item event naming no item of its workspace", CheckGroup,
			`SELECT COUNT(*) FROM event e WHERE e.object_type = 'item' AND NOT EXISTS (SELECT 1 FROM item i
			 WHERE i.workspace_id = e.workspace_id AND i.id = e.object_id)`),
		check.CountZero("an item without exactly one item.added", CheckGroup,
			`SELECT COUNT(*) FROM item i WHERE (SELECT COUNT(*) FROM event e WHERE e.workspace_id = i.workspace_id
			 AND e.object_id = i.id AND e.type || '' = 'item.added') <> 1`),
		{Name: "an open item on a done or closed ticket (F1)", Group: CheckGroup, Run: openOnClosed},
		{Name: "an item row that its events do not rebuild", Group: CheckGroup, Run: Replay},
	}
}

// openOnClosed finds open items on tickets in a done or closed state, by
// each workspace's config.
func openOnClosed(ctx context.Context, q store.Queryer) error {
	cfgs := map[int64]*workflow.Config{}
	rows, err := q.QueryContext(ctx, "SELECT id, config FROM workspace")
	if err != nil {
		return err
	}
	for rows.Next() {
		var id int64
		var raw string
		if err := rows.Scan(&id, &raw); err != nil {
			rows.Close()
			return err
		}
		var c workflow.Config
		if err := json.Unmarshal([]byte(raw), &c); err != nil {
			rows.Close()
			return fmt.Errorf("workspace %d: config: %w", id, err)
		}
		cfgs[id] = &c
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	open, err := q.QueryContext(ctx, `SELECT i.id, i.workspace_id, t.type, t.state FROM item i
		JOIN ticket t ON t.workspace_id = i.workspace_id AND t.id = i.ticket_id WHERE i.state = 'open'`)
	if err != nil {
		return err
	}
	defer open.Close()
	var bad []string
	for open.Next() {
		var id, typ, state string
		var ws int64
		if err := open.Scan(&id, &ws, &typ, &state); err != nil {
			return err
		}
		// An arc's state is judged by the arc workflow (R222).
		if c := cfgs[ws]; c != nil {
			if ft := c.ForType(typ); !ft.IsOpen(state) {
				if _, ok := ft.StateByName(state); ok {
					bad = append(bad, id)
				}
			}
		}
	}
	if err := open.Err(); err != nil {
		return err
	}
	if len(bad) > 0 {
		sort.Strings(bad)
		return fmt.Errorf("%d found, such as %s", len(bad), bad[0])
	}
	return nil
}

// want is an item as its events rebuild it.
type want struct {
	TicketID, Text, State, Owner, DoneWhen, Confidence, DropReason string
	SourceItem, Detail                                             string
	Evidence                                                       string
	// MovedFrom and MovedSeq are a merge's mark: the ticket it moved the
	// item from and its sequence, cleared by the unmerge's return.
	MovedFrom                                                      string
	Position, CreatedSeq, TouchedSeq, ClosedSeq, MovedSeq, Version int64
}

// Replay rebuilds every item from its workspace's item events, in
// sequence order, and compares each with its row. A close's drop counts
// the move as its closed_seq, which its item.updated names as a reason
// "ticket done" or "ticket closed"; the row says which move by its own
// closed_seq, so the replay takes it from the row there.
func Replay(ctx context.Context, q store.Queryer) error {
	wants := map[string]*want{}
	var errs []error
	bad := func(id, format string, args ...any) {
		if len(errs) < 20 {
			errs = append(errs, fmt.Errorf("item %s: %s", id, fmt.Sprintf(format, args...)))
		}
	}
	rows, err := q.QueryContext(ctx, `SELECT seq, type, object_id, version_after, ticket_ids, payload, redacted
		FROM event WHERE object_type = 'item' ORDER BY workspace_id, seq`)
	if err != nil {
		return err
	}
	closeDrops := map[string]bool{}
	// redactedAdd names each item whose item.added carries the marker
	// alone: its later events cannot be replayed onto it, and the
	// redaction's record answers for it.
	redactedAdd := map[string]bool{}
	for rows.Next() {
		var seq, version, redacted int64
		var typ, id, ids, payload string
		if err := rows.Scan(&seq, &typ, &id, &version, &ids, &payload, &redacted); err != nil {
			rows.Close()
			return err
		}
		if redacted == 1 {
			if typ == EventAdded {
				redactedAdd[id] = true
			} else if w := wants[id]; w != nil {
				// A redaction rewrites the payload alone: the event keeps
				// its place in the item's versions, and the item's next
				// event follows it.
				if version != w.Version+1 {
					bad(id, "%s at seq %d has version_after %d after version %d", typ, seq, version, w.Version)
				}
				w.Version = version
			}
			continue
		}
		var tickets []string
		_ = json.Unmarshal([]byte(ids), &tickets)
		switch typ {
		case EventAdded:
			var p addedPayload
			if err := json.Unmarshal([]byte(payload), &p); err != nil || len(tickets) != 1 {
				bad(id, "item.added at seq %d is malformed", seq)
				continue
			}
			ev, _ := json.Marshal(evidenceValues(p.Evidence))
			wants[id] = &want{TicketID: tickets[0], Text: p.Text, State: api.ItemOpen, Owner: p.Owner, DoneWhen: p.DoneWhen,
				Confidence: p.Confidence, Evidence: string(ev), SourceItem: p.SourceItem, Detail: p.Detail, Position: p.Position, CreatedSeq: seq,
				TouchedSeq: seq, Version: version}
		case EventMoved:
			// A merge's move, or the unmerge's return: the item's ticket as
			// it now stands; its touched_seq stays (find-step plan,
			// section 5).
			w := wants[id]
			if w == nil {
				if !redactedAdd[id] {
					bad(id, "item.moved at seq %d before item.added", seq)
				}
				continue
			}
			var p movedPayload
			if err := json.Unmarshal([]byte(payload), &p); err != nil || p.Ticket == "" || len(tickets) == 0 {
				bad(id, "item.moved at seq %d is malformed", seq)
				continue
			}
			if version != w.Version+1 {
				bad(id, "item.moved at seq %d has version_after %d after version %d", seq, version, w.Version)
			}
			// ticket_ids names the ticket it is now on first, then the one
			// it moved from, which a merge's move marks with its sequence.
			w.TicketID, w.Version = tickets[0], version
			switch {
			case p.CarriedSeq > 0:
				// A carry keeps the mark an earlier merge gave it (R438).
				if w.MovedSeq == 0 || w.MovedSeq != p.MovedSeq {
					bad(id, "item.moved at seq %d carries an item marked %d as one marked %d", seq, w.MovedSeq, p.MovedSeq)
				}
			case p.MovedSeq > 0 && len(tickets) > 1:
				w.MovedFrom, w.MovedSeq = tickets[1], p.MovedSeq
			default:
				w.MovedFrom, w.MovedSeq = "", 0
			}
		case EventUpdated:
			w := wants[id]
			if w == nil {
				if !redactedAdd[id] {
					bad(id, "item.updated at seq %d before item.added", seq)
				}
				continue
			}
			var p updatedPayload
			if err := json.Unmarshal([]byte(payload), &p); err != nil {
				bad(id, "item.updated at seq %d: %v", seq, err)
				continue
			}
			if version != w.Version+1 {
				bad(id, "item.updated at seq %d has version_after %d after version %d", seq, version, w.Version)
			}
			for k, v := range p.Set {
				s, _ := v.(string)
				switch k {
				case "state":
					w.State = s
					switch {
					case s == api.ItemOpen:
						w.ClosedSeq = 0
						delete(closeDrops, id)
					case p.Reason == ReasonTicketDone || p.Reason == ReasonTicketClosed:
						w.ClosedSeq = -1
						closeDrops[id] = true
					default:
						w.ClosedSeq = seq
						delete(closeDrops, id)
					}
				case "text":
					w.Text = s
				case "owner":
					w.Owner = s
				case "done_when":
					w.DoneWhen = s
				case "detail":
					w.Detail = s
				case "confidence":
					w.Confidence = s
				case "drop_reason":
					w.DropReason = s
				case "position":
					f, _ := v.(float64)
					w.Position = int64(f)
				case "evidence":
					b, _ := json.Marshal(v)
					var refs []api.EvidenceRef
					_ = json.Unmarshal(b, &refs)
					ev, _ := json.Marshal(evidenceValues(refs))
					w.Evidence = string(ev)
				}
			}
			w.Version, w.TouchedSeq = version, seq
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	got, err := q.QueryContext(ctx, `SELECT id, ticket_id, text, state, COALESCE(owner, ''), COALESCE(done_when, ''), COALESCE(confidence, ''),
		COALESCE(drop_reason, ''), COALESCE(source_item, ''), COALESCE(detail, ''), evidence, COALESCE(moved_from, ''), position, created_seq, touched_seq,
		COALESCE(closed_seq, 0), COALESCE(moved_seq, 0), version FROM item`)
	if err != nil {
		return err
	}
	defer got.Close()
	byID := map[string]*want{}
	var ids []string
	for got.Next() {
		var id string
		r := &want{}
		if err := got.Scan(&id, &r.TicketID, &r.Text, &r.State, &r.Owner, &r.DoneWhen, &r.Confidence, &r.DropReason, &r.SourceItem, &r.Detail, &r.Evidence,
			&r.MovedFrom, &r.Position, &r.CreatedSeq, &r.TouchedSeq, &r.ClosedSeq, &r.MovedSeq, &r.Version); err != nil {
			return err
		}
		var refs []api.EvidenceRef
		_ = json.Unmarshal([]byte(r.Evidence), &refs)
		ev, _ := json.Marshal(evidenceValues(refs))
		r.Evidence = string(ev)
		byID[id] = r
		ids = append(ids, id)
	}
	if err := got.Err(); err != nil {
		return err
	}
	sort.Strings(ids)
	redactedObjs, err := check.RedactedObjects(ctx, q)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if redactedObjs[id] {
			continue
		}
		r, w := byID[id], wants[id]
		if w == nil {
			bad(id, "no events rebuild it")
			continue
		}
		if closeDrops[id] {
			// A close's drop: its closed_seq is the move's.
			if r.ClosedSeq <= 0 {
				bad(id, "dropped by a ticket's close, but its closed_seq is %d", r.ClosedSeq)
			}
			w.ClosedSeq = r.ClosedSeq
		}
		if !reflect.DeepEqual(*r, *w) {
			bad(id, "the row is %+v; its events say %+v", *r, *w)
		}
	}
	return errors.Join(errs...)
}
