package decision

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/ticket"
)

// Pictures not in the decision (R297). An agent's decision.raise or
// decision.amend is kept with a pictures_not_in_decision warning, under
// fields.context, when pictures the same agent attached to a ticket the
// decision is about in the last 6 hours are cited nowhere in it, nor in
// another decision that still shows them (BAT-229), or when its question,
// context or options say "attached", "screenshot" or "see the ticket" and
// it cites no picture. The warning lists each picture with the line that
// cites it in the context and the entry for an option's images, with the
// decision.amend that does either, in 1 KB. With agent_checks refuse it is
// refused, 422, with the same fix but that call: nothing is stored.

var guardPicturesNotInDecision = guard.Declare("pictures_not_in_decision_warning",
	"an agent's decision that leaves out the pictures it attached in the last 6 hours, or says attached with none cited, carries no pictures_not_in_decision warning")

var guardPicturesShownElsewhere = guard.Declare("pictures_shown_elsewhere",
	"an agent's second decision about a ticket is told to cite the pictures the first one shows")

var guardPicturesCall = guard.Declare("pictures_not_in_decision_call",
	"a kept pictures_not_in_decision does not say the decision.amend that shows the pictures")

// picturesWindow is how far back an agent's pictures on an about-ticket
// count, in milliseconds.
const picturesWindow = 6 * 3600 * 1000

// picturesListed is the most pictures a warning lists (R299); the rest are
// counted, with the read that lists them.
const picturesListed = 6

// pictureNameMax is the most characters of a picture's name its cite line
// shows in the warning, so that six fit the 1 KB the agent checks send.
const pictureNameMax = 24

// rasterOnly keeps a query on attachment a to pictures (rasterTypes),
// listed or cited.
const rasterOnly = ` AND a.media_type IN ('image/png', 'image/jpeg', 'image/gif', 'image/webp')`

var picturesSaid = regexp.MustCompile(`(?i)\b(attached|screenshots?|see the ticket)\b`)

