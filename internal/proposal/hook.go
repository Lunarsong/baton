package proposal

import (
	"bytes"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
)

var (
	guardProposalMismatch = guard.Declare("proposal_mismatch",
		"an approval is applied whatever body it sends, not only the body proposed")
	guardProposalRedacted = guard.Declare("proposal_redacted",
		"an approval sent from a page opened before a redaction writes back the words that the redaction took out of the proposal")
	guardProposalRedactedSaid = guard.Declare("proposal_redacted_said",
		"a pending proposal whose body was redacted reads as one that can be approved, so its approver learns that it can only be denied from a refusal")
	guardProposalRedactedHash = guard.Declare("proposal_redacted_hash",
		"a proposal made with a redaction's marker already in its body, as of a config that holds one, is taken for one redacted since: it reads as redacted and can't be approved")
	guardProposalOnce = guard.Declare("proposal_once",
		"an approval consumes a proposal that is no longer open: approved, denied, withdrawn or expired")
	guardProposalFloor = guard.Declare("proposal_floor",
		"the proposal hook consumes a proposal for an approver who is not a human in a web session, nor, for an operation of the approval table, an agent at the arcs permission's edit and approve")
	guardProposalAttribution = guard.Declare("proposal_attribution",
		"an approval's proposal.approved names neither the proposer nor the approval's own event")
	guardAdminFloorBatch = guard.Declare("admin_floor_batch",
		"an Admin agent, or a person, approves a floor-lowering proposal as a batch's item")
)

// hook is the proposal hook core consumes approvals through
// (core.ProposalHook).
type hook struct{}

// approvedPayload is proposal.approved's payload: the operation, who
// proposed it, and the approval's own event in the operation's stream.
type approvedPayload struct {
	Key        string `json:"key"`
	Operation  string `json:"operation"`
	Proposer   string `json:"proposer,omitempty"`
	ProposedBy string `json:"proposed_by,omitempty"`
	// ResultStream is the operation's stream: a workspace key, or
	// "instance"; ResultSeq its first event there, ResultType that event's
	// type, and Object the object it names (a connection's id).
	ResultStream string `json:"result_stream"`
	ResultSeq    int64  `json:"result_seq,omitempty"`
	ResultType   string `json:"result_type,omitempty"`
	Object       string `json:"object,omitempty"`
	// Stamped says the approval's own events name the proposal and its
	// proposer (ruling R82g), which audit verify then checks; an approval
	// recorded before the fix round has none.
	Stamped bool `json:"stamped,omitempty"`
	// Edited is a person's approval with their own edits (R330).
	Edited bool `json:"edited,omitempty"`
	// AsCoordinator marks an approval a coordinator gave for people
	// (design section 2).
	AsCoordinator bool `json:"as_coordinator,omitempty"`
	// Outcome is an arcs.move approval's: each move's key, what became of
	// it (made, skipped or refused) and a refusal's code. Its detail, and
	// each arc's state, are read through proposal.get.
	Outcome []movedBrief `json:"outcome,omitempty"`
}

// movedBrief is one move of an approved arcs.move, as proposal.approved
// carries it.
type movedBrief struct {
	Key     string `json:"key"`
	Outcome string `json:"outcome"`
	Code    string `json:"code,omitempty"`
}

