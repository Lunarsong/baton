package search

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strconv"
	"strings"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

var (
	guardSearchMember = guard.Declare("search_member",
		"the statement that finds tickets reads a workspace its caller is no member of")
	guardSearchTurns = guard.Declare("search_turns",
		"a server runs every search it is asked for at once")
	guardSearchTurnEach = guard.Declare("search_turn_each",
		"one caller's searches take every turn, and the other callers wait behind them")
	guardSearchLeave = guard.Declare("search_leave",
		"a search runs to its end after its caller has left")
	guardSearchNotLogged = guard.Declare("search_not_logged",
		"the words somebody searches for are logged")
	guardSearchFit = guard.Declare("search_fit",
		"a row of search.query is sent whole, whatever its size")
	guardSearchGoal = guard.Declare("search_goal",
		"a ticket found by its title or its key is a title alone, with nothing of what it is for")
)

// atOnce is how many searches run at once on a server: one reads a
// workspace's whole text when nobody wrote the word, up to a third of a
// second at 100 MB (R486). The next waits its turn and holds no connection.
// A caller has one at a time: a person who types leaves the older ones, which
// ends them, so the newest does not wait for them.
const atOnce = 2

// reading, set by a test, runs in a search that has its turn, on the
// context its statements run on.
var reading func(ctx context.Context, q store.Queryer) error

func bind(r *registry.Registry, d deps.Deps) {
	turns := core.NewTurns(atOnce)
	core.BindRead(r, "search.query", func(ctx context.Context, c *core.ReadCmd, in *api.SearchQueryIn) (*api.SearchQueryOut, error) {
		if guardSearchNotLogged.Off() && d.Logger != nil {
			d.Logger.Info("search.query", slog.String("words", in.Body.Words))
		}
		words := wordsOf(in.Body.Words)
		if len(words) == 0 {
			return nil, problem.Validation("words", "There is no word to search for; type at least one letter.")
		}
		offset, err := offsetOf(c.Actor, &in.Body)
		if err != nil {
			return nil, err
		}
		if !guardSearchTurns.Off() {
			who := c.Actor.ID
			if guardSearchTurnEach.Off() {
				who = fmt.Sprintf("%p", c)
			}
			done, err := c.TakeTurn(ctx, turns, who)
			if err != nil {
				return nil, err
			}
			defer done()
		}
		var out *api.SearchQueryOut
		err = c.Read(ctx, func(rctx context.Context, q store.Queryer) error {
			// Read goes on without its caller, as a short read may; a search
			// ends with it, since a person who types sends several. As with
			// core's long reads, PostgreSQL's connection then closes.
			rctx, stop := context.WithCancel(rctx)
			defer stop()
			if !guardSearchLeave.Off() {
				defer context.AfterFunc(ctx, stop)()
			}
			if reading != nil {
				if err := reading(rctx, q); err != nil {
					return err
				}
			}
			s := &query{ctx: rctx, q: q, actor: c.Actor, words: words, status: in.Body.Status}
			out, err = s.page(&in.Body, offset)
			return err
		})
		if err != nil && ctx.Err() != nil && !guardSearchLeave.Off() {
			return nil, ctx.Err()
		}
		return out, err
	})
}

// cursor is a page's position, opaque to the caller: how many rows earlier
// pages held, and the query's fingerprint, as decision.list's.
type cursor struct {
	Offset int    `json:"o"`
	Query  string `json:"q"`
}

func printOf(a *core.Actor, in *api.SearchBody) string {
	h := sha256.Sum256(canon.MustMarshal(map[string]any{"who": a.ID, "words": in.Words, "ws": in.WS, "status": in.Status}))
	return hex.EncodeToString(h[:6])
}

func offsetOf(a *core.Actor, in *api.SearchBody) (int, error) {
	if in.Cursor == "" {
		return 0, nil
	}
	var cu cursor
	b, err := base64.RawURLEncoding.DecodeString(in.Cursor)
	if err != nil || json.Unmarshal(b, &cu) != nil || cu.Offset <= 0 || cu.Offset > math.MaxInt32 {
		return 0, problem.Validation("cursor", "The cursor is not one this server issued; start again without it.")
	}
	if cu.Query != printOf(a, in) {
		return 0, problem.Validation("cursor", "The cursor belongs to another search; send the same words and filters, or start again without it.")
	}
	return cu.Offset, nil
}

