package core

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"baton/internal/guard"
	"baton/internal/problem"
)

// The response budgets of appendix C2, in bytes as sent. They hold at the
// write limits (invariant I20; slice 1 ruling R14): a page stops at its byte
// budget as well as at its count, and a row or answer whose fields can
// outgrow its budget is cut and marked truncated, naming in the contract the
// operation that returns it whole.
const (
	// RowBudget is a list row's budget: C2's "about 300 bytes", which plan
	// section 9 sets at 360.
	RowBudget = 360
	// PageBudget bounds a list page: C2's page of 20 rows in 8 KB. A page
	// holds up to its limit's rows or PageBudget bytes, whichever comes
	// first, and its cursor carries on from the last row it holds.
	PageBudget = 8 * 1024
	// FeedPageBudget bounds a feed page: C2's 50 compact events in 16 KB.
	FeedPageBudget = 16 * 1024
	// AnswerBudget bounds a write's acknowledgement that carries a secret,
	// a command or a new session (plan section 9: 1 KB).
	AnswerBudget = 1024
	// DisplayBytes is the display budget of a free-text value a row or an
	// answer may cut: a display name, a label, a reason, or what a client
	// reports of itself (model, harness, harness version).
	DisplayBytes = 40
	// NameBytes is what a name (a handle, host label, role label or
	// workspace name) is cut to when a row must cut its names too.
	NameBytes = 20
)

var guardPageBytes = guard.Declare("page_bytes",
	"a list or feed page is bounded by its count alone, so a page of long rows passes its byte budget")

// EncodedLen is v's size as the HTTP layer sends a reply: encoding/json
// without HTML escaping, with no trailing newline.
func EncodedLen(v any) int {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return 1 << 30
	}
	return buf.Len() - 1
}

// textLen is a string's encoded size, less the quotes.
func textLen(s string) int { return EncodedLen(s) - 2 }

// Ellipsis ends a cut text.
const Ellipsis = "…"

// CutText cuts s on a character boundary so that its encoded size, less
// the quotes, is at most n bytes, ending it in "…" (counted) when it cuts.
// It reports whether it cut. A text cut to fewer bytes than the ellipsis
// itself is just the ellipsis.
func CutText(s string, n int) (string, bool) {
	if textLen(s) <= n {
		return s, false
	}
	n -= len(Ellipsis)
	used := 0
	for i, r := range s {
		w := textLen(string(r))
		if used+w > n {
			return s[:i] + Ellipsis, true
		}
		used += w
	}
	return s, false
}

// CutSent cuts s as CutText does, measured as a problem document sends it:
// encoding/json escapes <, > and & there too.
func CutSent(s string, n int) string {
	sent := func(x string) int { b, _ := json.Marshal(x); return len(b) - 2 }
	if sent(s) <= n {
		return s
	}
	n -= len(Ellipsis)
	used := 0
	for i, r := range s {
		w := sent(string(r))
		if used+w > n {
			return s[:i] + Ellipsis
		}
		used += w
	}
	return s
}

// ViolationCut is what each violation's detail is cut to, in bytes as sent,
// when a refusal that lists violations is over its envelope.
const ViolationCut = 160

// FitViolations fits a refusal that lists violations to RefusalBudget
// (appendix C2; slice 1 ruling R14: the envelope wins over "every problem
// at once"): each violation's detail is cut to ViolationCut bytes as sent,
// then the violations it cannot hold are left out, keeping at least one,
// and counted under "omitted". When it leaves any out, its fix is
// fix(listed, all), which says how many it lists and names where every one
// is.
func FitViolations(p *problem.Problem, fix func(listed, all int) string) *problem.Problem {
	if RefusalSize(p) <= RefusalBudget {
		return p
	}
	all := len(p.Violations)
	full := make([]problem.Violation, all)
	copy(full, p.Violations)
	for i := range full {
		full[i].Detail = CutSent(full[i].Detail, ViolationCut)
	}
	with := func(listed int) *problem.Problem {
		r := *p
		r.Violations = full[:listed]
		if listed < all {
			r.Fix = fix(listed, all)
			return r.With("omitted", map[string]int{"violations": all - listed})
		}
		return &r
	}
	list := full
	size := func() int { return RefusalSize(with(len(list))) }
	if all > 1 && size() > RefusalBudget {
		KeepFitting(&list, RefusalBudget, size)
		if len(list) == 0 {
			list = full[:1]
		}
	}
	return with(len(list))
}

