package focus

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// ChangedBudget is focus.changed's budget in bytes for its listed form
// (arcs plan, section 5); a change whose list would pass it carries the
// body instead, as one of more than MaxListedChanges does (R206).
const ChangedBudget = 2048

// A place as the change wording says it: "now #2 (at least 1, at most 3)",
// "next #1", "paused #1", "except #1 of PA-30" or "later" (R206, AC-G16).
type place struct {
	section string // now, next, paused, except or later
	rank    int
	atLeast int
	atMost  int
	of      string // an exception's paused arc
}

func (p place) String() string {
	switch p.section {
	case SectionNow:
		if p.atMost > 0 {
			return fmt.Sprintf("now #%d (at least %d, at most %d)", p.rank, p.atLeast, p.atMost)
		}
		return fmt.Sprintf("now #%d (at least %d)", p.rank, p.atLeast)
	case SectionNext, SectionPaused:
		return fmt.Sprintf("%s #%d", p.section, p.rank)
	case sectionExcept:
		return fmt.Sprintf("except #%d of %s", p.rank, p.of)
	}
	return SectionLater
}

const sectionExcept = "except"

// places is every arc f lists, with its place, in f's order.
func places(f Focus) ([]string, map[string]place) {
	var keys []string
	at := map[string]place{}
	put := func(k string, p place) {
		if _, ok := at[k]; !ok {
			keys = append(keys, k)
		}
		at[k] = p
	}
	for i, p := range f.Now {
		put(p.Arc, place{section: SectionNow, rank: i + 1, atLeast: p.AtLeast, atMost: p.AtMost})
	}
	for i, p := range f.Next {
		put(p.Arc, place{section: SectionNext, rank: i + 1})
	}
	for i, p := range f.Paused {
		put(p.Arc, place{section: SectionPaused, rank: i + 1})
	}
	for _, p := range f.Paused {
		for j, e := range p.Except {
			put(e, place{section: sectionExcept, rank: j + 1, of: p.Arc})
		}
	}
	return keys, at
}

func releaseText(r *Release) string {
	if r == nil {
		return "none"
	}
	return strconv.Quote(r.Name) + " " + strconv.Quote(r.Date)
}

// Changes words what changed from before to after, one line per change,
// as focus.validate lists them and focus.changed's listed form keeps
// them: the release, now_max and the loose-work row first, then each arc
// whose place changed, in after's order, then each arc after drops. Every
// line carries the whole new value, so Apply rebuilds after from before.
func Changes(before, after Focus) []string {
	var out []string
	if rb, ra := releaseText(before.Release), releaseText(after.Release); rb != ra {
		out = append(out, "release: "+rb+" to "+ra)
	}
	if before.NowMax != after.NowMax {
		out = append(out, fmt.Sprintf("now_max: %d to %d", before.NowMax, after.NowMax))
	}
	if before.LooseAt != after.LooseAt {
		out = append(out, fmt.Sprintf("loose_at: %d to %d", before.LooseAt, after.LooseAt))
	}
	bk, bp := places(before)
	ak, ap := places(after)
	for _, k := range ak {
		b, ok := bp[k]
		if !ok {
			b = place{section: SectionLater}
		}
		if b != ap[k] {
			out = append(out, k+": "+b.String()+" to "+ap[k].String())
		}
	}
	for _, k := range bk {
		if _, ok := ap[k]; !ok {
			out = append(out, k+": "+bp[k].String()+" to later")
		}
	}
	return out
}

// Payload is focus.changed's payload for a change from before to after:
// the listed form while its changes number at most MaxListedChanges and
// fit ChangedBudget, else the body form, after as the focus row stores it
// and the projects it leaves out that before listed.
func Payload(version int64, before, after Focus, proposal string) ChangedPayload {
	out := ChangedPayload{Version: version, Proposal: proposal}
	changes := Changes(before, after)
	if len(changes) <= MaxListedChanges {
		out.Changes = changes
		if b, _ := json.Marshal(out); len(b) <= ChangedBudget {
			return out
		}
		out.Changes = nil
	}
	out.Body = Encode(after)
	keys, _ := places(before)
	_, at := places(after)
	for _, k := range keys {
		if _, ok := at[k]; !ok {
			out.Left = append(out.Left, k)
		}
	}
	return out
}

