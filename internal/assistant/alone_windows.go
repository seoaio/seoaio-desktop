package assistant

import (
	"os/exec"
	"syscall"
)

// noWindow is CREATE_NO_WINDOW: the tools are programs of the console, which would show one.
const noWindow = 0x08000000

func alone(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: noWindow}
}
