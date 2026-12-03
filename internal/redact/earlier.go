package redact

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
)

// A target's earlier values (R160; D6: a redaction reaches stored text
// everywhere it is kept). A field's text now is in its row and in the events
// that carry it, which the apply redacts with the target. A text the field
// held before, such as a secret pasted into a title and edited away, lives
// on only in the older events of the object, at the field's place in their
// payloads. The plan lists each such event, and the admin ticks the ones to
// redact; the plan's search for the same words elsewhere reads event
// payloads too, and the apply takes the ticked events' seqs in events.

var guardEarlierOnly = guard.Declare("redact_earlier_only",
	"a target that leaves its text now as it is still has it made the marker, so a clean title goes with the secret edited out of it")

// earlierOnlyProblem refuses earlier_only where it cannot hold: on an
// attachment, which has no earlier values, or with none of the target's
// earlier values ticked, which would change nothing.
func earlierOnlyProblem(i int, t api.RedactionTarget, ticked bool) *problem.Problem {
	field := fmt.Sprintf("targets[%d].earlier_only", i)
	switch {
	case t.Object == "attachment":
		p := problem.Validation(field, "A file has no earlier values: redact its content, filename or meta.")
		return p
	case !ticked:
		p := problem.Validation(field, "It leaves the field's text now as it is, and none of its earlier values is ticked in events, so it changes nothing.")
		p.Fix = "Tick one of the events redaction.plan lists under earlier for it, or redact its text now."
		return p
	}
	return nil
}

var guardRedactEarlier = guard.Declare("redact_earlier",
	"redaction.plan lists no event holding a target's earlier value and the apply takes none, so a secret edited away stays in its older event")

// leaf is one string in a JSON value, at its place: set.title,
// options[1].label.
type leaf struct{ place, text string }

func leaves(v any, place string, out *[]leaf) {
	switch x := v.(type) {
	case string:
		*out = append(*out, leaf{place, x})
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			p := k
			if place != "" {
				p = place + "." + k
			}
			leaves(x[k], p, out)
		}
	case []any:
		for i, e := range x {
			leaves(e, fmt.Sprintf("%s[%d]", place, i), out)
		}
	}
}

// holds reports whether a payload's place holds a target's field: the
// place is the field, or ends with it after a dot (was.title,
// set.fields.environment).
func holds(place, field string) bool {
	return place == field || strings.HasSuffix(place, "."+field)
}

// earlier is an event of a target's object holding an earlier value of its
// field.
type earlier struct {
	target int
	ref    eventRef
	at     int64
	place  string
	text   string
}

