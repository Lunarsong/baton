package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"baton/internal/clock"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
)

var (
	guardRowVersion      = guard.Declare("row_version", "CheckVersion accepts any expected_version")
	guardVersionRequired = guard.Declare("version_required", "an update without expected_version is applied to the current version")
	guardConflictFit     = guard.Declare("conflict_fit", "a version conflict lists its events since whatever the refusal's size")
	guardWhoCanOperators = guard.Declare("whocan_operators", "who_can names the operators to any caller, a token included, not only to a human in a web session")
	guardWhoCanAdmins    = guard.Declare("whocan_operator_admins", "who_can names to an operator outside a workspace every member who passes the rule, not only its admins")
	guardYoursSession    = guard.Declare("yours_session", "a version conflict marks yours every event of the caller's actor, whichever session or connection made it")
)

// Cmd is one write command under the lock, as its phases see it. A read's
// credential recheck gets a Cmd too, with Tx nil and Q the reader pool.
type Cmd struct {
	// Ctx is the command's context: detached from the caller's and bounded
	// by the write time-out. Every statement runs on it.
	Ctx  context.Context
	Spec *registry.Spec
	// Actor is who runs the command.
	Actor *Actor
	// Now is the command's time, read after the lock (UTC milliseconds). It
	// moves forward if LockWorkspaces locks a stream whose last event is
	// later.
	Now int64
	// Tx is the write transaction; Q is what queries go through: Tx for a
	// write, the reader pool for a read's recheck.
	Tx *store.Tx
	Q  store.Queryer
	// WS is the spec's stream: 0 for the instance, else the workspace id;
	// WSKey is that workspace's key.
	WS    int64
	WSKey string
	// Key is the request's idempotency key, or "".
	Key string
	// Cred is the credential input the command was identified by: its
	// client address (address binding, throttles) and origin headers. It
	// is empty for a system write (ExecuteAs).
	Cred CredentialInput
	// Prepared is what the handler's Prepare phase returned before the
	// lock, or nil.
	Prepared any
	// Batch is set when the command runs as a batch's item (ruling R45):
	// the batch's idempotency key and the item's index, which a handler
	// may record (a decision answer's batch). Key is then the item's own.
	Batch *BatchItem

	e      *Engine
	w      *wtx
	target struct{ objectType, objectID, name string }
	keyed  int64    // the seq of the event that carries the key, once emitted
	scope  *scope   // the spec's workspace as stage 2a found it, for the recheck under the lock
	at     *attempt // the call, for the security-event stream; nil in a read's recheck
	// proposal is the proposal an approval consumed at stage 7, or nil
	// (follow-up plan, section 2); proposalWS is the workspace an
	// instance operation's approval names, which the command locks in
	// order with Load's (LockWorkspaces), or right after Load.
	proposal   *ProposalRef
	proposalWS int64
	// workspaceGrant is the grant the command makes a workspace under
	// (UnderWorkspaceGrant), or "".
	workspaceGrant string
	// approvalParams are the path parameters of the approval stage 7
	// hands the proposal hook.
	approvalParams map[string]string
	// forPeople is set when a site opened the act for people under the
	// coordinators setting (ActsForPeople).
	forPeople bool
	// over are the types of the events that record a save over a
	// redaction's marker (CheckRedacted).
	over []string
	// first is the seq of the command's first event in its workspace's
	// stream, once emitted: the command's number there (stampCommand).
	first int64
}

// ApprovalParams are the path parameters of the approval the proposal hook
// is consuming, by name, as proposal.create stores a proposal's params;
// nil outside an approval.
func (c *Cmd) ApprovalParams() map[string]string { return c.approvalParams }

// Engine returns the engine running the command.
func (c *Cmd) Engine() *Engine { return c.e }

