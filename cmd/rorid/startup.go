package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/OlegGitH/Rori/internal/databaseconfig"
	"github.com/OlegGitH/Rori/internal/egress"
	"github.com/OlegGitH/Rori/internal/provider/openai"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

type environmentLookup func(string) string

type startupConfig struct {
	Mode           string
	Environment    string
	DatabaseURL    string
	BootstrapToken string
	// StrictTenancy makes store calls without an explicit organization fail
	// instead of using the bootstrap organization (RORI_TENANCY_STRICT; on by
	// default in production).
	StrictTenancy bool
}

func value(lookup environmentLookup, key, fallback string) string {
	if configured := lookup(key); configured != "" {
		return configured
	}
	return fallback
}

// tenancyStrict reads RORI_TENANCY_STRICT. Production refuses the bootstrap
// fallback unless an operator turns it off explicitly; elsewhere it is opt-in.
func tenancyStrict(lookup environmentLookup, environment string) (bool, error) {
	raw := lookup("RORI_TENANCY_STRICT")
	if raw == "" {
		return environment == "production", nil
	}
	strict, err := strconv.ParseBool(raw)
	if err != nil {
		return false, errors.New("RORI_TENANCY_STRICT must be true or false")
	}
	return strict, nil
}

func loadStartupConfig(args []string, lookup environmentLookup) (startupConfig, error) {
	if len(args) != 2 {
		return startupConfig{}, errors.New("usage: rorid api|worker|migrate|reencrypt-credentials|health")
	}
	config := startupConfig{Mode: args[1], Environment: value(lookup, "RORI_ENV", "development"), DatabaseURL: lookup("DATABASE_URL")}
	if (lookup("K_SERVICE") != "" || lookup("CLOUD_RUN_JOB") != "" || lookup("CLOUD_RUN_WORKER_POOL") != "") && lookup("RORI_ENV") != "production" {
		return startupConfig{}, errors.New("managed Cloud Run services require explicit RORI_ENV=production")
	}
	if config.Environment != "development" && config.Environment != "test" && config.Environment != "production" {
		return startupConfig{}, errors.New("RORI_ENV must be development, test or production")
	}
	strict, err := tenancyStrict(lookup, config.Environment)
	if err != nil {
		return startupConfig{}, err
	}
	config.StrictTenancy = strict
	switch config.Mode {
	case "health":
		return config, nil
	case "api", "worker", "migrate", "reencrypt-credentials":
	default:
		return startupConfig{}, errors.New("unknown service mode")
	}
	if config.DatabaseURL == "" {
		return startupConfig{}, errors.New("DATABASE_URL is required")
	}
	localEndpoints := references(lookup("RORI_EGRESS_LOCAL_ENDPOINTS"))
	if config.Environment == "production" && len(localEndpoints) != 0 {
		return startupConfig{}, errors.New("local egress exceptions are forbidden in production")
	}
	if err := egress.ValidateLocalEndpoints(localEndpoints); err != nil {
		return startupConfig{}, err
	}
	if endpoint := lookup("RORI_LOCAL_MODEL_URL"); endpoint != "" {
		if config.Environment == "production" {
			return startupConfig{}, errors.New("RORI_LOCAL_MODEL_URL is not supported in production")
		}
		if _, err := openai.NewLocal("local", "model", endpoint); err != nil {
			return startupConfig{}, fmt.Errorf("RORI_LOCAL_MODEL_URL: %w", err)
		}
		if _, err := localModelOrigin(endpoint); err != nil {
			return startupConfig{}, fmt.Errorf("RORI_LOCAL_MODEL_URL: %w", err)
		}
	}
	if _, err := webReadMode(lookup); err != nil {
		return startupConfig{}, err
	}
	if _, err := loadMailConfig(lookup, config.Environment == "production"); err != nil {
		return startupConfig{}, err
	}
	if _, err := mcpCallsEnabled(lookup); err != nil {
		return startupConfig{}, err
	}
	if config.Environment == "production" {
		if err := databaseconfig.RequireVerifiedTLS(config.DatabaseURL); err != nil {
			return startupConfig{}, err
		}
	}
	if config.Mode == "api" {
		token, err := loadBootstrapToken(config.Environment, lookup)
		if err != nil {
			return startupConfig{}, err
		}
		config.BootstrapToken = token
	}
	if err := validateManagedDependencies(config, lookup); err != nil {
		return startupConfig{}, err
	}
	return config, nil
}

func loadBootstrapToken(environment string, lookup environmentLookup) (string, error) {
	disabled, err := strconv.ParseBool(value(lookup, "RORI_DISABLE_BOOTSTRAP_TOKEN", "false"))
	if err != nil {
		return "", errors.New("RORI_DISABLE_BOOTSTRAP_TOKEN must be true or false")
	}
	allowShort, err := strconv.ParseBool(value(lookup, "RORI_ALLOW_SHORT_BOOTSTRAP_TOKEN", "false"))
	if err != nil {
		return "", errors.New("RORI_ALLOW_SHORT_BOOTSTRAP_TOKEN must be true or false")
	}
	token := lookup("RORI_API_TOKEN")
	if disabled {
		return "", nil
	}
	if environment == "production" {
		return "", errors.New("RORI_API_TOKEN bootstrap authentication must be disabled in production")
	}
	if len(token) < 32 && !allowShort {
		return "", errors.New("RORI_API_TOKEN must contain at least 32 characters")
	}
	if len(token) < 4 {
		return "", errors.New("RORI_API_TOKEN must contain at least 4 characters in short-token mode")
	}
	return token, nil
}

