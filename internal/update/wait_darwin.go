package update

import (
	"errors"
	"time"

	"golang.org/x/sys/unix"
)

// awaitExit returns when the process pid has ended, or after limit. The kernel reports the
// end (kqueue); a process that has ended already cannot be watched, and that is the answer too.
func awaitExit(pid int, limit time.Duration) {
	kq, err := unix.Kqueue()
	if err != nil {
		return
	}
	defer func() { _ = unix.Close(kq) }()
	var change unix.Kevent_t
	unix.SetKevent(&change, pid, unix.EVFILT_PROC, unix.EV_ADD|unix.EV_ONESHOT)
	change.Fflags = unix.NOTE_EXIT
	events := make([]unix.Kevent_t, 1)
	timeout := unix.NsecToTimespec(limit.Nanoseconds())
	for {
		_, err := unix.Kevent(kq, []unix.Kevent_t{change}, events, &timeout)
		if !errors.Is(err, unix.EINTR) {
			return
		}
	}
}
