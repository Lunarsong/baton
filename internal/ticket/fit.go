package ticket

import (
	"bytes"
	"encoding/json"
	"unicode/utf8"

	"baton/internal/api"
)

// The size budgets of the ticket reads (appendix C2, plan section 9). A list
// row is at most RowBudget bytes, 400, which keeps 68 title characters
// beside its holder and lease as short values, or fewer by what its arc
// and step take, so a page of 20 stays within 8 KB (R200, CM3-G1); a board
// card, which adds the last change's
// time and compact actor, at most CardBudget: 1,134, the smallest at which
// a card with every member at its longest keeps 61 title characters: 2d's
// behind and fields_missing (R174, CM2D-G4) beside slice 3's claim members
// (ruling 22, CM3-G9), the arcs' arc and paused (CMA-G3) and an approved
// ticket's to_do (BAT-187). The holder's
// responsible human (R367), 57 bytes at a 40-character handle, is cut
// first, whole, from a card over it, after the hold's start, taken_at, 25
// bytes, which leaves nothing else to be cut for its sake: a card over the
// budget is as it would be without that member, and not marked truncated
// for it, since a holder without it says so itself. A lean's lean_on, 43 bytes at a
// 30-character decision key, is cut whole from a card or row over its
// budget, after the holder's human, Not moved's by and the wait's target
// on a card, and after why on a row. A ready_for=me row adds why and carries neither an
// open wait (R180, B1R-G1, B1R-G2) nor a holder, which its why says
// (ruling 20): at most ReadyRowBudget, 498, RowBudget less the longest
// wait and holder and with the longest why, its focus place included
// (R206's CMA-G4), the smallest budget at which
// it keeps the title a row keeps within RowBudget with its wait and
// holder. A row or card over its budget is cut and marked truncated;
// ticket.get returns the ticket whole.
const (
	RowBudget      = 400
	ReadyRowBudget = RowBudget - len(`,"wait":"external"`) - len(`,"holder":"other"`) + len(`,"why":""`) + WhyBytes
	CardBudget     = 1134
	PageBudget     = 8 * 1024
	// NameBytes is what C1's overflow rule leaves a name of at most 40
	// characters (a type, state, priority, label, handle, host label or
	// role) once a row must be cut: at most 40 bytes as encoded.
	NameBytes = 40
	// minTitle is the shortest a title is cut to before the labels and
	// assignees are dropped instead.
	minTitle = 20
)

// encodedLen is v's size as the API sends a read: encoding/json without
// HTML escaping, as internal/httpapi writes it.
func encodedLen(v any) int {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return 1 << 30
	}
	return buf.Len() - 1 // the encoder's newline
}

// strLen is a string's size as encoded, quotes included.
func strLen(s string) int { return encodedLen(s) }

// cutBytes cuts s on a character boundary so that its encoded size, less
// the quotes, is at most n bytes; it reports whether it cut.
func cutBytes(s string, n int) (string, bool) {
	if strLen(s)-2 <= n {
		return s, false
	}
	// Characters are added while they fit: cheap enough at these sizes.
	out, used := 0, 0
	for i, r := range s {
		w := strLen(string(r)) - 2
		if used+w > n {
			return s[:i], true
		}
		used += w
		out = i + utf8.RuneLen(r)
	}
	return s[:out], out < len(s)
}

