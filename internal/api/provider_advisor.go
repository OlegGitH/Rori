package api

import (
	"net/http"
	"strconv"

	"github.com/OlegGitH/Rori/internal/state"
)

func (s *Server) providerAdvisor(w http.ResponseWriter, r *http.Request) {
	days := 30
	var e error
	if value := r.URL.Query().Get("days"); value != "" {
		days, e = strconv.Atoi(value)
		if e != nil || days < 1 || days > 90 {
			s.respond(w, r, nil, state.ErrInvalid, 0)
			return
		}
	}
	usage, e := s.Store.ProviderUsage(r.Context(), days)
	if e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	connections, e := s.Store.ProviderReadiness(r.Context())
	if e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	connections = advisorConnections(connections, s.Steward.EnvironmentProviders)
	profiles, e := s.Store.ModelProfiles(r.Context())
	if e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	budget, e := s.Store.Budget(r.Context())
	if e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	gate, e := s.Store.APINexIntegration(r.Context())
	if e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	write(w, 200, map[string]any{"usage": usage, "connections": connections, "profiles": profiles, "budget": budget, "apinex": gate, "guidance_version": "2026-10-18", "recommendations_are_advisory": true})
}

// Runtime credentials take precedence over vault entries. A vault test must
// never verify a different environment credential. No secret values enter here.
func advisorConnections(connections []state.ProviderReadiness, environment map[string]bool) []state.ProviderReadiness {
	for name, available := range environment {
		if !available {
			continue
		}
		found := false
		for i := range connections {
			if connections[i].Provider == name {
				connections[i] = state.ProviderReadiness{Provider: name, Configured: true, Source: "environment"}
				found = true
				break
			}
		}
		if !found {
			connections = append(connections, state.ProviderReadiness{Provider: name, Configured: true, Source: "environment"})
		}
	}
	return connections
}
