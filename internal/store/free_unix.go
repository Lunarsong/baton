//go:build linux || darwin || freebsd

package store

import "golang.org/x/sys/unix"

// volumeFree is the space free to an unprivileged writer on dir's volume.
func volumeFree(dir string) (int64, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(dir, &st); err != nil {
		return 0, err
	}
	return int64(st.Bavail) * int64(st.Bsize), nil
}

// oneVolume says whether two folders lie on one volume, whose free space
// they share.
func oneVolume(a, b string) bool {
	var x, y unix.Stat_t
	return unix.Stat(a, &x) == nil && unix.Stat(b, &y) == nil && x.Dev == y.Dev
}
