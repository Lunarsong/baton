package proposal

import (
	"slices"

	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/registry"
)

// The approval table (design documents, section 4; R316 C, R319): one row
// for each operation whose proposal an agent's session may approve. The
// approval (Consume), withdraw, "proposer gone", the proposal reads and
// needs.get's Approve rows (Owed) read the row, so doc.save's proposals
// and focus.change's follow one set of rules. focus.change's own rules for
// a person's own focus change (R262: webFocusOnly, ownWebFocus and
// proposerGone's person branch) stay named cases.

var (
	guardApprovalTable = guard.Declare("approval_table",
		"an agent's session approves only focus.change: the approval table's other rows, doc.save's, are not read")
	guardOwnProposal = guard.Declare("own_proposal",
		"a session of the agent that proposed a document's edit approves it")
	guardDocProposalWrite = guard.Declare("doc_proposal_write",
		"a doc.save proposal is withdrawn, and stands as its proposer's, with the propose scope rather than write")
)

// OpRule is the approval table's row for one operation (appendix A5).
type OpRule struct {
	// ProposeScope and WithdrawScope are the token scopes proposing and
	// withdrawing it take: arcs_propose for focus.change, write for
	// doc.save.
	ProposeScope, WithdrawScope string
	// AgentApproves is the connection permission an agent's session needs
	// to approve it: arcs_approve.
	AgentApproves string
	// RefuseOwn refuses 403 own_proposal to every session of the agent
	// that proposed it (doc.save; BAT-D52, R316 D).
	RefuseOwn bool
	// Who may read a proposal and whose Approve rows it fills follow from
	// AgentApproves and the operation's own access: write for doc.save.
}

// docSave is the document's save, whose proposals doc.propose makes.
const docSave = "doc.save"

var approvalTable = map[string]OpRule{
	// As built (arcs plan, section 2; R218, R256, R257). Its proposer gets
	// no refusal: at edit and approve it changes the focus directly
	// (R316).
	focusChange: {ProposeScope: registry.ArcsPropose.String(), WithdrawScope: registry.ArcsPropose.String(),
		AgentApproves: registry.ArcsApprove.String()},
	// A proposal of doc.save is a write's (design documents, section 2).
	docSave: {ProposeScope: registry.Write.String(), WithdrawScope: registry.Write.String(),
		AgentApproves: registry.ArcsApprove.String(), RefuseOwn: true},
}

// Rule returns op's row of the approval table, and whether it has one.
func Rule(op string) (OpRule, bool) {
	if op != focusChange && guardApprovalTable.Off() {
		return OpRule{}, false
	}
	r, ok := approvalTable[op]
	if ok && op == docSave && guardDocProposalWrite.Off() {
		r.ProposeScope, r.WithdrawScope = registry.Propose.String(), registry.Propose.String()
	}
	return r, ok
}

// agentApproves reports whether a is an agent whose session holds the
// connection permission op's row asks of an approving agent. Every other
// operation, and a table operation below its level, is approved by a
// person's web session alone (the floor, R218).
func agentApproves(spec *registry.Spec, a *core.Actor) bool {
	r, ok := Rule(spec.Name)
	return ok && a.Kind == core.KindAgent && scopeHeld(a.Scopes, r.AgentApproves)
}

// agentApprovedOps are the table's operations whose proposals agent a's
// scopes approve, sorted.
func agentApprovedOps(scopes []string) []string {
	var ops []string
	for op := range approvalTable {
		if r, ok := Rule(op); ok && scopeHeld(scopes, r.AgentApproves) {
			ops = append(ops, op)
		}
	}
	slices.Sort(ops)
	return ops
}

// refusesOwn reports whether the proposal's row refuses its approval to
// actor, the agent that proposed it, from any of its sessions: they share
// its actor (R316 D).
func refusesOwn(r *row, actor string) bool {
	if guardOwnProposal.Off() {
		return false
	}
	rule, ok := Rule(r.Operation)
	return ok && rule.RefuseOwn && r.ProposedBy != "" && r.ProposedBy == actor
}

// ownProposal is 403 own_proposal for the proposer's approval, naming the
// people on the web who may approve it.
func ownProposal(c *core.Cmd, r *row) *problem.Problem {
	p := problem.New(problem.CodeOwnProposal, r.Key()+" is "+c.Actor.Handle+"'s own proposal: no session of the agent that proposed an edit approves it.", "")
	who := whoCanApprove(c, r)
	p.WhoCan = &who
	return p
}

// scopeHeld reports whether a token's scopes hold need, as stage 2a reads
// them: arcs_approve includes arcs, and both include arcs_propose (arcs
// plan, ruling 6).
func scopeHeld(scopes []string, need string) bool {
	for _, s := range scopes {
		if s == need {
			return true
		}
		switch need {
		case registry.ArcsPropose.String():
			if s == registry.Arcs.String() || s == registry.ArcsApprove.String() {
				return true
			}
		case registry.Arcs.String():
			if s == registry.ArcsApprove.String() {
				return true
			}
		}
	}
	return false
}

// tokenScope is the registry's scope named s: a row's scopes are token
// scopes (TestApprovalTable).
func tokenScope(s string) (registry.Scope, bool) {
	for _, sc := range []registry.Scope{registry.Read, registry.Write, registry.Propose, registry.ArcsPropose, registry.Arcs, registry.ArcsApprove} {
		if sc.String() == s {
			return sc, true
		}
	}
	return registry.Propose, false
}
