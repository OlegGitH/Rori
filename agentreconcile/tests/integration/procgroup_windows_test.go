//go:build windows

package integration

import "os/exec"

// Windows has no process groups in this sense; killing the child is the
// best available cleanup.
func ownProcessGroup(*exec.Cmd) {}

func killGroup(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}
