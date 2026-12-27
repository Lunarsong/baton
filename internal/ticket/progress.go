package ticket

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/workflow"
)

// What was built (BAT-66): progress.get reads what a workspace finished in
// one of the reader's days. A finished ticket has a row when a person
// approved or closed it or a picture shows its result; any other is
// technical, and counted. The rule reads what happened, never the ticket's
// template or the workspace's settings.
const (
	// progressDayMax is the longest day: 25 hours where clocks go back, and
	// one to spare.
	progressDayMax = 26 * time.Hour
	// progressTitleBytes is what a project's title is cut to beside its key.
	progressTitleBytes = 90
)

var (
	guardProgressPictures = guard.Declare("progress_result_pictures",
		"the Progress page shows a picture of what might be built (a decision's option, an arc's fields.pictures, a step's detail) as what was built")
	guardProgressPerson = guard.Declare("progress_by_person",
		"the Progress page reads an approve move an agent made as a person's, so technical tickets fill the page as rows")
)

// finishedTicket is one ticket of a day.
type finishedTicket struct {
	id, typ, title, parent string
	number, at, seq        int64
	// arc is the key of its project, an arc's its own, and arcNumber its
	// number; "" and 0 in no project.
	arc       string
	arcNumber int64
	isArc     bool
	// moved says a move finished it; byPerson that a person decided it, by
	// the handle person: approved it, when approved, else closed it.
	moved, approved, byPerson bool
	person                    string
	pictures                  []api.AttachmentInfo
	more                      int
}

// shown says the ticket has a row.
func (f *finishedTicket) shown() bool { return f.isArc || f.byPerson || len(f.pictures) > 0 }

// progressGroup is what one project finished in the day; key is "" for no
// project.
type progressGroup struct {
	key                 string
	number              int64
	finished, technical int
}

// rank is where the group stands in order, compared number by number: no
// project last, then for the order by project those with a row and those
// that finished most, for the order by pictures those with most technical
// tickets.
func (g *progressGroup) rank(order string) []int64 {
	none, quiet := int64(0), int64(0)
	if g.key == "" {
		none = 1
	}
	if g.finished == g.technical {
		quiet = 1
	}
	if order != api.ProgressByProject {
		quiet = -int64(g.technical)
	}
	return []int64{none, quiet, -int64(g.finished), g.number}
}

// progressCursor carries on after the row whose place is Key, in the day
// as of AsOf.
type progressCursor struct {
	AsOf  int64   `json:"a"`
	Key   []int64 `json:"k"`
	Query string  `json:"q"`
}

func (cu progressCursor) encode() string {
	b, _ := json.Marshal(cu)
	return base64.RawURLEncoding.EncodeToString(b)
}

// progressDay checks the day's bounds and answers them in UTC milliseconds.
func progressDay(in *api.ProgressGetIn) (from, until int64, err error) {
	bound := func(name, value string) (time.Time, error) {
		at, err := time.Parse(time.RFC3339Nano, value)
		if err != nil {
			return at, problem.Validation(name, name+" is an RFC 3339 time, such as 2026-11-02T00:00:00+01:00.")
		}
		return at, nil
	}
	start, err := bound("from", in.From)
	if err != nil {
		return 0, 0, err
	}
	end, err := bound("until", in.Until)
	if err != nil {
		return 0, 0, err
	}
	if long := end.Sub(start); long <= 0 || long > progressDayMax {
		return 0, 0, problem.Validation("until", "until is after from, and at most 26 hours after it: progress.get reads one day.")
	}
	return start.UnixMilli(), end.UnixMilli(), nil
}

// getProgress is progress.get.
func getProgress(ctx context.Context, c *core.ReadCmd, in *api.ProgressGetIn) (*api.ProgressGetOut, error) {
	return progressThrough(ctx, c, in, c.Read)
}

