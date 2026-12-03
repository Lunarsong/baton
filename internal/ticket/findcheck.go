package ticket

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/workflow"
)

// The find check (find-step plan, section 4; R413.1, R414, R415): its own
// rule, not agent_checks. For every agent, in every workspace, a strong
// candidate refuses an agent's ticket.create until the agent answers each
// one the refusal listed, by duplicate_of, relates_to or not_duplicate_of,
// and a possible one warns. People are never checked. Prepare ranks the
// candidates outside the lock at as_of_seq; under the lock, stage 10
// re-scores the profiles written since, so two agents filing one failure a
// second apart cannot both pass; Apply refuses before it writes anything.

const (
	// findListed is how many strong candidates a refusal lists, and
	// answering those is enough (R414).
	findListed = 5
	// findWarned is how many possible candidates a warning names.
	findWarned = 3
	// findShown is how many keys ticket.created's similar member shows.
	findShown = 5
	// findRankRows is the ranking's depth: ticket.similar's most rows.
	findRankRows = 20
	// A listed candidate's limits (design, section 4): a 72-character
	// title, a 40-character state and two reasons of 32.
	findTitleMax, findStateMax, findWhyMax, findWhys = 72, 40, 32, 2
	// findSlack is the room a refusal's fit keeps for the sentence that
	// names a missing because.
	findSlack = 64
	// similarBudget is ticket.created's similar member's budget (R429).
	similarBudget = 400
	// findDuplicateState is the state ticket.mark_duplicate moves a
	// ticket into, where the workspace's config has it.
	findDuplicateState = "duplicate"
)

// findPrepared is what Prepare ranked: the query, its rows and the
// as_of_seq they are exact at.
type findPrepared struct {
	q    api.SimilarQuery
	rows []api.SimilarRow
	asOf int64
}

// findCandidate is one strong candidate a refusal lists.
type findCandidate struct {
	Key      string   `json:"key"`
	Title    string   `json:"title"`
	State    string   `json:"state"`
	Score    int      `json:"score"`
	Why      []string `json:"why,omitempty"`
	ClosedAs string   `json:"closed_as,omitempty"`
}

// The values of a named key's as: how the create answered it.
const (
	answerDuplicateOf    = "duplicate_of"
	answerRelatesTo      = "relates_to"
	answerNotDuplicateOf = "not_duplicate_of"
)

// similarMember is ticket.created's similar member (R429): the candidates
// the check showed, with their scores; the keys the body named, with how;
// and not_duplicate_of's because. At most 400 bytes.
type similarMember struct {
	Shown   []shownKey `json:"shown,omitempty"`
	Named   []namedKey `json:"named,omitempty"`
	Because string     `json:"because,omitempty"`
}

type shownKey struct {
	Key   string `json:"key"`
	Score int    `json:"score"`
}

type namedKey struct {
	Key string `json:"key"`
	As  string `json:"as"`
}

// findState is what the check found under the lock, for Apply: its
// refusal, the possible candidates it warns of, ticket.created's similar
// member, the ticket duplicate_of adds the report to, and the tickets
// not_duplicate_of and relates_to name.
type findState struct {
	refused  *problem.Problem
	warn     []api.SimilarRow
	member   *similarMember
	because  string
	addTo    *Ref
	distinct []*Ref
	relates  []*Ref
}

// findQuery is what the check ranks a create against: its title and goal
// as text, as a profile holds them, its signals and its labels, over open
// and closed tickets alike, to ticket.similar's depth. An error is sent
// by its signature when it has one, so the server computes its
// fingerprint (R433).
func findQuery(b *api.TicketCreateBody) api.SimilarQuery {
	text := b.Title
	if b.Summary != nil && b.Summary.Goal != nil && *b.Summary.Goal != "" {
		text += "\n" + *b.Summary.Goal
	}
	q := api.SimilarQuery{Text: text, Labels: b.Labels, State: "all", Limit: findRankRows}
	if s := b.Signals; s != nil {
		q.Paths, q.Tests, q.Commits = s.Paths, s.Tests, s.Commits
		if e := s.Error; e != nil {
			q.Error = e.Signature
			if q.Error == "" {
				q.Error = e.Fingerprint
			}
		}
	}
	return q
}

// findPrepare is ticket.create's Prepare phase: an agent's create is
// ranked outside the lock, on the reader pool. A person's is not (R413.1).
func findPrepare(p *core.Pre, in *api.TicketCreateIn) (any, error) {
	if finder == nil || p.Actor == nil || p.WS == 0 || (p.Actor.Kind != core.KindAgent && !guardDupHumans.Off()) {
		return nil, nil
	}
	q := findQuery(&in.Body)
	rows, asOf, err := finder.Rank(p.Ctx, p.Q, p.WS, q)
	if err != nil {
		return nil, err
	}
	return &findPrepared{q: q, rows: rows, asOf: asOf}, nil
}

