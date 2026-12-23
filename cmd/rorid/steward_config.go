package main

import (
	"strconv"
	"strings"

	"github.com/OlegGitH/Rori/internal/provider"
	"github.com/OlegGitH/Rori/internal/state"
	"github.com/OlegGitH/Rori/internal/steward"
)

// stewardDefaults turns the configured routes into the steward's per-slot
// defaults: the complexity models for the executive and the role models for
// specialists, each followed by its configured fallbacks.
func stewardDefaults(config apiRuntimeConfig) steward.Defaults {
	defaults := steward.Defaults{}
	executive := map[string]string{"quick": config.QuickModel, "standard": config.StandardModel, "hard": config.HardModel}
	for _, tier := range steward.Tiers {
		primary := executive[tier]
		if primary == "" {
			primary = provider.Reference("openai", config.OpenAIModel)
		}
		defaults[steward.SlotKey("jarvis", tier)] = append([]string{primary}, config.FallbackModels["jarvis"]...)
		for role, reference := range config.RoleModels {
			defaults[steward.SlotKey(role, tier)] = append([]string{reference}, config.FallbackModels[role]...)
		}
	}
	return defaults
}

// environmentProviders lists providers with a key in the process environment.
func environmentProviders(lookup environmentLookup) map[string]bool {
	providers := map[string]bool{}
	for _, name := range []string{"openai", "google-gemini", "anthropic", "perplexity", "mistral", "groq", "openrouter", "huggingface", "local"} {
		if providerFromEnvironment(name, lookup).APIKey != "" {
			providers[name] = true
		}
	}
	return providers
}

// budgetDefaults are the limits an organization starts with. Zero disables a
// limit; operators change them per organization through the API.
func budgetDefaults(lookup environmentLookup) state.BudgetSettings {
	usd := func(key, fallback string) *float64 {
		value, err := strconv.ParseFloat(value(lookup, key, fallback), 64)
		if err != nil || value <= 0 {
			return nil
		}
		return &value
	}
	settings := state.BudgetSettings{
		RunUSD: usd("RORI_RUN_BUDGET_USD", "2"), DailyUSD: usd("RORI_DAILY_BUDGET_USD", "25"), MonthlyUSD: usd("RORI_MONTHLY_BUDGET_USD", "300"),
		ProviderMonthlyUSD: map[string]float64{}, ExplorationRate: 0.10,
	}
	if tokens, err := strconv.ParseInt(value(lookup, "RORI_RUN_BUDGET_TOKENS", "3000000"), 10, 64); err == nil && tokens > 0 {
		settings.RunTokens = &tokens
	}
	if rate, err := strconv.ParseFloat(value(lookup, "RORI_EXPLORATION_RATE", "0.10"), 64); err == nil && rate >= 0 && rate <= 0.5 {
		settings.ExplorationRate = rate
	}
	// RORI_PROVIDER_MONTHLY_BUDGETS=anthropic=50,openai=100
	for _, item := range strings.Split(lookup("RORI_PROVIDER_MONTHLY_BUDGETS"), ",") {
		name, amount, found := strings.Cut(strings.TrimSpace(item), "=")
		if limit, err := strconv.ParseFloat(strings.TrimSpace(amount), 64); found && err == nil && limit > 0 {
			settings.ProviderMonthlyUSD[strings.TrimSpace(name)] = limit
		}
	}
	return settings
}
