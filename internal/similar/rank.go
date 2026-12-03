package similar

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

// Ranking (design section 3): score = 100 × min(1, 0.7·L + S). L is BM25F
// over the profile's fields divided by the query's score against itself,
// not clamped on its own: a ticket holding the query's words more
// strongly than the query passes 1, so a strong text match can pass 70
// and candidates keep their order (R433). S adds 0.6 for the same fingerprint, 0.3 for a test or commit, 0.2 per
// shared path up to 0.4 (a shared directory alone 0.1), and 0.05 per label
// up to 0.1. The weights are fixed until slice 5.
const (
	weightL      = 0.7
	sFingerprint = 0.6
	sTestCommit  = 0.3
	sPath        = 0.2
	sPathMax     = 0.4
	sDir         = 0.1
	sLabel       = 0.05
	sLabelMax    = 0.1
)

// The limits of ticket.similar's rows.
const (
	limitDefault = 10
	limitMax     = 20
	whyMax       = 3
	// onlyBatch is how many ticket ids one of Rescore's signal reads names.
	onlyBatch = 256
)

// rankQuery is a query as the ranker reads it.
type rankQuery struct {
	fields  [nFields][]string // the query as a document, for its own score
	terms   []string          // distinct, sorted
	signals []signalRow
	forID   string
	all     bool
	limit   int
	only    map[string]bool // Rescore: rank only these tickets
	pull    bool            // ticket.similar, a pull surface: decisions about both count
}

// sDecision is what a decision blocking or about both tickets adds, on
// pull surfaces only (plan section 3).
const sDecision = 0.1

// decisionBoost adds sDecision and a why to each candidate that a
// decision blocks (an open decision wait) or is about together with the
// for ticket, once whatever the number of such decisions.
func decisionBoost(ctx context.Context, q store.Queryer, ws int64, forID string, cands map[string]*candidate) error {
	if len(cands) == 0 {
		return nil
	}
	rows, err := q.QueryContext(ctx, `SELECT x.ticket_id, w.key, d.number FROM (
			SELECT ticket_id, decision_id FROM decision_about WHERE workspace_id = ?
			UNION SELECT ticket_id, target FROM wait WHERE workspace_id = ? AND kind = 'decision' AND state = 'open') x
		JOIN (SELECT decision_id FROM decision_about WHERE workspace_id = ? AND ticket_id = ?
			UNION SELECT target FROM wait WHERE workspace_id = ? AND ticket_id = ? AND kind = 'decision' AND state = 'open') f
			ON f.decision_id = x.decision_id
		JOIN decision d ON d.workspace_id = ? AND d.id = x.decision_id
		JOIN workspace w ON w.id = d.workspace_id
		WHERE x.ticket_id <> ? ORDER BY x.ticket_id, d.number`, ws, ws, ws, forID, ws, forID, ws, forID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, key string
		var n int64
		if err := rows.Scan(&id, &key, &n); err != nil {
			return err
		}
		if c := cands[id]; c != nil && !c.decided {
			c.decided = true
			c.s += sDecision
			c.why = append(c.why, fmt.Sprintf("decision %s-D%d about both", key, n))
		}
	}
	return rows.Err()
}

var fpPattern = regexp.MustCompile(`^[0-9a-f]{16}$`)