// findRules is the check at stage 10, under the lock. It reads the keys
// the body names, each a ticket of this workspace; re-scores the profiles
// written since Prepare's as_of_seq; drops arcs and design documents;
// warns of the named parent and its children, never refusing on them
// (R454); and refuses while a strong candidate the
// refusal lists goes unanswered, or a strong one is named not_duplicate_of
// without because. Possible candidates are kept for Apply's warning.
func findRules(c *core.Cmd, in *api.TicketCreateIn, t *target, r *rules) {
	b := &in.Body
	f := &findState{}
	t.find = f
	as := map[string]string{}
	var named []namedKey
	name := func(field, key, how string) *Ref {
		ref, err := LoadRef(c, key)
		if p := problem.As(err); p != nil && p.Code == problem.CodeNotFound {
			ip := problem.InvalidReference(fmt.Sprintf("%s names %s, which is not a ticket of this workspace.", field, key),
				"Name tickets of this workspace, as ticket.similar lists them.")
			ip.Field = field
			r.add(ip)
			return nil
		} else if err != nil {
			r.add(problem.Internal(err.Error()))
			return nil
		}
		if as[key] == "" {
			as[key] = how
			named = append(named, namedKey{Key: key, As: how})
		}
		return ref
	}
	if b.DuplicateOf != "" {
		if ref := name("duplicate_of", b.DuplicateOf, answerDuplicateOf); ref != nil {
			f.addTo = ref
			p, err := reportTarget(c, ref)
			if err != nil {
				p = problem.Internal(err.Error())
			}
			r.add(p)
		}
	}
	for _, k := range b.RelatesTo {
		if ref := name("relates_to", k, answerRelatesTo); ref != nil {
			f.relates = append(f.relates, ref)
		}
	}
	if nd := b.NotDuplicateOf; nd != nil {
		f.because = strings.TrimSpace(nd.Because)
		for _, k := range nd.Keys {
			if ref := name("not_duplicate_of.keys", k, answerNotDuplicateOf); ref != nil {
				f.distinct = append(f.distinct, ref)
			}
		}
	}
	pre, _ := c.Prepared.(*findPrepared)
	var shown []shownKey
	defer func() { f.member = fitMember(&similarMember{Shown: shown, Named: named, Because: f.because}) }()
	if pre == nil {
		return
	}
	rows := pre.rows
	if !guardDupLockRescore.Off() {
		var err error
		if rows, err = finder.Rescore(c, pre.q, rows, pre.asOf); err != nil {
			r.add(problem.Internal(err.Error()))
			return
		}
	}
	exempt, err := exemptKeys(c, t.parent)
	if err != nil {
		r.add(problem.Internal(err.Error()))
		return
	}
	set := t.sp.Config.SimilarSettings()
	strongAt, possibleAt := set.Strong, set.Possible
	if guardDupTiers.Off() {
		strongAt = possibleAt
	}
	var strong []api.SimilarRow
	for _, row := range rows {
		if row.Kind != api.SimilarKindTicket {
			continue
		}
		switch {
		case row.Score >= strongAt && !exempt[row.Key]:
			strong = append(strong, row)
		case row.Score >= possibleAt && as[row.Key] == "" && len(f.warn) < findWarned:
			// A possible candidate, or a strong one the parent exempts.
			f.warn = append(f.warn, row)
		}
	}
	if len(strong) == 0 {
		shown = shownOf(nil, f.warn)
		return
	}
	// Open first, then by score: the rows come ranked.
	slices.SortStableFunc(strong, func(a, b api.SimilarRow) int { return closedRank(a) - closedRank(b) })
	// Re-scored under the lock, the ranking is exact at the workspace's
	// head, which the refusal names as its as_of_seq.
	asOf := pre.asOf
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT COALESCE(MAX(seq), 0) FROM event WHERE workspace_id = ?", c.WS).Scan(&asOf); err != nil {
		r.add(problem.Internal(err.Error()))
		return
	}
	p, listed := findRefusal(strong, asOf)
	need := make([]string, len(listed))
	for i, cd := range listed {
		need[i] = cd.Key
	}
	if guardDupRefusalPassable.Off() {
		// Guard off: every strong candidate must be answered, listed or not.
		need = need[:0]
		for _, row := range strong {
			need = append(need, row.Key)
		}
	}
	unanswered := 0
	for _, k := range need {
		if as[k] == "" {
			unanswered++
		}
	}
	if guardDupNamesStrong.Off() {
		unanswered = max(0, len(listed)-len(named))
	}
	needBecause := false
	for _, row := range strong {
		needBecause = needBecause || (as[row.Key] == answerNotDuplicateOf && f.because == "")
	}
	if (unanswered > 0 || needBecause) && !guardDupRequireReview.Off() {
		if needBecause {
			p.Detail += findBecauseNeeded
		}
		f.refused = p
		return
	}
	shown = shownOf(listed, f.warn)
}