// picturesNotInDecision is d's pictures_not_in_decision warning, after its
// references are resolved, kept or refused as the workspace's agent_checks
// says.
func picturesNotInDecision(c *core.Cmd, d *row) ([]problem.Violation, error) {
	if c.Actor == nil || c.Actor.Kind != core.KindAgent || guardPicturesNotInDecision.Off() {
		return nil, nil
	}
	pictures := `a.workspace_id = ? AND a.withdrawn_seq IS NULL AND a.redacted_seq IS NULL` + rasterOnly + `
		AND a.ticket_id IN (SELECT ticket_id FROM decision_about WHERE workspace_id = ? AND decision_id = ?)`
	notCited := ` AND a.id NOT IN (SELECT attachment_id FROM attachment_ref WHERE workspace_id = ? AND object = ? AND object_id = ?)`
	list := func(where string, args ...any) ([][3]string, error) {
		rows, err := c.Q.QueryContext(c.Ctx, "SELECT a.id, a.filename, t.number FROM attachment a JOIN ticket t ON t.id = a.ticket_id WHERE "+
			where+" ORDER BY a.created_seq", args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out [][3]string
		for rows.Next() {
			var id, name string
			var n int64
			if err := rows.Scan(&id, &name, &n); err != nil {
				return nil, err
			}
			out = append(out, [3]string{id, name, fmt.Sprintf("%s-%d", c.WSKey, n)})
		}
		return out, rows.Err()
	}
	where, args := pictures+" AND a.created_by = ? AND a.created_at >= ?"+notCited,
		[]any{c.WS, c.WS, d.ID, c.Actor.ID, c.Now - picturesWindow, c.WS, refObjectDecision, d.ID}
	if !guardPicturesShownElsewhere.Off() {
		// Nor one that another decision still shows: one not withdrawn,
		// moot, superseded or reclassified (its successor shows what it
		// did), and not the one this decision supersedes, which is marked
		// so only once this is answered. A decision that cites a picture
		// blocks or is about the picture's ticket (linkPictures).
		where += ` AND NOT EXISTS (SELECT 1 FROM attachment_ref r JOIN decision o ON o.workspace_id = r.workspace_id AND o.id = r.object_id
			WHERE r.workspace_id = a.workspace_id AND r.attachment_id = a.id AND r.object = ?
			AND o.state NOT IN (?, ?) AND o.superseded_by_id IS NULL AND o.reclassified_to_id IS NULL AND o.id <> ?)`
		args = append(args, refObjectDecision, api.DecisionWithdrawn, api.DecisionMoot, d.SupersedesID)
	}
	left, err := list(where, args...)
	if err != nil {
		return nil, err
	}
	var lead string
	if len(left) > 0 {
		lead = fmt.Sprintf("The decision cites none of %d pictures you attached to the tickets it is about in the last 6 hours.", len(left))
		if len(left) == 1 {
			lead = "The decision does not cite the picture you attached to a ticket it is about in the last 6 hours."
		}
	} else {
		texts := []string{d.Question, d.Context}
		for _, o := range d.Options {
			texts = append(texts, o.Label, o.Explanation)
		}
		said := picturesSaid.FindString(strings.Join(texts, "\n"))
		if said == "" {
			return nil, nil
		}
		var cited int
		if err := c.Q.QueryRowContext(c.Ctx, `SELECT COUNT(*) FROM attachment_ref r JOIN attachment a ON a.id = r.attachment_id
			WHERE r.workspace_id = ? AND r.object = ? AND r.object_id = ?`+rasterOnly,
			c.WS, refObjectDecision, d.ID).Scan(&cited); err != nil || cited > 0 {
			return nil, err
		}
		if left, err = list(pictures+" AND a.created_by = ?"+notCited, c.WS, c.WS, d.ID, c.Actor.ID, c.WS, refObjectDecision, d.ID); err != nil {
			return nil, err
		}
		lead = fmt.Sprintf("The decision says %q but cites no picture, so the person answering sees none.", said)
		if len(left) == 0 {
			lead += " Attach each picture to a ticket it is about, then cite it in the context or an option's images"
		}
	}
	// Kept, it says the call that does it (BAT-309). Refused, nothing is
	// stored: the fix is to send the write again.
	var call string
	refuse, err := ticket.AgentChecksRefuse(c)
	if err != nil {
		return nil, err
	}
	if !refuse && !guardPicturesCall.Off() {
		call = fmt.Sprintf(" with decision.amend on %s, expected_version %d (send every option again)", d.Key(), d.Version)
	}
	warn := func(detail string) []problem.Violation {
		return []problem.Violation{{Code: problem.CodePicturesNotInDecision, Field: "fields.context", Detail: detail}}
	}
	if len(left) == 0 {
		return warn(lead + call + "."), nil
	}
	for n := min(len(left), picturesListed); ; n-- {
		if out := warn(lead + picturesLines(left, n, call)); n == 1 || core.EncodedLen(out) <= ticket.AgentWarningsBudget {
			return out, nil
		}
	}
}

// picturesLines are the warning's words on the pictures left out: how to
// show one, call its decision.amend or "", the cite lines of the first n,
// and how many more there are.
func picturesLines(left [][3]string, n int, call string) string {
	var b strings.Builder
	first := left[0]
	name, _ := core.CutRunes(first[1], pictureNameMax)
	fmt.Fprintf(&b, " Write each one's line in the context, or add it to an option's images as %s%s:", ticket.ImageEntry(first[0], name), call)
	for _, p := range left[:n] {
		name, _ := core.CutRunes(p[1], pictureNameMax)
		fmt.Fprintf(&b, " %s", api.AttachmentCite(name, p[0]))
	}
	var rest []string
	for _, p := range left[n:] {
		if !slices.Contains(rest, p[2]) {
			rest = append(rest, p[2])
		}
	}
	switch more := len(left) - n; {
	case len(rest) == 1 && more == 1:
		fmt.Fprintf(&b, " And 1 more: baton call attachment.list key=%s lists it.", rest[0])
	case len(rest) == 1:
		fmt.Fprintf(&b, " And %d more: baton call attachment.list key=%s lists them.", more, rest[0])
	case len(rest) > 1:
		fmt.Fprintf(&b, " And %d more, on %d tickets: baton call attachment.list key=%s lists those on the first.", more, len(rest), rest[0])
	}
	return b.String()
}
