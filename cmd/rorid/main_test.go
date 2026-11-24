package main

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestEnvUsesConfiguredValueAndFallback(t *testing.T) {
	t.Setenv("RORI_TEST_ENV", "configured")
	if got := env("RORI_TEST_ENV", "fallback"); got != "configured" {
		t.Fatal(got)
	}
	t.Setenv("RORI_TEST_ENV", "")
	if got := env("RORI_TEST_ENV", "fallback"); got != "fallback" {
		t.Fatal(got)
	}
}

func TestRunRejectsInvalidStartupConfiguration(t *testing.T) {
	original := os.Args
	t.Cleanup(func() { os.Args = original })
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	os.Args = []string{"rorid"}
	if err := run(context.Background(), log); err == nil || !strings.Contains(err.Error(), "usage") {
		t.Fatalf("missing mode error = %v", err)
	}
	os.Args = []string{"rorid", "api"}
	t.Setenv("DATABASE_URL", "")
	if err := run(context.Background(), log); err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("missing database error = %v", err)
	}
	os.Args = []string{"rorid", "unknown"}
	t.Setenv("DATABASE_URL", "postgres://unused")
	if err := run(context.Background(), log); err == nil || !strings.Contains(err.Error(), "unknown service mode") {
		t.Fatalf("unknown mode error = %v", err)
	}
}

func TestLoadStartupConfigValidatesAllModes(t *testing.T) {
	base := map[string]string{"DATABASE_URL": "postgres://example", "RORI_API_TOKEN": strings.Repeat("x", 32)}
	lookup := func(values map[string]string) environmentLookup {
		return func(key string) string {
			if configured, ok := values[key]; ok {
				return configured
			}
			return base[key]
		}
	}
	for _, mode := range []string{"api", "worker", "migrate"} {
		config, err := loadStartupConfig([]string{"rorid", mode}, lookup(nil))
		if err != nil || config.Mode != mode || config.Environment != "development" {
			t.Errorf("mode %s: config=%+v err=%v", mode, config, err)
		}
	}
	if _, err := loadStartupConfig([]string{"rorid", "reencrypt-credentials"}, lookup(nil)); err == nil || !strings.Contains(err.Error(), "KMS") {
		t.Fatalf("reencryption without KMS error = %v", err)
	}
	if config, err := loadStartupConfig([]string{"rorid", "health"}, func(string) string { return "" }); err != nil || config.DatabaseURL != "" {
		t.Fatalf("health config=%+v err=%v", config, err)
	}
}

func TestTenancyStrictDefaultsOnInProductionOnly(t *testing.T) {
	for _, test := range []struct {
		raw, environment string
		want             bool
	}{
		{"", "production", true}, {"", "development", false}, {"", "test", false},
		{"false", "production", false}, {"true", "development", true}, {"1", "development", true},
	} {
		got, err := tenancyStrict(func(key string) string {
			if key == "RORI_TENANCY_STRICT" {
				return test.raw
			}
			return ""
		}, test.environment)
		if err != nil || got != test.want {
			t.Errorf("RORI_TENANCY_STRICT=%q in %s: %v %v", test.raw, test.environment, got, err)
		}
	}
	if _, err := tenancyStrict(func(string) string { return "maybe" }, "production"); err == nil {
		t.Fatal("an unreadable setting was accepted")
	}
}

