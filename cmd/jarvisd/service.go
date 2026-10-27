package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"go.temporal.io/sdk/worker"
	"paro/internal/api"
	"paro/internal/durable"
	"paro/internal/egress"
	"paro/internal/identity"
	"paro/internal/maintenance"
	"paro/internal/provider"
	"paro/internal/state"
	"paro/internal/steward"
	"paro/internal/temporalx"
	"paro/internal/vault"
)

const databaseGrants = `GRANT USAGE ON SCHEMA public TO jarvis;
 GRANT SELECT,INSERT,UPDATE ON ALL TABLES IN SCHEMA public TO jarvis;
 -- The global identity registry is intentionally writable by the trusted API:
 -- typed administrator operations and signed WorkOS ingestion synchronize it.
 -- These are not SELECT-only grants and are not claimed as forced tenant RLS.
 GRANT SELECT,INSERT,UPDATE ON organizations,organization_memberships TO jarvis;
 GRANT EXECUTE ON FUNCTION jarvis_authenticate_alien(bytea),jarvis_authenticate_token(bytea),jarvis_device_identity(text),jarvis_enrollment_identity(text),jarvis_has_run_capacity(text,text) TO jarvis;
 GRANT DELETE ON device_auth_nonces TO jarvis;
 GRANT DELETE ON egress_rules TO jarvis;
 GRANT USAGE,SELECT ON ALL SEQUENCES IN SCHEMA public TO jarvis;
 REVOKE UPDATE,DELETE,TRUNCATE ON events FROM jarvis;
 REVOKE UPDATE,DELETE,TRUNCATE ON alien_entries,alien_project_context FROM jarvis;
 REVOKE UPDATE,DELETE,TRUNCATE ON identity_webhook_events FROM jarvis;
 REVOKE ALL ON goose_db_version FROM jarvis;`

func runService(ctx context.Context, log *slog.Logger, config startupConfig, lookup environmentLookup, dependencies serviceDependencies) error {
	if config.Mode == "health" {
		return dependencies.health(ctx, value(lookup, "JARVIS_HEALTH_URL", "http://127.0.0.1:8080/readyz"), nil)
	}
	if config.Mode == "migrate" {
		return runMigration(ctx, config.DatabaseURL, dependencies)
	}
	store, err := openInitializedStore(ctx, config.DatabaseURL, dependencies)
	if err != nil {
		return err
	}
	defer store.Close()
	if config.Environment == "production" && (config.Mode == "api" || config.Mode == "worker") {
		if err := verifyRuntimeDatabaseRole(ctx, store); err != nil {
			return err
		}
	}
	if config.Mode == "reencrypt-credentials" {
		return runCredentialReencryption(ctx, log, store, lookup, dependencies)
	}
	secretVault, closeVault, err := loadSecretVault(ctx, config.Environment, lookup, dependencies)
	if err != nil {
		return err
	}
	defer closeVault()
	if config.Mode == "worker" {
		return runWorker(ctx, log, store, secretVault, config.Environment, lookup, dependencies)
	}
	return runAPI(ctx, log, store, secretVault, config, lookup, dependencies)
}

func runMigration(ctx context.Context, databaseURL string, dependencies serviceDependencies) error {
	if err := dependencies.migrate(ctx, databaseURL); err != nil {
		return fmt.Errorf("migrate database: %w", err)
	}
	store, err := dependencies.openStore(ctx, databaseURL)
	if err != nil {
		return fmt.Errorf("open migrated database: %w", err)
	}
	defer store.Close()
	var databaseName string
	if err = store.Pool.QueryRow(ctx, "SELECT current_database()").Scan(&databaseName); err != nil {
		return fmt.Errorf("identify migrated database: %w", err)
	}
	// Database names are SQL identifiers, not values. Quote the actual connected
	// database rather than assuming the local Compose name also exists in cloud.
	if _, err = store.Pool.Exec(ctx, databaseConnectGrant(databaseName)); err != nil {
		return fmt.Errorf("grant application database access: %w", err)
	}
	if _, err = store.Pool.Exec(ctx, databaseGrants); err != nil {
		return fmt.Errorf("apply application grants: %w", err)
	}
	return nil
}

func databaseConnectGrant(databaseName string) string {
	return "GRANT CONNECT ON DATABASE " + pgx.Identifier{databaseName}.Sanitize() + " TO jarvis"
}

