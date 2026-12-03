//go:build !(darwin || dragonfly || freebsd || netbsd || openbsd || linux)

package cli

// echoOff leaves the terminal as it is here. Windows' console echoes what
// is typed only while a read asks for it, so nothing typed between two
// reads is shown.
func echoOff(int) error { return nil }
