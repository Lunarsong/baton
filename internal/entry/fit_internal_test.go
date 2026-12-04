package entry

import (
	"strings"
	"testing"
	"unicode/utf8"

	"baton/internal/api"
)

// TestExcerptOrderedThenCut (R290): a question's excerpt is its body
// ordered, own words first, on one line, then kept to excerptChars and
// marked cut; one that fits is whole and not marked. A note's is its first
// excerptChars characters on one line, as before.
func TestExcerptOrderedThenCut(t *testing.T) {
	const own = "Which level should the accounts file start from?"
	block := "```\n" + strings.Repeat("refund -12.00 order 1042 chargeback pending\n", 20) + "```"
	long := block + "\n\n" + own
	q := &entry{Type: api.EntryQuestion}
	got, more, _ := excerptOf(q, &details{body: long, bodyLength: len(long)})
	if !strings.HasPrefix(got, own+" ``` refund") || utf8.RuneCountInString(got) > excerptChars || strings.HasSuffix(got, " ") || !more {
		t.Errorf("a long question's excerpt: %q (%d characters), cut %v; want its own words first, at most %d characters, cut",
			got, utf8.RuneCountInString(got), more, excerptChars)
	}
	short := "```\nrefund -12.00\n```\n\n" + own
	if got, more, _ := excerptOf(q, &details{body: short, bodyLength: len(short)}); got != own+" ``` refund -12.00 ```" || more {
		t.Errorf("a short question's excerpt: %q, cut %v; want it whole, its own words first, not cut", got, more)
	}
	read := string([]rune(long)[:excerptChars])
	got, more, _ = excerptOf(&entry{Type: api.EntryNote}, &details{body: read, bodyLength: len(long)})
	if got != strings.Join(strings.Fields(read), " ") || !more {
		t.Errorf("a note's excerpt: %q, cut %v; want its first %d characters on one line, cut", got, more, excerptChars)
	}
}

// TestRowWorstCases: the entry.list rows whose fixed fields are longest at
// the write limits (version 3, sequence 1,000,000, author and closer
// handles of 40 bytes, a 400-character body read), each within RowBudget,
// and the excerpt each keeps logged (the review of slice 2a measured 20 to
// 27 bytes for these). The excerpt takes what the fixed fields leave: at
// least MinExcerpt where they allow it, as a current note's does; a row
// keeps its target and why, which the page links, and entry.get returns
// the entry whole. Guard: entry_row_fit.
func TestRowWorstCases(t *testing.T) {
	h40 := strings.Repeat("h", 40)
	id := func(c string) string { return "e_" + strings.Repeat(c, 26) }
	const at = 1791715443733
	d := &details{body: strings.Repeat("x", excerptChars), actor: `{"handle":"` + h40 + `"}`, closedBy: h40, bodyLength: api.EntryBodyMax}
	why := func(reason string) *api.CollapseWhy { return &api.CollapseWhy{Reason: reason, By: id("B"), At: at} }
	base := func(typ, state string) entry {
		return entry{ID: id("A"), Type: typ, State: state, Version: 3, CreatedSeq: 1_000_000, CreatedAt: at, AuthorKind: "agent",
			Confidence: api.ConfidenceVerified, ClosedAt: at}
	}
	correction := base(api.EntryCorrection, api.EntrySuperseded)
	correction.Target = id("T")
	reply := base(api.EntryAnswer, api.EntryCurrent)
	reply.Target = id("T")
	question := base(api.EntryQuestion, api.EntrySuperseded)
	question.Addressee = "role:" + strings.Repeat("r", 40)
	evidence := base(api.EntryEvidence, api.EntrySuperseded)
	evidence.EvidenceKey = strings.Repeat("k", 128)
	finding := base(api.EntryFinding, api.EntrySuperseded)
	finding.FindingNo = 999
	finding.Fields.Severity, finding.Fields.At = strings.Repeat("s", 40), strings.Repeat("a", 200)
	note := base(api.EntryNote, api.EntryCurrent)
	review := base(api.EntryReview, api.EntrySuperseded)
	review.Verdict = "NOT-READY"
	for _, c := range []struct {
		name string
		e    entry
		why  *api.CollapseWhy
		min  int
	}{
		{"a corrected correction", correction, why("corrected"), 1},
		{"an answer collapsed as a reply", reply, why("reply"), 1},
		{"a superseded question to a 40-character role", question, why("superseded"), 1},
		{"superseded evidence with a 128-character key", evidence, why("superseded"), 1},
		{"a superseded finding, 40-character severity, 200-character location", finding, why("superseded"), 1},
		{"a current note", note, nil, MinExcerpt},
		{"a corrected review, NOT-READY", review, why("corrected"), 1},
	} {
		r := makeRow(&c.e, d, c.why)
		n := encodedLen(r)
		t.Logf("%s: %d bytes, excerpt %d bytes", c.name, n, len(r.Excerpt))
		if n > RowBudget {
			t.Errorf("%s: %d bytes; the budget is %d", c.name, n, RowBudget)
		}
		if r.Verdict != c.e.Verdict {
			t.Errorf("%s: verdict %q; the row keeps %q whole", c.name, r.Verdict, c.e.Verdict)
		}
		if len(r.Excerpt) < c.min || !r.Truncated {
			t.Errorf("%s: excerpt %d bytes, truncated %v; want at least %d, marked", c.name, len(r.Excerpt), r.Truncated, c.min)
		}
		if c.e.Target != "" && r.Target != c.e.Target || c.why != nil && (r.Why == nil || r.Why.By != c.why.By) {
			t.Errorf("%s: the row lost its target or why: %+v", c.name, r)
		}
	}
}