// Pre is what a write's Prepare phase sees, before the lock: the identified
// caller, its credential input and the reader pool. Now is the clock's time
// as Prepare starts, or as its body has arrived (Received), not the
// command's, which is read after the lock.
type Pre struct {
	Ctx   context.Context
	Spec  *registry.Spec
	Actor *Actor
	Cred  CredentialInput
	// Q is the reader pool, or the write transaction when a test build
	// runs Prepare under the lock (guard prepare_unlocked off).
	Q   store.Queryer
	Now int64
	// WS is the spec's stream: 0 for the instance, else the workspace id.
	WS int64
	at *attempt
	// afresh starts the write's time-out again and gives Ctx and Now their
	// new values; nil once it has, and where Prepare runs under the lock.
	afresh func()
}

// Received says the request's body has arrived whole, so that the write's
// time-out (Config.WriteTimeout) bounds the server's own work and not a
// slow link: it starts then. A Prepare phase that streams a multipart body
// calls it once its bytes are staged, holding nothing another write waits
// for; how long the body may take is the HTTP layer's to bound
// (httpapi.UploadTimeout). Ctx is a new context from there on, the one
// before it ended, and Now is read again. A second call does nothing, and
// nor does one of an operation whose body is JSON, which arrived before the
// write began.
func (p *Pre) Received() {
	if p.afresh == nil || guardAfterBody.Off() || p.Spec.Raw != registry.RawMultipart && p.Spec.Raw != registry.RawJSONOrMultipart {
		return
	}
	afresh := p.afresh
	p.afresh = nil
	afresh()
}

// Refuse marks p as a security refusal the Prepare phase made, which core
// records if the call ends with it, and returns it.
func (p *Pre) Refuse(r *problem.Problem) *problem.Problem { return p.at.refuse(r) }

// NeedScope is Cmd.NeedScope for the Prepare phase: a part of the command
// whose bytes that phase stores needs its scope before the first of them.
// It returns the refusal, for its caller to add a way out to, or nil.
func (p *Pre) NeedScope(what string, need registry.Scope) *problem.Problem {
	if r := scopeRefusal(p.Ctx, p.Q, p.Actor, what, need); r != nil {
		return p.Refuse(r)
	}
	return nil
}

// Refuse marks r as a refusal the command's handler made, which core
// records in the security-event stream if the call ends with it and its
// code is one the stream records (appendix A3: human_only,
// human_only_decision, not_addressee, self_answer and the rest), and
// returns it.
func (c *Cmd) Refuse(r *problem.Problem) *problem.Problem { return c.at.refuse(r) }

// SetTarget names the object the command changes, so that a version
// conflict can list the events since the version sent. Load calls it.
// name, when given, is how a refusal names the object to the caller (a
// ticket's key, "PA-7"); without it the refusal names the type and id.
func (c *Cmd) SetTarget(objectType, objectID string, name ...string) {
	c.target.objectType, c.target.objectID, c.target.name = objectType, objectID, ""
	if len(name) > 0 {
		c.target.name = name[0]
	}
}

// Locked reports whether the command holds a stream's lock (0 is the
// instance stream).
func (c *Cmd) Locked(stream int64) bool {
	if c.w == nil {
		return false
	}
	_, ok := c.w.streams[stream]
	return ok
}

// LockWorkspaces locks more workspaces, after the spec's stream, in
// ascending id order and inside the same lock budget, as a command that
// writes to several streams must (setup.complete, workspace.create,
// person.update, agent.update, connection.revoke, token.revoke,
// me.password_change). It is called from Load. Locking a workspace below
// one already held breaks the lock order and fails as a bug.
func (c *Cmd) LockWorkspaces(ids []int64) error {
	if c.w == nil {
		return errors.New("LockWorkspaces outside a write")
	}
	if c.proposalWS > 0 && !c.Locked(c.proposalWS) && !slices.Contains(ids, c.proposalWS) {
		ids = append(append([]int64(nil), ids...), c.proposalWS)
	}
	if err := c.w.lockWorkspaces(ids); err != nil {
		return err
	}
	c.Now = c.w.now
	return nil
}

