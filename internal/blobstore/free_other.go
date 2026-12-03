//go:build !linux && !darwin && !freebsd && !windows

package blobstore

import "errors"

// freeBytes is not known on this system.
func freeBytes(string) (int64, error) { return 0, errors.New("free space is not known on this system") }
