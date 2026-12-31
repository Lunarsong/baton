package core

import (
	"sync/atomic"

	"baton/internal/problem"
)

// WorkspaceMaker makes a workspace for an operation whose package may not
// import workspace: setup.complete makes the first workspace with it, in
// setup's own command (R364). Its methods follow a write's phases.
type WorkspaceMaker interface {
	// KeyTaken reports whether a workspace has the key, read in c (Load).
	KeyTaken(c *Cmd, key string) (bool, error)
	// KeyRules adds to v the rules a new workspace's key and name break,
	// naming the body's fields keyField and nameField, as workspace.create
	// checks them; taken is KeyTaken's answer (Rules).
	KeyRules(v *Violations, keyField, nameField, key, name string, taken bool)
	// JoinRoles refuses, naming the body's field, roles an agent may not
	// join a workspace being made as; nil when it may (Rules).
	JoinRoles(field string, roles []string) *problem.Problem
	// Make makes the workspace with the Basic config in c, recorded as by,
	// with admin, when not nil, its first admin holding role owner, and
	// returns workspace.created's sequence number (Apply). c holds the
	// instance stream.
	Make(c *Cmd, by *Actor, key, name string, admin *Actor) (int64, error)
}

var workspaceMaker atomic.Pointer[WorkspaceMaker]

// UseWorkspaceMaker registers the workspace maker; internal/app wires
// workspace's and refuses to start without one. nil unregisters it
// (tests).
func UseWorkspaceMaker(m WorkspaceMaker) {
	if m == nil {
		workspaceMaker.Store(nil)
		return
	}
	workspaceMaker.Store(&m)
}

// Workspaces returns the registered workspace maker, or nil.
func Workspaces() WorkspaceMaker {
	m := workspaceMaker.Load()
	if m == nil {
		return nil
	}
	return *m
}
