package similar

import (
	"context"
	"math"
	"slices"
	"strings"
	"time"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/ticket"
)

// related_open (find-step plan, sections 2 and 6): the open tickets a
// hand-off, a pull-request or commit link, or a move into review, done or
// closed may also resolve. A push surface: each row shares a structural
// signal with the ticket (a path, a fingerprint, a test or a commit) and
// scores possible or more. L is scored only for the relatedCap candidates
// with the highest S. The ranking runs before the command's lock, from the
// request's own work and the ticket's signals; under the lock the command
// only rescores that list (R448).

// EventRelatedShown records the open tickets a reply's related_open
// listed (R447): appended in the command right after the event that
// answers (entry.appended, link.added or ticket.transitioned), its first
// ticket the one that listed them, its payload their keys.
const EventRelatedShown = "similar.related_shown"

// relatedCap is how many candidates related_open scores L for: those with
// the highest S.
var relatedCap = 200

// A related row's title and why, in bytes.
const (
	relatedTitleMax = 48
	relatedWhyMax   = 32
)

// relatedShownPayload is similar.related_shown's payload.
type relatedShownPayload struct {
	RelatedShown []string `json:"related_shown"`
}

// listsRelated says a source lists related open tickets: a hand-off, a
// pull-request or commit link, or a move.
func listsRelated(c *core.Cmd, source api.SignalSource) (bool, error) {
	var kind string
	var err error
	switch source.Kind {
	case api.SignalFromMove:
		return true, nil
	case api.SignalFromEntry:
		err = c.Q.QueryRowContext(c.Ctx, "SELECT type FROM entry WHERE workspace_id = ? AND id = ?", c.WS, source.ID).Scan(&kind)
		if err == nil && kind == api.EntryHandoff {
			return true, nil
		}
	case api.SignalFromLink:
		err = c.Q.QueryRowContext(c.Ctx, "SELECT COALESCE(url_kind, '') FROM link WHERE workspace_id = ? AND id = ?", c.WS, source.ID).Scan(&kind)
		if err == nil && (kind == "pull_request" || kind == "commit") {
			return true, nil
		}
	}
	if store.IsNoRows(err) {
		return false, nil
	}
	return false, err
}

// The parts of related_open's time a test may be told of: the ranking,
// before the lock, and its rescore with similar.related_shown, inside it.
const (
	RelatedRanking = "ranking"
	RelatedInLock  = "in-lock"
)

var (
	// relatedTook, when a test sets it, is told each part's time.
	relatedTook func(part string, d time.Duration)
	// relatedRanked, when a test sets it, runs as a ranking ends, before
	// the command's lock, where another command may link or dismiss a
	// ticket it ranked.
	relatedRanked func()
)

// relatedOpen rescores, under the lock, what the command's Prepare ranked
// for ref (R448): of those, the ones still open, not merged, unlinked to
// ref and not dismissed with it either way, in their order, with their
// titles as they stand. When it lists any, it records the listed keys as
// similar.related_shown.
func relatedOpen(c *core.Cmd, ref *ticket.Ref, ranked *ticket.RelatedRanked) ([]api.RelatedRow, error) {
	if ranked == nil || ranked.For != ref.ID || len(ranked.IDs) == 0 {
		return nil, nil
	}
	rows, err := rescoreRelated(c.Ctx, c.Q, c.WS, ranked)
	if err != nil || len(rows) == 0 {
		return rows, err
	}
	keys := make([]string, 0, api.RelatedOpenRows)
	for _, r := range rows[:min(len(rows), api.RelatedOpenRows)] {
		keys = append(keys, r.Key)
	}
	seq, err := c.Emit(core.EventIn{Type: EventRelatedShown, ObjectType: ticket.ObjectType, ObjectID: ref.ID, TicketIDs: []string{ref.ID},
		Payload: relatedShownPayload{RelatedShown: keys}})
	if err != nil {
		return nil, err
	}
	return rows, ticket.Touch(c, ref.ID, seq, false)
}

