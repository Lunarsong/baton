package entry

import (
	"strings"
	"unicode/utf8"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
)

// The replies entry.list gives with replies=true (BAT-78): for each entry of
// the page how many entries reply to it (answersTo) and a line for each of
// the newest api.ReplyLinesMax, and a line for each entry that a reply on
// the page answers. They are drawn from the whole ticket as the page saw
// it, whatever its filters leave out and whichever page they are on, and
// count in the page's bytes.

var (
	guardLinesWithheld = guard.Declare("reply_lines_withheld",
		"a reply's line shows the words of a withdrawn or redacted entry")
	guardRowRedacted = guard.Declare("entry_row_redacted",
		"an entry's row says nothing of a redaction of its text, fields or evidence, or of a file it cites, so a page keeps the words it read whole")
	guardLinesAnswers = guard.Declare("reply_lines_answers",
		"a correction counts among the replies to the entry it corrects, and a finding among those to its review")
	guardLinesWhole = guard.Declare("reply_lines_whole",
		"an entry's replies are counted among the entries the list's filters keep, not all of the ticket's")
	guardLinesFit = guard.Declare("reply_lines_fit",
		"a page's replies do not count in its 8 KB")
)

const (
	// lineChars is how many characters of an entry's words a line keeps,
	// and lineBytes how many encoded bytes, which wide scripts reach first.
	lineChars = 120
	lineBytes = 240
)

// thread is who replies to whom on a ticket: each entry's replies, newest
// first.
type thread struct {
	v  *view
	to map[string][]*outline
}

// newThread reads the replies among from, the ticket's entries newest first.
func newThread(v *view, from []*outline) *thread {
	th := &thread{v: v, to: map[string][]*outline{}}
	for _, e := range from {
		if e.answersTo() || guardLinesAnswers.Off() && e.Target != "" {
			th.to[e.Target] = append(th.to[e.Target], e)
		}
	}
	return th
}

// newest is e's newest replies, as many as entry.list gives, oldest first.
func (th *thread) newest(e *outline) []*outline {
	all := th.to[e.ID]
	n := min(len(all), api.ReplyLinesMax)
	out := make([]*outline, 0, n)
	for i := n - 1; i >= 0; i-- {
		out = append(out, all[i])
	}
	return out
}

// answered is the entry e replies to, nil for one that is no reply.
func (th *thread) answered(e *outline) *outline {
	if !e.answersTo() {
		return nil
	}
	return th.v.byID[e.Target]
}

// more are the ids of the lines the rows of page need, each once, that are
// not on the page themselves.
func (th *thread) more(page []*outline) []string {
	seen := map[string]bool{}
	for _, e := range page {
		seen[e.ID] = true
	}
	var out []string
	add := func(e *outline) {
		if e != nil && !seen[e.ID] {
			seen[e.ID] = true
			out = append(out, e.ID)
		}
	}
	for _, e := range page {
		add(th.answered(e))
		for _, r := range th.newest(e) {
			add(r)
		}
	}
	return out
}

// given are the ids of the words the page's reply lines were given to, when
// others hold now, and of the corrections of the questions among them.
func (th *thread) given(page []*outline) []string {
	var out []string
	of := func(x *outline) {
		for _, w := range []*outline{th.v.givenTo(x), th.v.correction(x)} {
			if w != nil {
				out = append(out, w.ID)
			}
		}
	}
	for _, e := range page {
		for _, x := range th.newest(e) {
			of(x)
		}
		if x := th.answered(e); x != nil {
			of(x)
		}
	}
	return out
}

// lines are the page's replies and what its own replies answer, in the
// page's order.
func (th *thread) lines(page []*outline, ds map[string]*details) (replies []api.EntryReplies, answering []api.EntryLine) {
	seen := map[string]bool{}
	for _, e := range page {
		if n := len(th.to[e.ID]); n > 0 {
			r := api.EntryReplies{Entry: e.ID, Total: n}
			for _, x := range th.newest(e) {
				r.Lines = append(r.Lines, th.line(x, ds))
			}
			replies = append(replies, r)
		}
		if x := th.answered(e); x != nil && !seen[x.ID] {
			seen[x.ID] = true
			answering = append(answering, th.line(x, ds))
		}
	}
	return replies, answering
}

// line is an entry on one line: its row's excerpt, cut at the end of a
// word, or no words when it is withdrawn or redacted.
func (th *thread) line(e *outline, ds map[string]*details) api.EntryLine {
	d := ds[e.ID]
	l := api.EntryLine{ID: e.ID, Type: e.Type, State: e.State, Seq: e.CreatedSeq, CreatedAt: e.CreatedAt, AuthorKind: e.AuthorKind}
	if w := th.v.why(e); w != nil {
		l.Corrected = w.Reason == "corrected"
	}
	if x := th.v.givenTo(e); x != nil {
		l.GivenTo = givenLine(x, ds[x.ID])
	}
	if x := th.v.correction(e); x != nil {
		l.Correction = correctionOf(x, ds[x.ID])
	}
	words, more, _ := excerptOf(d.entry, d)
	l.Author = handleOf(d.actor)
	// Its event says a redaction took its text, and its words are what the
	// redaction left, so a note that only quotes one is shown.
	l.Redacted = d.redacted && strings.HasPrefix(words, "redacted by ") && len(words) <= api.RedactionMarkerMax
	if (l.Redacted || e.State == api.EntryWithdrawn) && !guardLinesWithheld.Off() {
		return l
	}
	fits, _ := cutBytes(words, lineBytes)
	words, cut := core.CutWords(words, min(lineChars, utf8.RuneCountInString(fits))+1)
	if cut {
		words = strings.TrimSuffix(words, core.Ellipsis)
	}
	l.Excerpt, l.Truncated = words, cut || more
	return l
}