func validateManagedDependencies(config startupConfig, lookup environmentLookup) error {
	if config.Mode == "reencrypt-credentials" && lookup("RORI_KMS_KEY") == "" {
		return errors.New("RORI_KMS_KEY is required to re-encrypt credentials")
	}
	if config.Environment != "production" || config.Mode == "migrate" {
		return nil
	}
	if lookup("RORI_KMS_KEY") == "" {
		return errors.New("RORI_KMS_KEY is required in production")
	}
	if config.Mode == "api" || config.Mode == "worker" {
		endpoint, err := url.Parse(lookup("REDIS_URL"))
		if err != nil || endpoint.Scheme != "rediss" || endpoint.Host == "" {
			return errors.New("production Redis requires an explicit rediss URL")
		}
		password, hasPassword := endpoint.User.Password()
		if !hasPassword || password == "" {
			return errors.New("production Redis requires AUTH credentials supplied through the secret URL")
		}
		if lookup("REDIS_CA_CERT_FILE") == "" {
			return errors.New("REDIS_CA_CERT_FILE is required for managed Redis in production")
		}
	}
	if config.Mode == "worker" {
		if lookup("REDIS_URL") == "" {
			return errors.New("REDIS_URL is required in production")
		}
		return nil
	}
	if config.Mode != "api" {
		return nil
	}
	required := []struct{ key, message string }{
		{"WORKOS_ISSUER", "WORKOS_ISSUER and WORKOS_AUDIENCE are required in production"},
		{"WORKOS_AUDIENCE", "WORKOS_ISSUER and WORKOS_AUDIENCE are required in production"},
		{"WORKOS_JWKS_URL", "WORKOS_JWKS_URL is required in production"},
		{"WORKOS_WEBHOOK_SECRET", "WORKOS_WEBHOOK_SECRET is required in production"},
		{"WORKOS_API_KEY", "WORKOS_API_KEY is required in production"},
		{"REDIS_URL", "REDIS_URL is required in production"},
	}
	for _, item := range required {
		if lookup(item.key) == "" {
			return errors.New(item.message)
		}
	}
	return nil
}

func checkHealth(ctx context.Context, endpoint string, client *http.Client) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	if client == nil {
		client = &http.Client{Timeout: 2 * time.Second}
	}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("unhealthy: %d", response.StatusCode)
	}
	return nil
}

// localModelOrigin is the one private address the local provider may reach. It
// exempts model calls only: web reading and tools keep refusing it.
func localModelOrigin(endpoint string) (string, error) {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return "", errors.New("must be an HTTP(S) URL")
	}
	origin := parsed.Scheme + "://" + parsed.Host
	if egress.ValidateLocalEndpoints([]string{origin}) != nil {
		return "", errors.New("must name a loopback address or a single-word host such as local-model")
	}
	return origin, nil
}

type providerEnvironment struct {
	APIKey   string
	Endpoint string
}

func providerFromEnvironment(name string, lookup environmentLookup) providerEnvironment {
	if name == "openai" {
		return providerEnvironment{APIKey: lookup("OPENAI_API_KEY"), Endpoint: value(lookup, "OPENAI_BASE_URL", "https://api.openai.com/v1/responses")}
	}
	if name == "local" {
		// A local server needs no key. Its address is what makes it configured.
		if endpoint := lookup("RORI_LOCAL_MODEL_URL"); endpoint != "" {
			return providerEnvironment{APIKey: value(lookup, "RORI_LOCAL_MODEL_KEY", "local"), Endpoint: endpoint}
		}
		return providerEnvironment{}
	}
	variables := map[string][2]string{
		"google-gemini": {"GEMINI_API_KEY", "GEMINI_BASE_URL"},
		"anthropic":     {"ANTHROPIC_API_KEY", "ANTHROPIC_BASE_URL"},
		"perplexity":    {"PERPLEXITY_API_KEY", "PERPLEXITY_BASE_URL"},
		"mistral":       {"MISTRAL_API_KEY", "MISTRAL_BASE_URL"},
		"groq":          {"GROQ_API_KEY", "GROQ_BASE_URL"},
		"openrouter":    {"OPENROUTER_API_KEY", "OPENROUTER_BASE_URL"},
		"huggingface":   {"HF_TOKEN", "HUGGINGFACE_BASE_URL"},
	}
	keys, ok := variables[name]
	if !ok {
		return providerEnvironment{}
	}
	return providerEnvironment{APIKey: lookup(keys[0]), Endpoint: lookup(keys[1])}
}
