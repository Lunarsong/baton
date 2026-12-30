package decision

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/ticket"
)

// Pictures named, not shown (BAT-309). A decision.raise or decision.amend,
// a person's or an agent's, that leaves a question, context or options that
// name the file of a picture on a ticket the decision blocks or is about,
// while no option has images, answers
// with one pictures_not_in_options warning on options: the file, and the
// decision.amend that puts it into an option, with the entry for its
// images. A picture the decision cites, or that another warning of the same
// answer names by its id, is left out. It never refuses: like context_long
// it comes after the fitted reply, whole, in at most unshownMax bytes.

var (
	guardUnshown = guard.Declare("pictures_not_in_options_warning",
		"a decision that names a picture's file and shows it in no option carries no pictures_not_in_options warning")
	guardUnshownTold = guard.Declare("pictures_not_in_options_told",
		"pictures_not_in_options lists a picture the decision cites, or one another warning of the same answer names")
	guardUnshownAsks = guard.Declare("pictures_not_in_options_asks",
		"a decision that names no picture's file, or has images in an option, reads its tickets' pictures")
)

// WarnPicturesNotInOptions is the warning of a decision that names a
// picture's file and has images in no option.
const WarnPicturesNotInOptions = "pictures_not_in_options"

const (
	// unshownMax is the most bytes the warning takes in the reply.
	unshownMax = 1024
	// unshownNameMax is the most bytes of a picture's file name its words
	// take, beside the entry's caption.
	unshownNameMax = 120
)

// pictureFile is a file name's end with a picture's ending, as a text or
// the file itself has it.
var pictureFile = regexp.MustCompile(`(?i)[^\s.]\.(?:png|jpe?g|gif|webp)(?:[^a-z0-9]|$)`)

// namedPicture is a picture whose file a decision's text names.
type namedPicture struct {
	id, name, ticket string
	at               int // where the text first names it
}

// picturesNotInOptions is d's pictures_not_in_options warning, after its
// references are resolved, or nil. told are the answer's other warnings.
func picturesNotInOptions(c *core.Cmd, d *row, told []problem.Violation) ([]problem.Violation, error) {
	if guardUnshown.Off() {
		return nil, nil
	}
	texts := []string{d.Question, d.Context}
	images := false
	for _, o := range d.Options {
		texts = append(texts, o.Label, o.Explanation, o.TradeOff)
		images = images || len(o.Images) > 0
	}
	text := strings.Join(texts, "\n")
	if (images || !pictureFile.MatchString(text)) && !guardUnshownAsks.Off() {
		return nil, nil
	}
	left, err := unshownPictures(c, d, text, told)
	if err != nil || len(left) == 0 || images {
		return nil, err
	}
	fix := fmt.Sprintf("call decision.amend on %s with expected_version %d and all its options again (they replace the ones it has), ", d.Key(), d.Version)
	entry := func(p namedPicture) string {
		name, _ := core.CutRunes(p.name, pictureNameMax)
		return ticket.ImageEntry(p.id, name)
	}
	warn := func(detail string) []problem.Violation {
		return []problem.Violation{{Code: WarnPicturesNotInOptions, Field: "options", Detail: detail}}
	}
	if len(left) == 1 {
		name, _ := core.CutText(left[0].name, unshownNameMax)
		return warn(fmt.Sprintf("The text names %s, a picture on %s, but the decision shows it nowhere: no option has images. To show it in the choice, %sadding %s to the images of the option it belongs to.",
			name, left[0].ticket, fix, entry(left[0]))), nil
	}
	for n := min(len(left), picturesListed); ; n-- {
		var b strings.Builder
		fmt.Fprintf(&b, "The text names %d pictures on its tickets, but the decision shows them nowhere: no option has images. To show them in the choice, %seach picture in the images of the option it belongs to:", len(left), fix)
		for _, p := range left[:n] {
			b.WriteString(" " + entry(p))
		}
		if more := len(left) - n; more > 0 {
			fmt.Fprintf(&b, " And %d more: baton call attachment.list key=%s has the next one's id.", more, left[n].ticket)
		}
		if out := warn(b.String()); n == 1 || core.EncodedLen(out[0]) <= unshownMax {
			return out, nil
		}
	}
}

