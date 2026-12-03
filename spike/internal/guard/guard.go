//go:build !guardtest

// Package guard names the invariant guards of the write path so that a test
// build can switch one off and show that its test then fails.
//
// In an ordinary build every guard is on and Off is a constant false, so the
// compiler removes the disabled branches. Only a build with the "guardtest"
// tag reads SPIKE_GUARD_OFF (see guard_test_build.go).
package guard

// Off reports whether the named guard is switched off. Always false here.
func Off(string) bool { return false }

// Disabled lists the guards switched off in this build. Always empty here.
func Disabled() []string { return nil }
