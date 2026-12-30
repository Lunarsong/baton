package entry

import (
	"bytes"
	"encoding/json"
	"strings"
	"unicode/utf8"

	"baton/internal/api"
	"baton/internal/mdref"
)

// The size budgets of the entry reads (slice 2a plan, section 5; appendix
// C2).
const (
	// RowBudget bounds an entry.list row, and each entry row of the
	// current-state view.
	RowBudget = 360
	// AckBudget bounds a write acknowledgement.
	AckBudget = 200
	// HandleBytes is what a row keeps of a handle once it must be cut, and
	// NameBytes of an evidence key, a finding's location or its severity
	// (R14's order).
	HandleBytes = 20
	NameBytes   = 40
	// MinExcerpt is the least a cut row keeps of its excerpt.
	MinExcerpt = 40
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
	return buf.Len() - 1
}

// cutBytes cuts s on a character boundary so that its encoded size, less
// the quotes, is at most n bytes; it reports whether it cut.
func cutBytes(s string, n int) (string, bool) {
	if encodedLen(s)-2 <= n {
		return s, false
	}
	used := 0
	for i, r := range s {
		w := encodedLen(string(r)) - 2
		if used+w > n {
			return s[:i], true
		}
		used += w
	}
	return s, false
}

// oneLine collapses a text's runs of white space to single spaces, for an
// excerpt.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// lines reports that a text, white space around it aside, has more than
// one line.
func lines(s string) bool { return strings.ContainsAny(strings.TrimSpace(s), "\n\r") }

// excerptOf is what a row shows of an entry: a hand-off's stopped_at, or
// the start of its body on one line, at most excerptChars characters. A
// question's body is ordered, its own words first (R288), before it is cut
// (R290). more reports that the body goes on past what the excerpt keeps;
// joined, that the text it shows has lines it sets on one.
func excerptOf(e *entry, d *details) (line string, more, joined bool) {
	if e.Type == api.EntryHandoff && e.Fields.StoppedAt != "" {
		return oneLine(e.Fields.StoppedAt), false, lines(e.Fields.StoppedAt)
	}
	if d == nil {
		return "", false, false
	}
	more = d.bodyLength > utf8.RuneCountInString(d.body)
	if e.Type != api.EntryQuestion {
		return oneLine(d.body), more, lines(d.body)
	}
	line = oneLine(mdref.OwnWordsFirst(d.body))
	if r := []rune(line); len(r) > excerptChars {
		line, more = strings.TrimRight(string(r[:excerptChars]), " "), true
	}
	return line, more, lines(d.body)
}

// makeRow is an entry's list row, fitted to RowBudget: the fixed fields
// first; then, once the row must be cut, handles to HandleBytes and the
// evidence key, a finding's location and severity to NameBytes (R14's
// order); the excerpt takes the rest, at least MinExcerpt bytes, and the
// row says truncated. An uncut row whose excerpt sets the text's lines on
// one says joined, so its reader can read the entry whole; a cut row says
// truncated alone. Where the fixed fields leave the excerpt less than
// MinExcerpt (a closed finding whose why names its superseder and closer),
// these go next, in order, until it has room: the key, location and
// severity to HandleBytes, the closer's handle, the location, the severity
// to 10 bytes, and the confidence tag. entry.get returns the entry whole.
func makeRow(e *entry, d *details, why *api.CollapseWhy) api.EntryRow {
	r := api.EntryRow{ID: e.ID, Type: e.Type, State: e.State, Version: e.Version, Seq: e.CreatedSeq, CreatedAt: e.CreatedAt,
		AuthorKind: e.AuthorKind, Confidence: e.Confidence, Number: e.number(), Severity: e.Fields.Severity, At: e.Fields.At,
		EvidenceKey: e.EvidenceKey, Target: e.Target, Addressee: e.Addressee, SortSteps: e.Fields.SortSteps, Verdict: e.Verdict}
	if e.Decision != nil {
		r.Decision = e.Decision.Decision
	}
	if d != nil {
		r.Author = handleOf(d.actor)
		r.Redacted = (d.redacted || d.fileGone) && !guardRowRedacted.Off()
	}
	if why != nil {
		w := *why
		if d != nil && !e.open() {
			w.Actor = d.closedBy
		}
		r.Why = &w
	}
	excerpt, more, joined := excerptOf(e, d)
	r.Excerpt, r.Truncated, r.Joined = excerpt, more, joined && !more
	if guardEntryRowFit.Off() || encodedLen(r) <= RowBudget {
		return r
	}
	r.Truncated, r.Joined = true, false
	r.Excerpt = ""
	room := func() int { return RowBudget - encodedLen(r) }
	cuts := []func(){
		func() {
			r.Author, _ = cutBytes(r.Author, HandleBytes)
			r.Addressee, _ = cutBytes(r.Addressee, HandleBytes)
			if r.Why != nil {
				r.Why.Actor, _ = cutBytes(r.Why.Actor, HandleBytes)
			}
			r.EvidenceKey, _ = cutBytes(r.EvidenceKey, NameBytes)
			r.At, _ = cutBytes(r.At, NameBytes)
			r.Severity, _ = cutBytes(r.Severity, NameBytes)
		},
		func() {
			r.EvidenceKey, _ = cutBytes(r.EvidenceKey, HandleBytes)
			r.At, _ = cutBytes(r.At, HandleBytes)
			r.Severity, _ = cutBytes(r.Severity, HandleBytes)
		},
		func() {
			if r.Why != nil {
				r.Why.Actor = ""
			}
		},
		func() { r.At = "" },
		func() { r.Severity, _ = cutBytes(r.Severity, 10) },
		func() { r.Confidence = "" },
	}
	for i, cut := range cuts {
		if i > 0 && room() >= MinExcerpt {
			break
		}
		cut()
	}
	n := room()
	if n < 0 {
		n = 0
	}
	r.Excerpt, _ = cutBytes(excerpt, n)
	return r
}
