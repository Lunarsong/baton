package focus

import (
	"fmt"
	"strings"

	"baton/internal/problem"
	"baton/internal/ticket"
)

// The violations Validate reports, each refusing the focus (422
// focus_invalid; arcs plan, section 2), and the warnings, which never do.
const (
	ProblemTooManyArcs          = "too_many_arcs"
	ProblemArcUnknown           = "arc_unknown"
	ProblemNotAnArc             = "not_an_arc"
	ProblemArcListedTwice       = "arc_listed_twice"
	ProblemTooManyInNow         = "too_many_in_now"
	ProblemMinimumsOverCapacity = "minimums_over_capacity"
	ProblemAtLeastOverAtMost    = "at_least_over_at_most"
	ProblemExceptionNotInside   = "exception_not_inside"
	WarningArcClosed            = "arc_closed"
	// WarningFocusFull warns a reopen that its arc is not placed: the
	// focus names MaxArcs arcs already (notPlaced).
	WarningFocusFull = ticket.WarnFocusFull
)

// MaxArcs is the most arcs a focus names: Now's, Next's, the paused arcs
// and each paused arc's exceptions, all counted (arcs plan, section 3;
// R206), which keeps focus.get within 8 KB.
const MaxArcs = 50

// DefaultNowMax is how many arcs Now holds when the focus does not say.
const DefaultNowMax = 3

// NowMaxOf is f's Now limit: its own, or DefaultNowMax when it has none.
func NowMaxOf(f Focus) int {
	if f.NowMax > 0 {
		return f.NowMax
	}
	return DefaultNowMax
}

// Validate checks a focus against the arcs it names (arcs plan, sections
// 2 and 3): problems refuse it (422 focus_invalid), warnings never do.
// Each violation's field names the arc's place and its detail the arc and
// the fix. An arc is listed once: in Now, in Next, paused, or as one
// paused arc's exception. A closed arc still listed is a warning: it reads
// as gone (ruling 11). Capacity 0 is no limit, so the minimums are not
// checked against it.
func Validate(f Focus, arcs map[string]ArcRef) (problems, warnings []problem.Violation) {
	n := len(f.Now) + len(f.Next) + len(f.Paused)
	for _, p := range f.Paused {
		n += len(p.Except)
	}
	if n > MaxArcs {
		problems = append(problems, problem.Violation{Code: ProblemTooManyArcs, Field: "focus", Count: n, Limit: MaxArcs,
			Detail: fmt.Sprintf("The focus names %d arcs, counting each paused arc's exceptions; it names at most %d. Fix: take %d out of Next, Paused or the exceptions, then send it again.", n, MaxArcs, n-MaxArcs)})
		return problems, nil
	}
	seen := map[string]string{}
	name := func(field, key string) {
		if prev, ok := seen[key]; ok {
			problems = append(problems, problem.Violation{Code: ProblemArcListedTwice, Field: field,
				Detail: fmt.Sprintf("%s is listed at %s already. Fix: list it once.", key, prev)})
			return
		}
		seen[key] = field
		ref, ok := arcs[key]
		switch {
		case !ok:
			problems = append(problems, problem.Violation{Code: ProblemArcUnknown, Field: field,
				Detail: fmt.Sprintf("%s is no ticket of this workspace. Fix: name an arc by its key.", key)})
		case !ref.Arc:
			problems = append(problems, problem.Violation{Code: ProblemNotAnArc, Field: field,
				Detail: fmt.Sprintf("%s is not an arc. Fix: name an arc, or take it out.", key)})
		case ref.Closed:
			warnings = append(warnings, problem.Violation{Code: WarningArcClosed, Field: field,
				Detail: fmt.Sprintf("%s is closed and reads as gone; the next change drops it.", key)})
		}
	}
	minimums := 0
	for i, p := range f.Now {
		field := fmt.Sprintf("now[%d]", i)
		name(field+".arc", p.Arc)
		minimums += p.AtLeast
		if p.AtMost > 0 && p.AtLeast > p.AtMost {
			problems = append(problems, problem.Violation{Code: ProblemAtLeastOverAtMost, Field: field + ".at_least",
				Detail: fmt.Sprintf("%s keeps at least %d agents but takes at most %d. Fix: lower at least or raise at most.", p.Arc, p.AtLeast, p.AtMost)})
		}
	}
	for i, p := range f.Next {
		name(fmt.Sprintf("next[%d].arc", i), p.Arc)
	}
	for i, p := range f.Paused {
		name(fmt.Sprintf("paused[%d].arc", i), p.Arc)
	}
	for i, p := range f.Paused {
		for j, e := range p.Except {
			field := fmt.Sprintf("paused[%d].except[%d]", i, j)
			name(field, e)
			if _, ok := arcs[e]; ok && !inside(arcs, e, p.Arc) {
				problems = append(problems, problem.Violation{Code: ProblemExceptionNotInside, Field: field,
					Detail: fmt.Sprintf("%s is not inside %s. Fix: except only the smaller arcs inside the paused arc.", e, p.Arc)})
			}
		}
	}
	if max := NowMaxOf(f); len(f.Now) > max {
		problems = append(problems, problem.Violation{Code: ProblemTooManyInNow, Field: "now", Count: len(f.Now), Limit: max,
			Detail: fmt.Sprintf("Now holds %d arcs; now_max is %d. Fix: move %d to Next, or raise now_max.", len(f.Now), max, len(f.Now)-max)})
	}
	if f.Capacity > 0 && minimums > f.Capacity {
		problems = append(problems, problem.Violation{Code: ProblemMinimumsOverCapacity, Field: "now", Count: minimums, Limit: f.Capacity,
			Detail: fmt.Sprintf("Now's arcs keep at least %d agents between them; the capacity is %d. Fix: lower at least on an arc in Now.", minimums, f.Capacity)})
	}
	return problems, warnings
}

