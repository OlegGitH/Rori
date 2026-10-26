package state

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func validCredentialInput() CredentialInput {
	return CredentialInput{Provider: "openai", Label: "Primary", BaseURL: "https://api.openai.com/v1", Ciphertext: []byte{1}, Nonce: []byte{2}, LastFour: "1234", KeyVersion: 1}
}

func TestRepositoryInputGuardsRejectBeforeDatabaseAccess(t *testing.T) {
	store := &Store{}
	blank, badStatus, badProjectType, title := " ", "unknown", "unknown", "valid"
	badDevelopment, badDeployment, badURL := "shipping", "maybe", "javascript:alert(1)"
	tests := []struct {
		name string
		call func() error
	}{
		{"blank record title", func() error {
			_, err := store.CreateProject(t.Context(), ProjectInput{Title: &blank})
			return err
		}},
		{"missing create title", func() error { _, err := store.CreateProject(t.Context(), ProjectInput{}); return err }},
		{"invalid record status", func() error {
			_, err := store.CreateProject(t.Context(), ProjectInput{Title: &title, Status: &badStatus})
			return err
		}},
		{"invalid project type", func() error {
			_, err := store.CreateProject(t.Context(), ProjectInput{Title: &title, ProjectType: &badProjectType})
			return err
		}},
		{"invalid development status", func() error {
			_, err := store.UpdateProject(t.Context(), "project", ProjectInput{DevelopmentStatus: &badDevelopment})
			return err
		}},
		{"invalid deployment status", func() error {
			_, err := store.UpdateProject(t.Context(), "project", ProjectInput{DeploymentStatus: &badDeployment})
			return err
		}},
		{"unsafe project URL", func() error {
			_, err := store.UpdateProject(t.Context(), "project", ProjectInput{ApplicationURL: &badURL})
			return err
		}},
		{"oversized description", func() error {
			value := strings.Repeat("x", (32<<10)+1)
			_, err := store.CreateProject(t.Context(), ProjectInput{Title: &title, Description: &value})
			return err
		}},
		{"change objective project", func() error {
			_, err := store.UpdateObjective(t.Context(), "objective", ObjectiveInput{ProjectID: "project"})
			return err
		}},
		{"empty decision", func() error { _, err := store.Propose(t.Context(), "", "", "user", DecisionInput{}); return err }},
		{"oversized decision evidence", func() error {
			_, err := store.Propose(t.Context(), "", "", "user", DecisionInput{Title: "t", Recommendation: "r", Rationale: "why", EvidenceIDs: make([]string, 33)})
			return err
		}},
		{"bad user update", func() error { _, err := store.UpdateUser(t.Context(), "user", "root", ""); return err }},
		{"empty user update", func() error { _, err := store.UpdateUser(t.Context(), "user", "", ""); return err }},
		{"empty token name", func() error { _, err := store.IssueUserToken(t.Context(), "user", " ", nil); return err }},
		{"past token expiry", func() error {
			past := time.Now().Add(-time.Minute)
			_, err := store.IssueUserToken(t.Context(), "user", "token", &past)
			return err
		}},
		{"bad device registration", func() error { _, err := store.RegisterDevice(t.Context(), RegisterDeviceInput{}); return err }},
		{"bad device status", func() error { _, err := store.UpdateDeviceStatus(t.Context(), "device", "deleted"); return err }},
		{"oversized heartbeat version", func() error {
			_, err := store.HeartbeatDevice(t.Context(), "device", "nonce", strings.Repeat("x", 65))
			return err
		}},
		{"bad device job action", func() error {
			_, err := store.SubmitDeviceJob(t.Context(), DeviceJobInput{DeviceID: "device", Action: "root.shell", Key: "key", Input: json.RawMessage(`{}`)})
			return err
		}},
		{"missing device job key", func() error {
			_, err := store.SubmitDeviceJob(t.Context(), DeviceJobInput{DeviceID: "device", Action: "system.info", Input: json.RawMessage(`{}`)})
			return err
		}},
		{"malformed device job input", func() error {
			_, err := store.SubmitDeviceJob(t.Context(), DeviceJobInput{DeviceID: "device", Action: "system.info", Key: "key", Input: json.RawMessage(`{`)})
			return err
		}},
		{"bad device job timeout", func() error {
			_, err := store.SubmitDeviceJob(t.Context(), DeviceJobInput{DeviceID: "device", Action: "system.info", Key: "key", Input: json.RawMessage(`{}`), TimeoutSeconds: 3601})
			return err
		}},
		{"bad terminal device status", func() error { return store.FailDeviceJob(t.Context(), "job", "completed", "wrong") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.call(); !errors.Is(err, ErrInvalid) {
				t.Fatalf("error = %v; want ErrInvalid", err)
			}
		})
	}
	if _, err := store.AuthenticateUserToken(t.Context(), "short"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("short token error = %v", err)
	}
}

