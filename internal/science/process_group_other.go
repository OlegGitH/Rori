//go:build !darwin && !linux

package science

import "os/exec"

const ProcessContainmentSupported = false

// API measurements remain disabled where group containment is not implemented.
func ContainProcess(cmd *exec.Cmd) {}
