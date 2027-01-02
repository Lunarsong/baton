package similar

import (
	"context"
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/workflow"
)

// similar.stats (find-step plan, section 2; design section 7; R418, R429)
// counts, by week and creator kind, what the find step's rates are
// computed from, from the workspace's events and the possible_duplicate
// rows of agent_check alone. What it reads:
//   - ticket.created: the filing, by its actor's kind; its object is the
//     ticket; its payload's similar member (R429) holds shown [{key,
//     score}] and named [{key, as}], as being duplicate_of, relates_to or
//     not_duplicate_of.
//   - ticket.report_added: a report added to an existing ticket (a fold).
//   - ticket.merged and ticket.unmerged: object the duplicate, payload of
//     the canonical ticket's key; a ticket counts as merged while its
//     newest of the two is ticket.merged.
//   - link.added: a link between the first two of its tickets;
//     similar.dismissed: a dismissed pair, the same.
//   - ticket.transitioned: a close, when its payload's to is a state of
//     the done or closed category.
//   - related_shown: an array of keys in the payload of an
//     entry.appended, link.added or ticket.transitioned, the related open
//     tickets that event listed for its first ticket.
//   - agent_check rows of code possible_duplicate: object refusal is a
//     refusal, whose object id is the idempotency key it was sent with;
//     any other object is a warning.
//
// Weeks start on Monday at 00:00 UTC. A filing, a merge and the related
// rows are counted in the week of the filing or the listing, so a week's
// merged can still grow. false_blocks counts a create only once its 30
// days have passed; related_answered counts what was answered within 7
// days, so the newest week's can still grow.
const (
	dayMs          = int64(24 * 60 * 60 * 1000)
	weekMs         = 7 * dayMs
	statsWeeks     = 26
	falseBlockDays = 30
	relatedDays    = 7
	statsBudget    = 8 << 10
)

// The values of SimilarWeek.creator.
const (
	creatorAgent  = "agent"
	creatorPerson = "person"
)

// The events similar.stats reads.
const (
	evCreated      = "ticket.created"
	evReportAdded  = "ticket.report_added"
	evMerged       = "ticket.merged"
	evUnmerged     = "ticket.unmerged"
	evLinkAdded    = "link.added"
	evTransitioned = "ticket.transitioned"
	evEntryAdded   = "entry.appended"
	codeDuplicate  = "possible_duplicate"
)

// weekOf is the start of at's week, Monday 00:00 UTC (1970-01-01 was a
// Thursday).
func weekOf(at int64) int64 {
	const monday = -3 * dayMs
	return (at-monday)/weekMs*weekMs + monday
}

func creatorOf(kind string) string {
	if kind == core.KindAgent {
		return creatorAgent
	}
	return creatorPerson
}

// statsEvent is one event similar.stats reads.
type statsEvent struct {
	at               int64
	actor, kind, typ string
	object, key      string
	tickets          []string
	payload          struct {
		To      string `json:"to"`
		Of      string `json:"of"`
		Similar *struct {
			Shown []struct {
				Key string `json:"key"`
			} `json:"shown"`
			Named []struct {
				Key string `json:"key"`
				As  string `json:"as"`
			} `json:"named"`
		} `json:"similar"`
		RelatedShown []string `json:"related_shown"`
	}
}

// filed is a ticket filed in the window.
type filed struct {
	at      int64
	creator string
	shown   map[string]bool
	notDup  []string // keys named not_duplicate_of
}

// listed is a ticket whose events listed related open tickets.
type listed struct {
	first   int64
	creator string
	shown   map[string]bool
}

type bucketKey struct {
	week    int64
	creator string
}

// statsWindow is the window's start: the asked since, at most 26 weeks of
// Monday-started weeks back from now's.
func statsWindow(now, since int64) int64 {
	floor := weekOf(now) - (statsWeeks-1)*weekMs
	return max(floor, since)
}

// stats is similar.stats.
func stats(ctx context.Context, c *core.ReadCmd, in *api.SimilarStatsIn) (*api.SimilarStatsOut, error) {
	since := statsWindow(c.Now, in.Since)
	var out *api.SimilarStatsOut
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		var err error
		out, err = countStats(ctx, q, c.WS, c.WSKey, since, c.Now)
		return err
	})
	if err != nil {
		return nil, err
	}
	fitStats(out)
	return out, nil
}

