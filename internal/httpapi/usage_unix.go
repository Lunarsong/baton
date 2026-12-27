//go:build linux || darwin || freebsd

package httpapi

import (
	"time"

	"golang.org/x/sys/unix"
)

// readUsage is what the server's process has used since it started: the
// processor time of all its threads, and its page faults that waited for the
// disk (a mapped file's, not the reads and writes it asks the system for).
// false: the system did not say.
func readUsage() (usage, bool) {
	var r unix.Rusage
	if err := unix.Getrusage(unix.RUSAGE_SELF, &r); err != nil {
		return usage{}, false
	}
	return usage{cpu: time.Duration(r.Utime.Nano() + r.Stime.Nano()), diskPages: int64(r.Majflt)}, true
}
