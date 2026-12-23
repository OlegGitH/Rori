package api

import (
	"github.com/OlegGitH/Rori/internal/state"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProviderAdvisorRejectsInvalidWindow(t *testing.T) {
	s := &Server{}
	for _, value := range []string{"0", "91", "-1", "bad", "9999999999999999999999"} {
		w := httptest.NewRecorder()
		s.providerAdvisor(w, httptest.NewRequest("GET", "/v1/models/advisor?days="+value, nil))
		if w.Code != 400 {
			t.Fatal(value, w.Code)
		}
	}
}
func TestIntegrationProviderAdvisorContract(t *testing.T) {
	server, token := integrationServer(t)
	status, body := call(t, server.URL, token, http.MethodGet, "/v1/models/advisor?days=7", nil, nil)
	if status != 200 || body["recommendations_are_advisory"] != true {
		t.Fatal(status, body)
	}
	usage := body["usage"].(map[string]any)
	if usage["days"] != float64(7) || usage["providers"] == nil || body["connections"] == nil {
		t.Fatal(body)
	}
	for key := range body {
		if strings.Contains(key, "secret") || strings.Contains(key, "ciphertext") {
			t.Fatal("secret in guidance")
		}
	}
	status, _ = call(t, server.URL, "", http.MethodGet, "/v1/models/advisor", nil, nil)
	if status != 401 {
		t.Fatal("unauthenticated", status)
	}
}

func TestProviderAdvisorEnvironmentPrecedence(t *testing.T) {
	passed := "connected"
	vault := []state.ProviderReadiness{{Provider: "openai", Configured: true, Source: "vault", LastTestStatus: &passed, LastTestModel: "tested-vault-model"}, {Provider: "anthropic", Configured: true, Source: "vault", LastTestStatus: &passed}}
	out := advisorConnections(vault, map[string]bool{"openai": true, "google-gemini": true, "anthropic": false})
	if len(out) != 3 {
		t.Fatal(out)
	}
	for _, p := range out {
		if p.Provider == "anthropic" {
			if p.Source != "vault" || p.LastTestStatus == nil {
				t.Fatal(p)
			}
		} else if p.Source != "environment" || p.LastTestStatus != nil || p.LastTestModel != "" || !p.Configured {
			t.Fatal("borrowed verification", p)
		}
	}
}
