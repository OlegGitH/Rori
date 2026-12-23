package main

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/OlegGitH/Rori/internal/identity"
	"github.com/OlegGitH/Rori/internal/providercontrol"
	"github.com/OlegGitH/Rori/internal/ratelimit"
	"github.com/OlegGitH/Rori/internal/state"
	"github.com/OlegGitH/Rori/internal/vault"
)

type testVault struct{}

func (testVault) Seal(_, _, secret string) ([]byte, []byte, error) {
	return []byte(secret), []byte("nonce"), nil
}
func (testVault) Open(_, _ string, ciphertext, _ []byte) (string, error) {
	return string(ciphertext), nil
}
func (testVault) Version() int { return 1 }

type testProviderControl struct {
	pingErr error
	closed  bool
}

func (*testProviderControl) Acquire(context.Context, string, string, string, string) (providercontrol.Lease, error) {
	return nil, nil
}
func (c *testProviderControl) Ping(context.Context) error { return c.pingErr }
func (c *testProviderControl) Close() error               { c.closed = true; return nil }

type testLimiter struct {
	pingErr error
	closed  bool
}

func (*testLimiter) Allow(context.Context, string, ratelimit.Policy) (ratelimit.Result, error) {
	return ratelimit.Result{Allowed: true}, nil
}
func (l *testLimiter) Ping(context.Context) error { return l.pingErr }
func (l *testLimiter) Close() error               { l.closed = true; return nil }

type testVerifier struct{}

func (testVerifier) Verify(context.Context, string) (identity.Claims, error) {
	return identity.Claims{}, nil
}

func testLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func mapLookup(values map[string]string) environmentLookup {
	return func(key string) string { return values[key] }
}

func TestRunServiceDispatchesHealthAndReportsPersistentStoreFailure(t *testing.T) {
	var endpoint string
	dependencies := serviceDependencies{
		health:    func(_ context.Context, configured string, _ *http.Client) error { endpoint = configured; return nil },
		openStore: func(context.Context, string) (*state.Store, error) { return nil, errors.New("database unavailable") },
	}
	if err := runService(context.Background(), testLog(), startupConfig{Mode: "health"}, mapLookup(nil), dependencies); err != nil {
		t.Fatal(err)
	}
	if endpoint != "http://127.0.0.1:8080/readyz" {
		t.Fatalf("health endpoint = %q", endpoint)
	}
	for _, mode := range []string{"api", "worker", "reencrypt-credentials"} {
		err := runService(context.Background(), testLog(), startupConfig{Mode: mode, DatabaseURL: "db"}, mapLookup(nil), dependencies)
		if err == nil || !strings.Contains(err.Error(), "open database") {
			t.Fatalf("%s error = %v", mode, err)
		}
	}
}

func TestRunMigrationReportsEachConstructionFailure(t *testing.T) {
	want := errors.New("migration failed")
	dependencies := serviceDependencies{migrate: func(context.Context, string) error { return want }}
	if err := runMigration(context.Background(), "db", dependencies); err == nil || !errors.Is(err, want) {
		t.Fatalf("migration error = %v", err)
	}
	dependencies.migrate = func(context.Context, string) error { return nil }
	dependencies.openStore = func(context.Context, string) (*state.Store, error) { return nil, errors.New("open failed") }
	if err := runMigration(context.Background(), "db", dependencies); err == nil || !strings.Contains(err.Error(), "open migrated") {
		t.Fatalf("open error = %v", err)
	}
}

func TestSecretVaultSelectionAndCleanup(t *testing.T) {
	closed := false
	dependencies := serviceDependencies{
		newKMS: func(context.Context, string) (vaultResource, error) {
			return vaultResource{Service: testVault{}, close: func() error { closed = true; return nil }}, nil
		},
		loadVault: func() (vault.Service, error) { return testVault{}, nil },
	}
	service, cleanup, err := loadSecretVault(context.Background(), "development", mapLookup(map[string]string{"RORI_KMS_KEY": "key"}), dependencies)
	if err != nil || service.Version() != 1 {
		t.Fatalf("KMS service=%T err=%v", service, err)
	}
	cleanup()
	if !closed {
		t.Fatal("KMS resource was not closed")
	}
	dependencies.newKMS = func(context.Context, string) (vaultResource, error) { return vaultResource{}, errors.New("kms failed") }
	if _, _, err = loadSecretVault(context.Background(), "development", mapLookup(map[string]string{"RORI_KMS_KEY": "key"}), dependencies); err == nil {
		t.Fatal("KMS failure was ignored")
	}
	if _, _, err = loadSecretVault(context.Background(), "production", mapLookup(nil), dependencies); err == nil {
		t.Fatal("production accepted a local vault")
	}
}