// Consume is called by core at stage 7 of an approval, under the
// operation's lock, after its floor and access checks; for an instance
// operation core has locked the proposal's workspace too. It refuses a
// proposal the caller cannot see where the key names it, or a move's
// whose stored edge names a role the caller holds none of (422
// invalid_reference), any session of the agent that proposed a
// document's edit (403 own_proposal; R316 D), one no longer open (409
// request_closed), one of another operation or whose hash is not
// bodyHash (422 proposal_mismatch, recorded in the security-event
// stream; a person's doc.save with edited excepted, and an agent's
// refused), and otherwise marks it approved.
func (hook) Consume(c *core.Cmd, spec *registry.Spec, key string, bodyHash []byte) (*core.ProposalRef, error) {
	web := c.Actor.Kind == core.KindHuman && c.Actor.Cred == core.CredWebSession
	// A coordinator approves the five operations' proposals while the
	// proposals power is on (coordinatorApproves); an agent the table
	// admits approves as itself, unmarked.
	coord := false
	if !web && !agentApproves(spec, c.Actor) {
		ok, err := coordinatorApproves(c, spec)
		if err != nil {
			return nil, err
		}
		coord = ok
	}
	if !guardProposalFloor.Off() && !web && !agentApproves(spec, c.Actor) && !coord {
		p := floorRefusal(c, spec, key)
		// A move's proposal names the holders of a role the edge it was
		// made along names (R251), and an arc's move that needs the arcs
		// permission at edit only people at edit (BAT-141): whoCanApprove.
		if c.WS != 0 && spec.Name != focusChange {
			r, err := byKey(c.Ctx, c.Q, c.WS, c.WSKey, key)
			if err != nil {
				return nil, err
			}
			// The agent that proposed a document's edit hears that it is
			// its own, whatever its level (R316 D).
			if r != nil && r.Operation == spec.Name && refusesOwn(r, c.Actor.ID) {
				return nil, c.Refuse(ownProposal(c, r))
			}
			if r != nil && r.Operation == spec.Name && (len(r.MoveRoles) > 0 || r.Operation == "ticket.transition") {
				who := whoCanApprove(c, r)
				p.WhoCan = &who
			}
		}
		return nil, c.Refuse(p)
	}
	wsKey, number, ok := core.SplitProposalKey(key)
	missing := func() error {
		p := problem.InvalidReference(fmt.Sprintf("%s names no proposal of %s that you can approve.", key, spec.Name),
			"Name a pending proposal proposal.list (GET /v1/proposals) lists, and send its body as proposed.")
		p.Field = "proposal"
		return p
	}
	if !ok {
		return nil, missing()
	}
	var ws int64
	if c.WS != 0 {
		// A workspace operation's proposal lives in its own workspace.
		if wsKey != c.WSKey {
			return nil, missing()
		}
		ws = c.WS
	} else {
		id, err := core.WorkspaceID(c.Ctx, c.Q, wsKey)
		if store.IsNoRows(err) {
			return nil, missing()
		}
		if err != nil {
			return nil, err
		}
		if !c.Locked(id) {
			return nil, fmt.Errorf("%s: approval of %s without the lock of workspace %s", spec.Name, key, wsKey)
		}
		ws = id
	}
	// The approver must see the proposal's workspace: a member of it, or
	// an operator for an instance operation.
	access, err := accessIn(c.Ctx, c.Q, ws, c.Actor.ID)
	if err != nil {
		return nil, err
	}
	if access == "" && !(c.WS == 0 && c.Actor.Operator) {
		return nil, missing()
	}
	r, err := byNumber(c.Ctx, c.Q, ws, number)
	if err != nil {
		return nil, err
	}
	if r == nil {
		return nil, missing()
	}
	// A move's proposal is approved only by a holder of a role the edge it
	// was made along names, as it is read only by one (R251, R253): the
	// stored edge, never the ticket's edge now.
	if r.Operation == "ticket.transition" {
		ok, err := mayMakeMove(c.Ctx, c.Q, r, c.Actor.ID)
		if err != nil {
			return nil, err
		}
		// A coordinator holding none of them passes under pass_roles.
		if !ok && coord {
			if ok, err = coordinatorPassesRoles(c, r); err != nil {
				return nil, err
			}
		}
		if !ok {
			return nil, missing()
		}
	}
	if r.Operation != spec.Name {
		return nil, c.Refuse(problem.ProposalMismatch(fmt.Sprintf("%s proposes %s, not %s.", key, r.Operation, spec.Name), key))
	}
	// No session of the agent that proposed a document's edit approves it
	// (BAT-D52, R316 D): every one of them is its actor.
	if coord {
		if err := coordinatorActs(c, r); err != nil {
			return nil, err
		}
	} else if refusesOwn(r, c.Actor.ID) {
		return nil, c.Refuse(ownProposal(c, r))
	}
	if !r.open(c.Now) && !guardProposalOnce.Off() {
		return nil, closed(r, c.Now)
	}
	// A proposal outlives no proposer (finding r-09): once its proposer is
	// disabled, has left the workspace or holds no live connection that may
	// propose it, it is closed to approval; a human denies it.
	gone, err := proposerGone(c.Ctx, c.Q, r, c.Now)
	if err != nil {
		return nil, err
	}
	if gone {
		return nil, problem.RequestClosed(fmt.Sprintf("%s's proposer is disabled, no longer a member of %s, or holds no live connection that may propose it, so it can no longer be approved; deny it.",
			key, wsKey), "proposer_gone")
	}
	if p, err := notNamedAdmin(c, r); err != nil {
		return nil, err
	} else if p != nil {
		return nil, c.Refuse(p)
	}
	if p, err := notAsShown(c, r); err != nil {
		return nil, err
	} else if p != nil {
		return nil, p
	}
	// The path names the target (an item, a connection), so an approval
	// sent to another one is refused naming each parameter that differs.
	if names := differing(r.Params, c.ApprovalParams()); len(names) > 0 && !guardProposalMismatch.Off() {
		p := problem.ProposalMismatch(fmt.Sprintf("%s proposes %s with %s, not %s: send it to the path proposal.get (GET /v1/proposals/%s) shows.",
			key, spec.Name, paramWords(r.Params, names), paramWords(c.ApprovalParams(), names), key), key)
		p.Field = "params." + names[0]
		return nil, c.Refuse(p)
	}
	var edited bool
	// A redaction made some of its body the marker: no request is the
	// operation it proposed any more. That one sent from a page opened
	// before would write the words back.
	redacted, err := redactedSince(r)
	if err != nil {
		return nil, err
	}
	if redacted {
		p := problem.ProposalMismatch(fmt.Sprintf("%s's text was redacted after it was proposed, so it can no longer be approved.", key), key)
		p.Fix = fmt.Sprintf("Deny %s; its proposer can propose it again without the redacted words.", key)
		return nil, c.Refuse(p)
	}
	if hex.EncodeToString(bodyHash) != r.BodyHash && !guardProposalMismatch.Off() {
		// A person's edit of a document's proposed edit (Edit before
		// approving; design-docs plan, ruling 10; R330) is the one body
		// that need not be the one proposed. An agent's approval is exact.
		if edited, err = editedSave(r, bodyHash); err != nil {
			return nil, err
		}
		if !edited {
			return nil, c.Refuse(problem.ProposalMismatch(fmt.Sprintf("The request is not the operation %s proposes: send its body exactly as proposal.get (GET /v1/proposals/%s) shows it, with the same path.", key, key), key))
		}
		if c.Actor.Kind != core.KindHuman || c.Actor.Cred != core.CredWebSession {
			return nil, c.Refuse(problem.ProposalMismatch(fmt.Sprintf("Only a person on the web edits %s before approving it: an agent's approval sends the body exactly as proposal.get (GET /v1/proposals/%s) shows it, without edited.", key, key), key))
		}
	}
	// What no agent may propose, checked again against what is in force
	// now: a proposal made before these rules, or a config that moved
	// since, is refused rather than applied (rulings R82a, R82b).
	proposer, err := handleOf(c.Ctx, c.Q, r.ProposedBy)
	if err != nil {
		return nil, err
	}
	d, err := decodeStored(r.Operation, r.Body)
	if err != nil {
		return nil, err
	}
	// A lowering of the floor is approved one at a time, by a person or an
	// agent holding Admin, never as an item of a batch (R444; BAT-D48 B).
	// No batch takes config.change today (TestFloorLoweringNeverBatched),
	// so this holds the rule should one ever be declared
	// (TestFloorLoweringBatchRefused declares one).
	if c.Batch != nil && !guardAdminFloorBatch.Off() {
		lowers, err := lowered(c.Ctx, c.Q, r)
		if err != nil {
			return nil, err
		}
		if len(lowers) > 0 {
			p := problem.Validation("proposal", fmt.Sprintf("%s lowers the human-only floor, which is approved one at a time, never in a batch.", key))
			p.Fix = fmt.Sprintf("Approve %s alone, with %s.", key, spec.Name)
			return nil, c.Refuse(p)
		}
	}
	// A config proposal made against a config that has moved since hears so
	// from the version check that follows (409), not from a floor check that
	// would read the moves since as changes of its own (R444).
	moved := false
	if d.config != nil {
		if moved, err = stale(c.Ctx, c.Q, r); err != nil {
			return nil, err
		}
	}
	var p *problem.Problem
	if !moved {
		p, err = floorProblem(c.Ctx, c.Q, proposer, ws, wsKey, r.Operation, d, r.Params, r.Reason)
	}
	if err != nil {
		return nil, err
	}
	if p != nil {
		return nil, c.Refuse(p)
	}
	res, err := c.Q.ExecContext(c.Ctx, `UPDATE proposal SET state = ?, decided_by = ?, decided_at = ?, version = version + 1, updated_at = ?, updated_by = ?
		WHERE id = ?`, StateApproved, c.Actor.ID, c.Now, c.Now, c.Actor.ID, r.ID)
	if err := oneRow(res, err, key); err != nil {
		return nil, err
	}
	return &core.ProposalRef{Key: key, Proposer: proposer, ProposedBy: r.ProposedBy, Connection: r.ProposedConnection, WS: ws, Edited: edited}, nil
}

