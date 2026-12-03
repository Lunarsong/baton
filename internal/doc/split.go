package doc

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"baton/internal/guard"
	"baton/internal/mdref"
	"baton/internal/problem"
)

var guardSectionIDs = guard.Declare("doc_section_ids",
	"Split gives every section a new id, keeping none of the previous version's across a rename or a move")

// A version's limits (design-docs plan, section 3; doc.Validate).
const (
	MaxSections     = 64
	MaxSectionBytes = 16 << 10
	MaxVersionBytes = 256 << 10
)

// headingLine is an ATX heading: one to six #, then its text, without a
// closing run of #. Setext headings (underlined) start no section.
var headingLine = regexp.MustCompile(`^ {0,3}(#{1,6})(?:[ \t]+(.*?))?(?:[ \t]+#+)?[ \t]*$`)

// Split splits text into its sections, one per ATX heading outside code,
// keeping prev's ids across a move, and across a rename whose body is
// mostly kept (P2's A; R326). prev are the sections of prevText, the
// previous version. Its violations are doc_invalid's: text before the first
// heading (a heading missing), a heading with no text, a section over
// 16 KB, more than 64 sections, or a text over 256 KB. An empty text has no
// section.
func Split(text string, prev []Section, prevText string) ([]Section, []problem.Violation) {
	return splitFrom(text, prev, prevText, maxID(prev))
}

// splitFrom is Split where used is the highest id number any version of
// the document has used: a new section takes the next, so no id comes back
// for another section after a removal (a restore copies its version's ids).
func splitFrom(text string, prev []Section, prevText string, used int) ([]Section, []problem.Violation) {
	var v []problem.Violation
	bad := func(field, detail string) {
		v = append(v, problem.Violation{Code: problem.CodeDocInvalid, Field: field, Detail: detail})
	}
	if len(text) > MaxVersionBytes {
		bad("text", fmt.Sprintf("The text is %d bytes, over the 256 KB a version holds.", len(text)))
		return nil, v
	}
	secs := parse(text)
	if len(secs) == 0 && strings.TrimSpace(text) != "" || len(secs) > 0 && strings.TrimSpace(text[:secs[0].Start]) != "" {
		bad("text", "The text starts without a heading: every part of a document is under a heading (# Title).")
	}
	if len(secs) > MaxSections {
		bad("text", fmt.Sprintf("The text has %d sections, over the 64 a document holds.", len(secs)))
		return nil, v
	}
	for i, s := range secs {
		if s.Heading == "" {
			bad(fmt.Sprintf("text.sections[%d]", i), fmt.Sprintf("Section %d's heading has no text.", i+1))
		}
		if n := s.End - s.Start; n > MaxSectionBytes {
			bad(fmt.Sprintf("text.sections[%d]", i), fmt.Sprintf("Section %d (%.60s) is %d bytes, over the 16 KB a section holds.", i+1, s.Heading, n))
		}
	}
	if len(v) > 0 {
		return nil, v
	}
	if used < maxID(prev) {
		used = maxID(prev)
	}
	assign(secs, prev, text, prevText, used)
	return secs, nil
}

// parse finds the sections' headings, levels and bounds, without ids.
func parse(text string) []Section {
	code := mdref.Code(text)
	var out []Section
	for pos, c := 0, 0; pos < len(text); {
		eol := strings.IndexByte(text[pos:], '\n')
		next := len(text)
		if eol >= 0 {
			next = pos + eol + 1
		}
		for c < len(code) && code[c][1] <= pos {
			c++
		}
		inCode := c < len(code) && code[c][0] <= pos
		if m := headingLine.FindStringSubmatch(strings.TrimRight(text[pos:next], "\r\n")); m != nil && !inCode {
			if n := len(out); n > 0 {
				out[n-1].End = pos
			}
			out = append(out, Section{Heading: strings.TrimSpace(m[2]), Level: len(m[1]), Start: pos, End: len(text)})
		}
		pos = next
	}
	return out
}

// assign gives each section its id: prev's for the same heading, in order
// (a move, or a split's first part); then, between two sections kept, prev's
// next section of the same level that none kept and whose body it mostly
// keeps (a rename, R326); otherwise the next id above used, so a section
// removed and one added keep their own ids, comments and names.
func assign(secs, prev []Section, text, prevText string, used int) {
	taken := make([]bool, len(prev))
	from := make([]int, len(secs))
	for i := range from {
		from[i] = -1
	}
	if !guardSectionIDs.Off() {
		for i, s := range secs {
			for k, p := range prev {
				if !taken[k] && p.Heading == s.Heading {
					from[i], taken[k] = k, true
					break
				}
			}
		}
		last := -1
		for i := range secs {
			if from[i] >= 0 {
				last = from[i]
				continue
			}
			bound := len(prev)
			for j := i + 1; j < len(secs); j++ {
				if from[j] >= 0 {
					bound = from[j]
					break
				}
			}
			for k := last + 1; k < bound; k++ {
				if !taken[k] && prev[k].Level == secs[i].Level && bodyKept(prevText, prev[k], text, secs[i]) {
					from[i], taken[k], last = k, true, k
					break
				}
			}
		}
	}
	for i := range secs {
		if from[i] >= 0 {
			secs[i].ID = prev[from[i]].ID
			continue
		}
		used++
		secs[i].ID = "h" + strconv.Itoa(used)
	}
}

