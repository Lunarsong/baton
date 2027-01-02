package core

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"sync/atomic"

	"baton/internal/canon"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
)

// Proposals of admin operations (follow-up plan, section 2 and ruling 5).
// An agent session with the propose scope proposes an operation: its
// workspace, its path parameters and its body. A human approves it by
// sending that operation itself, on the web, with "proposal": "PA-P7" and
// the body exactly as proposed. The operation's spec is unchanged
// (registry.Spec.Proposable marks it): its floor and access checks run as
// for any call, so an agent sending it gets 403 human_only and a member 403
// access_required before any proposal is read. An instance operation's
// approval also locks the proposal's workspace, after the instance and in
// order with any workspace its Load locks (A4): core adds it to Load's
// LockWorkspaces, or locks it right after Load. Then, at stage 7, after
// the handler's Authorize phase and under those locks, core hands the
// proposal to the hook (ProposalHook), which checks it is open and that
// the request's hash is the proposed one, and marks it consumed; after
// Apply, in the same command, the hook records the approval. Approval,
// denial and withdrawal of one proposal so share its workspace's lock.
// internal/app refuses to start without a hook (UseProposals), so a
// missing one never lets a proposal pass.

// ProposalInput is implemented by a proposable operation's input (a
// pointer to it). It is registry.ProposalInput, which Validate checks.
type ProposalInput interface {
	ProposalKey() string // "" when not an approval
	ProposalBody() any   // the body without proposal and idempotency_key
}

// Unproposable is implemented by a proposable input whose body may be one
// no proposal carries (R380): NotProposable is that refusal, or nil when a
// proposal may carry it. The one rule serves proposal.create's refusal and
// a human-only refusal, which offers no proposal for such a body.
type Unproposable interface {
	NotProposable() *problem.Problem
}

// ProposalRef is the proposal an approval consumed: its key, its
// proposer's handle and actor id, the connection it was proposed over, and
// the workspace it lives in. Every
// event the approval records names the key and the actor id, as
// proposal and proposed_by (Cmd.Emit; ruling R82g). Edited is a person's
// approval with their own edits, which the hook let past the body check
// (a document's Edit before approving; R330). Outcome is what the
// operation's Apply did of what was proposed, which Apply sets for the
// hook to keep with the proposal (arcs.move: each move made, skipped or
// refused); nil for an operation that keeps none.
type ProposalRef struct {
	Key, Proposer string
	ProposedBy    string
	Connection    string
	WS            int64
	Edited        bool
	Outcome       any
}

// guardProposalStamp is ruling R82g's guard: with it off, an approval's
// own events do not name the proposal and its proposer, so a change an
// agent wrote reads in the stream as the approver's alone.
var guardProposalStamp = guard.Declare("proposal_stamp",
	"an approved command's events do not name the proposal or its proposer, so the change reads as the approver's alone")

// stampProposal adds the approval's proposal and proposer to an event's
// payload, a JSON object: "proposal" (its key) and "proposed_by" (the
// proposer's actor id).
func stampProposal(payload any, p *ProposalRef) (any, error) {
	return stamp(payload, map[string]any{"proposal": p.Key, "proposed_by": p.ProposedBy})
}

