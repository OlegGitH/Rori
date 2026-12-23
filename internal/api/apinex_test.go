package api

import (
	"github.com/OlegGitH/Rori/internal/egress"
	"github.com/OlegGitH/Rori/internal/state"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIntegrationAPINexFlagAndCredentialCheck(t *testing.T) {
	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Write([]byte(`{"choices":[{"message":{"content":"OK"}}]}`))
	}))
	defer upstream.Close()
	server, token := integrationServer(t, func(s *Server) {
		s.EgressOptions = egress.Options{LocalEndpoints: []string{upstream.URL}}
	})
	status, initial := call(t, server.URL, token, http.MethodGet, "/v1/integrations/apinex", nil, nil)
	if status != 200 {
		t.Fatal(status, initial)
	}
	config := initial["config"].(map[string]any)
	version := int(config["version"].(float64))
	if config["enabled"] != false || config["free_only"] != true {
		t.Fatal(config)
	}
	status, credential := call(t, server.URL, token, http.MethodPost, "/v1/vault/credentials", map[string]string{"provider": "apinex", "label": "Test gateway " + state.ID(), "secret": "apinex-mock-secret-only", "base_url": upstream.URL}, nil)
	if status != 201 {
		t.Fatal(status, credential)
	}
	id := credential["id"].(string)
	status, _ = call(t, server.URL, token, http.MethodPost, "/v1/vault/credentials/"+id+"/test", map[string]string{"model": "free/test"}, nil)
	if status != 409 || calls != 0 {
		t.Fatal("disabled called provider", status, calls)
	}
	status, _ = call(t, server.URL, token, http.MethodGet, "/v1/integrations/apinex/models", nil, nil)
	if status != 409 {
		t.Fatal("disabled catalog", status)
	}
	status, _ = call(t, server.URL, token, http.MethodPut, "/v1/integrations/apinex", map[string]any{"enabled": true, "free_only": true, "version": version}, nil)
	if status != 200 {
		t.Fatal("enable", status)
	}
	status, _ = call(t, server.URL, token, http.MethodPost, "/v1/vault/credentials/"+id+"/test", map[string]string{"model": "paid/test"}, nil)
	if status != 409 || calls != 0 {
		t.Fatal("paid bypass", status, calls)
	}
	status, result := call(t, server.URL, token, http.MethodPost, "/v1/vault/credentials/"+id+"/test", map[string]string{"model": "free/test"}, nil)
	if status != 200 || result["status"] != "connected" || calls != 1 {
		t.Fatal("allowed probe", status, result, calls)
	}
	status, _ = call(t, server.URL, token, http.MethodPut, "/v1/integrations/apinex", map[string]any{"enabled": false, "free_only": true, "version": version + 1}, nil)
	if status != 200 {
		t.Fatal("disable", status)
	}
	status, _ = call(t, server.URL, token, http.MethodPost, "/v1/vault/credentials/"+id+"/test", map[string]string{"model": "free/test"}, nil)
	if status != 409 || calls != 1 {
		t.Fatal("disable ignored", status, calls)
	}
	status, _ = call(t, server.URL, "", http.MethodGet, "/v1/integrations/apinex", nil, nil)
	if status != 401 {
		t.Fatal("unauthenticated access", status)
	}
}
func TestAPINexAuthorization(t *testing.T) {
	for _, role := range []string{"viewer", "operator", "admin"} {
		want := role == "admin"
		p := principalFor(state.User{Role: role}, "personal_token", "id")
		if got := authorized(p, httptest.NewRequest(http.MethodPut, "/v1/integrations/apinex", nil)); got != want {
			t.Fatal(role, got)
		}
	}
}
