//go:build !windows

package integration

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func processGone(pid int) bool {
	return syscall.Kill(pid, 0) == syscall.ESRCH
}

func waitForPIDFile(t *testing.T, path string) int {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if b, err := os.ReadFile(path); err == nil {
			if pid, convErr := strconv.Atoi(strings.TrimSpace(string(b))); convErr == nil {
				return pid
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the child never reported its process ID")
	return 0
}

func waitUntilGone(t *testing.T, pid int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if processGone(pid) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("process %d is still running", pid)
}

// A timeout must reach the compiler and linker behind `go build`, not only the
// go command itself; otherwise they keep using the CPU and disk after the test.
func TestRunBoundedKillsDescendantsOnTimeout(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	cmd := helperCommand("hang-with-child", "AR_HELPER_PID="+pidFile)
	done := make(chan error, 1)
	go func() { _, err := runBounded(cmd, 1500*time.Millisecond); done <- err }()
	child := waitForPIDFile(t, pidFile)
	if processGone(child) {
		t.Fatal("the grandchild should be alive before the timeout")
	}
	if err := <-done; err == nil {
		t.Fatal("expected a timeout")
	}
	waitUntilGone(t, child)
}

// A test that fails half way must not leave a worker or API process behind.
func TestManagedProcessIsKilledWhenTheTestEnds(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	var childPID int
	t.Run("owner", func(t *testing.T) {
		p := startProcessFromCommand(t, helperCommand("hang-with-child", "AR_HELPER_PID="+pidFile))
		childPID = waitForPIDFile(t, pidFile)
		if processGone(p.cmd.Process.Pid) {
			t.Fatal("the process should be running while its test runs")
		}
	})
	// The subtest has returned, so its cleanup has run.
	waitUntilGone(t, childPID)
}
