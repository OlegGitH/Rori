package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"paro/internal/state"
	"paro/internal/vault"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestInvestmentBrokerCredentialPermission(t *testing.T) {
	for _, role := range []string{"viewer", "operator", "admin"} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/", strings.NewReader(`{}`))
		p := principalFor(state.User{Role: role}, "test", "")
		r = r.WithContext(context.WithValue(r.Context(), principalKey{}, p))
		(&Server{}).createBrokerCredential(w, r)
		want := 403
		if role == "admin" {
			want = 503
		}
		if w.Code != want {
			t.Fatal(role, w.Code)
		}
	}
	guest := principal{AuthMethod: "alien_token", Permissions: []string{"alien:tasks"}}
	if authorized(guest, httptest.NewRequest("GET", "/v1/projects/p/investment-workspace/brokers", nil)) {
		t.Fatal("alien credential escape")
	}
}
func TestIntegrationInvestmentBrokerAPIActualReadsKeyEncryptionAndDisconnect(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL required")
	}
	if err := state.Migrate(t.Context(), dsn); err != nil {
		t.Fatal(err)
	}
	store, err := state.Open(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	v, _ := vault.New(bytes.Repeat([]byte{0x42}, 32))
	var requests atomic.Int32
	client := &http.Client{Transport: marketTransport(func(r *http.Request) (*http.Response, error) {
		requests.Add(1)
		if r.Method != "GET" || r.URL.Host != "paper-api.alpaca.markets" || r.Header.Get("APCA-API-SECRET-KEY") != "private-broker-secret" {
			t.Error("incorrect broker request")
		}
		body := `{"account_number":"private-number-87654321","currency":"USD","equity":"1000.50","cash":"10.50"}`
		if r.URL.Path == "/v2/positions" {
			body = `[]`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
	})}
	token := "investment-broker-integration-token-32-bytes"
	client, egressPolicy := guardedMarketTestClient(t, client.Transport)
	server := httptest.NewServer((&Server{Store: store, Token: token, Vault: v, HTTPClient: client, EgressOptions: egressPolicy}).Handler())
	defer server.Close()
	status, project := call(t, server.URL, token, "POST", "/v1/projects", map[string]string{"title": "Broker test " + state.ID()}, nil)
	if status != 201 {
		t.Fatal(status, project)
	}
	path := "/v1/projects/" + project["id"].(string) + "/investment-workspace/brokers"
	status, key := call(t, server.URL, token, "POST", path+"/credentials", map[string]string{"provider": "alpaca", "environment": "paper", "label": "Test keys " + state.ID(), "api_key": "private-broker-key", "api_secret": "private-broker-secret"}, nil)
	if status != 201 {
		t.Fatal(status, key)
	}
	raw, _ := json.Marshal(key)
	if strings.Contains(string(raw), "private-broker-secret") {
		t.Fatal("secret leaked")
	}
	credential, err := store.CredentialForTest(state.WithOrganization(t.Context(), state.BootstrapOrganizationID), key["id"].(string))
	if err != nil || strings.Contains(string(credential.Ciphertext), "private-broker-secret") {
		t.Fatal("plaintext persisted", err)
	}
	headers := map[string]string{"Idempotency-Key": "broker-connect-" + state.ID()}
	status, c := call(t, server.URL, token, "POST", path, map[string]string{"provider": "alpaca", "environment": "paper", "label": "Paper account", "credential_id": key["id"].(string)}, headers)
	if status != 201 {
		t.Fatal(status, c)
	}
	id := c["id"].(string)

	// Authenticated route matrix: viewing does not grant credential or execution authority.
	for _, role := range []string{"viewer", "operator"} {
		status, user := call(t, server.URL, token, "POST", "/v1/users", map[string]string{"name": "Broker role test", "email": role + "-" + state.ID() + "@example.test", "role": role}, nil)
		if status != 201 {
			t.Fatal(status, user)
		}
		status, issued := call(t, server.URL, token, "POST", "/v1/users/"+user["id"].(string)+"/tokens", map[string]string{"name": "Broker fixture"}, nil)
		if status != 201 {
			t.Fatal(status)
		}
		personal := issued["token"].(string)
		status, _ = call(t, server.URL, personal, "POST", path+"/credentials", map[string]string{}, nil)
		if status != 403 {
			t.Fatal("non-admin credential authority", role, status)
		}
		status, _ = call(t, server.URL, personal, "POST", path, map[string]string{}, headers)
		if status != 403 {
			t.Fatal("non-admin linking authority", role, status)
		}
		if role == "viewer" {
			status, _ = call(t, server.URL, personal, "POST", path+"/"+id+"/sync", map[string]string{}, headers)
			if status != 403 {
				t.Fatal("viewer sync", status)
			}
		}
		status, view := call(t, server.URL, personal, "GET", path, nil, nil)
		if status != 200 || len(view["credentials"].([]any)) != 0 {
			t.Fatal("credential inventory leaked", role, status)
		}
	}
	headers["Idempotency-Key"] = "broker-sync-" + state.ID()
	status, result := call(t, server.URL, token, "POST", path+"/"+id+"/sync", map[string]string{}, headers)
	if status != 200 {
		t.Fatal(status, result)
	}
	syncResult := result["sync"].(map[string]any)
	if syncResult["status"] != "connected" || requests.Load() != 2 {
		t.Fatal(result, requests.Load())
	}
	raw, _ = json.Marshal(result)
	if strings.Contains(string(raw), "private-number") || strings.Contains(string(raw), "private-broker") {
		t.Fatal("sensitive source leaked")
	}
	status, again := call(t, server.URL, token, "POST", path+"/"+id+"/sync", map[string]string{}, headers)
	if status != 200 || !again["cached"].(bool) || requests.Load() != 2 {
		t.Fatal("duplicate read", again)
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			code, response := call(t, server.URL, token, "POST", path+"/"+id+"/sync", map[string]string{}, map[string]string{"Idempotency-Key": "concurrent-broker-" + state.ID()})
			if code != 200 && code != 409 {
				t.Error(code, response)
			}
		}()
	}
	wg.Wait()
	if requests.Load() != 2 {
		t.Fatal("concurrent requests bypassed saved result", requests.Load())
	}
	// Rotation invalidates recent verification and must not replay the old cache.
	pair, _ := json.Marshal(map[string]string{"api_key": "private-broker-key", "api_secret": "private-broker-secret"})
	code, rotated := call(t, server.URL, token, "POST", "/v1/vault/credentials/"+key["id"].(string)+"/rotate", map[string]string{"secret": string(pair)}, nil)
	if code != 200 || rotated["last_four"] != "-key" {
		t.Fatal("rotation", code, rotated)
	}
	headers["Idempotency-Key"] = "broker-after-rotation-" + state.ID()
	code, verified := call(t, server.URL, token, "POST", path+"/"+id+"/sync", map[string]string{}, headers)
	if code != 200 || requests.Load() != 4 || verified["sync"].(map[string]any)["id"] == syncResult["id"] {
		t.Fatal("rotation reused previous snapshot", code, verified, requests.Load())
	}
	headers["Idempotency-Key"] = "broker-disconnect-" + state.ID()
	status, result = call(t, server.URL, token, "POST", path+"/"+id+"/disconnect", map[string]string{}, headers)
	if status != 200 || !result["disconnected"].(bool) {
		t.Fatal(status, result)
	}
	headers["Idempotency-Key"] = "broker-stopped-" + state.ID()
	status, result = call(t, server.URL, token, "POST", path+"/"+id+"/sync", map[string]string{}, headers)
	if status != 409 || requests.Load() != 4 {
		t.Fatal("read after disconnect", status, result)
	}
	headers["Idempotency-Key"] = "broker-forged-" + state.ID()
	status, _ = call(t, server.URL, token, "POST", "/v1/work-items", state.WorkInput{Kind: "input", Title: "Forge broker", ProjectID: project["id"].(string), Brief: state.WorkBrief{Source: "investment-market-broker-sync/v1", Content: "{}", Priority: "normal", Sensitivity: "internal"}}, headers)
	if status != 400 {
		t.Fatal("forged broker observation", status)
	}
}

func TestInvestmentBrokerVaultRotationPairValidation(t *testing.T) {
	for _, v := range []string{"not-a-pair", `{"api_key":"ää","api_secret":"secret"}`, `{"api_key":"valid-key"}`} {
		if _, err := credentialLastFour("broker-alpaca-paper", v); err == nil {
			t.Fatal("invalid rotation accepted")
		}
	}
	suffix, err := credentialLastFour("broker-alpaca-paper", `{"api_key":"broker-1234","api_secret":"private-secret"}`)
	if err != nil || suffix != "1234" {
		t.Fatal(suffix, err)
	}
	suffix, err = credentialLastFour("openai", "existing-model-key")
	if err != nil || suffix != "-key" {
		t.Fatal("model compatibility", suffix, err)
	}
}