// bodyKept says whether section b of text keeps at least half the words of
// section a's body in prevText, its words after the heading line, counted
// with repeats (R326). A body with no words is kept: its heading alone
// changed. Bounds outside their text keep nothing.
func bodyKept(prevText string, a Section, text string, b Section) bool {
	wa, okA := bodyWords(prevText, a)
	wb, okB := bodyWords(text, b)
	if !okA || !okB {
		return false
	}
	left := map[string]int{}
	for _, w := range wb {
		left[w]++
	}
	kept := 0
	for _, w := range wa {
		if left[w] > 0 {
			left[w]--
			kept++
		}
	}
	return 2*kept >= len(wa)
}

// bodyWords is the words of s's body in text, after its heading line, and
// false when s's bounds fall outside text.
func bodyWords(text string, s Section) ([]string, bool) {
	if s.Start < 0 || s.Start > s.End || s.End > len(text) {
		return nil, false
	}
	body := text[s.Start:s.End]
	if nl := strings.IndexByte(body, '\n'); nl >= 0 {
		return strings.Fields(body[nl+1:]), true
	}
	return nil, true
}

// maxID is the highest id number among s.
func maxID(s []Section) int {
	m := 0
	for _, x := range s {
		if n, err := strconv.Atoi(strings.TrimPrefix(x.ID, "h")); err == nil && n > m {
			m = n
		}
	}
	return m
}

// fits says why sections cannot be text's: none for a text with a heading,
// or one whose bounds fall outside the text or out of order. Diff and
// Names answer it rather than an empty success (R322).
func fits(field, text string, s []Section) []problem.Violation {
	bad := func(d string) []problem.Violation {
		return []problem.Violation{{Code: problem.CodeDocInvalid, Field: field, Detail: d}}
	}
	if len(s) == 0 && len(parse(text)) > 0 {
		return bad("The text has headings, but no sections were given for it: split it first.")
	}
	end := 0
	for i, x := range s {
		if x.Start < end || x.End < x.Start || x.End > len(text) {
			return bad(fmt.Sprintf("Section %d (%s) does not fit the text: bytes %d to %d of %d.", i+1, x.ID, x.Start, x.End, len(text)))
		}
		end = x.End
	}
	return nil
}

// Diff is the change from version a to version b, by section and, inside
// a section, by word (P4's A): each section added, removed, renamed (its
// heading changed), changed (its text) or moved, b's order first, then
// those removed in a's. Words marks a change as [-removed-]{+added+}. Its
// violations say the sections do not fit their text (R322).
func Diff(a, b string, as, bs []Section) ([]SectionChange, []problem.Violation) {
	if v := append(fits("from", a, as), fits("to", b, bs)...); len(v) > 0 {
		return nil, v
	}
	inA := map[string]Section{}
	for _, s := range as {
		inA[s.ID] = s
	}
	inB := map[string]bool{}
	var keptA, keptB []string
	for _, s := range as {
		if containsID(bs, s.ID) {
			keptA = append(keptA, s.ID)
		}
	}
	for _, s := range bs {
		inB[s.ID] = true
		if _, ok := inA[s.ID]; ok {
			keptB = append(keptB, s.ID)
		}
	}
	stay := map[string]bool{}
	for _, id := range lcs(keptA, keptB) {
		stay[id] = true
	}
	var out []SectionChange
	for _, s := range bs {
		p, ok := inA[s.ID]
		ta, tb := "", b[s.Start:s.End]
		if ok {
			ta = a[p.Start:p.End]
		}
		c := SectionChange{SectionID: s.ID, Heading: s.Heading}
		switch {
		case !ok:
			c.Change = "added"
		case p.Heading != s.Heading:
			c.Change = "renamed"
		case ta != tb:
			c.Change = "changed"
		case !stay[s.ID]:
			c.Change = "moved"
		default:
			continue
		}
		if ok && ta != tb {
			c.Words = words(ta, tb)
		}
		out = append(out, c)
	}
	for _, s := range as {
		if !inB[s.ID] {
			out = append(out, SectionChange{SectionID: s.ID, Heading: s.Heading, Change: "removed"})
		}
	}
	return out, nil
}

func containsID(s []Section, id string) bool {
	for _, x := range s {
		if x.ID == id {
			return true
		}
	}
	return false
}

