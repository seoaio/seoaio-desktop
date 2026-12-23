package update

import (
	"time"

	"golang.org/x/sys/windows"
)

// awaitExit returns when the process pid has ended, or after limit. A process that has ended
// already cannot be opened, and that is the answer too.
func awaitExit(pid int, limit time.Duration) {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid)) //nolint:gosec // G115: a process id fits.
	if err != nil {
		return
	}
	defer func() { _ = windows.CloseHandle(h) }()
	_, _ = windows.WaitForSingleObject(h, uint32(limit.Milliseconds())) //nolint:gosec // G115: thirty seconds fit.
}
