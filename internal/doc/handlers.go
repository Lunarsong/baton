package doc

import (
	"context"

	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/registry"
)

// Module returns the package's plug-in for internal/app: every document
// operation (design-docs plan, section 2; appendix A2), and
// design_type.upgrade, which its start runs in each workspace migration
// 11304 marked (upgrade.go), as internal/focus does for arcs.
func Module() deps.Module {
	return deps.Module{Name: "doc", Bind: bind, Checks: Checks(),
		Start: func(ctx context.Context, d deps.Deps) error { return upgradeDesignTypes(ctx, d) }}
}

// bind binds each operation to its handler, in the file section 10 names.
func bind(r *registry.Registry, _ deps.Deps) {
	// core.go
	core.BindRead(r, "doc.list", list)
	core.BindRead(r, "doc.read", read)
	core.BindRead(r, "doc.history", history)
	core.BindWrite(r, "doc.create", create)
	core.BindWrite(r, "doc.save", save)
	core.BindWrite(r, "doc.restore", restore)
	// proposed.go
	core.BindWrite(r, "doc.propose", propose)
	// approval.go
	core.BindRead(r, "doc.approval", approval)
	// comments.go; doc.prefs is bookkeeping (R320).
	core.BindWrite(r, "doc.comment", comment)
	core.BindWrite(r, "doc.comment.resolve", resolve)
	core.BindWrite(r, "doc.comment.reopen", reopen)
	core.BindWrite(r, "doc.agent.set", agentSet)
	core.BindRead(r, "doc.comments", threads)
	core.BindRead(r, "doc.prefs", prefs)
	// stale.go
	core.BindRead(r, "doc.refs", refs)
	core.BindRead(r, "doc.stale", stale)
	core.BindWrite(r, "doc.ask", ask)
	// mark.go
	core.BindWrite(r, "doc.still_right", stillRight)
	// transfer.go
	core.BindWrite(r, "doc.import", importDoc)
	core.BindRead(r, "doc.export", export)
	// upgrade.go
	core.BindWrite(r, "design_type.upgrade", upgrade)
}
