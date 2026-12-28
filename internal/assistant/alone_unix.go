//go:build !windows

package assistant

import (
	"os/exec"
	"syscall"
)

// alone gives a tool a process group of its own, so that ending it ends what it started.
func alone(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
}
