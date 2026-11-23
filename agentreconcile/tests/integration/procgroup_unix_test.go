//go:build !windows

package integration

import (
	"os/exec"
	"syscall"
)

// ownProcessGroup puts the child in its own process group so that killGroup
// reaches every descendant, such as the compiler and linker behind `go build`.
func ownProcessGroup(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

func killGroup(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}
