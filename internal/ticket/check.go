package ticket

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"

	"baton/internal/check"
	"baton/internal/store"
)

// CheckGroup is the group of the ticket rows-against-events checks.
const CheckGroup = "ticket"

// Checks returns the ticket rows-against-events checks (plan section 12):
// every ticket has one ticket.created; every ticket event names a ticket of
// its workspace; and replaying each workspace's ticket events rebuilds
// every ticket row, its labels and its assignees exactly.
func Checks() []check.Check {
	return []check.Check{
		check.CountZero("a ticket without exactly one ticket.created", CheckGroup,
			`SELECT COUNT(*) FROM ticket t WHERE (SELECT COUNT(*) FROM event e WHERE e.workspace_id = t.workspace_id
			 AND e.object_id = t.id AND e.type || '' = 'ticket.created') <> 1`),
		check.CountZero("a ticket event naming no ticket of its workspace", CheckGroup,
			`SELECT COUNT(*) FROM event e WHERE e.object_type = 'ticket' AND NOT EXISTS (SELECT 1 FROM ticket t
			 WHERE t.workspace_id = e.workspace_id AND t.id = e.object_id)`),
		check.CountZero("a workspace whose next ticket number is not past its tickets", CheckGroup,
			`SELECT COUNT(*) FROM workspace w WHERE w.next_ticket_no <= (SELECT COALESCE(MAX(t.number), 0) FROM ticket t
			 WHERE t.workspace_id = w.id)`),
		{Name: "a ticket row that its events do not rebuild", Group: CheckGroup, Run: Replay},
		// Slice 2a: one summary per ticket, rebuilt by its events from the
		// empty version-1 baseline (slice 2a plan, section 3).
		check.CountZero("a ticket without exactly one summary", CheckGroup,
			`SELECT COUNT(*) FROM ticket t WHERE (SELECT COUNT(*) FROM summary s WHERE s.workspace_id = t.workspace_id
			 AND s.ticket_id = t.id) <> 1`),
		check.CountZero("a summary event naming no ticket of its workspace", CheckGroup,
			`SELECT COUNT(*) FROM event e WHERE e.object_type = 'summary' AND NOT EXISTS (SELECT 1 FROM ticket t
			 WHERE t.workspace_id = e.workspace_id AND t.id = 't_' || substr(e.object_id, 4) AND e.object_id = 'sm_' || substr(t.id, 3))`),
		{Name: "a summary row that its events do not rebuild", Group: CheckGroup, Run: ReplaySummaries},
	}
}

// expected is a ticket as its events rebuild it.
type expected struct {
	ws                       int64
	number                   int64
	title, typ, priority     string
	state                    string
	fields                   map[string]any
	labels                   []string
	assignees                []string // actor ids, sorted
	version, updatedSeq      int64
	stateEnteredAt, createAt int64
	stateEnteredSeq          int64
	// selfReviewedSeq is the move a person confirmed past review_by_other,
	// until a move passes on a READY review (selfReviewedSeq).
	selfReviewedSeq int64
	// parent is the parent's key, as the events name it.
	parent string
}

