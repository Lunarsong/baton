package entry

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/mdref"
	"baton/internal/store"
	"baton/internal/workflow"
)

// The events and object type of the entry operations (appendix A10).
const (
	EventAppended = "entry.appended"
	EventStateSet = "entry.state_set"
	// EventHandoffWritten creates the hand-off entry handoff.write writes,
	// with entry.appended's payload (slice 2d plan, section 2; CT2D-G8).
	EventHandoffWritten = "handoff.written"
	ObjectType          = "entry"
	// IDPrefix starts an entry's id (slice 2a plan, section 3).
	IDPrefix = "e"
	// AgedAfter is how old a note or correction grows before it collapses
	// on read (design 7.3).
	AgedAfter = 14 * 24 * time.Hour
)

// outline is what the rows of a ticket's other entries need of an entry:
// what it is, what it points at, what closed it and when. It holds none of
// its words, so a ticket's outlines may be kept in memory (kept.go) though
// a redaction takes the words out of the database.
type outline struct {
	ID, Type, State       string
	Target, SupersededBy  string
	ClosedWith            string // the entry its resolution names, such as the answer that closed a question
	AuthorKind            string
	Confidence            string
	CreatedSeq, CreatedAt int64
	ClosedAt              int64
	// Reason is an entry's reason; of an outline read by itself only what
	// a question closed with its ticket has: the state the ticket entered.
	Reason string
}

// entry is one entry row. Its body is read only where a response needs it.
type entry struct {
	outline
	TicketID               string
	Body                   string
	FieldsJSON             string
	Fields                 api.EntryFields
	Evidence               []api.EvidenceRef
	EvidenceKey, Addressee string
	Resolution             *api.Resolution
	FindingNo              int64
	AuthorID               string
	AuthorSession          string // the session that wrote it; "" for one written outside a session
	ClosedBy               string
	Version                int64
	// Decision holds a decision entry's own fields (slice 2b).
	Decision *api.DecisionEntryFields
	// Verdict is a review entry's verdict, its one field.
	Verdict string
}

// number is a finding's number in its ticket: F1, F2 and so on.
func (e *entry) number() string {
	if e.FindingNo == 0 {
		return ""
	}
	return fmt.Sprintf("F%d", e.FindingNo)
}

// open reports whether the entry is in its type's first state: current, or
// open for a question or finding.
func (e *outline) open() bool { return e.State == api.EntryCurrent || e.State == api.EntryOpen }

const metaColumns = `en.id, en.ticket_id, en.type, en.state, en.fields, en.confidence, en.evidence, en.evidence_key, en.addressee,
	en.target_entry_id, en.resolution, en.reason, en.superseded_by, en.finding_no, en.created_seq, en.created_at,
	en.author_id, en.author_kind, COALESCE(en.author_session_id, ''), en.closed_at, en.closed_by, en.version`

func scanMeta(sc interface{ Scan(...any) error }, extra ...any) (*entry, error) {
	e := &entry{}
	var conf, key, addr, target, res, reason, sup, closedBy sql.NullString
	var no, closedAt sql.NullInt64
	var ev string
	dest := append([]any{&e.ID, &e.TicketID, &e.Type, &e.State, &e.FieldsJSON, &conf, &ev, &key, &addr, &target, &res, &reason, &sup,
		&no, &e.CreatedSeq, &e.CreatedAt, &e.AuthorID, &e.AuthorKind, &e.AuthorSession, &closedAt, &closedBy, &e.Version}, extra...)
	if err := sc.Scan(dest...); err != nil {
		return nil, err
	}
	e.Confidence, e.EvidenceKey, e.Addressee, e.Target = conf.String, key.String, addr.String, target.String
	e.Reason, e.SupersededBy, e.ClosedBy = reason.String, sup.String, closedBy.String
	e.FindingNo, e.ClosedAt = no.Int64, closedAt.Int64
	if e.Type == api.EntryDecision {
		f, err := decisionFields(e.FieldsJSON)
		if err != nil {
			return nil, fmt.Errorf("entry %s: decision fields: %w", e.ID, err)
		}
		e.Decision = f
	} else if e.Type == api.EntryReview {
		var f reviewFields
		if err := json.Unmarshal([]byte(e.FieldsJSON), &f); err != nil {
			return nil, fmt.Errorf("entry %s: review fields: %w", e.ID, err)
		}
		e.Verdict = f.Verdict
	} else if err := json.Unmarshal([]byte(e.FieldsJSON), &e.Fields); err != nil {
		return nil, fmt.Errorf("entry %s: fields: %w", e.ID, err)
	}
	if err := json.Unmarshal([]byte(ev), &e.Evidence); err != nil {
		return nil, fmt.Errorf("entry %s: evidence: %w", e.ID, err)
	}
	if e.Evidence == nil {
		e.Evidence = []api.EvidenceRef{}
	}
	if res.Valid && res.String != "" {
		e.Resolution = &api.Resolution{}
		if err := json.Unmarshal([]byte(res.String), e.Resolution); err != nil {
			return nil, fmt.Errorf("entry %s: resolution: %w", e.ID, err)
		}
		e.ClosedWith = e.Resolution.Entry
	}
	return e, nil
}

