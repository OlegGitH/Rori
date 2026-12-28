package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/OlegGitH/Rori/internal/device"
	"github.com/OlegGitH/Rori/internal/envcompat"
	"github.com/OlegGitH/Rori/internal/terminal"
)

type config struct {
	DeviceID           string   `json:"device_id"`
	Name               string   `json:"name"`
	ServerURL          string   `json:"server_url"`
	TemporalAddress    string   `json:"temporal_address,omitempty"` // legacy v0.1 configuration
	TemporalNamespace  string   `json:"temporal_namespace,omitempty"`
	TemporalAPIKey     string   `json:"temporal_api_key,omitempty"`
	TemporalServerName string   `json:"temporal_server_name,omitempty"`
	Workspace          string   `json:"workspace"`
	Capabilities       []string `json:"capabilities"`
	AllowedCommands    []string `json:"allowed_commands"`
	PrivateKey         string   `json:"private_key"`
}

func main() {
	envcompat.Apply()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "rori-device:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out, errOut io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: rori-device enroll|install|run")
	}
	switch args[0] {
	case "enroll":
		return enroll(ctx, args[1:], out, errOut)
	case "run":
		return runWorker(ctx, args[1:], errOut)
	case "install":
		return install(ctx, args[1:], out, errOut)
	default:
		return errors.New("usage: rori-device enroll|install|run")
	}
}

func defaultConfigPath() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(windowsDataDir(), "device.json")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ".jarvis-device.json"
	}
	return filepath.Join(home, ".jarvis", "device.json")
}

func enroll(ctx context.Context, args []string, out, errOut io.Writer) error {
	flags := flag.NewFlagSet("enroll", flag.ContinueOnError)
	flags.SetOutput(errOut)
	hostname, _ := os.Hostname()
	cwd, _ := os.Getwd()
	server := flags.String("server", value("RORI_API_URL", "http://127.0.0.1:8080"), "Rori API URL")
	name := flags.String("name", hostname, "device display name")
	workspace := flags.String("workspace", cwd, "only directory exposed to device jobs")
	capabilities := flags.String("capabilities", "system.info,workspace.list,workspace.read", "comma-separated capability grants")
	commands := flags.String("allow-command", "", "comma-separated executables allowed for command.run: names found in PATH, or absolute paths")
	path := flags.String("config", defaultConfigPath(), "protected device config path")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected enrollment arguments")
	}
	root, err := filepath.Abs(*workspace)
	if err != nil {
		return err
	}
	if info, statErr := os.Stat(root); statErr != nil || !info.IsDir() {
		return errors.New("workspace must be an existing directory")
	}
	grants, err := device.ValidCapabilities(split(*capabilities))
	if err != nil {
		return err
	}
	allowedCommands := split(*commands)
	if len(allowedCommands) > 0 && !contains(grants, "command.run") {
		return errors.New("-allow-command requires the command.run capability")
	}
	if _, err = device.AllowCommands(allowedCommands); err != nil {
		return err
	}
	if err = requireNoConfig(*path); err != nil {
		return err
	}
	public, private, err := device.GenerateKey()
	if err != nil {
		return err
	}
	client, err := terminal.New(*server, os.Getenv("RORI_API_TOKEN"))
	if err != nil {
		return err
	}
	response, err := client.Do(ctx, http.MethodPost, "/v1/devices", "", map[string]any{
		"name": *name, "hostname": hostname, "platform": runtime.GOOS + "/" + runtime.GOARCH,
		"version": device.Version, "capabilities": grants, "public_key": base64.RawStdEncoding.EncodeToString(public),
	})
	if err != nil {
		return err
	}
	var registered struct {
		ID             string `json:"id"`
		Ref            string `json:"ref"`
		TaskQueue      string `json:"task_queue"`
		KeyFingerprint string `json:"key_fingerprint"`
	}
	if err = json.Unmarshal(response, &registered); err != nil {
		return err
	}
	if registered.ID == "" {
		return errors.New("registration response did not contain a device ID")
	}
	encodedPrivateKey, err := encodePrivateKey(private)
	if err != nil {
		return err
	}
	configuration := config{
		DeviceID: registered.ID, Name: *name, ServerURL: strings.TrimRight(*server, "/"),
		Workspace: root, Capabilities: grants,
		AllowedCommands: allowedCommands, PrivateKey: encodedPrivateKey,
	}
	if err = writeConfig(*path, configuration); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "Enrolled %s (%s)\nDevice ID: %s\nTask queue: %s\nKey: %s\nConfig: %s\n", *name, registered.Ref, registered.ID, registered.TaskQueue, registered.KeyFingerprint, *path)
	return err
}