// Replay rebuilds every ticket from its workspace's ticket events, in
// sequence order, and compares each with its row, labels and assignees.
func Replay(ctx context.Context, q store.Queryer) error {
	want := map[string]*expected{}
	// keyOf names each ticket's id by its workspace and key, for a parent
	// the events name by key. It is read from the rows, whose workspace
	// and number the replay compares with the events: a redacted
	// ticket.created carries the marker alone, and its ticket stays a
	// parent by its key.
	type keyed struct {
		ws  int64
		key string
	}
	keyOf := map[keyed]string{}
	krows, err := q.QueryContext(ctx, `SELECT t.id, t.workspace_id, w.key, t.number FROM ticket t JOIN workspace w ON w.id = t.workspace_id`)
	if err != nil {
		return err
	}
	for krows.Next() {
		var id, wsKey string
		var ws, number int64
		if err := krows.Scan(&id, &ws, &wsKey, &number); err != nil {
			krows.Close()
			return err
		}
		keyOf[keyed{ws, wsKey + "-" + strconv.FormatInt(number, 10)}] = id
	}
	krows.Close()
	if err := krows.Err(); err != nil {
		return err
	}
	var errs []error
	bad := func(id string, format string, args ...any) {
		if len(errs) < 20 {
			errs = append(errs, fmt.Errorf("ticket %s: %s", id, fmt.Sprintf(format, args...)))
		}
	}
	// across names each ticket whose state a redacted event may have
	// moved: the event's payload is the marker alone, so the ticket's
	// next move's from is taken as its state (BAT-149).
	across := map[string]bool{}
	rows, err := q.QueryContext(ctx, `SELECT workspace_id, seq, at, type, object_id, version_after, payload, redacted FROM event
		WHERE object_type = 'ticket' ORDER BY workspace_id, seq`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var ws, seq, at, version, redacted int64
		var typ, id, payload string
		if err := rows.Scan(&ws, &seq, &at, &typ, &id, &version, &payload, &redacted); err != nil {
			rows.Close()
			return err
		}
		e := want[id]
		switch {
		case redacted == 1 && (typ == EventCreated || typ == EventUpdated || typ == EventTransitioned || typ == EventStateRemapped):
			// A redacted event has its version checked and taken, its
			// payload unread; a redacted ticket's row is the redaction's
			// record's and is not compared (below).
			if typ == EventCreated {
				if e != nil {
					bad(id, "a second ticket.created at seq %d", seq)
				}
				e = &expected{ws: ws, fields: map[string]any{}}
				want[id] = e
			} else if e == nil {
				bad(id, "%s at seq %d before ticket.created", typ, seq)
				continue
			}
			if typ != EventUpdated {
				across[id] = true
			}
		case typ == EventCreated:
			var p createdPayload
			if err := json.Unmarshal([]byte(payload), &p); err != nil {
				bad(id, "ticket.created at seq %d: %v", seq, err)
				continue
			}
			if e != nil {
				bad(id, "a second ticket.created at seq %d", seq)
			}
			e = &expected{ws: ws, number: p.Number, title: p.Title, typ: p.Type, priority: p.Priority, state: p.State,
				fields: p.Fields, labels: normLabels(p.Labels), stateEnteredAt: at, createAt: at, stateEnteredSeq: seq, parent: p.Parent}
			if e.fields == nil {
				e.fields = map[string]any{}
			}
			for _, a := range p.Assignees {
				e.assignees = append(e.assignees, a.ID)
			}
			want[id] = e
		case typ == EventUpdated:
			if e == nil {
				bad(id, "ticket.updated at seq %d before ticket.created", seq)
				continue
			}
			var p updatedPayload
			if err := json.Unmarshal([]byte(payload), &p); err != nil {
				bad(id, "ticket.updated at seq %d: %v", seq, err)
				continue
			}
			if err := applyUpdate(e, p.Set); err != nil {
				bad(id, "ticket.updated at seq %d: %v", seq, err)
			}
		case typ == EventTransitioned:
			if e == nil {
				bad(id, "ticket.transitioned at seq %d before ticket.created", seq)
				continue
			}
			var p transitionedPayload
			if err := json.Unmarshal([]byte(payload), &p); err != nil {
				bad(id, "ticket.transitioned at seq %d: %v", seq, err)
				continue
			}
			if p.From != e.state && !across[id] {
				bad(id, "ticket.transitioned at seq %d moves from %s, but the ticket was in %s", seq, p.From, e.state)
			}
			delete(across, id)
			e.state, e.stateEnteredAt, e.stateEnteredSeq = p.To, at, seq
			e.selfReviewedSeq = selfReviewedSeq(&p, e.selfReviewedSeq, seq)
			mergeFields(e.fields, p.Fields)
			for _, a := range p.Unassigned {
				e.assignees = slices.DeleteFunc(e.assignees, func(id string) bool { return id == a.ID })
			}
		case typ == EventStateRemapped:
			// A remap changes the state and keeps when it was entered
			// (slice 2d plan, ruling 7).
			if e == nil {
				bad(id, "ticket.state_remapped at seq %d before ticket.created", seq)
				continue
			}
			var p stateRemappedPayload
			if err := json.Unmarshal([]byte(payload), &p); err != nil {
				bad(id, "ticket.state_remapped at seq %d: %v", seq, err)
				continue
			}
			if p.From != e.state && !across[id] {
				bad(id, "ticket.state_remapped at seq %d moves from %s, but the ticket was in %s", seq, p.From, e.state)
			}
			delete(across, id)
			e.state = p.To
		default:
			continue
		}
		if e == nil {
			continue
		}
		if e.ws != ws {
			bad(id, "an event at seq %d in workspace %d, but the ticket is in %d", seq, ws, e.ws)
		}
		if version != e.version+1 {
			bad(id, "%s at seq %d has version_after %d after version %d", typ, seq, version, e.version)
		}
		e.version, e.updatedSeq = version, seq
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	// A ticket's updated_seq is the last event naming it in ticket_ids:
	// its own, its summary's and its entries' (slice 2a plan, section 3).
	naming, err := lastNaming(ctx, q)
	if err != nil {
		return err
	}
	for id, seq := range naming {
		if e := want[id]; e != nil && seq > e.updatedSeq && !guardEntriesBump.Off() {
			e.updatedSeq = seq
		}
	}
	tickets, err := q.QueryContext(ctx, "SELECT "+rowColumns+" FROM ticket t")
	if err != nil {
		return err
	}
	got := map[string]*row{}
	for tickets.Next() {
		r, err := scanRow(tickets)
		if err != nil {
			tickets.Close()
			return err
		}
		got[r.ID] = r
	}
	tickets.Close()
	if err := tickets.Err(); err != nil {
		return err
	}
	labels, err := pairs(ctx, q, "SELECT ticket_id, label FROM ticket_label")
	if err != nil {
		return err
	}
	assignees, err := pairs(ctx, q, "SELECT ticket_id, actor_id FROM ticket_assignee")
	if err != nil {
		return err
	}
	redactedObjs, err := check.RedactedObjects(ctx, q)
	if err != nil {
		return err
	}
	ids := sortedKeys(got)
	for _, id := range ids {
		if redactedObjs[id] {
			continue
		}
		r, e := got[id], want[id]
		if e == nil {
			bad(id, "no events rebuild it")
			continue
		}
		diffs := []string{}
		cmp := func(name string, a, b any) {
			if !reflect.DeepEqual(a, b) {
				diffs = append(diffs, fmt.Sprintf("%s is %v, its events say %v", name, a, b))
			}
		}
		cmp("workspace", r.WS, e.ws)
		cmp("number", r.Number, e.number)
		cmp("title", r.Title, e.title)
		cmp("type", r.Type, e.typ)
		cmp("priority", r.Priority, e.priority)
		cmp("state", r.State, e.state)
		cmp("state_entered_at", r.StateEnteredAt, e.stateEnteredAt)
		cmp("state_entered_seq", r.StateEnteredSeq, e.stateEnteredSeq)
		cmp("self_reviewed_seq", r.SelfReviewedSeq, e.selfReviewedSeq)
		cmp("version", r.Version, e.version)
		cmp("updated_seq", r.UpdatedSeq, e.updatedSeq)
		cmp("created_at", r.CreatedAt, e.createAt)
		parent := ""
		if e.parent != "" {
			parent = keyOf[keyed{e.ws, e.parent}]
		}
		cmp("parent", r.ParentID, parent)
		cmp("labels", nonNil(sorted(labels[id])), nonNil(sorted(e.labels)))
		cmp("assignees", nonNil(sorted(assignees[id])), nonNil(sorted(e.assignees)))
		if !sameValue(r.Fields, e.fields) {
			diffs = append(diffs, fmt.Sprintf("fields are %v, its events say %v", r.Fields, e.fields))
		}
		if len(diffs) > 0 {
			bad(id, "%s", strings.Join(diffs, "; "))
		}
	}
	return errors.Join(errs...)
}

// applyUpdate applies a ticket.updated payload's set to e.
func applyUpdate(e *expected, set map[string]any) error {
	for attr, v := range set {
		switch attr {
		case "title", "type", "priority":
			s, ok := v.(string)
			if !ok {
				return fmt.Errorf("%s is not text", attr)
			}
			switch attr {
			case "title":
				e.title = s
			case "type":
				e.typ = s
			case "priority":
				e.priority = s
			}
		case "labels":
			list, ok := v.([]any)
			if !ok {
				return errors.New("labels is not a list")
			}
			e.labels = nil
			for _, l := range list {
				s, _ := l.(string)
				e.labels = append(e.labels, s)
			}
		case "assignees":
			list, ok := v.([]any)
			if !ok {
				return errors.New("assignees is not a list")
			}
			e.assignees = nil
			for _, a := range list {
				m, _ := a.(map[string]any)
				id, _ := m["id"].(string)
				e.assignees = append(e.assignees, id)
			}
		case "fields":
			m, ok := v.(map[string]any)
			if !ok {
				return errors.New("fields is not an object")
			}
			mergeFields(e.fields, m)
		case "parent":
			if v == nil {
				e.parent = ""
				continue
			}
			s, ok := v.(string)
			if !ok {
				return errors.New("parent is not a key")
			}
			e.parent = s
		case "signals":
			// The signals column is not among the rows this check rebuilds;
			// the find step's derived rows have their own (similar_consistent).
			if _, ok := v.(map[string]any); !ok && v != nil {
				return errors.New("signals is not an object")
			}
		default:
			return fmt.Errorf("unknown attribute %q", attr)
		}
	}
	return nil
}

// mergeFields sets each field in set on fields; null clears one.
func mergeFields(fields, set map[string]any) {
	for k, v := range set {
		if v == nil {
			delete(fields, k)
		} else {
			fields[k] = v
		}
	}
}

func pairs(ctx context.Context, q store.Queryer, query string) (map[string][]string, error) {
	rows, err := q.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var id, v string
		if err := rows.Scan(&id, &v); err != nil {
			return nil, err
		}
		out[id] = append(out[id], v)
	}
	return out, rows.Err()
}

