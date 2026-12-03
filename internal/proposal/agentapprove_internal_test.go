package proposal

import (
	"testing"

	"baton/internal/api"
	"baton/internal/core"
)

// TestAgentApprovesOnlyTableOperations (R218, arcs B1-G6; brief-cont32's
// ruling; R316 C): the floor's one exception is an agent at edit and
// approve approving an operation of the approval table, focus.change or
// doc.save. For every proposable operation and every approver that is
// not a human's web session, agentApproves holds for those pairs alone:
// not for another operation with arcs_approve, not for a table operation
// at edit or propose only, and never for a person.
func TestAgentApprovesOnlyTableOperations(t *testing.T) {
	approvers := map[string]*core.Actor{
		"agent at edit and approve": {Kind: core.KindAgent, Cred: core.CredSessionToken, Scopes: []string{"read", "write", "arcs_approve"}},
		"agent at edit":             {Kind: core.KindAgent, Cred: core.CredSessionToken, Scopes: []string{"read", "write", "arcs"}},
		"agent at propose only":     {Kind: core.KindAgent, Cred: core.CredSessionToken, Scopes: []string{"read", "write", "propose", "arcs_propose"}},
		"person's token":            {Kind: core.KindHuman, Cred: core.CredPersonalToken, Scopes: []string{"read", "write", "arcs_approve"}},
	}
	proposable := 0
	for _, s := range api.Specs() {
		if !s.Proposable {
			continue
		}
		proposable++
		for name, a := range approvers {
			// doc.save is the approval table's other row (TestApprovalTable).
			want := (s.Name == "focus.change" || s.Name == "doc.save") && name == "agent at edit and approve"
			if got := agentApproves(&s, a); got != want {
				t.Errorf("%s, %s: agentApproves %v, want %v", s.Name, name, got, want)
			}
		}
	}
	if proposable < 11 {
		t.Errorf("%d proposable operations; the ten admin operations and focus.change at least", proposable)
	}
}

// TestProposesFocusLevel (arcs plan, sections 2 and 4; R256, arcs B1-G35;
// guard focus_propose_only): proposing a focus takes the arcs permission
// at propose only or above. Stage 2a checks a scoped token for
// arcs_propose, so the handler's check is what refuses an agent with no
// scope list and a person below propose only; propose alone is never
// enough.
func TestProposesFocusLevel(t *testing.T) {
	agent := func(scopes ...string) *core.Actor { return &core.Actor{Kind: core.KindAgent, Scopes: scopes} }
	person := &core.Actor{Kind: core.KindHuman, Scopes: []string{"read", "write"}}
	cases := []struct {
		name         string
		a            *core.Actor
		access, arcs string
		want         bool
	}{
		{"agent at propose only", agent("read", "arcs_propose"), "", "", true},
		{"agent at edit", agent("arcs"), "", "", true},
		{"agent at edit and approve", agent("arcs_approve"), "", "", true},
		{"agent with propose alone", agent("read", "write", "propose"), "", "", false},
		{"agent with no scope list", agent(), "", "", false},
		{"admin", person, "admin", "", true},
		{"member at propose only", person, "member", "propose", true},
		{"member at edit", person, "member", "edit", true},
		{"member with no level", person, "member", "", false},
		{"no member", person, "", "", false},
	}
	for _, c := range cases {
		if got := proposesFocus(c.a, c.access, c.arcs); got != c.want {
			t.Errorf("%s: proposesFocus %v, want %v", c.name, got, c.want)
		}
	}
}