func TestBootstrapTokenPolicy(t *testing.T) {
	tests := []struct {
		name, environment string
		values            map[string]string
		wantToken         string
		wantError         string
	}{
		{"long development token", "development", map[string]string{"RORI_API_TOKEN": strings.Repeat("a", 32)}, strings.Repeat("a", 32), ""},
		{"short mode", "development", map[string]string{"RORI_API_TOKEN": "1234", "RORI_ALLOW_SHORT_BOOTSTRAP_TOKEN": "true"}, "1234", ""},
		{"short token rejected", "development", map[string]string{"RORI_API_TOKEN": "1234"}, "", "32 characters"},
		{"too short even in short mode", "development", map[string]string{"RORI_API_TOKEN": "123", "RORI_ALLOW_SHORT_BOOTSTRAP_TOKEN": "true"}, "", "at least 4"},
		{"disabled", "production", map[string]string{"RORI_DISABLE_BOOTSTRAP_TOKEN": "true"}, "", ""},
		{"production bootstrap rejected", "production", map[string]string{"RORI_API_TOKEN": strings.Repeat("a", 32)}, "", "disabled in production"},
		{"invalid disabled flag", "development", map[string]string{"RORI_DISABLE_BOOTSTRAP_TOKEN": "sometimes"}, "", "true or false"},
		{"invalid short flag", "development", map[string]string{"RORI_ALLOW_SHORT_BOOTSTRAP_TOKEN": "sometimes"}, "", "true or false"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			token, err := loadBootstrapToken(test.environment, func(key string) string { return test.values[key] })
			if token != test.wantToken || (test.wantError == "" && err != nil) || (test.wantError != "" && (err == nil || !strings.Contains(err.Error(), test.wantError))) {
				t.Fatalf("token=%q err=%v", token, err)
			}
		})
	}
}

func TestLocalEgressExceptionsRequireExplicitNonProductionOrigins(t *testing.T) {
	base := map[string]string{"DATABASE_URL": "postgres://fixture", "RORI_API_TOKEN": strings.Repeat("x", 32)}
	for _, tc := range []struct {
		environment, endpoints string
		allowed                bool
	}{
		{"development", "http://127.0.0.1:8811,http://localhost:8822", true},
		{"test", "https://[::1]:8811", true},
		{"test", "http://mock-openai:8090", true},
		{"development", "http://10.0.0.1:8811", false},
		{"development", "https://example.com", false},
		{"production", "http://127.0.0.1:8811", false},
	} {
		config := map[string]string{}
		for key, value := range base {
			config[key] = value
		}
		config["RORI_ENV"] = tc.environment
		config["RORI_EGRESS_LOCAL_ENDPOINTS"] = tc.endpoints
		_, err := loadStartupConfig([]string{"rorid", "api"}, mapLookup(config))
		if (err == nil) != tc.allowed {
			t.Fatalf("environment %s endpoints %s: %v", tc.environment, tc.endpoints, err)
		}
	}
}

func TestProductionDependencyValidation(t *testing.T) {
	complete := map[string]string{
		"RORI_KMS_KEY": "kms", "REDIS_URL": "rediss://:fixture@redis:6378", "REDIS_CA_CERT_FILE": "/mounted/ca.pem", "WORKOS_ISSUER": "issuer", "WORKOS_AUDIENCE": "audience",
		"WORKOS_WEBHOOK_SECRET": "webhook", "WORKOS_API_KEY": "api",
		"WORKOS_JWKS_URL": "https://api.workos.com/sso/jwks/client_test",
	}
	for _, mode := range []string{"api", "worker"} {
		config := startupConfig{Mode: mode, Environment: "production"}
		if err := validateManagedDependencies(config, func(key string) string { return complete[key] }); err != nil {
			t.Errorf("complete %s dependencies: %v", mode, err)
		}
	}
	for _, missing := range []string{"RORI_KMS_KEY", "REDIS_URL", "REDIS_CA_CERT_FILE", "WORKOS_ISSUER", "WORKOS_AUDIENCE", "WORKOS_JWKS_URL", "WORKOS_WEBHOOK_SECRET", "WORKOS_API_KEY"} {
		t.Run(missing, func(t *testing.T) {
			values := map[string]string{}
			for key, configured := range complete {
				values[key] = configured
			}
			delete(values, missing)
			if err := validateManagedDependencies(startupConfig{Mode: "api", Environment: "production"}, func(key string) string { return values[key] }); err == nil {
				t.Fatal("expected missing dependency error")
			}
		})
	}
}

