package mdref

import (
	"regexp"
	"strings"
)

// A fence's opening and closing lines, and a quote's line, as
// web/src/lib/markdown.ts's ownWordsFirst reads them (R288).
var (
	fenceOpen  = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})(.*)$")
	fenceClose = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})[ \t]*$")
	quoteLine  = regexp.MustCompile("^ {0,3}>")
)

// OwnWordsFirst is a question's Markdown with its own words first (R288):
// every line outside a fenced block and outside a > quote, in order, each
// run of them a paragraph; then the quoted and fenced blocks, each whole,
// in order. A fence opens on a line of at most three spaces and three or
// more backticks (no backtick after them) or tildes, and runs to a line of
// at most three spaces and as many of the same character or more, or to
// the end; a > line inside it is the fence's, and a fence line after a >
// is the quote's. A line's closing CR goes. A question with no words of
// its own, or with no block, comes back as given. What it returns is still
// Markdown. The web's ownWordsFirst reads the same corpus,
// testdata/ownfirst.json.
func OwnWordsFirst(md string) string {
	type part struct {
		kind  byte // 'o' the question's own, 'q' a quote, 'f' a fence
		lines []string
	}
	var parts []part
	fence := ""
	for _, line := range strings.Split(md, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if fence != "" {
			parts[len(parts)-1].lines = append(parts[len(parts)-1].lines, line)
			if m := fenceClose.FindStringSubmatch(line); m != nil && m[1][0] == fence[0] && len(m[1]) >= len(fence) {
				fence = ""
			}
			continue
		}
		var kind byte
		if len(parts) > 0 {
			kind = parts[len(parts)-1].kind
		}
		open := fenceOpen.FindStringSubmatch(line)
		switch {
		case quoteLine.MatchString(line):
			if kind != 'q' {
				parts = append(parts, part{kind: 'q'})
			}
		case open != nil && !(open[1][0] == '`' && strings.Contains(open[2], "`")):
			parts = append(parts, part{kind: 'f'})
			fence = open[1]
		case kind != 'o':
			parts = append(parts, part{kind: 'o'})
		}
		parts[len(parts)-1].lines = append(parts[len(parts)-1].lines, line)
	}
	blank := func(s string) bool { return strings.Trim(s, " \t") == "" }
	var own, blocks []string
	for _, p := range parts {
		if p.kind != 'o' {
			blocks = append(blocks, strings.Join(p.lines, "\n"))
			continue
		}
		i, j := 0, len(p.lines)
		for i < j && blank(p.lines[i]) {
			i++
		}
		for j > i && blank(p.lines[j-1]) {
			j--
		}
		if i < j {
			own = append(own, strings.Join(p.lines[i:j], "\n"))
		}
	}
	if len(own) == 0 || len(blocks) == 0 {
		return md
	}
	return strings.Join(append(own, blocks...), "\n\n")
}