// TestRowJoinedLines (BAT-80): an uncut row whose excerpt sets lines of the
// body on one line says so (joined), so the ticket reads the entry whole and
// keeps its paragraphs; a body of one line, white space around it aside, is
// not joined. A cut row says truncated, never joined, and every row whose
// body has a line break says one of the two, at whatever length the body
// brings the row to its budget.
func TestRowJoinedLines(t *testing.T) {
	at := int64(1791715443733)
	d := func(body string) *details {
		return &details{body: body, bodyLength: utf8.RuneCountInString(body), actor: `{"handle":"impl-2"}`}
	}
	row := func(typ, body string) api.EntryRow {
		return makeRow(&entry{ID: "e_" + strings.Repeat("A", 26), Type: typ, State: api.EntryCurrent, Version: 1, CreatedSeq: 40, CreatedAt: at, AuthorKind: "agent"}, d(body), nil)
	}
	for _, c := range []struct {
		typ, body, excerpt string
		joined             bool
	}{
		{api.EntryNote, "The drawings are done.\n\nThe mirror rule is next.", "The drawings are done. The mirror rule is next.", true},
		{api.EntryAnswer, "Yes.\nFrom the second level.", "Yes. From the second level.", true},
		{api.EntryQuestion, "Which level?\n\n> the accounts file", "Which level? > the accounts file", true},
		{api.EntryNote, "  Drawings are next.\n", "Drawings are next.", false},
		{api.EntryNote, "Drawings  are next.", "Drawings are next.", false},
	} {
		r := row(c.typ, c.body)
		if r.Excerpt != c.excerpt || r.Joined != c.joined || r.Truncated {
			t.Errorf("a %s of %q: excerpt %q, joined %v, truncated %v; want %q, joined %v, not truncated", c.typ, c.body, r.Excerpt, r.Joined, r.Truncated, c.excerpt, c.joined)
		}
	}
	long := strings.Repeat("x", excerptChars-2) + "\n\ny"
	if r := makeRow(&entry{ID: "e_" + strings.Repeat("A", 26), Type: api.EntryNote, State: api.EntryCurrent, Version: 1}, &details{body: long[:excerptChars], bodyLength: len(long)}, nil); !r.Truncated || r.Joined {
		t.Errorf("a cut row: truncated %v, joined %v; want truncated, not joined", r.Truncated, r.Joined)
	}
	// A hand-off's row shows its stopped_at: joined when that has lines.
	for stopped, joined := range map[string]bool{"At the rim.\n\nThe mirror is next.": true, "At the rim.": false} {
		h := entry{ID: "e_" + strings.Repeat("A", 26), Type: api.EntryHandoff, State: api.EntryCurrent, Version: 1}
		h.Fields.StoppedAt = stopped
		if r := makeRow(&h, d("Handing over."), nil); r.Joined != joined || r.Truncated {
			t.Errorf("a hand-off stopped at %q: excerpt %q, joined %v, truncated %v; want joined %v, not truncated", stopped, r.Excerpt, r.Joined, r.Truncated, joined)
		}
	}
	// A row that fits, its body going on past the read, says truncated alone.
	blank := "Yes.\n\n" + strings.Repeat("\n", excerptChars-10) + "Next"
	if r := makeRow(&entry{ID: "e_" + strings.Repeat("A", 26), Type: api.EntryNote, State: api.EntryCurrent, Version: 1}, &details{body: blank, bodyLength: excerptChars + 50}, nil); r.Excerpt != "Yes. Next" || !r.Truncated || r.Joined {
		t.Errorf("a row that fits, its body going on: excerpt %q, truncated %v, joined %v; want \"Yes. Next\", truncated, not joined", r.Excerpt, r.Truncated, r.Joined)
	}
	for n := 1; n <= excerptChars-2; n++ {
		r := row(api.EntryNote, "a\n"+strings.Repeat("x", n))
		if size := encodedLen(r); size > RowBudget || r.Truncated == r.Joined {
			t.Fatalf("a note of %d characters on two lines: %d bytes, truncated %v, joined %v; want at most %d bytes, truncated or joined, not both",
				n+2, size, r.Truncated, r.Joined, RowBudget)
		}
	}
}
