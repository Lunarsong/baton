//go:build !(linux || darwin || freebsd || netbsd || openbsd || dragonfly || windows)

package cli

// tryLock takes no lock on this platform.
func tryLock(string) (func(), bool, error) { return func() {}, false, nil }
