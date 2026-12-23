// Package modelcatalog holds the built-in knowledge about model routes: list
// prices, function-tool support, and the conservative price used for routes
// nobody has priced. Operators override prices per organization; the model
// steward reads both.
package modelcatalog

import (
	"strings"

	"github.com/OlegGitH/Rori/internal/provider"
)

// Price is a USD list price per one million tokens.
type Price struct {
	InputPerM  float64 `json:"input_usd_per_m"`
	OutputPerM float64 `json:"output_usd_per_m"`
}

// Cost returns the USD cost of a token count at this price.
func (p Price) Cost(input, output int64) float64 {
	return (float64(input)*p.InputPerM + float64(output)*p.OutputPerM) / 1_000_000
}

// Conservative prices an unknown route as an expensive frontier model, so
// budgets stay safe until an operator records the real price.
var Conservative = Price{InputPerM: 15, OutputPerM: 75}

// RateCard names the source of the built-in prices.
const RateCard = "standard API list prices · 2026-09-28"

type Entry struct {
	Reference string
	Price     Price
}

// builtin lists standard API list prices. Keep it small and explicit:
// unlisted models are unpriced rather than guessed.
var builtin = []Entry{
	{"openai::gpt-5.6-sol", Price{4, 20}},
	{"openai::gpt-5.6-terra", Price{2, 12}},
	{"openai::gpt-5.6-luna", Price{.2, 1.2}},
	{"openai::gpt-4.1", Price{2, 8}},
	{"anthropic::claude-sonnet-4-6", Price{3, 15}},
	{"google-gemini::gemini-3.8-flash", Price{.75, 3.75}},
	{"google-gemini::gemini-3.5-flash-lite", Price{.3, 2.5}},
}

// Known returns the built-in routes.
func Known() []Entry { return append([]Entry(nil), builtin...) }

// Lookup returns the built-in price of a route. Model names match by family
// so dated snapshots and dotted aliases share a price.
func Lookup(reference string) (Price, bool) {
	model := strings.ToLower(reference)
	if p, name, err := provider.ParseReference(reference); err == nil {
		if p == "apinex" {
			return Price{}, false
		}
		// A model on the operator's own hardware has no price per token.
		if p == "local" {
			return Price{}, true
		}
		model = strings.ToLower(name)
	}
	model = strings.ReplaceAll(model, ".", "-")
	for _, entry := range builtin {
		_, name, _ := provider.ParseReference(entry.Reference)
		if strings.Contains(model, strings.ReplaceAll(name, ".", "-")) {
			return entry.Price, true
		}
	}
	return Price{}, false
}

// FunctionTools reports whether the runtime's adapter for a provider supports
// runtime-declared function tools.
func FunctionTools(providerName string) bool {
	switch providerName {
	case "openai", "anthropic", "google-gemini", "local":
		return true
	}
	return false
}

// Normalize returns the canonical provider::model form of a route, or the
// input unchanged when it cannot be parsed.
func Normalize(reference string) string {
	providerName, name, err := provider.ParseReference(reference)
	if err != nil {
		return strings.TrimSpace(reference)
	}
	return provider.Reference(providerName, name)
}

// MaxOutputTokens is the output reservation used to estimate a call before it
// is made; it matches the adapters' output caps.
func MaxOutputTokens(providerName string) int64 {
	if providerName == "openai" {
		return 8192
	}
	return 4096
}

// defaultHosts are the API hosts the adapters call when no base URL is
// configured; egress rules must allow them.
var defaultHosts = map[string]string{
	"openai": "api.openai.com", "anthropic": "api.anthropic.com", "google-gemini": "generativelanguage.googleapis.com",
	"perplexity": "api.perplexity.ai", "mistral": "api.mistral.ai", "groq": "api.groq.com", "openrouter": "openrouter.ai",
	"huggingface": "router.huggingface.co", "apinex": "api.apinex.bond",
}

// Host returns the host a provider client contacts: the configured
// endpoint's host, or the provider's default.
func Host(providerName, endpoint string) string {
	if endpoint != "" {
		rest := endpoint
		if _, after, found := strings.Cut(rest, "://"); found {
			rest = after
		}
		host, _, _ := strings.Cut(rest, "/")
		host, _, _ = strings.Cut(host, ":")
		return strings.ToLower(host)
	}
	return defaultHosts[providerName]
}

// DefaultHosts lists every provider's default API host.
func DefaultHosts() map[string]string {
	hosts := make(map[string]string, len(defaultHosts))
	for name, host := range defaultHosts {
		hosts[name] = host
	}
	return hosts
}
