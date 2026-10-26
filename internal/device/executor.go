package device

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

const maxOutput = 1 << 20

type Executor struct {
	DeviceID        string
	Workspace       string
	AllowedCommands map[string]bool
	PrivateKey      ed25519.PrivateKey
}

func (e *Executor) Execute(ctx context.Context, spec JobSpec) (SignedReceipt, error) {
	started := time.Now().UTC()
	output, runErr := e.run(ctx, spec)
	status, reason := "completed", ""
	if runErr != nil {
		status, reason = "failed", runErr.Error()
	}
	payload := ReceiptPayload{JobID: spec.JobID, DeviceID: e.DeviceID, Action: spec.Action, Status: status, Output: output, Error: reason, StartedAt: started, EndedAt: time.Now().UTC()}
	return Sign(e.PrivateKey, payload)
}

func (e *Executor) run(ctx context.Context, spec JobSpec) (json.RawMessage, error) {
	if spec.DeviceID != e.DeviceID {
		return nil, errors.New("job was assigned to another device")
	}
	switch spec.Action {
	case "system.info":
		hostname, err := os.Hostname()
		if err != nil {
			return nil, err
		}
		return marshal(map[string]any{"hostname": hostname, "os": runtime.GOOS, "architecture": runtime.GOARCH, "cpus": runtime.NumCPU(), "worker_version": Version})
	case "workspace.list":
		var in struct {
			Path string `json:"path"`
		}
		if err := strict(spec.Input, &in); err != nil {
			return nil, err
		}
		path, err := e.safePath(in.Path)
		if err != nil {
			return nil, err
		}
		entries, err := os.ReadDir(path)
		if err != nil {
			return nil, err
		}
		if len(entries) > 500 {
			entries = entries[:500]
		}
		result := make([]map[string]any, 0, len(entries))
		for _, entry := range entries {
			if deniedWorkspacePath(filepath.Join(in.Path, entry.Name())) {
				continue
			}
			info, err := entry.Info()
			if err != nil {
				return nil, err
			}
			result = append(result, map[string]any{"name": entry.Name(), "directory": entry.IsDir(), "size": info.Size(), "modified_at": info.ModTime().UTC()})
		}
		return marshal(map[string]any{"path": in.Path, "entries": result, "truncated": len(entries) == 500})
	case "workspace.read":
		var in struct {
			Path     string `json:"path"`
			MaxBytes int64  `json:"max_bytes"`
		}
		if err := strict(spec.Input, &in); err != nil {
			return nil, err
		}
		if in.MaxBytes == 0 {
			in.MaxBytes = 256 << 10
		}
		if in.MaxBytes < 1 || in.MaxBytes > maxOutput {
			return nil, errors.New("max_bytes must be between 1 and 1048576")
		}
		path, err := e.safePath(in.Path)
		if err != nil {
			return nil, err
		}
		file, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer file.Close()
		data, err := io.ReadAll(io.LimitReader(file, in.MaxBytes+1))
		if err != nil {
			return nil, err
		}
		truncated := int64(len(data)) > in.MaxBytes
		if truncated {
			data = data[:in.MaxBytes]
		}
		return marshal(map[string]any{"path": in.Path, "content": string(data), "truncated": truncated})
	case "command.run":
		return e.command(ctx, spec.Input)
	default:
		return nil, errors.New("unsupported device action")
	}
}

func (e *Executor) command(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
	var in struct {
		Argv []string `json:"argv"`
		CWD  string   `json:"cwd"`
	}
	if err := strict(raw, &in); err != nil {
		return nil, err
	}
	if len(in.Argv) == 0 || len(in.Argv) > 64 {
		return nil, errors.New("argv must contain 1-64 arguments")
	}
	command := filepath.Base(in.Argv[0])
	if !e.AllowedCommands[command] {
		return nil, fmt.Errorf("command %q is not in the device allowlist", command)
	}
	for _, arg := range in.Argv {
		if strings.ContainsRune(arg, 0) || len(arg) > 16<<10 {
			return nil, errors.New("invalid command argument")
		}
	}
	cwd, err := e.safePath(in.CWD)
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, in.Argv[0], in.Argv[1:]...)
	cmd.Dir = cwd
	cmd.Env = safeEnvironment()
	var stdout, stderr limitedBuffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	exitCode := 0
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			exitCode = exit.ExitCode()
		} else {
			return nil, err
		}
	}
	output, marshalErr := marshal(map[string]any{"argv": in.Argv, "cwd": in.CWD, "exit_code": exitCode, "stdout": stdout.String(), "stderr": stderr.String(), "truncated": stdout.truncated || stderr.truncated})
	if marshalErr != nil {
		return nil, marshalErr
	}
	if exitCode != 0 {
		return output, fmt.Errorf("command exited with status %d", exitCode)
	}
	return output, nil
}

func (e *Executor) safePath(relative string) (string, error) {
	if filepath.IsAbs(relative) || deniedWorkspacePath(relative) {
		return "", errors.New("path is outside the device workspace policy")
	}
	root, err := filepath.Abs(e.Workspace)
	if err != nil {
		return "", err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("workspace unavailable: %w", err)
	}
	target := filepath.Join(root, filepath.Clean("/"+relative))
	target, err = filepath.EvalSymlinks(target)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errors.New("path escapes the configured workspace")
	}
	return target, nil
}

func deniedWorkspacePath(relative string) bool {
	cleaned := filepath.ToSlash(filepath.Clean(relative))
	if cleaned == "." {
		return false
	}
	for _, component := range strings.Split(cleaned, "/") {
		lower := strings.ToLower(component)
		if lower == ".git" || lower == ".paro" || lower == ".ssh" || lower == ".aws" || lower == ".gnupg" || lower == ".env" || strings.HasPrefix(lower, ".env.") || lower == "id_rsa" || lower == "id_ed25519" || strings.HasSuffix(lower, ".pem") || strings.HasSuffix(lower, ".key") {
			return true
		}
	}
	return false
}

func strict(raw []byte, target any) error {
	if len(raw) == 0 {
		raw = []byte("{}")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("invalid action input: %w", err)
	}
	if decoder.Decode(new(any)) != io.EOF {
		return errors.New("invalid action input")
	}
	return nil
}

func marshal(value any) (json.RawMessage, error) {
	encoded, err := json.Marshal(value)
	return json.RawMessage(encoded), err
}

func safeEnvironment() []string {
	allowed := map[string]bool{"HOME": true, "LANG": true, "LC_ALL": true, "PATH": true, "TMPDIR": true, "USER": true}
	values := make([]string, 0, len(allowed))
	for _, item := range os.Environ() {
		name, _, _ := strings.Cut(item, "=")
		if allowed[name] {
			values = append(values, item)
		}
	}
	sort.Strings(values)
	return values
}

type limitedBuffer struct {
	bytes.Buffer
	truncated bool
}

func (b *limitedBuffer) Write(value []byte) (int, error) {
	original := len(value)
	remaining := maxOutput - b.Len()
	if remaining <= 0 {
		b.truncated = true
		return original, nil
	}
	if len(value) > remaining {
		value = value[:remaining]
		b.truncated = true
	}
	_, _ = b.Buffer.Write(value)
	return original, nil
}
