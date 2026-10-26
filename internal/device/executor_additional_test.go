package device

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestValidCapabilitiesCanonicalizesAndRejects(t *testing.T) {
	got, err := ValidCapabilities([]string{" workspace.read ", "system.info", "workspace.read"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"system.info", "workspace.read"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("capabilities = %v; want %v", got, want)
	}
	if _, err = ValidCapabilities(nil); err == nil {
		t.Fatal("empty capabilities accepted")
	}
	if _, err = ValidCapabilities([]string{"secrets.read"}); err == nil {
		t.Fatal("unknown capability accepted")
	}
}

func TestWorkspaceListingFiltersSensitiveRecords(t *testing.T) {
	_, private, _ := GenerateKey()
	root := t.TempDir()
	for _, name := range []string{"visible.txt", ".env", "private.pem"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(root, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	executor := Executor{DeviceID: "device", Workspace: root, PrivateKey: private}
	output, err := executor.run(context.Background(), JobSpec{DeviceID: "device", Action: "workspace.list", Input: json.RawMessage(`{"path":""}`)})
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(output, []byte(".env")) || bytes.Contains(output, []byte("private.pem")) || bytes.Contains(output, []byte(".git")) {
		t.Fatalf("sensitive entry leaked: %s", output)
	}
	if !bytes.Contains(output, []byte("visible.txt")) {
		t.Fatalf("visible entry missing: %s", output)
	}
}

func TestCommandFailureReturnsBoundedDiagnosticOutput(t *testing.T) {
	if testing.Short() {
		t.Skip("executes the platform shell")
	}
	_, private, _ := GenerateKey()
	root := t.TempDir()
	executor := Executor{DeviceID: "device", Workspace: root, AllowedCommands: map[string]bool{"sh": true}, PrivateKey: private}
	output, err := executor.run(context.Background(), JobSpec{DeviceID: "device", Action: "command.run", Input: json.RawMessage(`{"argv":["sh","-c","printf visible; printf diagnostic >&2; exit 7"],"cwd":""}`)})
	if err == nil {
		t.Fatal("non-zero command reported success")
	}
	var result struct {
		ExitCode       int `json:"exit_code"`
		Stdout, Stderr string
		Truncated      bool `json:"truncated"`
	}
	if decodeErr := json.Unmarshal(output, &result); decodeErr != nil {
		t.Fatal(decodeErr)
	}
	if result.ExitCode != 7 || result.Stdout != "visible" || result.Stderr != "diagnostic" || result.Truncated {
		t.Fatalf("result = %+v", result)
	}
}

func TestEnvironmentAndOutputBounds(t *testing.T) {
	t.Setenv("JARVIS_API_TOKEN", "must-not-leak")
	t.Setenv("LANG", "C")
	joined := string(bytes.Join(func() [][]byte {
		values := safeEnvironment()
		out := make([][]byte, len(values))
		for i := range values {
			out[i] = []byte(values[i])
		}
		return out
	}(), []byte{'\n'}))
	if strings.Contains(joined, "JARVIS_API_TOKEN") || !strings.Contains(joined, "LANG=C") {
		t.Fatalf("safe environment = %q", joined)
	}
	var buffer limitedBuffer
	payload := bytes.Repeat([]byte{'x'}, maxOutput+100)
	written, err := buffer.Write(payload)
	if err != nil || written != len(payload) || buffer.Len() != maxOutput || !buffer.truncated {
		t.Fatalf("limited buffer = written %d len %d truncated %v err %v", written, buffer.Len(), buffer.truncated, err)
	}
	if written, err = buffer.Write([]byte("more")); err != nil || written != 4 || buffer.Len() != maxOutput {
		t.Fatalf("full buffer write = %d %v", written, err)
	}
}

func TestExecutorSignsFailuresAndTruncatesReads(t *testing.T) {
	public, private, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err = os.WriteFile(filepath.Join(root, "large.txt"), []byte("abcdef"), 0600); err != nil {
		t.Fatal(err)
	}
	executor := Executor{DeviceID: "device-1", Workspace: root, PrivateKey: private}
	receipt, err := executor.Execute(context.Background(), JobSpec{JobID: "job-1", DeviceID: "other-device", Action: "system.info", Input: json.RawMessage(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	payload, err := Verify(public, receipt)
	if err != nil {
		t.Fatal(err)
	}
	if payload.Status != "failed" || payload.Error != "job was assigned to another device" {
		t.Fatalf("payload = %+v", payload)
	}

	output, err := executor.run(context.Background(), JobSpec{DeviceID: "device-1", Action: "workspace.read", Input: json.RawMessage(`{"path":"large.txt","max_bytes":3}`)})
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		Content   string `json:"content"`
		Truncated bool   `json:"truncated"`
	}
	if err = json.Unmarshal(output, &result); err != nil {
		t.Fatal(err)
	}
	if result.Content != "abc" || !result.Truncated {
		t.Fatalf("read = %+v", result)
	}
	if _, err = executor.run(context.Background(), JobSpec{DeviceID: "device-1", Action: "workspace.read", Input: json.RawMessage(`{"path":"large.txt","unexpected":true}`)}); err == nil {
		t.Fatal("unknown input field accepted")
	}
}