// Emit appends an event to a locked stream and returns its sequence number.
// The command's idempotency key is recorded on its first event in the
// spec's stream. An event for a stream the command has not locked is a bug:
// it fails the command as an internal error, which every test fails on.
func (c *Cmd) Emit(in EventIn) (int64, error) {
	if c.w == nil {
		return 0, errors.New("Emit outside a write")
	}
	stream := in.Stream
	switch {
	case stream == 0:
		stream = c.WS
	case stream == Instance:
		stream = store.InstanceStream
	}
	a := in.Actor
	if a == nil {
		a = c.Actor
	}
	// Every event of an approval names its proposal and proposer (ruling
	// R82g), so a change an agent wrote never reads as the approver's
	// alone.
	if c.proposal != nil && !guardProposalStamp.Off() {
		p, err := stampProposal(in.Payload, c.proposal)
		if err != nil {
			return 0, fmt.Errorf("%s: event %s: %w", c.Spec.Name, in.Type, err)
		}
		in.Payload = p
	}
	if c.workspaceGrant != "" {
		p, err := stamp(in.Payload, map[string]any{"workspace_grant": c.workspaceGrant})
		if err != nil {
			return 0, fmt.Errorf("%s: event %s: %w", c.Spec.Name, in.Type, err)
		}
		in.Payload = p
	}
	if stream == c.WS && slices.Contains(c.over, in.Type) {
		p, err := stampOver(in.Payload)
		if err != nil {
			return 0, fmt.Errorf("%s: event %s: %w", c.Spec.Name, in.Type, err)
		}
		in.Payload = p
	}
	if c.first != 0 && stream == c.WS && c.ActedForPeople() {
		p, err := stampCommand(in.Payload, c.first)
		if err != nil {
			return 0, fmt.Errorf("%s: event %s: %w", c.Spec.Name, in.Type, err)
		}
		in.Payload = p
	}
	key := ""
	if c.Key != "" && c.keyed == 0 && stream == c.WS {
		key = c.Key
	}
	seq, err := c.w.appendEvent(stream, a, in, key)
	if err != nil {
		return 0, err
	}
	if c.first == 0 && stream == c.WS {
		c.first = seq
	}
	if in.Audience, err = c.audience(stream, &in); err != nil {
		return 0, err
	}
	if err := c.w.addressEvent(stream, seq, in); err != nil {
		return 0, err
	}
	if key != "" {
		c.keyed = seq
	}
	return seq, nil
}

// Address adds parties to the audience of the event at seq, one this
// command emitted in its workspace, for a writer that knows whom the event
// concerns only once the command has written what follows it. A party the
// event names already is kept once.
func (c *Cmd) Address(seq int64, parties []string) error {
	if c.w == nil {
		return errors.New("Address outside a write")
	}
	if c.first == 0 || seq < c.first {
		return fmt.Errorf("%s: Address of event %d, which this command did not emit", c.Spec.Name, seq)
	}
	return c.w.addParties(c.WS, seq, "", parties)
}

// RequireHuman refuses with 403 human_only unless the actor is a human in a
// web session, the only credential that passes the human-only floor (I14).
// rule says what is human-only ("Moving PA-7 to wont-fix"). roles, when
// the rule also needs one of them (an edge's allowed_roles), narrow who_can
// to the humans who hold one; the caller checks them with RequireRole after
// this passes. A refusal the command ends with is recorded in the
// security-event stream by core.
func (c *Cmd) RequireHuman(rule string, roles ...string) error {
	return c.RequireHumanOr(rule, Way{}, roles...)
}

