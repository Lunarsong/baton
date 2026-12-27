package entry

import (
	"fmt"
	"strings"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

// review.submit (slice 3 plan, section 2 and ruling 5): a review entry with
// the verdict and its body, and each finding a finding entry pointing at it
// through fields.target, numbered as any finding, in one command. This
// package is the only writer of review entries: entry.append refuses the
// type (422 reserved_entry_type) and entry.set_state never moves one.
// review_by_other reads them at stage 10.

// EventReviewSubmitted records the review entry; each finding is recorded
// with entry.appended.
const EventReviewSubmitted = "review.submitted"

// reviewFields is a review entry's fields column.
type reviewFields struct {
	Verdict string `json:"verdict"`
	// ReviewedRevision is the ticket's head_revision when the review was
	// written (BAT-249): a review of an older revision approves nothing.
	ReviewedRevision string `json:"reviewed_revision,omitempty"`
}

// reviewSubmittedPayload is review.submitted: the review entry's members
// as entry.appended's, its verdict, and its findings' numbers.
type reviewSubmittedPayload struct {
	Ticket   string   `json:"ticket"`
	Type     string   `json:"type"`
	Body     string   `json:"body"`
	Verdict  string   `json:"verdict"`
	Findings []string `json:"findings"`
	State    string   `json:"state"`
	Mentions []string `json:"mentions,omitempty"`
	// ReviewedRevision is the ticket's head_revision then (BAT-249).
	ReviewedRevision string `json:"reviewed_revision,omitempty"`
}

type reviewTarget struct {
	ref  *ticket.Ref
	cfg  *workflow.Config
	next int64 // the first finding's number
}

func reviewHandler() core.Write[api.ReviewSubmitIn, reviewTarget, api.ReviewSubmitOut] {
	return core.Write[api.ReviewSubmitIn, reviewTarget, api.ReviewSubmitOut]{
		Load: func(c *core.Cmd, in *api.ReviewSubmitIn) (*reviewTarget, error) {
			ref, err := ticket.LoadRef(c, in.Key)
			if err != nil {
				return nil, err
			}
			cfg, err := loadConfig(c.Ctx, c.Q, c.WS)
			if err != nil {
				return nil, err
			}
			t := &reviewTarget{ref: ref, cfg: cfg}
			if err := c.Q.QueryRowContext(c.Ctx, "SELECT COALESCE(MAX(finding_no), 0) + 1 FROM entry WHERE workspace_id = ? AND ticket_id = ?",
				c.WS, ref.ID).Scan(&t.next); err != nil {
				return nil, err
			}
			return t, nil
		},
		Rules: func(c *core.Cmd, in *api.ReviewSubmitIn, t *reviewTarget, v *core.Violations) {
			reviewRules(in, t, v)
		},
		Apply: func(c *core.Cmd, in *api.ReviewSubmitIn, t *reviewTarget) (*api.ReviewSubmitOut, error) {
			return reviewApply(c, in, t)
		},
	}
}

// reviewRules checks what the schema cannot: the body's bytes, each
// finding's text shows something, and each severity is the config's.
func reviewRules(in *api.ReviewSubmitIn, t *reviewTarget, v *core.Violations) {
	b := &in.Body
	if len(b.Body) > api.EntryBodyMax {
		p := problem.TooLarge(fmt.Sprintf("The body is %d bytes; a review's body is at most %d bytes of UTF-8.", len(b.Body), api.EntryBodyMax))
		p.Fix = "Put the detail in the findings, or link to it."
		p.Field = "body"
		v.Add(p)
	}
	list := t.cfg.SeverityList()
	for i, f := range b.Findings {
		field := fmt.Sprintf("findings[%d]", i)
		if workflow.Blank(f.Text) {
			detail := fmt.Sprintf("Finding %d needs text; white space and invisible characters are not enough.", i+1)
			p := problem.New(problem.CodeRequiredFieldsMissing, detail, "Resend the finding with its text, or leave it out.")
			p.Field, p.Violations = field+".text", []problem.Violation{{Code: problem.CodeRequiredFieldsMissing, Field: field + ".text", Detail: detail}}
			v.Add(p)
		}
		if f.Severity != "" && !contains(list, f.Severity) {
			p := problem.InvalidReference(fmt.Sprintf("The config has no severity %q; it has %s.", f.Severity, strings.Join(list, ", ")),
				"Use one of the config's severities, most severe first: "+strings.Join(list, ", ")+".")
			p.Field = field + ".severity"
			v.Add(p)
		}
	}
}

// reviewApply writes the review entry, then each finding pointing at it.
func reviewApply(c *core.Cmd, in *api.ReviewSubmitIn, t *reviewTarget) (*api.ReviewSubmitOut, error) {
	b := &in.Body
	id := clock.NewID(IDPrefix)
	numbers := make([]string, len(b.Findings))
	for i := range b.Findings {
		numbers[i] = fmt.Sprintf("F%d", t.next+int64(i))
	}
	// The review and each finding mention whom their text names, as an
	// appended entry does (BAT-99).
	ment, err := mentionsOf(c, b.Body)
	if err != nil {
		return nil, err
	}
	head, err := ticket.HeadRevision(c, t.ref.ID)
	if err != nil {
		return nil, err
	}
	seq, err := c.Emit(core.EventIn{Type: EventReviewSubmitted, ObjectType: ObjectType, ObjectID: id, VersionAfter: 1,
		TicketIDs: []string{t.ref.ID}, Payload: reviewSubmittedPayload{Ticket: t.ref.Key, Type: api.EntryReview, Body: b.Body,
			Verdict: b.Verdict, Findings: numbers, State: api.EntryCurrent, Mentions: ment.handles, ReviewedRevision: head}, Audience: ment.audience()})
	if err != nil {
		return nil, err
	}
	fields, err := canon.Marshal(reviewFields{Verdict: b.Verdict, ReviewedRevision: head})
	if err != nil {
		return nil, fmt.Errorf("review fields: %w", err)
	}
	if err := insertReviewEntry(c, id, t.ref.ID, api.EntryReview, b.Body, string(fields), api.EntryCurrent, "", 0, seq); err != nil {
		return nil, err
	}
	if err := ment.record(c, id); err != nil {
		return nil, err
	}
	// A handle that names no member is kept as text, with a warning on the
	// text that writes it.
	warnings := ment.warning(c.WSKey, "body")
	for i, f := range b.Findings {
		no := t.next + int64(i)
		fid := clock.NewID(IDPrefix)
		fm, err := mentionsOf(c, f.Text)
		if err != nil {
			return nil, err
		}
		ff := api.EntryFields{Severity: f.Severity, Target: id}
		pl := appendedPayload{Ticket: t.ref.Key, Type: api.EntryFinding, Body: f.Text, Fields: ff, Evidence: []api.EvidenceRef{},
			State: api.EntryOpen, Number: numbers[i], Mentions: fm.handles}
		fseq, err := c.Emit(core.EventIn{Type: EventAppended, ObjectType: ObjectType, ObjectID: fid, VersionAfter: 1,
			TicketIDs: []string{t.ref.ID}, Payload: pl, Audience: fm.audience()})
		if err != nil {
			return nil, err
		}
		fj, err := canon.Marshal(ff)
		if err != nil {
			return nil, fmt.Errorf("finding fields: %w", err)
		}
		if err := insertReviewEntry(c, fid, t.ref.ID, api.EntryFinding, f.Text, string(fj), api.EntryOpen, id, no, fseq); err != nil {
			return nil, err
		}
		if err := fm.record(c, fid); err != nil {
			return nil, err
		}
		warnings = append(warnings, fm.warning(c.WSKey, fmt.Sprintf("findings[%d].text", i))...)
		seq = fseq
	}
	if err := ticket.Touch(c, t.ref.ID, seq, false); err != nil {
		return nil, err
	}
	// The review is a current entry, in its ticket's profile.
	if err := ticket.Index(c, t.ref.ID); err != nil {
		return nil, err
	}
	// A READY review approves its ticket where Approve by review is on,
	// in this command (BAT-249).
	approves, err := ticket.ApproveByReview(c, t.ref.Key)
	if err != nil {
		return nil, err
	}
	return &api.ReviewSubmitOut{Entry: id, FindingsCount: len(b.Findings), EventSeq: seq, Approves: approves, Warnings: warnings}, nil
}

// insertReviewEntry stores a review entry, or one of its findings with its
// number and the review as its target.
func insertReviewEntry(c *core.Cmd, id, ticketID, typ, body, fields, state, target string, no, seq int64) error {
	by := c.Actor.ID
	_, err := c.Q.ExecContext(c.Ctx, `INSERT INTO entry (id, workspace_id, ticket_id, type, body, fields, evidence, target_entry_id, state,
		finding_no, created_seq, author_id, author_kind, author_session_id, author_connection_id, version, created_at, created_by,
		updated_at, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, '[]', ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, ?)`,
		id, c.WS, ticketID, typ, body, fields, nullable(target), state, nullableInt(no), seq, by, c.Actor.Kind, c.Actor.SessionID, c.Actor.ConnectionID,
		c.Now, by, c.Now, by)
	if err != nil {
		return err
	}
	return ticket.CopyText(c, ticket.TextEntry, ticketID, id)
}