// redactedSince reports whether a redaction changed r's body: it holds a
// marker and is no longer what its hash was made of. One that was proposed with
// a marker in it, as of a config that holds one, still is.
func redactedSince(r *row) (bool, error) {
	if !strings.Contains(r.Body, `"redacted by `) || guardProposalRedacted.Off() {
		return false, nil
	}
	h, err := storedHash(r)
	return hex.EncodeToString(h) != r.BodyHash || guardProposalRedactedHash.Off(), err
}

// saysRedacted is redactedSince as a pending proposal's row and view say it, so
// that its approver reads that it can only be denied before sending anything.
func saysRedacted(r *row) (bool, error) {
	if guardProposalRedactedSaid.Off() {
		return false, nil
	}
	return redactedSince(r)
}

// storedHash is core.ProposalHash of the operation as it is stored.
func storedHash(r *row) ([]byte, error) {
	d := json.NewDecoder(strings.NewReader(r.Body))
	d.UseNumber()
	var body any
	if err := d.Decode(&body); err != nil {
		return nil, fmt.Errorf("proposal %s: %w", r.ID, err)
	}
	return core.StoredProposalHash(r.Params, body)
}

// editedSave reports whether bodyHash is a doc.save approval of r sent
// with edited, which api.DocSaveIn.ProposalBody hashes as edited alone.
func editedSave(r *row, bodyHash []byte) (bool, error) {
	if r.Operation != docSave {
		return false, nil
	}
	h, err := core.ProposalHash(&api.DocSaveIn{WS: r.Params["ws"], Doc: r.Params["doc"], Body: api.DocSaveBody{Edited: true}})
	if err != nil {
		return false, err
	}
	return bytes.Equal(h, bodyHash), nil
}