// RequireHumanOr is RequireHuman whose refusal leads with or, when its fix
// is not "": the way left to the caller, such as an agent's proposal of a
// human-only move (BAT-42, BAT-155; ProposeWay), with its call. The
// refusal is fitted to RefusalBudget with it: the roles first, then the
// call's proposed body.
func (c *Cmd) RequireHumanOr(rule string, or Way, roles ...string) error {
	if c.Actor.Cred == CredWebSession && c.Actor.Kind == KindHuman {
		return nil
	}
	who := c.WhoCan(WhoCanQuery{Workspace: c.WS, Kind: KindHuman, Credential: CredWebSession, Access: []string{"admin", "member"},
		Roles: roles})
	detail := rule + " is human-only"
	if c.WSKey != "" {
		detail += " in " + c.WSKey
	}
	p := problem.HumanOnly(detail+"; "+c.Actor.Describe()+".", who)
	if or.Fix != "" {
		p.Fix, p.FixCall = or.Fix, or.Call
	}
	if guardRoleFit.Off() {
		return c.at.refuse(p)
	}
	// An edge allows up to 20 roles of 40 characters (workflow's
	// MaxAllowedRoles), which who_can lists beside its actors: cut them to what fits, counted
	// (appendix C2; slice 1 ruling R14; finding budgets-02).
	nw := len(who.Roles)
	for refusalSize(p) > RefusalBudget && nw > 1 {
		nw--
		w := who
		w.Roles = who.Roles[:nw]
		call := p.FixCall
		p = problem.HumanOnly(p.Detail, w)
		if or.Fix != "" {
			p.Fix, p.FixCall = or.Fix, call
		}
		p.Fix += " " + c.rolesWhere(false)
		p = p.With("omitted", map[string]int{"who_can_roles": len(who.Roles) - nw})
	}
	fitProposal(p)
	return c.at.refuse(p)
}

var guardRoleFit = guard.Declare("role_fit",
	"a role_not_held or human_only refusal lists every role needed and held, past the 1.5 KB refusal envelope")

// rolesWhere names where the lists a role refusal cut are whole: the
// config's transitions, which name each move's allowed_roles, and, with
// held, the caller's membership, which names every role label it holds.
func (c *Cmd) rolesWhere(held bool) string {
	s := fmt.Sprintf("config.get (GET /v1/workspaces/%s/config) lists every move's allowed_roles", c.WSKey)
	if held {
		s += fmt.Sprintf(", and member.get (GET /v1/workspaces/%s/members/%s) the role labels %s holds", c.WSKey, c.Actor.Handle, c.Actor.Handle)
	}
	return s + "."
}

// RequireRole refuses with 403 role_not_held unless the actor acts with one
// of roles in the spec's workspace: an agent with its acting role, a human
// with any of its labels. No roles means anyone. A refusal the command ends
// with is recorded in the security-event stream by core.
func (c *Cmd) RequireRole(roles []string) error {
	if len(roles) == 0 || c.Actor.IsSystem() {
		return nil
	}
	held, err := c.e.heldRoles(c.Ctx, c.Q, c.Actor, c.WS)
	if err != nil {
		return err
	}
	for _, r := range roles {
		for _, h := range held {
			if r == h {
				return nil
			}
		}
	}
	who := c.WhoCan(WhoCanQuery{Workspace: c.WS, Roles: roles})
	return c.at.refuse(c.roleNotHeld(roles, held, who))
}

