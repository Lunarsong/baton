package api_test

import (
	"slices"
	"sort"
	"testing"

	"baton/internal/api"
	"baton/internal/registry"
)

// floorAt2b are the human-only floor's operations at the confirmed slice
// 2b commit (caa6ff5), in the registry's names: the floor only grows.
var floorAt2b = []string{"auth.logout", "auth.session", "config.change", "decision.reclassify", "decision.record", "connection.add",
	"connection.confirm", "connection.get", "connection.list", "connection.reissue_code", "connection.revoke", "me.password_change",
	"me.update", "member.add", "member.remove", "member.update", "person.create", "person.get", "person.list", "person.reset_link",
	"person.update", "agent.create", "agent.get", "agent.list", "agent.update", "session.revoke", "token.create", "token.get",
	"token.list", "token.revoke", "workspace.create"}

// followupFloor are the operations the follow-up plan's section 2 puts on
// the floor ("Web, floor", or Admin): a human in a web session approves,
// denies and grants, every time.
var followupFloor = []string{"enrolment.list", "enrolment.get", "enrolment.approve", "enrolment.deny", "connection.update",
	"grant.create", "grant.revoke"}

// slice2cFloor are the operations slice 2c's plan (section 4) puts on the
// floor: moving a read marker, which only the UI does. Cancelling a wait
// is not on it: a coordinator cancels one under its cancel_wait power
// (coordinators, design section 5).
var slice2cFloor = []string{"read_marker.set"}

// slice4Floor are the operations slice 4's plan (section 2) puts on the
// floor: a workspace's lint rules and allow-list, redaction, and editing,
// activating and retiring templates.
var slice4Floor = []string{"lint_rule.add", "lint_rule.update", "lint_rule.remove", "lint_allow.add", "lint_allow.update",
	"lint_allow.remove", "redaction.plan", "redaction.apply", "template.edit", "template.activate", "template.retire"}

// TestFloorSetOnlyGrows (follow-up plan, section 4; ruling R57): every
// operation on the floor at the confirmed 2b commit is still on it; the
// operations added since are read from the spec table, each refuses every
// token (its credentials are a web session's alone), and they include
// each the follow-up, slice 2c and slice 4 put on the floor. Approval is the proposed
// operation itself, so every proposable operation is on the floor. Guard
// floor_pinned.
func TestFloorSetOnlyGrows(t *testing.T) {
	floor := map[string]*registry.Spec{}
	for _, s := range api.Specs() {
		if s.IsFloor() {
			floor[s.Name] = &s
		}
	}
	for _, name := range floorAt2b {
		if floor[name] == nil {
			t.Errorf("%s left the floor; the floor only grows", name)
		}
	}
	var added []string
	for name, s := range floor {
		if slices.Contains(floorAt2b, name) {
			continue
		}
		added = append(added, name)
		if s.Creds&^registry.None != registry.Web {
			t.Errorf("%s is on the floor but accepts %v", name, s.Creds.Kinds())
		}
	}
	sort.Strings(added)
	t.Logf("%d floor operations at slice 2b, %d added since: %v", len(floorAt2b), len(added), added)
	for _, name := range followupFloor {
		if !slices.Contains(added, name) {
			t.Errorf("%s is not on the floor; the follow-up puts it there", name)
		}
	}
	for _, name := range slice2cFloor {
		if !slices.Contains(added, name) {
			t.Errorf("%s is not on the floor; slice 2c's plan puts it there", name)
		}
	}
	for _, name := range slice4Floor {
		if !slices.Contains(added, name) {
			t.Errorf("%s is not on the floor; slice 4's plan puts it there", name)
		}
	}
	// item.update and ticket.transition are proposable off the floor
	// (BAT-65, BAT-42): an agent sends each itself, and proposes a change
	// to another's item or a move along a human-only edge. The proposal
	// hook refuses an approval from any but a human's web session
	// (TestItemUpdateProposal, TestTicketMoveApproval in
	// internal/proposal).
	//
	// focus.change is proposable off the floor (arcs plan, section 2;
	// R218): an agent at the arcs permission's edit level sends it, and one
	// at propose only proposes it. The proposal hook refuses an approval
	// from any but a human's web session or, for focus.change alone, an
	// agent at edit and approve (TestAgentApprovesFocusOnly in
	// internal/proposal). arcs.move is ticket.transition's moves, many in
	// one command, and its approval is a person's web session's alike
	// (TestArcsMoveProposal). Any other proposable operation is on the
	// floor.
	offFloor := []string{"item.update", "ticket.transition", "focus.change", "doc.save", "arcs.move"}
	for _, s := range api.Specs() {
		if s.Proposable && !s.IsFloor() && !slices.Contains(offFloor, s.Name) {
			t.Errorf("%s is proposable but not on the floor, so an agent could approve its own proposal", s.Name)
		}
	}
}