// unshownPictures are the pictures on the tickets d blocks or is about
// whose files text names, in the order it names them: the newest of a name,
// and none of a name of which d cites one, or one of told names one by id.
func unshownPictures(c *core.Cmd, d *row, text string, told []problem.Violation) ([]namedPicture, error) {
	rows, err := c.Q.QueryContext(c.Ctx, `SELECT a.id, a.filename, t.number, EXISTS (SELECT 1 FROM attachment_ref r
			WHERE r.workspace_id = a.workspace_id AND r.attachment_id = a.id AND r.object = ? AND r.object_id = ?)
		FROM attachment a JOIN ticket t ON t.id = a.ticket_id
		WHERE a.workspace_id = ? AND a.withdrawn_seq IS NULL AND a.redacted_seq IS NULL`+rasterOnly+` AND a.ticket_id IN (
			SELECT ticket_id FROM decision_about WHERE workspace_id = ? AND decision_id = ?
			UNION SELECT ticket_id FROM wait WHERE workspace_id = ? AND kind = 'decision' AND target = ? AND state = 'open')
		ORDER BY a.created_seq DESC, a.id DESC`, refObjectDecision, d.ID, c.WS, c.WS, d.ID, c.WS, d.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	newest, shown := map[string]namedPicture{}, map[string]bool{}
	for rows.Next() {
		var p namedPicture
		var number int64
		var cited bool
		if err := rows.Scan(&p.id, &p.name, &number, &cited); err != nil {
			return nil, err
		}
		if !pictureFile.MatchString(p.name) {
			continue
		}
		p.ticket = fmt.Sprintf("%s-%d", c.WSKey, number)
		name := strings.ToLower(p.name)
		if _, ok := newest[name]; !ok {
			newest[name] = p
		}
		if cited || slices.ContainsFunc(told, func(v problem.Violation) bool { return strings.Contains(v.Detail, p.id) }) {
			shown[name] = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(newest))
	for name := range newest {
		names = append(names, name)
	}
	var out []namedPicture
	for name, at := range namesIn(strings.ToLower(text), names) {
		if p := newest[name]; !shown[name] || guardUnshownTold.Off() {
			p.at = at
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(a, b namedPicture) int { return cmp.Compare(a.at, b.at) })
	return out, nil
}

// namesIn is where text first holds each of names whole. The longest are
// looked for first and what they take is theirs, so "old plan.png" is not
// also a "plan.png".
func namesIn(text string, names []string) map[string]int {
	slices.SortFunc(names, func(a, b string) int { return cmp.Or(cmp.Compare(len(b), len(a)), cmp.Compare(a, b)) })
	out := map[string]int{}
	for _, name := range names {
		for from := 0; name != ""; {
			i := strings.Index(text[from:], name)
			if i < 0 {
				break
			}
			i += from
			from = i + len(name)
			if partOfName(text[:i], text[from:]) {
				continue
			}
			if _, ok := out[name]; !ok {
				out[name] = i
			}
			text = text[:i] + strings.Repeat("\n", len(name)) + text[from:]
		}
	}
	return out
}

// partOfName reports whether a name between before and after is only part
// of a longer one, as plan.png is in floor-plan.png and in plan.png.bak.
// Markdown's emphasis around it is no part of it, nor is a letter of a
// script written without spaces.
func partOfName(before, after string) bool {
	letter := func(r rune) bool {
		return unicode.IsDigit(r) || unicode.IsLetter(r) && !unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul, unicode.Thai)
	}
	last, _ := utf8.DecodeLastRuneInString(strings.TrimRight(before, "*_"))
	after = strings.TrimLeft(after, "*_")
	next, _ := utf8.DecodeRuneInString(after)
	ending, _ := utf8.DecodeRuneInString(strings.TrimPrefix(after, "."))
	return letter(last) || last == '-' || last == '.' || letter(next) || letter(ending)
}
