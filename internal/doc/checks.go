package doc

import (
	"context"
	"fmt"

	"baton/internal/check"
	"baton/internal/core"
	"baton/internal/store"
)

// Checks are the documents' integrity checks (design-docs plan, section 3),
// with the splitter, the names reader and the names' filter every version's
// writer uses.
func Checks() []check.Check {
	return []check.Check{check.DocVersionsChain(), check.DocSectionIDs(resplit), check.DocRefsMatch(storedNames, storedUnresolved),
		check.DocApprovalNotOwn(), rowsReplay()}
}

// storedUnresolved is check.DocUnresolved: unresolved, the filter
// rebuildRefs puts a save's names through, read in workspace ws.
func storedUnresolved(ctx context.Context, q store.Queryer, ws int64, refs []check.DocRef) (map[check.DocRef]bool, error) {
	in := make([]Ref, len(refs))
	for i, r := range refs {
		in[i] = Ref{SectionID: r.Section, Kind: r.Kind, Name: r.Name}
	}
	gone, err := unresolved(&core.Cmd{Ctx: ctx, Q: q, WS: ws}, in)
	if err != nil {
		return nil, err
	}
	out := map[check.DocRef]bool{}
	for r := range gone {
		out[check.DocRef{Section: r.SectionID, Kind: r.Kind, Name: r.Name}] = true
	}
	return out, nil
}

// resplit is check.DocResplit: the ids doc.save's split gives text, after
// prevText with its stored sections, above every id the earlier versions
// used.
func resplit(text, prevText, prevSections string, earlier []string) ([]string, error) {
	prev, err := decodeSections(prevSections)
	if err != nil {
		return nil, err
	}
	used := 0
	for _, raw := range earlier {
		s, err := decodeSections(raw)
		if err != nil {
			return nil, err
		}
		used = max(used, maxID(s))
	}
	secs, bad := splitFrom(text, prev, prevText, used)
	if len(bad) > 0 {
		return nil, fmt.Errorf("the text does not split: %v", bad)
	}
	ids := make([]string, len(secs))
	for i, s := range secs {
		ids[i] = s.ID
	}
	return ids, nil
}

// storedNames is check.DocNames: Names on a version's text and stored
// sections, placed on the marker when the text is redaction's.
func storedNames(text, sections string, marker bool) ([]check.DocRef, error) {
	s, err := decodeSections(sections)
	if err != nil {
		return nil, err
	}
	if marker {
		markerSections(text, s)
	}
	refs, bad := Names(text, s)
	if len(bad) > 0 {
		return nil, fmt.Errorf("the names do not read: %v", bad)
	}
	out := make([]check.DocRef, len(refs))
	for i, r := range refs {
		out[i] = check.DocRef{Section: r.SectionID, Kind: r.Kind, Name: r.Name}
	}
	return out, nil
}
