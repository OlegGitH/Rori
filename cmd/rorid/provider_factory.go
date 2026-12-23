package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/OlegGitH/Rori/internal/egress"
	"github.com/OlegGitH/Rori/internal/model"
	"github.com/OlegGitH/Rori/internal/modelcatalog"
	"github.com/OlegGitH/Rori/internal/provider"
	"github.com/OlegGitH/Rori/internal/provider/anthropic"
	"github.com/OlegGitH/Rori/internal/provider/chatcompletions"
	"github.com/OlegGitH/Rori/internal/provider/gemini"
	"github.com/OlegGitH/Rori/internal/provider/openai"
	"github.com/OlegGitH/Rori/internal/provider/perplexity"
	"github.com/OlegGitH/Rori/internal/state"
	"github.com/OlegGitH/Rori/internal/vault"
)

// newProviderClient builds a provider client. A non-nil transport, such as
// the organization egress guard, carries every request the client sends.
func newProviderClient(providerName, modelName, apiKey, endpoint, workspace, credentialID string, transport http.RoundTripper) (model.Client, error) {
	var (
		client model.Client
		err    error
	)
	switch providerName {
	case "openai":
		client, err = openai.NewEndpoint(apiKey, modelName, endpoint)
	case "local":
		client, err = openai.NewLocal(apiKey, modelName, endpoint)
	case "google-gemini":
		client, err = gemini.NewEndpoint(apiKey, modelName, endpoint)
	case "anthropic":
		client, err = anthropic.NewEndpoint(apiKey, modelName, endpoint, workspace)
	case "perplexity":
		client, err = perplexity.NewEndpoint(apiKey, modelName, endpoint)
	case "mistral", "groq", "openrouter", "huggingface", "apinex":
		client, err = chatcompletions.NewEndpoint(providerName, apiKey, modelName, endpoint)
	default:
		return nil, errors.New("provider runtime is not supported")
	}
	if err != nil {
		return nil, err
	}
	if routed, ok := client.(interface{ UseTransport(http.RoundTripper) }); ok && transport != nil {
		routed.UseTransport(transport)
	}
	return credentialClient{Client: client, credentialID: credentialID}, nil
}

// providerModelFactory builds clients for routes. ctx is the activity's
// context: it selects the organization whose credentials and egress rules
// apply.
func providerModelFactory(store *state.Store, secretVault vault.Service, lookup environmentLookup) func(context.Context, string) (model.Client, error) {
	return func(ctx context.Context, reference string) (model.Client, error) {
		providerName, modelName, err := provider.ParseReference(reference)
		if err != nil {
			return nil, err
		}
		if providerName == "apinex" {
			if store == nil {
				return nil, errors.New("APINex requires persisted organization settings")
			}
			if err = store.CheckAPINex(ctx, modelName); err != nil {
				return nil, err
			}
		}
		configured := providerFromEnvironment(providerName, lookup)
		endpoint, apiKey, workspace, credentialID := configured.Endpoint, configured.APIKey, "", "environment:"+providerName
		if apiKey == "" && providerName == "local" {
			return nil, errors.New("no local model server is configured: set RORI_LOCAL_MODEL_URL")
		}
		if apiKey == "" {
			credentialProvider := providerName
			sealed, lookupErr := store.ActiveCredential(ctx, credentialProvider)
			if errors.Is(lookupErr, state.ErrNotFound) && providerName == "openai" {
				sealed, lookupErr = store.ActiveCredential(ctx, "codex")
			}
			if lookupErr != nil {
				return nil, fmt.Errorf("no active %s credential is configured: %w", providerName, lookupErr)
			}
			apiKey, lookupErr = secretVault.Open(sealed.ID, sealed.Provider, sealed.Ciphertext, sealed.Nonce)
			if lookupErr != nil {
				return nil, lookupErr
			}
			if sealed.BaseURL != "" {
				endpoint = sealed.BaseURL
			}
			workspace = sealed.WorkspaceID
			credentialID = sealed.ID
		}
		isAPINex := providerName == "apinex" || modelcatalog.Host(providerName, endpoint) == "api.apinex.bond"
		if isAPINex {
			if store == nil {
				return nil, errors.New("APINex requires persisted organization settings")
			}
			if err = store.CheckAPINex(ctx, modelName); err != nil {
				return nil, err
			}
		}
		// The host is refused before the call so the run fails over or stops
		// cleanly; the transport also refuses a redirect to a disallowed host.
		var transport http.RoundTripper
		if store != nil {
			if err = store.CheckEgress(ctx, modelcatalog.Host(providerName, endpoint)); err != nil {
				return nil, err
			}
			allowed := references(lookup("RORI_EGRESS_LOCAL_ENDPOINTS"))
			if providerName == "local" {
				origin, originErr := localModelOrigin(endpoint)
				if originErr != nil {
					return nil, originErr
				}
				allowed = append(allowed, origin)
			}
			transport = &egress.Transport{Checker: store, Options: egress.Options{LocalEndpoints: allowed}}
		}
		client, err := newProviderClient(providerName, modelName, apiKey, endpoint, workspace, credentialID, transport)
		if err == nil && isAPINex {
			client = apinexGatedClient{Client: client, store: store, model: modelName}
		}
		return client, err
	}
}

type apinexGatedClient struct {
	model.Client
	store interface {
		CheckAPINex(context.Context, string) error
	}
	model string
}

func (c apinexGatedClient) Respond(ctx context.Context, in model.Request) (model.Response, error) {
	if err := c.store.CheckAPINex(ctx, c.model); err != nil {
		return model.Response{}, err
	}
	return c.Client.Respond(ctx, in)
}
func (c apinexGatedClient) CredentialID() string {
	if identified, ok := c.Client.(interface{ CredentialID() string }); ok {
		return identified.CredentialID()
	}
	return ""
}