func install(ctx context.Context, args []string, out, errOut io.Writer) error {
	flags := flag.NewFlagSet("install", flag.ContinueOnError)
	flags.SetOutput(errOut)
	enrollmentPath := flags.String("enrollment", "", "downloaded Rori enrollment document")
	configPath := flags.String("config", defaultConfigPath(), "protected device config path")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *enrollmentPath == "" && flags.NArg() == 1 {
		*enrollmentPath = flags.Arg(0)
	} else if flags.NArg() != 0 {
		return errors.New("usage: rori-device install -enrollment connection.json")
	}
	if *enrollmentPath == "" {
		return errors.New("-enrollment is required")
	}
	documentBytes, err := os.ReadFile(*enrollmentPath)
	if err != nil {
		return err
	}
	var document device.EnrollmentDocument
	decoder := json.NewDecoder(bytes.NewReader(documentBytes))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&document); err != nil || decoder.Decode(new(any)) != io.EOF {
		return errors.New("invalid enrollment document")
	}
	if document.EnrollmentID == "" || document.Code == "" || document.ServerURL == "" || !document.ExpiresAt.After(time.Now().UTC()) {
		return errors.New("enrollment is invalid or expired")
	}
	grants, err := device.ValidCapabilities(document.Capabilities)
	if err != nil {
		return err
	}
	// The enrollment code works once, so check before spending it.
	if err = requireNoConfig(*configPath); err != nil {
		return err
	}
	workspace, err := expandWorkspace(document.Workspace)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(workspace, 0700); err != nil {
		return fmt.Errorf("create workspace: %w", err)
	}
	public, private, err := device.GenerateKey()
	if err != nil {
		return err
	}
	hostname, _ := os.Hostname()
	body, err := json.Marshal(map[string]string{
		"enrollment_id": document.EnrollmentID,
		"code":          document.Code,
		"hostname":      hostname,
		"platform":      runtime.GOOS + "/" + runtime.GOARCH,
		"version":       device.Version,
		"public_key":    base64.RawStdEncoding.EncodeToString(public),
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(document.ServerURL, "/")+"/v1/device/enroll", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	response, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(response.Body, 64<<10))
	if err != nil {
		return err
	}
	if response.StatusCode != http.StatusCreated {
		return fmt.Errorf("enrollment failed with %s: %s", response.Status, strings.TrimSpace(string(responseBody)))
	}
	var registered struct {
		ID             string `json:"id"`
		Ref            string `json:"ref"`
		TaskQueue      string `json:"task_queue"`
		KeyFingerprint string `json:"key_fingerprint"`
		Status         string `json:"status"`
	}
	if err = json.Unmarshal(responseBody, &registered); err != nil || registered.ID == "" {
		return errors.New("invalid enrollment response")
	}
	encodedPrivateKey, err := encodePrivateKey(private)
	if err != nil {
		return err
	}
	configuration := config{
		DeviceID: registered.ID, Name: document.Name, ServerURL: strings.TrimRight(document.ServerURL, "/"),
		Workspace: workspace, Capabilities: grants, PrivateKey: encodedPrivateKey,
	}
	if err = writeConfig(*configPath, configuration); err != nil {
		return err
	}
	_ = os.Remove(*enrollmentPath)
	binary, err := installBinary()
	if err != nil {
		return err
	}
	if err = installUserService(ctx, binary, *configPath, workspace); err != nil {
		return fmt.Errorf("device enrolled as %s but service installation failed: %w; run %s run -config %s", registered.Ref, err, binary, *configPath)
	}
	_, err = fmt.Fprintf(out, "Installed %s (%s)\nStatus: %s — activate it in Rori Computer Agents\nFingerprint: %s\nService binary: %s\nConfig: %s\n", document.Name, registered.Ref, registered.Status, registered.KeyFingerprint, binary, *configPath)
	return err
}

