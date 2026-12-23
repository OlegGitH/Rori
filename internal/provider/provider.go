// Package provider contains model-provider routing primitives shared by the
// API and worker. A frozen model reference uses provider::model so model IDs
// may still contain slashes (for example OpenRouter IDs).
package provider

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
)

func ParseReference(reference string) (provider, model string, err error) {
	reference = strings.TrimSpace(reference)
	if reference == "" {
		return "", "", errors.New("model reference is empty")
	}
	parts := strings.SplitN(reference, "::", 2)
	if len(parts) == 1 {
		return "openai", parts[0], nil
	}
	provider, model = strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
	if provider == "codex" {
		provider = "openai"
	}
	if provider == "gemini" {
		provider = "google-gemini"
	}
	if provider == "pplx" {
		provider = "perplexity"
	}
	if provider == "hf" {
		provider = "huggingface"
	}
	if provider == "ollama" {
		provider = "local"
	}
	if provider == "" || model == "" {
		return "", "", errors.New("invalid provider model reference")
	}
	switch provider {
	case "openai", "google-gemini", "anthropic", "perplexity", "mistral", "groq", "openrouter", "huggingface", "apinex", "local":
		return provider, model, nil
	default:
		return "", "", errors.New("provider runtime is not supported")
	}
}

func Reference(provider, model string) string { return provider + "::" + model }

// PromptCacheKey keeps provider routing stable for identical model instructions
// without sending the instructions themselves as metadata.
func PromptCacheKey(provider, model, instructions string) string {
	digest := sha256.Sum256([]byte(provider + "\x00" + model + "\x00" + instructions))
	return fmt.Sprintf("jvpc_%x", digest[:16])
}