// roleNotHeld is RequireRole's refusal, fitted to RefusalBudget (appendix
// C2; slice 1 ruling R14; finding budgets-02): an edge allows up to 20
// roles and a human holds up to 20 labels, each of 40 characters, which
// the detail and who_can would list past the envelope. Until it fits, the
// longest of the three lists (the roles needed and the roles held, in the
// detail, and who_can's roles) loses its last entry, each keeping at least
// one; the detail counts what it cut, omitted counts who_can's, and the fix
// names config.get and member.get, which list them whole.
func (c *Cmd) roleNotHeld(roles, held []string, who problem.WhoCan) *problem.Problem {
	nr, nh, nw := len(roles), len(held), len(who.Roles)
	build := func() *problem.Problem {
		need := strings.Join(roles[:nr], " or ")
		if n := len(roles) - nr; n > 0 {
			need += fmt.Sprintf(" or one of %d more", n)
		}
		acts := "no role"
		if len(held) > 0 {
			acts = strings.Join(held[:nh], ", ")
			if n := len(held) - nh; n > 0 {
				acts += fmt.Sprintf(" and %d more", n)
			}
		}
		w := who
		w.Roles = who.Roles[:nw]
		p := problem.RoleNotHeld(fmt.Sprintf("This needs the role %s in %s; %s acts with %s.", need, c.WSKey, c.Actor.Handle, acts), w)
		if nr < len(roles) || nh < len(held) || nw < len(who.Roles) {
			p.Fix += " " + c.rolesWhere(true)
		}
		if n := len(who.Roles) - nw; n > 0 {
			p = p.With("omitted", map[string]int{"who_can_roles": n})
		}
		return p
	}
	p := build()
	for !guardRoleFit.Off() && refusalSize(p) > RefusalBudget {
		switch {
		case nw > 1 && nw >= nr && nw >= nh:
			nw--
		case nr > 1 && nr >= nh:
			nr--
		case nh > 1:
			nh--
		case nr > 1:
			nr--
		case nw > 1:
			nw--
		default:
			return p
		}
		p = build()
	}
	return p
}

// MaxEventsSince is how many events a version conflict lists.
const MaxEventsSince = 10

// RefusalBudget is a refusal envelope's budget in bytes (appendix C2): 1.5
// KB, excluding current, which carries the object's compact form.
const RefusalBudget = 1536

// CheckVersion compares the version the caller sent with the current one
// (stage 9). A missing version gets 428 version_required; a stale one gets
// 409 version_conflict with current, in compact form, and up to 10 events on
// the target since the version sent, each naming its actor and marked yours
// where the caller's own session made it (design 4.3; appendix F6: "the
// caller's own earlier request"). Another session of the same actor,
// such as the same agent on another connection, is not the caller: its change
// is named in the fix as another session's, to merge. The refusal is fitted
// to RefusalBudget: the newest of those events are left out first, keeping
// at least one, and "omitted" counts what was left out (appendix C2:
// "events_since at most 10, with a count"). The feed holds every one.
func (c *Cmd) CheckVersion(expected *int64, current int64, compact any) error {
	if expected == nil {
		if guardVersionRequired.Off() {
			return nil
		}
		return problem.VersionRequired()
	}
	if *expected == current || guardRowVersion.Off() {
		return nil
	}
	since, sameP, err := c.eventsSince(*expected)
	if err != nil {
		return err
	}
	what := "The object"
	switch {
	case c.target.name != "":
		what = c.target.name
	case c.target.objectID != "":
		what = c.target.objectType + " " + c.target.objectID
	}
	detail := fmt.Sprintf("%s is at version %d; you sent %d.", what, current, *expected)
	fix := fmt.Sprintf("Merge your change into 'current' and resend with expected_version %d.", current)
	switch {
	case c.proposal != nil && c.proposal.Edited:
		// A person's approval with their own edits sends the text they read
		// and changed: the version is theirs, the document's (R338).
		fix = fmt.Sprintf("Read %s at version %d, carry your edits into it, and approve %s again with expected_version %d.",
			what, current, c.proposal.Key, current)
	case c.proposal != nil:
		// An approval sends the body as proposed (R244): the version is the
		// proposal's, not the approver's, and what moved since is the
		// proposer's to take in, by proposing again (R251).
		detail, fix = StaleApproval(c.proposal.Key, c.proposal.Proposer, what, *expected, current)
	case len(since) > 0 && since[0].Yours:
		fix = fmt.Sprintf("This session changed it at seq %d (marked yours): if that was this request, committed before its answer was lost, nothing is left to resend; otherwise merge into 'current' and resend with expected_version %d.", since[0].Seq, current)
	case len(since) > 0 && sameP[0]:
		fix = fmt.Sprintf("Another session of %s (%s) changed it at seq %d: merge your change into 'current' and resend with expected_version %d.",
			c.Actor.Handle, sessionWhere(since[0].Actor), since[0].Seq, current)
	}
	p := problem.VersionConflict(detail, compact, since, fix)
	return fitConflict(p)
}