func requireNoConfig(path string) error {
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("device config %s already exists; move it before enrolling a new identity", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func writeConfig(path string, configuration config) error {
	// The device key is meant to be stored here, in a file only its owner can read.
	encoded, err := json.MarshalIndent(configuration, "", "  ") // #nosec G117
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	if err = requireNoConfig(path); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = file.Write(append(encoded, '\n'))
	return errors.Join(err, file.Close())
}

func expandWorkspace(value string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if value == "~" {
		value = home
	} else if strings.HasPrefix(value, "~/") {
		value = filepath.Join(home, strings.TrimPrefix(value, "~/"))
	}
	return filepath.Abs(value)
}

func installBinary() (string, error) {
	source, err := os.Executable()
	if err != nil {
		return "", err
	}
	destination, err := installedBinaryPath()
	if err != nil {
		return "", err
	}
	if err = os.MkdirAll(filepath.Dir(destination), 0700); err != nil {
		return "", err
	}
	source, _ = filepath.EvalSymlinks(source)
	if source == destination {
		return destination, nil
	}
	input, err := os.Open(source)
	if err != nil {
		return "", err
	}
	defer input.Close()
	temporary := destination + ".new"
	// This is the program itself, so it must be executable.
	output, err := os.OpenFile(temporary, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0755) // #nosec G302
	if err != nil {
		return "", err
	}
	_, copyErr := io.Copy(output, input)
	closeErr := output.Close()
	if copyErr != nil {
		return "", copyErr
	}
	if closeErr != nil {
		return "", closeErr
	}
	if err = os.Rename(temporary, destination); err != nil {
		return "", err
	}
	return destination, nil
}

func installUserService(ctx context.Context, binary, configPath, workspace string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	switch runtime.GOOS {
	case "darwin":
		label := "com.paro.jarvis-device"
		logs := filepath.Join(home, ".local", "state", "jarvis")
		if err = os.MkdirAll(logs, 0700); err != nil {
			return err
		}
		path := filepath.Join(home, "Library", "LaunchAgents", label+".plist")
		if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return err
		}
		plist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict><key>Label</key><string>` + label + `</string><key>ProgramArguments</key><array><string>` + html.EscapeString(binary) + `</string><string>run</string><string>-config</string><string>` + html.EscapeString(configPath) + `</string></array><key>WorkingDirectory</key><string>` + html.EscapeString(workspace) + `</string><key>ProcessType</key><string>Background</string><key>RunAtLoad</key><true/><key>KeepAlive</key><true/><key>ThrottleInterval</key><integer>5</integer><key>StandardOutPath</key><string>` + html.EscapeString(filepath.Join(logs, "device.log")) + `</string><key>StandardErrorPath</key><string>` + html.EscapeString(filepath.Join(logs, "device-error.log")) + `</string></dict></plist>
`
		if err = os.WriteFile(path, []byte(plist), 0600); err != nil {
			return err
		}
		domain := fmt.Sprintf("gui/%d", os.Getuid())
		_ = exec.CommandContext(ctx, "launchctl", "bootout", domain+"/"+label).Run()
		_ = exec.CommandContext(ctx, "launchctl", "enable", domain+"/"+label).Run()
		if output, commandErr := exec.CommandContext(ctx, "launchctl", "bootstrap", domain, path).CombinedOutput(); commandErr != nil {
			return fmt.Errorf("launchctl bootstrap: %s", strings.TrimSpace(string(output)))
		}
		if output, commandErr := exec.CommandContext(ctx, "launchctl", "print", domain+"/"+label).CombinedOutput(); commandErr != nil {
			return fmt.Errorf("launchctl did not load the computer agent: %s", strings.TrimSpace(string(output)))
		}
		return nil
	case "linux":
		path := filepath.Join(home, ".config", "systemd", "user", "jarvis-device.service")
		if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return err
		}
		unit, err := systemdUnit(binary, configPath, workspace)
		if err != nil {
			return err
		}
		if err = os.WriteFile(path, []byte(unit), 0600); err != nil {
			return err
		}
		if output, commandErr := exec.CommandContext(ctx, "systemctl", "--user", "daemon-reload").CombinedOutput(); commandErr != nil {
			return fmt.Errorf("systemctl daemon-reload: %s", strings.TrimSpace(string(output)))
		}
		if output, commandErr := exec.CommandContext(ctx, "systemctl", "--user", "enable", "--now", "jarvis-device.service").CombinedOutput(); commandErr != nil {
			return fmt.Errorf("systemctl enable: %s", strings.TrimSpace(string(output)))
		}
		return nil
	case "windows":
		return installWindowsService(ctx, binary, configPath, workspace)
	default:
		return fmt.Errorf("automatic service installation is unsupported on %s", runtime.GOOS)
	}
}

func systemdUnit(binary, configPath, workspace string) (string, error) {
	if strings.ContainsFunc(binary+configPath+workspace, unicode.IsControl) {
		return "", errors.New("paths with control characters cannot be used in a systemd unit")
	}
	// WorkingDirectory takes the rest of the line literally: systemd rejects the
	// whole unit when the path is quoted.
	directory := strings.ReplaceAll(workspace, "%", "%%")
	return "[Unit]\nDescription=Rori device worker\nAfter=network-online.target\n\n[Service]\nExecStart=" + systemdQuote(binary) + " run -config " + systemdQuote(configPath) + "\nWorkingDirectory=" + directory + "\nRestart=always\nRestartSec=5\nNoNewPrivileges=true\n\n[Install]\nWantedBy=default.target\n", nil
}

// systemdQuote quotes one ExecStart word, where systemd expands specifiers
// (%h) and variables ($HOME) even inside quotes.
func systemdQuote(value string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "%", "%%", "$", "$$").Replace(value) + `"`
}

func runWorker(ctx context.Context, args []string, errOut io.Writer) error {
	flags := flag.NewFlagSet("run", flag.ContinueOnError)
	flags.SetOutput(errOut)
	path := flags.String("config", defaultConfigPath(), "device config path")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected run arguments")
	}
	if handled, err := runWindowsService(*path); handled {
		return err
	}
	return runWorkerLoop(ctx, *path, errOut)
}

func runWorkerLoop(ctx context.Context, path string, errOut io.Writer) error {
	encoded, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var configuration config
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&configuration); err != nil {
		return err
	}
	private, err := decodePrivateKey(configuration.PrivateKey)
	if err != nil || len(private) != ed25519.PrivateKeySize {
		return errors.New("device config contains an invalid private key")
	}
	grants, err := device.ValidCapabilities(configuration.Capabilities)
	if err != nil {
		return err
	}
	log := slog.New(slog.NewJSONHandler(errOut, nil))
	// Older versions accepted relative paths and used only their last part.
	// Such an entry no longer permits anything; the others keep working.
	allowed, err := device.AllowCommands(configuration.AllowedCommands)
	if err != nil {
		log.Error("device.allowed_command_ignored", "config", path, "error", err)
	}
	executor := &device.Executor{DeviceID: configuration.DeviceID, Workspace: configuration.Workspace, Capabilities: grants, AllowedCommands: allowed, PrivateKey: ed25519.PrivateKey(private)}
	privateKey := ed25519.PrivateKey(private)
	log.Info("device.started", "id", configuration.DeviceID, "protocol", "signed-https-pull-v1", "server", configuration.ServerURL, "workspace", configuration.Workspace, "capabilities", grants)
	go heartbeatLoop(ctx, log, configuration, privateKey)
	pendingPath := pendingReceiptPath(path)
	for ctx.Err() == nil {
		if _, statErr := os.Stat(pendingPath); statErr == nil {
			if err = flushPendingReceipt(ctx, configuration, privateKey, pendingPath); err != nil {
				log.Warn("device.receipt_retry", "error", err)
				if !sleepContext(ctx, 3*time.Second) {
					break
				}
				continue
			}
		}
		var spec device.JobSpec
		status, requestErr := signedRequest(ctx, configuration, privateKey, http.MethodGet, "/v1/device/jobs/next", nil, &spec)
		if requestErr != nil {
			log.Warn("device.poll_failed", "error", requestErr)
			if !sleepContext(ctx, 3*time.Second) {
				break
			}
			continue
		}
		if status == http.StatusNoContent {
			if !sleepContext(ctx, 2*time.Second) {
				break
			}
			continue
		}
		if spec.JobID == "" || spec.DeviceID != configuration.DeviceID {
			log.Error("device.invalid_job", "job_id", spec.JobID)
			if !sleepContext(ctx, 3*time.Second) {
				break
			}
			continue
		}
		if err = signedPost(ctx, configuration, privateKey, "/v1/device/jobs/"+spec.JobID+"/started", map[string]string{"job_id": spec.JobID}); err != nil {
			log.Warn("device.start_failed", "job_id", spec.JobID, "error", err)
			continue
		}
		jobContext, cancel := context.WithTimeout(ctx, time.Duration(spec.TimeoutSeconds)*time.Second)
		leaseDone := make(chan struct{})
		go leaseLoop(jobContext, log, configuration, privateKey, spec.JobID, cancel, leaseDone)
		receipt, executeErr := executor.Execute(jobContext, spec)
		close(leaseDone)
		cancel()
		if executeErr != nil {
			log.Error("device.execute_failed", "job_id", spec.JobID, "error", executeErr)
			continue
		}
		if err = persistReceipt(pendingPath, receipt); err != nil {
			log.Error("device.receipt_persist_failed", "job_id", spec.JobID, "error", err)
			continue
		}
		if err = flushPendingReceipt(ctx, configuration, privateKey, pendingPath); err != nil {
			log.Warn("device.receipt_pending", "job_id", spec.JobID, "error", err)
			continue
		}
		log.Info("device.job_completed", "job_id", spec.JobID)
	}
	return nil
}

