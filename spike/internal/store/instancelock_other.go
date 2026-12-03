//go:build !(linux || darwin || freebsd || netbsd || openbsd || dragonfly || windows)

package store

// lockFile is not built for this platform: the spike takes no file lock here.
func lockFile(string) (func(), error) { return func() {}, nil }