// StaleApproval is version_conflict's words for an approval of proposal
// key, which proposer made against version expected of what, now at
// version current; doc.approval answers them too (R354).
func StaleApproval(key, proposer, what string, expected, current int64) (detail, fix string) {
	return fmt.Sprintf("%s was made against version %d; %s is at version %d.", key, expected, what, current),
		fmt.Sprintf("Deny it, and %s proposes again against version %d.", proposer, current)
}

// fitConflict leaves a version conflict's newest events since out until the
// refusal, less current, fits RefusalBudget, keeping at least one, and
// counts them under "omitted".
func fitConflict(p *problem.Problem) *problem.Problem {
	if guardConflictFit.Off() {
		return p
	}
	listed := len(p.EventsSince)
	for len(p.EventsSince) > 1 && refusalSize(p) > RefusalBudget {
		p.EventsSince = p.EventsSince[:len(p.EventsSince)-1]
	}
	if n := listed - len(p.EventsSince); n > 0 {
		p = p.With("omitted", map[string]int{"events_since": n})
	}
	return p
}

// RefusalSize is a refusal's size as sent, less its current member, which
// carries the object's compact form (appendix C2).
func RefusalSize(p *problem.Problem) int { return refusalSize(p) }

// refusalSize is a refusal's size as sent, less its current member.
func refusalSize(p *problem.Problem) int {
	q := *p
	q.Current = nil
	b, err := json.Marshal(&q)
	if err != nil {
		return 1 << 30
	}
	return len(b)
}

// eventsSince lists the target's events since the version sent, each marked
// yours when the caller's own session made it; sameP says, for each, whether
// the caller's actor made it, in this session or another.
func (c *Cmd) eventsSince(expected int64) (out []problem.EventRef, sameP []bool, err error) {
	out = []problem.EventRef{}
	if c.target.objectID == "" {
		return out, nil, nil
	}
	rows, err := c.Q.QueryContext(c.Ctx, `SELECT seq, type, at, actor, actor_id, actor_session_id FROM event
		WHERE workspace_id = ? AND object_id = ? AND version_after > ? ORDER BY seq LIMIT ?`,
		c.WS, c.target.objectID, expected, MaxEventsSince)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var r problem.EventRef
		var actor, actorID, session string
		if err := rows.Scan(&r.Seq, &r.Type, &r.At, &actor, &actorID, &session); err != nil {
			return nil, nil, err
		}
		r.Actor = compactActor(actor)
		mine := actorID != "" && actorID == c.Actor.ID
		r.Yours = mine && session != "" && session == c.Actor.SessionID
		if guardYoursSession.Off() {
			r.Yours = mine
		}
		out = append(out, r)
		sameP = append(sameP, mine)
	}
	return out, sameP, rows.Err()
}

// sessionWhere names an event's session as a refusal shows it: "on box-a,
// session s_…7K2F".
func sessionWhere(actor map[string]any) string {
	var parts []string
	if h, _ := actor["host_label"].(string); h != "" {
		parts = append(parts, "on "+h)
	}
	if s, _ := actor["session"].(string); s != "" {
		parts = append(parts, "session "+clock.ShortID(s))
	}
	if len(parts) == 0 {
		return "another credential"
	}
	return strings.Join(parts, ", ")
}