// closedRank orders open candidates before done and closed ones.
func closedRank(r api.SimilarRow) int {
	if r.ClosedAs != "" {
		return 1
	}
	return 0
}

// shownOf is ticket.created's shown: the strong candidates listed, then
// the possible ones warned of, at most findShown.
func shownOf(listed []findCandidate, warn []api.SimilarRow) []shownKey {
	var out []shownKey
	for _, cd := range listed {
		out = append(out, shownKey{Key: cd.Key, Score: cd.Score})
	}
	for _, row := range warn {
		out = append(out, shownKey{Key: row.Key, Score: row.Score})
	}
	return out[:min(len(out), findShown)]
}

// exemptKeys are the keys of a create's named parent and its children,
// an arc's step tickets among them: they are warned of, never refused on.
func exemptKeys(c *core.Cmd, parent *Ref) (map[string]bool, error) {
	if parent == nil || guardDupExemptParent.Off() {
		return nil, nil
	}
	out := map[string]bool{parent.Key: true}
	rows, err := c.Q.QueryContext(c.Ctx, "SELECT number FROM ticket WHERE workspace_id = ? AND parent_id = ?", c.WS, parent.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var n int64
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out[c.WSKey+"-"+strconv.FormatInt(n, 10)] = true
	}
	return out, rows.Err()
}

// findBecauseNeeded is the sentence a refusal's detail gains when
// not_duplicate_of names a strong candidate without because, for which
// the fit keeps findSlack.
const findBecauseNeeded = " not_duplicate_of names a strong candidate: add because."

// FindRefusal is the check's refusal of a ranking's strong rows as it is
// sent, with the sentence a missing because adds when needBecause: the
// find step's size test measures it at the limits (find-step plan,
// section 8).
func FindRefusal(strong []api.SimilarRow, asOf int64, needBecause bool) *problem.Problem {
	p, _ := findRefusal(strong, asOf)
	if needBecause {
		p.Detail += findBecauseNeeded
	}
	return p
}

// findRefusal is the check's 422 possible_duplicate, fitted by its own
// fitter, never through the rules' merge (plan section 4): at most five
// strong candidates, open first, each cut to the design's limits; the
// rest counted in omitted; as_of_seq; resend_with, the fields to merge
// into the refused body, one way at a time; and a fix naming the three
// ways through. With no open candidate listed, resend_with has no
// duplicate_of and the fix says why: a done or closed ticket is linked or
// named, never added to (R414). While it is over the refusal envelope,
// less the room kept for a missing because, the last candidate is left
// out. It returns the refusal and the candidates it lists, which are the
// ones a resend must answer.
func findRefusal(strong []api.SimilarRow, asOf int64) (*problem.Problem, []findCandidate) {
	cands := make([]findCandidate, 0, findListed)
	for _, row := range strong[:min(findListed, len(strong))] {
		cd := findCandidate{Key: row.Key, Title: cutEllipsis(row.Title, findTitleMax), State: cutEllipsis(row.State, findStateMax),
			Score: row.Score, ClosedAs: row.ClosedAs}
		for _, w := range row.Why[:min(findWhys, len(row.Why))] {
			cd.Why = append(cd.Why, cutEllipsis(w, findWhyMax))
		}
		cands = append(cands, cd)
	}
	p := buildFindRefusal(len(strong), cands, asOf)
	for len(cands) > 1 && core.RefusalSize(p) > core.RefusalBudget-findSlack {
		cands = cands[:len(cands)-1]
		p = buildFindRefusal(len(strong), cands, asOf)
	}
	// One candidate is always listed: while it is still over, as letters
	// that JSON escapes make it, its whys go, then its title is cut.
	for len(cands) == 1 && core.RefusalSize(p) > core.RefusalBudget-findSlack && !guardDupRefusalOneCut.Off() {
		if cd := &cands[0]; len(cd.Why) > 0 {
			cd.Why = cd.Why[:len(cd.Why)-1]
		} else if n := len([]rune(cd.Title)); n > 8 {
			cd.Title = cutEllipsis(cd.Title, n-8)
		} else {
			break
		}
		p = buildFindRefusal(len(strong), cands, asOf)
	}
	return p, cands
}

