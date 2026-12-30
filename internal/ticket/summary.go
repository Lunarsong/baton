package ticket

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/workflow"
)

// The living summary (design 7.1; slice 2a plan, sections 2 to 5): a
// ticket's goal, status, next step and notes, with the status's confidence
// tag and evidence, edited in place, versioned on its own and bounded by
// the schema's limits (appendix C1). Its row starts at version 1 with the
// ticket; a summary sent with ticket.create is recorded in ticket.created,
// and every later edit is one summary.updated event, which names the
// summary by its own object id, so that a version conflict on the summary
// lists only the summary's events.

// The summary's events.
const (
	EventSummaryUpdated = "summary.updated"
	// SummaryObjectType is summary.updated's object_type.
	SummaryObjectType = "summary"
	// SummaryBehindAfter is how long a change the summary does not reflect
	// may stand before the summary is behind (design 7.1; slice 2a plan,
	// ruling 4).
	SummaryBehindAfter = 30 * time.Minute
	// ConflictChars is what a summary conflict's current keeps of each
	// field, in characters; it leaves the notes out (slice 2a plan,
	// section 5).
	ConflictChars = 160
	// ViewNotesChars is what the current-state view keeps of the notes
	// (appendix C1), and ViewEvidence how many of the status's evidence
	// references.
	ViewNotesChars = 400
	ViewEvidence   = 3
	// ViewEvidenceChars is what the view keeps of each evidence address:
	// appendix C1 measured the never-cut set with up to 3 evidence ids, and
	// an address may be 1,000 characters (slice 2a plan, ruling 10), which
	// would more than double the header and summary (ruling R35).
	ViewEvidenceChars = 100
	// MaxEvidence is the most evidence references an entry or the status
	// carries (slice 2a plan, ruling 10).
	MaxEvidence = 10
)

// SummaryObjectID is the summary's object id in its events: "sm_" and the
// ticket id's 26 characters.
func SummaryObjectID(ticketID string) string {
	return "sm_" + strings.TrimPrefix(ticketID, clock.TicketPrefix+"_")
}

// summaryUpdatedPayload is summary.updated: each changed field's new value
// under set (status_confidence null when the tag was cleared), and the
// guards that passed as pending (lease, on an agent's edit of an active
// ticket; slice 2a plan, ruling 1).
type summaryUpdatedPayload struct {
	Key           string         `json:"key"`
	Set           map[string]any `json:"set"`
	PendingGuards []string       `json:"pending_guards"`
}

// summary is a ticket's summary row. A ticket whose row is missing (one
// inserted outside the operations) reads as the empty version 1.
type summary struct {
	Goal, Status, StatusConfidence, NextStep, Notes string
	StatusEvidence                                  []api.EvidenceRef
	Version                                         int64
	// EditedAt and EditedSeq name the last edit; 0 until the first.
	EditedAt, EditedSeq int64
	EditedBy            string
	exists              bool
}

func emptySummary() *summary { return &summary{Version: 1, StatusEvidence: []api.EvidenceRef{}} }

// summaryColumns are what scanSummary reads, after the ticket's id.
const summaryColumns = `ticket_id, goal, status, status_confidence, status_evidence, next_step, notes, version, edited_at,
	edited_by, edited_seq`

// loadSummary reads a ticket's summary.
func loadSummary(ctx context.Context, q store.Queryer, ws int64, ticketID string) (*summary, error) {
	s, _, err := scanSummary(q.QueryRowContext(ctx, "SELECT "+summaryColumns+" FROM summary WHERE workspace_id = ? AND ticket_id = ?", ws, ticketID))
	if store.IsNoRows(err) {
		return emptySummary(), nil
	}
	return s, err
}

// loadSummaries reads the summaries of a workspace's tickets, by ticket
// id; a ticket with none is absent.
func loadSummaries(ctx context.Context, q store.Queryer, ws int64) (map[string]*summary, error) {
	rows, err := q.QueryContext(ctx, "SELECT "+summaryColumns+" FROM summary WHERE workspace_id = ?", ws)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]*summary{}
	for rows.Next() {
		s, id, err := scanSummary(rows)
		if err != nil {
			return nil, err
		}
		out[id] = s
	}
	return out, rows.Err()
}

