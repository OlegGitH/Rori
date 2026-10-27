package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"paro/internal/egress"
	"paro/internal/state"
	"paro/internal/vault"
	"strings"
	"testing"
)

type marketTransport func(*http.Request) (*http.Response, error)

func (f marketTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type marketTestResolver struct{}

func (marketTestResolver) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) {
	return []netip.Addr{netip.MustParseAddr("8.8.8.8")}, nil
}

// Exercise the real guarded HTTP/TLS path without contacting a market provider.
// Only this fixture dialer maps the pinned public IP to its in-process server.
func guardedMarketTestClient(t *testing.T, responder http.RoundTripper) (*http.Client, egress.Options) {
	t.Helper()
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.URL.Scheme, r.URL.Host = "https", r.Host
		response, err := responder.RoundTrip(r)
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		defer response.Body.Close()
		for key, values := range response.Header {
			w.Header()[key] = values
		}
		w.WriteHeader(response.StatusCode)
		_, _ = io.Copy(w, response.Body)
	}))
	t.Cleanup(upstream.Close)
	client := upstream.Client()
	transport := client.Transport.(*http.Transport)
	transport.TLSClientConfig.ServerName = "127.0.0.1"
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		if !strings.HasPrefix(address, "8.8.8.8:") {
			t.Error("test request bypassed destination pinning")
		}
		return (&net.Dialer{}).DialContext(ctx, network, upstream.Listener.Addr().String())
	}
	return client, egress.Options{Resolver: marketTestResolver{}}
}

