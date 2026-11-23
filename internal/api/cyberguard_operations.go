package api

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"

	cg "paro/internal/cyberguard"
	"paro/internal/state"
)

// Every definition below uses an organization-scoped repository. Collector
// credentials have a separate, exact protocol allowlist in authorized.
func (s *Server) cyberOperationsRoutes(mux *http.ServeMux, app func(http.HandlerFunc) http.HandlerFunc) {
	s.cyberIntelligenceRoutes(mux, app)
	mux.HandleFunc("GET /v1/cyberguard/schedules", app(func(w http.ResponseWriter, r *http.Request) {
		v, e := s.Store.CyberSchedules(r.Context(), r.URL.Query().Get("project_id"))
		s.respond(w, r, v, e, 200)
	}))
	mux.HandleFunc("PUT /v1/cyberguard/schedules", app(cyberInput(s, 200, s.Store.SaveCyberSchedule)))
	mux.HandleFunc("GET /v1/cyberguard/collectors", app(func(w http.ResponseWriter, r *http.Request) {
		v, e := s.Store.CyberCollectors(r.Context(), r.URL.Query().Get("project_id"))
		s.respond(w, r, v, e, 200)
	}))
	mux.HandleFunc("POST /v1/cyberguard/collectors", app(cyberInput(s, 201, s.Store.CreateCyberCollector)))
	mux.HandleFunc("DELETE /v1/cyberguard/collectors/{id}", app(func(w http.ResponseWriter, r *http.Request) {
		s.respond(w, r, map[string]bool{"revoked": true}, s.Store.RevokeCyberCollector(r.Context(), r.PathValue("id")), 200)
	}))
	mux.HandleFunc("GET /v1/cyberguard/observations", app(func(w http.ResponseWriter, r *http.Request) {
		v, e := s.Store.CyberObservations(r.Context(), r.URL.Query().Get("project_id"), r.URL.Query().Get("asset_id"), r.URL.Query().Get("before"))
		s.respond(w, r, v, e, 200)
	}))
	mux.HandleFunc("GET /v1/cyberguard/cases", app(func(w http.ResponseWriter, r *http.Request) {
		v, e := s.Store.CyberCases(r.Context(), r.URL.Query().Get("project_id"))
		s.respond(w, r, v, e, 200)
	}))
	mux.HandleFunc("POST /v1/cyberguard/cases", app(cyberInput(s, 201, s.Store.CreateCyberCase)))
	mux.HandleFunc("PATCH /v1/cyberguard/cases/{id}", app(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Status       string   `json:"status"`
			Observations []string `json:"observation_ids"`
		}
		if e := decode(w, r, &in); e != nil {
			s.respond(w, r, nil, e, 0)
			return
		}
		v, e := s.Store.UpdateCyberCase(r.Context(), r.PathValue("id"), in.Status, in.Observations)
		s.respond(w, r, v, e, 200)
	}))
	mux.HandleFunc("GET /v1/cyberguard/evidence/{id}", app(func(w http.ResponseWriter, r *http.Request) {
		v, e := s.Store.CyberEvidence(r.Context(), r.PathValue("id"))
		s.respond(w, r, v, e, 200)
	}))
	mux.HandleFunc("GET /v1/cyberguard/hypotheses/{id}/versions", app(func(w http.ResponseWriter, r *http.Request) {
		v, e := s.Store.CyberHypothesisVersions(r.Context(), r.PathValue("id"))
		s.respond(w, r, v, e, 200)
	}))
	mux.HandleFunc("GET /v1/cyberguard/patterns", app(func(w http.ResponseWriter, r *http.Request) {
		v, e := s.Store.CyberPatterns(r.Context(), r.URL.Query().Get("project_id"))
		s.respond(w, r, v, e, 200)
	}))
	mux.HandleFunc("POST /v1/cyberguard/patterns", app(cyberInput(s, 201, s.Store.CreateCyberPattern)))
	mux.HandleFunc("POST /v1/cyberguard/patterns/{id}/review", app(func(w http.ResponseWriter, r *http.Request) {
		if !cyberHuman(w, r) {
			return
		}
		var in struct {
			Status string `json:"status"`
		}
		if e := decode(w, r, &in); e != nil {
			s.respond(w, r, nil, e, 0)
			return
		}
		v, e := s.Store.ReviewCyberPattern(r.Context(), r.PathValue("id"), in.Status)
		s.respond(w, r, v, e, 200)
	}))
	mux.HandleFunc("GET /v1/cyberguard/responses", app(func(w http.ResponseWriter, r *http.Request) {
		v, e := s.Store.CyberResponses(r.Context(), r.URL.Query().Get("project_id"))
		s.respond(w, r, v, e, 200)
	}))
	mux.HandleFunc("POST /v1/cyberguard/responses", app(cyberInput(s, 201, s.Store.CreateCyberResponse)))
	mux.HandleFunc("POST /v1/cyberguard/responses/{id}/decision", app(s.cyberResponseDecision))
	mux.HandleFunc("POST /v1/cyberguard/responses/{id}/rollback", app(func(w http.ResponseWriter, r *http.Request) {
		if !cyberHuman(w, r) {
			return
		}
		s.respond(w, r, map[string]string{"status": "rollback_requested"}, s.Store.RollbackCyberResponse(r.Context(), r.PathValue("id")), 200)
	}))
	mux.HandleFunc("GET /v1/cyberguard/receipts", app(func(w http.ResponseWriter, r *http.Request) {
		v, e := s.Store.CyberReceipts(r.Context(), r.URL.Query().Get("proposal_id"))
		s.respond(w, r, v, e, 200)
	}))
	mux.HandleFunc("GET /v1/cyberguard/signing-key", app(s.cyberPublicKey))
	mux.HandleFunc("GET /v1/cyberguard/integrations", app(func(w http.ResponseWriter, r *http.Request) {
		v, e := s.Store.CyberIntegrations(r.Context(), r.URL.Query().Get("project_id"))
		s.respond(w, r, v, e, 200)
	}))
	mux.HandleFunc("POST /v1/cyberguard/integrations", app(cyberInput(s, 201, s.Store.CreateCyberIntegration)))
	mux.HandleFunc("POST /v1/cyberguard/integrations/{id}/test", app(func(w http.ResponseWriter, r *http.Request) {
		v, e := s.Store.TestCyberIntegration(r.Context(), r.PathValue("id"))
		s.respond(w, r, v, e, 200)
	}))
	mux.HandleFunc("GET /v1/cyberguard/collector/identity", app(s.cyberCollectorIdentity))
	mux.HandleFunc("POST /v1/cyberguard/collector/batches", app(s.cyberIngest))
	mux.HandleFunc("GET /v1/cyberguard/collector/enforcement", app(s.cyberEnforcement))
	mux.HandleFunc("POST /v1/cyberguard/collector/receipts", app(s.cyberEnforcementReport))
}
func cyberInput[I, O any](s *Server, status int, operation func(context.Context, I) (O, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in I
		if e := decode(w, r, &in); e != nil {
			s.respond(w, r, nil, e, 0)
			return
		}
		out, e := operation(r.Context(), in)
		s.respond(w, r, out, e, status)
	}
}
func cyberHuman(w http.ResponseWriter, r *http.Request) bool {
	p, ok := principalFrom(r.Context())
	if !ok || (p.Role != "admin" && p.Role != "operator") || !cg.Has([]string{"bootstrap_token", "personal_token", "workos_session"}, p.AuthMethod) {
		write(w, 403, map[string]string{"error": "Explicit approval from an authenticated human operator is required"})
		return false
	}
	return true
}
func (s *Server) cyberResponseDecision(w http.ResponseWriter, r *http.Request) {
	if !cyberHuman(w, r) {
		return
	}
	var in struct {
		Action string `json:"action"`
		Hash   string `json:"proposal_hash"`
	}
	if e := decode(w, r, &in); e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	p, e := s.Store.CyberResponse(r.Context(), r.PathValue("id"))
	if e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	if in.Hash != p.Hash {
		s.respond(w, r, nil, state.ErrConflict, 0)
		return
	}
	v, e := s.Store.DecideApproval(r.Context(), p.ApprovalID, in.Action)
	s.respond(w, r, v, e, 200)
}
func (s *Server) cyberCollectorIdentity(w http.ResponseWriter, r *http.Request) {
	p, _ := principalFrom(r.Context())
	v, e := s.Store.CyberCollector(r.Context(), p.CredentialID)
	s.respond(w, r, v, e, 200)
}
func (s *Server) cyberIngest(w http.ResponseWriter, r *http.Request) {
	p, _ := principalFrom(r.Context())
	var in cg.Batch
	if e := decode(w, r, &in); e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	collector, err := s.Store.CyberCollector(r.Context(), p.CredentialID)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	if collector.Vendor == "native" {
		write(w, 403, map[string]string{"error": "Native records are emitted only by Rori"})
		return
	}
	v, e := s.Store.IngestCyberBatch(r.Context(), p.CredentialID, in)
	s.respond(w, r, v, e, 200)
}