// Approved records the approval after the operation's Apply, in the same
// command: proposal.approved in the proposal's workspace, naming the
// proposer and the operation's first event, and the proposal's
// result_seq.
func (hook) Approved(c *core.Cmd, p *core.ProposalRef) error {
	_, number, ok := core.SplitProposalKey(p.Key)
	if !ok {
		return fmt.Errorf("approved proposal %s has no number", p.Key)
	}
	r, err := byNumber(c.Ctx, c.Q, p.WS, number)
	if err != nil {
		return err
	}
	if r == nil {
		return fmt.Errorf("approved proposal %s is gone", p.Key)
	}
	// The operation's own events are those after its stream's head as the
	// command found it: core writes the head at commit.
	stream, streamName := c.WS, c.WSKey
	headTable, headID := "workspace", c.WS
	if c.WS == 0 {
		stream, streamName, headTable, headID = store.InstanceStream, "instance", "instance", 1
	}
	var head int64
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT event_seq FROM "+headTable+" WHERE id = ?", headID).Scan(&head); err != nil {
		return err
	}
	pl := approvedPayload{Key: p.Key, Operation: r.Operation, ResultStream: streamName, Stamped: true, Edited: p.Edited, AsCoordinator: c.ActedForPeople()}
	outcome := ""
	if p.Outcome != nil {
		b, err := json.Marshal(p.Outcome)
		if err != nil {
			return err
		}
		outcome = string(b)
	}
	if moves, ok := p.Outcome.([]api.ArcMoveOutcome); ok {
		for _, m := range moves {
			pl.Outcome = append(pl.Outcome, movedBrief{Key: m.Key, Outcome: m.Outcome, Code: m.Code})
		}
	}
	if !guardProposalAttribution.Off() {
		pl.Proposer, pl.ProposedBy = p.Proposer, r.ProposedBy
		var seq sql.NullInt64
		var typ, object sql.NullString
		err := c.Q.QueryRowContext(c.Ctx, `SELECT seq, type, object_id FROM event WHERE workspace_id = ? AND seq > ? AND type <> ?
			ORDER BY seq LIMIT 1`, stream, head, EventApproved).Scan(&seq, &typ, &object)
		if err != nil && !store.IsNoRows(err) {
			return err
		}
		pl.ResultSeq, pl.ResultType, pl.Object = seq.Int64, typ.String, object.String
	}
	if _, err := c.Emit(core.EventIn{Stream: p.WS, Type: EventApproved, ObjectType: ObjectType, ObjectID: r.ID, VersionAfter: r.Version,
		Payload: pl, Audience: proposerAudience(r)}); err != nil {
		return err
	}
	var result any
	if pl.ResultSeq > 0 {
		result = pl.ResultSeq
	}
	res, err := c.Q.ExecContext(c.Ctx, "UPDATE proposal SET result_seq = ?, outcome = ? WHERE id = ?", result, outcome, r.ID)
	return oneRow(res, err, p.Key)
}