func TestProductionCannotSilentlyBecomeDevelopmentOrUseCleartextRedis(t *testing.T) {
	for _, environment := range []string{"prod", "beta", "Production"} {
		_, err := loadStartupConfig([]string{"rorid", "worker"}, mapLookup(map[string]string{"DATABASE_URL": "postgres://fixture", "RORI_ENV": environment}))
		if err == nil || !strings.Contains(err.Error(), "RORI_ENV") {
			t.Fatal("unrecognized environment accepted", environment, err)
		}
	}
	err := validateManagedDependencies(startupConfig{Mode: "worker", Environment: "production"}, mapLookup(map[string]string{"RORI_KMS_KEY": "key", "REDIS_URL": "redis://fixture:6379", "REDIS_CA_CERT_FILE": "/fixture/ca.pem"}))
	if err == nil || !strings.Contains(err.Error(), "rediss") {
		t.Fatal("production cleartext Redis accepted", err)
	}
}

func TestManagedEnvironmentAndDatabaseTLSFailClosed(t *testing.T) {
	for _, marker := range []string{"K_SERVICE", "CLOUD_RUN_JOB", "CLOUD_RUN_WORKER_POOL"} {
		for _, environment := range []string{"", "development", "test"} {
			_, err := loadStartupConfig([]string{"rorid", "worker"}, mapLookup(map[string]string{marker: "managed", "RORI_ENV": environment}))
			if err == nil || !strings.Contains(err.Error(), "RORI_ENV=production") {
				t.Fatalf("managed environment accepted: %s %q %v", marker, environment, err)
			}
		}
	}
	for _, endpoint := range []string{"postgres://fixture/db", "postgres://fixture/db?sslmode=disable", "postgres://fixture/db?sslmode=require", "postgres://fixture/db?sslmode=verify-full", "postgres://fixture/db?sslmode=verify-ca&sslrootcert=/ca.pem"} {
		_, err := loadStartupConfig([]string{"rorid", "migrate"}, mapLookup(map[string]string{"RORI_ENV": "production", "DATABASE_URL": endpoint}))
		if err == nil || !strings.Contains(err.Error(), "verify-full") {
			t.Fatalf("unverified database TLS accepted: %v", err)
		}
	}
	_, err := loadStartupConfig([]string{"rorid", "migrate"}, mapLookup(map[string]string{"RORI_ENV": "production", "DATABASE_URL": "postgres://verified.example/db?sslmode=verify-full&sslrootcert=/var/run/rori/database-ca/ca.pem"}))
	if err != nil {
		t.Fatal(err)
	}
}

func TestHealthCheck(t *testing.T) {
	healthy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	defer healthy.Close()
	if err := checkHealth(context.Background(), healthy.URL, healthy.Client()); err != nil {
		t.Fatal(err)
	}
	unhealthy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }))
	defer unhealthy.Close()
	if err := checkHealth(context.Background(), unhealthy.URL, unhealthy.Client()); err == nil || !strings.Contains(err.Error(), "503") {
		t.Fatalf("health error=%v", err)
	}
}

func TestProviderEnvironmentLookup(t *testing.T) {
	values := map[string]string{"OPENAI_API_KEY": "openai", "GEMINI_API_KEY": "gemini", "GEMINI_BASE_URL": "https://gemini.example"}
	lookup := func(key string) string { return values[key] }
	openAI := providerFromEnvironment("openai", lookup)
	if openAI.APIKey != "openai" || openAI.Endpoint != "https://api.openai.com/v1/responses" {
		t.Fatalf("openai=%+v", openAI)
	}
	gemini := providerFromEnvironment("google-gemini", lookup)
	if gemini.APIKey != "gemini" || gemini.Endpoint != "https://gemini.example" {
		t.Fatalf("gemini=%+v", gemini)
	}
	if unsupported := providerFromEnvironment("unknown", lookup); unsupported != (providerEnvironment{}) {
		t.Fatalf("unsupported=%+v", unsupported)
	}
	if got := (credentialClient{credentialID: "credential-1"}).CredentialID(); got != "credential-1" {
		t.Fatal(got)
	}
}
