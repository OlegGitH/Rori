package device

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

const Version = "0.2.0"

const (
	HeaderEnrollment     = "X-Jarvis-Enrollment"
	HeaderEnrollmentCode = "X-Jarvis-Enrollment-Code"
)

var capabilityForAction = map[string]string{
	"system.info":    "system.info",
	"workspace.list": "workspace.list",
	"workspace.read": "workspace.read",
	"command.run":    "command.run",
}

func Capability(action string) (string, bool) {
	capability, ok := capabilityForAction[action]
	return capability, ok
}

func ValidCapabilities(values []string) ([]string, error) {
	seen := make(map[string]bool, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if _, ok := capabilityForAction[value]; !ok {
			return nil, fmt.Errorf("unsupported device capability %q", value)
		}
		if !seen[value] {
			seen[value] = true
			result = append(result, value)
		}
	}
	if len(result) == 0 {
		return nil, errors.New("at least one device capability is required")
	}
	sort.Strings(result)
	return result, nil
}

func Queue(id string) string { return "jarvis-device-" + id }

type JobSpec struct {
	JobID          string          `json:"job_id"`
	DeviceID       string          `json:"device_id"`
	TaskQueue      string          `json:"task_queue"`
	Action         string          `json:"action"`
	Input          json.RawMessage `json:"input"`
	TimeoutSeconds int             `json:"timeout_seconds"`
}

type EnrollmentDocument struct {
	EnrollmentID      string    `json:"enrollment_id"`
	Code              string    `json:"code"`
	Name              string    `json:"name"`
	ServerURL         string    `json:"server_url"`
	TemporalAddress   string    `json:"temporal_address,omitempty"` // accepted for v0.1 installer compatibility
	TemporalNamespace string    `json:"temporal_namespace,omitempty"`
	Workspace         string    `json:"workspace"`
	Capabilities      []string  `json:"capabilities"`
	ExpiresAt         time.Time `json:"expires_at"`
}

type LeaseControl struct {
	Cancel bool `json:"cancel"`
}

type ReceiptPayload struct {
	JobID     string          `json:"job_id"`
	DeviceID  string          `json:"device_id"`
	Action    string          `json:"action"`
	Status    string          `json:"status"`
	Output    json.RawMessage `json:"output"`
	Error     string          `json:"error"`
	StartedAt time.Time       `json:"started_at"`
	EndedAt   time.Time       `json:"ended_at"`
}

type SignedReceipt struct {
	Payload   json.RawMessage `json:"payload"`
	Signature string          `json:"signature"`
}

func GenerateKey() (ed25519.PublicKey, ed25519.PrivateKey, error) {
	return ed25519.GenerateKey(rand.Reader)
}

func Fingerprint(public ed25519.PublicKey) string {
	sum := sha256.Sum256(public)
	return "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:])
}

func Sign(private ed25519.PrivateKey, payload ReceiptPayload) (SignedReceipt, error) {
	if len(private) != ed25519.PrivateKeySize {
		return SignedReceipt{}, errors.New("invalid Ed25519 private key")
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return SignedReceipt{}, err
	}
	return SignedReceipt{Payload: encoded, Signature: base64.RawStdEncoding.EncodeToString(ed25519.Sign(private, encoded))}, nil
}

func Verify(public ed25519.PublicKey, receipt SignedReceipt) (ReceiptPayload, error) {
	var payload ReceiptPayload
	if len(public) != ed25519.PublicKeySize {
		return payload, errors.New("invalid Ed25519 public key")
	}
	signature, err := base64.RawStdEncoding.DecodeString(receipt.Signature)
	if err != nil || len(signature) != ed25519.SignatureSize || !ed25519.Verify(public, receipt.Payload, signature) {
		return payload, errors.New("invalid device receipt signature")
	}
	if err = json.Unmarshal(receipt.Payload, &payload); err != nil {
		return payload, errors.New("invalid device receipt payload")
	}
	return payload, nil
}

func PayloadHash(payload []byte) string {
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}
