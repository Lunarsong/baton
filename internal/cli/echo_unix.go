//go:build darwin || dragonfly || freebsd || netbsd || openbsd || linux

package cli

import "golang.org/x/sys/unix"

// echoOff turns the terminal fd's echo off, leaving its other settings as
// they are; the caller restores the state it read before.
func echoOff(fd int) error {
	t, err := unix.IoctlGetTermios(fd, ioctlReadTermios)
	if err != nil {
		return err
	}
	t.Lflag &^= unix.ECHO
	return unix.IoctlSetTermios(fd, ioctlWriteTermios, t)
}
