package device

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReceiptSignatureBindsPayload(t *testing.T) {
	public, private, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := Sign(private, ReceiptPayload{JobID: "job", DeviceID: "device", Action: "system.info", Status: "completed", Output: json.RawMessage(`{"ok":true}`), StartedAt: time.Now().UTC(), EndedAt: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	payload, err := Verify(public, receipt)
	if err != nil || payload.JobID != "job" {
		t.Fatalf("verify = %+v, %v", payload, err)
	}
	receipt.Payload[0] ^= 1
	if _, err = Verify(public, receipt); err == nil {
		t.Fatal("tampered receipt was accepted")
	}
}

func TestSignedRequestRejectsTamperingAndExpiry(t *testing.T) {
	public, private, _ := GenerateKey()
	body := []byte(`{"version":"test"}`)
	now := time.Now().UTC()
	req, _ := http.NewRequest(http.MethodPost, "https://jarvis.example/v1/device/heartbeat", nil)
	if err := SignRequest(req, body, "device", private, now); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyRequest(req, body, public, now); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyRequest(req, append(body, ' '), public, now); err == nil {
		t.Fatal("tampered request was accepted")
	}
	if _, err := VerifyRequest(req, body, public, now.Add(6*time.Minute)); err == nil {
		t.Fatal("expired request was accepted")
	}
}

func TestSignedRequestBindsMethodURIIdentityAndHeaders(t *testing.T) {
	public, private, _ := GenerateKey()
	now := time.Now().UTC().Truncate(time.Second)
	body := []byte(`{"job":"one"}`)
	req, _ := http.NewRequest(http.MethodPost, "https://jarvis.example/v1/device/jobs/one?lease=1", nil)
	if err := SignRequest(req, body, "device-one", private, now); err != nil {
		t.Fatal(err)
	}
	nonce, err := VerifyRequest(req, body, public, now)
	if err != nil || len(nonce) != 32 {
		t.Fatalf("verify = %q, %v", nonce, err)
	}
	for _, mutate := range []func(*http.Request){
		func(r *http.Request) { r.Method = http.MethodGet },
		func(r *http.Request) { r.URL.RawQuery = "lease=2" },
		func(r *http.Request) { r.Header.Set(HeaderDevice, "device-two") },
		func(r *http.Request) { r.Header.Set(HeaderNonce, "not-a-valid-nonce") },
		func(r *http.Request) { r.Header.Set(HeaderSignature, "not-base64") },
		func(r *http.Request) { r.Header.Set(HeaderTimestamp, "not-a-time") },
	} {
		clone := req.Clone(context.Background())
		clone.Header = req.Header.Clone()
		mutate(clone)
		if _, err := VerifyRequest(clone, body, public, now); err == nil {
			t.Error("mutated request was accepted")
		}
	}
	if err := SignRequest(req, body, "device", ed25519.PrivateKey("short"), now); err == nil {
		t.Fatal("invalid private key accepted")
	}
	if _, err := VerifyRequest(req, body, ed25519.PublicKey("short"), now); err == nil {
		t.Fatal("invalid public key accepted")
	}
}

func TestProtocolIdentifiersAndPayloadHashAreStable(t *testing.T) {
	if capability, ok := Capability("workspace.read"); !ok || capability != "workspace.read" {
		t.Fatalf("capability = %q %v", capability, ok)
	}
	if _, ok := Capability("unknown"); ok {
		t.Fatal("unknown capability accepted")
	}
	if Queue("abc") != "jarvis-device-abc" {
		t.Fatal("unexpected task queue")
	}
	if PayloadHash([]byte("same")) != PayloadHash([]byte("same")) || PayloadHash([]byte("same")) == PayloadHash([]byte("different")) {
		t.Fatal("payload hash is unstable")
	}
	public, _, _ := GenerateKey()
	if !strings.HasPrefix(Fingerprint(public), "SHA256:") {
		t.Fatal("fingerprint prefix missing")
	}
	if nonce, err := NewNonce(); err != nil || len(nonce) != 32 {
		t.Fatalf("nonce = %q %v", nonce, err)
	}
}

func TestExecutorConfinesFilesAndCommands(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "safe.txt"), []byte("safe"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("secret"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(root, "escape")); err != nil {
		t.Fatal(err)
	}
	_, private, _ := GenerateKey()
	executor := Executor{DeviceID: "device", Workspace: root, AllowedCommands: map[string]bool{"pwd": true}, PrivateKey: private}
	read, err := executor.run(context.Background(), JobSpec{DeviceID: "device", Action: "workspace.read", Input: json.RawMessage(`{"path":"safe.txt","max_bytes":100}`)})
	if err != nil || string(read) == "" {
		t.Fatalf("safe read = %s, %v", read, err)
	}
	if _, err = executor.run(context.Background(), JobSpec{DeviceID: "device", Action: "workspace.read", Input: json.RawMessage(`{"path":"escape","max_bytes":100}`)}); err == nil {
		t.Fatal("symlink escape was accepted")
	}
	if err = os.WriteFile(filepath.Join(root, ".env"), []byte("SECRET=value"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = executor.run(context.Background(), JobSpec{DeviceID: "device", Action: "workspace.read", Input: json.RawMessage(`{"path":".env","max_bytes":100}`)}); err == nil {
		t.Fatal("sensitive workspace file was accepted")
	}
	if _, err = executor.run(context.Background(), JobSpec{DeviceID: "device", Action: "command.run", Input: json.RawMessage(`{"argv":["sh","-c","echo unsafe"],"cwd":""}`)}); err == nil {
		t.Fatal("non-allowlisted shell was accepted")
	}
	if _, err = executor.run(context.Background(), JobSpec{DeviceID: "device", Action: "command.run", Input: json.RawMessage(`{"argv":["pwd"],"cwd":""}`)}); err != nil {
		t.Fatal(err)
	}
	if len(private) != ed25519.PrivateKeySize {
		t.Fatal("invalid generated key")
	}
}
