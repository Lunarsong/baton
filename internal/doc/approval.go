package doc

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/proposal"
	"baton/internal/store"
)

// sinceRows is how many of the versions saved since a proposed edit's
// doc.approval lists.
const sinceRows = 10

var approval = readApproval

// readApproval is doc.approval (R354): what approving a proposed edit of
// the document saves now, worked out by the approval's own code
// (approvedOnto, unsplit, approvalChanged), so the web's review and the
// approval never disagree about a section renamed or moved. It is for
// whoever reads the proposal with proposal.get (proposal.Readable): anyone
// else, and a proposal of another document or operation, gets
// proposal.get's 404, and one no longer open request_closed, as approving
// it does. The text is sent whole, never cut: at most 256 KB, since a
// longer one does not split and approving it is refused doc_invalid. The
// rest is bounded by a document's 64 sections and the 10 versions since.
func readApproval(ctx context.Context, c *core.ReadCmd, in *api.DocApprovalIn) (*api.DocApprovalOut, error) {
	var out *api.DocApprovalOut
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		d, err := loadDoc(ctx, q, c.WS, c.WSKey, in.Doc)
		if err != nil {
			return err
		}
		if err := proposal.Readable(ctx, q, c.Actor, c.WS, c.WSKey, in.Proposal, c.Now); err != nil {
			return err
		}
		p, err := loadProposed(ctx, q, c.WS, d.Key, in.Proposal)
		if err != nil {
			return err
		}
		cur, err := loadVersion(ctx, q, d, d.Current)
		if err != nil {
			return err
		}
		used, err := usedIDs(ctx, q, d.TicketID)
		if err != nil {
			return err
		}
		out = &api.DocApprovalOut{Proposal: in.Proposal, Read: p.read, Version: d.Current, Sections: []api.DocSectionChange{}}
		// As approve: the proposal's text on the version it was read from,
		// else applied onto the current one.
		text, read := p.text, cur
		var ps []Section
		var both []string
		if p.read != d.Current {
			if read, err = loadVersion(ctx, q, d, p.read); err != nil {
				return err
			}
			var bad []problem.Violation
			if ps, bad = splitFrom(p.text, read.Sections, read.Text, used); len(bad) > 0 {
				// As approvalMoved, which falls to CheckVersion's words.
				detail, fix := core.StaleApproval(in.Proposal, p.proposer, d.Key, p.read, d.Current)
				out.Refused = &api.DocRefusal{Code: problem.CodeVersionConflict, Detail: detail, Fix: fix}
				return savedSince(ctx, q, d, cur, read, nil, out)
			}
			if text, both, err = approvedOnto(read, cur, p.text, ps); err != nil {
				return err
			}
		}
		if len(both) > 0 {
			out.Refused = refusal(approvalChanged(d.Key, p.read, d.Current, both, in.Proposal, p.proposer))
			if out.Sections, err = sectionChanges(read.Text, p.text, read.Sections, ps); err != nil {
				return err
			}
		} else if secs, bad := splitFrom(text, cur.Sections, cur.Text, used); len(bad) > 0 {
			onto := int64(0)
			if p.read != d.Current {
				onto = d.Current
			}
			out.Refused = refusal(unsplit(bad, text, onto, in.Proposal, p.proposer))
			if ps != nil {
				if out.Sections, err = sectionChanges(read.Text, p.text, read.Sections, ps); err != nil {
					return err
				}
			}
		} else {
			out.Text = text
			if out.Sections, err = sectionChanges(cur.Text, text, cur.Sections, secs); err != nil {
				return err
			}
		}
		return savedSince(ctx, q, d, cur, read, both, out)
	})
	return out, err
}

// proposedEdit is a proposal of doc.save as doc.approval reads it: the
// version it was read from, its text and its proposer's handle.
type proposedEdit struct {
	read           int64
	text, proposer string
}