// loadOutlines reads the outline of every entry of a ticket, newest first.
func loadOutlines(ctx context.Context, q store.Queryer, ws int64, ticketID string) ([]*outline, error) {
	reason := "CASE WHEN en.state = '" + api.EntryClosed + "' THEN en.reason END"
	if guardKeptWords.Off() {
		reason = "en.reason"
	}
	rows, err := q.QueryContext(ctx, `SELECT en.id, en.type, en.state, en.target_entry_id, en.superseded_by, en.resolution, en.author_kind, en.confidence,
		en.created_seq, en.created_at, en.closed_at, `+reason+` FROM entry en WHERE en.workspace_id = ? AND en.ticket_id = ? ORDER BY en.created_seq DESC`, ws, ticketID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*outline
	for rows.Next() {
		e := &outline{}
		var target, sup, res, conf, why sql.NullString
		var closedAt sql.NullInt64
		if err := rows.Scan(&e.ID, &e.Type, &e.State, &target, &sup, &res, &e.AuthorKind, &conf, &e.CreatedSeq, &e.CreatedAt, &closedAt, &why); err != nil {
			return nil, err
		}
		e.Target, e.SupersededBy, e.Confidence, e.Reason, e.ClosedAt = target.String, sup.String, conf.String, why.String, closedAt.Int64
		if res.Valid && res.String != "" {
			var r struct {
				Entry string `json:"entry"`
			}
			if err := json.Unmarshal([]byte(res.String), &r); err != nil {
				return nil, fmt.Errorf("entry %s: resolution: %w", e.ID, err)
			}
			e.ClosedWith = r.Entry
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// loadOne reads one entry of a ticket, without its body; nil when the
// ticket has no such entry.
func loadOne(ctx context.Context, q store.Queryer, ws int64, ticketID, id string) (*entry, error) {
	e, err := scanMeta(q.QueryRowContext(ctx, "SELECT "+metaColumns+" FROM entry en WHERE en.workspace_id = ? AND en.ticket_id = ? AND en.id = ?",
		ws, ticketID, id))
	if store.IsNoRows(err) {
		return nil, nil
	}
	return e, err
}

// details are what a response shows of an entry beyond its outline: its
// row, the start of its body (or all of it), its author as its event
// recorded them (I4), the handle of whoever closed it, and whether its
// event was redacted.
type details struct {
	entry      *entry
	body       string
	actor      string
	closedBy   string
	bodyLength int
	redacted   bool
	// fileGone says a file it cites, or that file's name, was redacted.
	fileGone bool
}

// excerptChars is how much of a body a list row reads: more than a row can
// hold at the write limits.
const excerptChars = 400

// questionChars is how much of a question's body a list row reads, so its
// own words, ordered first, survive a block before them that runs to the
// excerpt's length (R290).
const questionChars = 4000

// loadDetails reads the details of the entries named, keyed by id: the
// body whole when whole, else its first excerptChars characters, a
// question's or a correction's first questionChars. Each must exist.
func loadDetails(ctx context.Context, q store.Queryer, ws int64, ids []string, whole bool) (map[string]*details, error) {
	out := map[string]*details{}
	if len(ids) == 0 {
		return out, nil
	}
	body := fmt.Sprintf("substr(en.body, 1, CASE WHEN en.type IN ('%s', '%s') THEN %d ELSE %d END)", api.EntryQuestion, api.EntryCorrection, questionChars, excerptChars)
	if whole {
		body = "en.body"
	}
	args := []any{ws}
	for _, id := range ids {
		args = append(args, id)
	}
	// The files it cites come first (CROSS JOIN): SQLite, which has no
	// statistics, would read the workspace's every event for each entry.
	files := "attachment_ref ar CROSS JOIN event f"
	if guardDetailsFilesFirst.Off() {
		files = "attachment_ref ar JOIN event f"
	}
	rows, err := q.QueryContext(ctx, `SELECT `+metaColumns+`, `+body+`, length(en.body), COALESCE(ev.actor, '{}'), COALESCE(p.handle, ''), COALESCE(ev.redacted, 0),
		CASE WHEN EXISTS (SELECT 1 FROM `+files+` WHERE f.workspace_id = ar.workspace_id AND f.object_id = ar.attachment_id
			AND ar.workspace_id = en.workspace_id AND ar.object = '`+RefObject+`' AND ar.object_id = en.id AND f.redacted = 1) THEN 1 ELSE 0 END
		FROM entry en LEFT JOIN event ev ON ev.workspace_id = en.workspace_id AND ev.seq = en.created_seq
		LEFT JOIN actor p ON p.id = en.closed_by
		WHERE en.workspace_id = ? AND en.id IN (`+placeholders(len(ids))+")", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		d := &details{}
		var gone, fileGone int64
		if d.entry, err = scanMeta(rows, &d.body, &d.bodyLength, &d.actor, &d.closedBy, &gone, &fileGone); err != nil {
			return nil, err
		}
		d.redacted, d.fileGone = gone != 0, fileGone != 0
		out[d.entry.ID] = d
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, id := range ids {
		if out[id] == nil {
			return nil, fmt.Errorf("entry %s: no row has it", id)
		}
	}
	return out, nil
}

// handleOf reads the handle from an event's actor JSON.
func handleOf(actorJSON string) string {
	var a struct {
		Handle string `json:"handle"`
	}
	_ = json.Unmarshal([]byte(actorJSON), &a)
	return a.Handle
}

// actorOf decodes an event's actor JSON into the API's compact actor.
func actorOf(actorJSON string) api.Actor {
	var a api.Actor
	_ = json.Unmarshal([]byte(actorJSON), &a)
	return api.Actor{Handle: a.Handle, Kind: a.Kind, Credential: a.Credential, Role: a.Role, HostLabel: a.HostLabel,
		HostLabelReported: a.HostLabelReported, Session: a.Session}
}

// view is a ticket's entries as a read sees them: by id, with the last
// current hand-off, so that each entry's collapse is worked out once.
type view struct {
	list []*outline // newest first
	byID map[string]*outline
	// lastHandoff is the newest current hand-off, or nil.
	lastHandoff *outline
	now         int64
	// corrections are the ticket's, by the entry each corrects, once
	// correction has read them.
	corrections map[string][]*outline
	// marked are its questions, by the entry each was answered with, once
	// givenTo has read them.
	marked map[string][]*outline
}

func newView(list []*outline, now int64) *view {
	v := &view{list: list, byID: make(map[string]*outline, len(list)), now: now}
	for _, e := range list {
		v.byID[e.ID] = e
		if e.Type == api.EntryHandoff && e.State == api.EntryCurrent && (v.lastHandoff == nil || e.CreatedSeq > v.lastHandoff.CreatedSeq) {
			v.lastHandoff = e
		}
	}
	return v
}

// why says why an entry collapsed to one line (slice 2a plan, section 2),
// or nil when it is current. Stored states: superseded (by a newer status,
// hand-off or same-key evidence, or a move naming its superseder; corrected
// when a correction did), resolved, declined, withdrawn, answered and
// closed (a question closed with its ticket). On read: an answer to a
// question already closed is a reply; a note
// or correction older than the last hand-off, or than 14 days, collapses.
// Actor is filled by the caller, from the closer's handle.
func (v *view) why(e *outline) *api.CollapseWhy {
	switch e.State {
	case api.EntrySuperseded:
		if guardCollapseWhy.Off() {
			return nil
		}
		w := &api.CollapseWhy{Reason: "superseded", By: e.SupersededBy, At: e.ClosedAt}
		if by := v.byID[e.SupersededBy]; by != nil && by.Type == api.EntryCorrection {
			w.Reason = "corrected"
		}
		return w
	case api.EntryOverridden, api.EntryReclassified:
		// A decision entry collapsed by an override or a reclassification
		// (slice 2b plan, section 3), naming the newer entry where one is
		// on this ticket.
		return &api.CollapseWhy{Reason: e.State, By: e.SupersededBy, At: e.ClosedAt}
	case api.EntryResolved, api.EntryDeclined, api.EntryWithdrawn, api.EntryAnswered, api.EntryClosed:
		// closed: a question closed with its ticket, Actor making the move
		// into State, which the close stored as its reason.
		w := &api.CollapseWhy{Reason: e.State, By: e.ClosedWith, At: e.ClosedAt}
		if e.State == api.EntryClosed {
			w.State = e.Reason
		}
		return w
	}
	if e.Type == api.EntryAnswer {
		q := v.byID[e.Target]
		if q != nil && q.Type == api.EntryQuestion && q.State != api.EntryOpen && q.ClosedWith != e.ID {
			by := q.ClosedWith
			if by == "" {
				by = q.ID
			}
			at := q.ClosedAt
			if e.CreatedAt > at {
				at = e.CreatedAt
			}
			return &api.CollapseWhy{Reason: "reply", By: by, At: at}
		}
	}
	if (e.Type == api.EntryNote || e.Type == api.EntryCorrection) && !guardAgedCollapse.Off() {
		if h := v.lastHandoff; h != nil && h.CreatedSeq > e.CreatedSeq {
			return &api.CollapseWhy{Reason: "before_handoff", By: h.ID, At: h.CreatedAt}
		}
		if age := AgedAfter.Milliseconds(); v.now-e.CreatedAt >= age {
			return &api.CollapseWhy{Reason: "aged", At: e.CreatedAt + age}
		}
	}
	return nil
}

// correction is question e's newest correction that is not withdrawn, or a
// correction of one of its corrections, as Corrections finds it: the entry
// whose words hold, also once e is answered. It is nil for any other entry,
// and when there is none.
func (v *view) correction(e *outline) *outline {
	if e.Type != api.EntryQuestion || guardListCorrection.Off() {
		return nil
	}
	var newest *outline
	v.eachCorrection(e, func(x *outline) {
		if x.State != api.EntryWithdrawn && (newest == nil || x.CreatedSeq > newest.CreatedSeq) {
			newest = x
		}
	})
	return newest
}

// eachCorrection gives each correction of e, and each of those.
func (v *view) eachCorrection(e *outline, each func(x *outline)) {
	if v.corrections == nil {
		v.corrections = map[string][]*outline{}
		for _, x := range v.list {
			if x.Type == api.EntryCorrection && x.Target != "" {
				v.corrections[x.Target] = append(v.corrections[x.Target], x)
			}
		}
	}
	for next := []string{e.ID}; len(next) > 0; next = next[1:] {
		for _, x := range v.corrections[next[0]] {
			next = append(next, x.ID)
			each(x)
		}
	}
}

// correctionOf is what a row says of correction x, whose details are d.
func correctionOf(x *outline, d *details) *api.CorrectionLine {
	c := &api.CorrectionLine{ID: x.ID, Seq: x.CreatedSeq, CreatedAt: x.CreatedAt}
	if d != nil {
		c.Author = handleOf(d.actor)
		c.Excerpt, c.Truncated = cutBytes(oneLine(mdref.OwnWordsFirst(d.body)), core.RowBudget)
		c.Truncated = c.Truncated || d.bodyLength > utf8.RuneCountInString(d.body)
	}
	return c
}

// severityRank orders severities by the config's list, most severe first;
// an unknown severity comes last.
func severityRank(cfg *workflow.Config) func(string) int {
	list := cfg.SeverityList()
	return func(s string) int {
		for i, x := range list {
			if x == s {
				return i
			}
		}
		return len(list)
	}
}

// sortFindings orders open findings most severe first, then oldest first.
func sortFindings(list []*entry, rank func(string) int) {
	sort.SliceStable(list, func(i, j int) bool {
		a, b := rank(list[i].Fields.Severity), rank(list[j].Fields.Severity)
		if a != b {
			return a < b
		}
		return list[i].CreatedSeq < list[j].CreatedSeq
	})
}

// loadConfig reads a workspace's config.
func loadConfig(ctx context.Context, q store.Queryer, ws int64) (*workflow.Config, error) {
	var raw string
	if err := q.QueryRowContext(ctx, "SELECT config FROM workspace WHERE id = ?", ws).Scan(&raw); err != nil {
		return nil, fmt.Errorf("workspace %d: %w", ws, err)
	}
	var cfg workflow.Config
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return nil, fmt.Errorf("workspace %d: config: %w", ws, err)
	}
	return &cfg, nil
}

func placeholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat("?, ", n), ", ")
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
