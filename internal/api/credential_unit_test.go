package api

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/OlegGitH/Rori/internal/state"
)

func TestCredentialRequestNormalizationAndSecretBounds(t *testing.T) {
	in := credentialRequest{Provider: " OpenAI ", Label: " Primary key ", BaseURL: " https://api.example.test ", Secret: "abcdefgh"}
	if err := normalizeCredentialRequest(&in); err != nil {
		t.Fatal(err)
	}
	if in.Provider != "openai" || in.Label != "Primary key" || in.BaseURL != "https://api.example.test" {
		t.Fatalf("normalized = %+v", in)
	}
	for _, secret := range []string{"short", strings.Repeat("x", (16<<10)+1)} {
		if validCredentialSecret(secret) {
			t.Errorf("invalid secret length %d accepted", len(secret))
		}
	}
	if !validCredentialSecret("🔐🔐🔐🔐🔐🔐🔐🔐") {
		t.Fatal("valid Unicode secret rejected")
	}
	if got := lastFour("prefix-🔐秘密AB"); got != "秘密AB" {
		t.Fatalf("lastFour = %q", got)
	}
}

func TestRespondMapsDomainErrorsWithoutLeakingStorageDetails(t *testing.T) {
	server := &Server{}
	tests := []struct {
		err      error
		status   int
		contains string
	}{
		{state.ErrInvalid, 400, "invalid"}, {state.ErrNotFound, 404, "record not found"},
		{&state.Conflict{Message: "active run exists"}, 409, "active run exists"},
		{errors.New("password=secret database failed"), 503, "storage temporarily unavailable"},
	}
	for _, tt := range tests {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest("GET", "/v1/test", nil)
		server.respond(recorder, request, nil, tt.err, 0)
		if recorder.Code != tt.status || !strings.Contains(recorder.Body.String(), tt.contains) {
			t.Errorf("respond(%v) = %d %s", tt.err, recorder.Code, recorder.Body.String())
		}
		if strings.Contains(recorder.Body.String(), "password=secret") {
			t.Fatal("storage error leaked to client")
		}
	}
}