func verifyRuntimeDatabaseRole(ctx context.Context, store *state.Store) error {
	var safe bool
	err := store.Pool.QueryRow(ctx, `SELECT NOT r.rolsuper AND NOT r.rolbypassrls AND NOT r.rolcreaterole AND NOT r.rolcreatedb AND NOT r.rolreplication
 AND NOT EXISTS(SELECT 1 FROM pg_roles p WHERE p.oid<>r.oid AND (p.rolsuper OR p.rolbypassrls OR p.rolcreaterole OR p.rolcreatedb OR p.rolreplication OR p.rolname IN ('pg_execute_server_program','pg_write_server_files','pg_read_server_files','pg_write_all_data')) AND pg_has_role(r.oid,p.oid,'MEMBER'))
 AND NOT EXISTS(SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='public' AND pg_has_role(r.oid,c.relowner,'MEMBER'))
 AND NOT EXISTS(SELECT 1 FROM pg_namespace n WHERE n.nspname='public' AND pg_has_role(r.oid,n.nspowner,'MEMBER'))
 FROM pg_roles r WHERE r.rolname=current_user`).Scan(&safe)
	if err != nil || !safe {
		return errors.New("production API/worker requires a non-privileged database role with no privileged memberships; migration credentials cannot be used at runtime")
	}
	return nil
}