func TestCommandRunCannotBypassApprovalRepository(t *testing.T) {
	store := &Store{}
	_, err := store.SubmitDeviceJob(t.Context(), DeviceJobInput{
		DeviceID: "device", Action: "command.run", Key: "operation-key", Input: json.RawMessage(`{"argv":["git","status"]}`),
	})
	if !errors.Is(err, ErrApprovalRequired) {
		t.Fatalf("error = %v; want ErrApprovalRequired", err)
	}
}

func TestValidateCredentialSecurityBoundary(t *testing.T) {
	for _, endpoint := range []string{"", "https://api.example.test/v1", "http://localhost:8090/v1", "http://127.0.0.1:8090", "http://mock-openai:8090/v1"} {
		input := validCredentialInput()
		input.BaseURL = endpoint
		if err := validateCredential(input); err != nil {
			t.Errorf("valid endpoint %q rejected: %v", endpoint, err)
		}
	}
	mutations := []func(*CredentialInput){
		func(in *CredentialInput) { in.Provider = "OpenAI" }, func(in *CredentialInput) { in.Provider = "x" },
		func(in *CredentialInput) { in.Label = "" }, func(in *CredentialInput) { in.Ciphertext = nil },
		func(in *CredentialInput) { in.Nonce = nil }, func(in *CredentialInput) { in.LastFour = "123" },
		func(in *CredentialInput) { in.KeyVersion = 0 }, func(in *CredentialInput) { in.BaseURL = "http://api.example.test" },
		func(in *CredentialInput) { in.BaseURL = "ftp://localhost/key" }, func(in *CredentialInput) { in.BaseURL = "https://user:pass@example.test" },
	}
	for _, mutate := range mutations {
		input := validCredentialInput()
		mutate(&input)
		if err := validateCredential(input); !errors.Is(err, ErrInvalid) {
			t.Errorf("input %#v error = %v", input, err)
		}
	}
}

func TestIdentityAndOwnerRules(t *testing.T) {
	ctx := WithActor(context.Background(), "user:alice")
	if got := auditActor(ctx, "user"); got != "user:alice" {
		t.Fatalf("audit actor = %q", got)
	}
	if got := auditActor(ctx, "worker"); got != "worker" {
		t.Fatalf("worker actor = %q", got)
	}
	if got := actorUserID(ctx); got != "alice" {
		t.Fatalf("actor user = %q", got)
	}
	if got := actorUserID(WithActor(context.Background(), "service:worker")); got != "owner" {
		t.Fatalf("fallback owner = %q", got)
	}
	for _, role := range []string{"admin", "operator", "viewer"} {
		if !validRole(role) {
			t.Errorf("role %q rejected", role)
		}
	}
	if validRole("root") {
		t.Fatal("unknown role accepted")
	}
	if (User{ID: "owner", Role: "admin", Status: "active"}).statusInvalidOwner() {
		t.Fatal("valid owner rejected")
	}
	if !(User{ID: "owner", Role: "viewer", Status: "active"}).statusInvalidOwner() {
		t.Fatal("owner demotion accepted")
	}
	if !(User{ID: "owner", Role: "admin", Status: "suspended"}).statusInvalidOwner() {
		t.Fatal("owner suspension accepted")
	}
}

func TestStoreHelpersNormalizeDatabaseErrorsAndProtectProjections(t *testing.T) {
	if !errors.Is(normalize(pgx.ErrNoRows), ErrNotFound) {
		t.Fatal("pgx.ErrNoRows was not normalized")
	}
	if !errors.Is(normalize(&pgconn.PgError{Code: "23505"}), ErrConflict) {
		t.Fatal("unique violation was not normalized")
	}
	for _, code := range []string{"23503", "23514", "22001", "22P02"} {
		if !errors.Is(normalize(&pgconn.PgError{Code: code}), ErrInvalid) {
			t.Errorf("code %s was not normalized", code)
		}
	}
	sentinel := errors.New("database offline")
	if normalize(sentinel) != sentinel {
		t.Fatal("unexpected error was replaced")
	}
	if nullable("") != nil || nullable("value") != "value" {
		t.Fatal("nullable contract changed")
	}
	if string(jsonBytes(map[string]int{"a": 1})) != `{"a":1}` {
		t.Fatal("jsonBytes contract changed")
	}
	for table, secret := range map[string]string{"runs": "request_hash", "devices": "public_key", "device_enrollments": "token_hash", "device_jobs": "idempotency_key", "approvals": "operation_key"} {
		if got := projection(table); got == "to_jsonb(t)" || !containsText(got, secret) {
			t.Errorf("%s projection does not remove %s: %s", table, secret, got)
		}
	}
}

func containsText(value, part string) bool {
	for i := 0; i+len(part) <= len(value); i++ {
		if value[i:i+len(part)] == part {
			return true
		}
	}
	return false
}
