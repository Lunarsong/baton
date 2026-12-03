//go:build windows

package store

import (
	"errors"
	"syscall"
)

// lockFile opens path with no sharing: while the handle is open, any other
// open of the file fails with ERROR_SHARING_VIOLATION.
func lockFile(path, _ string) (func(), error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := syscall.CreateFile(p, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil,
		syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		if errors.Is(err, syscall.Errno(32)) { // ERROR_SHARING_VIOLATION
			return nil, ErrInstanceLocked
		}
		return nil, err
	}
	return func() { syscall.CloseHandle(h) }, nil
}
