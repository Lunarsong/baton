//go:build !guardtest

package guard

// Off reports whether the guard is switched off. Always false in an ordinary
// build, so the guard's disabled branch is dead code.
func (Guard) Off() bool { return false }

// Disabled lists the guards switched off in this build. Always empty here.
func Disabled() []string { return nil }

// CheckEnv reports a BATON_GUARD_OFF entry that names no declared guard. An
// ordinary build never reads the variable, so there is nothing to report.
func CheckEnv() error { return nil }