// Carried moves to the warnings what other writes cause and nothing
// refuses (R255, B1-G33): minimums_over_capacity when before's minimums
// are over capacity already (an admin lowered limits.workspace) and
// after's are no higher, and exception_not_inside for an exception before
// lists under the same paused arc (a parent move took it out). A change
// that raises the minimums, or lists a new exception outside its arc, is
// still refused (R221 G12). focus.get passes the stored focus as both, so
// it shows the two as warnings; focus_valid leaves them out.
func Carried(before, after Focus, capacity int, problems, warnings []problem.Violation) (outProblems, outWarnings []problem.Violation) {
	minimums := func(f Focus) (n int) {
		for _, p := range f.Now {
			n += p.AtLeast
		}
		return n
	}
	had := map[[2]string]bool{}
	for _, p := range before.Paused {
		for _, e := range p.Except {
			had[[2]string{p.Arc, e}] = true
		}
	}
	type at struct {
		paused int
		key    string
	}
	kept := map[string]at{}
	for i, p := range after.Paused {
		for j, e := range p.Except {
			if had[[2]string{p.Arc, e}] {
				kept[fmt.Sprintf("paused[%d].except[%d]", i, j)] = at{i, e}
			}
		}
	}
	over := capacity > 0 && minimums(before) > capacity && minimums(after) <= minimums(before)
	outWarnings = warnings
	// The exceptions kept out of their arc are one warning per paused arc,
	// at the place of its first (R259, B3-G7).
	group, keys := map[int]int{}, map[int][]string{}
	for _, v := range problems {
		if v.Code == ProblemMinimumsOverCapacity && over {
			outWarnings = append(outWarnings, v)
			continue
		}
		if k, ok := kept[v.Field]; ok && v.Code == ProblemExceptionNotInside {
			if _, ok := group[k.paused]; !ok {
				group[k.paused] = len(outWarnings)
				outWarnings = append(outWarnings, problem.Violation{Code: ProblemExceptionNotInside, Field: fmt.Sprintf("paused[%d].except", k.paused)})
			}
			keys[k.paused] = append(keys[k.paused], k.key)
			continue
		}
		outProblems = append(outProblems, v)
	}
	for i, w := range group {
		outWarnings[w].Detail = exceptionsOut(after.Paused[i].Arc, keys[i])
	}
	return outProblems, outWarnings
}

