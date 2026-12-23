//go:build !windows

package device

import (
	"os/exec"
	"syscall"
)

type processGroup struct{ cmd *exec.Cmd }

// newProcessGroup makes cancellation reach every process the command started,
// not only the first one. A process that deliberately opens a new session
// leaves the group; WaitDelay still bounds how long the job waits for it.
func newProcessGroup(cmd *exec.Cmd) (*processGroup, error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
	return &processGroup{cmd: cmd}, nil
}

func (g *processGroup) started() error { return nil }

// stop ends whatever is left of the group.
func (g *processGroup) stop() {
	if g.cmd.Process != nil {
		_ = syscall.Kill(-g.cmd.Process.Pid, syscall.SIGKILL)
	}
}