// Only encrypted private keys are persisted. Initial concurrent creation returns
// the winning saved key, and no private material enters API responses or logs.
func (s *Server) cyberSigningKey(ctx context.Context) (ed25519.PrivateKey, error) {
	if s.Vault == nil {
		return nil, errors.New("CyberGuard signing vault is unavailable")
	}
	saved, e := s.Store.CyberSigningKey(ctx)
	if errors.Is(e, state.ErrNotFound) {
		pub, private, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return nil, err
		}
		id := state.ID()
		cipher, nonce, err := s.Vault.Seal(id, "cyberguard-signing", base64.RawStdEncoding.EncodeToString(private))
		if err != nil {
			return nil, err
		}
		saved, e = s.Store.SaveCyberSigningKey(ctx, state.CyberSigningKey{ID: id, PublicKey: base64.RawStdEncoding.EncodeToString(pub), Ciphertext: cipher, Nonce: nonce})
	}
	if e != nil {
		return nil, e
	}
	secret, e := s.Vault.Open(saved.ID, "cyberguard-signing", saved.Ciphertext, saved.Nonce)
	if e != nil {
		return nil, e
	}
	key, e := base64.RawStdEncoding.DecodeString(secret)
	if e != nil || len(key) != ed25519.PrivateKeySize {
		return nil, errors.New("invalid CyberGuard signing key")
	}
	return ed25519.PrivateKey(key), nil
}
func (s *Server) cyberPublicKey(w http.ResponseWriter, r *http.Request) {
	key, e := s.cyberSigningKey(r.Context())
	if e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	write(w, 200, map[string]string{"algorithm": "Ed25519", "public_key": base64.RawStdEncoding.EncodeToString(key.Public().(ed25519.PublicKey))})
}
func (s *Server) cyberEnforcement(w http.ResponseWriter, r *http.Request) {
	p, _ := principalFrom(r.Context())
	key, e := s.cyberSigningKey(r.Context())
	if e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	v, e := s.Store.CyberEnforcement(r.Context(), p.CredentialID)
	if e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	v.PublicKey = base64.RawStdEncoding.EncodeToString(key.Public().(ed25519.PublicKey))
	v.Signature = base64.RawStdEncoding.EncodeToString(ed25519.Sign(key, []byte(cg.Digest(v.SigningContent()))))
	write(w, 200, v)
}
func (s *Server) cyberEnforcementReport(w http.ResponseWriter, r *http.Request) {
	p, _ := principalFrom(r.Context())
	var in cg.EnforcementReport
	if e := decode(w, r, &in); e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	key, e := s.cyberSigningKey(r.Context())
	if e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	v, e := s.Store.RecordCyberEnforcement(r.Context(), p.CredentialID, in, key)
	s.respond(w, r, v, e, 200)
}