// progressThrough is getProgress with its read run by read, c.Read or a
// test's, which counts the statements: at most eight, whatever the day
// holds, since each reads the whole day by its condition.
func progressThrough(ctx context.Context, c *core.ReadCmd, in *api.ProgressGetIn,
	read func(context.Context, func(context.Context, store.Queryer) error) error) (*api.ProgressGetOut, error) {
	from, until, err := progressDay(in)
	if err != nil {
		return nil, err
	}
	limit := in.Limit
	if limit <= 0 {
		limit = api.ProgressRowsDefault
	}
	limit = min(limit, api.ProgressRowsMax)
	print := printOf(map[string]any{"ws": c.WSKey, "from": from, "until": until, "arc": in.Arc, "part": in.Part, "order": in.Order})
	var cu progressCursor
	if in.Cursor != "" {
		b, err := base64.RawURLEncoding.DecodeString(in.Cursor)
		if err != nil || json.Unmarshal(b, &cu) != nil {
			return nil, problem.Validation("cursor", "The cursor is not one this server issued; start again without it.")
		}
		if cu.Query != print {
			return nil, problem.Validation("cursor", "The cursor belongs to a query with other parameters; send the same ones, or start again without it.")
		}
	}
	var out *api.ProgressGetOut
	err = read(ctx, func(ctx context.Context, q store.Queryer) error {
		sp, err := loadSpace(ctx, q, c.WS)
		if err != nil {
			return err
		}
		out = &api.ProgressGetOut{Rows: []api.ProgressRow{}, Projects: []api.ProgressProject{}, AsOfSeq: sp.EventSeq}
		if in.Cursor != "" {
			out.AsOfSeq = cu.AsOf
		}
		done, args, tree, err := finishedCond(ctx, q, sp, in.Arc)
		if err != nil || done == "" {
			return err
		}
		if err := q.QueryRowContext(ctx, "SELECT COALESCE(MAX(t.state_entered_at), 0) FROM ticket t WHERE "+done+" AND t.state_entered_at < ?",
			append(slices.Clone(args), from)...).Scan(&out.EarlierAt); err != nil {
			return err
		}
		day, err := finishedIn(ctx, q, sp, tree, done+" AND t.state_entered_at >= ? AND t.state_entered_at < ? AND t.state_entered_seq <= ?",
			append(slices.Clone(args), from, until, out.AsOfSeq))
		if err != nil || len(day) == 0 {
			return err
		}
		return progressPage(ctx, q, sp, in, limit, day, cu.Key, print, out)
	})
	return out, err
}

// finishedCond is the condition on ticket t that it is done in its own
// type's workflow, and of project arc when that is not "" (none: in no
// project), with its arguments; "" where nothing can match. It answers the
// arc tree it read for arc, or nil.
func finishedCond(ctx context.Context, q store.Queryer, sp *space, arc string) (string, []any, *ArcTree, error) {
	cond, args := InStates(&sp.Config, workflow.CategoryDone)
	if cond == "" {
		return "", nil, nil, nil
	}
	// The done states of both workflows, named once outside InStates' OR, so
	// that SQLite reads them by ticket_state and not the whole workspace.
	states := statesIn(&sp.Config, workflow.CategoryDone)
	for _, name := range statesIn(sp.Config.ForType(sp.Config.ArcType()), workflow.CategoryDone) {
		if !slices.Contains(states, name) {
			states = append(states, name)
		}
	}
	where := []string{"t.workspace_id = ?", "t.state IN (" + placeholders(len(states)) + ")", cond}
	args = append(append([]any{sp.ID}, toAny(states)...), args...)
	if arc == "" {
		return strings.Join(where, " AND "), args, nil, nil
	}
	tree, err := arcTreeOf(ctx, q, sp.ID, sp.Key, sp.Config.ArcType(), "")
	if err != nil {
		return "", nil, nil, err
	}
	if arc == arcNone {
		where, args, _ = arcFilter(tree, arc, where, args)
		return strings.Join(where, " AND "), args, tree, nil
	}
	id, _, ok := tree.Arc(arc)
	if !ok {
		return "", nil, nil, nil
	}
	// The arc itself, and the tickets under it: an arc under it is a
	// project of its own.
	under := tree.Holders(arc)
	where = append(where, "(t.id = ? OR (t.type <> ? AND t.parent_id IN ("+placeholders(len(under))+")))")
	return strings.Join(where, " AND "), append(append(args, id, sp.Config.ArcType()), toAny(under)...), tree, nil
}

