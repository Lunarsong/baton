// Package proposal holds proposals of admin operations (follow-up plan,
// section 2 and rulings 5 to 7): an enrolled agent proposes an admin
// operation, and a human approves exactly what was shown, by sending the
// operation itself on the web with the proposal's key and the body as
// proposed.
//
// A proposal writes itself and its event, and nothing else: no
// actor, member, connection or config changes until a human with the
// operation's own authority sends it. core consumes the approval through
// this package's hook (core.ProposalHook) at stage 7, after the
// operation's floor and access checks and under its lock: the proposal
// must be open and the request's hash (core.ProposalHash) the one
// proposed. An approved connection.add withholds its code from the approver;
// the proposer collects it once, within an hour (proposal.collect,
// through identity.IssueCode).
//
// internal/app registers this module after identity's and refuses to
// start without a hook. It may import internal/identity, never the
// reverse.
package proposal

import (
	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/registry"
)

// module is the package's state: the registry its handlers find the
// proposed operations' specs in, and the server's public URL for the
// collected code's command.
type module struct {
	reg       *registry.Registry
	publicURL string
}

// Module returns the package's plug-in for internal/app. Its Provide
// registers the proposal hook core consumes approvals through; its Bind
// binds the six proposal operations and template.propose, which is
// proposal.create of template.edit; its Checks replay proposals from
// their events.
func Module() deps.Module {
	m := &module{}
	return deps.Module{
		Name:    "proposal",
		Provide: func(*deps.Deps) { core.UseProposals(hook{}) },
		Bind: func(r *registry.Registry, d deps.Deps) {
			m.reg, m.publicURL = r, d.Config.PublicURL
			core.BindWrite(r, "proposal.create", m.createHandler())
			core.BindRead(r, "proposal.list", listProposals)
			core.BindRead(r, "proposal.get", getProposal)
			core.BindWrite(r, "proposal.withdraw", withdrawHandler())
			core.BindWrite(r, "proposal.deny", denyHandler())
			core.BindWrite(r, "proposal.collect", m.collectHandler())
			core.BindWrite(r, "template.propose", m.templateProposeHandler())
		},
		Checks: Checks(),
	}
}
