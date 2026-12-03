package mdref

import (
	"regexp"
	"strings"

	"github.com/yuin/goldmark/text"

	"baton/internal/guard"
)

// Mentions (BAT-67). A mention is @handle in markdown's text, outside code,
// an image, a link and an address found in prose: an "@" with no letter,
// digit, "_", ".", "-", "/" or "@" just before it, then a handle as
// api.PatternHandle writes one, ending in a letter or digit, so "ask
// @impl-2." names impl-2 and an email address names no one. Capitals name
// the handle they spell (R417): "@Lead" mentions lead, as handles are
// always lower case.

var guardMentionProse = guard.Declare("mention_prose",
	"an @handle inside code or a link is read as a mention")

// MentionsMax is how many handles one text mentions at most; any after
// them are text.
const MentionsMax = 20

var mention = regexp.MustCompile(`(?:^|[^A-Za-z0-9_.\-/@])@([A-Za-z0-9](?:[A-Za-z0-9._-]{0,38}[A-Za-z0-9])?)`)

// Mentions returns the distinct handles markdown mentions, in lower case,
// in the order each first appears, at most MentionsMax.
func Mentions(markdown string) []string { return mentions(markdown, guardMentionProse.Off()) }

// PlainMentions is Mentions of a plain text, not Markdown, as a document
// comment is (R390): a handle between backticks or brackets is a mention
// too, as the comment shows it linked.
func PlainMentions(s string) []string { return mentions(s, true) }

func mentions(markdown string, plain bool) []string {
	if !strings.Contains(markdown, "@") {
		return nil
	}
	src := []byte(markdown)
	var out []string
	seen := map[string]bool{}
	add := func(run []byte) {
		for _, m := range mention.FindAllSubmatchIndex(run, -1) {
			// A handle that runs on past 40 characters or into another "@": no mention.
			if end := m[3]; end < len(run) && (wordByte(run[end]) || run[end] == '@') {
				continue
			}
			if h := strings.ToLower(string(run[m[2]:m[3]])); !seen[h] && len(out) < MentionsMax {
				seen[h] = true
				out = append(out, h)
			}
		}
	}
	if plain {
		add(src)
		return out
	}
	bareWalk(md.Parser().Parse(text.NewReader(src)), src, add)
	return out
}
