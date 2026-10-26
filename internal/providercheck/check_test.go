package providercheck

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGeminiCredentialCheck(t *testing.T) {
	var gotKey, gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey, gotPath = r.Header.Get("x-goog-api-key"), r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"OK"}]}}]}`))
	}))
	defer server.Close()
	result := Check(context.Background(), server.Client(), "google-gemini", server.URL, "", "gemini-secret", "gemini-test")
	if result.Status != "connected" || result.Error != "" {
		t.Fatalf("result = %#v", result)
	}
	if gotKey != "gemini-secret" || gotPath != "/models/gemini-test:generateContent" {
		t.Fatalf("request key/path = %q %q", gotKey, gotPath)
	}
}

func TestCredentialCheckSanitizesProviderErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"secret provider detail"}}`))
	}))
	defer server.Close()
	result := Check(context.Background(), server.Client(), "openai", server.URL, "", "bad-secret", "gpt-test")
	if result.Status != "failed" || result.Error != "Credential was rejected by the provider" {
		t.Fatalf("result = %#v", result)
	}
}

func TestCredentialCheckRequiresValidModelAndCustomEndpoint(t *testing.T) {
	for _, test := range []struct{ provider, endpoint, model, want string }{
		{"custom", "", "custom-model", "custom provider testing requires an endpoint"},
		{"openai", "", "bad model?", "A valid test model is required"},
	} {
		result := Check(context.Background(), nil, test.provider, test.endpoint, "", "secret", test.model)
		if result.Error != test.want {
			t.Errorf("%s result = %#v", test.provider, result)
		}
	}
}

func TestAnthropicCredentialCheckSendsWorkspace(t *testing.T) {
	var got string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("anthropic-workspace-id")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"content":[{"type":"text","text":"OK"}]}`))
	}))
	defer server.Close()
	result := Check(context.Background(), server.Client(), "anthropic", server.URL, "wrkspc_test123", "secret", "claude-test")
	if result.Status != "connected" || got != "wrkspc_test123" {
		t.Fatalf("result/header = %#v %q", result, got)
	}
}

func TestPerplexityCredentialCheckUsesAgentAPI(t *testing.T) {
	var path, authorization string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, authorization = r.URL.Path, r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"OK"}]}]}`))
	}))
	defer server.Close()
	result := Check(context.Background(), server.Client(), "perplexity", server.URL+"/v1", "", "pplx-secret", "openai/test")
	if result.Status != "connected" || path != "/v1/agent" || authorization != "Bearer pplx-secret" {
		t.Fatalf("result/request = %#v %q %q", result, path, authorization)
	}
}

func TestHuggingFaceCredentialCheckUsesCompatibleEndpoint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer hf-secret" {
			t.Fatalf("unexpected request %s authorization=%q", r.URL.Path, r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"OK"}}]}`))
	}))
	defer server.Close()
	result := Check(context.Background(), server.Client(), "huggingface", server.URL+"/v1", "", "hf-secret", "openai/gpt-oss-120b:fastest")
	if result.Status != "connected" {
		t.Fatalf("result = %#v", result)
	}
}
func TestAPINexCredentialCheck(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" || r.Header.Get("Authorization") != "Bearer secret" {
			t.Error("contract")
		}
		w.Write([]byte(`{"choices":[{"message":{"content":"OK"}}]}`))
	}))
	defer server.Close()
	result := Check(t.Context(), server.Client(), "apinex", server.URL, "", "secret", "")
	if result.Status != "connected" || result.Model != "free/kimi-k3" {
		t.Fatal(result)
	}
}
