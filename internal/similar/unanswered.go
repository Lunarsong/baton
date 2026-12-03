package similar

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"baton/internal/core"
	"baton/internal/store"
)

// The related open tickets an agent's replies listed that it has not
// answered (find-step plan, section 6; R447): digest.get's
// may_also_resolve, and, from a day to seven days on, the notice on every
// reply to its session.

// RelatedNoticeAfter is how long a listing stands unanswered before the
// notice (a default; the design sets no time), and RelatedNoticeUntil how
// long after the listing the notice repeats, both ends included; then it
// stops (R448).
const (
	RelatedNoticeAfter = 24 * time.Hour
	RelatedNoticeUntil = 7 * 24 * time.Hour
)

// unansweredListings is how many of an agent's newest listings in a
// workspace Unanswered reads.
const unansweredListings = 100

// Suggestion is one related open ticket a reply listed to its agent:
// Listed by key, with its Title; By, the agent's ticket whose reply listed
// it, by key; At and Seq, the newest such listing's.
type Suggestion struct {
	Listed, Title, By string
	At, Seq           int64
}

// MayAlsoFix is why the digest lists a suggestion: "may also be fixed by
// your PA-7".
func MayAlsoFix(by string) string { return "may also be fixed by your " + by }

// RelatedNotice is a suggestion's notice: "PA-12 may also be fixed by your
// PA-7", and how to answer it.
func RelatedNotice(listed, by string) string {
	return listed + " " + MayAlsoFix(by) + ": link the two, or similar.dismiss the pair."
}

// Unanswered reads the suggestions of actor's newest 100 listings in
// workspace ws made at or before `before` that it has not answered: the
// listed ticket still open and not merged, no live link between it and
// the ticket that listed it either way, the pair not dismissed either way.
// Each pair once, at its newest listing; the newest first, and a
// listing's in its order.
func Unanswered(ctx context.Context, q store.Queryer, ws int64, actorID string, before int64) ([]Suggestion, error) {
	rows, err := q.QueryContext(ctx, `SELECT seq, at, ticket_ids, payload FROM event WHERE workspace_id = ? AND type = ? AND actor_id = ?
		AND at <= ? ORDER BY seq DESC LIMIT ?`, ws, EventRelatedShown, actorID, before, unansweredListings)
	if err != nil {
		return nil, err
	}
	type pair struct{ by, listed string } // the listing ticket's id, the listed key
	var order []pair
	when := map[pair][2]int64{}
	byIDs := map[string]bool{}
	numbers := map[int64]bool{}
	for rows.Next() {
		var seq, at int64
		var ids, payload string
		if err := rows.Scan(&seq, &at, &ids, &payload); err != nil {
			rows.Close()
			return nil, err
		}
		var tickets []string
		var p relatedShownPayload
		if err := json.Unmarshal([]byte(ids), &tickets); err != nil || len(tickets) == 0 {
			rows.Close()
			return nil, fmt.Errorf("similar.related_shown %d: tickets %s", seq, ids)
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			rows.Close()
			return nil, fmt.Errorf("similar.related_shown %d: %w", seq, err)
		}
		for _, key := range p.RelatedShown {
			pr := pair{tickets[0], key}
			if _, ok := when[pr]; ok {
				continue
			}
			_, n, _ := strings.Cut(key, "-")
			num, err := strconv.ParseInt(n, 10, 64)
			if err != nil {
				continue
			}
			order, when[pr] = append(order, pr), [2]int64{seq, at}
			byIDs[tickets[0]], numbers[num] = true, true
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(order) == 0 {
		return nil, err
	}
	// The listed keys' ids, then every ticket's key, title and state.
	listedIDs := map[string]string{}
	args := []any{ws}
	for n := range numbers {
		args = append(args, n)
	}
	rows, err = q.QueryContext(ctx, `SELECT id, number FROM ticket WHERE workspace_id = ? AND number IN (?`+strings.Repeat(", ?", len(numbers)-1)+`)`, args...)
	if err != nil {
		return nil, err
	}
	var all []string
	for rows.Next() {
		var id string
		var n int64
		if err := rows.Scan(&id, &n); err != nil {
			rows.Close()
			return nil, err
		}
		listedIDs[strconv.FormatInt(n, 10)] = id
		all = append(all, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	byArgs := make([]any, 0, len(byIDs))
	for id := range byIDs {
		all, byArgs = append(all, id), append(byArgs, id)
	}
	sp, err := loadSpace(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	ms, err := metas(ctx, q, ws, sp, all)
	if err != nil {
		return nil, err
	}
	// The pairs answered: linked either way, or dismissed either way.
	answered := map[[2]string]bool{}
	in := "(?" + strings.Repeat(", ?", len(byArgs)-1) + ")"
	read := func(query string) error {
		rows, err := q.QueryContext(ctx, query, append(append([]any{ws}, byArgs...), byArgs...)...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var a, b string
			if err := rows.Scan(&a, &b); err != nil {
				return err
			}
			answered[[2]string{a, b}], answered[[2]string{b, a}] = true, true
		}
		return rows.Err()
	}
	if err := read(`SELECT ticket_id, target_ticket_id FROM link WHERE workspace_id = ? AND removed_at IS NULL AND target_ticket_id IS NOT NULL
		AND (ticket_id IN ` + in + ` OR target_ticket_id IN ` + in + `)`); err != nil {
		return nil, err
	}
	if err := read(`SELECT ticket_a_id, ticket_b_id FROM similar_pair WHERE workspace_id = ? AND judged = 'dismissed'
		AND (ticket_a_id IN ` + in + ` OR ticket_b_id IN ` + in + `)`); err != nil {
		return nil, err
	}
	var out []Suggestion
	for _, pr := range order {
		_, n, _ := strings.Cut(pr.listed, "-")
		id := listedIDs[n]
		m, by := ms[id], ms[pr.by]
		if m == nil || by == nil || !m.open || m.merged || answered[[2]string{pr.by, id}] {
			continue
		}
		w := when[pr]
		out = append(out, Suggestion{Listed: m.key, Title: m.title, By: by.key, Seq: w[0], At: w[1]})
	}
	return out, nil
}

// RelatedNoticeFor is the notice due to actor at now: of the suggestion
// listed longest ago, of those in its workspaces unanswered for
// RelatedNoticeAfter and listed within RelatedNoticeUntil; "" when none.
func RelatedNoticeFor(ctx context.Context, q store.Queryer, actorID string, now int64) (string, error) {
	rows, err := q.QueryContext(ctx, `SELECT m.workspace_id FROM membership m JOIN workspace w ON w.id = m.workspace_id
		WHERE m.actor_id = ? AND `+core.LiveWorkspace("w")+` ORDER BY m.workspace_id`, actorID)
	if err != nil {
		return "", err
	}
	var spaces []int64
	for rows.Next() {
		var ws int64
		if err := rows.Scan(&ws); err != nil {
			rows.Close()
			return "", err
		}
		spaces = append(spaces, ws)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return "", err
	}
	var oldest *Suggestion
	for _, ws := range spaces {
		got, err := Unanswered(ctx, q, ws, actorID, now-RelatedNoticeAfter.Milliseconds())
		if err != nil {
			return "", err
		}
		for i := range got {
			if got[i].At < now-RelatedNoticeUntil.Milliseconds() {
				continue
			}
			if oldest == nil || got[i].At < oldest.At || got[i].At == oldest.At && got[i].Seq < oldest.Seq {
				oldest = &got[i]
			}
		}
	}
	if oldest == nil {
		return "", nil
	}
	return RelatedNotice(oldest.Listed, oldest.By), nil
}
