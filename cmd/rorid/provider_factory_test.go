package main

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/OlegGitH/Rori/internal/egress"
	"github.com/OlegGitH/Rori/internal/model"
	"testing"
)

func TestNewProviderClientSupportsConfiguredRuntimes(t *testing.T) {
	tests := []struct{ provider, model, endpoint string }{
		{"openai", "gpt-5.6-terra", "https://api.openai.com/v1/responses"},
		{"google-gemini", "gemini-3.5-flash-lite", "https://generativelanguage.googleapis.com"},
		{"anthropic", "claude-sonnet-4-6", "https://api.anthropic.com"},
		{"perplexity", "sonar", "https://api.perplexity.ai"},
		{"mistral", "mistral-large", "https://api.mistral.ai/v1/chat/completions"},
		{"groq", "llama", "https://api.groq.com/openai/v1/chat/completions"},
		{"openrouter", "openai/gpt", "https://openrouter.ai/api/v1/chat/completions"},
		{"apinex", "free/kimi-k3", "https://api.apinex.bond/v1/chat/completions"},
		{"huggingface", "model", "https://router.huggingface.co/v1/chat/completions"},
	}
	for _, test := range tests {
		t.Run(test.provider, func(t *testing.T) {
			client, err := newProviderClient(test.provider, test.model, "test-key", test.endpoint, "workspace", "credential", nil)
			if err != nil || client == nil {
				t.Fatalf("client=%T err=%v", client, err)
			}
			if identified, ok := client.(interface{ CredentialID() string }); !ok || identified.CredentialID() != "credential" {
				t.Fatalf("credential identity = %#v", client)
			}
			// Every runtime must send its calls through the egress transport;
			// this one refuses all hosts before any connection is made.
			refuseAll := &egress.Transport{Checker: egress.CheckerFunc(func(_ context.Context, host string) error { return &egress.BlockedError{Host: host} })}
			guarded, err := newProviderClient(test.provider, test.model, "test-key", test.endpoint, "workspace", "credential", refuseAll)
			if err != nil {
				t.Fatal(err)
			}
			_, err = guarded.Respond(context.Background(), model.Request{Input: []json.RawMessage{json.RawMessage(`{"role":"user","content":"hello"}`)}})
			if !errors.Is(err, egress.ErrBlocked) {
				t.Fatalf("%s bypassed the egress transport: %v", test.provider, err)
			}
		})
	}
	if _, err := newProviderClient("unsupported", "model", "key", "https://example.test", "", "credential", nil); err == nil {
		t.Fatal("unsupported provider was accepted")
	}
}

func TestProviderModelFactoryUsesFrozenEnvironmentCredential(t *testing.T) {
	values := map[string]string{
		"OPENAI_API_KEY":  "test-key",
		"OPENAI_BASE_URL": "https://api.openai.com/v1/responses",
	}
	factory := providerModelFactory(nil, nil, func(key string) string { return values[key] })
	client, err := factory(context.Background(), "openai::gpt-5.6-terra")
	if err != nil || client == nil {
		t.Fatalf("client=%T err=%v", client, err)
	}
	if _, err = factory(context.Background(), ""); err == nil {
		t.Fatal("invalid reference was accepted")
	}
}

type testAPINexPolicy struct{ enabled bool }

func (p *testAPINexPolicy) CheckAPINex(context.Context, string) error {
	if !p.enabled {
		return errors.New("disabled")
	}
	return nil
}

type testAPINexClient struct{ calls int }

func (c *testAPINexClient) Respond(context.Context, model.Request) (model.Response, error) {
	c.calls++
	return model.Response{}, nil
}
func TestAPINexCachedClientHonorsDisable(t *testing.T) {
	policy := &testAPINexPolicy{true}
	client := &testAPINexClient{}
	gated := apinexGatedClient{Client: client, store: policy, model: "free/kimi-k3"}
	if _, e := gated.Respond(t.Context(), model.Request{}); e != nil {
		t.Fatal(e)
	}
	policy.enabled = false
	if _, e := gated.Respond(t.Context(), model.Request{}); e == nil || client.calls != 1 {
		t.Fatal("cached client bypass", client.calls, e)
	}
}
func TestAPINexEndpointAliasCannotBypassFlag(t *testing.T) {
	factory := providerModelFactory(nil, nil, func(key string) string {
		if key == "OPENAI_API_KEY" {
			return "mock-key"
		}
		if key == "OPENAI_BASE_URL" {
			return "https://api.apinex.bond/v1/responses"
		}
		return ""
	})
	if _, e := factory(t.Context(), "openai::free/model"); e == nil {
		t.Fatal("APINex endpoint alias bypassed persisted opt-in")
	}
}
