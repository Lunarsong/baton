package core

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"baton/internal/api"
	"baton/internal/guard"
	"baton/internal/problem"
)

var guardRedactionOverwrite = guard.Declare("redaction_overwrite", "CheckRedacted lets a save write over a redaction's marker unasked")

// RedactionMarkerPrefix begins every redaction's marker: "redacted by
// <handle>, <day>: <reason>" (redact.Marker).
const RedactionMarkerPrefix = "redacted by "

// IsRedactionMarker reports whether a text reads as a redaction's marker:
// it begins as one, in lower case, and is within a marker's bytes. A
// person may type such a line, so what says a text was redacted is the
// redaction's own record (Rewrites.Record).
func IsRedactionMarker(s string) bool {
	return strings.HasPrefix(s, RedactionMarkerPrefix) && len(s) <= api.RedactionMarkerMax
}

// Rewrite is a text a save replaces: the field as the caller names it, and
// the value it holds and the one the save writes, each a string or a value
// whose strings, as JSON writes it, are its texts.
type Rewrite struct {
	Field    string
	Old, New any
}

// overMarkers are the markers the save writes over: those of the old value
// that the new value no longer has, while it has words the old one did not.
// A save that keeps the marker, or clears the text, puts no redacted words
// back.
func (r Rewrite) overMarkers() []string {
	old := texts(r.Old, nil)
	if !slices.ContainsFunc(old, IsRedactionMarker) {
		return nil
	}
	left := texts(r.New, nil)
	var lost []string
	for _, s := range old {
		if i := slices.Index(left, s); i >= 0 {
			left = slices.Delete(left, i, i+1)
		} else if IsRedactionMarker(s) {
			lost = append(lost, s)
		}
	}
	if !slices.ContainsFunc(left, func(s string) bool { return strings.TrimSpace(s) != "" }) {
		return nil
	}
	return lost
}

// texts appends a value's strings to out.
func texts(v any, out []string) []string {
	switch x := v.(type) {
	case nil, bool, float64, int, int64, json.Number:
	case string:
		return append(out, x)
	case []any:
		for _, e := range x {
			out = texts(e, out)
		}
	case map[string]any:
		for _, e := range x {
			out = texts(e, out)
		}
	default:
		var plain any
		if b, err := json.Marshal(v); err == nil && json.Unmarshal(b, &plain) == nil {
			return texts(plain, out)
		}
	}
	return out
}

// Rewrites is what a save would replace, for CheckRedacted.
type Rewrites struct {
	// What names the object whose texts they are, as "PA-7's summary".
	What string
	// In is the object in the request that holds the member and the texts,
	// as a move's summary; "" for the request's own.
	In string
	// Over is over_redacted as sent: its writer has seen the redaction.
	Over bool
	// Event is the type of the event that records the save, which then says
	// over_redacted (stampOver).
	Event string
	// Record says whether a redaction of What wrote this marker:
	// RedactedEvent, or a record of its own. It is read only when a text the
	// save replaces reads as a marker, once for each marker.
	Record func(marker string) (bool, error)
	Texts  []Rewrite
}

// CheckRedacted refuses 409 text_redacted a save that writes over a text a
// redaction replaced, unless it says that its writer has seen the
// redaction: a redaction moves no version, so a save begun before one
// passes CheckVersion and would put the redacted words back. One that says
// so is recorded as such in its event, and one that says it over nothing
// redacted is not, so the history tells the two apart. It runs after
// CheckVersion.
func (c *Cmd) CheckRedacted(r Rewrites) error {
	if guardRedactionOverwrite.Off() {
		return nil
	}
	var fields []string
	var marker string
	known := map[string]bool{}
	for _, t := range r.Texts {
		for _, m := range t.overMarkers() {
			ok, read := known[m]
			if !read {
				var err error
				if ok, err = r.Record(m); err != nil {
					return err
				}
				known[m] = ok
			}
			if ok {
				fields = append(fields, t.Field)
				if marker == "" {
					marker = m
				}
				break
			}
		}
	}
	if len(fields) == 0 {
		return nil
	}
	if r.Over {
		c.over = append(c.over, r.Event)
		return nil
	}
	return c.textRedacted(r, fields, marker)
}

// stampOver adds "over_redacted": true to the payload of the event that
// records a save over a redaction's marker (CheckRedacted).
func stampOver(payload any) (any, error) {
	return stamp(payload, map[string]any{"over_redacted": true})
}

// RedactedEvent is CheckRedacted's record of an object: whether the marker
// is one a redaction of the workspace wrote, not a line typed like one, and
// any of the events of the ids that carry the object's texts is redacted (a
// summary's are its own and its ticket's), not a marker copied to it.
func (c *Cmd) RedactedEvent(objectIDs ...string) func(string) (bool, error) {
	return func(marker string) (bool, error) {
		args := []any{c.WS, marker}
		for _, id := range objectIDs {
			args = append(args, id)
		}
		var n int
		err := c.Q.QueryRowContext(c.Ctx, `SELECT COUNT(*) FROM (SELECT 1 FROM redaction r WHERE r.workspace_id = ? AND r.marker = ? AND EXISTS (
			SELECT 1 FROM event e WHERE e.workspace_id = r.workspace_id AND e.object_id IN (?`+strings.Repeat(", ?", len(objectIDs)-1)+`) AND e.redacted = 1) LIMIT 1) m`, args...).Scan(&n)
		return n > 0, err
	}
}

// textRedactedFields is how many fields text_redacted names.
const textRedactedFields = 5

// textRedacted is 409 text_redacted: the fields that were redacted, the
// first one's marker, which says who, when and why, and the member to send
// once the caller's text holds none of the redacted words. An approval's
// text is its proposal's, which the approver reads and does not change. It
// repeats nothing the caller sent.
func (c *Cmd) textRedacted(r Rewrites, fields []string, marker string) *problem.Problem {
	named, more := fields, ""
	if n := len(named) - textRedactedFields; n > 0 {
		named, more = named[:textRedactedFields], fmt.Sprintf(" and %d more", n)
	}
	was, now, it := "was", "reads", "it"
	if len(fields) > 1 {
		was, now, it = "were", "read", "them"
	}
	member := `"over_redacted": true`
	if r.In != "" {
		member += " in " + r.In
	}
	whose := "your text"
	fix := fmt.Sprintf("Read %s again, take the redacted words out of your text, and resend it with %s.", it, member)
	if p := c.proposal; p != nil && !p.Edited {
		whose = p.Key + "'s text, written by " + p.Proposer + ","
		fix = fmt.Sprintf("Read %s: if it holds none of the redacted words, approve it again with %s; if it does, deny it and ask %s to propose it anew.",
			p.Key, member, p.Proposer)
	}
	p := problem.New(problem.CodeTextRedacted, fmt.Sprintf("%s: %s%s %s redacted, and now %s %q. Nothing was saved: %s may still hold the words that were taken out.",
		r.What, strings.Join(named, ", "), more, was, now, marker, whose), fix)
	p.Field = fields[0]
	if r.In != "" {
		p.Field = r.In + "." + p.Field
	}
	return p
}
