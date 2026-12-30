//go:build windows

package store

import (
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// volumeFree is the space free to the caller on dir's volume.
func volumeFree(dir string) (int64, error) {
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return 0, err
	}
	var free, total, all uint64
	if err := windows.GetDiskFreeSpaceEx(p, &free, &total, &all); err != nil {
		return 0, err
	}
	return int64(free), nil
}

// oneVolume says whether two folders lie on one volume, whose free space
// they share.
func oneVolume(a, b string) bool {
	x, err := filepath.Abs(a)
	y, yerr := filepath.Abs(b)
	return err == nil && yerr == nil && strings.EqualFold(filepath.VolumeName(x), filepath.VolumeName(y))
}
