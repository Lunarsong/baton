package proposal

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"time"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
)

// IDPrefix is a proposal's id prefix.
const IDPrefix = "pr"

// Life is how long a proposal stays open (follow-up plan, section 3).
const Life = 7 * 24 * time.Hour

var (
	guardProposalInert = guard.Declare("proposal_inert",
		"a new proposal is stored as approved, so it reads as in force before any human approves it")
	guardProposedRules = guard.Declare("proposed_rules",
		"a proposal is stored without its operation's own rules over its input (a template version's limits, an allow entry's rule), so it is refused only when a person approves it")
	guardFocusProposeOnly = guard.Declare("focus_propose_only",
		"a focus.change proposal is made without the arcs permission at propose only or above")
)

// mayProposeFocus refuses a focus.change proposal from a caller below the
// arcs permission's propose only level (arcs plan, sections 2 and 4): 403
// arcs_permission_required, needed propose, naming the people at edit.
// Stage 2a has checked a scoped token for arcs_propose (R256), so this
// refuses a person below propose only and an agent with no scope list.
func mayProposeFocus(c *core.Cmd) error {
	var access, arcs string
	if c.Actor.Kind == core.KindHuman {
		err := c.Q.QueryRowContext(c.Ctx, "SELECT access, arcs FROM membership WHERE workspace_id = ? AND actor_id = ?", c.WS, c.Actor.ID).
			Scan(&access, &arcs)
		if err != nil && !store.IsNoRows(err) {
			return err
		}
	}
	if proposesFocus(c.Actor, access, arcs) {
		return nil
	}
	p := problem.New(problem.CodeArcsPermissionRequired,
		fmt.Sprintf("Proposing a focus change in %s needs the arcs permission at propose only; %s does not have it.", c.WSKey, c.Actor.Handle), "").
		With("needed", core.ArcsPropose)
	who := c.WhoCan(core.WhoCanQuery{Workspace: c.WS, Kind: core.KindHuman, Arcs: core.ArcsEdit})
	p.WhoCan = &who
	return c.Refuse(p)
}

// proposesFocus reports whether a caller reaches the arcs permission's
// propose only level: an agent whose token holds arcs_propose, arcs or
// arcs_approve (proposerScope); a person whose membership's level, access
// and arcs, is propose or edit, an admin holding edit.
func proposesFocus(a *core.Actor, access, arcs string) bool {
	if guardFocusProposeOnly.Off() {
		return true
	}
	if a.Kind == core.KindHuman {
		return access == "admin" || arcs == core.ArcsPropose || arcs == core.ArcsEdit
	}
	return proposerScope(focusChange, a.Scopes)
}

var guardWebFocusOnly = guard.Declare("web_proposes_focus_only",
	"a person's web session proposes, or withdraws a proposal of, any operation, not a focus change alone")

// webFocusOnly refuses a person's web session proposing, or withdrawing a
// proposal of, anything but a focus change (R259, arcs B2-G13; R262): 403
// access_required, as stage 1 refuses a web session for an operation that
// does not list it, so every other operation keeps its rules. what names
// the operation refused. The focus change's own checks follow:
// mayProposeFocus, and the proposer's alone withdraws it.
func webFocusOnly(c *core.Cmd, what, op string) error {
	if op == focusChange || c.Actor.Cred != core.CredWebSession || guardWebFocusOnly.Off() {
		return nil
	}
	p := problem.AccessRequired(what+" does not accept a web session.",
		problem.WhoCan{Credential: core.CredSessionToken, Actors: []string{}})
	p.Fix = "Send the session's own token as Authorization: Bearer."
	return c.Refuse(p)
}

// createTarget is what proposal.create's phases share.
type createTarget struct {
	t     *target
	probs []*problem.Problem
}

