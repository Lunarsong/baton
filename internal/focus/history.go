package focus

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

// HistoryLen is how many of the focus's versions focus.get lists, and
// ChangeLineBytes the most bytes each one's change line takes (R257, arcs
// B2-G3): with them focus.get stays within its 8 KB.
const (
	HistoryLen      = 3
	ChangeLineBytes = 120
)

// Why an approval's or a reopen's version placed its arc, as its change
// line ends the arc's words, and why a finished arc's version took it out
// (R409), as its change line opens: "PA-2 is done, so it leaves Now".
const (
	PlacedApproved = "as its plan is approved"
	PlacedReopened = "as it is reopened"
	LeftDone       = "is done"
	LeftDropped    = "is dropped"
)

// When the focus was full and a reopen's arc is not placed, NotPlacedWords
// are its reply's focus_full warning, telling the mover what to do, and
// NotPlacedLine its version's change line, a record of what happened.
const (
	NotPlacedWords = "The focus is full, so %s is not placed; place it by hand."
	NotPlacedLine  = "%s reopened while the focus was full, so it was not placed."
)

// history reads the focus's last HistoryLen versions in workspace ws, whose
// key is wsKey, newest first, from their focus.changed events: the version
// written, when, by whom (the actor's handle now, as changed_by reads it;
// system for a finished arc's leave)
// and its change line. An approval's or a reopen's version reads the move
// at the seq before it (focus_after_approval) for why it placed its arc;
// one a focus proposal's approval wrote names the proposal and its
// proposer's handle. A redacted event's line and proposal are left out.
func history(ctx context.Context, q store.Queryer, ws int64, wsKey string, cfg *workflow.Config) ([]api.FocusVersion, error) {
	rows, err := q.QueryContext(ctx, `SELECT e.version_after, e.at, COALESCE(a.handle, e.actor_id), e.payload, e.redacted, COALESCE(m.payload, '') FROM event e
		LEFT JOIN actor a ON a.id = e.actor_id
		LEFT JOIN event m ON m.workspace_id = e.workspace_id AND m.seq = e.seq - 1 AND m.type = ? AND m.redacted = 0
		WHERE e.workspace_id = ? AND e.object_id = ? AND e.object_type = ? AND e.type || '' = ? ORDER BY e.seq DESC LIMIT ?`,
		ticket.EventTransitioned, ws, wsKey, ObjectFocus, EventChanged, HistoryLen)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []api.FocusVersion
	var lines []versionLine
	for rows.Next() {
		var v api.FocusVersion
		var raw, move string
		var redacted int64
		if err := rows.Scan(&v.Version, &v.At, &v.By, &raw, &redacted, &move); err != nil {
			return nil, err
		}
		if redacted == 0 {
			var p ChangedPayload
			if err := json.Unmarshal([]byte(raw), &p); err != nil {
				return nil, fmt.Errorf("focus.changed payload: %w", err)
			}
			why := ""
			if p.Arc != "" {
				why = placedWhy(cfg, move)
			}
			v.Proposal = p.Proposal
			lines = append(lines, versionLine{len(out), p, why})
		}
		out = append(out, v)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// An arc a version lists as an exception is said by whether it is
	// closed now, read once the versions are, as the Arcs page reads it.
	var listed []string
	for _, l := range lines {
		listed = append(listed, listedInside(l.p)...)
	}
	var closed map[string]bool
	if len(listed) > 0 {
		arcs, err := refs(ctx, q, ws, wsKey, cfg, listed)
		if err != nil {
			return nil, err
		}
		closed = map[string]bool{}
		for k, r := range arcs {
			closed[k] = r.Closed
		}
	}
	for _, l := range lines {
		out[l.i].Change = ChangeLine(l.p, out[l.i].At, l.why, closed)
	}
	for i := range out {
		if out[i].Proposal == "" {
			continue
		}
		_, n, ok := core.SplitProposalKey(out[i].Proposal)
		if !ok {
			continue
		}
		if err := q.QueryRowContext(ctx, `SELECT a.handle FROM proposal p JOIN actor a ON a.id = p.proposed_by
			WHERE p.workspace_id = ? AND p.number = ?`, ws, n).Scan(&out[i].Proposer); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
	}
	return out, nil
}

// versionLine is a version history lists, out[i], whose change line is
// worded once the closed arcs it names are read: its payload and why.
type versionLine struct {
	i   int
	p   ChangedPayload
	why string
}

// listedInside is the arcs p moves into a paused arc's exceptions.
func listedInside(p ChangedPayload) []string {
	var out []string
	for _, line := range p.Changes {
		arc, rest, _ := strings.Cut(line, ": ")
		if _, to, ok := strings.Cut(rest, " to "); ok && arc != "release" && strings.HasPrefix(to, "except #") {
			out = append(out, arc)
		}
	}
	return out
}

// placedWhy is why a version placed its arc, read from the move before it:
// into a done state is LeftDone and into a closed one LeftDropped (the
// arc finished, R409); out of a done state is a reopen, out of the arcs
// approvers' state an approval (ticket's arcPlace); "" when the move
// cannot be read.
func placedWhy(cfg *workflow.Config, move string) string {
	var m struct {
		From string `json:"from"`
		To   string `json:"to"`
	}
	if move == "" || json.Unmarshal([]byte(move), &m) != nil {
		return ""
	}
	arcs := cfg.ForType(cfg.ArcType())
	st, ok := arcs.StateByName(m.From)
	to, _ := arcs.StateByName(m.To)
	switch {
	case !ok:
		return ""
	case to.Category == workflow.CategoryDone && st.Category != workflow.CategoryDone:
		return LeftDone
	case to.Category == workflow.CategoryClosed && st.Category != workflow.CategoryClosed:
		return LeftDropped
	case st.Category == workflow.CategoryDone:
		return PlacedReopened
	case st.Approvers == workflow.ApproversArcs:
		return PlacedApproved
	}
	return ""
}

// arcMove is one arc's listed change: its place before and after.
type arcMove struct {
	arc      string
	from, to place
	ahead    string // the arc it went ahead of, whose own move it explains
	runOn    []string
	holds    []string // a new pause's Holds
	gone     bool     // told in another arc's words
	closed   bool     // the arc is closed, so as an exception it is listed, never running
}

// ChangeLine words a focus version's change in sentences, as the Arcs
// page's Focus versions read (docs/design/arcs/arcs.html; R257 G3): the
// release, how many arcs Now holds and where loose work sits, then the
// arcs' moves in one sentence, then each pause in its own, "PA-30 paused,
// with Hold, but PA-38 runs on." It reads each change back from the
// listed form Changes writes, so it never shows a field's name, and cuts
// the whole with "…" to at most ChangeLineBytes. An arc taken into a
// place right above another that moved down one place for it goes
// "ahead of" that arc. at is when the version was written: a release due
// in another year names its year. why ends the words of the arc an
// approval or a reopen placed (PlacedApproved, PlacedReopened), if known.
// closed holds the arcs that are closed (done or dropped): one moved into
// a pause's exceptions "is listed inside" the paused arc, since a closed
// arc runs on nowhere (R409); nil reads as none closed. A reopen kept out
// of a full focus (NotPlaced) reads NotPlacedLine alone.
func ChangeLine(p ChangedPayload, at int64, why string, closed map[string]bool) string {
	if p.NotPlaced != "" {
		line, _ := core.CutText(fmt.Sprintf(NotPlacedLine, p.NotPlaced), ChangeLineBytes)
		return line
	}
	if len(p.Changes) == 0 {
		if len(p.Body) > 0 {
			return fmt.Sprintf("More than %d changes.", MaxListedChanges)
		}
		return ""
	}
	var head []string
	var moves []*arcMove
	for _, line := range p.Changes {
		subject, rest, ok := strings.Cut(line, ": ")
		if !ok {
			continue
		}
		if subject == "release" {
			if _, to, ok := cutRelease(rest); ok {
				if r, err := parseRelease(to); err == nil {
					head = append(head, releaseWords(r, at))
				}
			}
			continue
		}
		from, to, ok := strings.Cut(rest, " to ")
		if !ok {
			continue
		}
		switch subject {
		case "now_max":
			if n, err := strconv.Atoi(to); err == nil {
				head = append(head, fmt.Sprintf("Now holds %s.", count(NowMaxOf(Focus{NowMax: n}), "arc")))
			}
		case "loose_at":
			if n, err := strconv.Atoi(to); err == nil {
				head = append(head, fmt.Sprintf("Loose work to row %d of Now.", n+1))
			}
		default:
			b, errB := parsePlace(from)
			a, errA := parsePlace(to)
			if errB == nil && errA == nil {
				moves = append(moves, &arcMove{arc: subject, from: b, to: a, closed: closed[subject]})
			}
		}
	}
	if why == LeftDone || why == LeftDropped {
		if w := leftWords(p.Arc, why, moves); w != "" {
			line, _ := core.CutText(w, ChangeLineBytes)
			return line
		}
	}
	tell(moves)
	var placed, pauses, runs []string
	for _, m := range moves {
		if m.gone {
			continue
		}
		if m.to.section == SectionPaused && m.from.section != SectionPaused {
			m.holds = p.Holds[m.arc]
		}
		words := moveWords(m)
		if m.ahead != "" {
			words += ", ahead of " + m.ahead
		}
		if m.arc == p.Arc && why != "" {
			words += ", " + why
		}
		switch {
		case m.to.section == SectionPaused && m.from.section != SectionPaused:
			pauses = append(pauses, words+".")
		case m.to.section == sectionExcept:
			runs = append(runs, words+".")
		default:
			placed = append(placed, words)
		}
	}
	if len(placed) > 0 {
		head = append(head, strings.Join(placed, ", ")+".")
	}
	line, _ := core.CutText(strings.Join(append(append(head, pauses...), runs...), " "), ChangeLineBytes)
	return line
}

// leftWords says a finished arc's version (R409) in one sentence: "PA-2
// is done, so it leaves Now", then the arc that moved up into Now,
// "; PA-5 moves up from Next", a paused arc's open exceptions, in their
// order, "; its exceptions PA-21 and PA-22 go to the top of Next", and
// each arc that left with it (a closed exception), "; PA-38 leaves with
// it". The rows that closed up behind it, and loose work with them, go
// unsaid. "" when moves hold no leave of arc.
func leftWords(arc, why string, moves []*arcMove) string {
	var left *arcMove
	for _, m := range moves {
		if m.arc == arc && m.to.section == SectionLater {
			left = m
		}
	}
	if left == nil {
		return ""
	}
	w := arc + " " + why + ", so it leaves "
	switch left.from.section {
	case SectionNow:
		w += "Now"
	case SectionNext:
		w += "Next"
	case SectionPaused:
		w += "Paused"
	case sectionExcept:
		w = arc + " " + why + ", so it no longer runs on while " + left.from.of + " is paused"
	default:
		w += "the focus"
	}
	var top []*arcMove
	for _, m := range moves {
		if m.from.section == sectionExcept && m.to.section == SectionNext {
			top = append(top, m)
		}
	}
	slices.SortFunc(top, func(a, b *arcMove) int { return a.to.rank - b.to.rank })
	switch len(top) {
	case 0:
	case 1:
		w += "; its exception " + top[0].arc + " goes to the top of Next"
	default:
		keys := make([]string, 0, len(top))
		for _, m := range top {
			keys = append(keys, m.arc)
		}
		w += "; its exceptions " + and(keys) + " go to the top of Next"
	}
	for _, m := range moves {
		switch {
		case m == left:
		case m.from.section == SectionNext && m.to.section == SectionNow:
			w += "; " + m.arc + " moves up from Next"
		case m.to.section == SectionLater:
			w += "; " + m.arc + " leaves with it"
		}
	}
	return w + "."
}

// tell joins moves that one sentence says: an arc that moved down one
// place in Now or Next because another took the place above it is said as
// the other's "ahead of", and an arc a new pause keeps running is said in
// the pause's words; a closed one it lists is said on its own.
func tell(moves []*arcMove) {
	for _, m := range moves {
		if m.gone || (m.to.section != SectionNow && m.to.section != SectionNext) {
			continue
		}
		for _, d := range moves {
			if d != m && !d.gone && d.from.section == m.to.section && d.to.section == m.to.section &&
				d.from.rank == m.to.rank && d.to.rank == m.to.rank+1 {
				m.ahead, d.gone = d.arc, true
				break
			}
		}
	}
	for _, m := range moves {
		if m.to.section != SectionPaused || m.from.section == SectionPaused {
			continue
		}
		for _, d := range moves {
			if d.to.section == sectionExcept && d.to.of == m.arc && !d.closed && !(d.from.section == sectionExcept && d.from.of == m.arc) {
				m.runOn, d.gone = append(m.runOn, d.arc), true
			}
		}
	}
}

// moveWords says one arc's move: "PA-10 to Now 1", "PA-50 into Next",
// "PA-30 paused, with Hold, holding PA-36, but PA-38 runs on", "PA-38 runs
// on while PA-30 is paused", and a closed exception's "PA-38 is listed
// inside PA-30".
func moveWords(m *arcMove) string {
	a, b := m.to, m.from
	switch a.section {
	case SectionNow:
		if b.section == SectionNow && b.rank == a.rank {
			w := fmt.Sprintf("%s keeps at least %s", m.arc, count(a.atLeast, "agent"))
			if a.atMost > 0 {
				w += fmt.Sprintf(", at most %d", a.atMost)
			}
			return w
		}
		return fmt.Sprintf("%s to Now %d", m.arc, a.rank)
	case SectionNext:
		if b.section == SectionNext {
			return fmt.Sprintf("%s to Next %d", m.arc, a.rank)
		}
		return m.arc + " into Next"
	case SectionPaused:
		if b.section == SectionPaused {
			return fmt.Sprintf("%s to Paused %d", m.arc, a.rank)
		}
		w := m.arc + " paused, with Hold"
		if len(m.holds) > 0 {
			w += ", holding " + and(m.holds)
		}
		switch len(m.runOn) {
		case 0:
		case 1:
			w += ", but " + m.runOn[0] + " runs on"
		default:
			w += ", but " + and(m.runOn) + " run on"
		}
		return w
	case sectionExcept:
		if m.closed {
			return fmt.Sprintf("%s is listed inside %s", m.arc, a.of)
		}
		return fmt.Sprintf("%s runs on while %s is paused", m.arc, a.of)
	}
	return m.arc + " to Later"
}

// releaseWords says the release a version set: "Release 1.4, due Fri 30
// Oct.", with the year when it is not at's; "No release." for none.
func releaseWords(r *Release, at int64) string {
	if r == nil {
		return "No release."
	}
	d, err := time.Parse(time.DateOnly, r.Date)
	switch {
	case r.Date == "":
		return r.Name + "."
	case err != nil:
		return r.Name + ", due " + r.Date + "."
	case d.Year() != time.UnixMilli(at).UTC().Year():
		return r.Name + ", due " + d.Format("Mon 2 Jan 2006") + "."
	}
	return r.Name + ", due " + d.Format("Mon 2 Jan") + "."
}

// and lists keys in words: "PA-38", "PA-38 and PA-39", "PA-37, PA-38 and
// PA-39".
func and(keys []string) string {
	if len(keys) < 2 {
		return strings.Join(keys, "")
	}
	return strings.Join(keys[:len(keys)-1], ", ") + " and " + keys[len(keys)-1]
}

// count says n of a thing: "1 arc", "4 arcs".
func count(n int, thing string) string {
	if n == 1 {
		return "1 " + thing
	}
	return fmt.Sprintf("%d %ss", n, thing)
}

// PausedWalk is the most focus versions focus.get reads back to find the
// version that paused an arc (R279's G23).
const PausedWalk = 1000

// pausedSince fills each paused row's paused_at, paused_version and
// paused_by from the focus version that paused its arc (R279's G23),
// reading focus.changed back from the newest until every arc's is found,
// at most PausedWalk versions. A redacted version stops the walk: the
// arcs not found by then keep them absent.
func pausedSince(ctx context.Context, q store.Queryer, ws int64, wsKey string, paused []api.FocusPausedRow) error {
	if len(paused) == 0 {
		return nil
	}
	rows, err := q.QueryContext(ctx, `SELECT e.version_after, e.at, COALESCE(a.handle, e.actor), e.payload, e.redacted FROM event e
		LEFT JOIN actor a ON a.id = e.actor_id
		WHERE e.workspace_id = ? AND e.object_id = ? AND e.object_type = ? AND e.type || '' = ? ORDER BY e.seq DESC LIMIT ?`,
		ws, wsKey, ObjectFocus, EventChanged, PausedWalk)
	if err != nil {
		return err
	}
	defer rows.Close()
	walks := make([]since, len(paused))
	left, last := len(paused), int64(0)
	for left > 0 && rows.Next() {
		e := &pauseEvent{}
		var raw string
		var redacted int64
		if err := rows.Scan(&e.version, &e.at, &e.by, &raw, &redacted); err != nil {
			return err
		}
		if redacted != 0 {
			break
		}
		var p ChangedPayload
		if err := json.Unmarshal([]byte(raw), &p); err != nil {
			return fmt.Errorf("focus.changed payload: %w", err)
		}
		if len(p.Body) > 0 {
			f, err := Decode(p.Body, p.Version)
			if err != nil {
				return fmt.Errorf("focus.changed body: %w", err)
			}
			e.whole = map[string]bool{}
			for _, x := range f.Paused {
				e.whole[x.Arc] = true
			}
		} else {
			e.changes = p.Changes
		}
		for i := range walks {
			if !walks[i].done {
				if walks[i].step(paused[i].Arc, e); walks[i].done {
					left--
				}
			}
		}
		last = e.version
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range walks {
		if !walks[i].done && last == 1 {
			walks[i].found, walks[i].done = walks[i].cand, true
		}
		if f := walks[i].found; f != nil {
			paused[i].PausedAt, paused[i].PausedVersion, paused[i].PausedBy = f.at, f.version, f.by
		}
	}
	return nil
}

// pauseEvent is a focus version as pausedSince reads it: its number, when
// and by whom, and its change lines or, for a version whose event carries
// the whole body, the arcs it has paused.
type pauseEvent struct {
	version, at int64
	by          string
	changes     []string
	whole       map[string]bool
}

// since walks one paused arc's versions back from the newest. cand is the
// oldest version read so far that has it paused when nothing read says it
// was paused before; found is the version that paused it, once known.
type since struct {
	cand, found *pauseEvent
	done        bool
}

// step reads the next older version e.
func (s *since) step(arc string, e *pauseEvent) {
	if e.whole != nil {
		if e.whole[arc] {
			s.cand = e
			return
		}
		s.found, s.done = s.cand, true
		return
	}
	paused := func(place string) bool { return strings.HasPrefix(place, SectionPaused+" #") }
	for _, line := range e.changes {
		head, rest, ok := strings.Cut(line, ": ")
		if !ok || head != arc {
			continue
		}
		from, to, _ := strings.Cut(rest, " to ")
		switch {
		case !paused(to):
			s.found, s.done = s.cand, true
		case paused(from):
			s.cand = nil
		default:
			s.found, s.done = e, true
		}
		return
	}
}
