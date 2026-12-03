package item

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/ticket"
)

// CuesMax bounds item.cues's rows: the summary's cues first, then the
// current hand-off's, then the later notes', oldest first.
const CuesMax = 20

// CueTextMax bounds a cue's text in characters, a hand-off's next step's
// length (api.HandoffFields).
const CueTextMax = 150

var (
	guardCues = guard.Declare("cues_extract",
		"item.cues finds no cue in a ticket's notes and hand-off")
	guardCuesMatch = guard.Declare("cues_match",
		"item.cues gives no cue its line, and leaves out a cue an open item says in place of naming the item")
)

// itemID finds an item's id in a line of text.
var itemID = regexp.MustCompile(`\bi_[0-9A-HJKMNP-TV-Z]{26}\b`)

// listMarker is a line's markdown list marker: "-", "*", "+", "1." or
// "1)", and the spaces after it.
var listMarker = regexp.MustCompile(`^(?:[-*+]|[0-9]{1,9}[.)])\s+`)

// Extract is design 14's deterministic extractor (F6): the lines of text
// that look like items, in order. A cue is an unticked checkbox ("[ ]",
// after any list marker), or a line starting TODO, FIXME or "next:"
// ("next" in any case); its text is what follows the marker, cut to
// CueTextMax characters. It calls nothing outside the process. Slice 5's
// importer reuses it.
func Extract(text string) []string {
	var out []string
	for _, c := range ExtractLines(text) {
		out = append(out, c.Text)
	}
	return out
}

// Cue is one cue ExtractLines finds: its 1-based line in the text, and
// its text.
type Cue struct {
	Line int
	Text string
}

// ExtractLines is Extract with each cue's line.
func ExtractLines(text string) []Cue {
	var out []Cue
	for i, line := range strings.Split(text, "\n") {
		if cue, ok := cueOf(line); ok {
			out = append(out, Cue{Line: i + 1, Text: cue})
		}
	}
	return out
}

func cueOf(line string) (string, bool) {
	s := strings.TrimSpace(line)
	s = listMarker.ReplaceAllString(s, "")
	var rest string
	switch {
	case strings.HasPrefix(s, "[ ]"):
		rest = s[len("[ ]"):]
	case keyword(s, "TODO"), keyword(s, "FIXME"):
		if strings.HasPrefix(s, "TODO") {
			rest = strings.TrimLeft(s[len("TODO"):], " \t:-")
		} else {
			rest = strings.TrimLeft(s[len("FIXME"):], " \t:-")
		}
	case len(s) >= 5 && strings.EqualFold(s[:5], "next:"):
		rest = s[len("next:"):]
	default:
		return "", false
	}
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return "", false
	}
	rest, _ = core.CutRunes(rest, CueTextMax)
	return rest, true
}

// keyword reports whether s starts with word, followed by its end, a
// space or punctuation: "TODO: x" and "TODO x", never "TODOS".
func keyword(s, word string) bool {
	if !strings.HasPrefix(s, word) {
		return false
	}
	if len(s) == len(word) {
		return true
	}
	c := s[len(word)]
	return !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_')
}

// cues answers item.cues: ExtractLines over the summary's notes, the
// current hand-off (its body, then its next steps that name no item, one
// a line after the body) and the notes after it, leaving out any repeat.
// A cue an open item of the ticket says (the same text, folded) names
// that item, the first by position; one only a settled item says is left
// out.
func cues(ctx context.Context, c *core.ReadCmd, in *api.ItemCuesIn) (*api.ItemCuesOut, error) {
	out := &api.ItemCuesOut{Cues: []api.ItemCue{}}
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		ref, err := ticket.ReadRef(ctx, q, c.WS, in.Key)
		if err != nil {
			return err
		}
		seen, said := map[string]bool{}, map[string]bool{}
		open := map[string]string{}
		ids := map[string]bool{}
		rows, err := q.QueryContext(ctx, "SELECT id, text, state FROM item WHERE workspace_id = ? AND ticket_id = ? ORDER BY position, id", c.WS, ref.ID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id, text, state string
			if err := rows.Scan(&id, &text, &state); err != nil {
				rows.Close()
				return err
			}
			k := fold(text)
			ids[id], said[k] = true, true
			if _, ok := open[k]; !ok && state == "open" && !guardCuesMatch.Off() {
				open[k] = id
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		add := func(source, ref string, cs []Cue) {
			for _, cu := range cs {
				k := fold(cu.Text)
				if seen[k] || len(out.Cues) >= CuesMax {
					continue
				}
				seen[k] = true
				cue := api.ItemCue{Text: cu.Text, Source: source, Ref: ref, Line: cu.Line, Item: open[k]}
				if cue.Item == "" && said[k] {
					continue
				}
				if guardCuesMatch.Off() {
					cue.Line = 0
				}
				out.Cues = append(out.Cues, cue)
			}
		}
		var notes string
		err = q.QueryRowContext(ctx, "SELECT notes FROM summary WHERE workspace_id = ? AND ticket_id = ?", c.WS, ref.ID).Scan(&notes)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		add("summary", "", ExtractLines(notes))
		var hoID, hoBody, hoFields string
		var hoSeq int64
		err = q.QueryRowContext(ctx, `SELECT id, body, fields, created_seq FROM entry
			WHERE workspace_id = ? AND ticket_id = ? AND type = 'handoff' ORDER BY created_seq DESC LIMIT 1`,
			c.WS, ref.ID).Scan(&hoID, &hoBody, &hoFields, &hoSeq)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if hoID != "" {
			var f api.HandoffFields
			_ = json.Unmarshal([]byte(hoFields), &f)
			next := ExtractLines(hoBody)
			body := 0
			if hoBody != "" {
				body = strings.Count(hoBody, "\n") + 1
			}
			for i, line := range f.Next {
				if names(line, ids) {
					continue
				}
				if cue, ok := cueOf(line); ok {
					next = append(next, Cue{Line: body + i + 1, Text: cue})
				} else if t, _ := core.CutRunes(strings.TrimSpace(line), CueTextMax); t != "" {
					next = append(next, Cue{Line: body + i + 1, Text: t})
				}
			}
			add("handoff", hoID, next)
		}
		rows, err = q.QueryContext(ctx, `SELECT id, body FROM entry WHERE workspace_id = ? AND ticket_id = ? AND type = 'note'
			AND created_seq > ? ORDER BY created_seq`, c.WS, ref.ID, hoSeq)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id, body string
			if err := rows.Scan(&id, &body); err != nil {
				return err
			}
			add("note", id, ExtractLines(body))
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	if guardCues.Off() {
		out.Cues = []api.ItemCue{}
	}
	return out, nil
}

// names reports whether a next step names one of the ticket's items by
// its id.
func names(line string, ids map[string]bool) bool {
	for _, id := range itemID.FindAllString(line, -1) {
		if ids[id] {
			return true
		}
	}
	return false
}