// finishedIn reads the tickets the condition day matches, each with its
// project, who approved it and its pictures of the result. tree is the arc
// tree when the caller has read it.
func finishedIn(ctx context.Context, q store.Queryer, sp *space, tree *ArcTree, day string, args []any) ([]*finishedTicket, error) {
	var list []*finishedTicket
	byID := map[string]*finishedTicket{}
	var parents []string
	above := map[string]bool{"": true}
	err := eachRow(ctx, q, "SELECT t.id, t.number, t.type, t.title, t.state_entered_at, t.state_entered_seq, COALESCE(t.parent_id, '') FROM ticket t WHERE "+day,
		args, func(rows *sql.Rows) error {
			f := &finishedTicket{}
			if err := rows.Scan(&f.id, &f.number, &f.typ, &f.title, &f.at, &f.seq, &f.parent); err != nil {
				return err
			}
			f.isArc = f.typ == sp.Config.ArcType()
			list, byID[f.id] = append(list, f), f
			if !f.isArc && !above[f.parent] {
				above[f.parent] = true
				parents = append(parents, f.parent)
			}
			return nil
		})
	if err != nil || len(list) == 0 {
		return nil, err
	}
	if tree == nil {
		if tree, err = readArcsAbove(ctx, q, sp.ID, sp.Key, sp.Config.ArcType(), parents); err != nil {
			return nil, err
		}
	}
	for _, f := range list {
		if f.isArc {
			f.arc, f.arcNumber = sp.Key+"-"+strconv.FormatInt(f.number, 10), f.number
		} else if f.arc = tree.Above(f.parent); f.arc != "" {
			f.arcNumber = tree.byID[tree.byKey[f.arc]].number
		}
	}
	if err := readApprovers(ctx, q, sp, byID, day, args); err != nil {
		return nil, err
	}
	return list, readResultPictures(ctx, q, sp, byID, day, args)
}

// readApprovers says of each ticket of the day who decided it: whoever made
// the approve move of the result it stands on (approvalJudge), or wrote the
// review that made it, or, with no such move,
// whoever finished it, whose move approves where it names the review it
// passed on. A ticket no move finished has nobody. An
// approve move is made by a person or an agent, and its name says neither.
func readApprovers(ctx context.Context, q store.Queryer, sp *space, byID map[string]*finishedTicket, day string, args []any) error {
	judged := map[string]bool{}
	judges := map[string]*approvalJudge{}
	return eachRow(ctx, q, `SELECT e.object_id, e.seq, e.actor_kind, e.actor, e.payload FROM event e WHERE e.workspace_id = ? AND e.type || '' = ?
		AND e.object_id IN (SELECT t.id FROM ticket t WHERE `+day+`) ORDER BY e.object_id, e.seq DESC`,
		append([]any{sp.ID, EventTransitioned}, args...), func(rows *sql.Rows) error {
			var id, kind, actor, payload string
			var seq int64
			if err := rows.Scan(&id, &seq, &kind, &actor, &payload); err != nil {
				return err
			}
			f := byID[id]
			if f == nil || judged[id] {
				return nil
			}
			var p struct {
				From, To, Review string
				Reviewer         *Reviewer
			}
			if json.Unmarshal([]byte(payload), &p) != nil {
				return nil
			}
			j := judges[id]
			if j == nil {
				j = &approvalJudge{wc: sp.forType(f.typ), result: true}
				judges[id] = j
			}
			approves, ends := j.read(p.From, p.To)
			judged[id] = approves || ends
			if approves || seq == f.seq {
				f.moved, f.approved = true, approves || p.Review != ""
				f.byPerson = kind == core.KindHuman || approves && guardProgressPerson.Off()
				f.person = eventActor(actor, true).Handle
				// An approval by review is the system's move: who decided is
				// the review's author, whom it names (BAT-249).
				if p.Reviewer != nil {
					f.byPerson, f.person = p.Reviewer.Kind == core.KindHuman, p.Reviewer.Handle
				}
			}
			return nil
		})
}

// notTheResult leaves out of attachments a the pictures of what might be
// built: those a decision or its answer cites and an arc's fields.pictures
// (PicturesRefObject), by their references, and those a step's detail
// shows, by its text. r.seq, always above 0, is in no index, and the
// object's name is read past its own: SQLite then reads a picture's few
// references by attachment_ref_attachment, never the workspace's from the
// primary key alone (resultPictureSQL).
const notTheResult = ` AND NOT EXISTS (SELECT 1 FROM attachment_ref r WHERE r.workspace_id = a.workspace_id AND r.attachment_id = a.id AND r.seq > 0
		AND (r.object || '') IN ('decision', 'decision_answer', '` + PicturesRefObject + `'))
	AND NOT EXISTS (SELECT 1 FROM item i WHERE i.workspace_id = a.workspace_id AND i.ticket_id = a.ticket_id AND i.detail LIKE '%' || a.id || '%')`