// compactActor keeps what a refusal shows of an event's actor.
func compactActor(actorJSON string) map[string]any {
	var full map[string]any
	if json.Unmarshal([]byte(actorJSON), &full) != nil {
		return map[string]any{}
	}
	out := map[string]any{}
	for _, k := range []string{"handle", "kind", "credential", "role", "host_label", "session"} {
		if v, ok := full[k]; ok {
			out[k] = v
		}
	}
	return out
}

// WhoCan names who could make a refused request (stage 7).
func (c *Cmd) WhoCan(q WhoCanQuery) problem.WhoCan {
	return c.e.WhoCan(c.Ctx, c.Q, c.Actor, q)
}

// WhoCanQuery describes who would pass a rule.
type WhoCanQuery struct {
	// Workspace is the workspace whose members qualify; actors are
	// named only when the caller belongs to it, and its admins alone to
	// an operator who does not.
	Workspace int64
	// Kind (human, agent) and Credential (web_session) name what passes.
	Kind       string
	Credential string
	// Access lists the qualifying membership access levels (admin, member,
	// viewer, agent); Roles the qualifying role labels. Empty means any.
	Access []string
	Roles  []string
	// Arcs is the arcs permission's level a person needs, propose or edit
	// (arcs plan, ruling 6): those whose membership.arcs is that level or
	// above qualify, and admins, who hold edit (BAT-D40). Empty means any.
	Arcs string
	// Operators names the instance's operators instead of members.
	Operators bool
	// Keep, when set, names only the members it passes, before the cap of
	// MaxWhoCan, so a rule the query cannot say crowds no one out (R281).
	Keep func(handle string) bool
}

// The arcs permission's levels a person's membership.arcs holds (arcs
// plan, ruling 6): none (""), propose only, or edit. An admin reads as
// edit whatever is stored (BAT-D40).
const (
	ArcsPropose = "propose"
	ArcsEdit    = "edit"
)

// MaxWhoCan is how many actors who_can names (appendix B).
const MaxWhoCan = 5

// WhoCan names who could make a refused request: the kind, credential,
// access levels and roles that pass, and at most five actors, admins
// first, only from a workspace the caller belongs to. An operator outside
// the workspace learns its admins who pass, by handle, whom to ask (R276):
// an operator administers the whole server. The operators are
// named only to a human in a web session: a handle is half of a sign-in,
// so a token, which may be an agent's in an unrelated workspace, learns
// none. Preauthorization calls it before the lock with the reader pool;
// Cmd.WhoCan under it.
func (e *Engine) WhoCan(ctx context.Context, q store.Queryer, caller *Actor, wq WhoCanQuery) problem.WhoCan {
	who := problem.WhoCan{Kind: wq.Kind, Credential: wq.Credential, Access: wq.Access, Roles: wq.Roles, Actors: []string{}}
	if wq.Operators {
		web := caller != nil && caller.Kind == KindHuman && caller.Cred == CredWebSession
		if !web && !guardWhoCanOperators.Off() {
			if who.Kind == "" {
				who.Kind = KindHuman
			}
			return who
		}
		rows, err := q.QueryContext(ctx, `SELECT handle FROM actor WHERE operator = 1 AND kind = 'human'
			AND disabled_at IS NULL ORDER BY handle LIMIT ?`, MaxWhoCan)
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				var h string
				if rows.Scan(&h) == nil {
					who.Actors = append(who.Actors, h)
				}
			}
		}
		if who.Kind == "" {
			who.Kind = KindHuman
		}
		return who
	}
	if wq.Workspace <= 0 || caller == nil {
		return who
	}
	adminsOnly := false
	if !caller.IsSystem() {
		var n int
		if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM membership WHERE workspace_id = ? AND actor_id = ?",
			wq.Workspace, caller.ID).Scan(&n); err != nil {
			return who
		}
		if n == 0 {
			if !caller.Operator || caller.Kind != KindHuman {
				return who
			}
			adminsOnly = !guardWhoCanAdmins.Off()
		}
	}
	rows, err := q.QueryContext(ctx, `SELECT p.handle, p.kind, m.access, m.role_labels, m.arcs FROM membership m
		JOIN actor p ON p.id = m.actor_id
		WHERE m.workspace_id = ? AND p.disabled_at IS NULL ORDER BY p.handle`, wq.Workspace)
	if err != nil {
		return who
	}
	defer rows.Close()
	type cand struct {
		handle string
		admin  bool
	}
	var cands []cand
	for rows.Next() {
		var handle, kind, access, labels, arcs string
		if rows.Scan(&handle, &kind, &access, &labels, &arcs) != nil {
			continue
		}
		if adminsOnly && access != "admin" {
			continue
		}
		if wq.Arcs != "" && access != "admin" && (arcs == "" || wq.Arcs == ArcsEdit && arcs != ArcsEdit) {
			continue
		}
		if wq.Kind != "" && kind != wq.Kind {
			continue
		}
		if len(wq.Access) > 0 && !contains(wq.Access, access) {
			continue
		}
		if len(wq.Roles) > 0 {
			var held []string
			_ = json.Unmarshal([]byte(labels), &held)
			if !intersects(wq.Roles, held) {
				continue
			}
		}
		cands = append(cands, cand{handle, access == "admin"})
	}
	sort.SliceStable(cands, func(i, j int) bool { return cands[i].admin && !cands[j].admin })
	for _, c := range cands {
		if len(who.Actors) == MaxWhoCan {
			break
		}
		if wq.Keep != nil && !wq.Keep(c.handle) {
			continue
		}
		who.Actors = append(who.Actors, c.handle)
	}
	return who
}