// query is one search inside its read.
type query struct {
	ctx    context.Context
	q      store.Queryer
	actor  *core.Actor
	words  []word
	status string
	mine   map[string]bool // the keys of the caller's workspaces, archived ones too
}

// space is a workspace of the caller's.
type space struct {
	id  int64
	key string
	cfg workflow.Config
}

// hit is a ticket that has every word.
type hit struct {
	sp                    *space
	id, title, typ, state string
	number, seq, updated  int64
	in                    string // api.SearchInKey, api.SearchInTitle, or "" for any other place
}

// page finds the tickets after the first offset and shows them.
func (s *query) page(in *api.SearchBody, offset int) (*api.SearchQueryOut, error) {
	limit := in.Limit
	if limit <= 0 {
		limit = api.SearchLimit
	}
	spaces, err := s.spaces(in.WS)
	if err != nil {
		return nil, err
	}
	// sha-2 has a key's form and is none, so it finds sha-256. A key's form
	// is four letters at least, so the word may then stand inside another.
	for i, w := range s.words {
		if letters, _, _ := strings.Cut(strings.ToUpper(w.folded), "-"); w.key && !s.mine[letters] {
			s.words[i] = word{folded: w.folded}
		}
	}
	out := &api.SearchQueryOut{Rows: []api.SearchRow{}}
	for _, sp := range spaces {
		filled, err := Filled(s.ctx, s.q, sp.id)
		if err != nil {
			return nil, err
		}
		out.Filling = out.Filling || !filled
	}
	hits, err := s.find(spaces, offset+limit+1)
	if err != nil {
		return nil, err
	}
	hits = hits[min(offset, len(hits)):]
	more := len(hits) > limit
	hits = hits[:min(limit, len(hits))]
	// A row whose texts no longer have the words is left out, so each row
	// says how far the page goes with it.
	var upTo []int
	for i, h := range hits {
		row, ok, err := s.row(h)
		if err != nil {
			return nil, err
		}
		if ok {
			out.Rows, upTo = append(out.Rows, *row), append(upTo, offset+i+1)
		}
	}
	rows, print := out.Rows, printOf(s.actor, in)
	fill := func(k int) int {
		out.Rows, out.NextCursor = rows[:k], ""
		next := offset + len(hits)
		if k < len(rows) {
			next = upTo[k-1]
		}
		if more || k < len(rows) {
			b, _ := json.Marshal(cursor{next, print})
			out.NextCursor = base64.RawURLEncoding.EncodeToString(b)
		}
		return core.EncodedLen(out)
	}
	fill(core.FitPage(len(rows), core.PageBudget, fill))
	return out, nil
}