// scanSummary reads one row of summaryColumns.
func scanSummary(r interface{ Scan(...any) error }) (*summary, string, error) {
	s := emptySummary()
	var ticketID string
	var conf, by sql.NullString
	var at, seq sql.NullInt64
	var ev string
	if err := r.Scan(&ticketID, &s.Goal, &s.Status, &conf, &ev, &s.NextStep, &s.Notes, &s.Version, &at, &by, &seq); err != nil {
		return nil, "", err
	}
	s.exists = true
	s.StatusConfidence, s.EditedBy, s.EditedAt, s.EditedSeq = conf.String, by.String, at.Int64, seq.Int64
	if err := json.Unmarshal([]byte(ev), &s.StatusEvidence); err != nil {
		return nil, "", fmt.Errorf("summary of %s: status_evidence: %w", ticketID, err)
	}
	if s.StatusEvidence == nil {
		s.StatusEvidence = []api.EvidenceRef{}
	}
	return s, ticketID, nil
}

// texts returns the summary's fields by name, as the workflow's required
// "summary.*" fields name them (workflow.Ticket.Summary): the four texts,
// the status's confidence tag, and status_evidence as how many references
// the status has, "" when none.
func (s *summary) texts() map[string]string {
	out := map[string]string{"goal": s.Goal, "status": s.Status, "next_step": s.NextStep, "notes": s.Notes}
	if guardSummaryTagFields.Off() {
		return out
	}
	out["status_confidence"] = s.StatusConfidence
	out["status_evidence"] = ""
	if n := len(s.StatusEvidence); n > 0 {
		out["status_evidence"] = fmt.Sprint(n)
	}
	return out
}

func (s *summary) copy() summary {
	n := *s
	n.StatusEvidence = append([]api.EvidenceRef{}, s.StatusEvidence...)
	return n
}

// summaryChange is what an edit changes: the summary after it, and each
// changed field's new value, as summary.updated records it.
type summaryChange struct {
	next summary
	set  map[string]any
}

// changed reports whether the edit changes anything: an edit of nothing
// records nothing and counts as no edit (slice 2a plan, section 11).
func (ch summaryChange) changed() bool { return len(ch.set) > 0 }

// texts are the fields the edit changes, as summary.texts gives them, for
// the evaluator's overlay: a new status that leaves the tag and evidence
// behind changes those too.
func (ch summaryChange) texts() map[string]string {
	all := ch.next.texts()
	out := map[string]string{}
	for name := range ch.set {
		if v, ok := all[name]; ok {
			out[name] = v
		}
	}
	return out
}

// diffSummary works out what an edit changes. A field left out keeps its
// value, and so does one whose new text reads the same (sameText): an edit
// of white space or invisible characters alone changes nothing, so it
// records nothing and is no summary edit (slice 2a plan, section 11). A new
// status leaves the status untagged and without evidence unless the edit
// tags it or names its evidence: a tag describes the status it came with.
func diffSummary(cur *summary, f *api.SummaryFields) summaryChange {
	n := cur.copy()
	set := map[string]any{}
	text := func(name string, from string, to *string, dst *string) {
		if to != nil && !sameText(*to, from) {
			*dst = *to
			set[name] = *to
		}
	}
	text("goal", cur.Goal, f.Goal, &n.Goal)
	if f.Status != nil && !sameText(*f.Status, cur.Status) {
		n.Status = *f.Status
		set["status"] = n.Status
		n.StatusConfidence, n.StatusEvidence = "", []api.EvidenceRef{}
	}
	switch f.StatusConfidence {
	case "":
	case api.ConfidenceNone:
		// "none" clears the tag and keeps the status (the review of slice
		// 2a: there was no other way to untag a status).
		n.StatusConfidence = ""
	default:
		n.StatusConfidence = f.StatusConfidence
	}
	if f.StatusEvidence != nil {
		n.StatusEvidence = append([]api.EvidenceRef{}, *f.StatusEvidence...)
	}
	if n.StatusConfidence != cur.StatusConfidence {
		if n.StatusConfidence == "" {
			set["status_confidence"] = nil
		} else {
			set["status_confidence"] = n.StatusConfidence
		}
	}
	if !sameValue(evidenceList(n.StatusEvidence), evidenceList(cur.StatusEvidence)) {
		set["status_evidence"] = n.StatusEvidence
	}
	text("next_step", cur.NextStep, f.NextStep, &n.NextStep)
	text("notes", cur.Notes, f.Notes, &n.Notes)
	return summaryChange{next: n, set: set}
}

