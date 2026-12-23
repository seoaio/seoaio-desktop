package update

import (
	"errors"
	"time"

	"golang.org/x/sys/unix"
)

// awaitExit returns when the process pid has ended, or after limit. A pidfd becomes readable
// when the process ends; a process that has ended already has none.
func awaitExit(pid int, limit time.Duration) {
	fd, err := unix.PidfdOpen(pid, 0)
	if err != nil {
		return
	}
	defer func() { _ = unix.Close(fd) }()
	fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}} //nolint:gosec // G115: a descriptor fits.
	for {
		_, err := unix.Poll(fds, int(limit.Milliseconds()))
		if !errors.Is(err, unix.EINTR) {
			return
		}
	}
}
