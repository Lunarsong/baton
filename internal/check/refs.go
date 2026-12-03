package check

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"baton/internal/mdref"
	"baton/internal/store"
)

// GroupAttachmentRefs is the group of the attachment_ref check.
const GroupAttachmentRefs = "attachment_refs"

// AttachmentRefs holds attachment_ref to a rescan of the text it derives
// from (slice 4 plan, section 3; ruling 34): for every entry, item,
// decision and answer written by an event above its workspace's
// attachment_ref_start, and the summary of every ticket created above it,
// the references mdref finds in its markdown, its evidence's attachments
// and a decision's pictures are exactly the rows attachment_ref holds for
// it, place by place. Text written at or below the start holds no
// references; an object a redaction changed is the redaction's record.
func AttachmentRefs(ctx context.Context, q store.Queryer) error {
	redacted, err := RedactedObjects(ctx, q)
	if err != nil {
		return err
	}
	want := map[string]bool{} // ws|object|id|place|attachment
	objects := map[string]bool{}
	add := func(ws int64, object, id, place string, ids ...string) {
		objects[fmt.Sprintf("%d|%s|%s", ws, object, id)] = true
		for _, a := range ids {
			want[fmt.Sprintf("%d|%s|%s|%s|%s", ws, object, id, place, a)] = true
		}
	}
	evidence := func(ws int64, object, id, raw string) error {
		var refs []struct {
			Attachment string `json:"attachment"`
		}
		if err := json.Unmarshal([]byte(raw), &refs); err != nil {
			return fmt.Errorf("%s %s evidence: %w", object, id, err)
		}
		for i, r := range refs {
			if r.Attachment != "" {
				add(ws, object, id, fmt.Sprintf("evidence[%d]", i), r.Attachment)
			}
		}
		return nil
	}
	start := `COALESCE((SELECT seq FROM attachment_ref_start s WHERE s.workspace_id = x.workspace_id), 0)`
	scan := func(query string, fn func(ws int64, id string, cols []string) error) error {
		rows, err := q.QueryContext(ctx, query)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var ws int64
			var id string
			cols := make([]string, 4)
			if err := rows.Scan(&ws, &id, &cols[0], &cols[1], &cols[2], &cols[3]); err != nil {
				return err
			}
			if redacted[id] {
				continue
			}
			if err := fn(ws, id, cols); err != nil {
				return err
			}
		}
		return rows.Err()
	}
	errs := []error{}
	errs = append(errs, scan(`SELECT x.workspace_id, x.id, x.body, x.evidence, '', '' FROM entry x WHERE x.created_seq > `+start+
		` AND x.type <> 'decision'`, func(ws int64, id string, c []string) error {
		add(ws, "entry", id, "body", mdref.IDs(c[0])...)
		return evidence(ws, "entry", id, c[1])
	}))
	errs = append(errs, scan(`SELECT x.workspace_id, x.id, x.evidence, '', '', '' FROM item x WHERE x.created_seq > `+start,
		func(ws int64, id string, c []string) error { return evidence(ws, "item", id, c[0]) }))
	errs = append(errs, scan(`SELECT x.workspace_id, x.id, x.context, x.options, x.looks, x.evidence FROM decision x WHERE x.created_seq > `+start,
		func(ws int64, id string, c []string) error {
			add(ws, "decision", id, "context", mdref.IDs(c[0])...)
			var opts []struct {
				Images []struct {
					Image string `json:"image"`
				} `json:"images"`
			}
			if err := json.Unmarshal([]byte(c[1]), &opts); err != nil {
				return fmt.Errorf("decision %s options: %w", id, err)
			}
			for i, o := range opts {
				for j, im := range o.Images {
					add(ws, "decision", id, fmt.Sprintf("options[%d].images[%d]", i, j), strings.TrimPrefix(im.Image, mdref.Scheme))
				}
			}
			var looks []struct {
				Image string `json:"image"`
			}
			if err := json.Unmarshal([]byte(c[2]), &looks); err != nil {
				return fmt.Errorf("decision %s looks: %w", id, err)
			}
			for i, l := range looks {
				if l.Image != "" {
					add(ws, "decision", id, fmt.Sprintf("looks[%d]", i), strings.TrimPrefix(l.Image, mdref.Scheme))
				}
			}
			return evidence(ws, "decision", id, c[3])
		}))
	errs = append(errs, scan(`SELECT x.workspace_id, x.id, x.images, x.evidence, x.decision_id, '' FROM decision_answer x WHERE x.seq > `+start,
		func(ws int64, id string, c []string) error {
			if redacted[c[2]] {
				return nil
			}
			var images []struct {
				Image string `json:"image"`
			}
			if err := json.Unmarshal([]byte(c[0]), &images); err != nil {
				return fmt.Errorf("answer %s images: %w", id, err)
			}
			for i, im := range images {
				add(ws, "decision_answer", id, fmt.Sprintf("images[%d]", i), strings.TrimPrefix(im.Image, mdref.Scheme))
			}
			return evidence(ws, "decision_answer", id, c[1])
		}))
	errs = append(errs, scan(`SELECT x.workspace_id, x.ticket_id, x.goal, x.status, x.next_step, x.notes FROM summary x
		JOIN ticket t ON t.workspace_id = x.workspace_id AND t.id = x.ticket_id
		WHERE (SELECT MIN(e.seq) FROM event e WHERE e.workspace_id = t.workspace_id AND e.object_id = t.id) > `+start,
		func(ws int64, id string, c []string) error {
			for i, place := range []string{"goal", "status", "next_step", "notes"} {
				add(ws, "summary", id, place, mdref.IDs(c[i])...)
			}
			return nil
		}))
	errs = append(errs, scan(`SELECT x.workspace_id, x.ticket_id, x.status_evidence, '', '', '' FROM summary x
		JOIN ticket t ON t.workspace_id = x.workspace_id AND t.id = x.ticket_id
		WHERE (SELECT MIN(e.seq) FROM event e WHERE e.workspace_id = t.workspace_id AND e.object_id = t.id) > `+start,
		func(ws int64, id string, c []string) error { return evidence(ws, "summary", id, c[0]) }))
	// An arc's pictures, each at pictures[i] (BAT-148); a ticket without
	// them holds no row.
	errs = append(errs, scan(`SELECT x.workspace_id, x.id, x.fields, '', '', '' FROM ticket x
		WHERE (SELECT MIN(e.seq) FROM event e WHERE e.workspace_id = x.workspace_id AND e.object_id = x.id) > `+start,
		func(ws int64, id string, c []string) error {
			var f struct {
				Pictures []struct {
					Image string `json:"image"`
				} `json:"pictures"`
			}
			if err := json.Unmarshal([]byte(c[0]), &f); err != nil {
				return fmt.Errorf("ticket %s fields: %w", id, err)
			}
			add(ws, "ticket", id, "")
			for i, p := range f.Pictures {
				add(ws, "ticket", id, fmt.Sprintf("pictures[%d]", i), strings.TrimPrefix(p.Image, mdref.Scheme))
			}
			return nil
		}))
	if err := errors.Join(errs...); err != nil {
		return err
	}
	rows, err := q.QueryContext(ctx, "SELECT workspace_id, object, object_id, place, attachment_id FROM attachment_ref")
	if err != nil {
		return err
	}
	defer rows.Close()
	got := map[string]bool{}
	var problems []string
	for rows.Next() {
		var ws int64
		var object, id, place, attachment string
		if err := rows.Scan(&ws, &object, &id, &place, &attachment); err != nil {
			return err
		}
		if !objects[fmt.Sprintf("%d|%s|%s", ws, object, id)] {
			continue // an object the rescan leaves to its own record
		}
		k := fmt.Sprintf("%d|%s|%s|%s|%s", ws, object, id, place, attachment)
		got[k] = true
		if !want[k] {
			problems = append(problems, "a row the text does not cite: "+k)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for k := range want {
		if !got[k] {
			problems = append(problems, "a reference with no row: "+k)
		}
	}
	if len(problems) == 0 {
		return nil
	}
	sort.Strings(problems)
	if len(problems) > 10 {
		problems = problems[:10]
	}
	return errors.New(strings.Join(problems, "; "))
}
