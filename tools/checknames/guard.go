//go:build !guardtest

package main

// guardOff reports whether the named guard is switched off. In an ordinary
// build every guard is on, so it is always false and the compiler drops the
// disabled branches. Only a build with the guardtest tag reads
// BATON_GUARD_OFF (guard_guardtest.go), as internal/guard does.
func guardOff(string) bool { return false }

// checkGuardEnv has nothing to check in an ordinary build, which never reads
// BATON_GUARD_OFF.
func checkGuardEnv() error { return nil }