// Apply rebuilds the focus a change wrote from the one before it and the
// change's lines, as Changes words them (R206: focus replay).
func Apply(before Focus, changes []string) (Focus, error) {
	after := before
	after.Release = before.Release
	keys, at := places(before)
	for _, line := range changes {
		head, rest, ok := strings.Cut(line, ": ")
		if !ok {
			return Focus{}, fmt.Errorf("focus change %q: no subject", line)
		}
		_, to, ok := strings.Cut(rest, " to ")
		if head == "release" {
			_, to, ok = cutRelease(rest)
		}
		if !ok {
			return Focus{}, fmt.Errorf("focus change %q: no new value", line)
		}
		switch head {
		case "release":
			r, err := parseRelease(to)
			if err != nil {
				return Focus{}, fmt.Errorf("focus change %q: %w", line, err)
			}
			after.Release = r
		case "now_max":
			n, err := strconv.Atoi(to)
			if err != nil {
				return Focus{}, fmt.Errorf("focus change %q: %w", line, err)
			}
			after.NowMax = n
		case "loose_at":
			n, err := strconv.Atoi(to)
			if err != nil {
				return Focus{}, fmt.Errorf("focus change %q: %w", line, err)
			}
			after.LooseAt = n
		default:
			p, err := parsePlace(to)
			if err != nil {
				return Focus{}, fmt.Errorf("focus change %q: %w", line, err)
			}
			if _, ok := at[head]; !ok {
				keys = append(keys, head)
			}
			at[head] = p
		}
	}
	f, err := rebuild(after, keys, at)
	if err != nil {
		return Focus{}, err
	}
	for i := range f.Paused {
		f.Paused[i].At = pausedAt(before, f.Paused[i].Arc)
	}
	return f, nil
}

// cutRelease splits "<old> to <new>" where each side is "none" or two
// quoted strings, which may themselves hold " to ".
func cutRelease(s string) (before, after string, ok bool) {
	if strings.HasPrefix(s, "none to ") {
		return "none", s[len("none to "):], true
	}
	n, err := strconv.QuotedPrefix(s)
	if err != nil {
		return "", "", false
	}
	d, err := strconv.QuotedPrefix(strings.TrimPrefix(s[len(n):], " "))
	if err != nil {
		return "", "", false
	}
	end := len(n) + 1 + len(d)
	if !strings.HasPrefix(s[end:], " to ") {
		return "", "", false
	}
	return s[:end], s[end+len(" to "):], true
}

func parseRelease(s string) (*Release, error) {
	if s == "none" {
		return nil, nil
	}
	n, err := strconv.QuotedPrefix(s)
	if err != nil {
		return nil, err
	}
	d := strings.TrimPrefix(s[len(n):], " ")
	name, _ := strconv.Unquote(n)
	date, err := strconv.Unquote(d)
	if err != nil {
		return nil, err
	}
	return &Release{Name: name, Date: date}, nil
}

func parsePlace(s string) (place, error) {
	var p place
	switch {
	case s == SectionLater:
		return place{section: SectionLater}, nil
	case strings.HasPrefix(s, "now #"):
		p.section = SectionNow
		if _, err := fmt.Sscanf(s, "now #%d (at least %d, at most %d)", &p.rank, &p.atLeast, &p.atMost); err == nil {
			return p, nil
		}
		p.atMost = 0
		if _, err := fmt.Sscanf(s, "now #%d (at least %d)", &p.rank, &p.atLeast); err != nil {
			return p, err
		}
		return p, nil
	case strings.HasPrefix(s, "next #"), strings.HasPrefix(s, "paused #"):
		sec, n, _ := strings.Cut(s, " #")
		r, err := strconv.Atoi(n)
		return place{section: sec, rank: r}, err
	case strings.HasPrefix(s, "except #"):
		n, of, ok := strings.Cut(strings.TrimPrefix(s, "except #"), " of ")
		r, err := strconv.Atoi(n)
		if !ok || err != nil || of == "" {
			return p, fmt.Errorf("an exception's place is except #<n> of <arc>")
		}
		return place{section: sectionExcept, rank: r, of: of}, nil
	}
	return p, fmt.Errorf("unknown place %q", s)
}

