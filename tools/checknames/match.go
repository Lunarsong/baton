package main

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// separatorRun is what a space, hyphen or underscore inside an entry matches:
// any run of whitespace (Unicode space separators included, so a no-break
// space or a line wrap counts), hyphens and underscores, or nothing.
const separatorRun = `[\s\p{Zs}_\-]*`

var separators = regexp.MustCompile(`[\s\p{Zs}_\-]+`)

// entryWords splits an entry at its spaces, hyphens and underscores.
func entryWords(entry string) []string {
	var words []string
	for _, w := range separators.Split(entry, -1) {
		if w != "" {
			words = append(words, w)
		}
	}
	return words
}

type matcher struct {
	entries []compiled
}

type compiled struct {
	n  int // the entry's 1-based position in the list
	re *regexp.Regexp
}

type hit struct {
	entry      int
	start, end int
}

// newMatcher compiles one pattern per entry. An entry whose pattern repeats an
// earlier one keeps its number but is not matched again, so a name listed in
// two sources is reported once, under its first number.
func newMatcher(names []string) (*matcher, error) {
	m := &matcher{}
	seen := map[string]bool{}
	for i, name := range names {
		pat := entryPattern(name)
		if seen[pat] {
			continue
		}
		seen[pat] = true
		re, err := regexp.Compile(pat)
		if err != nil {
			return nil, fmt.Errorf("list entry %d cannot be compiled", i+1)
		}
		m.entries = append(m.entries, compiled{n: i + 1, re: re})
	}
	return m, nil
}

func entryPattern(name string) string {
	var pat string
	if guardOff("names_separators") {
		pat = regexp.QuoteMeta(strings.TrimSpace(name))
	} else {
		words := entryWords(name)
		for i, w := range words {
			words[i] = regexp.QuoteMeta(w)
		}
		pat = strings.Join(words, separatorRun)
	}
	if !guardOff("names_fold") {
		pat = "(?i)" + pat
	}
	return pat
}

// find returns every match of every entry in b, sorted by position.
func (m *matcher) find(b []byte) []hit {
	var hits []hit
	for _, e := range m.entries {
		for _, loc := range e.re.FindAllIndex(b, -1) {
			hits = append(hits, hit{entry: e.n, start: loc[0], end: loc[1]})
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].start != hits[j].start {
			return hits[i].start < hits[j].start
		}
		return hits[i].entry < hits[j].entry
	})
	return hits
}

// firstEntry returns the number of the first entry s matches, or 0.
func (m *matcher) firstEntry(s string) int {
	hits := m.find([]byte(s))
	if len(hits) == 0 {
		return 0
	}
	return hits[0].entry
}

// redact replaces each stretch of s that matches an entry with "[#n]". It
// repeats until nothing matches, since a replacement joins the text around it.
func (m *matcher) redact(s string) string {
	if guardOff("names_redact") {
		return s
	}
	for round := 0; round < 8; round++ {
		hits := m.find([]byte(s))
		if len(hits) == 0 {
			return s
		}
		var b strings.Builder
		pos := 0
		for i := 0; i < len(hits); {
			start, end, n := hits[i].start, hits[i].end, hits[i].entry
			for i++; i < len(hits) && hits[i].start < end; i++ {
				if hits[i].end > end {
					end = hits[i].end
				}
			}
			b.WriteString(s[pos:start])
			fmt.Fprintf(&b, "[#%d]", n)
			pos = end
		}
		b.WriteString(s[pos:])
		s = b.String()
	}
	// An entry made only of the marker's own characters could match forever;
	// say nothing rather than risk printing it.
	return "[output withheld: it would contain a list entry]"
}
