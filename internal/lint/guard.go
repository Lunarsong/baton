//go:build !guardtest

package lint

// guardOff reports whether the named guard is switched off. In an ordinary
// build every guard is on, so it is always false and the compiler drops the
// disabled branches. Only a build with the guardtest tag reads
// BATON_GUARD_OFF (guard_guardtest.go), as internal/guard does.
func guardOff(string) bool { return false }
