package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"paro/internal/egress"
	"paro/internal/model"
	"paro/internal/modelcatalog"
	"paro/internal/provider"
	"paro/internal/provider/anthropic"
	"paro/internal/provider/chatcompletions"
	"paro/internal/provider/gemini"
	"paro/internal/provider/openai"
	"paro/internal/provider/perplexity"
	"paro/internal/state"
	"paro/internal/vault"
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
			transport = &egress.Transport{Checker: store, Options: egress.Options{LocalEndpoints: references(lookup("JARVIS_EGRESS_LOCAL_ENDPOINTS"))}}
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