// rescoreRelated keeps, of ranked, the tickets related_open may still
// list: open, not merged, a ticket (not an arc or a design document), not
// a child of the ticket ranked for, nor linked or dismissed with it either
// way. One read of each: the skips, the space and the listed tickets.
func rescoreRelated(ctx context.Context, q store.Queryer, ws int64, ranked *ticket.RelatedRanked) ([]api.RelatedRow, error) {
	skip, err := relatedSkips(ctx, q, ws, ranked.For)
	if err != nil {
		return nil, err
	}
	sp, err := loadSpace(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	ms, err := metas(ctx, q, ws, sp, ranked.IDs)
	if err != nil {
		return nil, err
	}
	var out []api.RelatedRow
	for i, id := range ranked.IDs {
		if m := ms[id]; !skip[id] && relatedListed(m) {
			row := ranked.Rows[i]
			row.Title = cutJSON(m.title, relatedTitleMax)
			out = append(out, row)
		}
	}
	return out, nil
}

// relatedListed says related_open may list the ticket m: open, not merged
// and a ticket, not an arc or a design document.
func relatedListed(m *meta) bool {
	return m != nil && m.open && !m.merged && m.kind == api.SimilarKindTicket
}

// RankRelated ranks related_open for the ticket key before the command's
// lock (R448): from work's signals (a hand-off's paths and head, a commit
// link's commit) with the ticket's own, the open tickets at a possible
// score, most related first, each with its id, which the command rescores
// under the lock.
func RankRelated(ctx context.Context, q store.Queryer, ws int64, key string, work ticket.RelatedWork) (*ticket.RelatedRanked, error) {
	start := time.Now()
	paths, commits := workSignals(work)
	ranked, err := rankRelated(ctx, q, ws, api.SimilarQuery{For: key, Paths: paths, Commits: commits})
	if err != nil {
		return nil, err
	}
	if relatedTook != nil {
		relatedTook(RelatedRanking, time.Since(start))
	}
	if relatedRanked != nil {
		relatedRanked()
	}
	return ranked, nil
}

// rankRelated is the ranked related open tickets of in.For, against its
// signals and in's, most related first: every one, of which a reply lists
// the first three.
func rankRelated(ctx context.Context, q store.Queryer, ws int64, in api.SimilarQuery) (*ticket.RelatedRanked, error) {
	rq, err := buildQuery(ctx, q, ws, in)
	if err != nil {
		return nil, err
	}
	structuralOnly := !guardRelatedPushStructural.Off()
	if len(rq.signals) == 0 && structuralOnly {
		return nil, nil
	}
	cands := map[string]*candidate{}
	if err := structural(ctx, q, ws, rq, cands); err != nil {
		return nil, err
	}
	if !structuralOnly {
		all := newIndex()
		if err := all.load(ctx, q, ws, -1, math.MaxInt64); err != nil {
			return nil, err
		}
		if err := relatedFigures(ctx, q, ws, all); err != nil {
			return nil, err
		}
		lexical(all, all.mark, rq, cands)
		// L is scored again below, for the capped candidates alone.
		for _, c := range cands {
			c.l, c.lexical = 0, [whyMax]termPart{}
		}
	}
	skip, err := relatedSkips(ctx, q, ws, rq.forID)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(cands))
	for id := range cands {
		if !skip[id] {
			ids = append(ids, id)
		}
	}
	sp, err := loadSpace(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	ms := map[string]*meta{}
	for i := 0; i < len(ids); i += 500 {
		got, err := metas(ctx, q, ws, sp, ids[i:min(i+500, len(ids))])
		if err != nil {
			return nil, err
		}
		for id, m := range got {
			ms[id] = m
		}
	}
	var list []*candidate
	for _, id := range ids {
		if !relatedListed(ms[id]) {
			continue
		}
		list = append(list, cands[id])
	}
	// The relatedCap highest by S, then by number.
	slices.SortFunc(list, func(a, b *candidate) int {
		switch {
		case a.s > b.s:
			return -1
		case a.s < b.s:
			return 1
		}
		return int(a.number - b.number)
	})
	if len(list) > relatedCap && !guardRelatedCap.Off() {
		list = list[:relatedCap]
	}
	if len(list) == 0 {
		return nil, nil
	}
	only := map[string]bool{}
	scored := make([]string, len(list))
	for i, c := range list {
		only[c.id], scored[i] = true, c.id
	}
	ix := newIndex()
	if err := ix.loadIDs(ctx, q, ws, scored); err != nil {
		return nil, err
	}
	if err := relatedFigures(ctx, q, ws, ix); err != nil {
		return nil, err
	}
	rq.only = only
	lexical(ix, ix.mark, rq, cands)
	possible := sp.cfg.SimilarSettings().Possible
	var kept []*candidate
	for _, c := range list {
		c.raw = weightL*c.l + c.s
		c.score = int(math.Round(100 * math.Min(1, c.raw)))
		if c.score >= possible {
			kept = append(kept, c)
		}
	}
	slices.SortFunc(kept, func(a, b *candidate) int {
		switch {
		case a.score != b.score:
			return b.score - a.score
		case a.raw > b.raw:
			return -1
		case a.raw < b.raw:
			return 1
		}
		return int(a.number - b.number)
	})
	out := &ticket.RelatedRanked{For: rq.forID}
	for _, c := range kept {
		m := ms[c.id]
		row := api.RelatedRow{Key: m.key, Title: cutJSON(m.title, relatedTitleMax)}
		if why := whys(c); len(why) > 0 {
			row.Why = cutJSON(why[0], relatedWhyMax)
		}
		out.IDs, out.Rows = append(out.IDs, c.id), append(out.Rows, row)
	}
	return out, nil
}

// relatedSkips are the tickets related_open never lists for forID: its
// children, the tickets linked to it either way, and the pairs dismissed
// either way (R432).
func relatedSkips(ctx context.Context, q store.Queryer, ws int64, forID string) (map[string]bool, error) {
	skip := map[string]bool{forID: true}
	read := func(query string, args ...any) error {
		rows, err := q.QueryContext(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var a, b string
			if err := rows.Scan(&a, &b); err != nil {
				return err
			}
			skip[a], skip[b] = true, true
		}
		return rows.Err()
	}
	if err := read("SELECT id, id FROM ticket WHERE workspace_id = ? AND parent_id = ?", ws, forID); err != nil {
		return nil, err
	}
	if err := read(`SELECT ticket_id, target_ticket_id FROM link WHERE workspace_id = ? AND removed_at IS NULL AND target_ticket_id IS NOT NULL
		AND (ticket_id = ? OR target_ticket_id = ?)`, ws, forID, forID); err != nil {
		return nil, err
	}
	if !guardRelatedDismissed.Off() {
		if err := read(`SELECT ticket_a_id, ticket_b_id FROM similar_pair WHERE workspace_id = ? AND judged = 'dismissed'
			AND (ticket_a_id = ? OR ticket_b_id = ?)`, ws, forID, forID); err != nil {
			return nil, err
		}
	}
	skip[forID] = true
	return skip, nil
}

// relatedFigures gives ix the workspace's held figures when its postings
// are held, as Rescore does, so a few profiles score as the workspace's;
// the held postings are only read, since the command may roll back.
func relatedFigures(ctx context.Context, q store.Queryer, ws int64, ix *wsIndex) error {
	_, _, genesis, _, err := heads(ctx, q, ws, 0)
	if err != nil {
		return err
	}
	if held := postings.get(cacheKey(ws, genesis)); held != nil {
		held.mu.RLock()
		ix.df, ix.lenSum, ix.live = mergeDF(held.df, ix), held.lenSum, held.live
		held.mu.RUnlock()
	}
	return nil
}

// loadIDs applies the profile rows of the tickets ids, in ticket order.
func (ix *wsIndex) loadIDs(ctx context.Context, q store.Queryer, ws int64, ids []string) error {
	for i := 0; i < len(ids); i += 500 {
		part := ids[i:min(i+500, len(ids))]
		args := []any{ws}
		for _, id := range part {
			args = append(args, id)
		}
		rows, err := q.QueryContext(ctx, `SELECT p.ticket_id, t.number, p.terms FROM ticket_profile p
			JOIN ticket t ON t.workspace_id = p.workspace_id AND t.id = p.ticket_id
			WHERE p.workspace_id = ? AND p.ticket_id IN (?`+strings.Repeat(", ?", len(part)-1)+`) ORDER BY t.number`, args...)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id, terms string
			var n int64
			if err := rows.Scan(&id, &n, &terms); err != nil {
				rows.Close()
				return err
			}
			ix.put(id, n, terms)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
	}
	return nil
}
