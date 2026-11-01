//go:build darwin || linux

package science

import (
	"os"
	"os/exec"
	"syscall"
)

const ProcessContainmentSupported = true

// ContainProcess gives a runner and all its children their own process group.
// Context cancellation terminates exactly that group, never host services.
func ContainProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return os.ErrProcessDone
		}
		e := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if e == syscall.ESRCH {
			return os.ErrProcessDone
		}
		return e
	}
}
