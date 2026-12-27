//go:build !linux && !darwin && !freebsd

package httpapi

// readUsage: this system's figures are not read, and the slow line has none.
func readUsage() (usage, bool) { return usage{}, false }