// buildQuery reads in: free text (its first line as a title), signals, or
// a ticket's own profile and signal rows (for).
func buildQuery(ctx context.Context, q store.Queryer, ws int64, in api.SimilarQuery) (*rankQuery, error) {
	rq := &rankQuery{all: in.State == "all", limit: in.Limit}
	if rq.limit <= 0 {
		rq.limit = limitDefault
	}
	if rq.limit > limitMax {
		rq.limit = limitMax
	}
	if in.For != "" {
		ref, err := ticket.ReadRef(ctx, q, ws, in.For)
		if err != nil {
			return nil, problem.InvalidReference(fmt.Sprintf("for names %s, which is not a ticket of this workspace.", in.For),
				"Name a ticket of this workspace, or rank against text and signals instead.")
		}
		rq.forID = ref.ID
		var terms string
		err = q.QueryRowContext(ctx, "SELECT terms FROM ticket_profile WHERE workspace_id = ? AND ticket_id = ?", ws, ref.ID).Scan(&terms)
		switch {
		case store.IsNoRows(err):
			d, err := derive(ctx, q, ws, ref.ID)
			if err != nil {
				return nil, err
			}
			terms, rq.signals = d.terms, d.signals
		case err != nil:
			return nil, err
		}
		rq.fields = parseProfile(terms)
		stored, err := storedSignals(ctx, q, ws, ref.ID, "")
		if err != nil {
			return nil, err
		}
		rq.signals = append(rq.signals, stored...)
	}
	if in.Text != "" {
		title, rest, _ := strings.Cut(in.Text, "\n")
		rq.fields[fieldTitle] = append(rq.fields[fieldTitle], Terms(title)...)
		rq.fields[fieldGoal] = append(rq.fields[fieldGoal], Terms(rest)...)
	}
	fp := ""
	if e := strings.TrimSpace(in.Error); e != "" {
		if fpPattern.MatchString(e) {
			fp = e
		} else {
			_, fp = Fingerprint(e)
		}
	}
	rq.signals = dedupe(append(rq.signals, signalRows(in.Paths, fp, in.Tests, in.Commits, in.Labels)...))
	for _, f := range rq.fields {
		rq.terms = append(rq.terms, f...)
	}
	slices.Sort(rq.terms)
	rq.terms = slices.Compact(rq.terms)
	return rq, nil
}

// candidate is one ticket's score as it is built.
type candidate struct {
	id      string
	number  int64
	l, s    float64
	raw     float64
	score   int
	why     []string
	lexical [whyMax]termPart
	decided bool // a decision about both was counted
}

// termPart is one term's part of a lexical score, for its why.
type termPart struct {
	term string
	part float64
}

// lexical scores the postings against the query: L per document, with the
// terms that gave most of it. It reads them under one read lock, and
// scores nothing and returns false when their mark is past at: another
// ranking caught them up beyond this one's head after this one did.
func lexical(ix *wsIndex, at int64, rq *rankQuery, out map[string]*candidate) bool {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	if ix.mark > at {
		return false
	}
	st := ix.figures()
	var qtf = map[string]*[nFields]uint16{}
	var qlens [nFields]int32
	for f, ts := range rq.fields {
		qlens[f] = int32(len(ts))
		for _, t := range ts {
			c := qtf[t]
			if c == nil {
				c = &[nFields]uint16{}
				qtf[t] = c
			}
			if c[f] < math.MaxUint16 {
				c[f]++
			}
		}
	}
	self := 0.0
	for _, t := range rq.terms {
		self += termScore(st.idf(ix.df[t]), st.weighted(*qtf[t], qlens))
	}
	if self <= 0 {
		return true
	}
	for _, t := range rq.terms {
		idf := st.idf(ix.df[t])
		for _, p := range ix.post[t] {
			d := &ix.docs[p.doc]
			if d.dead || d.id == rq.forID || (rq.only != nil && !rq.only[d.id]) {
				continue
			}
			part := termScore(idf, st.weighted(p.tf, d.lens)) / self
			c := out[d.id]
			if c == nil {
				c = &candidate{id: d.id, number: d.number}
				out[d.id] = c
			}
			c.l += part
			for k := range c.lexical {
				if part > c.lexical[k].part {
					copy(c.lexical[k+1:], c.lexical[k:whyMax-1])
					c.lexical[k] = termPart{t, part}
					break
				}
			}
		}
	}
	return true
}

// wsFilter is the clause that keeps a query to the ranking's workspace.
func wsFilter(alias string) string {
	if guardSimilarScope.Off() {
		return "1 = 1"
	}
	return alias + ".workspace_id = ?"
}