// spaces are the workspaces the search looks in: the one named, or every
// one of the caller's that its credential reaches and nobody archived. One
// the caller is not in answers as one that is not there, archived or not; an
// archived one of the caller's says so, to an operator too: nobody's search
// looks in one.
func (s *query) spaces(key string) ([]*space, error) {
	rows, err := s.q.QueryContext(s.ctx, `SELECT w.id, w.key, w.config, CASE WHEN `+core.LiveWorkspace("w")+` THEN 1 ELSE 0 END
		FROM membership m JOIN workspace w ON w.id = m.workspace_id WHERE m.actor_id = ? ORDER BY w.id`, s.actor.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	s.mine = map[string]bool{}
	var out []*space
	archived := false
	for rows.Next() {
		var sp space
		var cfg string
		var live int
		if err := rows.Scan(&sp.id, &sp.key, &cfg, &live); err != nil {
			return nil, err
		}
		if s.actor.Workspaces != nil && !slices.Contains(s.actor.Workspaces, sp.id) {
			continue
		}
		s.mine[sp.key] = true
		if key != "" && key != sp.key {
			continue
		}
		if live == 0 {
			archived = true
			continue
		}
		if err := json.Unmarshal([]byte(cfg), &sp.cfg); err != nil {
			return nil, fmt.Errorf("workspace %d: config: %w", sp.id, err)
		}
		out = append(out, &sp)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if key != "" && archived {
		return nil, problem.WorkspaceArchived(key)
	}
	if key != "" && len(out) == 0 {
		return nil, problem.NotFound("Workspace " + key)
	}
	return out, nil
}

const columns = "SELECT t.id, t.number, t.title, t.type, t.state, t.updated_seq, t.updated_at FROM ticket t WHERE t.workspace_id = "

// member is a workspace's id where the actor is a member of it, else no id,
// so a statement on it finds nothing. Its arguments are the two ids.
func member() string {
	if guardSearchMember.Off() {
		return "CASE WHEN ? = '' THEN 0 ELSE ? END"
	}
	return `(SELECT m.workspace_id FROM membership m JOIN workspace w ON w.id = m.workspace_id
		WHERE m.actor_id = ? AND m.workspace_id = ? AND ` + core.LiveWorkspace("w") + ")"
}

// walk is Walk for a caller and page by page: the tickets that have every
// one of n words, from the one changed last, or from the one after an
// updated_seq and number. Its arguments are member's, the sequence twice
// and the number, each word's Like, and how many. With titles each title
// must have them all: that is one row of each ticket, read by its key.
func walk(n int, titles bool) string {
	const of = " AND EXISTS (SELECT 1 FROM search_text s WHERE s.workspace_id = t.workspace_id AND s.ticket_id = t.id"
	const like, one = ` AND s.folded LIKE ? ESCAPE '\'`, " LIMIT 1 OFFSET 0)"
	found := strings.Repeat(of+like+one, n)
	if titles {
		found = of + " AND s.place = 'title' AND s.source_id = ''" + strings.Repeat(like, n) + one
	}
	return columns + member() + " AND t.updated_seq <= ? AND (t.updated_seq < ? OR t.number < ?)" + found +
		" ORDER BY t.updated_seq DESC, t.number DESC LIMIT ?"
}

// find returns the first need tickets: the ones whose key was typed, then
// those whose title has every word, then the rest. The titles are walked by
// themselves first, which reads one short row a ticket, and the texts only
// when the titles leave room. In each group the ticket changed last is
// first: a workspace's own are in the order of its sequence, and those of
// several workspaces are merged by the time.
func (s *query) find(spaces []*space, need int) ([]*hit, error) {
	out, err := s.keyed(spaces)
	if err != nil {
		return nil, err
	}
	keyed := map[string]bool{}
	for _, h := range out {
		keyed[h.id] = true
	}
	for _, titles := range []bool{true, false} {
		if len(out) >= need {
			break
		}
		lists := make([][]*hit, len(spaces))
		for i, sp := range spaces {
			if lists[i], err = s.walk(sp, titles, need-len(out), keyed); err != nil {
				return nil, err
			}
		}
		for len(out) < need {
			last := -1
			for i, l := range lists {
				if len(l) > 0 && (last < 0 || l[0].updated > lists[last][0].updated) {
					last = i
				}
			}
			if last < 0 {
				break
			}
			out, lists[last] = append(out, lists[last][0]), lists[last][1:]
		}
	}
	return out, nil
}

// walk finds need tickets of one workspace and one group, but those keyed.
func (s *query) walk(sp *space, titles bool, need int, keyed map[string]bool) ([]*hit, error) {
	// LIKE has found the other words where they may be, anywhere.
	starts := slices.DeleteFunc(slices.Clone(s.words), func(w word) bool { return !w.start })
	var out []*hit
	seq, number := int64(math.MaxInt64), int64(math.MaxInt64)
	for size := min(need, 1000); ; size = min(4*size, 1000) {
		args := []any{s.actor.ID, sp.id, seq, seq, number}
		for _, w := range s.words {
			args = append(args, Like(w.folded))
		}
		some, err := s.hits(sp, walk(len(s.words), titles), append(args, size)...)
		if err != nil {
			return nil, err
		}
		var rest []*hit
		for _, h := range some {
			seq, number = h.seq, h.number
			if keyed[h.id] || !s.wants(h) || (has(Fold(h.title), s.words) == len(s.words)) != titles {
				continue
			}
			if titles {
				h.in = api.SearchInTitle
			}
			rest = append(rest, h)
		}
		if !titles {
			if rest, err = s.there(sp, rest, starts); err != nil {
				return nil, err
			}
		}
		if out = append(out, rest...); len(out) >= need || len(some) < size {
			return out[:min(need, len(out))], nil
		}
	}
}

func (s *query) hits(sp *space, query string, args ...any) ([]*hit, error) {
	rows, err := s.q.QueryContext(s.ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*hit
	for rows.Next() {
		h := &hit{sp: sp}
		if err := rows.Scan(&h.id, &h.number, &h.title, &h.typ, &h.state, &h.seq, &h.updated); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// closedAs is the category of a done or a closed state, else "".
func (h *hit) closedAs() string {
	st, ok := h.sp.cfg.ForType(h.typ).StateByName(h.state)
	if ok && (st.Category == workflow.CategoryDone || st.Category == workflow.CategoryClosed) {
		return st.Category
	}
	return ""
}

func (s *query) wants(h *hit) bool {
	switch s.status {
	case api.SearchOpen:
		return h.closedAs() == ""
	case api.SearchClosed:
		return h.closedAs() != ""
	}
	return true
}

// likes is a condition that a row has one of the words, and its arguments.
func likes(words []word) (string, []any) {
	var args []any
	for _, w := range words {
		args = append(args, Like(w.folded))
	}
	return "(" + strings.TrimSuffix(strings.Repeat(`s.folded LIKE ? ESCAPE '\' OR `, len(words)), " OR ") + ")", args
}

// there keeps the tickets that have each of the words as it must be there:
// at the start of a word, if it is short or a key.
func (s *query) there(sp *space, hits []*hit, words []word) ([]*hit, error) {
	if len(words) == 0 || len(hits) == 0 {
		return hits, nil
	}
	args := []any{sp.id}
	for _, h := range hits {
		args = append(args, h.id)
	}
	cond, more := likes(words)
	rows, err := s.q.QueryContext(s.ctx, "SELECT s.ticket_id, s.folded FROM search_text s WHERE s.workspace_id = ? AND s.ticket_id IN (?"+
		strings.Repeat(", ?", len(hits)-1)+") AND "+cond, append(args, more...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	left := map[string][]word{}
	for _, h := range hits {
		left[h.id] = words
	}
	for rows.Next() {
		var id, folded string
		if err := rows.Scan(&id, &folded); err != nil {
			return nil, err
		}
		if len(left[id]) > 0 {
			left[id] = slices.DeleteFunc(slices.Clone(left[id]), func(w word) bool { return w.in(folded) >= 0 })
		}
	}
	return slices.DeleteFunc(hits, func(h *hit) bool { return len(left[h.id]) > 0 }), rows.Err()
}

// keyed finds the tickets whose keys were typed, in the order typed among
// the words, each only if it has the other words.
func (s *query) keyed(spaces []*space) ([]*hit, error) {
	var out []*hit
	for i, w := range s.words {
		if !w.key {
			continue
		}
		key, number, _ := strings.Cut(strings.ToUpper(w.folded), "-")
		at := slices.IndexFunc(spaces, func(sp *space) bool { return sp.key == key })
		n, err := strconv.ParseInt(number, 10, 64)
		if at < 0 || err != nil {
			continue
		}
		sp := spaces[at]
		some, err := s.hits(sp, columns+member()+" AND t.number = ?", s.actor.ID, sp.id, n)
		if err != nil {
			return nil, err
		}
		some = slices.DeleteFunc(some, func(h *hit) bool { return !s.wants(h) })
		if some, err = s.there(sp, some, slices.Delete(slices.Clone(s.words), i, i+1)); err != nil {
			return nil, err
		}
		for _, h := range some {
			h.in = api.SearchInKey
			out = append(out, h)
		}
	}
	return out, nil
}

// place is one text of a ticket and how many of the words it has.
type place struct {
	at  At
	in  string // SearchRow.In
	n   int
	seq int64 // when an entry or a step was written
}

const inDroppedStep = "dropped step"

// inWords is a place as SearchRow.In says it, where that is another word.
var inWords = map[string]string{PlaceNextStep: "next step", PlaceEntryField: PlaceEntry, PlaceFields: "field"}

// order is which place a row shows among those with as many of the words:
// what the ticket says of itself now, then its newest entry; its title, which
// the row has anyway, last.
var order = []string{PlaceGoal, PlaceStatus, "next step", PlaceNotes, "field", PlaceEntry, PlaceStep, inDroppedStep, PlaceTitle}

// row shows a hit: the place that has the most of the words, and its
// sentence from the ticket's own text, read now. It reports false when that
// text does not have them.
func (s *query) row(h *hit) (*api.SearchRow, bool, error) {
	r := &api.SearchRow{Key: h.sp.key + "-" + strconv.FormatInt(h.number, 10), Title: h.title, State: h.state,
		ClosedAs: h.closedAs(), UpdatedAt: h.updated, In: h.in}
	var texts map[At][]string
	if h.in == "" {
		best, err := s.best(h)
		if err != nil || best == nil {
			return nil, false, err
		}
		object := map[string]string{PlaceEntry: ticket.TextEntry, PlaceEntryField: ticket.TextEntry, PlaceStep: ticket.TextItem}[best.at.Place]
		if object == "" {
			object = ticket.TextTicket
		}
		if texts, err = Source(s.ctx, s.q, h.sp.id, object, h.id, best.at.ID); err != nil {
			return nil, false, err
		}
		most := 0
		for _, text := range texts[best.at] {
			if n := has(Fold(text), s.words); n > most {
				r.Text, most = sentence(text, s.words, api.SearchTextMax), n
			}
		}
		if most == 0 {
			return nil, false, nil
		}
		r.In, r.ID = best.in, best.at.ID
		switch r.In {
		case api.SearchInTitle:
			r.Text = "" // the row has it
		case inDroppedStep:
			r.ID = "" // no page of a ticket lists it, so there is no line to link to
		}
		if object == ticket.TextEntry {
			var why string
			if err := s.q.QueryRowContext(s.ctx, `SELECT e.type, e.state, COALESCE(a.handle, ''), e.created_at, COALESCE(e.reason, '') FROM entry e LEFT JOIN actor a ON a.id = e.author_id
				WHERE e.workspace_id = ? AND e.id = ?`, h.sp.id, r.ID).Scan(&r.Type, &r.EntryState, &r.By, &r.At, &why); err != nil {
				return nil, false, err
			}
			if best.at.Place == PlaceEntryField && r.Text == sentence(why, s.words, api.SearchTextMax) {
				r.By, r.At = "", 0 // another may have written why it was declined, and later
			}
			if r.EntryState == "current" || r.EntryState == "open" {
				r.EntryState = ""
			}
		}
	}
	if !guardSearchFit.Off() {
		title := r.Title
		fitRow(r)
		if r.Title != title && r.In == api.SearchInTitle {
			r.Text = sentence(title, s.words, api.SearchTextMax)
			fitRow(r)
		}
	}
	if r.Text == "" && !guardSearchGoal.Off() {
		if texts == nil { // found by its key; a title was read with its goal
			var err error
			if texts, err = Source(s.ctx, s.q, h.sp.id, ticket.TextTicket, h.id, ""); err != nil {
				return nil, false, err
			}
		}
		for _, goal := range texts[At{Place: PlaceGoal}] {
			r.Goal = opening(goal, min(api.SearchTextMax, api.SearchRowBudget-core.EncodedLen(r)-len(`,"goal":""`)))
		}
	}
	return r, true, nil
}

// best is the place of a ticket that has the most of the words.
func (s *query) best(h *hit) (*place, error) {
	cond, args := likes(s.words)
	rows, err := s.q.QueryContext(s.ctx, `SELECT s.place, s.source_id, s.folded, COALESCE(e.created_seq, i.created_seq, 0), COALESCE(i.state, '')
		FROM search_text s
		LEFT JOIN entry e ON e.workspace_id = s.workspace_id AND e.id = s.source_id
		LEFT JOIN item i ON i.workspace_id = s.workspace_id AND i.id = s.source_id
		WHERE s.workspace_id = ? AND s.ticket_id = ? AND `+cond, append([]any{h.sp.id, h.id}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var best *place
	for rows.Next() {
		var p place
		var folded, step string
		if err := rows.Scan(&p.at.Place, &p.at.ID, &folded, &p.seq, &step); err != nil {
			return nil, err
		}
		if p.in = p.at.Place; inWords[p.in] != "" {
			p.in = inWords[p.in]
		} else if step == api.ItemDropped {
			p.in = inDroppedStep
		}
		if p.n = has(folded, s.words); p.n > 0 && (best == nil || p.before(best)) {
			best = &p
		}
	}
	return best, rows.Err()
}

func (p *place) before(o *place) bool {
	if p.n != o.n {
		return p.n > o.n
	}
	if a, b := slices.Index(order, p.in), slices.Index(order, o.in); a != b {
		return a < b
	}
	return p.seq > o.seq || p.seq == o.seq && p.at.ID > o.at.ID
}