// countStats counts workspace ws's weeks from since.
func countStats(ctx context.Context, q store.Queryer, ws int64, wsKey string, since, now int64) (*api.SimilarStatsOut, error) {
	sp, err := loadSpace(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	ids, types, err := ticketIDs(ctx, q, ws, wsKey)
	if err != nil {
		return nil, err
	}
	evs, err := statsEvents(ctx, q, ws, since)
	if err != nil {
		return nil, err
	}
	tally := map[bucketKey]*api.SimilarWeek{}
	at := func(week int64, creator string) *api.SimilarWeek {
		k := bucketKey{weekOf(week), creator}
		if tally[k] == nil {
			tally[k] = &api.SimilarWeek{Week: k.week, Creator: creator}
		}
		return tally[k]
	}
	created := map[string]*filed{}
	related := map[string]*listed{}
	type merge struct {
		at     int64
		of     string
		merged bool
	}
	merges := map[string]*merge{}
	linked := map[[2]string][]int64{}    // links and merges, by pair
	dismissed := map[[2]string][]int64{} // dismissals, by pair
	closes := map[string][]int64{}       // closes, by ticket
	resent := map[[2]string][]int64{}    // (actor, idempotency key)
	type shownAt struct {
		s, k string
		at   int64
		b    *api.SimilarWeek
	}
	var shownRows []shownAt
	for i := range evs {
		e := &evs[i]
		if e.key != "" {
			k := [2]string{e.actor, e.key}
			resent[k] = append(resent[k], e.at)
		}
		switch e.typ {
		case evCreated:
			at(e.at, creatorOf(e.kind)).Created++
			f := &filed{at: e.at, creator: creatorOf(e.kind), shown: map[string]bool{}}
			if s := e.payload.Similar; s != nil {
				for _, r := range s.Shown {
					f.shown[r.Key] = true
				}
				for _, n := range s.Named {
					if n.As == "not_duplicate_of" {
						f.notDup = append(f.notDup, n.Key)
					}
				}
				if len(f.notDup) > 0 {
					at(e.at, f.creator).Distinct++
				}
			}
			created[e.object] = f
		case evReportAdded:
			at(e.at, creatorOf(e.kind)).ReportsAdded++
		case evMerged, evUnmerged:
			m := merges[e.object]
			if m == nil {
				m = &merge{}
				merges[e.object] = m
			}
			m.at, m.of, m.merged = e.at, e.payload.Of, e.typ == evMerged
			if e.typ == evMerged && len(e.tickets) >= 2 {
				p := pairOf(e.tickets[0], e.tickets[1])
				linked[p] = append(linked[p], e.at)
			}
		case EventDismissed:
			if len(e.tickets) >= 2 {
				p := pairOf(e.tickets[0], e.tickets[1])
				dismissed[p] = append(dismissed[p], e.at)
			}
		case evLinkAdded:
			if len(e.tickets) >= 2 {
				p := pairOf(e.tickets[0], e.tickets[1])
				linked[p] = append(linked[p], e.at)
			}
		case evTransitioned:
			if st, ok := sp.cfg.ForType(types[e.object]).StateByName(e.payload.To); ok &&
				(st.Category == workflow.CategoryDone || st.Category == workflow.CategoryClosed) {
				closes[e.object] = append(closes[e.object], e.at)
			}
		}
		if len(e.payload.RelatedShown) > 0 && len(e.tickets) > 0 {
			s := e.tickets[0]
			l := related[s]
			if l == nil {
				l = &listed{first: e.at, creator: creatorOf(e.kind), shown: map[string]bool{}}
				related[s] = l
			}
			b := at(e.at, creatorOf(e.kind))
			for _, key := range e.payload.RelatedShown {
				b.RelatedShown++
				if k, ok := ids[key]; ok {
					l.shown[k] = true
					shownRows = append(shownRows, shownAt{s, k, e.at, b})
				}
			}
		}
	}
	within := func(ats []int64, from, days int64) bool {
		for _, a := range ats {
			if a >= from && a <= from+days*dayMs {
				return true
			}
		}
		return false
	}
	// related_answered: linked or dismissed within 7 days of the listing.
	for _, r := range shownRows {
		p := pairOf(r.s, r.k)
		if within(linked[p], r.at, relatedDays) || within(dismissed[p], r.at, relatedDays) {
			r.b.RelatedAnswered++
		}
	}
	// merged, merged_shown and the hours to merge, in the filing's week.
	hours := map[bucketKey][]float64{}
	for _, dup := range sortedKeys(merges) {
		m, f := merges[dup], created[dup]
		if !m.merged || f == nil {
			continue
		}
		b := at(f.at, f.creator)
		b.Merged++
		if f.shown[m.of] {
			b.MergedShown++
		}
		k := bucketKey{b.Week, b.Creator}
		hours[k] = append(hours[k], float64(m.at-f.at)/float64(60*60*1000))
	}
	for k, h := range hours {
		tally[k].MergeHoursMedian = median(h)
	}
	// false_blocks: a distinct filing whose 30 days have passed with none
	// of its named tickets linked to it or merged with it.
	for _, id := range sortedKeys(created) {
		f := created[id]
		if len(f.notDup) == 0 || f.at+falseBlockDays*dayMs > now {
			continue
		}
		joined := false
		for _, key := range f.notDup {
			if other, ok := ids[key]; ok && within(linked[pairOf(id, other)], f.at, falseBlockDays) {
				joined = true
			}
		}
		if !joined {
			at(f.at, f.creator).FalseBlocks++
		}
	}
	if err := relatedMissed(ctx, q, ws, related, linked, closes, at); err != nil {
		return nil, err
	}
	if err := checkRows(ctx, q, ws, since, resent, at); err != nil {
		return nil, err
	}
	out := &api.SimilarStatsOut{Since: since, Weeks: make([]api.SimilarWeek, 0, len(tally))}
	for _, w := range tally {
		out.Weeks = append(out.Weeks, *w)
	}
	slices.SortFunc(out.Weeks, func(a, b api.SimilarWeek) int {
		if a.Week != b.Week {
			return int(a.Week - b.Week)
		}
		return strings.Compare(a.Creator, b.Creator)
	})
	return out, nil
}

// relatedMissed counts, in the week of each ticket S's first listing, the
// tickets its listings never listed that were later linked to S while
// open, or closed within 7 days of S's close sharing a structural signal
// with it.
func relatedMissed(ctx context.Context, q store.Queryer, ws int64, related map[string]*listed, linked map[[2]string][]int64,
	closes map[string][]int64, at func(int64, string) *api.SimilarWeek) error {
	byTicket := map[string][]string{}
	for p := range linked {
		byTicket[p[0]] = append(byTicket[p[0]], p[1])
		byTicket[p[1]] = append(byTicket[p[1]], p[0])
	}
	closedBefore := func(id string, t int64) bool {
		for _, c := range closes[id] {
			if c < t {
				return true
			}
		}
		return false
	}
	for _, s := range sortedKeys(related) {
		l := related[s]
		missed := map[string]bool{}
		for _, k := range byTicket[s] {
			if k == s || l.shown[k] {
				continue
			}
			for _, t := range linked[pairOf(s, k)] {
				if t > l.first && !closedBefore(k, t) {
					missed[k] = true
				}
			}
		}
		if sc := closes[s]; len(sc) > 0 {
			last := slices.Max(sc)
			shared, err := structuralPeers(ctx, q, ws, s)
			if err != nil {
				return err
			}
			for _, k := range shared {
				if l.shown[k] {
					continue
				}
				for _, c := range closes[k] {
					if c > l.first && math.Abs(float64(c-last)) <= float64(relatedDays*dayMs) {
						missed[k] = true
					}
				}
			}
		}
		if len(missed) > 0 {
			at(l.first, l.creator).RelatedMissed += len(missed)
		}
	}
	return nil
}

var guardPeersByTicket = guard.Declare("peers_by_ticket",
	"on SQLite, similar.stats looks for the tickets that share a path with each one among the workspace's every path, and never ends")

// structuralPeers are the tickets sharing a path, fingerprint, test or
// commit row with ticket id.
func structuralPeers(ctx context.Context, q store.Queryer, ws int64, id string) ([]string, error) {
	// The ticket's own few rows first on SQLite (CROSS JOIN), which would
	// look among the workspace's every row for those that match them.
	by := " CROSS JOIN "
	if guardPeersByTicket.Off() {
		by = ", "
	}
	rows, err := q.QueryContext(ctx, `SELECT DISTINCT b.ticket_id FROM ticket_signal a`+by+`ticket_signal b
		WHERE b.workspace_id = a.workspace_id AND b.kind = a.kind AND b.value = a.value
		AND a.workspace_id = ? AND a.ticket_id = ? AND a.kind IN (?, ?, ?, ?) AND b.ticket_id <> a.ticket_id
		ORDER BY b.ticket_id`, ws, id, kindPath, kindFP, kindTest, kindCommit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// checkRows counts the find check's agent_check rows: refusals, those
// never followed by a resend under their idempotency key by the same
// actor, and warnings.
func checkRows(ctx context.Context, q store.Queryer, ws, since int64, resent map[[2]string][]int64,
	at func(int64, string) *api.SimilarWeek) error {
	code, args := " AND c.code = ?", []any{ws, since, codeDuplicate}
	if guardStatsReproduced.Off() {
		code, args = "", args[:2]
	}
	rows, err := q.QueryContext(ctx, `SELECT c.actor_id, a.kind, c.object, c.object_id, c.created_at FROM agent_check c
		JOIN actor a ON a.id = c.actor_id WHERE c.workspace_id = ? AND c.created_at >= ?`+code+` ORDER BY c.created_at`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var actor, kind, object, key string
		var t int64
		if err := rows.Scan(&actor, &kind, &object, &key, &t); err != nil {
			return err
		}
		b := at(t, creatorOf(kind))
		if object != "refusal" {
			b.Warned++
			continue
		}
		b.Refused++
		again := false
		if key != "" {
			for _, r := range resent[[2]string{actor, key}] {
				again = again || r >= t
			}
		}
		if !again {
			b.RefusedAbandoned++
		}
	}
	return rows.Err()
}

// statsEvents reads the window's events similar.stats counts, by seq.
func statsEvents(ctx context.Context, q store.Queryer, ws, since int64) ([]statsEvent, error) {
	types := []any{evCreated, evReportAdded, evMerged, evUnmerged, evLinkAdded, EventDismissed, evTransitioned, evEntryAdded, EventRelatedShown}
	args := append([]any{ws}, types...)
	rows, err := q.QueryContext(ctx, `SELECT at, actor_id, actor_kind, type, object_id, ticket_ids, payload, idempotency_key FROM event
		WHERE workspace_id = ? AND type IN (?`+strings.Repeat(", ?", len(types)-1)+`) AND at >= ? ORDER BY seq`, append(args, since)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []statsEvent
	for rows.Next() {
		var e statsEvent
		var tickets, payload string
		if err := rows.Scan(&e.at, &e.actor, &e.kind, &e.typ, &e.object, &tickets, &payload, &e.key); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(tickets), &e.tickets)
		_ = json.Unmarshal([]byte(payload), &e.payload)
		out = append(out, e)
	}
	return out, rows.Err()
}

// ticketIDs maps the workspace's ticket keys to ids, and ids to types.
func ticketIDs(ctx context.Context, q store.Queryer, ws int64, wsKey string) (map[string]string, map[string]string, error) {
	rows, err := q.QueryContext(ctx, "SELECT id, number, type FROM ticket WHERE workspace_id = ?", ws)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	ids, types := map[string]string{}, map[string]string{}
	for rows.Next() {
		var id, typ string
		var n int64
		if err := rows.Scan(&id, &n, &typ); err != nil {
			return nil, nil, err
		}
		ids[wsKey+"-"+strconv.FormatInt(n, 10)], types[id] = id, typ
	}
	return ids, types, rows.Err()
}

func pairOf(a, b string) [2]string {
	if b < a {
		a, b = b, a
	}
	return [2]string{a, b}
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// median is the median of h, rounded to whole hours.
func median(h []float64) int {
	slices.Sort(h)
	n := len(h)
	if n%2 == 1 {
		return int(math.Round(h[n/2]))
	}
	return int(math.Round((h[n/2-1] + h[n/2]) / 2))
}

// fitStats fits the reply to its 8 KB (R429): the oldest weeks are left
// out while it is over, since moves to the first week kept and window_cut
// is set, so the reply says that and where its counts start (R432).
func fitStats(out *api.SimilarStatsOut) {
	if guardSimilarFit.Off() {
		return
	}
	for jsonLen(out) > statsBudget && len(out.Weeks) > 0 {
		oldest := out.Weeks[0].Week
		k := 0
		for k < len(out.Weeks) && out.Weeks[k].Week == oldest {
			k++
		}
		out.Weeks, out.WindowCut = out.Weeks[k:], true
		out.Since = oldest + weekMs
		if len(out.Weeks) > 0 {
			out.Since = out.Weeks[0].Week
		}
	}
}