// loadProposed reads proposal key of the document doc; one of another
// document or operation is proposal.get's 404.
func loadProposed(ctx context.Context, q store.Queryer, ws int64, doc, key string) (*proposedEdit, error) {
	_, number, _ := core.SplitProposalKey(key)
	var op, params, body string
	p := &proposedEdit{}
	err := q.QueryRowContext(ctx, `SELECT p.operation, p.params, p.body, COALESCE(a.handle, '')
		FROM proposal p LEFT JOIN actor a ON a.id = p.proposed_by WHERE p.workspace_id = ? AND p.number = ?`, ws, number).
		Scan(&op, &params, &body, &p.proposer)
	if err != nil {
		return nil, err
	}
	var named map[string]string
	if op != "doc.save" || json.Unmarshal([]byte(params), &named) != nil || named["doc"] != doc {
		return nil, problem.NotFound("Proposal " + key)
	}
	var b api.DocSaveBody
	if err := json.Unmarshal([]byte(body), &b); err != nil || b.ExpectedVersion == nil {
		return nil, fmt.Errorf("proposal %s: its body is no doc.save on a version read: %v", key, err)
	}
	p.read, p.text = *b.ExpectedVersion, b.Text
	return p, nil
}

// refusal is a problem approving answers, word for word.
func refusal(p *problem.Problem) *api.DocRefusal {
	return &api.DocRefusal{Code: p.Code, Detail: p.Detail, Fix: p.Fix}
}

// sectionChanges is Diff's changes from a to b by id, heading and change,
// without their words.
func sectionChanges(a, b string, as, bs []Section) ([]api.DocSectionChange, error) {
	changes, bad := Diff(a, b, as, bs)
	if len(bad) > 0 {
		return nil, fmt.Errorf("diff: %v", bad)
	}
	out := make([]api.DocSectionChange, 0, len(changes))
	for _, ch := range changes {
		out = append(out, api.DocSectionChange{ID: ch.SectionID, Heading: ch.Heading, Change: ch.Change})
	}
	return out, nil
}

// savedSince lists the versions saved after read, newest first, sinceRows
// at most, and gives each blocked section the latest of them that changed
// it, walking back only as far as both need. A section no one version
// changed, as a move two saves made together, keeps its heading in the
// current version, else in read, and no version.
func savedSince(ctx context.Context, q store.Queryer, d *docRow, cur, read *versionRow, both []string, out *api.DocApprovalOut) error {
	for _, id := range both {
		out.Blocked = append(out.Blocked, api.DocBlock{ID: id})
	}
	left := len(both)
	newer := cur
	for n := d.Current; n > read.Number && (len(out.Since) < sinceRows || left > 0); n-- {
		older, err := loadVersion(ctx, q, d, n-1)
		if err != nil {
			return err
		}
		changes, bad := Diff(older.Text, newer.Text, older.Sections, newer.Sections)
		if len(bad) > 0 {
			return fmt.Errorf("diff: %v", bad)
		}
		if len(out.Since) < sinceRows {
			out.Since = append(out.Since, api.DocSavedSince{Version: n, SavedBy: newer.By, ApprovedBy: newer.ApprovedBy, Sections: changeIDs(changes)})
		}
		for _, ch := range changes {
			for i := range out.Blocked {
				if b := &out.Blocked[i]; b.ID == ch.SectionID && b.Version == 0 {
					b.Heading, b.Version, b.SavedBy, b.ApprovedBy = ch.Heading, n, newer.By, newer.ApprovedBy
					left--
				}
			}
		}
		newer = older
	}
	out.SinceMore = int(d.Current-read.Number) - len(out.Since)
	for i := range out.Blocked {
		if b := &out.Blocked[i]; b.Version == 0 {
			for _, secs := range [][]Section{cur.Sections, read.Sections} {
				if at := slices.IndexFunc(secs, func(s Section) bool { return s.ID == b.ID }); at >= 0 && b.Heading == "" {
					b.Heading = secs[at].Heading
				}
			}
		}
	}
	return nil
}
