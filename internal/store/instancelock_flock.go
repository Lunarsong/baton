//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package store

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
)

// lockFile takes an exclusive, non-blocking flock on path and writes holder
// into the file. The lock is held by the open file and ends when it is
// closed, or when the process exits. Refused, it names the holder the file
// records.
func lockFile(path, holder string) (func(), error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		var b [200]byte
		n, _ := f.ReadAt(b[:], 0)
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			if who := strings.TrimSpace(string(b[:n])); who != "" {
				return nil, fmt.Errorf("%w (held by %s)", ErrInstanceLocked, who)
			}
			return nil, ErrInstanceLocked
		}
		return nil, err
	}
	if err := f.Truncate(0); err == nil {
		_, _ = f.WriteAt([]byte(holder+"\n"), 0)
	}
	return func() { f.Close() }, nil
}