// readResultPictures gives each ticket of the day its newest pictures of
// the result, and counts the rest: its live images, less notTheResult's.
func readResultPictures(ctx context.Context, q store.Queryer, sp *space, byID map[string]*finishedTicket, day string, args []any) error {
	result := notTheResult
	if guardProgressPictures.Off() {
		result = ""
	}
	return eachRow(ctx, q, `SELECT a.ticket_id, a.id, a.blob_sha256, a.filename, COALESCE(b.thumb_state, '') FROM attachment a
		LEFT JOIN blob b ON b.workspace_id = a.workspace_id AND b.sha256 = a.blob_sha256
		WHERE a.workspace_id = ? AND a.kind = 'image' AND a.withdrawn_at IS NULL AND a.redacted_at IS NULL
		AND a.ticket_id IN (SELECT t.id FROM ticket t WHERE `+day+`)`+result+` ORDER BY a.created_seq DESC, a.id DESC`,
		append([]any{sp.ID}, args...), func(rows *sql.Rows) error {
			var ticket, sha, name, thumb string
			var at api.AttachmentInfo
			if err := rows.Scan(&ticket, &at.ID, &sha, &name, &thumb); err != nil {
				return err
			}
			f := byID[ticket]
			if f == nil {
				return nil
			}
			if len(f.pictures) == api.ProgressPicturesMax {
				f.more++
				return nil
			}
			at.Ticket, at.State, at.SHA256 = sp.Key+"-"+strconv.FormatInt(f.number, 10), "ready", api.HashPrefix(sha)
			if thumb == "pending" || thumb == "no_preview" {
				at.State = thumb
			}
			cut := false
			if at.Filename, cut = core.CutRunes(name, core.RefNameCompact); cut {
				at.Filename += core.Ellipsis
			}
			f.pictures = append(f.pictures, at)
			return nil
		})
}

// progressPage counts the day and lays out the page of its part that
// follows the row placed at after, in the order asked for.
func progressPage(ctx context.Context, q store.Queryer, sp *space, in *api.ProgressGetIn, limit int, day []*finishedTicket, after []int64, print string, out *api.ProgressGetOut) error {
	groups := map[string]*progressGroup{}
	for _, f := range day {
		g := groups[f.arc]
		if g == nil {
			g = &progressGroup{key: f.arc, number: f.arcNumber}
			groups[f.arc] = g
		}
		g.finished++
		out.Total++
		if !f.shown() {
			g.technical++
			out.Technical++
		}
	}
	// place is where a ticket stands in the part, compared number by number.
	// One project's rows leave out its rank, which a ticket reopened between
	// two pages changes.
	technical := in.Part == api.ProgressTechnical
	place := func(f *finishedTicket) []int64 {
		var at []int64
		if in.Arc == "" && (technical || in.Order == api.ProgressByProject) {
			at = groups[f.arc].rank(in.Order)
		}
		plain := int64(0)
		if len(f.pictures) == 0 {
			plain = 1
		}
		return append(at, plain, -f.seq)
	}
	var part []*finishedTicket
	for _, f := range day {
		if f.shown() != technical && slices.Compare(place(f), after) > 0 {
			part = append(part, f)
		}
	}
	slices.SortFunc(part, func(a, b *finishedTicket) int { return slices.Compare(place(a), place(b)) })
	page := part[:min(limit, len(part))]

	// The projects named: the first few, and no project when it has any.
	order := make([]*progressGroup, 0, len(groups))
	for _, g := range groups {
		order = append(order, g)
	}
	slices.SortFunc(order, func(a, b *progressGroup) int { return slices.Compare(a.rank(in.Order), b.rank(in.Order)) })
	var named []*progressGroup
	for i, g := range order {
		if i < api.ProgressProjectsMax || g.key == "" {
			named = append(named, g)
			continue
		}
		if out.MoreProjects == nil {
			out.MoreProjects = &api.ProgressMore{}
		}
		out.MoreProjects.Projects++
		out.MoreProjects.Finished += g.finished
		out.MoreProjects.Technical += g.technical
	}
	titles, err := progressTitles(ctx, q, sp, named, page)
	if err != nil {
		return err
	}
	for _, g := range named {
		out.Projects = append(out.Projects, api.ProgressProject{Key: g.key, Title: titles[g.number], Finished: g.finished, Technical: g.technical})
	}
	goals := map[string]string{}
	if !technical {
		if goals, err = progressGoals(ctx, q, sp, page); err != nil {
			return err
		}
	}
	rows := make([]api.ProgressRow, 0, len(page))
	for _, f := range page {
		row := api.ProgressRow{Key: sp.Key + "-" + strconv.FormatInt(f.number, 10), Title: f.title, Type: f.typ, ArcFinished: f.isArc, At: f.at,
			Approved: f.approved, Pictures: f.pictures, PicturesMore: f.more}
		if f.byPerson {
			row.Passed, row.By = api.PassedByPerson, f.person
		} else if f.moved {
			row.Passed = api.PassedByAgents
		}
		if f.arc != "" {
			row.Arc = &api.ProgressArc{Key: f.arc, Title: titles[f.arcNumber]}
		}
		row.Line, _ = core.CutWords(firstSentence(goals[f.id]), api.ProgressLineMax)
		fitProgressRow(&row)
		rows = append(rows, row)
	}
	// A page stops at core.PageBudget bytes as well as at limit.
	cut := func(p *api.ProgressGetOut, k int) {
		p.Rows, p.RowsMore, p.NextCursor = rows[:k], len(part)-k, ""
		if p.RowsMore > 0 {
			p.NextCursor = progressCursor{AsOf: out.AsOfSeq, Key: place(page[k-1]), Query: print}.encode()
		}
	}
	cut(out, core.FitPage(len(rows), core.PageBudget, func(k int) int {
		p := *out
		cut(&p, k)
		return core.EncodedLen(&p)
	}))
	return nil
}

