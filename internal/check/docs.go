package check

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"baton/internal/store"
)

// The documents' integrity checks (design-docs plan, section 3): a
// document's versions are numbered 1 to its current version with no gap,
// each version's section ids are its splitter's, its index of names is its
// current text's, and no version's approver proposed it. They read rows at
// rest, in GroupDocs. doc_section_ids and doc_refs_match read the text
// through the doc module's own splitter and names reader, which it passes,
// since check imports no module: every writer of a version derives its
// sections and names through them (R330's one version writer).

// DocRef is one name a section of a document's current version cites, as
// document_ref holds it.
type DocRef struct{ Section, Kind, Name string }

// DocNames reads the names a version cites from its text and its stored
// sections (document_version.sections): doc.Names. For redaction's marker
// (marker true) it places the sections as the redaction did when it
// rebuilt the names.
type DocNames func(text, sections string, marker bool) ([]DocRef, error)

// DocUnresolved is the names among refs, cited in workspace ws, that do not
// resolve there: the filter a save's names go through, which keeps out an
// operation that never resolved (R336).
type DocUnresolved func(ctx context.Context, q store.Queryer, ws int64, refs []DocRef) (map[DocRef]bool, error)

// DocResplit derives the section ids of a version's text from the version
// before it, prevText with its stored sections prevSections, given the
// stored sections of every earlier version, whose highest id a new section
// passes: the splitter doc.save calls. The first version's previous text is
// empty, with the sections "[]".
type DocResplit func(text, prevText, prevSections string, earlier []string) ([]string, error)

// redacted reports whether a version's text is redaction's marker (R335):
// it is not the text saved, whose sha256 its body_hash holds, and it opens
// with the marker's words, which no saved text does, since a saved text
// opens with a heading, after blank lines at most. Any other text is
// judged as it stands, so a damaged version fails these checks.
func redacted(text, hash string) bool {
	return !saved(text, hash) && strings.HasPrefix(text, textMarker)
}

// saved reports whether text is the text saved, whose sha256 hash holds.
func saved(text, hash string) bool {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:]) == hash
}

// textMarker opens every marker a redaction writes over a text.
const textMarker = "redacted by "

// DocVersionsChain is doc_versions_chain: every document's versions are
// numbered 1 to its current version, with no gap, and every version is a
// document's. A version's text is the one saved, or redaction's marker:
// any other is a damaged version (R335).
func DocVersionsChain() Check {
	return Check{Name: "a document whose versions are not numbered 1 to its current version, a version of no document, " +
		"or a version whose text is neither the one saved nor redaction's marker (doc_versions_chain)",
		Group: GroupDocs, Run: docVersionsChain}
}