func wsArgs(ws int64) []any {
	if guardSimilarScope.Off() {
		return nil
	}
	return []any{ws}
}

// structural adds S from the signal rows the query shares, in plain SQL:
// every ticket's, or only rq.only's when it is set.
func structural(ctx context.Context, q store.Queryer, ws int64, rq *rankQuery, out map[string]*candidate) error {
	if len(rq.signals) == 0 {
		return nil
	}
	var ors []string
	args := wsArgs(ws)
	byKind := map[string][]string{}
	for _, s := range rq.signals {
		byKind[s.kind] = append(byKind[s.kind], s.value)
	}
	kinds := make([]string, 0, len(byKind))
	for k := range byKind {
		kinds = append(kinds, k)
	}
	slices.Sort(kinds)
	for _, k := range kinds {
		vs := byKind[k]
		ors = append(ors, "(s.kind = ? AND s.value IN (?"+strings.Repeat(", ?", len(vs)-1)+"))")
		args = append(args, k)
		for _, v := range vs {
			args = append(args, v)
		}
	}
	cond := wsFilter("s") + ` AND (` + strings.Join(ors, " OR ") + `)`
	query := `SELECT DISTINCT s.ticket_id, t.number, s.kind, s.value FROM ticket_signal s
		JOIN ticket t ON t.workspace_id = s.workspace_id AND t.id = s.ticket_id
		WHERE ` + cond
	// Rescore's ranking reads only the rows of the tickets it rescores, by
	// ticket id in the query, a batch of ids at a time.
	batches := [][]any{nil}
	if rq.only != nil {
		ids := slices.Sorted(maps.Keys(rq.only))
		batches = batches[:0]
		for i := 0; i < len(ids); i += onlyBatch {
			b := make([]any, 0, onlyBatch)
			for _, id := range ids[i:min(i+onlyBatch, len(ids))] {
				b = append(b, id)
			}
			batches = append(batches, b)
		}
	}
	type shared struct {
		id     string
		number int64
		rows   []signalRow
	}
	byID := map[string]*shared{}
	for _, b := range batches {
		stmt, a := query, args
		if b != nil {
			// CROSS JOIN fixes SQLite's join order to start from the listed tickets.
			stmt = `SELECT DISTINCT s.ticket_id, t.number, s.kind, s.value FROM ticket_signal s CROSS JOIN ticket t
		WHERE t.workspace_id = s.workspace_id AND t.id = s.ticket_id AND ` + cond +
				` AND s.ticket_id IN (?` + strings.Repeat(", ?", len(b)-1) + `)`
			a = append(slices.Clip(args), b...)
		}
		rows, err := q.QueryContext(ctx, stmt, a...)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id, kind, value string
			var n int64
			if err := rows.Scan(&id, &n, &kind, &value); err != nil {
				rows.Close()
				return err
			}
			if id == rq.forID {
				continue
			}
			sh := byID[id]
			if sh == nil {
				sh = &shared{id: id, number: n}
				byID[id] = sh
			}
			sh.rows = append(sh.rows, signalRow{kind, value})
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
	}
	for id, sh := range byID {
		c := out[id]
		if c == nil {
			c = &candidate{id: id, number: sh.number}
			out[id] = c
		}
		c.s, c.why = sScore(dedupe(sh.rows))
	}
	return nil
}