func sorted(s []string) []string {
	out := append([]string(nil), s...)
	sort.Strings(out)
	return out
}

// lastNaming returns, for each ticket id, the sequence number of the last
// event whose ticket_ids names it, other than a claim's events, pick-up's
// events, ticket.unblocked, ticket.sent_back and redaction.applied: a
// claim's take, renewals and end, and pick-up's told, passed and taken,
// name the ticket for their audience and stream, a send-back's notice names
// the arc beside its move, and a redaction names the tickets that show what
// it took out, but none is work on the ticket, so they leave its
// updated_seq. ticket_ids is a JSON list, parsed here, so the same code
// reads it on both engines.
func lastNaming(ctx context.Context, q store.Queryer) (map[string]int64, error) {
	rows, err := q.QueryContext(ctx, `SELECT seq, ticket_ids FROM event WHERE ticket_ids <> '[]'
		AND type NOT LIKE 'claim.%' AND type NOT LIKE 'pickup.%' AND type <> 'ticket.unblocked' AND type <> 'ticket.sent_back'
		AND type <> 'redaction.applied' ORDER BY workspace_id, seq`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var seq int64
		var ids string
		if err := rows.Scan(&seq, &ids); err != nil {
			return nil, err
		}
		var list []string
		if err := json.Unmarshal([]byte(ids), &list); err != nil {
			return nil, fmt.Errorf("event %d: ticket_ids: %w", seq, err)
		}
		for _, id := range list {
			if seq > out[id] {
				out[id] = seq
			}
		}
	}
	return out, rows.Err()
}