func TestProviderControlLifecycle(t *testing.T) {
	dependencies := serviceDependencies{}
	control, cleanup, err := loadProviderControl(context.Background(), "development", mapLookup(nil), dependencies)
	if err != nil || control != nil {
		t.Fatalf("optional control=%T err=%v", control, err)
	}
	cleanup()
	if _, _, err = loadProviderControl(context.Background(), "production", mapLookup(nil), dependencies); err == nil {
		t.Fatal("production accepted missing Redis")
	}
	dependencies.newProviderControl = func(string, int, int) (providerControlResource, error) { return nil, errors.New("create failed") }
	if _, _, err = loadProviderControl(context.Background(), "development", mapLookup(map[string]string{"REDIS_URL": "redis"}), dependencies); err == nil {
		t.Fatal("constructor failure was ignored")
	}
	failing := &testProviderControl{pingErr: errors.New("ping failed")}
	dependencies.newProviderControl = func(string, int, int) (providerControlResource, error) { return failing, nil }
	if _, _, err = loadProviderControl(context.Background(), "development", mapLookup(map[string]string{"REDIS_URL": "redis"}), dependencies); err == nil || !failing.closed {
		t.Fatalf("ping error=%v closed=%v", err, failing.closed)
	}
	working := &testProviderControl{}
	dependencies.newProviderControl = func(string, int, int) (providerControlResource, error) { return working, nil }
	control, cleanup, err = loadProviderControl(context.Background(), "development", mapLookup(map[string]string{"REDIS_URL": "redis"}), dependencies)
	if err != nil || control != working {
		t.Fatalf("control=%T err=%v", control, err)
	}
	cleanup()
	if !working.closed {
		t.Fatal("control was not closed")
	}
}

func TestAPIDependencySelection(t *testing.T) {
	dependencies := serviceDependencies{newIdentity: func(identity.WorkOSConfig) (identity.Verifier, error) { return testVerifier{}, nil }}
	if verifier, err := loadIdentity(identity.WorkOSConfig{}, "development", dependencies); err != nil || verifier != nil {
		t.Fatalf("optional identity=%T err=%v", verifier, err)
	}
	if _, err := loadIdentity(identity.WorkOSConfig{}, "production", dependencies); err == nil {
		t.Fatal("production accepted missing identity")
	}
	if _, err := loadIdentity(identity.WorkOSConfig{Issuer: "issuer"}, "development", dependencies); err == nil {
		t.Fatal("partial identity configuration accepted")
	}
	if verifier, err := loadIdentity(identity.WorkOSConfig{Issuer: "issuer", Audience: "audience"}, "development", dependencies); err != nil || verifier == nil {
		t.Fatalf("identity=%T err=%v", verifier, err)
	}
	portalCalled := false
	dependencies.newAdminPortal = func(string) adminPortal {
		portalCalled = true
		return func(context.Context, string, string, string) (string, error) { return "url", nil }
	}
	if portal, err := loadAdminPortal("key", "development", dependencies); err != nil || portal == nil || !portalCalled {
		t.Fatalf("portal=%v called=%v err=%v", portal != nil, portalCalled, err)
	}
	if _, err := loadAdminPortal("", "production", dependencies); err == nil {
		t.Fatal("production accepted missing admin portal")
	}
}