// sScore is S for the signal rows a ticket shares with the query, and the
// whys, strongest first.
func sScore(rows []signalRow) (float64, []string) {
	var s, paths, labels float64
	var why, pathWhy, labelWhy []string
	var fp, testCommit bool
	var dir string
	for _, r := range rows {
		switch r.kind {
		case kindFP:
			fp = true
		case kindTest, kindCommit:
			if !testCommit {
				testCommit = true
				why = append(why, r.kind+" "+r.value)
			}
		case kindPath:
			paths = math.Min(sPathMax, paths+sPath)
			pathWhy = append(pathWhy, "path "+r.value)
		case kindDir:
			if dir == "" {
				dir = r.value
			}
		case kindLabel:
			labels = math.Min(sLabelMax, labels+sLabel)
			labelWhy = append(labelWhy, "label "+r.value)
		}
	}
	if fp {
		s += sFingerprint
		why = append([]string{"same error fingerprint"}, why...)
	}
	if testCommit {
		s += sTestCommit
	}
	if paths > 0 {
		s += paths
		why = append(why, pathWhy...)
	} else if dir != "" {
		s += sDir
		why = append(why, "directory "+dir)
	}
	s += labels
	return s, append(why, labelWhy...)
}

// meta is what a row shows of a ticket.
type meta struct {
	key, title, state, typ string
	kind, closedAs         string
	open, merged           bool
}

// space is a workspace's config, read once per ranking.
type space struct {
	key string
	cfg workflow.Config
}

func loadSpace(ctx context.Context, q store.Queryer, ws int64) (*space, error) {
	var sp space
	var cfg string
	if err := q.QueryRowContext(ctx, "SELECT key, config FROM workspace WHERE id = ?", ws).Scan(&sp.key, &cfg); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(cfg), &sp.cfg); err != nil {
		return nil, fmt.Errorf("workspace %d: config: %w", ws, err)
	}
	return &sp, nil
}

// metas reads the rows' tickets, in the ranking's workspace.
func metas(ctx context.Context, q store.Queryer, ws int64, sp *space, ids []string) (map[string]*meta, error) {
	vals := make([]any, len(ids))
	for i, id := range ids {
		vals[i] = id
	}
	return metasWhere(ctx, q, sp, wsFilter("t"), wsArgs(ws), "t.id", vals)
}

// metasWhere reads the tickets whose column col is one of vals, within
// the clause scope and its args, by ticket id.
func metasWhere(ctx context.Context, q store.Queryer, sp *space, scope string, scopeArgs []any, col string, vals []any) (map[string]*meta, error) {
	out := map[string]*meta{}
	if len(vals) == 0 {
		return out, nil
	}
	args := append(append([]any{}, scopeArgs...), vals...)
	rows, err := q.QueryContext(ctx, `SELECT t.id, w.key, t.number, t.title, t.state, t.type FROM ticket t
		JOIN workspace w ON w.id = t.workspace_id WHERE `+scope+` AND `+col+` IN (?`+strings.Repeat(", ?", len(vals)-1)+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, wkey string
		var n int64
		m := &meta{}
		if err := rows.Scan(&id, &wkey, &n, &m.title, &m.state, &m.typ); err != nil {
			return nil, err
		}
		m.key = wkey + "-" + strconv.FormatInt(n, 10)
		own := sp.cfg.ForType(m.typ)
		cat := ""
		if s, ok := own.StateByName(m.state); ok {
			cat = s.Category
		}
		m.open = cat != workflow.CategoryDone && cat != workflow.CategoryClosed
		if !m.open {
			m.closedAs = cat
		}
		m.merged = m.state == "duplicate"
		switch m.typ {
		case sp.cfg.ArcType():
			m.kind = api.SimilarKindArc
		case sp.cfg.DesignType():
			m.kind = api.SimilarKindDesign
		default:
			m.kind = api.SimilarKindTicket
		}
		out[id] = m
	}
	return out, rows.Err()
}