func heartbeatLoop(ctx context.Context, log *slog.Logger, configuration config, private ed25519.PrivateKey) {
	heartbeat := func() {
		err := signedPost(ctx, configuration, private, "/v1/device/heartbeat", map[string]string{"version": device.Version})
		if err != nil && ctx.Err() == nil {
			log.Warn("device.heartbeat_failed", "error", err)
		}
	}
	heartbeat()
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			heartbeat()
		case <-ctx.Done():
			return
		}
	}
}

func signedPost(ctx context.Context, configuration config, private ed25519.PrivateKey, path string, input any) error {
	_, err := signedRequest(ctx, configuration, private, http.MethodPost, path, input, nil)
	return err
}

func signedRequest(ctx context.Context, configuration config, private ed25519.PrivateKey, method, path string, input, output any) (int, error) {
	var body []byte
	var err error
	if input != nil {
		body, err = json.Marshal(input)
		if err != nil {
			return 0, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, configuration.ServerURL+path, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	if input != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if err = device.SignRequest(req, body, configuration.DeviceID, private, time.Now().UTC()); err != nil {
		return 0, err
	}
	client := http.Client{Timeout: 35 * time.Second}
	response, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer response.Body.Close()
	data, readErr := io.ReadAll(io.LimitReader(response.Body, 2<<20))
	if readErr != nil {
		return response.StatusCode, readErr
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return response.StatusCode, fmt.Errorf("device API returned %s: %s", response.Status, strings.TrimSpace(string(data)))
	}
	if output != nil && response.StatusCode != http.StatusNoContent {
		if err = json.Unmarshal(data, output); err != nil {
			return response.StatusCode, fmt.Errorf("decode device API response: %w", err)
		}
	}
	return response.StatusCode, nil
}

func leaseLoop(ctx context.Context, log *slog.Logger, configuration config, private ed25519.PrivateKey, jobID string, cancel context.CancelFunc, done <-chan struct{}) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			var control device.LeaseControl
			_, err := signedRequest(ctx, configuration, private, http.MethodPost, "/v1/device/jobs/"+jobID+"/lease", map[string]string{"job_id": jobID}, &control)
			if err != nil && ctx.Err() == nil {
				log.Warn("device.lease_failed", "job_id", jobID, "error", err)
			}
			if control.Cancel {
				cancel()
				return
			}
		case <-done:
			return
		case <-ctx.Done():
			return
		}
	}
}

