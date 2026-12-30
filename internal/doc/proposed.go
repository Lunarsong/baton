package doc

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/proposal"
	"baton/internal/ticket"
)

// An agent's proposed edit and its approval (design-docs plan, sections 2
// and 4; appendix A2; R316 C, D, E): doc.propose stores a proposal of
// doc.save, and approve is doc.save with proposal, which the proposal
// hook (internal/proposal) has already admitted: the approval table's
// floor, own_proposal, an open proposal and the body as proposed, or a
// person's edit of it (edited).
var propose = proposeDoc()

// CloseAsks closes the asks for an update of a document's sections that a
// proposal, or an agent's own save, answers (design-docs plan, section 2),
// once the package serving asks sets it; doc.propose and saveByAgent call
// it when it is set, as reads call StaleSections (R330).
var CloseAsks func(c *core.Cmd, ticketID string, sectionIDs []string) error

var (
	guardAgentCheck = guard.Declare("doc_agent_check",
		"an agent's proposal reason, or its own save's note, on a document that asks a person is kept unchecked: no agent_check row, no refusal")
	guardApprovalSession = guard.Declare("doc_approval_session",
		"a version saved by approving a proposal names its approver as its author, with no approver, session or proposal")
	guardApprovalMerge = guard.Declare("doc_approval_merge",
		"an approval of a proposal read from a version saved since saves the proposal's whole text, dropping the later save")
)

// proposeT is doc.propose's target: the document and the version the
// edit was read from.
type proposeT struct {
	*target
	read *versionRow
}

func proposeDoc() core.Write[api.DocProposeIn, proposeT, api.DocProposeOut] {
	return core.Write[api.DocProposeIn, proposeT, api.DocProposeOut]{
		Load: func(c *core.Cmd, in *api.DocProposeIn) (*proposeT, error) {
			t, err := loadTarget(c, in.Doc)
			if err != nil {
				return nil, err
			}
			pt := &proposeT{target: t, read: t.cur}
			if in.Body.Read != t.d.Current {
				pt.read, err = loadVersion(c.Ctx, c.Q, t.d, in.Body.Read)
			}
			return pt, err
		},
		// A person saves on the web with doc.save; doc.propose is an
		// agent's (appendix A2).
		Authorize: func(c *core.Cmd, in *api.DocProposeIn, t *proposeT) error {
			if c.Actor.Kind == core.KindAgent {
				return nil
			}
			return problem.New(problem.CodeHumanOnly, fmt.Sprintf("A person saves %s's next version on the web with doc.save: doc.propose is an agent's.", in.Doc),
				fmt.Sprintf("Open %s on the web and save it there.", in.Doc))
		},
		// An edit is proposed on the document's current version.
		Version: func(c *core.Cmd, in *api.DocProposeIn, t *proposeT) error {
			if in.Body.Read == t.d.Current {
				return nil
			}
			since, err := changedIDs(t.read.Text, t.cur.Text, t.read.Sections, t.cur.Sections)
			if err != nil {
				return err
			}
			return docChanged(in.Doc, in.Body.Read, t.d.Current, overlap(in.Body.Sections, since))
		},
		Rules: func(c *core.Cmd, in *api.DocProposeIn, t *proposeT, v *core.Violations) {
			secs, bad := splitFrom(in.Body.Text, t.cur.Sections, t.cur.Text, t.used)
			if len(bad) == 0 {
				var changes []SectionChange
				changes, bad = Diff(t.cur.Text, in.Body.Text, t.cur.Sections, secs)
				if len(bad) == 0 {
					sectionsNamed(in, t.d.Current, changeIDs(changes), v)
				}
			}
			for _, b := range bad {
				p := problem.New(problem.CodeDocInvalid, b.Detail, "Correct the text and propose it again.")
				p.Field = b.Field
				v.Add(p)
			}
		},
		Apply: func(c *core.Cmd, in *api.DocProposeIn, t *proposeT) (*api.DocProposeOut, error) {
			id := clock.NewID(proposal.IDPrefix)
			warnings, err := checkAgent(c, t.d, "doc_proposal", id, ticket.BareText{Field: "reason", Text: in.Body.Reason})
			if err != nil {
				return nil, err
			}
			out, err := writeProposal(c, t.d, id, in)
			if err != nil {
				return nil, err
			}
			if CloseAsks != nil {
				if err := CloseAsks(c, t.d.TicketID, in.Body.Sections); err != nil {
					return nil, err
				}
			}
			out.Warnings = warnings
			return out, nil
		},
	}
}