// lcs is a longest common subsequence of a and b.
func lcs(a, b []string) []string {
	n, m := len(a), len(b)
	t := make([][]int, n+1)
	for i := range t {
		t[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				t[i][j] = t[i+1][j+1] + 1
			} else {
				t[i][j] = max(t[i+1][j], t[i][j+1])
			}
		}
	}
	var out []string
	for i, j := 0, 0; i < n && j < m; {
		switch {
		case a[i] == b[j]:
			out = append(out, a[i])
			i, j = i+1, j+1
		case t[i+1][j] >= t[i][j+1]:
			i++
		default:
			j++
		}
	}
	return out
}

// maxWordCells bounds the word diff's table; past it, the part between the
// common start and end is marked removed and added whole.
const maxWordCells = 1 << 22

// words is the diff of two texts by word, marked [-removed-]{+added+}.
func words(a, b string) string {
	wa, wb := strings.Fields(a), strings.Fields(b)
	pre := 0
	for pre < len(wa) && pre < len(wb) && wa[pre] == wb[pre] {
		pre++
	}
	suf := 0
	for suf < len(wa)-pre && suf < len(wb)-pre && wa[len(wa)-1-suf] == wb[len(wb)-1-suf] {
		suf++
	}
	ma, mb := wa[pre:len(wa)-suf], wb[pre:len(wb)-suf]
	var common []string
	if len(ma)*len(mb) <= maxWordCells {
		common = lcs(ma, mb)
	}
	parts := append([]string(nil), wa[:pre]...)
	var del, add []string
	flush := func() {
		var s string
		if len(del) > 0 {
			s = "[-" + strings.Join(del, " ") + "-]"
		}
		if len(add) > 0 {
			s += "{+" + strings.Join(add, " ") + "+}"
		}
		if s != "" {
			parts = append(parts, s)
		}
		del, add = nil, nil
	}
	i, j := 0, 0
	for _, w := range common {
		for ; ma[i] != w; i++ {
			del = append(del, ma[i])
		}
		for ; mb[j] != w; j++ {
			add = append(add, mb[j])
		}
		flush()
		parts = append(parts, w)
		i, j = i+1, j+1
	}
	del, add = append(del, ma[i:]...), append(add, mb[j:]...)
	flush()
	return strings.Join(append(parts, wa[len(wa)-suf:]...), " ")
}

var (
	decisionKey = regexp.MustCompile(`\b[A-Z][A-Z0-9]{1,9}-D[1-9][0-9]{0,17}\b`)
	ticketKey   = regexp.MustCompile(`\b[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}\b`)
	opName      = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`)
	stateName   = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,39}$`)
	fileExt     = regexp.MustCompile(`\.(go|md|mdx|ts|tsx|js|jsx|mjs|json|sql|sh|yaml|yml|toml|html|css|py|txt|png|jpg|jpeg|svg|gif|webp|pdf|csv)$`)
)

// Names is the names each section cites (P3's A), each once a section, in
// the order they appear: ticket keys (kind ticket) and decision keys
// anywhere in its text; in a code span, a file (a path, or a name with a
// file's extension), an operation (dotted lower-case words) or a workflow
// state (one lower-case word). The store keeps a state only when the
// workspace's workflow has it, and reads a key whose ticket is an arc as
// kind arc. Its violations say the sections do not fit the text (R322).
func Names(text string, s []Section) ([]Ref, []problem.Violation) {
	if v := fits("text", text, s); len(v) > 0 {
		return nil, v
	}
	type at struct {
		pos int
		ref Ref
	}
	var found []at
	sectionAt := func(pos int) string {
		i := sort.Search(len(s), func(i int) bool { return s[i].End > pos })
		if i < len(s) && s[i].Start <= pos {
			return s[i].ID
		}
		return ""
	}
	add := func(pos int, kind, name string) {
		if id := sectionAt(pos); id != "" {
			found = append(found, at{pos, Ref{SectionID: id, Kind: kind, Name: name}})
		}
	}
	for _, m := range decisionKey.FindAllStringIndex(text, -1) {
		add(m[0], "decision", text[m[0]:m[1]])
	}
	for _, m := range ticketKey.FindAllStringIndex(text, -1) {
		add(m[0], "ticket", text[m[0]:m[1]])
	}
	for _, r := range mdref.Code(text) {
		span := strings.TrimSpace(text[r[0]:r[1]])
		switch {
		case span == "" || strings.ContainsAny(span, " \t\n"):
		case strings.Contains(span, "/") || fileExt.MatchString(span):
			add(r[0], "file", span)
		case opName.MatchString(span):
			add(r[0], "operation", span)
		case stateName.MatchString(span):
			add(r[0], "state", span)
		}
	}
	sort.SliceStable(found, func(i, j int) bool { return found[i].pos < found[j].pos })
	seen := map[Ref]bool{}
	var out []Ref
	for _, f := range found {
		if !seen[f.ref] {
			seen[f.ref] = true
			out = append(out, f.ref)
		}
	}
	return out, nil
}
