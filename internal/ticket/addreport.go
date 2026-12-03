package ticket

import (
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/workflow"
)

// Adding a report and linking related tickets (find-step plan, section 4;
// R432, R434): ticket.create's duplicate_of files no ticket and adds the
// report to the open ticket it names, as a note through entry's
// AppendNote; relates_to links the new ticket to each ticket it names,
// through link's add. This package can't import either, so each fills a
// seam here, in a file of its own.

// EventReportAdded records a report added to an existing ticket: the
// ticket it went to and the note it became (R432).
const EventReportAdded = "ticket.report_added"

type reportAddedPayload struct {
	To    string `json:"to"`
	Entry string `json:"entry"`
}

// NoteAppending is what the entry source gives besides EntrySource: a note
// appended to a ticket as the command's actor, recorded as entry.appended,
// its id returned.
type NoteAppending interface {
	AppendNote(c *core.Cmd, t *Ref, body string, fields api.EntryFields) (string, error)
}

// LapseNote opens the note a lapsed claim's release writes on its ticket,
// as the system (BAT-247): "Claim lapsed after 40 minutes of work; back in
// Ready." The ticket's filer is not told of it: FYI leaves it out.
const LapseNote = "Claim lapsed after "

// RelatedLinking is what the link source gives besides LinkSource: a
// relates-to link from one ticket to another, recorded as link.added, its
// id returned.
type RelatedLinking interface {
	AddRelated(c *core.Cmd, from, to *Ref) (string, error)
}

// AddReportNote appends the report a create's body holds to t as a note,
// through the entry source: its title, then its summary's goal, status,
// next step and notes, a paragraph each. It returns the note's id.
func AddReportNote(c *core.Cmd, t *Ref, in *api.TicketCreateBody) (string, error) {
	n, ok := Entries().(NoteAppending)
	if !ok {
		return "", errors.New("ticket: the entry source appends no notes")
	}
	parts := []string{strings.TrimSpace(in.Title)}
	if s := in.Summary; s != nil {
		for _, p := range []*string{s.Goal, s.Status, s.NextStep, s.Notes} {
			if p != nil && strings.TrimSpace(*p) != "" {
				parts = append(parts, strings.TrimSpace(*p))
			}
		}
	}
	return n.AppendNote(c, t, strings.Join(parts, "\n\n"), api.EntryFields{})
}

// addReport adds the create's report to the open ticket to: a note with
// the report's signals as rows sourced from it (the finder's AddReport),
// then ticket.report_added, which names to, so that its assignees and
// holder hear of it as they hear of a note on it. No ticket is filed, and
// to's version stays: the reply's ticket is to, at that version, and
// added_to names it (R446).
func addReport(c *core.Cmd, to *Ref, in *api.TicketCreateBody) (*api.TicketCreateOut, error) {
	var id string
	var err error
	if finder != nil {
		id, err = finder.AddReport(c, to, in)
	} else {
		id, err = AddReportNote(c, to, in)
	}
	if err != nil {
		return nil, err
	}
	seq, err := c.Emit(core.EventIn{Type: EventReportAdded, ObjectType: ObjectType, ObjectID: to.ID, VersionAfter: to.Version,
		TicketIDs: []string{to.ID}, Payload: reportAddedPayload{To: to.Key, Entry: id}})
	if err != nil {
		return nil, err
	}
	if err := Touch(c, to.ID, seq, false); err != nil {
		return nil, err
	}
	return &api.TicketCreateOut{Ticket: api.TicketRef{Key: to.Key, Version: to.Version}, AddedTo: to.Key, EventSeq: seq}, nil
}

// reportTarget is the 422 duplicate_of_closed of a report sent to a done
// or closed ticket, whose fix links it or says why the report differs; a
// merged ticket's names the ticket it went into, at the end of its chain
// of merges, which takes the report when open (plan section 4). Nil for an
// open ticket.
func reportTarget(c *core.Cmd, ref *Ref) (*problem.Problem, error) {
	if guardAddReportOpenOnly.Off() || (ref.Category != workflow.CategoryDone && ref.Category != workflow.CategoryClosed) {
		return nil, nil
	}
	p := problem.New(problem.CodeDuplicateOfClosed, fmt.Sprintf("duplicate_of names %s, which is %s: a done or closed ticket takes no report.",
		ref.Key, ref.State), "")
	if ref.State == findDuplicateState {
		into, err := mergedInto(c, ref.ID)
		if err != nil {
			return nil, err
		}
		if into != nil {
			p.Detail = fmt.Sprintf("duplicate_of names %s, which was merged into %s.", ref.Key, into.Key)
			if into.Category != workflow.CategoryDone && into.Category != workflow.CategoryClosed {
				p.Fix = fmt.Sprintf("Add your report to %s, the ticket %s went into: resend with duplicate_of %s.", into.Key, ref.Key, into.Key)
			}
		}
	}
	p.Field = "duplicate_of"
	return p, nil
}

// mergeChainMax bounds the walk along a chain of merges.
const mergeChainMax = 50

// mergedInto is the ticket a merged ticket went into, at the end of its
// chain of merges: each step the target of the live duplicates link from
// the ticket before. Nil when the ticket has none.
func mergedInto(c *core.Cmd, id string) (*Ref, error) {
	var into *Ref
	for range mergeChainMax {
		var n int64
		err := c.Q.QueryRowContext(c.Ctx, `SELECT t.number FROM link l JOIN ticket t ON t.workspace_id = l.workspace_id AND t.id = l.target_ticket_id
			WHERE l.workspace_id = ? AND l.ticket_id = ? AND l.kind = ? AND l.removed_at IS NULL ORDER BY l.created_seq DESC LIMIT 1`,
			c.WS, id, api.LinkDuplicates).Scan(&n)
		if errors.Is(err, sql.ErrNoRows) {
			break
		} else if err != nil {
			return nil, err
		}
		ref, err := LoadRef(c, c.WSKey+"-"+strconv.FormatInt(n, 10))
		if err != nil {
			return nil, err
		}
		into, id = ref, ref.ID
	}
	return into, nil
}

// addRelated links the new ticket from relates-to each ticket relates_to
// names, through the link source, after ticket.created.
func addRelated(c *core.Cmd, from *Ref, to []*Ref) error {
	if len(to) == 0 {
		return nil
	}
	l, ok := Links().(RelatedLinking)
	if !ok {
		return errors.New("ticket: the link source adds no relates-to links")
	}
	for _, ref := range to {
		if _, err := l.AddRelated(c, from, ref); err != nil {
			return err
		}
	}
	return nil
}