// sectionsNamed holds the proposal's sections to the ones its text
// changes, so that an approval can tell whether they were saved meanwhile.
func sectionsNamed(in *api.DocProposeIn, current int64, changed []string, v *core.Violations) {
	if len(changed) == 0 {
		p := problem.New(problem.CodeDocInvalid, fmt.Sprintf("The text is %s's version %d unchanged: a proposal changes at least one section.", in.Doc, current),
			"Change a section's text, then propose it.")
		p.Field = "text"
		v.Add(p)
		return
	}
	named := slices.Clone(in.Body.Sections)
	slices.Sort(named)
	named = slices.Compact(named)
	if !slices.Equal(named, changed) {
		p := problem.New(problem.CodeDocInvalid, fmt.Sprintf("The text changes %s, not %s.", strings.Join(changed, ", "), strings.Join(named, ", ")),
			fmt.Sprintf(`Send "sections": ["%s"], each section the text changes.`, strings.Join(changed, `", "`)))
		p.Field = "sections"
		v.Add(p)
	}
}

// changeIDs is the sorted ids of the sections a diff changes.
func changeIDs(changes []SectionChange) []string {
	out := make([]string, 0, len(changes))
	for _, ch := range changes {
		out = append(out, ch.SectionID)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// changedIDs is the ids of the sections that differ between two versions.
func changedIDs(a, b string, as, bs []Section) ([]string, error) {
	changes, bad := Diff(a, b, as, bs)
	if len(bad) > 0 {
		return nil, fmt.Errorf("diff: %v", bad)
	}
	return changeIDs(changes), nil
}

// overlap is the ids in both lists, sorted.
func overlap(a, b []string) []string {
	var out []string
	for _, id := range a {
		if slices.Contains(b, id) && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

// docChanged is 409 doc_changed: the document was saved since the version
// an edit was read from, naming the sections the edit changes that were
// saved meanwhile, if any.
func docChanged(doc string, read, current int64, sections []string) *problem.Problem {
	detail := fmt.Sprintf("%s was saved since version %d, the one this edit was read from; it is at version %d.", doc, read, current)
	if len(sections) > 0 {
		detail = fmt.Sprintf("Sections %s of %s were saved since version %d, the one this edit was read from; it is at version %d.",
			strings.Join(sections, ", "), doc, read, current)
	}
	return problem.New(problem.CodeDocChanged, detail,
		fmt.Sprintf("Read %s's version %d with doc.read, then propose the edit anew with doc.propose.", doc, current))
}

// checkAgent runs the agent checks (R316 E) over an agent's words about a
// document: one that asks a person is recorded in agent_check against the
// object and returned as the answer's warnings (R330), or refused where
// the workspace sets agent_checks: refuse. A person's words are never
// checked, nor is a document's text (R319).
func checkAgent(c *core.Cmd, d *docRow, object, id string, texts ...ticket.BareText) ([]problem.Violation, error) {
	if guardAgentCheck.Off() {
		return nil, nil
	}
	vs, err := ticket.AskWarning(c, d.TicketID, d.Key, texts, "")
	if err != nil {
		return nil, err
	}
	return ticket.AgentChecked(c, vs, object, id, d.TicketID)
}

// proposedPayload is proposal.created's payload as proposal.create
// writes it (internal/proposal's createdPayload): the proposal whole, so
// the replay check rebuilds its row from the event.
type proposedPayload struct {
	Key       string            `json:"key"`
	Number    int64             `json:"number"`
	Operation string            `json:"operation"`
	Params    map[string]string `json:"params"`
	Body      json.RawMessage   `json:"body"`
	BodyHash  string            `json:"body_hash"`
	Reason    string            `json:"reason"`
	State     string            `json:"state"`
	ExpiresAt int64             `json:"expires_at"`
}

// writeProposal stores the proposal of doc.save: the body its approval
// sends (the version read and the text; the reason becomes the version's
// note), hashed as core hashes the approval, and proposal.created. It
// lives proposal.Life, as every proposal does.
func writeProposal(c *core.Cmd, d *docRow, id string, in *api.DocProposeIn) (*api.DocProposeOut, error) {
	read := in.Body.Read
	saveIn := &api.DocSaveIn{WS: c.WSKey, Doc: d.Key, Body: api.DocSaveBody{ExpectedVersion: &read, Text: in.Body.Text}}
	hash, err := core.ProposalHash(saveIn)
	if err != nil {
		return nil, err
	}
	body, err := canon.Marshal(saveIn.ProposalBody())
	if err != nil {
		return nil, err
	}
	params := map[string]string{"doc": d.Key, "ws": c.WSKey}
	paramsJSON, err := canon.Marshal(params)
	if err != nil {
		return nil, err
	}
	var next int64
	if err := c.Q.QueryRowContext(c.Ctx, "UPDATE workspace SET next_proposal_no = next_proposal_no + 1 WHERE id = ? RETURNING next_proposal_no",
		c.WS).Scan(&next); err != nil {
		return nil, err
	}
	number := next - 1
	key := fmt.Sprintf("%s-P%d", c.WSKey, number)
	expires := c.Now + proposal.Life.Milliseconds()
	seq, err := c.Emit(core.EventIn{Type: proposal.EventCreated, ObjectType: proposal.ObjectType, ObjectID: id, VersionAfter: 1,
		Payload: proposedPayload{Key: key, Number: number, Operation: "doc.save", Params: params, Body: body,
			BodyHash: hex.EncodeToString(hash), Reason: in.Body.Reason, State: proposal.StatePending, ExpiresAt: expires}})
	if err != nil {
		return nil, err
	}
	a := c.Actor
	if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO proposal (id, workspace_id, number, operation, params, body, body_hash, reason, state,
		expires_at, proposed_by, proposed_by_kind, proposed_credential, proposed_session_id, proposed_connection_id, created_seq,
		version, created_at, created_by, updated_at, updated_by, move_from, move_roles)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, ?, '', '[]')`,
		id, c.WS, number, "doc.save", string(paramsJSON), string(body), hex.EncodeToString(hash), in.Body.Reason, proposal.StatePending,
		expires, a.ID, a.Kind, a.Cred, a.SessionID, a.ConnectionID, seq, c.Now, a.ID, c.Now, a.ID); err != nil {
		return nil, err
	}
	return &api.DocProposeOut{Proposal: key, Version: 1, EventSeq: seq}, nil
}

// approve is doc.save's approval of an agent's proposed edit, after the
// proposal hook consumed it (c.Proposal): the body is the one proposed,
// so its expected_version is the version the edit was read from. On a
// document saved since, the proposal is applied onto the current version
// and the version names the one it was applied onto, or doc_changed
// answers when the proposal's sections changed (plan, section 4: Races;
// R350); a refusal rolls the approval back, and the proposal stays
// pending. A person's approval with edited (Edit before approving) saves
// the person's text and version read; the hook let it past the body
// check. The version names the proposer as its author, and the approver
// and the proposal; an agent approver's session too, never a person's
// (R330). Its note is the approver's, else the proposal's reason (R201).
func approve(c *core.Cmd, in *api.DocSaveIn) (*api.DocAck, error) {
	ref := c.Proposal()
	if ref == nil {
		return nil, fmt.Errorf("doc.save: an approval of %s that the proposal hook did not consume", in.Body.Proposal)
	}
	t, err := loadTarget(c, in.Doc)
	if err != nil {
		return nil, err
	}
	text, onto := in.Body.Text, int64(0)
	if ev := in.Body.ExpectedVersion; ev == nil || *ev != t.d.Current {
		var err error
		if text, err = approvalMoved(c, in, t); err != nil {
			return nil, err
		}
		onto = t.d.Current
	}
	if err := checkRedacted(c, in, t.cur, text); err != nil {
		return nil, err
	}
	secs, bad := splitFrom(text, t.cur.Sections, t.cur.Text, t.used)
	if len(bad) > 0 {
		return nil, unsplit(bad, text, onto, ref.Key, ref.Proposer)
	}
	_, number, _ := core.SplitProposalKey(ref.Key)
	var reason string
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT reason FROM proposal WHERE workspace_id = ? AND number = ?", ref.WS, number).Scan(&reason); err != nil {
		return nil, err
	}
	nv := newVersion{Text: text, Sections: secs, Note: in.Body.Note, AppliedOnto: onto}
	if nv.Note == "" {
		nv.Note = reason
	}
	if !guardApprovalSession.Off() {
		nv.Author, nv.Approver, nv.Proposal = ref.ProposedBy, c.Actor.ID, ref.Key
		if c.Actor.Kind == core.KindAgent {
			nv.Session = c.Actor.SessionID
		}
	}
	nv.Edited = in.Body.Edited
	return saveVersion(c, t.d, t.cfg, t.cur, nv)
}

// approvalMoved is the text an approval saves when its document moved past
// the version its proposal was read from (R350): the proposal applied onto
// the current version (applyOnto), unless a section it changes, adds next
// to or removes was saved meanwhile, which gets doc_changed. A person's
// approval with edited is the person's text on the version they read: it
// gets doc_changed when a section it changes was saved meanwhile, else
// version_conflict in the document's words (R338).
func approvalMoved(c *core.Cmd, in *api.DocSaveIn, t *target) (string, error) {
	ev := in.Body.ExpectedVersion
	if ev == nil || *ev < 1 || *ev > t.d.Current {
		return "", c.CheckVersion(ev, t.d.Current, docAck{in.Doc, t.d.Current})
	}
	read, err := loadVersion(c.Ctx, c.Q, t.d, *ev)
	if err != nil {
		return "", err
	}
	if secs, bad := splitFrom(in.Body.Text, read.Sections, read.Text, t.used); len(bad) == 0 {
		var text string
		var both []string
		if in.Body.Edited {
			since, err := changedIDs(read.Text, t.cur.Text, read.Sections, t.cur.Sections)
			if err != nil {
				return "", err
			}
			mine, err := changedIDs(read.Text, in.Body.Text, read.Sections, secs)
			if err != nil {
				return "", err
			}
			both = overlap(mine, since)
		} else if text, both, err = approvedOnto(read, t.cur, in.Body.Text, secs); err != nil {
			return "", err
		}
		if len(both) > 0 {
			ref := c.Proposal()
			return "", approvalChanged(in.Doc, *ev, t.d.Current, both, ref.Key, ref.Proposer)
		}
		if !in.Body.Edited {
			return text, nil
		}
	}
	return "", c.CheckVersion(ev, t.d.Current, docAck{in.Doc, t.d.Current})
}

// approvedOnto is the text approving a proposal saves on a document saved
// since read, the version the proposal was read from (R350): its text
// prop, split against read as ps, applied onto cur, the current version,
// with applyOnto; or, with no text, the sections that block it. The
// approval and doc.approval both read it here (R354).
func approvedOnto(read, cur *versionRow, prop string, ps []Section) (string, []string, error) {
	text, both, err := applyOnto(read.Text, prop, cur.Text, read.Sections, ps, cur.Sections)
	if err != nil || len(both) > 0 {
		return "", both, err
	}
	if guardApprovalMerge.Off() {
		return prop, nil, nil
	}
	return text, nil, nil
}

// unsplit is doc_invalid for an approval whose text no longer splits into
// sections, bad's first violation. When text is proposal key applied onto
// version onto (onto above 0) and passes a version's 256 KB or a
// document's 64 sections, the proposal's own text splits and the merged
// one does not: the words say the merged text is over the limit, and the
// fix asks the proposer for a smaller edit (R357). The approval and
// doc.approval both answer it.
func unsplit(bad []problem.Violation, text string, onto int64, key, proposer string) *problem.Problem {
	if onto > 0 {
		var over string
		if n := len(text); n > MaxVersionBytes {
			over = fmt.Sprintf("is %d bytes, over the 256 KB a version holds", n)
		} else if n := len(parse(text)); n > MaxSections {
			over = fmt.Sprintf("has %d sections, over the 64 a document holds", n)
		}
		if over != "" {
			p := problem.New(problem.CodeDocInvalid, fmt.Sprintf("The merged text, %s applied onto version %d, %s.", key, onto, over),
				fmt.Sprintf("Deny %s, and ask %s for a smaller edit against version %d.", key, proposer, onto))
			p.Field = "text"
			return p
		}
	}
	p := problem.New(problem.CodeDocInvalid, bad[0].Detail, "Deny the proposal: its text no longer splits into sections.")
	p.Field = bad[0].Field
	return p
}

// approvalChanged is doc_changed for an approval of proposal key on a
// document saved since version read: the approver does not propose, so it
// denies, and the proposer proposes again, or a person edits.
func approvalChanged(doc string, read, current int64, both []string, key, proposer string) *problem.Problem {
	p := docChanged(doc, read, current, both)
	p.Fix = fmt.Sprintf("Deny %s, and %s proposes again against version %d; or, as a person on the web, edit it before approving on version %d.",
		key, proposer, current, current)
	return p
}
