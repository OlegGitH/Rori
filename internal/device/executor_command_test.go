//go:build !windows

package device

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func commandInput(t *testing.T, argv ...string) json.RawMessage {
	t.Helper()
	encoded, err := json.Marshal(map[string]any{"argv": argv, "cwd": ""})
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func writeScript(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0700); err != nil {
		t.Fatal(err)
	}
}

func commandExecutor(root string, commands ...string) *Executor {
	allowed := map[string]bool{}
	for _, command := range commands {
		allowed[command] = true
	}
	return &Executor{DeviceID: "device", Workspace: root, AllowedCommands: allowed}
}

func runCommand(t *testing.T, e *Executor, ctx context.Context, argv ...string) (json.RawMessage, error) {
	t.Helper()
	return e.run(ctx, JobSpec{DeviceID: "device", Action: "command.run", Input: commandInput(t, argv...)})
}

// A job can put any file into the workspace, so a name on the allowlist must
// never select a file there.
func TestAllowedNameNeverRunsAnotherExecutable(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	marker := filepath.Join(t.TempDir(), "ran")
	writeScript(t, filepath.Join(root, "git"), ": > "+marker)
	writeScript(t, filepath.Join(root, "bin", "git"), ": > "+marker)
	writeScript(t, filepath.Join(outside, "git"), ": > "+marker)
	link := filepath.Join(outside, "link", "git")
	if err := os.MkdirAll(filepath.Dir(link), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "git"), link); err != nil {
		t.Fatal(err)
	}
	empty := t.TempDir()
	t.Chdir(root)
	for name, test := range map[string]struct{ path, argv0 string }{
		"relative path":              {empty, "./git"},
		"nested relative path":       {empty, "bin/git"},
		"absolute workspace path":    {empty, filepath.Join(root, "git")},
		"absolute path elsewhere":    {empty, filepath.Join(outside, "git")},
		"dot in PATH":                {".:" + empty, "git"},
		"empty PATH entry":           {":" + empty, "git"},
		"relative PATH entry":        {"bin:" + empty, "git"},
		"workspace in PATH":          {filepath.Join(root, "bin") + ":" + empty, "git"},
		"PATH symlink to workspace":  {filepath.Dir(link), "git"},
		"traversal to another place": {empty, "../" + filepath.Base(outside) + "/git"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("PATH", test.path)
			_, err := runCommand(t, commandExecutor(root, "git"), context.Background(), test.argv0)
			if err == nil {
				t.Errorf("%q was accepted", test.argv0)
			}
			if _, statErr := os.Stat(marker); statErr == nil {
				_ = os.Remove(marker)
				t.Errorf("%q executed an untrusted file", test.argv0)
			}
		})
	}
}

// Programs started by an allowed command search the PATH they inherit.
func TestChildProcessesDoNotInheritUntrustedPath(t *testing.T) {
	root := t.TempDir()
	writeScript(t, filepath.Join(root, "helper"), "echo untrusted")
	t.Setenv("PATH", ".:"+root+":/usr/bin:/bin")
	output, err := runCommand(t, commandExecutor(root, "sh"), context.Background(), "sh", "-c", "helper")
	if err == nil || strings.Contains(string(output), "untrusted\\n") {
		t.Fatalf("child used the workspace as PATH: %s, %v", output, err)
	}
}

func TestTimeoutBoundsBackgroundChildren(t *testing.T) {
	for name, script := range map[string]string{
		"background child holds the pipes": "sleep 8 & echo started; exit 0",
		"foreground child":                 "sleep 8 & sleep 8",
		"child ignores termination":        "trap '' TERM; echo started; sleep 8; sleep 8",
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			started := time.Now()
			_, err := runCommand(t, commandExecutor(t.TempDir(), "sh"), ctx, "sh", "-c", script)
			if elapsed := time.Since(started); elapsed > 5*time.Second {
				t.Errorf("a 1 s timeout returned after %s", elapsed.Round(time.Millisecond))
			}
			if err == nil {
				t.Fatal("interrupted command was reported as successful")
			}
		})
	}
}

func TestTimeoutIsReportedAsTimeoutAndStopsTheGroup(t *testing.T) {
	root := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	output, err := runCommand(t, commandExecutor(root, "sh"), ctx, "sh", "-c", "sleep 30 & echo $! > child; echo partial; wait")
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Errorf("timeout error = %v", err)
	}
	if !strings.Contains(string(output), "partial") {
		t.Errorf("output before the timeout was lost: %s", output)
	}
	encoded, readErr := os.ReadFile(filepath.Join(root, "child"))
	if readErr != nil {
		t.Fatal(readErr)
	}
	var pid int
	if unmarshalErr := json.Unmarshal(encoded, &pid); unmarshalErr != nil {
		t.Fatal(unmarshalErr)
	}
	for deadline := time.Now().Add(3 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if !processRunning(pid) {
			return
		}
		if time.Now().After(deadline) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
			t.Fatal("background child survived the timeout")
		}
	}
}

// processRunning treats a zombie as stopped: a container without an init
// process may never reap an orphan.
func processRunning(pid int) bool {
	if syscall.Kill(pid, 0) != nil {
		return false
	}
	stat, err := os.ReadFile(filepath.Join("/proc", string(mustJSON(pid)), "stat"))
	if err != nil {
		return true
	}
	fields := strings.Fields(string(stat[strings.LastIndexByte(string(stat), ')')+1:]))
	return len(fields) == 0 || fields[0] != "Z"
}

func mustJSON(value any) []byte {
	encoded, _ := json.Marshal(value)
	return encoded
}

func TestSensitiveFilesCannotBeReadThroughWorkspaceLinks(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("SECRET=value"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(".env", filepath.Join(root, "notes.txt")); err != nil {
		t.Fatal(err)
	}
	output, err := commandExecutor(root).run(context.Background(), JobSpec{DeviceID: "device", Action: "workspace.read", Input: json.RawMessage(`{"path":"notes.txt"}`)})
	if err == nil {
		t.Fatalf("a link exposed a protected file: %s", output)
	}
}

func TestReadRefusesSpecialFilesInsteadOfBlocking(t *testing.T) {
	root := t.TempDir()
	pipe := filepath.Join(root, "pipe")
	if err := syscall.Mkfifo(pipe, 0600); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := commandExecutor(root).run(context.Background(), JobSpec{DeviceID: "device", Action: "workspace.read", Input: json.RawMessage(`{"path":"pipe"}`)})
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("named pipe was read")
		}
	case <-time.After(2 * time.Second):
		t.Error("reading a named pipe blocked the worker")
		// Release the blocked open so the test process can finish.
		if file, err := os.OpenFile(pipe, os.O_WRONLY, 0); err == nil {
			_ = file.Close()
		}
	}
}
