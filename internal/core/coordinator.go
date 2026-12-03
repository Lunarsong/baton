package core

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"baton/internal/canon"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/registry"
)

// CodeFloorPassed is the security-event code of an act an agent did for
// people under the coordinators setting (BAT-D39 C): one record per act,
// naming the agent, the operation and its object, beside the refusals.
const CodeFloorPassed = "floor_passed"

// Coordinators is what a workspace's config says of its coordinators:
// workflow.Config implements it. Each site passes the config its command
// loaded, so the setting is read once per command and never cached.
type Coordinators interface {
	// Coordinator says the agent with handle, acting with role, is one.
	Coordinator(handle, role string) bool
	// PowerOn says a power is on: its value, or else its default.
	PowerOn(key string) bool
}

var (
	guardCoordSwitch = guard.Declare("coord_switch",
		"an actor that is not an agent, such as a person's CLI session holding a role the setting names, acts as a coordinator")
	guardCoordMark = guard.Declare("coord_mark",
		"an act a coordinator did for people carries no as_coordinator mark and writes no floor_passed record")
	guardAdminAgentActs = guard.Declare("admin_agent_acts",
		"an agent holding Admin acts for people only as far as the coordinators setting names it and its powers are on")
)

// MayActForPeople says the caller is a coordinator in the command's
// workspace and power is on in cfg (design section 1): an agent, by
// session or connection token alike, that cfg names by handle or by its
// acting role there. An agent holding Admin there (BAT-D48 B) acts for
// people whatever the setting names and whichever powers are on: the
// switches never limit an admin. It records nothing; ActsForPeople is the
// call that opens an act.
func (c *Cmd) MayActForPeople(cfg Coordinators, power string) bool {
	return MayActFor(c.Actor, c.WS, cfg, power)
}

// MayActFor is MayActForPeople for a read, which has no command: actor a
// is a coordinator in workspace ws under cfg, that workspace's config in
// force, and power is on there. It marks and records nothing.
func MayActFor(a *Actor, ws int64, cfg Coordinators, power string) bool {
	if a.HoldsAdmin(ws) && !guardAdminAgentActs.Off() {
		return true
	}
	if a == nil || cfg == nil || ws == 0 {
		return false
	}
	if a.Kind != KindAgent && !guardCoordSwitch.Off() {
		return false
	}
	return cfg.PowerOn(power) && cfg.Coordinator(a.Handle, a.Roles[ws])
}

// ActsForPeople is MayActForPeople at a site the floor would otherwise
// refuse: when true, the act is one done for people, which its events
// mark as_coordinator (ActedForPeople) and which, if the command commits,
// the security-event stream records once as floor_passed. A site calls it
// only where the setting is needed, after what the caller may do anyway.
func (c *Cmd) ActsForPeople(cfg Coordinators, power string) bool {
	if !c.MayActForPeople(cfg, power) {
		return false
	}
	c.forPeople = true
	if c.at != nil {
		c.at.passed = true
	}
	return true
}

// ForPeople admits the caller to an operation that admits a session and
// checks the floor in its handler (wait.cancel, claim.break): a person on
// the web, or a coordinator whose power is on in cfg, the act then done
// for people (ActsForPeople). Anyone else gets the floor gate's refusal,
// word for word: 403 human_only, naming the command's workspace and the
// people there who may.
func (c *Cmd) ForPeople(cfg Coordinators, power string) error {
	if c.Actor.Kind == KindHuman && c.Actor.Cred == CredWebSession {
		return nil
	}
	if c.ActsForPeople(cfg, power) {
		return nil
	}
	q := WhoCanQuery{Kind: KindHuman, Credential: CredWebSession, Workspace: c.WS}
	switch c.Spec.Access {
	case registry.Admin:
		q.Access = []string{"admin"}
	case registry.Writer:
		q.Access = []string{"admin", "member"}
	case registry.Viewer:
		q.Access = []string{"admin", "member", "viewer"}
	}
	who := c.e.WhoCan(c.Ctx, c.e.st.R, c.Actor, q)
	return c.Refuse(problem.HumanOnly(fmt.Sprintf("%s is human-only in %s; %s.", c.Spec.Name, c.WSKey, c.Actor.Describe()), who))
}

// ActedForPeople says this command opened an act for people: its events
// carry "as_coordinator": true.
func (c *Cmd) ActedForPeople() bool { return c.forPeople && !guardCoordMark.Off() }

// stampCommand names the command on a marked payload after its first
// event in its workspace's stream: "command_seq" is that first event's
// seq, so a reader knows the marked events one command wrote (a move and
// the waits it cancelled) as one act. A payload without the mark, and the
// command's first event, carry none.
func stampCommand(payload any, first int64) (any, error) {
	b, err := canon.Marshal(payload)
	if err != nil {
		return nil, err
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var m map[string]any
	if err := d.Decode(&m); err != nil || m == nil || m["as_coordinator"] != true {
		return payload, nil
	}
	m["command_seq"] = first
	return m, nil
}

// recordPassed records a committed act done for people.
func (e *Engine) recordPassed(ctx context.Context, at *attempt) {
	if at == nil || !at.passed || guardCoordMark.Off() {
		return
	}
	e.sec.Record(ctx, SecEvent{Code: CodeFloorPassed, Actor: at.actor, Addr: at.cred.Addr, Operation: at.op, Object: at.object})
}