// createdPayload is proposal.created's payload: the proposal whole, so the
// replay check rebuilds its row from the event. The feed serves only its
// key, operation, state and proposer (R253).
type createdPayload struct {
	Key       string            `json:"key"`
	Number    int64             `json:"number"`
	Operation string            `json:"operation"`
	Params    map[string]string `json:"params"`
	Body      any               `json:"body"`
	BodyHash  string            `json:"body_hash"`
	Reason    string            `json:"reason"`
	State     string            `json:"state"`
	ExpiresAt int64             `json:"expires_at"`
}

// createHandler is proposal.create: a session with the propose scope
// proposes an admin operation in a workspace. It writes the proposal, its
// event and nothing else: no actor, member, connection or config changes
// until a human approves it on the web by sending the operation itself.
func (m *module) createHandler() core.Write[api.ProposalCreateIn, createTarget, api.ProposalCreateOut] {
	return m.creating("body.")
}

// creating is proposal.create's phases, a broken rule of the proposed
// input named under prefix: "body." for proposal.create, whose body holds
// it, and "" for template.propose, whose body is it.
func (m *module) creating(prefix string) core.Write[api.ProposalCreateIn, createTarget, api.ProposalCreateOut] {
	return core.Write[api.ProposalCreateIn, createTarget, api.ProposalCreateOut]{
		Load: func(c *core.Cmd, in *api.ProposalCreateIn) (*createTarget, error) {
			b := &in.Body
			if err := webFocusOnly(c, "proposal.create", b.Operation); err != nil {
				return nil, err
			}
			spec, ok := m.reg.Spec(b.Operation)
			if !ok || !spec.Proposable {
				return nil, problem.NotProposable(fmt.Sprintf("%s is not an operation an agent may propose; these are: %s.", b.Operation, api.ProposableOperations))
			}
			// A document's edit is proposed with doc.propose, which reads
			// the version and sections it changes and checks its reason
			// (design documents, section 2), never through proposal.create.
			if spec.Name == docSave {
				return nil, problem.NotProposable(fmt.Sprintf("A document's edit is proposed with doc.propose (POST /v1/workspaces/%s/docs/{doc}/proposals), not proposal.create.", c.WSKey))
			}
			if spec.Name == focusChange {
				if err := mayProposeFocus(c); err != nil {
					return nil, err
				}
			}
			params := map[string]string{}
			for k, v := range b.Params {
				params[k] = v
			}
			if isWorkspaceOp(spec) {
				if ws, given := params["ws"]; given && ws != c.WSKey {
					p := problem.Validation("params.ws", fmt.Sprintf("The proposal is made in %s, so the operation's workspace is %s, not %s.", c.WSKey, c.WSKey, ws))
					return nil, p
				}
				params["ws"] = c.WSKey
			}
			if field, v := placeholderIn(b); field != "" {
				p := problem.Validation(field, fmt.Sprintf("%s still holds the placeholder %s from the refusal's fix_call.", field, v))
				p.Fix = fmt.Sprintf("Replace %s's placeholder with its value, then send proposal.create again.", field)
				return nil, p
			}
			t, err := decodeTarget(spec, params, b.Body)
			if err != nil {
				return nil, err
			}
			ct := &createTarget{t: t}
			if p := notProposable(t); p != nil {
				ct.probs = append(ct.probs, p)
			}
			if p, err := fillJoin(c, t); err != nil {
				return nil, err
			} else if p != nil {
				ct.probs = append(ct.probs, p)
			}
			if v, versioned := versionOf(t); versioned && v == nil {
				p := problem.Validation("body.expected_version", fmt.Sprintf("A proposal of %s names the version it changes (body.expected_version), so that an approval of an object that has moved since applies nothing.", spec.Name))
				p.Fix = "Read the object and propose again with its version as body.expected_version."
				return nil, p
			}
			p, err := placeTarget(c.Ctx, c.Q, t, c.WS, c.WSKey)
			if err != nil {
				return nil, err
			}
			if p != nil {
				ct.probs = append(ct.probs, p)
			}
			d, err := decodeStored(spec.Name, t.body)
			if err != nil {
				return nil, err
			}
			if p, err = floorProblem(c.Ctx, c.Q, c.Actor.Handle, c.WS, c.WSKey, spec.Name, d, t.params, in.Body.Reason); err != nil {
				return nil, err
			}
			if p != nil {
				ct.probs = append(ct.probs, p)
			}
			if p, err = tooManyWorkspaces(c, spec.Name); err != nil {
				return nil, err
			}
			if p != nil {
				ct.probs = append(ct.probs, p)
			}
			// The operation's own rules over its input, as its approval
			// will run them (R158).
			if check := core.ProposedCheckFor(spec.Name); check != nil && !guardProposedRules.Off() {
				ps, err := check(c, t.in)
				if err != nil {
					return nil, err
				}
				for _, p := range ps {
					ct.probs = append(ct.probs, prefixed(p, prefix, t.params))
				}
			}
			return ct, nil
		},
		Rules: func(c *core.Cmd, in *api.ProposalCreateIn, t *createTarget, v *core.Violations) {
			for _, p := range t.probs {
				v.Add(p)
			}
		},
		Apply: func(c *core.Cmd, in *api.ProposalCreateIn, t *createTarget) (*api.ProposalCreateOut, error) {
			var next int64
			if err := c.Q.QueryRowContext(c.Ctx, "UPDATE workspace SET next_proposal_no = next_proposal_no + 1 WHERE id = ? RETURNING next_proposal_no",
				c.WS).Scan(&next); err != nil {
				return nil, err
			}
			r := &row{ID: clock.NewID(IDPrefix), WS: c.WS, WSKey: c.WSKey, Number: next - 1, Operation: t.t.spec.Name,
				Params: t.t.params, Body: t.t.body, BodyHash: t.t.hashHex(), Reason: in.Body.Reason, State: StatePending,
				ExpiresAt: c.Now + Life.Milliseconds(), ProposedBy: c.Actor.ID, ProposedByKind: c.Actor.Kind,
				ProposedCredential: c.Actor.Cred, ProposedSession: c.Actor.SessionID, ProposedConnection: c.Actor.ConnectionID,
				Version: 1, CreatedAt: c.Now, UpdatedAt: c.Now}
			if guardProposalInert.Off() {
				r.State = StateApproved
			}
			r.ParamsJSON = string(canon.MustMarshal(r.Params))
			// A move's proposal keeps the edge it is made along (R251).
			roles := "[]"
			if mv, ok := t.t.in.(*api.TicketTransitionIn); ok {
				from, rs, err := moveEdge(c.Ctx, c.Q, c.WS, c.WSKey, mv.Key, mv.Body.To)
				if err != nil {
					return nil, err
				}
				r.MoveFrom, r.MoveRoles = from, rs
				if len(rs) > 0 {
					roles = string(canon.MustMarshal(rs))
				}
			}
			body, err := payloadBody(r.Body)
			if err != nil {
				return nil, err
			}
			seq, err := c.Emit(core.EventIn{Type: EventCreated, ObjectType: ObjectType, ObjectID: r.ID, VersionAfter: 1,
				Payload: createdPayload{Key: r.Key(), Number: r.Number, Operation: r.Operation, Params: r.Params, Body: body,
					BodyHash: r.BodyHash, Reason: r.Reason, State: r.State, ExpiresAt: r.ExpiresAt}})
			if err != nil {
				return nil, err
			}
			r.CreatedSeq = seq
			if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO proposal (id, workspace_id, number, operation, params, body, body_hash, reason, state,
				expires_at, proposed_by, proposed_by_kind, proposed_credential, proposed_session_id, proposed_connection_id, created_seq,
				version, created_at, created_by, updated_at, updated_by, move_from, move_roles)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				r.ID, r.WS, r.Number, r.Operation, r.ParamsJSON, r.Body, r.BodyHash, r.Reason, r.State, r.ExpiresAt, r.ProposedBy,
				r.ProposedByKind, r.ProposedCredential, r.ProposedSession, r.ProposedConnection, r.CreatedSeq, r.Version, r.CreatedAt,
				r.ProposedBy, r.UpdatedAt, r.ProposedBy, r.MoveFrom, roles); err != nil {
				return nil, err
			}
			return &api.ProposalCreateOut{Proposal: r.apiRef(), EventSeq: seq}, nil
		},
	}
}