// earlierValues lists the events of a target's objects, not redacted and
// not carrying the field's text now (the apply redacts those with the
// target), whose payloads hold other text at the field's place, oldest
// first, each at the first place that does. For a target that leaves its
// text now as it is, an event carrying that text is listed too when it
// also holds an earlier value (a ticket.updated's was).
func earlierValues(ctx context.Context, q store.Queryer, ws int64, s *spot, target int) ([]earlier, error) {
	if guardRedactEarlier.Off() || s.text == "" || s.t.Object == "attachment" || len(s.objects) == 0 {
		return nil, nil
	}
	args := []any{ws}
	marks := make([]string, len(s.objects))
	for i, o := range s.objects {
		args = append(args, o)
		marks[i] = "?"
	}
	rows, err := q.QueryContext(ctx, `SELECT seq, payload_hash, type, object_type, object_id, at, payload FROM event
		WHERE workspace_id = ? AND object_id IN (`+strings.Join(marks, ", ")+`) AND redacted = 0 ORDER BY seq`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	now := encoded(s.text)
	var out []earlier
	for rows.Next() {
		var e earlier
		var payload string
		if err := rows.Scan(&e.ref.Seq, &e.ref.PayloadHash, &e.ref.typ, &e.ref.object, &e.ref.objectID, &e.at, &payload); err != nil {
			return nil, err
		}
		if strings.Contains(payload, now) && !(s.earlierOnly && !guardEarlierOnly.Off()) {
			continue
		}
		var doc any
		if json.Unmarshal([]byte(payload), &doc) != nil {
			continue
		}
		var ls []leaf
		leaves(doc, "", &ls)
		for _, l := range ls {
			if holds(l.place, s.t.Field) && strings.TrimSpace(l.text) != "" && l.text != s.text && !isMarker(l.text) {
				e.target, e.place, e.text = target, l.place, l.text
				out = append(out, e)
				break
			}
		}
	}
	return out, rows.Err()
}

// isMarker reports whether a text is a redaction's marker.
func isMarker(t string) bool {
	return strings.HasPrefix(t, "redacted by ") && len(t) <= api.RedactionMarkerMax
}

// eventOccurrence is an event, of another object than the target's, whose
// payload holds the target's text, and the fields of its object's rows
// that still hold it.
type eventOccurrence struct {
	ref    eventRef
	target int
	text   string
	occ    api.RedactionOccurrence
}

// eventOccurrences lists, for each target of 16 or more characters, the
// events not redacted, of objects other than the target's own (whose
// carriers the apply redacts with it), whose payloads hold the target's
// text, each at the first place that does, with the fields of its
// object's rows that still hold the text in needs. It reads the events
// once for every target, and decodes each payload once (FC-G2).
func eventOccurrences(ctx context.Context, q store.Queryer, ws int64, wsKey string, spots []*spot, places placeKeys, needs *rowNeeds) ([]eventOccurrence, error) {
	if guardRedactEarlier.Off() {
		return nil, nil
	}
	var looking []int
	var likes []string
	seen := map[string]bool{}
	for i, s := range spots {
		if s == nil || s.earlierOnly || s.t.Object == "attachment" || utf8.RuneCountInString(s.text) < api.RedactionOccurrenceMin {
			continue
		}
		looking = append(looking, i)
		if l := likeContaining(encoded(s.text)); !seen[l] {
			seen[l] = true
			likes = append(likes, l)
		}
	}
	if len(looking) == 0 {
		return nil, nil
	}
	args := []any{ws}
	ors := make([]string, len(likes))
	for i, l := range likes {
		args = append(args, l)
		ors[i] = `payload LIKE ? ESCAPE '\'`
	}
	rows, err := q.QueryContext(ctx, `SELECT seq, payload_hash, type, object_type, object_id, payload FROM event
		WHERE workspace_id = ? AND redacted = 0 AND (`+strings.Join(ors, " OR ")+`) ORDER BY seq`, args...)
	if err != nil {
		return nil, err
	}
	type found struct {
		ref     eventRef
		payload string
	}
	var all []found
	for rows.Next() {
		var f found
		if err := rows.Scan(&f.ref.Seq, &f.ref.PayloadHash, &f.ref.typ, &f.ref.object, &f.ref.objectID, &f.payload); err != nil {
			rows.Close()
			return nil, err
		}
		all = append(all, f)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	own := make([]map[string]bool, len(spots))
	for _, i := range looking {
		own[i] = map[string]bool{}
		for _, o := range spots[i].objects {
			own[i][o] = true
		}
	}
	byTarget := make([][]eventOccurrence, len(spots))
	for _, f := range all {
		var doc any
		if json.Unmarshal([]byte(f.payload), &doc) != nil {
			continue
		}
		var ls []leaf
		leaves(doc, "", &ls)
		for _, i := range looking {
			s := spots[i]
			if own[i][f.ref.objectID] {
				continue
			}
			for _, l := range ls {
				at := strings.Index(l.text, s.text)
				if at < 0 {
					continue
				}
				key, err := places.of(ctx, q, ws, wsKey, f.ref.object, f.ref.objectID)
				if err != nil {
					return nil, err
				}
				start := utf8.RuneCountInString(l.text[:at])
				o := eventOccurrence{ref: f.ref, target: i, text: s.text, occ: api.RedactionOccurrence{Object: f.ref.object, ID: f.ref.objectID,
					Ticket: key, Field: l.place, Span: []int{start, start + utf8.RuneCountInString(s.text)}, Seq: f.ref.Seq}}
				if !guardOccurrenceNeeds.Off() {
					if o.occ.Needs, err = needs.of(ctx, q, ws, f.ref.object, f.ref.objectID, s.text); err != nil {
						return nil, err
					}
				}
				if !guardOccurrenceHold.Off() {
					if o.occ.EditFirst, err = needs.holds(ctx, q, ws, f.ref.object, f.ref.objectID, s.text); err != nil {
						return nil, err
					}
				}
				byTarget[i] = append(byTarget[i], o)
				break
			}
		}
	}
	var out []eventOccurrence
	for _, os := range byTarget {
		out = append(out, os...)
	}
	return out, nil
}

// tickable is what the plan offers to tick for its located targets, which
// the apply takes in events: each event holding an earlier value of a
// target's field, and each event of another object holding a target's text
// of 16 or more characters, by seq, with the texts each holds.
func tickable(ctx context.Context, q store.Queryer, ws int64, wsKey string, spots []*spot) ([]earlier, []eventOccurrence, error) {
	var es []earlier
	for i, s := range spots {
		if s == nil {
			continue
		}
		e, err := earlierValues(ctx, q, ws, s, i)
		if err != nil {
			return nil, nil, err
		}
		es = append(es, e...)
	}
	os, err := eventOccurrences(ctx, q, ws, wsKey, spots, placeKeys{}, newRowNeeds())
	if err != nil {
		return nil, nil, err
	}
	return es, os, nil
}

// excerpt is an earlier value's start, cut to 80 bytes as sent.
func excerpt(t string) (string, bool) { return core.CutText(t, 80) }

// offer is what a command's plan offers to tick, read once under the lock
// before any target changes (FC-G2): each event's texts, the events
// holding a target's earlier values, what each occurrence needs beside
// it, and the objects to edit before it.
type offer struct {
	texts   map[int64][]string
	earlier []earlier
	needs   map[int64][]api.RedactionTarget
	holds   map[int64][]api.RedactionHold
}

// offered reads what the plan offers to tick for these located targets.
func offered(c *core.Cmd, spots []*spot) (*offer, error) {
	es, os, err := tickable(c.Ctx, c.Q, c.WS, c.WSKey, spots)
	if err != nil {
		return nil, err
	}
	out := &offer{texts: map[int64][]string{}, earlier: es, needs: map[int64][]api.RedactionTarget{}, holds: map[int64][]api.RedactionHold{}}
	for _, e := range es {
		out.texts[e.ref.Seq] = append(out.texts[e.ref.Seq], e.text)
	}
	for _, o := range os {
		out.texts[o.ref.Seq] = append(out.texts[o.ref.Seq], o.text)
		out.needs[o.ref.Seq] = append(out.needs[o.ref.Seq], o.occ.Needs...)
		out.holds[o.ref.Seq] = append(out.holds[o.ref.Seq], o.occ.EditFirst...)
	}
	return out, nil
}

// redactTicked makes each ticked event's payload the marker, as a carrying
// event's is, and empties the stored responses holding the texts it held
// (texts, read in the command's Rules before any target changed). An event
// the targets' redaction already made the marker is skipped.
func redactTicked(c *core.Cmd, w *work, seqs []int64, texts map[int64][]string) error {
	done := map[int64]bool{}
	for _, e := range w.events {
		done[e.Seq] = true
	}
	for _, seq := range seqs {
		if done[seq] {
			continue
		}
		done[seq] = true
		var e eventRef
		err := c.Q.QueryRowContext(c.Ctx, `SELECT seq, payload_hash, type, object_type, object_id FROM event WHERE workspace_id = ? AND seq = ?
			AND redacted = 0`, c.WS, seq).Scan(&e.Seq, &e.PayloadHash, &e.typ, &e.object, &e.objectID)
		if store.IsNoRows(err) {
			continue
		}
		if err != nil {
			return err
		}
		if err := redactEvents(c, w, []eventRef{e}); err != nil {
			return err
		}
		for _, t := range texts[seq] {
			if err := emptyResponses(c, w, t); err != nil {
				return err
			}
		}
	}
	return nil
}