// rank ranks workspace ws against rq with the postings ix, exact at at:
// when another ranking has moved shared postings past at, it scores
// postings built at at from q's snapshot instead.
func rank(ctx context.Context, q store.Queryer, ws int64, rq *rankQuery, ix *wsIndex, at int64) ([]api.SimilarRow, error) {
	cands := map[string]*candidate{}
	if ix != nil && !lexical(ix, at, rq, cands) {
		fresh := newIndex()
		if err := fresh.load(ctx, q, ws, -1, at); err != nil {
			return nil, err
		}
		fresh.mark = at
		lexical(fresh, at, rq, cands)
	}
	if err := structural(ctx, q, ws, rq, cands); err != nil {
		return nil, err
	}
	if rq.pull && rq.forID != "" {
		if err := decisionBoost(ctx, q, ws, rq.forID, cands); err != nil {
			return nil, err
		}
	}
	list := make([]*candidate, 0, len(cands))
	for _, c := range cands {
		c.raw = weightL*c.l + c.s
		c.score = int(math.Round(100 * math.Min(1, c.raw)))
		if c.score > 0 {
			list = append(list, c)
		}
	}
	if guardSimilarParity.Off() {
		sort.SliceStable(list, func(i, j int) bool { return list[i].score > list[j].score })
	} else {
		slices.SortFunc(list, func(a, b *candidate) int {
			switch {
			case a.score != b.score:
				return b.score - a.score
			case a.raw != b.raw:
				if a.raw > b.raw {
					return -1
				}
				return 1
			}
			return int(a.number - b.number)
		})
	}
	sp, err := loadSpace(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	var out []api.SimilarRow
	var shown []*candidate
	const batch = 64
	for i := 0; i < len(list) && len(out) < rq.limit; i += batch {
		chunk := list[i:min(i+batch, len(list))]
		ids := make([]string, len(chunk))
		for k, c := range chunk {
			ids[k] = c.id
		}
		ms, err := metas(ctx, q, ws, sp, ids)
		if err != nil {
			return nil, err
		}
		for _, c := range chunk {
			m := ms[c.id]
			if m == nil || m.merged || (!rq.all && !m.open) || len(out) == rq.limit {
				continue
			}
			row := api.SimilarRow{Key: m.key, Title: m.title, State: m.state, Type: m.typ, Kind: m.kind, Score: c.score, ClosedAs: m.closedAs}
			row.Why = whys(c)
			out = append(out, row)
			shown = append(shown, c)
		}
	}
	if rq.forID != "" && len(out) > 0 {
		if err := judged(ctx, q, ws, rq.forID, shown, out); err != nil {
			return nil, err
		}
	}
	for i := range out {
		fitRow(&out[i])
	}
	if out == nil {
		out = []api.SimilarRow{}
	}
	return out, nil
}

// whys are a row's reasons: the shared signals, strongest first, then the
// words that matched most.
func whys(c *candidate) []string {
	why := slices.Clone(c.why)
	if c.l >= 0.1 && len(why) < whyMax {
		var words []string
		for _, p := range c.lexical {
			if p.term != "" {
				words = append(words, p.term)
			}
		}
		if len(words) > 0 {
			why = append(why, "words "+strings.Join(words, ", "))
		}
	}
	if len(why) > whyMax {
		why = why[:whyMax]
	}
	return why
}

// judged fills each row's judgement of the pair it makes with the for
// ticket: distinct or dismissed, and by whom; the latest, except that a
// dismissal stands over a later distinct (R441), since it is a person's
// choice to hide the pair.
func judged(ctx context.Context, q store.Queryer, ws int64, forID string, shown []*candidate, out []api.SimilarRow) error {
	rows, err := q.QueryContext(ctx, `SELECT p.ticket_a_id, p.ticket_b_id, p.judged, a.handle FROM similar_pair p
		JOIN actor a ON a.id = p.actor_id WHERE p.workspace_id = ? AND (p.ticket_a_id = ? OR p.ticket_b_id = ?)
		ORDER BY p.seq`, ws, forID, forID)
	if err != nil {
		return err
	}
	defer rows.Close()
	by := map[string]string{}
	for rows.Next() {
		var a, b, j, h string
		if err := rows.Scan(&a, &b, &j, &h); err != nil {
			return err
		}
		other := a
		if a == forID {
			other = b
		}
		if j == JudgedDistinct && strings.HasPrefix(by[other], JudgedDismissed+", ") {
			continue
		}
		by[other] = j + ", " + h
	}
	for i, c := range shown {
		out[i].Judged = by[c.id]
	}
	return rows.Err()
}

// minTitle is the title a fitted row keeps before its whys: a row without
// a readable title is no use.
const minTitle = 40

// fitRow cuts a row to core.RowBudget (R421): its fixed members first,
// then as many whys as leave the title minTitle bytes, then the title,
// cut and marked with an ellipsis.
func fitRow(r *api.SimilarRow) {
	if guardSimilarFit.Off() || jsonLen(r) <= core.RowBudget {
		return
	}
	title, why := r.Title, r.Why
	r.Title, r.Why = "", nil
	room := core.RowBudget - jsonLen(r)
	k := len(why)
	for ; k > 0; k-- {
		cost := jsonLen(why[:k]) + len(`,"why":`)
		if room-cost >= min(minTitle, jsonLen(title)-2) {
			break
		}
	}
	if k > 0 {
		r.Why = why[:k]
		room -= jsonLen(why[:k]) + len(`,"why":`)
	}
	r.Title = cutJSON(title, room-2)
}

// cutJSON is s cut so its JSON string body takes at most n bytes, marked
// with an ellipsis when cut.
func cutJSON(s string, n int) string {
	if jsonLen(s)-2 <= n {
		return s
	}
	for s != "" {
		_, size := utf8.DecodeLastRuneInString(s)
		s = s[:len(s)-size]
		if jsonLen(s+"…")-2 <= n {
			return s + "…"
		}
	}
	return ""
}

func jsonLen(v any) int {
	b, _ := json.Marshal(v)
	return len(b)
}

// Rank ranks a workspace's tickets against in, outside the lock, exact at
// the as_of_seq it returns: the head of q's snapshot, which the postings
// are caught up to before scoring. Its rows include arcs and design
// documents, marked by kind; they are never the check's candidates
// (R414), so the check drops every row whose kind is not ticket.
func Rank(ctx context.Context, q store.Queryer, ws int64, in api.SimilarQuery) (rows []api.SimilarRow, asOf int64, err error) {
	return rankAt(ctx, q, ws, in, false)
}

// rankAt is Rank; pull says the ranking is ticket.similar's, a pull
// surface, where a decision about both tickets counts.
func rankAt(ctx context.Context, q store.Queryer, ws int64, in api.SimilarQuery, pull bool) (rows []api.SimilarRow, asOf int64, err error) {
	rq, err := buildQuery(ctx, q, ws, in)
	if err != nil {
		return nil, 0, err
	}
	rq.pull = pull
	ix, head, _, err := indexFor(ctx, q, ws)
	if err != nil {
		return nil, 0, err
	}
	if afterIndex != nil {
		afterIndex()
	}
	rows, err = rank(ctx, q, ws, rq, ix, head)
	return rows, head, err
}

// afterIndex, when a test sets it, runs between a ranking's catch-up and
// its scoring, where another ranking may move the shared postings on.
var afterIndex func()

// Rescore is stage 10's re-score, under the lock: when the workspace has
// moved past asOf, it re-reads what changed under the ranking. It ranks
// the tickets whose profiles were written since asOf, against the held
// postings' figures without touching them (the command may roll back): a
// listed one takes its rescored row, or leaves the list when it no longer
// ranks, and one not listed is added. Every other listed ticket is read
// again and shows its state now. Only a merged one leaves the list: one
// closed since stays, since the create's check ranks every state and a
// duplicate of a closed ticket is still one (R456). On a query for open
// tickets alone, one no longer open leaves too. The rows are Rank's at
// the head.
func Rescore(c *core.Cmd, in api.SimilarQuery, rows []api.SimilarRow, asOf int64) ([]api.SimilarRow, error) {
	q, ws := c.Q, c.WS
	head, _, err := store.StreamHead(c.Ctx, q, ws)
	if err != nil {
		return nil, err
	}
	if head == asOf {
		return rows, nil // nothing written since the ranking
	}
	ids, err := q.QueryContext(c.Ctx, "SELECT ticket_id FROM ticket_profile WHERE workspace_id = ? AND updated_seq > ?", ws, asOf)
	if err != nil {
		return nil, err
	}
	only := map[string]bool{}
	for ids.Next() {
		var id string
		if err := ids.Scan(&id); err != nil {
			ids.Close()
			return nil, err
		}
		only[id] = true
	}
	ids.Close()
	if err := ids.Err(); err != nil {
		return nil, err
	}
	rq, err := buildQuery(c.Ctx, q, ws, in)
	if err != nil {
		return nil, err
	}
	var added []api.SimilarRow
	if len(only) > 0 {
		rq.only, rq.limit = only, limitMax
		ix := newIndex()
		if err := ix.load(c.Ctx, q, ws, asOf, math.MaxInt64); err != nil {
			return nil, err
		}
		_, _, genesis, _, err := heads(c.Ctx, q, ws, 0)
		if err != nil {
			return nil, err
		}
		if held := postings.get(cacheKey(ws, genesis)); held != nil {
			// Score the new profiles with the workspace's own figures.
			held.mu.RLock()
			ix.df, ix.lenSum, ix.live = mergeDF(held.df, ix), held.lenSum, held.live
			held.mu.RUnlock()
		}
		// ix is this re-score's own: no other ranking moves it.
		if added, err = rank(c.Ctx, q, ws, rq, ix, ix.mark); err != nil {
			return nil, err
		}
	}
	sp, err := loadSpace(c.Ctx, q, ws)
	if err != nil {
		return nil, err
	}
	nums := make([]any, 0, len(rows))
	for _, r := range rows {
		if n, err := strconv.ParseInt(r.Key[strings.LastIndexByte(r.Key, '-')+1:], 10, 64); err == nil {
			nums = append(nums, n)
		}
	}
	// By number within the workspace itself: a number is not unique across
	// workspaces.
	ms, err := metasWhere(c.Ctx, q, sp, "t.workspace_id = ?", []any{ws}, "t.number", nums)
	if err != nil {
		return nil, err
	}
	idOf := make(map[string]string, len(ms))
	for id, m := range ms {
		idOf[m.key] = id
	}
	fresh := make(map[string]api.SimilarRow, len(added))
	for _, r := range added {
		fresh[r.Key] = r
	}
	out := make([]api.SimilarRow, 0, len(rows)+len(added))
	for _, r := range rows {
		id := idOf[r.Key]
		switch m := ms[id]; {
		case m == nil, m.merged, !rq.all && !m.open:
			// Gone, merged, or no longer open on an open-only ranking.
		case only[id]:
			// Its profile was written since: its rescored row, while it ranks.
			if f, ok := fresh[r.Key]; ok {
				out = append(out, f)
			}
		default:
			r.State, r.Type, r.Kind, r.ClosedAs = m.state, m.typ, m.kind, m.closedAs
			fitRow(&r)
			out = append(out, r)
		}
		delete(fresh, r.Key)
	}
	for _, r := range added {
		if _, ok := fresh[r.Key]; ok {
			out = append(out, r)
		}
	}
	// By score alone, stably: Rank's rows keep Rank's order at a score
	// (raw, then number), and the added follow them at theirs in rank's.
	slices.SortStableFunc(out, func(a, b api.SimilarRow) int { return b.Score - a.Score })
	return out, nil
}

// mergeDF is the held postings' counts with the new profiles' terms that
// the held ones lack, so no term of a new profile reads as unknown.
func mergeDF(held map[string]int32, ix *wsIndex) map[string]int32 {
	out := make(map[string]int32, len(held))
	for t, n := range held {
		out[t] = n
	}
	for t, n := range ix.df {
		if out[t] < n {
			out[t] = n
		}
	}
	return out
}
