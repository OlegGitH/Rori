package api

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/OlegGitH/Rori/internal/state"
	"github.com/OlegGitH/Rori/internal/steward"
)

// providerConnected accepts a provider with a tested vault credential or a
// key in the process environment.
func (s *Server) providerConnected(ctx context.Context, providerName string) (bool, error) {
	if providerName == "apinex" {
		gate, e := s.Store.APINexIntegration(ctx)
		if e != nil || !gate.Enabled {
			return false, e
		}
	}
	if s.Steward.EnvironmentProviders[providerName] {
		return true, nil
	}
	return s.Store.ProviderConnected(ctx, providerName)
}

// applyModelPolicy routes a new run by the steward's active policy. For each
// role it takes the slot's primary for the run's tier and prepends the slot's
// fallbacks to the configured ones. A share of runs explores one
// under-sampled route. An explicitly requested executive model is kept.
func (s *Server) applyModelPolicy(ctx context.Context, in state.Submit, tier string, executive *string, roleModels map[string]string, fallbacks map[string][]string) (*state.RoutingDecision, error) {
	record, err := s.Store.ActiveModelPolicy(ctx)
	if err != nil {
		return nil, err
	}
	if record == nil {
		return s.applyAPINexRouting(ctx, tier, roleModels, fallbacks, nil)
	}
	var policy steward.Policy
	if err = json.Unmarshal(record.Policy, &policy); err != nil {
		return nil, err
	}
	budget, err := s.Store.Budget(ctx)
	if err != nil {
		return nil, err
	}
	seed := in.Key
	if seed == "" {
		seed = state.ID()
	}
	decision := &state.RoutingDecision{PolicyVersion: record.Version, Tier: tier}
	for _, role := range steward.Roles {
		if role == "jarvis" && in.Model != "" {
			continue
		}
		rate := budget.Settings.ExplorationRate
		if len(decision.Explored) > 0 {
			rate = 0
		}
		routes, explored := steward.Choose(policy, role, tier, seed, rate)
		// APINex overrides are resolved below from the current rule, not a stale policy.
		routes = slices.DeleteFunc(routes, func(ref string) bool { return strings.HasPrefix(ref, "apinex::") })
		if strings.HasPrefix(explored, "apinex::") {
			explored = ""
		}
		if len(routes) == 0 {
			continue
		}
		if explored != "" {
			decision.Explored = map[string]string{role: explored}
		}
		if role == "jarvis" {
			*executive = routes[0]
		} else {
			roleModels[role] = routes[0]
		}
		merged := append([]string(nil), routes[1:]...)
		for _, reference := range fallbacks[role] {
			if !slices.Contains(merged, reference) {
				merged = append(merged, reference)
			}
		}
		fallbacks[role] = merged
	}
	return s.applyAPINexRouting(ctx, tier, roleModels, fallbacks, decision)
}

type modelOverview struct {
	Profiles []state.ModelProfile      `json:"profiles"`
	Policies []state.ModelPolicyRecord `json:"policies"`
	Budget   state.BudgetStatus        `json:"budget"`
}

func (s *Server) modelOverview(w http.ResponseWriter, r *http.Request) {
	var overview modelOverview
	var err error
	if overview.Profiles, err = s.Store.ModelProfiles(r.Context()); err == nil {
		if overview.Policies, err = s.Store.ModelPolicies(r.Context(), 10); err == nil {
			overview.Budget, err = s.Store.Budget(r.Context())
		}
	}
	s.respond(w, r, overview, err, http.StatusOK)
}

func (s *Server) updateModel(w http.ResponseWriter, r *http.Request) {
	var in state.ModelProfileUpdate
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	profile, err := s.Store.UpdateModelProfile(r.Context(), in)
	s.respond(w, r, profile, err, http.StatusOK)
}

// refreshModels runs one steward cycle now, without probes, so an operator
// change is reflected in routing immediately.
func (s *Server) refreshModels(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.EnsureBudget(r.Context(), s.BudgetDefaults); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	config := s.Steward
	config.Probe = nil
	result, err := steward.Cycle(r.Context(), s.Store, config, time.Now())
	s.respond(w, r, result, err, http.StatusOK)
}

func (s *Server) budget(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.EnsureBudget(r.Context(), s.BudgetDefaults); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	status, err := s.Store.Budget(r.Context())
	s.respond(w, r, status, err, http.StatusOK)
}

func (s *Server) updateBudget(w http.ResponseWriter, r *http.Request) {
	var in state.BudgetSettings
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	status, err := s.Store.UpdateBudget(r.Context(), in)
	s.respond(w, r, status, err, http.StatusOK)
}

// runBudget changes one run's limits; raising a limit resumes steps parked
// on it.
func (s *Server) runBudget(w http.ResponseWriter, r *http.Request) {
	var in struct {
		LimitUSD    *float64 `json:"limit_usd"`
		LimitTokens *int64   `json:"limit_tokens"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	budget, err := s.Store.SetRunBudget(r.Context(), r.PathValue("id"), in.LimitUSD, in.LimitTokens)
	s.respond(w, r, budget, err, http.StatusOK)
}
