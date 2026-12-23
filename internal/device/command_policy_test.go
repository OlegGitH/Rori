//go:build !windows

package device

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAllowCommandsKeepsValidEntriesAndExplainsOthers(t *testing.T) {
	allowed, err := AllowCommands([]string{"git", " go ", "", "/opt/tools/../lint"})
	if err != nil || len(allowed) != 3 || !allowed["git"] || !allowed["go"] || !allowed["/opt/lint"] {
		t.Fatalf("allowlist = %v, %v", allowed, err)
	}
	allowed, err = AllowCommands([]string{"git", "./lint", "bin/test", ".."})
	if err == nil || !strings.Contains(err.Error(), `"./lint"`) || !strings.Contains(err.Error(), `"bin/test"`) {
		t.Fatalf("error = %v", err)
	}
	if len(allowed) != 1 || !allowed["git"] {
		t.Fatalf("allowlist = %v", allowed)
	}
}

func TestAbsoluteAllowlistEntryPermitsExactlyThatFile(t *testing.T) {
	root, tools, other := t.TempDir(), t.TempDir(), t.TempDir()
	tool := filepath.Join(tools, "tool")
	writeScript(t, tool, "echo right")
	writeScript(t, filepath.Join(other, "tool"), "echo wrong")
	t.Setenv("PATH", other)
	e := commandExecutor(root, tool)
	for _, argv0 := range []string{tool, "tool"} {
		output, err := runCommand(t, e, context.Background(), argv0)
		if err != nil || !strings.Contains(string(output), `right\n`) {
			t.Errorf("%s = %s, %v", argv0, output, err)
		}
	}
	for _, argv0 := range []string{filepath.Join(other, "tool"), tools + "/../" + filepath.Base(tools) + "/tool", "./tool"} {
		if output, err := runCommand(t, e, context.Background(), argv0); err == nil {
			t.Errorf("%s was accepted: %s", argv0, output)
		}
	}
	second := commandExecutor(root, tool, filepath.Join(other, "tool"))
	if _, err := runCommand(t, second, context.Background(), "tool"); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Errorf("ambiguous name = %v", err)
	}
	inside := filepath.Join(root, "tool")
	writeScript(t, inside, "echo workspace")
	if _, err := runCommand(t, commandExecutor(root, inside), context.Background(), inside); err == nil || !strings.Contains(err.Error(), "inside the device workspace") {
		t.Errorf("workspace executable = %v", err)
	}
}

func TestExecutorEnforcesEnrolledCapabilities(t *testing.T) {
	e := commandExecutor(t.TempDir(), "sh")
	e.Capabilities = []string{"system.info"}
	if _, err := e.run(context.Background(), JobSpec{DeviceID: "device", Action: "system.info"}); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"workspace.list", "workspace.read", "command.run"} {
		if _, err := e.run(context.Background(), JobSpec{DeviceID: "device", Action: action, Input: json.RawMessage(`{}`)}); err == nil || !strings.Contains(err.Error(), "not granted") {
			t.Errorf("%s = %v", action, err)
		}
	}
}

func TestCanceledAndDetachedCommandsAreReported(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(200*time.Millisecond, cancel)
	if _, err := runCommand(t, commandExecutor(t.TempDir(), "sh"), ctx, "sh", "-c", "sleep 8"); err == nil || !strings.Contains(err.Error(), "canceled") {
		t.Errorf("cancellation = %v", err)
	}
	output, err := runCommand(t, commandExecutor(t.TempDir(), "sh"), context.Background(), "sh", "-c", "sleep 8 & echo done")
	if err == nil || !strings.Contains(err.Error(), "background processes") || !strings.Contains(string(output), `done\n`) {
		t.Errorf("detached child = %s, %v", output, err)
	}
}

func TestListingReportsTruncationExactly(t *testing.T) {
	root := t.TempDir()
	list := func() bool {
		output, err := commandExecutor(root).run(context.Background(), JobSpec{DeviceID: "device", Action: "workspace.list"})
		if err != nil {
			t.Fatal(err)
		}
		var result struct {
			Truncated bool `json:"truncated"`
		}
		if err = json.Unmarshal(output, &result); err != nil {
			t.Fatal(err)
		}
		return result.Truncated
	}
	for i := range 501 {
		if i == 500 && list() {
			t.Error("a complete listing of 500 entries was reported as truncated")
		}
		if err := os.WriteFile(filepath.Join(root, "file-"+string(mustJSON(i))), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if !list() {
		t.Error("a cut listing was reported as complete")
	}
}
