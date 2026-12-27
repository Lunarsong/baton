// Package workspace holds the workspace, config and member operations (plan
// sections 2 and 5): workspace.create, workspace.list, workspace.get,
// config.get, config.change, config.validate, member.list, member.get,
// member.add, member.update and member.remove; a workspace's own lint
// (lint.check, lint_rule.* and lint_allow.*); and their rows-against-events
// checks.
//
// Each write is split into the design's stages (core.Write): Load reads the
// target under the lock; Version is stage 9; Rules is stage 10, reporting
// every broken rule at once; Apply is stage 11, with conditional updates and
// its events. Core checks the access each operation needs (an operator for
// workspace.create, an admin of the workspace for the rest) before the lock,
// and the human-only floor: every write here needs a human's web session.
package workspace

import (
	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/registry"
)

// Module returns the package's plug-in for internal/app.
func Module() deps.Module {
	return deps.Module{Name: "workspace", Bind: bind, Checks: Checks()}
}

func bind(r *registry.Registry, _ deps.Deps) {
	core.BindWrite(r, "workspace.create", createHandler())
	core.UseProposedCheck("workspace.create", checkProposed)
	core.BindRead(r, "workspace.list", listWorkspaces)
	core.BindRead(r, "workspace.get", getWorkspace)
	core.BindRead(r, "config.get", getConfig)
	core.BindWrite(r, "config.change", changeHandler())
	core.UseProposedCheck("config.change", checkProposedConfig(changeHandler().Rules))
	core.BindRead(r, "config.validate", validateConfig)
	core.BindRead(r, "member.list", listMembers)
	core.BindRead(r, "member.get", getMember)
	core.BindWrite(r, "member.add", addHandler())
	core.BindWrite(r, "member.update", updateHandler())
	core.BindWrite(r, "member.remove", removeHandler())
	core.UseProposedCheck("member.update", checkProposedMember(updateHandler().Rules))
	core.UseProposedCheck("member.remove", checkProposedMember(removeHandler().Rules))
	bindLint(r)
}