// progressTitles reads the titles of the arcs the day names and the page's
// rows are under, by number, each cut to progressTitleBytes.
func progressTitles(ctx context.Context, q store.Queryer, sp *space, named []*progressGroup, page []*finishedTicket) (map[int64]string, error) {
	out := map[int64]string{0: ""}
	args := []any{sp.ID}
	want := func(number int64) {
		if _, ok := out[number]; !ok {
			out[number] = ""
			args = append(args, number)
		}
	}
	for _, g := range named {
		want(g.number)
	}
	for _, f := range page {
		want(f.arcNumber)
	}
	if len(args) == 1 {
		return out, nil
	}
	return out, eachRow(ctx, q, "SELECT number, title FROM ticket WHERE workspace_id = ? AND number IN ("+placeholders(len(args)-1)+")", args, func(rows *sql.Rows) error {
		var number int64
		var title string
		if err := rows.Scan(&number, &title); err != nil {
			return err
		}
		out[number], _ = core.CutText(title, progressTitleBytes)
		return nil
	})
}

// progressGoals reads the goals of a page's tickets, by id.
func progressGoals(ctx context.Context, q store.Queryer, sp *space, page []*finishedTicket) (map[string]string, error) {
	out := map[string]string{}
	if len(page) == 0 {
		return out, nil
	}
	args := []any{sp.ID}
	for _, f := range page {
		args = append(args, f.id)
	}
	return out, eachRow(ctx, q, "SELECT ticket_id, goal FROM summary WHERE workspace_id = ? AND ticket_id IN ("+placeholders(len(page))+")", args, func(rows *sql.Rows) error {
		var id, goal string
		if err := rows.Scan(&id, &goal); err != nil {
			return err
		}
		out[id] = goal
		return nil
	})
}

// eachRow reads query's rows, scan taking each.
func eachRow(ctx context.Context, q store.Queryer, query string, args []any, scan func(*sql.Rows) error) error {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// firstSentence is the first sentence of a text's first paragraph, on one
// line. A sentence ends at a full stop, question or exclamation mark with a
// space after it, and not before a small letter, as in "e.g. a cart", nor
// after a list's number at its start.
func firstSentence(text string) string {
	first, _, _ := strings.Cut(strings.TrimSpace(text), "\n\n")
	s := strings.Join(strings.Fields(first), " ")
	for i := len(s) - len(strings.TrimLeft(s, "0123456789")) + 1; i+2 < len(s); i++ {
		if strings.IndexByte(".!?", s[i]) < 0 || s[i+1] != ' ' {
			continue
		}
		if next, _ := utf8.DecodeRuneInString(s[i+2:]); !unicode.IsLower(next) {
			return s[:i+1]
		}
	}
	return s
}

// fitProgressRow cuts a row to its budget: its pictures' file names first,
// then its line, its title and its project's title.
func fitProgressRow(row *api.ProgressRow) {
	core.Fit(func() int { return core.EncodedLen(row) }, api.ProgressRowBudget, &row.Truncated,
		func() {
			row.Pictures = slices.Clone(row.Pictures)
			for i := range row.Pictures {
				core.Cut(&row.Pictures[i].Filename, core.NameBytes)
			}
		},
		func() { core.Cut(&row.Line, 2*api.ProgressLineMax) },
		func() { core.Cut(&row.Title, 2*api.ProgressLineMax) },
		func() {
			core.Cut(&row.Line, api.ProgressLineMax)
			core.Cut(&row.Title, api.ProgressLineMax)
			core.Cut(&row.Type, core.DisplayBytes)
		},
		func() {
			if row.Arc != nil {
				arc := *row.Arc
				core.Cut(&arc.Title, core.DisplayBytes)
				row.Arc = &arc
			}
			core.Cut(&row.Line, core.DisplayBytes)
		})
}