func (s *Server) cyberIntelligenceRoutes(mux *http.ServeMux, app func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("GET /v1/cyberguard/peers", app(func(w http.ResponseWriter, r *http.Request) {
		v, e := s.Store.CyberPeers(r.Context())
		s.respond(w, r, v, e, 200)
	}))
	mux.HandleFunc("POST /v1/cyberguard/peers", app(cyberInput(s, 201, s.Store.SaveCyberPeer)))
	mux.HandleFunc("DELETE /v1/cyberguard/peers/{id}", app(func(w http.ResponseWriter, r *http.Request) {
		s.respond(w, r, map[string]bool{"revoked": true}, s.Store.RevokeCyberPeer(r.Context(), r.PathValue("id")), 200)
	}))
	mux.HandleFunc("GET /v1/cyberguard/packages", app(func(w http.ResponseWriter, r *http.Request) {
		v, e := s.Store.CyberPackages(r.Context())
		s.respond(w, r, v, e, 200)
	}))
	mux.HandleFunc("POST /v1/cyberguard/packages/export", app(func(w http.ResponseWriter, r *http.Request) {
		if !cyberHuman(w, r) {
			return
		}
		var in struct {
			Pattern string `json:"pattern_id"`
		}
		if e := decode(w, r, &in); e != nil {
			s.respond(w, r, nil, e, 0)
			return
		}
		key, e := s.cyberSigningKey(r.Context())
		if e != nil {
			s.respond(w, r, nil, e, 0)
			return
		}
		v, e := s.Store.ExportCyberIntelligence(r.Context(), in.Pattern, key)
		s.respond(w, r, v, e, 201)
	}))
	mux.HandleFunc("POST /v1/cyberguard/packages/import", app(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Peer    string                `json:"peer_id"`
			Package cg.SignedIntelligence `json:"package"`
		}
		if e := decode(w, r, &in); e != nil {
			s.respond(w, r, nil, e, 0)
			return
		}
		v, e := s.Store.ImportCyberIntelligence(r.Context(), in.Peer, in.Package)
		s.respond(w, r, v, e, 201)
	}))
	mux.HandleFunc("POST /v1/cyberguard/packages/{id}/review", app(func(w http.ResponseWriter, r *http.Request) {
		if !cyberHuman(w, r) {
			return
		}
		var in struct {
			Project string `json:"project_id"`
			Action  string `json:"action"`
		}
		if e := decode(w, r, &in); e != nil {
			s.respond(w, r, nil, e, 0)
			return
		}
		s.respond(w, r, map[string]string{"status": "reviewed"}, s.Store.ReviewCyberPackage(r.Context(), r.PathValue("id"), in.Project, in.Action), 200)
	}))
}