// sameText reports whether a summary field's new text reads the same as
// its old: equal once invisible characters, each line's trailing white
// space and the blank lines at either end are left out
// (workflow.VisibleText). Line breaks and the spaces inside a line count,
// since markdown renders them.
func sameText(a, b string) bool {
	if a == b {
		return true
	}
	return !guardWhitespaceEdit.Off() && workflow.VisibleText(a) == workflow.VisibleText(b)
}

// evidenceList is evidence as plain JSON values, for comparisons.
func evidenceList(refs []api.EvidenceRef) []any {
	out := []any{}
	for _, r := range refs {
		out = append(out, bodyMap(r))
	}
	return out
}

// writeSummary stores the summary after an edit recorded by the event seq:
// a conditional update at the version read, or an insert for a ticket
// whose row is missing.
func writeSummary(c *core.Cmd, ticketID string, cur *summary, n *summary, seq int64) error {
	ev, err := canon.Marshal(evidenceList(n.StatusEvidence))
	if err != nil {
		return fmt.Errorf("summary evidence: %w", err)
	}
	var conf any
	if n.StatusConfidence != "" {
		conf = n.StatusConfidence
	}
	by := c.Actor.ID
	if err := resolveSummary(c, ticketID, cur, n); err != nil {
		return err
	}
	if !cur.exists {
		_, err := c.Q.ExecContext(c.Ctx, `INSERT INTO summary (workspace_id, ticket_id, goal, status, status_confidence, status_evidence,
			next_step, notes, edited_at, edited_by, edited_seq, version, created_at, created_by, updated_at, updated_by)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			c.WS, ticketID, n.Goal, n.Status, conf, string(ev), n.NextStep, n.Notes, c.Now, by, seq, n.Version, c.Now, by, c.Now, by)
		return err
	}
	res, err := c.Q.ExecContext(c.Ctx, `UPDATE summary SET goal = ?, status = ?, status_confidence = ?, status_evidence = ?, next_step = ?,
		notes = ?, edited_at = ?, edited_by = ?, edited_seq = ?, version = ?, updated_at = ?, updated_by = ?
		WHERE workspace_id = ? AND ticket_id = ? AND version = ?`,
		n.Goal, n.Status, conf, string(ev), n.NextStep, n.Notes, c.Now, by, seq, n.Version, c.Now, by, c.WS, ticketID, cur.Version)
	return oneRow(res, err, ticketID+" summary")
}

// summaryPending lists the guards an edit passes as pending: none, since
// the lease is judged at stage 8 (slice 3 plan, section 4); the event's
// pending_guards field stays, empty.
func summaryPending(a *core.Actor, category string) []string {
	return []string{}
}

// emitSummary records an edit as summary.updated and stores it. Its
// warnings are unknown_mention's, under each field whose new handles name
// no member (R390).
func emitSummary(c *core.Cmd, tk *row, key string, cur *summary, ch summaryChange, pending []string) (int64, []problem.Violation, error) {
	next := cur.Version + 1
	ch.next.Version = next
	ments, unknown, err := newMentions(c, cur, &ch.next)
	if err != nil {
		return 0, nil, err
	}
	seq, err := c.Emit(core.EventIn{Type: EventSummaryUpdated, ObjectType: SummaryObjectType, ObjectID: SummaryObjectID(tk.ID),
		VersionAfter: next, TicketIDs: []string{tk.ID}, Payload: summaryUpdatedPayload{Key: key, Set: ch.set, PendingGuards: nonNil(pending)},
		Audience: mentionAudience(ments)})
	if err != nil {
		return 0, nil, err
	}
	n := ch.next
	if err := writeSummary(c, tk.ID, cur, &n, seq); err != nil {
		return 0, nil, err
	}
	if err := recordMentions(c, tk.ID, next, seq, ments); err != nil {
		return 0, nil, err
	}
	// The summary is in the ticket's profile.
	if err := CopyText(c, TextTicket, tk.ID, ""); err != nil {
		return 0, nil, err
	}
	if err := Index(c, tk.ID); err != nil {
		return 0, nil, err
	}
	return seq, unknown, nil
}

// clearUnsummarised records that the summary reflects the ticket again, and
// that the event seq changed it.
func clearUnsummarised(c *core.Cmd, ticketID string, seq int64) error {
	q := "UPDATE ticket SET updated_seq = ?, unsummarised_since = NULL, unsummarised_seq = NULL WHERE workspace_id = ? AND id = ?"
	if guardSummaryBehind.Off() {
		q = "UPDATE ticket SET updated_seq = ? WHERE workspace_id = ? AND id = ?"
	}
	_, err := c.Q.ExecContext(c.Ctx, q, seq, c.WS, ticketID)
	return err
}

// CheckEvidence reports what is wrong with a confidence tag and its
// evidence (I19; slice 2a plan, rulings 10 and 11): each reference names
// exactly one of url and entry, and url_kind only with a url; an entry
// reference names an entry of the same ticket (422 invalid_reference); and
// a verified tag carries at least one reference (422 evidence_required).
// field names the evidence's input and tagField the tag's, as a refusal
// names them. It reads the entries it names through q, under the lock.
func CheckEvidence(ctx context.Context, q store.Queryer, ws int64, ticketID, tag string, refs []api.EvidenceRef, field, tagField string) ([]*problem.Problem, error) {
	var out []*problem.Problem
	var entries []string
	for i, r := range refs {
		at := fmt.Sprintf("%s[%d]", field, i)
		named := 0
		for _, s := range []string{r.URL, r.Entry, r.Attachment} {
			if s != "" {
				named++
			}
		}
		switch {
		case named != 1:
			out = append(out, problem.Validation(at, "An evidence reference names exactly one of url, entry and attachment."))
		case r.URLKind != "" && r.URL == "":
			out = append(out, problem.Validation(at, "url_kind describes a url; an entry reference takes none."))
		case r.Entry != "":
			entries = append(entries, r.Entry)
		}
	}
	if len(entries) > 0 {
		found := map[string]bool{}
		args := []any{ws, ticketID}
		for _, e := range entries {
			args = append(args, e)
		}
		rows, err := q.QueryContext(ctx, `SELECT id FROM entry WHERE workspace_id = ? AND ticket_id = ? AND id IN (`+placeholders(len(entries))+")", args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return nil, err
			}
			found[id] = true
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		for i, r := range refs {
			if r.Entry != "" && !found[r.Entry] {
				p := problem.InvalidReference(fmt.Sprintf("%s names %s, which is no entry of this ticket.", field, r.Entry),
					"Name an entry of this ticket, or a web address.")
				p.Field = fmt.Sprintf("%s[%d].entry", field, i)
				out = append(out, p)
			}
		}
	}
	if tag == api.ConfidenceVerified && len(refs) == 0 && !guardVerifiedEvidence.Off() {
		p := problem.New(problem.CodeEvidenceRequired, "A verified tag carries evidence (I19); "+field+" names none.",
			"Name a web address or an entry of this ticket in "+field+", or tag it inferred.")
		p.Field = tagField
		out = append(out, p)
	}
	return out, nil
}

var guardVerifiedEvidence = guard.Declare("verified_evidence",
	"a verified tag is accepted without evidence, on the summary's status and on entries")

// behind says whether, and why, a ticket's summary is behind at now: a
// change it does not reflect was made SummaryBehindAfter ago or more.
// Cause and seq come from the event that set unsummarised_since.
func behind(ctx context.Context, q store.Queryer, ws int64, tk *row, now int64) (*api.SummaryBehind, error) {
	if tk.UnsummarisedSince == 0 || now-tk.UnsummarisedSince < SummaryBehindAfter.Milliseconds() || guardSummaryBehind.Off() {
		return nil, nil
	}
	b := &api.SummaryBehind{Since: tk.UnsummarisedSince, Seq: tk.UnsummarisedSeq, Cause: "transition"}
	var typ, payload string
	err := q.QueryRowContext(ctx, "SELECT type, payload FROM event WHERE workspace_id = ? AND seq = ?", ws, tk.UnsummarisedSeq).Scan(&typ, &payload)
	if err != nil && !store.IsNoRows(err) {
		return nil, err
	}
	if typ != EventTransitioned && typ != "" {
		var p struct {
			Type string `json:"type"`
		}
		_ = json.Unmarshal([]byte(payload), &p)
		switch p.Type {
		case "status", "evidence", "handoff":
			b.Cause = p.Type
		}
	}
	return b, nil
}

// isBehind is behind without its cause, for board cards.
func isBehind(tk *row, now int64) bool {
	return tk.UnsummarisedSince > 0 && now-tk.UnsummarisedSince >= SummaryBehindAfter.Milliseconds() && !guardSummaryBehind.Off()
}

// summaryView is a summary as summary.get returns it, whole, with its last
// editor as that edit's event recorded them (I4).
func summaryView(ctx context.Context, q store.Queryer, ws int64, s *summary) (api.SummaryView, error) {
	v := api.SummaryView{Goal: s.Goal, Status: s.Status, StatusConfidence: s.StatusConfidence,
		StatusEvidence: append([]api.EvidenceRef{}, s.StatusEvidence...), NextStep: s.NextStep, Notes: s.Notes, Version: s.Version}
	if s.EditedSeq > 0 {
		var actor string
		err := q.QueryRowContext(ctx, "SELECT actor FROM event WHERE workspace_id = ? AND seq = ?", ws, s.EditedSeq).Scan(&actor)
		if err != nil && !store.IsNoRows(err) {
			return v, err
		}
		v.Edited = &api.Changed{At: s.EditedAt, Seq: s.EditedSeq, By: eventActor(actor, true)}
	}
	return v, nil
}

// compactSummary is a summary conflict's current (slice 2a plan, section
// 5): each field cut to ConflictChars characters, the notes left out.
type compactSummary struct {
	Ticket           string `json:"ticket"`
	Version          int64  `json:"version"`
	Goal             string `json:"goal"`
	Status           string `json:"status"`
	StatusConfidence string `json:"status_confidence,omitempty"`
	NextStep         string `json:"next_step"`
	Truncated        bool   `json:"truncated,omitempty"`
}

func compactOf(key string, s *summary) compactSummary {
	out := compactSummary{Ticket: key, Version: s.Version, StatusConfidence: s.StatusConfidence}
	var a, b, c bool
	out.Goal, a = cutRunes(s.Goal, ConflictChars)
	out.Status, b = cutRunes(s.Status, ConflictChars)
	out.NextStep, c = cutRunes(s.NextStep, ConflictChars)
	out.Truncated = a || b || c || s.Notes != ""
	return out
}

// checkSummaryVersion is stage 9 for a summary edit: the summary's own
// version, its conflict naming the summary's events and fitted to
// RefusalBudget, then the fields a redaction replaced. in is the member of
// the request that carries the edit, "" for summary.update.
func checkSummaryVersion(c *core.Cmd, e *api.SummaryEdit, in string, tk *row, key string, s *summary, ch summaryChange) error {
	c.SetTarget(SummaryObjectType, SummaryObjectID(tk.ID), key+"'s summary")
	err := c.CheckVersion(e.ExpectedVersion, s.Version, compactOf(key, s))
	if p := problem.As(err); p != nil && p.Code == problem.CodeVersionConflict {
		return fitRefusal(p, nil, nil)
	}
	if err != nil {
		return err
	}
	return checkSummaryRedacted(c, e.OverRedacted, in, tk, key, s, ch)
}

// checkSummaryRedacted refuses text_redacted an edit that writes over a
// summary field a redaction replaced. The summary's own events carry its
// texts, and its ticket's ticket.created those it was created with.
func checkSummaryRedacted(c *core.Cmd, over bool, in string, tk *row, key string, s *summary, ch summaryChange) error {
	n := &ch.next
	return c.CheckRedacted(core.Rewrites{What: key + "'s summary", In: in, Over: over, Event: EventSummaryUpdated, Record: c.RedactedEvent(SummaryObjectID(tk.ID), tk.ID),
		Texts: []core.Rewrite{{Field: "goal", Old: s.Goal, New: n.Goal}, {Field: "status", Old: s.Status, New: n.Status},
			{Field: "status_evidence", Old: evidenceList(s.StatusEvidence), New: evidenceList(n.StatusEvidence)},
			{Field: "next_step", Old: s.NextStep, New: n.NextStep}, {Field: "notes", Old: s.Notes, New: n.Notes}}})
}

// emptiedRequired lists the summary fields an edit empties that the
// ticket's state requires (slice 2a plan, section 4: summary.update cannot
// empty them there): each the edit changes and leaves blank, the status's
// tag and evidence included, whether the edit clears them or a new status
// leaves them behind. A field the edit does not change is never counted,
// so an upgraded ticket that reached its state without one is not blocked.
func emptiedRequired(cfg *workflow.Config, state string, ch summaryChange) []string {
	st, ok := cfg.StateByName(state)
	if !ok || guardSummaryStaysFilled.Off() {
		return nil
	}
	after := ch.next.texts()
	var out []string
	for _, req := range st.RequiredFields {
		if !workflow.IsSummaryField(req) {
			continue
		}
		name := strings.TrimPrefix(req, workflow.SummaryPrefix)
		if _, changed := ch.set[name]; changed && !workflow.SummaryFilled(after, req) {
			out = append(out, req)
		}
	}
	return out
}

// summaryPlaceholder is the value a fix_call shows for a summary field the
// caller must send: "…" for a text, a tag the enum takes for the status's
// confidence (inferred, which needs no evidence), and one web address for
// its evidence.
func summaryPlaceholder(name string) any {
	switch strings.TrimPrefix(name, workflow.SummaryPrefix) {
	case "status_confidence":
		return api.ConfidenceInferred
	case "status_evidence":
		return []any{map[string]any{"url": "…"}}
	}
	return "…"
}

// summaryTarget is what summary.update's phases share.
type summaryTarget struct {
	sp      *space
	tk      *row
	cur     *summary
	ch      summaryChange
	probs   []*problem.Problem
	pending []string
}

// summaryUpdateHandler is summary.update; within is the member of the
// request that carries the edit, "" for summary.update's own.
func summaryUpdateHandler(within string) core.Write[api.SummaryUpdateIn, summaryTarget, api.SummaryUpdateOut] {
	return core.Write[api.SummaryUpdateIn, summaryTarget, api.SummaryUpdateOut]{
		Load: func(c *core.Cmd, in *api.SummaryUpdateIn) (*summaryTarget, error) {
			sp, err := loadSpace(c.Ctx, c.Q, c.WS)
			if err != nil {
				return nil, err
			}
			tk, err := loadByKey(c.Ctx, c.Q, c.WS, in.Key)
			if err != nil {
				return nil, err
			}
			// The ticket's own workflow, an arc's or a document's, judges
			// its state's category and required fields (R341).
			sp.withArc(tk.Type)
			key := tk.key(c.WSKey)
			c.SetTarget(SummaryObjectType, SummaryObjectID(tk.ID), key+"'s summary")
			cur, err := loadSummary(c.Ctx, c.Q, c.WS, tk.ID)
			if err != nil {
				return nil, err
			}
			t := &summaryTarget{sp: sp, tk: tk, cur: cur, ch: diffSummary(cur, &in.Body.SummaryFields)}
			if t.ch.changed() {
				t.probs, err = CheckEvidence(c.Ctx, c.Q, c.WS, tk.ID, t.ch.next.StatusConfidence, t.ch.next.StatusEvidence,
					"status_evidence", "status_confidence")
				if err != nil {
					return nil, err
				}
			}
			t.pending = summaryPending(c.Actor, sp.category(tk.State))
			return t, nil
		},
		Version: func(c *core.Cmd, in *api.SummaryUpdateIn, t *summaryTarget) error {
			if err := lease(c, t.tk, t.sp, WriteSummary); err != nil {
				return err
			}
			return checkSummaryVersion(c, &api.SummaryEdit{ExpectedVersion: in.Body.ExpectedVersion, OverRedacted: in.Body.OverRedacted}, within,
				t.tk, t.tk.key(c.WSKey), t.cur, t.ch)
		},
		Rules: func(c *core.Cmd, in *api.SummaryUpdateIn, t *summaryTarget, v *core.Violations) {
			r := rules{ws: c.WSKey}
			r.add(t.probs...)
			key := t.tk.key(c.WSKey)
			if emptied := emptiedRequired(&t.sp.Config, t.tk.State, t.ch); len(emptied) > 0 {
				var vs []problem.Violation
				fields := map[string]any{}
				for _, name := range emptied {
					vs = append(vs, problem.Violation{Code: problem.CodeRequiredFieldsMissing, Field: name, Type: summaryType(name)})
					fields[strings.TrimPrefix(name, workflow.SummaryPrefix)] = summaryPlaceholder(name)
				}
				fields["expected_version"] = t.cur.Version
				p := problem.RequiredFieldsMissing(fmt.Sprintf("%s is in %s, which requires %s; the edit would empty %s.", key, t.sp.Config.StateLabel(t.tk.State),
					strings.Join(emptied, " and "), them(len(emptied))), vs,
					&problem.FixCall{Method: http.MethodPatch, Path: "/v1/tickets/" + key + "/summary", Body: fields})
				p.Fix = "Keep each field listed filled while " + key + " is in " + t.sp.Config.StateLabel(t.tk.State) + ": send a value, or move the ticket first."
				p.WhoCan = &problem.WhoCan{Access: []string{"admin", "member", "agent"}}
				r.add(p)
			}
			r.report(v)
		},
		Apply: func(c *core.Cmd, in *api.SummaryUpdateIn, t *summaryTarget) (*api.SummaryUpdateOut, error) {
			if !t.ch.changed() {
				return &api.SummaryUpdateOut{Summary: api.SummaryRef{Version: t.cur.Version}, Unchanged: true}, nil
			}
			seq, unknown, err := emitSummary(c, t.tk, t.tk.key(c.WSKey), t.cur, t.ch, t.pending)
			if err != nil {
				return nil, err
			}
			if err := clearUnsummarised(c, t.tk.ID, seq); err != nil {
				return nil, err
			}
			out := &api.SummaryUpdateOut{Summary: api.SummaryRef{Version: t.cur.Version + 1}, EventSeq: seq}
			if len(t.pending) > 0 {
				out.PendingGuards = t.pending
			}
			// An agent's summary that asks a person is kept with a warning, or
			// refused where the workspace refuses it (R297).
			var texts []BareText
			for _, f := range []struct {
				name string
				text *string
			}{{"goal", in.Body.Goal}, {"status", in.Body.Status}, {"next_step", in.Body.NextStep}, {"notes", in.Body.Notes}} {
				if f.text != nil {
					texts = append(texts, BareText{Field: f.name, Text: *f.text})
				}
			}
			asks, err := AskWarning(c, t.tk.ID, t.tk.key(c.WSKey), texts, "")
			if err != nil {
				return nil, err
			}
			if asks, err = AgentChecked(c, asks, "summary", t.tk.ID, t.tk.ID); err != nil {
				return nil, err
			}
			// An agent's summary edit on a ticket it has not claimed is
			// kept with working_unheld (BAT-D50 B).
			ref, err := LoadRef(c, t.tk.key(c.WSKey))
			if err != nil {
				return nil, err
			}
			flow, err := FlowChecked(c, ref, FlowWrite{Kind: FlowSummary}, "summary", t.tk.ID)
			if err != nil {
				return nil, err
			}
			// A handle naming no member warns, and the change is kept (R390).
			out.Warnings = append(append(asks, unknown...), flow...)
			return out, nil
		},
	}
}

// summaryType describes a summary field, as a refusal names its type.
func summaryType(name string) string { return workflow.SummaryType(name) }

// getSummary is summary.get: the summary whole, with its version, its last
// editor and whether it is behind.
func getSummary(ctx context.Context, c *core.ReadCmd, in *api.SummaryGetIn) (*api.SummaryGetOut, error) {
	var out *api.SummaryGetOut
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		sp, err := loadSpace(ctx, q, c.WS)
		if err != nil {
			return err
		}
		tk, err := loadByKey(ctx, q, c.WS, in.Key)
		if err != nil {
			return err
		}
		s, err := loadSummary(ctx, q, c.WS, tk.ID)
		if err != nil {
			return err
		}
		v, err := summaryView(ctx, q, c.WS, s)
		if err != nil {
			return err
		}
		if v.Behind, err = behind(ctx, q, c.WS, tk, c.Now); err != nil {
			return err
		}
		out = &api.SummaryGetOut{Ticket: tk.key(sp.Key), Summary: v, AsOfSeq: sp.EventSeq}
		if out.Refs, err = Refs(ctx, q, c.WS, SummaryRefObject, []string{tk.ID},
			RefIDsOf([]string{s.Goal, s.Status, s.NextStep, s.Notes}, s.StatusEvidence), core.RefsFull); err != nil {
			return err
		}
		return nil
	})
	return out, err
}

// summaryPayload is a summary sent with ticket.create as ticket.created
// records it: each field set, nil when none is.
func summaryPayload(f *api.SummaryFields) (summaryChange, map[string]any) {
	if f == nil {
		return summaryChange{next: *emptySummary(), set: map[string]any{}}, nil
	}
	ch := diffSummary(emptySummary(), f)
	if !ch.changed() {
		return ch, nil
	}
	return ch, ch.set
}

// SummaryRefObject is the object attachment_ref names a summary's places
// under, by its ticket's id: goal, status, next_step, notes and
// evidence[i].
const SummaryRefObject = "summary"

// resolveSummary resolves the attachments the summary's changed texts and
// evidence cite, after the event that changed them.
func resolveSummary(c *core.Cmd, ticketID string, cur *summary, n *summary) error {
	texts := map[string]string{}
	add := func(name, was, now string) {
		if (!cur.exists && now != "") || (cur.exists && was != now) {
			texts[name] = now
		}
	}
	add("goal", cur.Goal, n.Goal)
	add("status", cur.Status, n.Status)
	add("next_step", cur.NextStep, n.NextStep)
	add("notes", cur.Notes, n.Notes)
	changed := !sameRefs(cur.StatusEvidence, n.StatusEvidence)
	return ResolveRefs(c, core.RefPlace{Object: SummaryRefObject, ID: ticketID}, "summary.", texts, n.StatusEvidence, changed,
		len(cur.StatusEvidence))
}

// sameRefs reports whether two evidence lists are equal.
func sameRefs(a, b []api.EvidenceRef) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
