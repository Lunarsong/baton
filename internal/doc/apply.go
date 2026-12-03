package doc

import (
	"fmt"
	"slices"
	"strings"
)

// applyOnto is a proposal applied onto the current version, by section id
// (R350): prop is the proposal's text, split against base, the version it
// was read from, and cur the current version. The sections the proposal
// changes against base (its text or heading changed, added, removed or
// moved) take the proposal's text, the rest the current version's, in the
// current version's order; a section the proposal adds or moves goes
// after the section before it in the proposal, or first when none is. The
// title, the first heading, is a section like any other. conflict is the
// ids of those sections, and of the ones an added or moved section
// follows, that the current version changed since base, and text is then
// empty: applying would undo or misplace a later save.
func applyOnto(base, prop, cur string, bs, ps, cs []Section) (text string, conflict []string, err error) {
	changes, bad := Diff(base, prop, bs, ps)
	if len(bad) > 0 {
		return "", nil, fmt.Errorf("diff: %v", bad)
	}
	since, err := changedIDs(base, cur, bs, cs)
	if err != nil {
		return "", nil, err
	}
	inBase := map[string]bool{}
	for _, s := range bs {
		inBase[s.ID] = true
	}
	var keptB, keptP []string
	for _, s := range bs {
		if containsID(ps, s.ID) {
			keptB = append(keptB, s.ID)
		}
	}
	for _, s := range ps {
		if inBase[s.ID] {
			keptP = append(keptP, s.ID)
		}
	}
	stay := map[string]bool{}
	for _, id := range lcs(keptB, keptP) {
		stay[id] = true
	}
	// placed: the sections the proposal adds or moves, which follow the
	// section before them in the proposal.
	placed := map[string]bool{}
	for _, s := range ps {
		if !stay[s.ID] {
			placed[s.ID] = true
		}
	}
	mine := changeIDs(changes)
	touched := slices.Clone(mine)
	for i, s := range ps {
		switch {
		case !placed[s.ID]:
		case i > 0 && !placed[ps[i-1].ID]:
			touched = append(touched, ps[i-1].ID)
		case i == 0 && len(cs) > 0 && (len(bs) == 0 || cs[0].ID != bs[0].ID):
			// It goes first, and the current version starts otherwise.
			touched = append(touched, cs[0].ID)
		}
	}
	if both := overlap(touched, since); len(both) > 0 {
		return "", both, nil
	}
	var order []string
	for _, s := range cs {
		if containsID(ps, s.ID) && !placed[s.ID] {
			order = append(order, s.ID)
		} else if !inBase[s.ID] {
			order = append(order, s.ID) // added since, by a save
		}
	}
	for i, s := range ps {
		if !placed[s.ID] {
			continue
		}
		at := 0
		if i > 0 {
			if at = slices.Index(order, ps[i-1].ID) + 1; at == 0 {
				return "", nil, fmt.Errorf("apply: %s follows %s, which the current version lacks", s.ID, ps[i-1].ID)
			}
		}
		order = slices.Insert(order, at, s.ID)
	}
	spans := map[string]string{}
	for _, s := range cs {
		spans[s.ID] = cur[s.Start:s.End]
	}
	for _, s := range ps {
		if slices.Contains(mine, s.ID) {
			spans[s.ID] = prop[s.Start:s.End]
		}
	}
	var b strings.Builder
	for _, id := range order {
		if b.Len() > 0 && !strings.HasSuffix(b.String(), "\n") {
			b.WriteByte('\n')
		}
		b.WriteString(spans[id])
	}
	return b.String(), nil, nil
}