// focusChange is the focus's change, the approval table's first row.
const focusChange = "focus.change"

// floorRefusal refuses an approver the floor keeps out: 403 human_only,
// naming the admins on the web (for item.update, ticket.transition and
// doc.save, the admins and members: approverAccess). For an operation of
// the approval table, an agent gets 403 arcs_permission_required (needed:
// approve), the level it lacks; focus.change names the people at the arcs
// permission's edit level.
func floorRefusal(c *core.Cmd, spec *registry.Spec, key string) *problem.Problem {
	if _, ok := Rule(spec.Name); !ok {
		wq := core.WhoCanQuery{Workspace: c.WS, Kind: core.KindHuman, Credential: core.CredWebSession, Access: approverAccess(spec.Name)}
		if spec.Name == arcsMove {
			wq = core.WhoCanQuery{Workspace: c.WS, Kind: core.KindHuman, Credential: core.CredWebSession, Arcs: core.ArcsEdit}
		}
		who := c.WhoCan(wq)
		return problem.HumanOnly(fmt.Sprintf("Approving %s is human-only: a person sends %s on the web; %s.", key, spec.Name, c.Actor.Describe()), who)
	}
	people := "a person with write on the web"
	wq := core.WhoCanQuery{Workspace: c.WS, Kind: core.KindHuman, Credential: core.CredWebSession, Access: approverAccess(spec.Name)}
	if spec.Name == focusChange {
		people = "a person at the arcs permission's edit level on the web"
		wq = core.WhoCanQuery{Workspace: c.WS, Kind: core.KindHuman, Credential: core.CredWebSession, Arcs: core.ArcsEdit}
	}
	who := c.WhoCan(wq)
	if c.Actor.Kind == core.KindAgent {
		p := problem.New(problem.CodeArcsPermissionRequired,
			fmt.Sprintf("Approving %s needs the arcs permission at edit and approve; %s does not have it.", key, c.Actor.Describe()), "").
			With("needed", "approve")
		p.WhoCan = &who
		return p
	}
	return problem.HumanOnly(fmt.Sprintf("Approving %s takes %s, or an agent at edit and approve; %s.",
		key, people, c.Actor.Describe()), who)
}

// closed is 409 request_closed for a proposal no longer open.
func closed(r *row, now int64) *problem.Problem {
	st := r.state(now)
	return problem.RequestClosed(fmt.Sprintf("%s is %s: it can no longer be approved, denied or withdrawn.", r.Key(), st), st)
}

// oneRow checks that a conditional update changed exactly one row; under
// the lock any other count is a bug.
func oneRow(res sql.Result, err error, what string) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("proposal %s: %d rows changed, want 1", what, n)
	}
	return nil
}

// differing names, sorted, each path parameter whose value in the
// approval is not the proposal's, one missing from either side included.
func differing(stored, sent map[string]string) []string {
	var names []string
	for n, v := range stored {
		if w, ok := sent[n]; !ok || w != v {
			names = append(names, n)
		}
	}
	for n := range sent {
		if _, ok := stored[n]; !ok {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	return names
}

// paramWords says the named parameters' values: "id i_01…", "handle
// impl-1 and id c_01…", "no id" for one that is missing.
func paramWords(params map[string]string, names []string) string {
	words := make([]string, len(names))
	for i, n := range names {
		if v, ok := params[n]; ok {
			words[i] = n + " " + v
		} else {
			words[i] = "no " + n
		}
	}
	return strings.Join(words, " and ")
}
