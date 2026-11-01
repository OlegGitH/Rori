//go:build darwin || linux

package science

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestProcessGroupHelper(t *testing.T) {
	if os.Getenv("RORI_GROUP_TEST") == "parent" {
		child := exec.Command(os.Args[0], "-test.run=TestProcessGroupHelper")
		child.Env = append(os.Environ(), "RORI_GROUP_TEST=child")
		if e := child.Start(); e != nil {
			os.Exit(2)
		}
		os.WriteFile(os.Getenv("RORI_GROUP_FILE"), []byte(strconv.Itoa(child.Process.Pid)), 0600)
		time.Sleep(30 * time.Second)
		os.Exit(0)
	}
	if os.Getenv("RORI_GROUP_TEST") == "child" {
		time.Sleep(30 * time.Second)
		os.WriteFile(os.Getenv("RORI_GROUP_FILE")+"-escaped", []byte("escaped"), 0600)
		os.Exit(0)
	}
}
func TestProcessGroupCancellationKillsDescendant(t *testing.T) {
	file := filepath.Join(t.TempDir(), "child")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=TestProcessGroupHelper")
	cmd.Env = append(os.Environ(), "RORI_GROUP_TEST=parent", "RORI_GROUP_FILE="+file)
	ContainProcess(cmd)
	if e := cmd.Start(); e != nil {
		t.Fatal(e)
	}
	var pid int
	for i := 0; i < 100; i++ {
		if raw, e := os.ReadFile(file); e == nil {
			pid, _ = strconv.Atoi(string(raw))
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if pid == 0 {
		cancel()
		cmd.Wait()
		t.Fatal("child did not start")
	}
	cancel()
	if cmd.Wait() == nil {
		t.Fatal("parent not canceled")
	}
	for i := 0; i < 100; i++ {
		e := syscall.Kill(pid, 0)
		if e == syscall.ESRCH {
			return
		}
		out, _ := exec.Command("ps", "-p", strconv.Itoa(pid), "-o", "stat=").Output()
		if strings.Contains(string(out), "Z") {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("child remained active after group cancellation")
}
