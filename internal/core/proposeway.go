package core

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"baton/internal/clock"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/registry"
)

// Way is the way a human_only refusal leaves its caller (RequireHumanOr):
// its fix, and a call ready to send, when there is one.
type Way struct {
	Fix  string
	Call *problem.FixCall
}

// ProposalReason is the placeholder for a proposal's reason, which the
// agent fills for the person who approves it.
const ProposalReason = "<why, for the person who approves it>"

// proposedBodyCut stands in for a proposed body cut to fit a refusal.
const proposedBodyCut = "<this request's body, less idempotency_key>"

// proposeFix is a proposal's fix while its call is offered.
const proposeFix = "File it as a proposal with fix_call (proposal.create), replacing each <placeholder>: a person approves it under Approve, so don't ask for it in chat."

// IsPlaceholder says s is a placeholder a proposal's fix_call holds for a
// value its sender fills: a whole value "<…>" on one line, such as
// ProposalReason or "<text: at most 200 characters>" (R380).
func IsPlaceholder(s string) bool {
	return len(s) > 2 && s[0] == '<' && s[len(s)-1] == '>' && !strings.ContainsAny(s[1:len(s)-1], "<>\n")
}

// guardProposeWay is BAT-155's guard: with it off, an agent refused an
// operation only a person may make, which a proposal covers, is told only
// that a person does it, with no proposal to file.
var guardProposeWay = guard.Declare("propose_way",
	"an agent refused a human-only operation a proposal covers gets no proposal.create call, only that a person does it, so it asks in chat")

// guardProposeNotProposable is R380's offer: with it off, a human-only
// refusal offers a proposal of a body proposal.create refuses.
var guardProposeNotProposable = guard.Declare("propose_way_proposable",
	"a human-only refusal offers a proposal.create call for a body no proposal may carry (a person as a member, admin access), which proposal.create refuses")

// guardProposeFitRest is R380's last fitting step: with it off, a refusal
// cut to its call's words loses where its cut roles are whole.
var guardProposeFitRest = guard.Declare("propose_fit_rest",
	"a refusal whose proposal call is left out to fit loses the fix's clause naming where its cut roles are whole")

// offersProposal says a human-only refusal of in may offer its proposal:
// not for a body no proposal may carry (Unproposable, R380), whose refusal
// keeps a person's own fix.
func offersProposal(in any) bool {
	u, ok := in.(Unproposable)
	return !ok || u.NotProposable() == nil || guardProposeNotProposable.Off()
}

// ProposeWay is the way left to agent a refused an operation only a person
// may make, which a proposal covers (BAT-155, R244): its fix says to file
// the proposal, which a person approves under Approve, never to ask for it
// in chat; its call is proposal.create in workspace ws of operation op,
// with its path parameters, its body as proposed (a proposable input's
// ProposalBody, with a placeholder for each value the operation still
// needs), idem as the idempotency key and reason, or ProposalReason when
// blank. An agent without the propose scope is told so, and how an admin
// adds it, with no call that would fail. The zero Way for anyone else.
func ProposeWay(a *Actor, ws, op string, params map[string]string, body any, idem, reason string) Way {
	if a == nil || a.Kind != KindAgent || guardProposeWay.Off() {
		return Way{}
	}
	if !slices.Contains(a.Scopes, registry.Propose.String()) {
		held := "your token"
		if a.ConnectionID != "" {
			held = "your connection " + clock.ShortID(a.ConnectionID)
		}
		return Way{Fix: fmt.Sprintf("A person makes this; you propose it with proposal.create, which needs the propose scope, and %s lacks it: an admin adds it on the web (Team, then %s, then its connections, propose), and it works at once, in this session.",
			held, a.Handle)}
	}
	if reason == "" {
		reason = ProposalReason
	}
	return Way{
		Fix: proposeFix,
		Call: &problem.FixCall{Method: "POST", Path: "/v1/workspaces/" + ws + "/proposals", Body: map[string]any{
			"idempotency_key": idem, "operation": op, "params": params, "body": body, "reason": reason}},
	}
}

// fitProposal cuts a proposal's call to fit p within RefusalBudget: its
// proposed body becomes a placeholder for the request's own, so the call
// keeps its shape; past that, at the write limits, the fix names the call
// in words and the call is left out, keeping what the fix said after the
// call's words (where the cut roles are whole, R380).
func fitProposal(p *problem.Problem) {
	if p.FixCall == nil || refusalSize(p) <= RefusalBudget {
		return
	}
	if m, ok := p.FixCall.Body.(map[string]any); ok && m["body"] != proposedBodyCut {
		cut := maps.Clone(m)
		cut["body"] = proposedBodyCut
		p.FixCall = &problem.FixCall{Method: p.FixCall.Method, Path: p.FixCall.Path, Body: cut}
	}
	if refusalSize(p) > RefusalBudget {
		rest := ""
		if r, ok := strings.CutPrefix(p.Fix, proposeFix); ok && !guardProposeFitRest.Off() {
			rest = r
		}
		p.Fix = fmt.Sprintf("File it as a proposal with proposal.create (POST %s) of this request and a reason: a person approves it under Approve, so don't ask for it in chat.", p.FixCall.Path) + rest
		p.FixCall = nil
	}
}

// proposeWorkspaceFix is the way left to an agent refused a new workspace,
// which no call can carry: the refusal can't know which workspace to
// propose it in, or whom to name as admin.
const proposeWorkspaceFix = "Propose it with proposal.create, operation workspace.create, in a workspace you share with a person who runs this server, and name them as admin: they approve it under Approve. Don't ask in chat."

// proposeWorkspace is the fix of a refused workspace.create for agent a:
// proposeWorkspaceFix, or without the propose scope how an admin adds it;
// "" for anyone else.
func proposeWorkspace(a *Actor) string {
	way := ProposeWay(a, "", "workspace.create", nil, nil, "", "")
	if way.Call == nil {
		return way.Fix
	}
	return proposeWorkspaceFix
}
