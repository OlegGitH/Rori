package apinex

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAPINexPolicy(t *testing.T) {
	for _, tc := range []struct {
		enabled, free bool
		model         string
		ok            bool
	}{{false, true, "free/kimi-k3", false}, {true, true, "kimi-k3", false}, {true, true, "free/", false}, {true, true, "free/kimi-k3", true}, {true, false, "paid/model", true}} {
		if e := Allowed(tc.enabled, tc.free, tc.model); (e == nil) != tc.ok {
			t.Fatal(tc, e)
		}
	}
}
func TestAPINexEndpoint(t *testing.T) {
	for _, endpoint := range []string{BaseURL, BaseURL + "/chat/completions", "", "http://127.0.0.1:1234/v1"} {
		if !ValidEndpoint(endpoint) {
			t.Fatal(endpoint)
		}
	}
	for _, endpoint := range []string{"https://evil.test/v1", "https://api.apinex.bond.evil.test/v1", "https://secret@api.apinex.bond/v1", BaseURL + "?secret=key", "http://api.apinex.bond/v1", BaseURL + "#fragment"} {
		if ValidEndpoint(endpoint) {
			t.Fatal("unsafe endpoint", endpoint)
		}
	}
}
func TestAPINexReadsAndSecretRedaction(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-secret" {
			t.Error("missing auth")
		}
		switch r.URL.Path {
		case "/v1/models":
			w.Write([]byte(`{"data":[{"id":"paid/model"},{"id":"free/kimi-k3","name":"Kimi","context_length":128000},{"id":"free/kimi-k3"},{"id":42}]}`))
		case "/v1/balance":
			w.Write([]byte(`{"data":{"balance_usd":4.5,"free_tokens_remaining":15,"api_key":"NEVER EXPOSE"}}`))
		default:
			w.WriteHeader(401)
			w.Write([]byte("test-secret"))
		}
	}))
	defer server.Close()
	c := Client{Endpoint: server.URL + "/v1"}
	models, e := c.Models(context.Background(), "test-secret", true)
	if e != nil || len(models) != 1 || models[0].ID != "free/kimi-k3" || *models[0].ContextLength != 128000 {
		t.Fatal(models, e)
	}
	all, e := c.Models(context.Background(), "test-secret", false)
	if e != nil || len(all) != 2 {
		t.Fatal(all, e)
	}
	balance, e := c.Balance(context.Background(), "test-secret")
	if e != nil || *balance.WalletUSD != 4.5 || *balance.FreeTokensRemaining != 15 || balance.FreeTokensLimit != nil {
		t.Fatal(balance, e)
	}
	_, e = c.get(context.Background(), "test-secret", "/bad")
	if e == nil || strings.Contains(e.Error(), "test-secret") {
		t.Fatal("secret in error", e)
	}
}
func TestAPINexRejectsMalformedOversizedAndRedirects(t *testing.T) {
	for _, body := range []string{`[]`, `{"data":"wrong"}`, strings.Repeat("x", (1<<20)+1)} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(body)) }))
		_, e := (Client{Endpoint: server.URL + "/v1"}).Models(context.Background(), "test", true)
		server.Close()
		if e == nil {
			t.Fatal("bad body accepted")
		}
	}
	destinationCalls := 0
	destination := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { destinationCalls++ }))
	defer destination.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, destination.URL, 302) }))
	defer server.Close()
	_, e := (Client{Endpoint: server.URL + "/v1"}).Models(context.Background(), "secret", true)
	if e == nil || destinationCalls != 0 {
		t.Fatal("redirect followed", e)
	}
}