// exceptionsOut is the grouped exception_not_inside warning's detail: the
// paused arc, how many of its exceptions are out of it, and the first five
// by key (R259, B3-G7), so its size is bounded however many there are.
func exceptionsOut(arc string, keys []string) string {
	named := keys[:min(len(keys), 5)]
	list := strings.Join(named, ", ")
	switch more := len(keys) - len(named); {
	case more > 0:
		list += fmt.Sprintf(" and %d more", more)
	case len(named) > 1:
		list = strings.Join(named[:len(named)-1], ", ") + " and " + named[len(named)-1]
	}
	verb := "are"
	if len(keys) == 1 {
		verb = "is"
	}
	return fmt.Sprintf("%d of %s's exceptions %s not inside it: %s. Fix: except only the smaller arcs inside the paused arc.",
		len(keys), arc, verb, list)
}

// inside says whether arc key sits under arc outer, through its parents'
// arcs. A cycle or a missing parent ends the walk.
func inside(arcs map[string]ArcRef, key, outer string) bool {
	seen := map[string]bool{key: true}
	for p := arcs[key].Parent; p != "" && !seen[p]; p = arcs[p].Parent {
		if p == outer {
			return true
		}
		seen[p] = true
	}
	return false
}

// Where says which section of f a ticket whose nearest arc is nearest
// sits in, and its rank there from 1 (arcs plan, sections 2 and 4). Now's
// rows are its arcs with the pauses' exceptions among them: an exception
// runs where its paused arc was (R218, BAT-D35), before the arc now at
// the pause's At, the exceptions of one slot in the pauses' order; a
// pause with At 0, or past Now's arcs, runs its exceptions after them. A
// paused arc ranks by its place among the paused. A ticket under no arc
// is loose work, first in the slot before the arc at LooseAt+1 among
// Now's arcs: ranked as the row after it, which it goes before. Before
// any focus is set (version 0) everything is loose work in Now. An arc
// the focus does not list is later; the caller walks up to the next arc
// above it first, since a smaller arc follows the arc it sits in.
func Where(f Focus, nearest string) (section string, rank int) {
	if f.Version == 0 {
		return SectionLoose, 1
	}
	// slot is the index of Now's arc a pause's exceptions run before, or
	// len(f.Now) for after them all; ahead counts the rows before slot j.
	slot := func(at int) int {
		if at < 1 || at > len(f.Now) {
			return len(f.Now)
		}
		return at - 1
	}
	in := make([]int, len(f.Now)+1)
	for _, p := range f.Paused {
		in[slot(p.At)] += len(p.Except)
	}
	ahead := func(j int) int {
		n := j
		for _, k := range in[:j] {
			n += k
		}
		return n
	}
	if nearest == "" {
		return SectionLoose, ahead(min(f.LooseAt, len(f.Now))) + 1
	}
	for i, p := range f.Now {
		if p.Arc == nearest {
			return SectionNow, ahead(i) + in[i] + 1
		}
	}
	for i, p := range f.Next {
		if p.Arc == nearest {
			return SectionNext, i + 1
		}
	}
	for i, p := range f.Paused {
		if p.Arc == nearest {
			return SectionPaused, i + 1
		}
	}
	seen := make([]int, len(f.Now)+1)
	for _, p := range f.Paused {
		if guardPauseException.Off() {
			break
		}
		s := slot(p.At)
		for _, e := range p.Except {
			seen[s]++
			if e == nearest {
				return SectionNow, ahead(s) + seen[s]
			}
		}
	}
	return SectionLater, 0
}

// Listed says whether f names arc key anywhere: in Now, in Next, paused or
// as an exception. A caller walking up from a ticket's nearest arc stops
// at the first arc listed.
func Listed(f Focus, key string) bool {
	if s, _ := Where(f, key); s != SectionLater && s != SectionLoose {
		return true
	}
	return false
}