func docVersionsChain(ctx context.Context, q store.Queryer) error {
	var n int64
	if err := q.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM document d WHERE d.current_version <>
			(SELECT COUNT(*) FROM document_version v WHERE v.ticket_id = d.ticket_id))
		+ (SELECT COUNT(*) FROM document_version v LEFT JOIN document d ON d.ticket_id = v.ticket_id
			WHERE d.ticket_id IS NULL OR v.number < 1 OR v.number > d.current_version)`).Scan(&n); err != nil {
		return fmt.Errorf("query: %w", err)
	}
	var bad []string
	if n != 0 {
		bad = append(bad, fmt.Sprintf("%d out of the chain", n))
	}
	rows, err := q.QueryContext(ctx, "SELECT ticket_id, number, text, body_hash FROM document_version ORDER BY ticket_id, number")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var ticket, text, hash string
		var number int64
		if err := rows.Scan(&ticket, &number, &text, &hash); err != nil {
			return err
		}
		if !saved(text, hash) && !strings.HasPrefix(text, textMarker) {
			bad = append(bad, fmt.Sprintf("%s version %d: damaged, its text neither the one saved nor redaction's marker", ticket, number))
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return found(bad)
}

// DocApprovalNotOwn is doc_approval_not_own: no version's approver is the
// agent that proposed it, by any session of it.
func DocApprovalNotOwn() Check {
	return CountZero("a document version approved by the agent that proposed it (doc_approval_not_own)", GroupDocs,
		`SELECT COUNT(*) FROM document_version v JOIN proposal p ON p.id = v.proposal_id WHERE v.approved_by = p.proposed_by`)
}

// DocSectionIDs is doc_section_ids: each version's section ids are unique
// and none is empty; a restore holds the ids of the version it copies; and
// every other version holds the ids its splitter derives from the version
// before it, so a section keeps its id across a move or a rename. A pair
// whose text a redaction replaced is judged by its ids alone.
func DocSectionIDs(resplit DocResplit) Check {
	return Check{Name: "a document version whose section ids are not unique, or not the ones its splitter derives (doc_section_ids)",
		Group: GroupDocs, Run: func(ctx context.Context, q store.Queryer) error { return docSectionIDs(ctx, q, resplit) }}
}

type docVersion struct {
	number, restoreOf    int64
	text, sections, hash string
	ids                  []string
}

func docSectionIDs(ctx context.Context, q store.Queryer, resplit DocResplit) error {
	rows, err := q.QueryContext(ctx, `SELECT ticket_id, number, text, sections, body_hash, COALESCE(restore_of, 0) FROM document_version
		ORDER BY ticket_id, number`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var bad []string
	var doc string
	var earlier []docVersion
	for rows.Next() {
		var ticket string
		var v docVersion
		if err := rows.Scan(&ticket, &v.number, &v.text, &v.sections, &v.hash, &v.restoreOf); err != nil {
			return err
		}
		if ticket != doc {
			doc, earlier = ticket, nil
		}
		at := fmt.Sprintf("%s version %d", ticket, v.number)
		var stored []struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal([]byte(v.sections), &stored); err != nil {
			bad = append(bad, fmt.Sprintf("%s: sections: %v", at, err))
			continue
		}
		for _, s := range stored {
			if s.ID == "" || slices.Contains(v.ids, s.ID) {
				bad = append(bad, fmt.Sprintf("%s: the section id %q is empty or held twice", at, s.ID))
			}
			v.ids = append(v.ids, s.ID)
		}
		switch {
		case v.restoreOf > 0:
			i := slices.IndexFunc(earlier, func(e docVersion) bool { return e.number == v.restoreOf })
			if i < 0 || !slices.Equal(earlier[i].ids, v.ids) {
				bad = append(bad, fmt.Sprintf("%s: a restore of version %d holds the ids %v, not that version's", at, v.restoreOf, v.ids))
			}
		case resplit != nil:
			prevText, prevSections, prevHash := "", "[]", ""
			if n := len(earlier); n > 0 {
				prevText, prevSections, prevHash = earlier[n-1].text, earlier[n-1].sections, earlier[n-1].hash
			}
			if redacted(v.text, v.hash) || redacted(prevText, prevHash) {
				break
			}
			var raws []string
			for _, e := range earlier {
				raws = append(raws, e.sections)
			}
			want, err := resplit(v.text, prevText, prevSections, raws)
			if err != nil || !slices.Equal(want, v.ids) {
				bad = append(bad, fmt.Sprintf("%s holds the section ids %v; its splitter derives %v (%v)", at, v.ids, want, err))
			}
		}
		earlier = append(earlier, v)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return found(bad)
}

// DocRefsMatch is doc_refs_match: a document's index, document_ref, holds
// the names its current version's text cites, section by section, and no
// other. Saving reads a ticket's key as an arc's when that ticket is an arc,
// and drops a state its workflows lack, so the index may name an arc where
// the text reads a ticket key, and may lack a state the text names. Its
// names go through the save's filter, unresolved, so the index may lack a
// name that does not resolve: one that never resolved is in neither. One
// that resolved when its section was saved and is gone since stays in the
// index, so the text's names still cover it. A document whose current
// text is redaction's marker is judged on the marker, which the redaction
// rebuilt its index from (R335, R345), so an index left holding the names
// the redacted text cited fails.
func DocRefsMatch(names DocNames, unresolved DocUnresolved) Check {
	return Check{Name: "a document's index of names other than its current version's (doc_refs_match)", Group: GroupDocs,
		Run: func(ctx context.Context, q store.Queryer) error { return docRefsMatch(ctx, q, names, unresolved) }}
}

func docRefsMatch(ctx context.Context, q store.Queryer, names DocNames, unresolved DocUnresolved) error {
	key := func(r DocRef) DocRef {
		if r.Kind == "arc" {
			r.Kind = "ticket"
		}
		return r
	}
	index := map[string]map[DocRef]bool{}
	rows, err := q.QueryContext(ctx, "SELECT ticket_id, section_id, kind, name FROM document_ref")
	if err != nil {
		return err
	}
	for rows.Next() {
		var ticket string
		var r DocRef
		if err := rows.Scan(&ticket, &r.Section, &r.Kind, &r.Name); err != nil {
			rows.Close()
			return err
		}
		if index[ticket] == nil {
			index[ticket] = map[DocRef]bool{}
		}
		index[ticket][key(r)] = true
	}
	if err := rows.Close(); err != nil {
		return err
	}
	// The documents are read whole before unresolved queries through q.
	type current struct {
		ticket, text, sections, hash string
		ws                           int64
		none                         bool
	}
	var docs []current
	rows, err = q.QueryContext(ctx, `SELECT d.ticket_id, d.workspace_id, COALESCE(v.text, ''), COALESCE(v.sections, '[]'), COALESCE(v.body_hash, ''), v.ticket_id IS NULL
		FROM document d LEFT JOIN document_version v ON v.ticket_id = d.ticket_id AND v.number = d.current_version ORDER BY d.ticket_id`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var d current
		if err := rows.Scan(&d.ticket, &d.ws, &d.text, &d.sections, &d.hash, &d.none); err != nil {
			rows.Close()
			return err
		}
		docs = append(docs, d)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	// Each text's names, and once for each workspace those of all its
	// documents that do not resolve: whether a name does depends on the
	// workspace, not on the document citing it.
	type reading struct {
		refs []DocRef
		err  error
	}
	read := make([]reading, len(docs))
	var spaces []int64
	cites, gone := map[int64][]DocRef{}, map[int64]map[DocRef]bool{}
	for i, d := range docs {
		if d.none {
			continue
		}
		r := &read[i]
		if r.refs, r.err = names(d.text, d.sections, redacted(d.text, d.hash)); r.err != nil {
			continue
		}
		if _, ok := cites[d.ws]; !ok {
			spaces = append(spaces, d.ws)
		}
		cites[d.ws] = append(cites[d.ws], r.refs...)
	}
	if unresolved != nil {
		for _, ws := range spaces {
			if gone[ws], err = unresolved(ctx, q, ws, cites[ws]); err != nil {
				return err
			}
		}
	}
	var bad []string
	for i, d := range docs {
		ticket := d.ticket
		have := index[ticket]
		delete(index, ticket)
		if d.none {
			continue
		}
		if err := read[i].err; err != nil {
			bad = append(bad, fmt.Sprintf("%s: %v", ticket, err))
			continue
		}
		cited := map[DocRef]bool{}
		for _, r := range read[i].refs {
			cited[key(r)] = true
			if !have[key(r)] && r.Kind != "state" && !gone[d.ws][r] {
				bad = append(bad, fmt.Sprintf("%s: its text cites %s %s in %s, which its index lacks", ticket, r.Kind, r.Name, r.Section))
			}
		}
		for r := range have {
			if !cited[r] {
				bad = append(bad, fmt.Sprintf("%s: its index holds %s %s in %s, which its text does not cite", ticket, r.Kind, r.Name, r.Section))
			}
		}
	}
	for ticket := range index {
		bad = append(bad, fmt.Sprintf("%s: names indexed for no document", ticket))
	}
	return found(bad)
}

// found is nil for no problem, or the problems' count and the first few.
func found(bad []string) error {
	if len(bad) == 0 {
		return nil
	}
	slices.Sort(bad)
	return fmt.Errorf("%d found: %s", len(bad), strings.Join(bad[:min(len(bad), 5)], "; "))
}