// cutTitleToFit cuts *title to the most characters with which size() is
// within budget, but not below min characters. It reports whether it cut.
func cutTitleToFit(title *string, min int, budget int, size func() int) bool {
	if size() <= budget {
		return false
	}
	full := *title
	n := utf8.RuneCountInString(full)
	lo, hi := 0, n // the answer is in [lo, hi]
	if min > n {
		min = n
	}
	lo = min
	*title, _ = cutRunes(full, lo)
	if size() > budget {
		return full != *title
	}
	for lo < hi {
		mid := (lo + hi + 1) / 2
		*title, _ = cutRunes(full, mid)
		if size() <= budget {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	*title, _ = cutRunes(full, lo)
	return full != *title
}

// fitNames cuts each name in a row by C1's overflow rule.
func fitNames(names ...*string) {
	for _, s := range names {
		*s, _ = cutBytes(*s, NameBytes)
	}
}

func fitList(list []string) []string {
	out := make([]string, len(list))
	for i, s := range list {
		out[i], _ = cutBytes(s, NameBytes)
	}
	return out
}

// fitRow cuts a list row to RowBudget bytes, or ReadyRowBudget with why,
// and marks it truncated: first why's role (WhyBytes), then lean_on,
// whole, then item, whole; then the names by C1's rule, then the labels
// and assignees down to one each, then the title down to a few characters,
// then the last label and assignee, then the title to what is left. The
// arc and the step are never cut: a row without them says the ticket has
// none. For the same reason an item with no step beside it, one of a step
// the plan has dropped, goes only when the rest cannot fit.
func fitRow(r *api.TicketRow) {
	budget := RowBudget
	if r.Why != "" {
		budget = ReadyRowBudget
	}
	fitRowTo(r, budget)
}

// fitRowTo cuts a list row to budget bytes as fitRow does.
func fitRowTo(r *api.TicketRow, budget int) {
	if guardRowFit.Off() {
		return
	}
	size := func() int { return encodedLen(r) }
	if size() > budget {
		r.Why, _ = cutBytes(r.Why, WhyBytes)
	}
	if size() > budget && r.LeanOn != "" {
		r.LeanOn, r.Truncated = "", true
	}
	if size() > budget && r.Item != "" {
		if r.Step == 0 {
			kept := *r
			fitRowShape(&kept, budget)
			if encodedLen(&kept) <= budget && len(kept.Title) >= min(minTitle, len(r.Title)) {
				*r = kept
				return
			}
		}
		r.Item, r.Truncated = "", true
	}
	fitRowShape(r, budget)
}

// fitRowShape cuts a list row's names, labels, assignees and title to
// budget bytes.
func fitRowShape(r *api.TicketRow, budget int) {
	size := func() int { return encodedLen(r) }
	var by []*string
	if r.CreatedBy != nil {
		by = []*string{&r.CreatedBy.Handle}
	}
	if r.StateEnteredBy != nil {
		by = append(by, &r.StateEnteredBy.Handle)
	}
	fitShape(size, budget, &r.Truncated, &r.Title, &r.Labels, &r.Assignees, []*string{&r.Type, &r.State, &r.Priority}, by)
}

// fitCard cuts a board card to CardBudget bytes the same way, cutting the
// actor's names too; when its hold began goes first, whole and unmarked,
// then its holder's responsible human, whole (R367), then who made its Not
// moved change, whole (R386), then its first wait's target, to NameBytes as
// encoded (slice 2c plan, section 5), then a lean's lean_on, whole. A card
// that lost any of these, or a name or a label, and keeps its whole title
// says title_whole beside truncated. One whose title is cut says truncated
// alone, a title that would fit but for the mark's own bytes among them.
func fitCard(c *api.Card) {
	if guardRowFit.Off() {
		return
	}
	size := func() int { return encodedLen(c) }
	title := c.Title
	if size() > CardBudget && c.Holder != nil {
		h := *c.Holder
		h.TakenAt = 0
		c.Holder = &h
	}
	if size() > CardBudget && c.Holder != nil && c.Holder.Responsible != "" {
		h := *c.Holder
		h.Responsible = ""
		c.Holder, c.Truncated = &h, true
	}
	if size() > CardBudget && c.BehindBy != "" {
		c.BehindBy, c.Truncated = "", true
	}
	if size() > CardBudget && c.Wait != nil {
		w := *c.Wait
		var cut bool
		if w.Target, cut = cutBytes(w.Target, NameBytes); cut {
			w.Truncated = true
		}
		c.Wait = &w
	}
	if size() > CardBudget && c.LeanOn != "" {
		c.LeanOn, c.Truncated = "", true
	}
	by := &c.Changed.By
	shape := func() {
		fitShape(size, CardBudget, &c.Truncated, &c.Title, &c.Labels, &c.Assignees, []*string{&c.Type, &c.Priority},
			[]*string{&by.Handle, &by.HostLabel, &by.Role})
	}
	shape()
	if c.Truncated && c.Title == title {
		// The mark's own bytes may cut the title after all; it then goes.
		c.TitleWhole = true
		shape()
		c.TitleWhole = c.Title == title
	}
}

// fitAgent cuts an Agents strip row to api.AgentRowBudget: its host label,
// then its handle, by C1's rule, then the host label to what is left. Its
// counts read "999+" above 999 (api.CountText), so they never grow it past
// that (R200, CM3-G2).
func fitAgent(a *api.BoardAgent) {
	if guardRowFit.Off() {
		return
	}
	size := func() int { return encodedLen(a) }
	if size() <= api.AgentRowBudget {
		return
	}
	a.Truncated = true
	for _, s := range []*string{&a.HostLabel, &a.Actor} {
		*s, _ = cutBytes(*s, NameBytes)
	}
	for _, s := range []*string{&a.HostLabel, &a.Actor} {
		if over := size() - api.AgentRowBudget; over > 0 {
			*s, _ = cutBytes(*s, max(0, strLen(*s)-2-over))
		}
	}
}

func fitShape(size func() int, budget int, truncated *bool, title *string, labels, assignees *[]string, names, actor []*string) {
	if size() <= budget {
		return
	}
	*truncated = true
	fitNames(names...)
	fitNames(actor...)
	*labels, *assignees = fitList(*labels), fitList(*assignees)
	for size() > budget && (len(*labels) > 1 || len(*assignees) > 1) {
		if len(*labels) >= len(*assignees) {
			*labels = (*labels)[:len(*labels)-1]
		} else {
			*assignees = (*assignees)[:len(*assignees)-1]
		}
	}
	if size() <= budget {
		return
	}
	full := *title
	cutTitleToFit(title, minTitle, budget, size)
	if size() <= budget {
		return
	}
	*labels, *assignees = nil, nil
	*title = full
	cutTitleToFit(title, 0, budget, size)
}
