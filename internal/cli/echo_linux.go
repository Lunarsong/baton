//go:build linux

package cli

import "golang.org/x/sys/unix"

// The requests that read and write a terminal's settings here.
const (
	ioctlReadTermios  = unix.TCGETS
	ioctlWriteTermios = unix.TCSETS
)