// buildFindRefusal is the refusal listing cands of n strong candidates.
func buildFindRefusal(n int, cands []findCandidate, asOf int64) *problem.Problem {
	keys := make([]string, len(cands))
	open := ""
	for i, cd := range cands {
		keys[i] = cd.Key
		if open == "" && cd.ClosedAs == "" {
			open = cd.Key
		}
	}
	if open == "" && len(cands) > 0 && guardDupRefusalPassable.Off() {
		open = cands[0].Key
	}
	var with []map[string]any
	if open != "" {
		with = append(with, map[string]any{"duplicate_of": open})
	}
	with = append(with, map[string]any{"relates_to": keys},
		map[string]any{"not_duplicate_of": map[string]any{"keys": keys, "because": ""}})
	detail := fmt.Sprintf("%d tickets strongly match; nothing was stored.", n)
	if n == 1 {
		detail = "1 ticket strongly matches; nothing was stored."
	}
	var fix string
	if open != "" {
		fix = fmt.Sprintf("Add your report to %s (duplicate_of), link the listed (relates_to), or say why yours differs "+
			"(not_duplicate_of, with because): resend under the same idempotency key with one of resend_with.", open)
	} else {
		fix = "None listed is open, and a closed ticket is never added to (duplicate_of): link the listed (relates_to), or say why " +
			"yours differs (not_duplicate_of, with because); resend under the same idempotency key with one of resend_with."
	}
	p := problem.New(problem.CodePossibleDuplicate, detail, "")
	if left := n - len(cands); left > 0 {
		fix += fmt.Sprintf(" Answering the %d listed is enough.", len(cands))
		p = p.With("omitted", map[string]int{"candidates": left})
	}
	p.Fix = fix
	return p.With("candidates", cands).With("as_of_seq", asOf).With("resend_with", with)
}

// cutEllipsis cuts s to at most n characters, the last an ellipsis when
// it cut.
func cutEllipsis(s string, n int) string {
	if cut, ok := cutRunes(s, n-1); ok {
		return cut + "…"
	}
	return s
}

// fitMember fits ticket.created's similar member to its 400 bytes: the
// because is cut first, then the shown keys from the last, then the named
// ones. A member with nothing in it is left out.
func fitMember(m *similarMember) *similarMember {
	if len(m.Shown) == 0 && len(m.Named) == 0 && m.Because == "" {
		return nil
	}
	size := func() int {
		b, _ := json.Marshal(m)
		return len(b)
	}
	if over := size() - similarBudget; over > 0 && m.Because != "" {
		if keep := len(m.Because) - over; keep >= 20 {
			m.Because = core.CutSent(m.Because, keep)
		} else {
			m.Because = ""
		}
	}
	for size() > similarBudget && len(m.Shown) > 0 {
		m.Shown = m.Shown[:len(m.Shown)-1]
	}
	for size() > similarBudget && len(m.Named) > 0 {
		m.Named = m.Named[:len(m.Named)-1]
	}
	return m
}

// findApply is the check's part of Apply, after the ticket and its
// derived rows are written: not_duplicate_of's distinct pairs, through the
// finder, relates_to's links, through the link source (R434), and the
// possible candidates' warning, under title, which
// records an agent_check row as AgentWarned does, never through
// AgentChecked, so agent_checks changes nothing here (R414).
func findApply(c *core.Cmd, t *target, ticketID, key string, out *api.TicketCreateOut) error {
	f := t.find
	if f == nil {
		return nil
	}
	if finder != nil {
		for _, ref := range f.distinct {
			if err := finder.Distinct(c, ticketID, ref.ID, f.because); err != nil {
				return err
			}
		}
	}
	if err := addRelated(c, &Ref{ID: ticketID, Key: key, WS: c.WS}, f.relates); err != nil {
		return err
	}
	ws := f.warning(&t.sp.Config, key, c.Actor.Kind == core.KindAgent)
	if len(ws) == 0 {
		return nil
	}
	out.Warnings = append(out.Warnings, ws...)
	switch {
	case guardDupWarnRecorded.Off():
	case guardDupOwnRule.Off():
		_, err := AgentChecked(c, ws, ObjectType, ticketID, ticketID)
		return err
	default:
		return AgentWarned(c, ws, ObjectType, ticketID, ticketID)
	}
	return nil
}

// warning is possible_duplicate under title, naming up to three possible
// candidates; its fix is link.add relates-to, or ticket.mark_duplicate of
// the new ticket where the workspace has the duplicate state and, for an
// agent, agents_may_merge is on.
func (f *findState) warning(cfg *workflow.Config, key string, agent bool) []problem.Violation {
	if len(f.warn) == 0 {
		return nil
	}
	parts := make([]string, len(f.warn))
	for i, row := range f.warn {
		parts[i] = fmt.Sprintf("%s (%d)", row.Key, row.Score)
	}
	detail := strings.Join(parts, ", ") + " may report the same problem: link " + key + " to it with link.add relates-to"
	if _, ok := cfg.StateByName(findDuplicateState); ok && (!agent || cfg.SimilarSettings().AgentsMayMerge) {
		detail += ", or merge " + key + " into it with ticket.mark_duplicate"
	}
	return []problem.Violation{{Code: problem.CodePossibleDuplicate, Field: "title", Detail: detail + "."}}
}