// wantSummary is a summary as its events rebuild it.
type wantSummary struct {
	goal, status, conf, nextStep, notes string
	evidence                            []any
	version, editedSeq, editedAt        int64
	editedBy                            string
}

func (w *wantSummary) apply(set map[string]any) error {
	for k, v := range set {
		str, _ := v.(string)
		switch k {
		case "goal":
			w.goal = str
		case "status":
			w.status = str
		case "status_confidence":
			w.conf = str
		case "status_evidence":
			list, ok := v.([]any)
			if !ok && v != nil {
				return errors.New("status_evidence is not a list")
			}
			w.evidence = list
		case "next_step":
			w.nextStep = str
		case "notes":
			w.notes = str
		default:
			return fmt.Errorf("unknown summary field %q", k)
		}
	}
	return nil
}

// ReplaySummaries rebuilds every ticket's summary from the empty version-1
// baseline (migration 05002's, or the create's): the summary a
// ticket.created carries, then each summary.updated, in sequence order; and
// compares each with its row.
func ReplaySummaries(ctx context.Context, q store.Queryer) error {
	want := map[string]*wantSummary{}
	var errs []error
	bad := func(id string, format string, args ...any) {
		if len(errs) < 20 {
			errs = append(errs, fmt.Errorf("summary of %s: %s", id, fmt.Sprintf(format, args...)))
		}
	}
	rows, err := q.QueryContext(ctx, `SELECT seq, at, type, object_id, version_after, ticket_ids, actor_id, payload FROM event
		WHERE type IN ('ticket.created', 'summary.updated') ORDER BY workspace_id, seq`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var seq, at, version int64
		var typ, object, ids, by, payload string
		if err := rows.Scan(&seq, &at, &typ, &object, &version, &ids, &by, &payload); err != nil {
			rows.Close()
			return err
		}
		var p struct {
			Summary map[string]any `json:"summary"`
			Set     map[string]any `json:"set"`
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			bad(object, "%s at seq %d: %v", typ, seq, err)
			continue
		}
		var list []string
		_ = json.Unmarshal([]byte(ids), &list)
		if typ == EventCreated {
			w := &wantSummary{version: 1, evidence: []any{}}
			want[object] = w
			if len(p.Summary) > 0 {
				if err := w.apply(p.Summary); err != nil {
					bad(object, "ticket.created at seq %d: %v", seq, err)
				}
				w.editedSeq, w.editedAt, w.editedBy = seq, at, by
			}
			continue
		}
		if len(list) != 1 {
			bad(object, "summary.updated at seq %d names %d tickets", seq, len(list))
			continue
		}
		id := list[0]
		w := want[id]
		if w == nil {
			// A ticket created before slice 2a: its migrated baseline.
			w = &wantSummary{version: 1, evidence: []any{}}
			want[id] = w
		}
		if object != SummaryObjectID(id) {
			bad(id, "summary.updated at seq %d names object %s", seq, object)
		}
		if version != w.version+1 {
			bad(id, "summary.updated at seq %d has version_after %d after version %d", seq, version, w.version)
		}
		if err := w.apply(p.Set); err != nil {
			bad(id, "summary.updated at seq %d: %v", seq, err)
		}
		w.version, w.editedSeq, w.editedAt, w.editedBy = version, seq, at, by
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	// A summary a redacted event carried is left to the redaction's
	// record, as every replay leaves a redacted object.
	redactedObjs, err := check.RedactedObjects(ctx, q)
	if err != nil {
		return err
	}
	srows, err := q.QueryContext(ctx, `SELECT ticket_id, goal, status, COALESCE(status_confidence, ''), status_evidence, next_step, notes,
		version, COALESCE(edited_seq, 0), COALESCE(edited_at, 0), COALESCE(edited_by, '') FROM summary`)
	if err != nil {
		return err
	}
	defer srows.Close()
	for srows.Next() {
		var id, ev string
		g := &wantSummary{}
		if err := srows.Scan(&id, &g.goal, &g.status, &g.conf, &ev, &g.nextStep, &g.notes, &g.version, &g.editedSeq, &g.editedAt,
			&g.editedBy); err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(ev), &g.evidence); err != nil {
			bad(id, "status_evidence: %v", err)
			continue
		}
		if redactedObjs[id] {
			continue
		}
		w := want[id]
		if w == nil {
			w = &wantSummary{version: 1, evidence: []any{}}
		}
		if g.evidence == nil {
			g.evidence = []any{}
		}
		if w.evidence == nil {
			w.evidence = []any{}
		}
		var diffs []string
		cmp := func(name string, a, b any) {
			if !reflect.DeepEqual(a, b) {
				diffs = append(diffs, fmt.Sprintf("%s is %v, its events say %v", name, a, b))
			}
		}
		cmp("goal", g.goal, w.goal)
		cmp("status", g.status, w.status)
		cmp("status_confidence", g.conf, w.conf)
		cmp("next_step", g.nextStep, w.nextStep)
		cmp("notes", g.notes, w.notes)
		cmp("version", g.version, w.version)
		cmp("edited_seq", g.editedSeq, w.editedSeq)
		cmp("edited_at", g.editedAt, w.editedAt)
		cmp("edited_by", g.editedBy, w.editedBy)
		if !sameValue(g.evidence, w.evidence) {
			diffs = append(diffs, fmt.Sprintf("status_evidence is %v, its events say %v", g.evidence, w.evidence))
		}
		if len(diffs) > 0 {
			bad(id, "%s", strings.Join(diffs, "; "))
		}
	}
	if err := srows.Err(); err != nil {
		return err
	}
	return errors.Join(errs...)
}