func TestRequestLimiterLifecycle(t *testing.T) {
	dependencies := serviceDependencies{}
	limiter, cleanup, err := loadRequestLimiter(context.Background(), "", "development", dependencies)
	if err != nil || limiter != nil {
		t.Fatalf("optional limiter=%T err=%v", limiter, err)
	}
	cleanup()
	if _, _, err = loadRequestLimiter(context.Background(), "", "production", dependencies); err == nil {
		t.Fatal("production accepted missing Redis")
	}
	dependencies.newLimiter = func(string) (limiterResource, error) { return nil, errors.New("create failed") }
	if _, _, err = loadRequestLimiter(context.Background(), "redis", "development", dependencies); err == nil {
		t.Fatal("constructor failure was ignored")
	}
	failing := &testLimiter{pingErr: errors.New("ping failed")}
	dependencies.newLimiter = func(string) (limiterResource, error) { return failing, nil }
	if _, _, err = loadRequestLimiter(context.Background(), "redis", "production", dependencies); err == nil || !failing.closed {
		t.Fatalf("ping error=%v closed=%v", err, failing.closed)
	}
	development := &testLimiter{pingErr: errors.New("offline")}
	dependencies.newLimiter = func(string) (limiterResource, error) { return development, nil }
	limiter, cleanup, err = loadRequestLimiter(context.Background(), "redis", "development", dependencies)
	if err != nil || limiter != development {
		t.Fatalf("fallback limiter=%T err=%v", limiter, err)
	}
	cleanup()
	if !development.closed {
		t.Fatal("limiter was not closed")
	}
}

func TestRuntimeConfigurationDefaultsAndOverrides(t *testing.T) {
	defaults := loadAPIRuntimeConfig(mapLookup(nil))
	if defaults.Listen != "127.0.0.1:8080" || defaults.OpenAIModel == "" || defaults.RoleModels["critic"] == "" {
		t.Fatalf("defaults=%+v", defaults)
	}
	values := map[string]string{"RORI_LISTEN": ":9999", "OPENAI_MODEL": "custom", "WORKOS_ISSUER": "issuer", "WORKOS_AUDIENCE": "audience", "REDIS_URL": "redis"}
	configured := loadAPIRuntimeConfig(mapLookup(values))
	if configured.Listen != ":9999" || configured.OpenAIModel != "custom" || configured.Identity.Issuer != "issuer" || configured.RedisURL != "redis" {
		t.Fatalf("configured=%+v", configured)
	}
	temporal := loadTemporalConfig(mapLookup(map[string]string{"TEMPORAL_ADDRESS": "temporal:7233", "TEMPORAL_NAMESPACE": "namespace", "TEMPORAL_API_KEY": "secret", "TEMPORAL_SERVER_NAME": "server"}))
	if temporal.Address != "temporal:7233" || temporal.Namespace != "namespace" || temporal.APIKey != "secret" || temporal.ServerName != "server" {
		t.Fatalf("temporal=%+v", temporal)
	}
	called := false
	closeResource(func() error { called = true; return errors.New("ignored") })
	closeResource(nil)
	if !called {
		t.Fatal("cleanup was not called")
	}
}

func TestDefaultDependenciesConstructLocalResources(t *testing.T) {
	t.Setenv("RORI_VAULT_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	dependencies := defaultServiceDependencies()
	if dependencies.migrate == nil || dependencies.openStore == nil || dependencies.health == nil {
		t.Fatal("default dependencies are incomplete")
	}
	service, err := dependencies.loadVault()
	if err != nil || service.Version() != 1 {
		t.Fatalf("vault=%T err=%v", service, err)
	}
	server := dependencies.newHTTPServer(":8081", http.NotFoundHandler())
	httpServer, ok := server.(*http.Server)
	if !ok || httpServer.Addr != ":8081" || httpServer.ReadHeaderTimeout != 5*time.Second {
		t.Fatalf("server=%#v", server)
	}
	if _, err = dependencies.newKMS(context.Background(), ""); err == nil {
		t.Fatal("empty KMS key was accepted")
	}
	if _, err = dependencies.newProviderControl("://bad", 5, 20); err == nil {
		t.Fatal("invalid provider Redis URL was accepted")
	}
	if _, err = dependencies.newLimiter("://bad"); err == nil {
		t.Fatal("invalid limiter Redis URL was accepted")
	}
	if _, err = dependencies.newIdentity(identity.WorkOSConfig{}); err == nil {
		t.Fatal("invalid WorkOS configuration was accepted")
	}
}
