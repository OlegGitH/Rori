package main

import (
	"context"
	"net/http"
	"time"

	"github.com/OlegGitH/Rori/internal/identity"
	"github.com/OlegGitH/Rori/internal/providercontrol"
	"github.com/OlegGitH/Rori/internal/ratelimit"
	"github.com/OlegGitH/Rori/internal/state"
	"github.com/OlegGitH/Rori/internal/temporalx"
	"github.com/OlegGitH/Rori/internal/vault"
	workos "github.com/workos/workos-go/v10"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
)

type adminPortal func(context.Context, string, string, string) (string, error)

type vaultResource struct {
	vault.Service
	close func() error
}

type providerControlResource interface {
	providercontrol.Control
	Ping(context.Context) error
	Close() error
}

type limiterResource interface {
	ratelimit.Limiter
	Ping(context.Context) error
	Close() error
}

type serviceDependencies struct {
	migrate            func(context.Context, string) error
	openStore          func(context.Context, string) (*state.Store, error)
	newKMS             func(context.Context, string) (vaultResource, error)
	loadVault          func() (vault.Service, error)
	dialTemporal       func(temporalx.Config) (client.Client, error)
	newProviderControl func(string, int, int) (providerControlResource, error)
	newLimiter         func(string) (limiterResource, error)
	newIdentity        func(identity.WorkOSConfig) (identity.Verifier, error)
	newWorker          func(client.Client, string, worker.Options) worker.Worker
	newHTTPServer      func(string, http.Handler) httpLifecycle
	newAdminPortal     func(string) adminPortal
	health             func(context.Context, string, *http.Client) error
}

func defaultServiceDependencies() serviceDependencies {
	return serviceDependencies{
		migrate:   state.Migrate,
		openStore: state.Open,
		newKMS: func(ctx context.Context, key string) (vaultResource, error) {
			service, err := vault.NewKMS(ctx, key)
			if err != nil {
				return vaultResource{}, err
			}
			return vaultResource{Service: service, close: service.Close}, nil
		},
		loadVault:    func() (vault.Service, error) { return vault.Load() },
		dialTemporal: temporalx.Dial,
		newProviderControl: func(url string, organizationLimit, globalLimit int) (providerControlResource, error) {
			return providercontrol.New(url, organizationLimit, globalLimit)
		},
		newLimiter: func(url string) (limiterResource, error) { return ratelimit.NewRedis(url) },
		newIdentity: func(config identity.WorkOSConfig) (identity.Verifier, error) {
			return identity.NewWorkOSVerifier(config)
		},
		newWorker: worker.New,
		newHTTPServer: func(address string, handler http.Handler) httpLifecycle {
			return &http.Server{Addr: address, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
		},
		newAdminPortal: func(apiKey string) adminPortal {
			client := workos.NewClient(apiKey)
			return func(ctx context.Context, organization, intent, returnURL string) (string, error) {
				value := workos.GenerateLinkIntent(intent)
				response, err := client.AdminPortal().GenerateLink(ctx, &workos.AdminPortalGenerateLinkParams{Organization: organization, Intent: &value, ReturnURL: &returnURL})
				if err != nil {
					return "", err
				}
				return response.Link, nil
			}
		},
		health: checkHealth,
	}
}