func openInitializedStore(ctx context.Context, databaseURL string, dependencies serviceDependencies) (*state.Store, error) {
	store, err := dependencies.openStore(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	if _, err = store.Pool.Exec(ctx, "SELECT id FROM outbox LIMIT 0"); err != nil {
		store.Close()
		return nil, fmt.Errorf("schema is not initialized: %w", err)
	}
	return store, nil
}

func runCredentialReencryption(ctx context.Context, log *slog.Logger, store *state.Store, lookup environmentLookup, dependencies serviceDependencies) error {
	kmsVault, err := dependencies.newKMS(ctx, lookup("JARVIS_KMS_KEY"))
	if err != nil {
		return err
	}
	defer closeResource(kmsVault.close)
	legacy, err := dependencies.loadVault()
	if err != nil {
		return fmt.Errorf("load legacy vault for one-shot migration: %w", err)
	}
	organizations, err := store.OrganizationIDs(ctx)
	if err != nil {
		return err
	}
	total := 0
	for _, organizationID := range organizations {
		count, migrateErr := store.ReencryptCredentials(state.WithOrganization(ctx, organizationID), legacy.Open, kmsVault.Seal, kmsVault.Version())
		if migrateErr != nil {
			return fmt.Errorf("reencrypt organization %s: %w", organizationID, migrateErr)
		}
		total += count
	}
	log.Info("credentials.reencrypted", "count", total)
	return nil
}

func loadSecretVault(ctx context.Context, environment string, lookup environmentLookup, dependencies serviceDependencies) (vault.Service, func(), error) {
	if kmsKey := lookup("JARVIS_KMS_KEY"); kmsKey != "" {
		resource, err := dependencies.newKMS(ctx, kmsKey)
		if err != nil {
			return nil, func() {}, err
		}
		return resource.Service, func() { closeResource(resource.close) }, nil
	}
	if environment == "production" {
		return nil, func() {}, errors.New("JARVIS_KMS_KEY is required in production")
	}
	service, err := dependencies.loadVault()
	if err != nil {
		return nil, func() {}, err
	}
	return service, func() {}, nil
}

func runWorker(ctx context.Context, log *slog.Logger, store *state.Store, secretVault vault.Service, environment string, lookup environmentLookup, dependencies serviceDependencies) error {
	control, closeControl, err := loadProviderControl(ctx, environment, lookup, dependencies)
	if err != nil {
		return err
	}
	defer closeControl()
	temporalClient, err := dependencies.dialTemporal(loadTemporalConfig(lookup))
	if err != nil {
		return err
	}
	defer temporalClient.Close()
	queue := value(lookup, "JARVIS_TASK_QUEUE", durable.TaskQueue)
	instance := dependencies.newWorker(temporalClient, queue, worker.Options{WorkerStopTimeout: 10 * time.Second, MaxConcurrentActivityExecutionSize: 4})
	stewardConfig := steward.Config{Defaults: stewardDefaults(loadAPIRuntimeConfig(lookup)), EnvironmentProviders: environmentProviders(lookup)}
	durable.Register(instance, &durable.Activities{Store: store, ProviderControl: control, Model: providerModelFactory(store, secretVault, lookup), Steward: stewardConfig})
	log.Info("worker.started", "queue", queue)
	return serveWorker(ctx, instance, newReadinessState(), 15*time.Second)
}

func loadProviderControl(ctx context.Context, environment string, lookup environmentLookup, dependencies serviceDependencies) (providerControlResource, func(), error) {
	redisURL := lookup("REDIS_URL")
	if redisURL == "" {
		if environment == "production" {
			return nil, func() {}, errors.New("REDIS_URL is required in production")
		}
		return nil, func() {}, nil
	}
	control, err := dependencies.newProviderControl(redisURL, 5, 20)
	if err != nil {
		return nil, func() {}, err
	}
	pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	err = control.Ping(pingCtx)
	cancel()
	if err != nil {
		_ = control.Close()
		return nil, func() {}, fmt.Errorf("provider control Redis is unavailable: %w", err)
	}
	return control, func() { closeResource(control.Close) }, nil
}

type apiRuntimeConfig struct {
	Listen, InstallerDir, PublicURL, WebhookSecret    string
	OpenAIModel, QuickModel, StandardModel, HardModel string
	RoleModels                                        map[string]string
	FallbackModels                                    map[string][]string
	LegacySpecialists                                 bool
	Identity                                          identity.WorkOSConfig
	WorkOSAPIKey, RedisURL                            string
	EgressOptions                                     egress.Options
}

func loadAPIRuntimeConfig(lookup environmentLookup) apiRuntimeConfig {
	return apiRuntimeConfig{
		Listen: value(lookup, "JARVIS_LISTEN", "127.0.0.1:8080"), InstallerDir: value(lookup, "JARVIS_INSTALLER_DIR", "bin/device"),
		PublicURL: value(lookup, "MISSION_CONTROL_PUBLIC_URL", "http://127.0.0.1:3000"), WebhookSecret: lookup("WORKOS_WEBHOOK_SECRET"),
		OpenAIModel: value(lookup, "OPENAI_MODEL", "gpt-5.6-terra"), QuickModel: value(lookup, "JARVIS_QUICK_MODEL", "openai::gpt-5.6-luna"),
		StandardModel: value(lookup, "JARVIS_STANDARD_MODEL", "openai::gpt-5.6-terra"), HardModel: value(lookup, "JARVIS_HARD_MODEL", "openai::gpt-5.6-sol"),
		RoleModels: map[string]string{"research": value(lookup, "JARVIS_RESEARCH_MODEL", "google-gemini::gemini-3.5-flash-lite"), "engineering": value(lookup, "JARVIS_ENGINEERING_MODEL", "anthropic::claude-sonnet-4-6"), "critic": value(lookup, "JARVIS_CRITIC_MODEL", "anthropic::claude-sonnet-4-6")},
		FallbackModels: map[string][]string{
			"jarvis": references(lookup("JARVIS_FALLBACK_MODELS")), "research": references(lookup("JARVIS_RESEARCH_FALLBACK_MODELS")),
			"engineering": references(lookup("JARVIS_ENGINEERING_FALLBACK_MODELS")), "critic": references(lookup("JARVIS_CRITIC_FALLBACK_MODELS")),
		},
		LegacySpecialists: lookup("JARVIS_RESUMABLE_SPECIALISTS") == "false",
		Identity:          identity.WorkOSConfig{Issuer: lookup("WORKOS_ISSUER"), Audience: lookup("WORKOS_AUDIENCE"), JWKSURL: lookup("WORKOS_JWKS_URL")},
		WorkOSAPIKey:      lookup("WORKOS_API_KEY"), RedisURL: lookup("REDIS_URL"),
		EgressOptions: egress.Options{LocalEndpoints: references(lookup("JARVIS_EGRESS_LOCAL_ENDPOINTS"))},
	}
}

// references parses a comma-separated list of provider::model routes.
func references(list string) []string {
	var result []string
	for _, item := range strings.Split(list, ",") {
		if item = strings.TrimSpace(item); item != "" {
			result = append(result, item)
		}
	}
	return result
}

func runAPI(ctx context.Context, log *slog.Logger, store *state.Store, secretVault vault.Service, startup startupConfig, lookup environmentLookup, dependencies serviceDependencies) error {
	config := loadAPIRuntimeConfig(lookup)
	projectApplications, err := api.ParseProjectApplications(lookup("JARVIS_PROJECT_APPS"), startup.Environment == "production")
	if err != nil {
		return err
	}
	identityVerifier, err := loadIdentity(config.Identity, startup.Environment, dependencies)
	if err != nil {
		return err
	}
	portal, err := loadAdminPortal(config.WorkOSAPIKey, startup.Environment, dependencies)
	if err != nil {
		return err
	}
	limiter, closeLimiter, err := loadRequestLimiter(ctx, config.RedisURL, startup.Environment, dependencies)
	if err != nil {
		return err
	}
	defer closeLimiter()
	temporalClient, err := dependencies.dialTemporal(loadTemporalConfig(lookup))
	if err != nil {
		return err
	}
	defer temporalClient.Close()
	controlServer := &api.Server{Store: store, Token: startup.BootstrapToken, Model: provider.Reference("openai", config.OpenAIModel), Models: api.ModelPolicy{
		Quick: config.QuickModel, Standard: config.StandardModel, Hard: config.HardModel,
	}, RoleModels: config.RoleModels, FallbackModels: config.FallbackModels, LegacySpecialists: config.LegacySpecialists, Log: log, Vault: secretVault, InstallerDir: config.InstallerDir, Identity: identityVerifier, Limiter: limiter,
		WorkOSWebhookSecret: config.WebhookSecret, WorkOSPortal: portal, PublicURL: config.PublicURL,
		Steward: steward.Config{Defaults: stewardDefaults(config), EnvironmentProviders: environmentProviders(lookup)}, BudgetDefaults: budgetDefaults(lookup),
		Temporal: temporalClient, TaskQueue: value(lookup, "JARVIS_TASK_QUEUE", durable.TaskQueue), HTTPClient: &http.Client{Timeout: 20 * time.Second}, EgressOptions: config.EgressOptions, ProjectApplications: projectApplications}
	handler := controlServer.Handler()
	readiness := newReadinessState()
	server := dependencies.newHTTPServer(config.Listen, readinessHandler(handler, readiness, store.Pool.Ping))
	dispatcher := durable.Dispatcher{Store: store, Client: temporalClient, Queue: value(lookup, "JARVIS_TASK_QUEUE", durable.TaskQueue), Log: log,
		Steward: lookup("JARVIS_MODEL_STEWARD") != "false"}
	log.Info("api.started", "address", config.Listen)
	maintainer := maintenance.Maintainer{Store: store, ProjectScans: store, RuntimeFallbacks: store, MobileStudio: store, Vault: secretVault, HTTPClient: &http.Client{Timeout: 15 * time.Second}, EgressOptions: config.EgressOptions, Log: log}
	background := func(ctx context.Context) {
		go maintainer.Serve(ctx)
		go controlServer.ServeExecutionBatches(ctx)
		dispatcher.Serve(ctx)
	}
	return serveAPI(ctx, server, background, readiness, 10*time.Second)
}

func loadIdentity(config identity.WorkOSConfig, environment string, dependencies serviceDependencies) (identity.Verifier, error) {
	if environment == "production" {
		endpoint, err := url.Parse(config.JWKSURL)
		if err != nil || endpoint.Scheme != "https" || endpoint.Host == "" || endpoint.User != nil || endpoint.Fragment != "" {
			return nil, errors.New("WORKOS_JWKS_URL must be an explicit HTTPS endpoint in production")
		}
	}
	if config.Issuer == "" && config.Audience == "" {
		if environment == "production" {
			return nil, errors.New("WORKOS_ISSUER and WORKOS_AUDIENCE are required in production")
		}
		return nil, nil
	}
	if config.Issuer == "" || config.Audience == "" {
		return nil, errors.New("WORKOS_ISSUER and WORKOS_AUDIENCE must both be configured")
	}
	return dependencies.newIdentity(config)
}

func loadAdminPortal(apiKey, environment string, dependencies serviceDependencies) (adminPortal, error) {
	if apiKey != "" {
		return dependencies.newAdminPortal(apiKey), nil
	}
	if environment == "production" {
		return nil, errors.New("WORKOS_API_KEY is required in production")
	}
	return nil, nil
}

func loadRequestLimiter(ctx context.Context, redisURL, environment string, dependencies serviceDependencies) (limiterResource, func(), error) {
	if redisURL == "" {
		if environment == "production" {
			return nil, func() {}, errors.New("REDIS_URL is required in production")
		}
		return nil, func() {}, nil
	}
	limiter, err := dependencies.newLimiter(redisURL)
	if err != nil {
		return nil, func() {}, err
	}
	pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	err = limiter.Ping(pingCtx)
	cancel()
	if err != nil && environment == "production" {
		_ = limiter.Close()
		return nil, func() {}, fmt.Errorf("Redis is required in production: %w", err)
	}
	return limiter, func() { closeResource(limiter.Close) }, nil
}

func loadTemporalConfig(lookup environmentLookup) temporalx.Config {
	return temporalx.Config{Address: value(lookup, "TEMPORAL_ADDRESS", "127.0.0.1:7233"), Namespace: value(lookup, "TEMPORAL_NAMESPACE", "jarvis"), APIKey: lookup("TEMPORAL_API_KEY"), ServerName: lookup("TEMPORAL_SERVER_NAME")}
}

func closeResource(close func() error) {
	if close != nil {
		_ = close()
	}
}