// heldRoles returns the roles the actor acts with in a workspace: an agent
// session's acting role, or every label of a human's membership.
func (e *Engine) heldRoles(ctx context.Context, q store.Queryer, a *Actor, ws int64) ([]string, error) {
	if a.Kind != KindHuman {
		if r := a.Roles[ws]; r != "" {
			return []string{r}, nil
		}
		return nil, nil
	}
	var labels string
	err := q.QueryRowContext(ctx, "SELECT role_labels FROM membership WHERE workspace_id = ? AND actor_id = ?", ws, a.ID).Scan(&labels)
	if err != nil {
		if store.IsNoRows(err) {
			return nil, nil
		}
		return nil, err
	}
	var held []string
	if err := json.Unmarshal([]byte(labels), &held); err != nil {
		return nil, fmt.Errorf("membership role_labels: %w", err)
	}
	return held, nil
}

// Describe says who the actor is in a refusal: "impl-1 is an agent (session
// s_…7K2F on box-b)".
func (a *Actor) Describe() string {
	if a == nil {
		return "the caller is not identified"
	}
	var where []string
	if a.SessionID != "" {
		where = append(where, "session "+clock.ShortID(a.SessionID))
	}
	if a.HostLabel != "" {
		on := "on " + a.HostLabel
		if a.HostReported {
			on += ", reported"
		}
		where = append(where, on)
	}
	suffix := ""
	if len(where) > 0 {
		suffix = " (" + strings.Join(where, " ") + ")"
	}
	switch {
	case a.Kind == KindAgent:
		return a.Handle + " is an agent" + suffix
	case a.Cred == CredPersonalToken || a.Cred == CredSessionToken:
		return a.Handle + " is using a token, not a web session" + suffix
	case a.Kind == KindSystem:
		return "the system acts here"
	case a.Kind == KindHuman && a.Cred == CredWebSession:
		// A human on the web, refused for another reason than the floor
		// (finding r-23): never "not in a web session".
		return a.Handle + " is signed in on the web" + suffix
	}
	return a.Handle + " is not in a web session" + suffix
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func intersects(a, b []string) bool {
	for _, x := range a {
		if contains(b, x) {
			return true
		}
	}
	return false
}
