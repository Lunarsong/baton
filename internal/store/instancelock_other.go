//go:build !(linux || darwin || freebsd || netbsd || openbsd || dragonfly || windows)

package store

// lockFile is not built for this platform: no file lock is taken here.
func lockFile(string, string) (func(), error) { return func() {}, nil }
