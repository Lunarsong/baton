//go:build linux || darwin || freebsd

package httpapi

import (
	"time"

	"golang.org/x/sys/unix"
)

// readUsage is what the server's process has used since it started: the
// processor time of all its threads, and the memory pages it waited for the
// disk to read. false: the system did not say.
func readUsage() (usage, bool) {
	var r unix.Rusage
	if err := unix.Getrusage(unix.RUSAGE_SELF, &r); err != nil {
		return usage{}, false
	}
	return usage{cpu: time.Duration(r.Utime.Nano() + r.Stime.Nano()), diskPages: int64(r.Majflt)}, true
}
