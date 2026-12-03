package doc

import (
	"fmt"
	"slices"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/ticket"
)

// Mark as still right (R351): doc.still_right, a person's word that a
// section needing an update says what is true. It moves the section's
// changed names' seen_seq to the change the mark names, so Needs updating,
// Baton's ask (the same reading, with no row) and the docs line clear, and
// a later change to a named thing marks the section again. It closes the
// open asks to update the section and leaves a pending proposal alone.
var stillRight = markStillRight()

var guardStillRight = guard.Declare("doc_still_right",
	"Mark as still right clears a section's mark for every later change too, so a later change never marks it again")

// stillRightNames is the most names doc.marked_still_right lists, as
// doc.saved lists 20 sections (appendix A3).
const stillRightNames = 20

// markStillRight is doc.still_right.
func markStillRight() core.Write[api.DocStillRightIn, target, api.DocAck] {
	return core.Write[api.DocStillRightIn, target, api.DocAck]{
		Load: func(c *core.Cmd, in *api.DocStillRightIn) (*target, error) {
			d, err := loadDoc(c.Ctx, c.Q, c.WS, c.WSKey, in.Doc)
			if err != nil {
				return nil, err
			}
			c.SetTarget(objectType, d.TicketID, in.Doc)
			cur, err := loadVersion(c.Ctx, c.Q, d, d.Current)
			if err != nil {
				return nil, err
			}
			return &target{d: d, cur: cur}, nil
		},
		Version: func(c *core.Cmd, in *api.DocStillRightIn, t *target) error {
			return c.CheckVersion(in.Body.ExpectedVersion, t.d.Current, docAck{in.Doc, t.d.Current})
		},
		Rules: func(c *core.Cmd, in *api.DocStillRightIn, t *target, v *core.Violations) {
			if !slices.ContainsFunc(t.cur.Sections, func(x Section) bool { return x.ID == in.Body.Section }) {
				p := problem.New(problem.CodeDocSectionUnknown, fmt.Sprintf("%s version %d has no section %s.", in.Doc, t.d.Current, in.Body.Section),
					"Name a section id from doc.read's outline.")
				p.Field = "section"
				v.Add(p)
			}
			// The check fails closed (R363): a last seq not read refuses
			// the mark.
			var head int64
			if err := c.Q.QueryRowContext(c.Ctx, "SELECT event_seq FROM workspace WHERE id = ?", c.WS).Scan(&head); err != nil {
				v.Add(problem.Internal(err.Error()))
			} else if in.Body.Through > head {
				v.Add(problem.Validation("through", fmt.Sprintf("through %d is past %s's last event, %d: send the section read's.", in.Body.Through, c.WSKey, head)))
			}
		},
		Apply: func(c *core.Cmd, in *api.DocStillRightIn, t *target) (*api.DocAck, error) {
			seqs := map[Ref]int64{}
			changed, err := changedNames(c.Ctx, c.Q, c.WS, []string{t.d.TicketID}, seqs)
			if err != nil {
				return nil, err
			}
			refs := changed[t.d.TicketID][in.Body.Section]
			if len(refs) == 0 {
				return nil, problem.New(problem.CodeDocNotMarked,
					fmt.Sprintf("Section %s of %s does not need updating: nothing it names changed since it was saved or marked still right.", in.Body.Section, in.Doc), "")
			}
			// The mark clears what the person read (R356): each change at or
			// below through, the highest seq the section's read reported,
			// and an operation gone, which has no seq. A change after the
			// read keeps the section marked, and the answer names it in
			// changed_since.
			var cleared, later []Ref
			for _, r := range refs {
				if at := seqs[Ref{Kind: r.Kind, Name: r.Name}]; at != Gone && at > in.Body.Through {
					later = append(later, r)
					continue
				}
				cleared = append(cleared, r)
			}
			// An operation gone is named without a seq, as the section's
			// read gives its change: no event dates its going, and Gone is
			// past what a JavaScript number holds exactly.
			names := []map[string]any{}
			for _, r := range cleared {
				if len(names) < stillRightNames {
					n := map[string]any{"kind": r.Kind, "name": r.Name}
					if at := seqs[Ref{Kind: r.Kind, Name: r.Name}]; at != Gone {
						n["seq"] = at
					}
					names = append(names, n)
				}
			}
			seq, err := c.Emit(core.EventIn{Type: "doc.marked_still_right", ObjectType: objectType, ObjectID: t.d.TicketID,
				VersionAfter: t.d.Current, TicketIDs: []string{t.d.TicketID},
				Payload: map[string]any{"doc": in.Doc, "section": in.Body.Section, "version": t.d.Current, "through": in.Body.Through,
					"names": names, "names_more": len(cleared) - len(names)}})
			if err != nil {
				return nil, err
			}
			// doc.marked_still_right names the ticket, so it is the ticket's
			// last event.
			if err := ticket.Touch(c, t.d.TicketID, seq, false); err != nil {
				return nil, err
			}
			// Each name is seen at the change the mark names: the reference
			// hook's seq for it, Gone for an operation gone, which no later
			// change can pass. No event dates an operation's going, so one
			// that comes back and goes again does not mark the section
			// again until a save changes the section's text.
			for _, r := range cleared {
				at := seqs[Ref{Kind: r.Kind, Name: r.Name}]
				if guardStillRight.Off() {
					at = Gone
				}
				if _, err := c.Q.ExecContext(c.Ctx, `UPDATE document_ref SET seen_seq = ?
					WHERE ticket_id = ? AND section_id = ? AND kind = ? AND name = ?`, at, t.d.TicketID, r.SectionID, r.Kind, r.Name); err != nil {
					return nil, err
				}
			}
			if err := closeAsksOf(c, t.d.TicketID, "", []string{in.Body.Section}); err != nil {
				return nil, err
			}
			ack := &api.DocAck{Doc: in.Doc, Version: t.d.Current, EventSeq: seq}
			if len(later) > 0 {
				w, err := changedSince(c, in, seqs, later)
				if err != nil {
					return nil, err
				}
				ack.Warnings = []problem.Violation{w}
			}
			return ack, nil
		},
	}
}

// ChangedSinceCode is doc.still_right's warning that names changed after
// the read the mark sends: the section stays marked for them (R356).
const ChangedSinceCode = "changed_since"

// changedSince is the changed_since warning, under through: each later
// change as Needs updating words it, who made it and its seq, 20 then a
// count.
func changedSince(c *core.Cmd, in *api.DocStillRightIn, seqs map[Ref]int64, later []Ref) (problem.Violation, error) {
	words, err := changes(c.Ctx, c.Q, c.WS, seqs, later)
	if err != nil {
		return problem.Violation{}, err
	}
	var said []string
	for _, r := range later {
		ch := words[Ref{Kind: r.Kind, Name: r.Name}]
		s := ch.Name + " " + strings.ReplaceAll(ch.Change, "_", " ")
		if ch.By != "" {
			s += " by " + ch.By
		}
		said = append(said, fmt.Sprintf("%s (seq %d)", s, ch.Seq))
	}
	slices.Sort(said)
	more := ""
	if n := len(said); n > stillRightNames {
		said, more = said[:stillRightNames], fmt.Sprintf("; and %d more", n-stillRightNames)
	}
	return problem.Violation{Code: ChangedSinceCode, Field: "through", Detail: fmt.Sprintf(
		"Changed after seq %d, so section %s of %s stays marked: %s%s. Read the section again to see what changed.",
		in.Body.Through, in.Body.Section, in.Doc, strings.Join(said, "; "), more)}, nil
}
