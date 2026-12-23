//go:build !darwin && !linux && !windows

package update

import "time"

// awaitExit cannot watch a process here: the app is built for macOS, Windows and Linux.
func awaitExit(int, time.Duration) {}