// rebuild lays out the lists from each arc's place: every section's ranks
// must run 1, 2, 3 without a gap, and an exception's arc must be paused.
func rebuild(f Focus, keys []string, at map[string]place) (Focus, error) {
	f.Now, f.Next, f.Paused = nil, nil, nil
	ranked := func(section, of string) []string {
		var ks []string
		for _, k := range keys {
			if p := at[k]; p.section == section && p.of == of {
				ks = append(ks, k)
			}
		}
		sort.SliceStable(ks, func(i, j int) bool { return at[ks[i]].rank < at[ks[j]].rank })
		return ks
	}
	check := func(ks []string, what string) error {
		for i, k := range ks {
			if at[k].rank != i+1 {
				return fmt.Errorf("%s: %s is #%d where #%d was expected", what, k, at[k].rank, i+1)
			}
		}
		return nil
	}
	now, next, paused := ranked(SectionNow, ""), ranked(SectionNext, ""), ranked(SectionPaused, "")
	for _, l := range []struct {
		ks   []string
		what string
	}{{now, "now"}, {next, "next"}, {paused, "paused"}} {
		if err := check(l.ks, l.what); err != nil {
			return Focus{}, err
		}
	}
	for _, k := range now {
		f.Now = append(f.Now, Place{Arc: k, AtLeast: at[k].atLeast, AtMost: at[k].atMost})
	}
	for _, k := range next {
		f.Next = append(f.Next, Place{Arc: k})
	}
	excepted := 0
	for _, k := range paused {
		ex := ranked(sectionExcept, k)
		if err := check(ex, "except of "+k); err != nil {
			return Focus{}, err
		}
		excepted += len(ex)
		f.Paused = append(f.Paused, Pause{Arc: k, Except: ex})
	}
	for _, k := range keys {
		if at[k].section == sectionExcept {
			excepted--
		}
	}
	if excepted != 0 {
		return Focus{}, fmt.Errorf("an exception names an arc that is not paused")
	}
	return f, nil
}

// body is the focus row's stored JSON: what focus.change's body carries,
// without the read-side counts or the capacity (R186).
type body struct {
	Release *bodyRelease `json:"release,omitempty"`
	NowMax  int          `json:"now_max,omitempty"`
	Now     []bodyPlace  `json:"now,omitempty"`
	LooseAt int          `json:"loose_at,omitempty"`
	Next    []bodyPlace  `json:"next,omitempty"`
	Paused  []bodyPause  `json:"paused,omitempty"`
}

type bodyRelease struct {
	Name string `json:"name"`
	Date string `json:"date,omitempty"`
}

type bodyPlace struct {
	Arc     string `json:"arc"`
	AtLeast int    `json:"at_least,omitempty"`
	AtMost  int    `json:"at_most,omitempty"`
}

type bodyPause struct {
	Arc    string   `json:"arc"`
	Except []string `json:"except,omitempty"`
	At     int      `json:"at,omitempty"`
}

// Encode is f as the focus row's body stores it.
func Encode(f Focus) json.RawMessage {
	var b body
	if f.Release != nil {
		b.Release = &bodyRelease{Name: f.Release.Name, Date: f.Release.Date}
	}
	b.NowMax, b.LooseAt = f.NowMax, f.LooseAt
	for _, p := range f.Now {
		b.Now = append(b.Now, bodyPlace{Arc: p.Arc, AtLeast: p.AtLeast, AtMost: p.AtMost})
	}
	for _, p := range f.Next {
		b.Next = append(b.Next, bodyPlace{Arc: p.Arc})
	}
	for _, p := range f.Paused {
		b.Paused = append(b.Paused, bodyPause{Arc: p.Arc, Except: p.Except, At: p.At})
	}
	out, _ := json.Marshal(b)
	return out
}

// Decode reads a focus row's body; version is the row's.
func Decode(raw []byte, version int64) (Focus, error) {
	var b body
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &b); err != nil {
			return Focus{}, err
		}
	}
	f := Focus{Version: version, NowMax: b.NowMax, LooseAt: b.LooseAt}
	if b.Release != nil {
		f.Release = &Release{Name: b.Release.Name, Date: b.Release.Date}
	}
	for _, p := range b.Now {
		f.Now = append(f.Now, Place{Arc: p.Arc, AtLeast: p.AtLeast, AtMost: p.AtMost})
	}
	for _, p := range b.Next {
		f.Next = append(f.Next, Place{Arc: p.Arc})
	}
	for _, p := range b.Paused {
		f.Paused = append(f.Paused, Pause{Arc: p.Arc, Except: p.Except, At: p.At})
	}
	return f, nil
}

// pausedAt is a paused arc's At in the focus that follows before (R218):
// the At it kept when before has it paused already, its rank in before's
// Now when this change pauses it from Now, else 0. focus.change and Apply
// both derive it, so replay rebuilds it without the wording naming it.
func pausedAt(before Focus, arc string) int {
	for _, p := range before.Paused {
		if p.Arc == arc {
			return p.At
		}
	}
	for i, p := range before.Now {
		if p.Arc == arc {
			return i + 1
		}
	}
	return 0
}