// stamp adds members to an event's payload, a JSON object. Numbers keep
// their text.
func stamp(payload any, members map[string]any) (any, error) {
	b, err := canon.Marshal(payload)
	if err != nil {
		return nil, err
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var m map[string]any
	if err := d.Decode(&m); err != nil || m == nil {
		return nil, fmt.Errorf("the event's payload is not a JSON object: %s", b)
	}
	maps.Copy(m, members)
	return m, nil
}

// ProposalHook consumes and records proposals for core.
type ProposalHook interface {
	// Consume is called at stage 7, after the operation's floor and access
	// checks, under its lock; when the operation's stream is the instance,
	// core has locked the proposal's home workspace too (the key's
	// prefix), after the instance and in order. A workspace operation's
	// proposal lives in the operation's workspace, so a key naming another
	// is refused as naming no proposal there. It refuses a proposal that
	// does not exist where the caller can see it (422
	// invalid_reference), is no longer open (409 request_closed), or whose
	// hash is not bodyHash (422 proposal_mismatch), and otherwise marks it
	// consumed.
	Consume(c *Cmd, spec *registry.Spec, key string, bodyHash []byte) (*ProposalRef, error)
	// Approved records the approval, after Apply, in the same command.
	Approved(c *Cmd, p *ProposalRef) error
}

var proposalHook atomic.Pointer[ProposalHook]

// UseProposals registers the proposal hook; internal/app refuses to start
// without one. nil unregisters it (tests).
func UseProposals(h ProposalHook) {
	if h == nil {
		proposalHook.Store(nil)
		return
	}
	proposalHook.Store(&h)
}

// Proposals returns the registered proposal hook, or nil.
func Proposals() ProposalHook {
	p := proposalHook.Load()
	if p == nil {
		return nil
	}
	return *p
}

// Proposal returns the proposal the command approves, or nil when it is
// not an approval. Events the command records name it and its proposer.
func (c *Cmd) Proposal() *ProposalRef { return c.proposal }

// ProposalHash is the hash an approval must match (follow-up plan, section
// 4): SHA-256 over the canonical JSON (RFC 8785) of the operation's path
// parameters and its body without proposal and idempotency_key, as
// {"body": ..., "params": {...}}. expected_version stays in the body, so a
// proposal against an object that has moved since applies nothing. The
// path parameters are in it because they name the target (a member's
// handle, a connection's id), which the body alone does not. proposal.create
// hashes the input it builds from the proposed params and body with this
// same function.
func ProposalHash(in ProposalInput) ([]byte, error) {
	if in == nil || reflect.ValueOf(in).IsNil() {
		return nil, errors.New("ProposalHash: no input")
	}
	shape, err := registry.InputShape(reflect.TypeOf(in).Elem())
	if err != nil {
		return nil, err
	}
	return StoredProposalHash(shape.PathParams(in), in.ProposalBody())
}

// StoredProposalHash is ProposalHash of an operation whose path parameters
// and body are known apart, as a proposal stores them.
func StoredProposalHash(params map[string]string, body any) ([]byte, error) {
	if params == nil {
		params = map[string]string{}
	}
	b, err := canon.Marshal(map[string]any{"params": params, "body": body})
	if err != nil {
		return nil, fmt.Errorf("ProposalHash: %w", err)
	}
	sum := sha256.Sum256(b)
	return sum[:], nil
}

// lockProposal is the approval's part of stage 5, before Load: an
// instance operation's approval names a workspace by its key's prefix,
// which LockWorkspaces then locks in order with Load's own, and
// lockedProposal right after Load if Load locked none. A key naming no
// workspace locks nothing: the hook refuses it.
func (c *Cmd) lockProposal(in any) error {
	if !c.Spec.Proposable || c.WS != 0 {
		return nil
	}
	pi, ok := in.(ProposalInput)
	if !ok || pi.ProposalKey() == "" {
		return nil
	}
	key, _, ok := SplitProposalKey(pi.ProposalKey())
	if !ok {
		return nil
	}
	id, err := WorkspaceID(c.Ctx, c.Q, key)
	switch {
	case store.IsNoRows(err):
		return nil
	case err != nil:
		return err
	}
	c.proposalWS = id
	return nil
}

// lockedProposal locks an instance operation's approval's workspace after
// Load, if Load locked no workspace that took it along.
func (c *Cmd) lockedProposal() error {
	if c.proposalWS == 0 || c.Locked(c.proposalWS) {
		return nil
	}
	return c.LockWorkspaces(nil)
}

// guardProposalConsume is the approval's own guard: with it off, an
// approval naming a proposal is applied without the hook checking and
// consuming the proposal, as if it named none.
var guardProposalConsume = guard.Declare("proposal_consume",
	"an approval naming a proposal is applied without the proposal hook checking and consuming it")

// consumeProposal is stage 7's proposal step, after the handler's
// Authorize phase: a proposable operation's input carrying a proposal key
// hands it to the hook, which consumes it. A call without a key is not an
// approval and passes. With no hook registered, an approval is refused
// rather than applied without its proposal.
func (c *Cmd) consumeProposal(in any) error {
	if !c.Spec.Proposable {
		return nil
	}
	pi, ok := in.(ProposalInput)
	if !ok {
		return fmt.Errorf("%s is proposable, but its input %T does not implement core.ProposalInput", c.Spec.Name, in)
	}
	key := pi.ProposalKey()
	if key == "" || guardProposalConsume.Off() {
		return nil
	}
	h := Proposals()
	if h == nil {
		return problem.InvalidReference(fmt.Sprintf("Proposal %s cannot be approved: no proposal hook is registered.", cutName(key, maxDecisionKey)),
			"Send the operation without proposal, or approve it once the server serves proposals.")
	}
	hash, err := ProposalHash(pi)
	if err != nil {
		return err
	}
	shape, err := registry.InputShape(reflect.TypeOf(pi).Elem())
	if err != nil {
		return err
	}
	c.approvalParams = shape.PathParams(pi)
	ref, err := h.Consume(c, c.Spec, key, hash)
	if err != nil {
		return err
	}
	if ref == nil {
		return fmt.Errorf("%s: the proposal hook consumed %s but returned no proposal", c.Spec.Name, key)
	}
	c.proposal = ref
	return nil
}

// approveProposal records an approval after Apply, in the same command.
func (c *Cmd) approveProposal() error {
	if c.proposal == nil {
		return nil
	}
	h := Proposals()
	if h == nil {
		return errors.New("the proposal hook was unregistered during a command")
	}
	return h.Approved(c, c.proposal)
}

var guardWorkspaceGrantStamp = guard.Declare("workspace_grant_stamp",
	"the events of a workspace an agent made under a grant do not name the grant, so nothing says who allowed it")

// UnderWorkspaceGrant has every event c emits from here on name the grant,
// by id, that an agent makes a workspace under (BAT-4), as an approval's
// events name their proposal.
func (c *Cmd) UnderWorkspaceGrant(id string) {
	if !guardWorkspaceGrantStamp.Off() {
		c.workspaceGrant = id
	}
}
