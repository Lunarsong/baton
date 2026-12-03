// Package doc is design documents (design-docs plan; appendix A2 and A5):
// a document is a ticket of the workspace's design type, and this package
// keeps its versions, comments, references and asks. handlers.go binds
// every operation to the file that holds its handler, one per work package
// (section 10): core.go, proposed.go, comments.go, stale.go, transfer.go
// and upgrade.go. A handler not built answers notBuilt, a 500 internal
// problem, as httpapi's own stub does.
package doc

import (
	"context"

	"baton/internal/core"
	"baton/internal/problem"
)

// Section is one heading's part of a version's text: its hidden id, kept
// across a rename and a move, its heading and level, and where it starts
// and ends in the text.
type Section struct {
	ID, Heading       string
	Level, Start, End int
}

// SectionChange is one section's change between two versions (Diff).
// Change is added, removed, renamed (its heading), changed (its text) or
// moved; Words marks its words' change [-removed-]{+added+}.
type SectionChange struct {
	SectionID, Heading, Change, Words string
}

// Ref is one name a section cites: a ticket's or an arc's key, a decision,
// an operation, a workflow state, or a file in a code span (P3's A).
type Ref struct{ SectionID, Kind, Name string }

// notBuilt is the answer of an operation whose handler is not built.
func notBuilt(op string) error {
	return problem.Internal(op + " is declared, but its handler is not built yet.")
}

// readStub is a read that answers notBuilt.
func readStub[I, O any](op string) func(context.Context, *core.ReadCmd, *I) (*O, error) {
	return func(context.Context, *core.ReadCmd, *I) (*O, error) { return nil, notBuilt(op) }
}

// writeStub is a write that answers notBuilt, inside its transaction, so
// it records nothing.
func writeStub[I, O any](op string) core.Write[I, struct{}, O] {
	return core.Write[I, struct{}, O]{Apply: func(*core.Cmd, *I, *struct{}) (*O, error) { return nil, notBuilt(op) }}
}
