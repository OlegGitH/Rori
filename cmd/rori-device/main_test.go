package main

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/OlegGitH/Rori/internal/device"
)

func TestWriteConfigCreatesProtectedFileAndRefusesOverwrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "device.json")
	configuration := config{DeviceID: "device-1", ServerURL: "https://jarvis.test", Workspace: "/work", Capabilities: []string{"system.info"}, PrivateKey: "private"}
	if err := writeConfig(path, configuration); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatalf("config mode = %o; want 600", info.Mode().Perm())
	}
	if err = writeConfig(path, configuration); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("overwrite error = %v", err)
	}
}

func TestSignedRequestAuthenticatesBodyAndDecodesResponse(t *testing.T) {
	public, private, err := device.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body json.RawMessage
		if decodeErr := json.NewDecoder(r.Body).Decode(&body); decodeErr != nil {
			t.Error(decodeErr)
			w.WriteHeader(400)
			return
		}
		encoded, _ := json.Marshal(body)
		if _, verifyErr := device.VerifyRequest(r, encoded, public, time.Now().UTC()); verifyErr != nil {
			t.Errorf("signature: %v", verifyErr)
			w.WriteHeader(401)
			return
		}
		if r.Header.Get("Content-Type") != "application/json" || r.Header.Get(device.HeaderDevice) != "device-1" {
			t.Error("required headers missing")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"accepted":true}`))
	}))
	defer server.Close()
	configuration := config{DeviceID: "device-1", ServerURL: server.URL}
	var output struct {
		Accepted bool `json:"accepted"`
	}
	status, err := signedRequest(context.Background(), configuration, ed25519.PrivateKey(private), http.MethodPost, "/job?lease=1", map[string]string{"hello": "world"}, &output)
	if err != nil || status != 200 || !output.Accepted {
		t.Fatalf("request = %d %+v %v", status, output, err)
	}
}

func TestSignedRequestReportsRemoteAndDecodeErrors(t *testing.T) {
	_, private, _ := device.GenerateKey()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/denied" {
			http.Error(w, "policy denied", http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte(`not-json`))
	}))
	defer server.Close()
	configuration := config{DeviceID: "device", ServerURL: server.URL}
	if status, err := signedRequest(context.Background(), configuration, private, http.MethodGet, "/denied", nil, nil); status != 403 || err == nil || !strings.Contains(err.Error(), "policy denied") {
		t.Fatalf("remote error = %d %v", status, err)
	}
	var output map[string]any
	if status, err := signedRequest(context.Background(), configuration, private, http.MethodGet, "/invalid", nil, &output); status != 200 || err == nil || !strings.Contains(err.Error(), "decode") {
		t.Fatalf("decode error = %d %v", status, err)
	}
	if _, err := signedRequest(context.Background(), configuration, ed25519.PrivateKey("bad"), http.MethodGet, "/", nil, nil); err == nil {
		t.Fatal("invalid signing key accepted")
	}
}

func TestPendingReceiptLifecycleAndHelpers(t *testing.T) {
	public, private, _ := device.GenerateKey()
	receipt, _ := device.Sign(private, device.ReceiptPayload{JobID: "job-1", DeviceID: "device", Action: "system.info", Status: "completed"})
	path := filepath.Join(t.TempDir(), "pending.json")
	if err := persistReceipt(path, receipt); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatalf("receipt mode = %o", info.Mode().Perm())
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := os.ReadFile(path)
		var signed device.SignedReceipt
		_ = json.Unmarshal(body, &signed)
		if _, verifyErr := device.Verify(public, signed); verifyErr != nil {
			t.Error(verifyErr)
			w.WriteHeader(400)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	if err = flushPendingReceipt(context.Background(), config{DeviceID: "device", ServerURL: server.URL}, private, path); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("delivered receipt was not removed")
	}
	if got := split(" a, ,b,a "); len(got) != 3 || !contains(got, "b") || contains(got, "c") {
		t.Fatalf("split = %v", got)
	}
	if got := split("  "); got != nil {
		t.Fatalf("empty split = %v", got)
	}
	t.Setenv("RORI_TEST_VALUE", "configured")
	if value("RORI_TEST_VALUE", "fallback") != "configured" || value("RORI_MISSING_VALUE", "fallback") != "fallback" {
		t.Fatal("environment fallback failed")
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if sleepContext(canceled, time.Second) {
		t.Fatal("canceled sleep completed")
	}
	if !sleepContext(context.Background(), time.Millisecond) {
		t.Fatal("short sleep did not complete")
	}
}

func TestExpandWorkspaceAndSystemdQuote(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	got, err := expandWorkspace("~/projects")
	if err != nil {
		t.Fatal(err)
	}
	if got != filepath.Join(home, "projects") {
		t.Fatalf("workspace = %q", got)
	}
	if got := systemdQuote(`/work/a "quoted" path`); got != `"/work/a \"quoted\" path"` {
		t.Fatalf("systemdQuote = %s", got)
	}
}

func TestSystemdUnitKeepsPathsLiteral(t *testing.T) {
	unit, err := systemdUnit("/opt/my tools/rori", `/etc/$HOME/100%.json`, "/work/my 100% project")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{`ExecStart="/opt/my tools/rori" run -config "/etc/$$HOME/100%%.json"`, "WorkingDirectory=/work/my 100%% project"} {
		if !strings.Contains(unit, line+"\n") {
			t.Errorf("unit lacks %q:\n%s", line, unit)
		}
	}
	if _, err = systemdUnit("/bin/rori", "/etc/config", "/work\nExecStartPre=/bin/other"); err == nil {
		t.Fatal("a line break added a unit setting")
	}
}

// The server accepts an enrollment once, so local problems must be found first.
func TestEnrollmentChecksLocalStateBeforeRegistering(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()
	t.Setenv("RORI_API_TOKEN", "test-token")
	directory := t.TempDir()
	existing := filepath.Join(directory, "device.json")
	if err := os.WriteFile(existing, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	document, err := json.Marshal(device.EnrollmentDocument{EnrollmentID: "enrollment", Code: "code", Name: "test", ServerURL: server.URL, Workspace: directory, Capabilities: []string{"system.info"}, ExpiresAt: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	enrollment := filepath.Join(directory, "connection.json")
	if err = os.WriteFile(enrollment, document, 0600); err != nil {
		t.Fatal(err)
	}
	for name, test := range map[string]struct {
		args []string
		want string
	}{
		"enroll with existing config":  {[]string{"enroll", "-server", server.URL, "-workspace", directory, "-config", existing}, "already exists"},
		"install with existing config": {[]string{"install", "-enrollment", enrollment, "-config", existing}, "already exists"},
		"relative command":             {[]string{"enroll", "-server", server.URL, "-workspace", directory, "-config", filepath.Join(directory, "new.json"), "-capabilities", "command.run", "-allow-command", "git,./lint"}, "relative path"},
	} {
		t.Run(name, func(t *testing.T) {
			err := run(t.Context(), test.args, io.Discard, io.Discard)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("error = %v; want %q", err, test.want)
			}
		})
	}
	if requests != 0 {
		t.Fatalf("server received %d registration request(s)", requests)
	}
}

func TestRunRejectsUnknownCommands(t *testing.T) {
	if err := run(t.Context(), nil, os.Stdout, os.Stderr); err == nil {
		t.Fatal("empty invocation accepted")
	}
	if err := run(t.Context(), []string{"unknown"}, os.Stdout, os.Stderr); err == nil {
		t.Fatal("unknown command accepted")
	}
}
