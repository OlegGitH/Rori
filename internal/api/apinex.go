package api

import (
	"errors"
	"github.com/OlegGitH/Rori/internal/apinex"
	"github.com/OlegGitH/Rori/internal/egress"
	"github.com/OlegGitH/Rori/internal/state"
	"net/http"
	"time"
)

func (s *Server) apinexConfig(w http.ResponseWriter, r *http.Request) {
	config, e := s.Store.APINexIntegration(r.Context())
	if e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	credentialID, e := s.Store.APINexCredentialID(r.Context())
	if e != nil && e != state.ErrNotFound {
		s.respond(w, r, nil, e, 0)
		return
	}
	write(w, 200, map[string]any{"config": config, "credential_configured": credentialID != "", "credential_id": credentialID, "api_url": apinex.BaseURL, "key_url": "https://apinex.bond/keys", "models_url": "https://apinex.bond/models?group=free"})
}
func (s *Server) saveAPINexConfig(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Enabled  *bool `json:"enabled"`
		FreeOnly *bool `json:"free_only"`
		Version  int   `json:"version"`
	}
	if e := decode(w, r, &in); e != nil || in.Enabled == nil || in.FreeOnly == nil {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	out, e := s.Store.SetAPINexIntegration(r.Context(), *in.Enabled, *in.FreeOnly, in.Version)
	s.respond(w, r, out, e, 200)
}
func (s *Server) apinexRead(w http.ResponseWriter, r *http.Request) {
	p, _ := principalFrom(r.Context())
	if p.Role != "admin" {
		write(w, 403, map[string]string{"error": "Only administrators can inspect an APINex account"})
		return
	}
	config, e := s.Store.APINexIntegration(r.Context())
	if e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	if !config.Enabled {
		write(w, 409, map[string]string{"error": apinex.ErrDisabled.Error()})
		return
	}
	credential, e := s.Store.ActiveCredential(r.Context(), "apinex")
	if e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	if s.Vault == nil {
		write(w, 503, map[string]string{"error": "Credential vault unavailable"})
		return
	}
	secret, e := s.Vault.Open(credential.ID, credential.Provider, credential.Ciphertext, credential.Nonce)
	if e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	if e = s.Store.CheckEgress(r.Context(), "api.apinex.bond"); e != nil {
		if errors.Is(e, egress.ErrBlocked) {
			write(w, 403, map[string]string{"error": "Allow api.apinex.bond in network-access before contacting APINex"})
			return
		}
		s.respond(w, r, nil, e, 0)
		return
	}
	// Account reads always use the official origin, never a caller-provided URL.
	client := apinex.Client{}
	var out any
	if r.PathValue("resource") == "models" {
		out, e = client.Models(r.Context(), secret, config.FreeOnly)
	} else if r.PathValue("resource") == "balance" {
		out, e = client.Balance(r.Context(), secret)
	} else {
		write(w, 404, map[string]string{"error": "Not found"})
		return
	}
	if e != nil {
		write(w, 502, map[string]string{"error": e.Error()})
		return
	}
	write(w, 200, map[string]any{"provider": "apinex", "fetched_at": time.Now().UTC(), "data": out})
}
