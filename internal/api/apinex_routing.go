package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/OlegGitH/Rori/internal/apinex"
	"github.com/OlegGitH/Rori/internal/egress"
	"github.com/OlegGitH/Rori/internal/state"
	"github.com/OlegGitH/Rori/internal/steward"
)

func (s *Server) apinexRouting(w http.ResponseWriter, r *http.Request) {
	rule, err := s.Store.APINexRouting(r.Context())
	s.respond(w, r, rule, err, http.StatusOK)
}
func (s *Server) saveAPINexRouting(w http.ResponseWriter, r *http.Request) {
	var in state.APINexRoutingRule
	if err := decode(w, r, &in); err != nil || !state.ValidAPINexRouting(in) {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	// Reject stale edits before spending even an account/catalog request.
	current, err := s.Store.APINexRouting(r.Context())
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	if current.Version != in.Version {
		s.respond(w, r, nil, state.ErrConflict, 0)
		return
	}
	var catalog []apinex.Model
	if in.Enabled {
		catalog, err = s.apinexRoutingCatalog(r.Context())
		if err != nil {
			write(w, 503, map[string]string{"error": err.Error()})
			return
		}
	}
	out, err := s.Store.SaveAPINexRouting(r.Context(), in, catalog)
	s.respond(w, r, out, err, http.StatusOK)
}

// Official-origin catalog read; never accepts a URL from a routing request.
func (s *Server) apinexRoutingCatalog(ctx context.Context) ([]apinex.Model, error) {
	connected, err := s.Store.ProviderConnected(ctx, "apinex")
	if err != nil {
		return nil, err
	}
	if !connected {
		return nil, fmt.Errorf("enable APINex and test its active credential before enabling routing")
	}
	credential, err := s.Store.ActiveCredential(ctx, "apinex")
	if err != nil {
		return nil, err
	}
	if s.Vault == nil {
		return nil, fmt.Errorf("credential vault unavailable")
	}
	if err = s.Store.CheckEgress(ctx, "api.apinex.bond"); err != nil {
		if errors.Is(err, egress.ErrBlocked) {
			return nil, fmt.Errorf("allow api.apinex.bond in network-access before validating routes")
		}
		return nil, err
	}
	secret, err := s.Vault.Open(credential.ID, credential.Provider, credential.Ciphertext, credential.Nonce)
	if err != nil {
		return nil, fmt.Errorf("could not decrypt APINex credential")
	}
	return (apinex.Client{}).Models(ctx, secret, true)
}

func (s *Server) applyAPINexRouting(ctx context.Context, tier string, roleModels map[string]string, fallbacks map[string][]string, decision *state.RoutingDecision) (*state.RoutingDecision, error) {
	rule, err := s.Store.APINexRouting(ctx)
	if err != nil || !rule.Enabled {
		return decision, err
	}
	gate, err := s.Store.APINexIntegration(ctx)
	if err != nil || !gate.Enabled {
		return decision, err
	}
	connected, err := s.providerConnected(ctx, "apinex")
	if err != nil {
		return nil, err
	}
	if !connected {
		return nil, &state.Conflict{Message: "APINex routing is enabled but its credential is not connected; test the key or disable the routing rule"}
	}
	profiles, err := s.Store.ModelProfiles(ctx)
	if err != nil {
		return nil, err
	}
	if decision == nil {
		decision = &state.RoutingDecision{Tier: tier}
	}
	decision.APINexRuleVersion = rule.Version
	decision.APINexRoutes = map[string][]string{}
	for _, role := range []string{"research", "engineering", "critic"} {
		allowed, exists := rule.Slots[steward.SlotKey(role, tier)]
		if !exists {
			continue
		}
		routes := steward.APINexRoutes(allowed, profiles)
		if len(routes) == 0 {
			return nil, &state.Conflict{Message: "No enabled APINex route remains for " + role + "/" + tier + "; edit or disable the routing rule"}
		}
		roleModels[role] = routes[0]
		fallbacks[role] = routes[1:]
		delete(decision.Explored, role)
		decision.APINexRoutes[role] = routes
	}
	return decision, nil
}