func TestInvestmentMarketAuthority(t *testing.T) {
	for _, role := range []string{"admin", "operator", "viewer"} {
		permissions := []string{"read"}
		if role != "viewer" {
			permissions = append(permissions, "write")
		}
		if role == "admin" {
			permissions = append(permissions, "admin")
		}
		p := principal{Role: role, Permissions: permissions}
		for _, suffix := range []string{"", "/market", "/news", "/research", "/impact", "/impacts", "/strategies"} {
			path := "/v1/projects/p/investment-workspace" + suffix
			if authorized(p, httptest.NewRequest("POST", path, nil)) != (role != "viewer") {
				t.Fatal(role, path)
			}
			guest := principal{AuthMethod: "alien_token", Permissions: []string{"alien:tasks"}}
			if authorized(guest, httptest.NewRequest("GET", path, nil)) || authorized(guest, httptest.NewRequest("POST", path, nil)) {
				t.Fatal("guest escaped grant", path)
			}
		}
	}
}
func TestInvestmentMarketFailuresNeverExposeKeys(t *testing.T) {
	r := httptest.NewRecorder()
	marketFailure(r, io.EOF)
	if r.Code != 502 || strings.Contains(r.Body.String(), "EOF") {
		t.Fatal(r.Body.String())
	}
	for _, key := range []string{"", strings.Repeat("a", 129)} {
		req := httptest.NewRequest("POST", "/", nil)
		req.Header.Set("Idempotency-Key", key)
		if validMarketKey(req) {
			t.Fatal(key)
		}
	}
}
func TestIntegrationInvestmentMarketAPIRefreshAndIdempotency(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL required")
	}
	if err := state.Migrate(context.Background(), databaseURL); err != nil {
		t.Fatal(err)
	}
	store, err := state.Open(t.Context(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	v, err := vault.New(bytes.Repeat([]byte{0x42}, 32))
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{}
	var marketRequests int
	client.Transport = marketTransport(func(r *http.Request) (*http.Response, error) {
		body := `<rss><channel/> </rss>`
		if r.URL.Host == "api.twelvedata.com" {
			marketRequests++
			if r.URL.Query().Get("apikey") != "private-market-key" {
				t.Error("wrong vault key")
			}
			body = `{"status":"ok","meta":{"symbol":"AAPL","exchange":"NASDAQ","currency":"USD","interval":"1day"},"values":[{"datetime":"2026-10-08","open":"100","high":"102","low":"99","close":"101"}]}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}, Request: r}, nil
	})
	client, egressPolicy := guardedMarketTestClient(t, client.Transport)
	token := "integration-token-with-at-least-thirty-two-bytes"
	server := httptest.NewServer((&Server{Store: store, Token: token, Model: "mock", LegacySpecialists: true, Vault: v, HTTPClient: client, EgressOptions: egressPolicy}).Handler())
	defer server.Close()
	status, project := call(t, server.URL, token, "POST", "/v1/projects", map[string]string{"title": "Market API " + state.ID()}, nil)
	if status != 201 {
		t.Fatal(status, project)
	}
	id := project["id"].(string)
	path := "/v1/projects/" + id + "/investment-workspace"
	key := state.ID()
	headers := map[string]string{"Idempotency-Key": key}
	status, _ = call(t, server.URL, token, "POST", path+"/market", map[string]string{"symbol": "AAPL", "exchange": "NASDAQ"}, headers)
	if status != 409 {
		t.Fatal("missing key", status)
	}
	status, credential := call(t, server.URL, token, "POST", "/v1/vault/credentials", map[string]string{"provider": "twelvedata", "label": "Market key " + state.ID(), "secret": "private-market-key"}, nil)
	if status != 201 {
		t.Fatal(status, credential)
	}
	c := state.DefaultMarketConfig()
	c.CredentialID = credential["id"].(string)
	status, saved := call(t, server.URL, token, "POST", path, c, headers)
	if status != 201 {
		t.Fatal(status, saved)
	}
	headers["Idempotency-Key"] = state.ID()
	status, first := call(t, server.URL, token, "POST", path+"/market", map[string]string{"symbol": "AAPL", "exchange": "NASDAQ"}, headers)
	if status != 201 {
		t.Fatal(status, first)
	}
	status, second := call(t, server.URL, token, "POST", path+"/market", map[string]string{"symbol": "AAPL", "exchange": "NASDAQ"}, headers)
	if status != 200 || first["snapshot"].(map[string]any)["id"] != second["snapshot"].(map[string]any)["id"] || marketRequests != 1 {
		t.Fatal("redelivery", status, marketRequests)
	}
	status, _ = call(t, server.URL, token, "POST", path+"/market", map[string]string{"symbol": "MSFT", "exchange": "NASDAQ"}, headers)
	if status != 409 {
		t.Fatal("different key payload", status)
	}
	headers["Idempotency-Key"] = state.ID()
	status, news := call(t, server.URL, token, "POST", path+"/news", map[string]string{}, headers)
	if status != 201 {
		t.Fatal(status, news)
	}
	status, workspace := call(t, server.URL, token, "GET", path, nil, nil)
	if status != 200 {
		t.Fatal(status, workspace)
	}
	encoded, _ := json.Marshal(workspace)
	if bytes.Contains(encoded, []byte("private-market-key")) || bytes.Contains(encoded, []byte("ciphertext")) {
		t.Fatal("secret exposed")
	}
	status, _ = call(t, server.URL, token, "POST", "/v1/work-items", state.WorkInput{Kind: "input", Title: "Forge market data", ProjectID: id, Brief: state.WorkBrief{Source: "investment-market-snapshot/v1", Content: "{}", Priority: "normal", Sensitivity: "internal"}}, headers)
	if status != 400 {
		t.Fatal("source forgery accepted", status)
	}
	headers["Idempotency-Key"] = state.ID()
	status, submission := call(t, server.URL, token, "POST", path+"/research", map[string]string{"symbol": "AAPL", "exchange": "NASDAQ"}, headers)
	if status != 202 {
		t.Fatal("durable research submission", status, submission)
	}
	fixtureRunID := submission["run"].(map[string]any)["id"].(string)
	defer func() {
		if err := store.Finish(context.Background(), fixtureRunID, "failed", "", "Isolated mock test fixture closed"); err != nil {
			t.Error("close mock fixture before database pool shutdown:", err)
		}
	}()
	status, retry := call(t, server.URL, token, "POST", path+"/research", map[string]string{"symbol": "AAPL", "exchange": "NASDAQ"}, headers)
	if status != 202 || submission["run"].(map[string]any)["id"] != retry["run"].(map[string]any)["id"] {
		t.Fatal("duplicate research run", status, retry)
	}
	run := submission["run"].(map[string]any)
	if run["project_id"] != id || run["status"] != "queued" {
		t.Fatal("wrong durable ownership/status", run)
	}
}