// KeyList joins keys for a refusal that groups a rule broken once per entry
// of a list into one violation ("PA, PB and PC"): as many as fit in n bytes
// as sent, then "and K more", counted in the n bytes, so that the group's
// size is bounded however long the list (slice 1 ruling R14). It reports
// how many it names. At least one key is named.
func KeyList(keys []string, n int) (string, int) {
	join := func(k int) string {
		list := keys[:k]
		more := len(keys) - k
		switch {
		case more > 0:
			return strings.Join(list, ", ") + fmt.Sprintf(" and %d more", more)
		case k == 1:
			return list[0]
		default:
			return strings.Join(list[:k-1], ", ") + " and " + list[k-1]
		}
	}
	if len(keys) == 0 {
		return "", 0
	}
	sent := func(x string) int { b, _ := json.Marshal(x); return len(b) - 2 }
	k := len(keys)
	for k > 1 && sent(join(k)) > n {
		k--
	}
	return join(k), k
}

// AndList joins words as "a", "a and b" or "a, b and c", whole: KeyList
// for a list that is bounded already.
func AndList(words []string) string {
	if len(words) < 2 {
		return strings.Join(words, "")
	}
	return strings.Join(words[:len(words)-1], ", ") + " and " + words[len(words)-1]
}

// Cut cuts *s to n bytes as CutText does, and reports whether it cut.
func Cut(s *string, n int) bool {
	var cut bool
	*s, cut = CutText(*s, n)
	return cut
}

// CutRunes cuts s to at most n characters; it reports whether it cut.
func CutRunes(s string, n int) (string, bool) {
	if utf8.RuneCountInString(s) <= n {
		return s, false
	}
	i := 0
	for j := range s {
		if i == n {
			return s[:j], true
		}
		i++
	}
	return s, false
}

// WordBack is how far, in characters, CutWords looks back for a space.
const WordBack = 40

// CutWords cuts s to at most n characters, ending it in "…" (counted) when
// it cuts: CutRunes' cut to n-1 characters, ending on a whole word when a
// space falls within the cut's last WordBack characters; with none there it
// keeps CutRunes' cut. A limit with no room before the ellipsis leaves just
// the ellipsis. It reports whether it cut.
func CutWords(s string, n int) (string, bool) {
	if utf8.RuneCountInString(s) <= n {
		return s, false
	}
	cut, _ := CutRunes(s, max(n-1, 0))
	if next, _ := utf8.DecodeRuneInString(s[len(cut):]); unicode.IsSpace(next) {
		if w := strings.TrimRightFunc(cut, unicode.IsSpace); w != "" {
			return w + Ellipsis, true
		}
		return cut + Ellipsis, true
	}
	if i := strings.LastIndexFunc(cut, unicode.IsSpace); i >= 0 && utf8.RuneCountInString(cut[i:]) <= WordBack {
		if w := strings.TrimRightFunc(cut[:i], unicode.IsSpace); w != "" {
			return w + Ellipsis, true
		}
	}
	return cut + Ellipsis, true
}

// Fit cuts a row or an answer to budget: when size() is over budget, it
// sets *truncated (whose bytes then count) and applies each cut in order,
// stopping as soon as size() is within budget. It reports whether it cut.
// The last cut must leave the value within budget at every write limit;
// the golden-size tests check it.
func Fit(size func() int, budget int, truncated *bool, cuts ...func()) bool {
	if size() <= budget {
		return false
	}
	*truncated = true
	for _, cut := range cuts {
		cut()
		if size() <= budget {
			break
		}
	}
	return true
}

// FitPage returns how many of a page's n candidate rows it holds: the
// most k, and at least one when n > 0, for which size(k), the page's
// encoded size with its first k rows and the cursor it would then carry,
// is within budget. A page that stops short of n says has_more, or carries
// a cursor, from its last row, so the client is never told less than the
// truth: the next page carries on from there.
func FitPage(n, budget int, size func(k int) int) int {
	if n <= 1 || guardPageBytes.Off() || size(n) <= budget {
		return n
	}
	lo, hi := 1, n-1 // size(lo) may pass the budget: one row always goes
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if size(mid) <= budget {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return lo
}

// KeepFitting keeps the longest prefix of list, possibly empty, with which
// size() is within budget, setting *list as it goes; it returns how many it
// kept.
func KeepFitting[T any](list *[]T, budget int, size func() int) int {
	full := *list
	lo, hi := 0, len(full)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		*list = full[:mid]
		if size() <= budget {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	*list = full[:lo]
	return lo
}