func persistReceipt(path string, receipt device.SignedReceipt) error {
	data, err := json.Marshal(receipt)
	if err != nil {
		return err
	}
	temporary := path + ".new"
	if err = os.WriteFile(temporary, append(data, '\n'), 0600); err != nil {
		return err
	}
	return os.Rename(temporary, path)
}

func flushPendingReceipt(ctx context.Context, configuration config, private ed25519.PrivateKey, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var receipt device.SignedReceipt
	if err = json.Unmarshal(data, &receipt); err != nil {
		return err
	}
	var payload device.ReceiptPayload
	if err = json.Unmarshal(receipt.Payload, &payload); err != nil || payload.JobID == "" {
		return errors.New("pending receipt is invalid")
	}
	status, err := signedRequest(ctx, configuration, private, http.MethodPost, "/v1/device/jobs/"+payload.JobID+"/receipt", receipt, nil)
	if err != nil {
		if status >= 400 && status < 500 && status != http.StatusTooManyRequests {
			_ = os.Rename(path, path+".rejected")
		}
		return err
	}
	return os.Remove(path)
}

func sleepContext(ctx context.Context, duration time.Duration) bool {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	}
}

func value(name, fallback string) string {
	if result := os.Getenv(name); result != "" {
		return result
	}
	return fallback
}

func split(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			result = append(result, part)
		}
	}
	return result
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
