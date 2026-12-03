package proposal

import (
	"errors"
	"testing"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/registry"
)

// TestCreateRefusesDocSave (R325): a document's edit is proposed with
// doc.propose alone. Over HTTP proposal.create's operation enum answers
// 400 first; its Load refuses doc.save 422 not_proposable too, should a
// caller reach it without that schema (the registry marks doc.save
// Proposable).
func TestCreateRefusesDocSave(t *testing.T) {
	reg := registry.New()
	api.Register(reg)
	c := &core.Cmd{Actor: &core.Actor{Kind: core.KindAgent, Cred: core.CredSessionToken}, WSKey: "PA"}
	in := &api.ProposalCreateIn{WS: "PA", Body: api.ProposalCreateBody{Operation: "doc.save", Params: map[string]string{"doc": "PA-40"}}}
	var p *problem.Problem
	if _, err := (&module{reg: reg}).creating("body.").Load(c, in); !errors.As(err, &p) || p.Code != problem.CodeNotProposable {
		t.Fatalf("proposal.create's Load of doc.save: %v; want 422 not_proposable", err)
	}
}

// TestApprovalTable (design documents, section 4; R316 C; guard
// approval_table): the table holds focus.change exactly as built and
// doc.save at write with arcs_approve and own_proposal. An agent's session
// at edit and approve approves those two and nothing else; at edit,
// propose only or write alone, neither; a person's token never. Each
// row's scopes are token scopes, and its propose scope is the one
// proposal.create's stage 2a reads (api.ProposalScope).
func TestApprovalTable(t *testing.T) {
	want := map[string]OpRule{
		"focus.change": {ProposeScope: "arcs_propose", WithdrawScope: "arcs_propose", AgentApproves: "arcs_approve"},
		"doc.save":     {ProposeScope: "write", WithdrawScope: "write", AgentApproves: "arcs_approve", RefuseOwn: true},
	}
	for op, w := range want {
		r, ok := Rule(op)
		if !ok || r != w {
			t.Errorf("Rule(%s) = %+v, %v; want %+v", op, r, ok, w)
		}
		for _, s := range []string{r.ProposeScope, r.WithdrawScope, r.AgentApproves} {
			if _, ok := tokenScope(s); !ok {
				t.Errorf("%s's row names %q, not a token scope", op, s)
			}
		}
		if got := api.ProposalScope(op).String(); got != r.ProposeScope {
			t.Errorf("api.ProposalScope(%s) = %s; the table proposes with %s", op, got, r.ProposeScope)
		}
	}
	if len(approvalTable) != len(want) {
		t.Errorf("the table has %d rows, want %d", len(approvalTable), len(want))
	}

	agent := func(scopes ...string) *core.Actor {
		return &core.Actor{Kind: core.KindAgent, Cred: core.CredSessionToken, Scopes: scopes}
	}
	approvers := map[string]*core.Actor{
		"edit and approve": agent("read", "write", "arcs_approve"),
		"edit":             agent("read", "write", "arcs"),
		"propose only":     agent("read", "write", "propose", "arcs_propose"),
		"write":            agent("read", "write"),
		"person's token":   {Kind: core.KindHuman, Cred: core.CredPersonalToken, Scopes: []string{"read", "write", "arcs_approve"}},
	}
	admitted := 0
	for _, s := range api.Specs() {
		if !s.Proposable {
			continue
		}
		for name, a := range approvers {
			_, inTable := want[s.Name]
			if got := agentApproves(&s, a); got != (inTable && name == "edit and approve") {
				t.Errorf("%s by an agent at %s: agentApproves %v", s.Name, name, got)
			} else if got {
				admitted++
			}
		}
	}
	if admitted != 2 {
		t.Errorf("%d operations admit an agent at edit and approve, want focus.change and doc.save", admitted)
	}

	// Who proposes, and so stands behind, a doc.save proposal: write, not
	// propose; focus.change's levels as built.
	for _, c := range []struct {
		op     string
		scopes []string
		want   bool
	}{
		{"doc.save", []string{"read", "write"}, true},
		{"doc.save", []string{"read", "propose"}, false},
		{"focus.change", []string{"arcs_approve"}, true},
		{"focus.change", []string{"read", "write", "propose"}, false},
		{"config.change", []string{"read", "write"}, false},
		{"config.change", []string{"propose"}, true},
	} {
		if got := proposerScope(c.op, c.scopes); got != c.want {
			t.Errorf("proposerScope(%s, %v) = %v, want %v", c.op, c.scopes, got, c.want)
		}
	}
	if s, _ := tokenScope("write"); s != registry.Write {
		t.Errorf("tokenScope(write) = %v", s)
	}
}
