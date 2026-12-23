package provider

import (
	"strings"
	"testing"
)

func TestParseReference(t *testing.T) {
	for _, test := range []struct{ in, provider, model string }{
		{"gpt-4.1", "openai", "gpt-4.1"},
		{"google-gemini::gemini-3.5-flash-lite", "google-gemini", "gemini-3.5-flash-lite"},
		{"anthropic::claude-sonnet-4-6", "anthropic", "claude-sonnet-4-6"},
		{"perplexity::openai/gpt-5.6-luna", "perplexity", "openai/gpt-5.6-luna"},
		{"pplx::openai/gpt-5.6-luna", "perplexity", "openai/gpt-5.6-luna"},
		{"openrouter::google/gemini-3.1-flash-lite", "openrouter", "google/gemini-3.1-flash-lite"},
		{"huggingface::openai/gpt-oss-120b:cheapest", "huggingface", "openai/gpt-oss-120b:cheapest"},
		{"hf::deepseek-ai/DeepSeek-R1:fastest", "huggingface", "deepseek-ai/DeepSeek-R1:fastest"},
	} {
		provider, model, err := ParseReference(test.in)
		if err != nil || provider != test.provider || model != test.model {
			t.Fatalf("ParseReference(%q) = %q %q %v", test.in, provider, model, err)
		}
	}
	if _, _, err := ParseReference("unknown::model"); err == nil {
		t.Fatal("unsupported provider accepted")
	}
}

func TestPromptCacheKeyIsStableAndOpaque(t *testing.T) {
	first := PromptCacheKey("openai", "model", "private instructions")
	if first != PromptCacheKey("openai", "model", "private instructions") || first == PromptCacheKey("openai", "other", "private instructions") {
		t.Fatal("cache key is not stable by provider/model/instructions")
	}
	if strings.Contains(first, "private") || !strings.HasPrefix(first, "jvpc_") {
		t.Fatalf("unsafe cache key %q", first)
	}
}
