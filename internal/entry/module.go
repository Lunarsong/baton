// Package entry holds a ticket's typed entries (design 7.2, 7.3; slice 2a
// plan, section 2): entry.append, entry.list, entry.get and
// entry.set_state, with supersede, resolve, withdraw, decline and collapse,
// and the entry rows-against-events checks.
//
// It imports internal/ticket, never the reverse (slice 2a plan, ruling 8):
// it reaches a ticket through ticket.LoadRef, ticket.ReadRef and
// ticket.Touch, and its Module's Provide registers the EntrySource through
// which the ticket package reads what the entries say for the workflow's
// guards and the current-state view. internal/app registers this module
// after ticket's, and refuses to start without the source (ruling R33).
//
// Each entry's body and fields never change (I13, E7): only its state
// moves, and closed or superseded entries collapse to one line saying why.
// Collapse by age or by a later hand-off, and a reply to a question that
// another answer closed, are worked out on read.
package entry

import (
	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/registry"
	"baton/internal/ticket"
)

// Module returns the package's plug-in for internal/app.
func Module() deps.Module {
	return deps.Module{Name: "entry", Provide: func(*deps.Deps) {
		ticket.UseEntries(source{})
		registerQuestionWaits()
	}, Bind: bind, Checks: Checks()}
}

func bind(r *registry.Registry, _ deps.Deps) {
	core.BindWrite(r, "entry.append", appendHandler())
	core.BindWrite(r, "entry.set_state", setStateHandler())
	core.BindWrite(r, "review.submit", reviewHandler())
	core.BindRead(r, "entry.list", listEntries)
	core.BindRead(r, "entry.get", getEntry)
}