// prefixed is p with its field and its violations' fields named as the
// proposal names them: a path parameter under "params.", the rest under
// prefix.
func prefixed(p *problem.Problem, prefix string, params map[string]string) *problem.Problem {
	if prefix == "" || p == nil {
		return p
	}
	name := func(f string) string {
		if f == "" {
			return f
		}
		if _, ok := params[f]; ok {
			return "params." + f
		}
		return prefix + f
	}
	q := *p
	q.Field = name(q.Field)
	q.Violations = append([]problem.Violation(nil), p.Violations...)
	for i := range q.Violations {
		q.Violations[i].Field = name(q.Violations[i].Field)
	}
	return &q
}

// templateProposeHandler is template.propose (slice 4 plan, section 2;
// appendix A2): proposal.create of template.edit, for the template the
// path names, so a template version has one queue and one approval path.
func (m *module) templateProposeHandler() core.Write[api.TemplateProposeIn, createTarget, api.ProposalCreateOut] {
	h := m.creating("")
	asCreate := func(in *api.TemplateProposeIn) (*api.ProposalCreateIn, error) {
		b := in.Body
		raw, err := json.Marshal(api.TemplateEditBody{TargetKind: b.TargetKind, Target: b.Target, Fields: b.Fields, Sections: b.Sections,
			Activate: b.Activate})
		if err != nil {
			return nil, err
		}
		body := map[string]any{}
		if err := json.Unmarshal(raw, &body); err != nil {
			return nil, err
		}
		return &api.ProposalCreateIn{WS: in.WS, Body: api.ProposalCreateBody{IdempotencyKey: b.IdempotencyKey, Operation: "template.edit",
			Params: map[string]string{"ws": in.WS, "key": in.Key}, Body: body, Reason: b.Reason}}, nil
	}
	return core.Write[api.TemplateProposeIn, createTarget, api.ProposalCreateOut]{
		Load: func(c *core.Cmd, in *api.TemplateProposeIn) (*createTarget, error) {
			pc, err := asCreate(in)
			if err != nil {
				return nil, err
			}
			return h.Load(c, pc)
		},
		Rules: func(c *core.Cmd, in *api.TemplateProposeIn, t *createTarget, v *core.Violations) {
			pc, err := asCreate(in)
			if err != nil {
				return
			}
			h.Rules(c, pc, t, v)
		},
		Apply: func(c *core.Cmd, in *api.TemplateProposeIn, t *createTarget) (*api.ProposalCreateOut, error) {
			pc, err := asCreate(in)
			if err != nil {
				return nil, err
			}
			return h.Apply(c, pc, t)
		},
	}
}

var guardProposalPlaceholder = guard.Declare("proposal_placeholder",
	"proposal.create files a proposal whose reason or body still holds a fix_call's placeholder, so a call sent unfilled is filed")

// placeholderIn names the first value of proposal b that still holds a
// fix_call's placeholder (core.IsPlaceholder, R380), its reason or a string
// of its body as body.<path>, and the value; "" when none does.
func placeholderIn(b *api.ProposalCreateBody) (string, string) {
	if guardProposalPlaceholder.Off() {
		return "", ""
	}
	if core.IsPlaceholder(b.Reason) {
		return "reason", b.Reason
	}
	var walk func(path string, v any) (string, string)
	walk = func(path string, v any) (string, string) {
		switch x := v.(type) {
		case string:
			if core.IsPlaceholder(x) {
				return path, x
			}
		case map[string]any:
			for _, k := range slices.Sorted(maps.Keys(x)) {
				if f, s := walk(path+"."+k, x[k]); f != "" {
					return f, s
				}
			}
		case []any:
			for i, e := range x {
				if f, s := walk(fmt.Sprintf("%s[%d]", path, i), e); f != "" {
					return f, s
				}
			}
		}
		return "", ""
	}
	return walk("body", b.Body)
}
