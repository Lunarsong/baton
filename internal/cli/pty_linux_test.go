package cli_test

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// ioctlGetTermios reads a terminal's settings on Linux.
const ioctlGetTermios = unix.TCGETS

// openPTY opens a pseudo-terminal through /dev/ptmx, returning its
// controlling end and the path of its terminal end.
func openPTY() (*os.File, string, error) {
	m, err := os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		return nil, "", err
	}
	fd := int(m.Fd())
	if err := unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err != nil {
		m.Close()
		return nil, "", fmt.Errorf("unlock: %w", err)
	}
	n, err := unix.IoctlGetInt(fd, unix.TIOCGPTN)
	if err != nil {
		m.Close()
		return nil, "", fmt.Errorf("number: %w", err)
	}
	return m, fmt.Sprintf("/dev/pts/%d", n), nil
}
