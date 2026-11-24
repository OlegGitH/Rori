package api

import (
	"net/http"
	"strconv"
	"time"

	cg "paro/internal/cyberguard"
	"paro/internal/sentinel"
	"paro/internal/state"
)

// CyberGuard routes. Reads are open to every member; enrolling assets and
// recording hypotheses is operator work; planting or revoking a honeytoken
// is administrator work (see authorized).
func (s *Server) cyberguardRoutes(mux *http.ServeMux) {
	// Like the other project applications, CyberGuard is bound explicitly in
	// production (RORI_PROJECT_APPS) and open in development.
	app := func(next http.HandlerFunc) http.HandlerFunc { return s.projectApplication("cyberguard", next) }
	s.cyberOperationsRoutes(mux, app)
	mux.HandleFunc("GET /v1/cyberguard/investigations", app(s.cyberguardInvestigations))
	mux.HandleFunc("POST /v1/cyberguard/investigations", app(s.cyberguardAssignInvestigation))
	mux.HandleFunc("GET /v1/alien/tasks/{id}/evidence", s.alienGuestEvidence)
	mux.HandleFunc("GET /v1/project-sites/{id}/cyberguard-coverage", s.publicCyberGuardCoverage)
	mux.HandleFunc("GET /v1/cyberguard/overview", app(s.cyberguardOverview))
	mux.HandleFunc("GET /v1/cyberguard/auth-failures", app(s.cyberguardAuthFailures))
	mux.HandleFunc("GET /v1/cyberguard/assets", app(s.cyberguardAssets))
	mux.HandleFunc("POST /v1/cyberguard/assets", app(s.cyberguardCreateAsset))
	mux.HandleFunc("PATCH /v1/cyberguard/assets/{id}", app(s.cyberguardUpdateAsset))
	mux.HandleFunc("DELETE /v1/cyberguard/assets/{id}", app(s.cyberguardDeleteAsset))
	mux.HandleFunc("GET /v1/cyberguard/honeytokens", app(s.cyberguardHoneytokens))
	mux.HandleFunc("POST /v1/cyberguard/honeytokens", app(s.cyberguardCreateHoneytoken))
	mux.HandleFunc("DELETE /v1/cyberguard/honeytokens/{id}", app(s.cyberguardRevokeHoneytoken))
	mux.HandleFunc("GET /v1/cyberguard/hypotheses", app(s.cyberguardHypotheses))
	mux.HandleFunc("POST /v1/cyberguard/hypotheses", app(s.cyberguardCreateHypothesis))
	mux.HandleFunc("PATCH /v1/cyberguard/hypotheses/{id}", app(s.cyberguardUpdateHypothesis))
}

// clientAddress is the caller's network address. Forwarded headers are
// trusted only when the operator says a proxy sets them (TrustProxy);
// otherwise anyone could choose the address recorded against them.
func (s *Server) clientAddress(r *http.Request) string {
	return cg.ClientAddress(r.RemoteAddr, r.Header.Get("X-Forwarded-For"), s.TrustedProxies)
}

// noteAuthFailure records a refused authentication without delaying the
// response. The failure budgets bound how fast anyone can fail, and
// authFailureWriters how many records are written at once.
func (s *Server) noteAuthFailure(r *http.Request, token, method, reason string) {
	ip, agent, path := s.clientAddress(r), r.UserAgent(), r.URL.Path
	// An ordinary failure is dropped when every writer is busy; a honeytoken
	// use waits for one, because it is evidence.
	evidence := method == "honeytoken"
	if !evidence {
		select {
		case authFailureWriters <- struct{}{}:
		default:
			return
		}
	}
	go func() {
		if evidence {
			authFailureWriters <- struct{}{}
		}
		defer func() { <-authFailureWriters }()
		ctx, cancel := contextWithTimeout(3 * time.Second)
		defer cancel()
		if err := s.Store.RecordAuthFailure(ctx, token, method, ip, agent, path, reason); err != nil && s.Log != nil {
			s.Log.Warn("auth.failure_not_recorded", "error", err)
		}
	}()
}

// noteTokenOrigin records where a personal or service token was used from and
// raises a finding when the address is new. One lookup per token per
// address, remembered in memory, keeps this off the hot path.
func (s *Server) noteTokenOrigin(r *http.Request, p principal) {
	if p.CredentialID == "" || (p.AuthMethod != "personal_token" && p.AuthMethod != "service_token") {
		return
	}
	ip := s.clientAddress(r)
	if last, ok := s.originSeen.Load(p.CredentialID); ok && last == ip {
		return
	}
	s.originSeen.Store(p.CredentialID, ip)
	ctx := state.WithActor(state.WithOrganization(r.Context(), p.OrganizationID), "system")
	newOrigin, hadOrigins, err := s.Store.TouchTokenOrigin(ctx, p.CredentialID, ip, r.UserAgent())
	if err != nil {
		if s.Log != nil {
			s.Log.Warn("auth.origin_not_recorded", "error", err)
		}
		return
	}
	if newOrigin && hadOrigins {
		_, _ = s.Store.RecordFinding(ctx, state.FindingInput{Kind: "identity", Rule: "token-new-origin", Severity: "medium",
			Title: "A token was used from an address it had never used before", Detail: "Token " + p.CredentialID + " of " + p.User.Email + " was used from " + ip + ". If this is not that person, revoke the token.",
			SubjectType: "token", SubjectID: p.CredentialID, Evidence: map[string]any{"remote_ip": ip, "user_agent": r.UserAgent(), "user_id": p.User.ID},
			Fingerprint: "token-new-origin:" + p.CredentialID + ":" + ip})
	}
}

type cyberguardOverviewView struct {
	Assets          []state.ProtectedAsset    `json:"assets"`
	Techniques      []sentinel.Technique      `json:"techniques"`
	Hypotheses      []state.ThreatHypothesis  `json:"hypotheses"`
	Honeytokens     []state.Honeytoken        `json:"honeytokens"`
	Findings        map[string]map[string]int `json:"findings"`
	AuthFailures24h int                       `json:"auth_failures_24h"`
	Unattributed24h *int64                    `json:"unattributed_24h,omitempty"`
	FirewallMode    string                    `json:"firewall_mode"`
	EgressEnforced  bool                      `json:"egress_enforced"`
	LastScan        *time.Time                `json:"last_scan"`
	Telemetry       []string                  `json:"telemetry_kinds"`
	HypothesisKeys  []string                  `json:"hypothesis_fields"`
}

func (s *Server) cyberguardOverview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	view := cyberguardOverviewView{Techniques: sentinel.Coverage(), Telemetry: state.AssetTelemetry, HypothesisKeys: state.HypothesisFields}
	var err error
	if view.Assets, err = s.Store.Assets(ctx); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	if view.Hypotheses, err = s.Store.Hypotheses(ctx); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	if view.Honeytokens, err = s.Store.Honeytokens(ctx); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	if view.Findings, err = s.Store.FindingCounts(ctx); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	failures, err := s.Store.AuthFailures(ctx, 24, 500)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	view.AuthFailures24h = len(failures)
	if p, ok := principalFrom(ctx); ok && p.Role == "admin" {
		if n, err := s.Store.UnattributedAuthFailures(ctx, 24); err == nil {
			view.Unattributed24h = &n
		}
	}
	settings, err := s.Store.Settings(ctx)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	view.FirewallMode, view.EgressEnforced = settings.FirewallMode, settings.EgressEnforced
	view.LastScan, _ = s.Store.SentinelScannedAt(ctx)
	write(w, http.StatusOK, view)
}

func (s *Server) cyberguardAuthFailures(w http.ResponseWriter, r *http.Request) {
	hours, _ := strconv.Atoi(r.URL.Query().Get("hours"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	failures, err := s.Store.AuthFailures(r.Context(), hours, limit)
	s.respond(w, r, failures, err, http.StatusOK)
}

func (s *Server) cyberguardAssets(w http.ResponseWriter, r *http.Request) {
	assets, err := s.Store.Assets(r.Context())
	s.respond(w, r, assets, err, http.StatusOK)
}

func (s *Server) cyberguardCreateAsset(w http.ResponseWriter, r *http.Request) {
	var in state.AssetInput
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	asset, err := s.Store.CreateAsset(r.Context(), in)
	s.respond(w, r, asset, err, http.StatusCreated)
}

func (s *Server) cyberguardUpdateAsset(w http.ResponseWriter, r *http.Request) {
	var in state.AssetInput
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	asset, err := s.Store.UpdateAsset(r.Context(), r.PathValue("id"), in)
	s.respond(w, r, asset, err, http.StatusOK)
}

func (s *Server) cyberguardDeleteAsset(w http.ResponseWriter, r *http.Request) {
	s.respond(w, r, map[string]bool{"removed": true}, s.Store.DeleteAsset(r.Context(), r.PathValue("id")), http.StatusOK)
}

func (s *Server) cyberguardHoneytokens(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.Honeytokens(r.Context())
	s.respond(w, r, items, err, http.StatusOK)
}

func (s *Server) cyberguardCreateHoneytoken(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Label     string `json:"label"`
		Placement string `json:"placement"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	token, err := s.Store.CreateHoneytoken(r.Context(), in.Label, in.Placement)
	w.Header().Set("Cache-Control", "no-store")
	s.respond(w, r, token, err, http.StatusCreated)
}

func (s *Server) cyberguardRevokeHoneytoken(w http.ResponseWriter, r *http.Request) {
	s.respond(w, r, map[string]bool{"revoked": true}, s.Store.RevokeHoneytoken(r.Context(), r.PathValue("id")), http.StatusOK)
}

func (s *Server) cyberguardHypotheses(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.Hypotheses(r.Context())
	s.respond(w, r, items, err, http.StatusOK)
}

func (s *Server) cyberguardCreateHypothesis(w http.ResponseWriter, r *http.Request) {
	var in state.HypothesisInput
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	item, err := s.Store.CreateHypothesis(r.Context(), in)
	s.respond(w, r, item, err, http.StatusCreated)
}

func (s *Server) cyberguardUpdateHypothesis(w http.ResponseWriter, r *http.Request) {
	var in state.HypothesisInput
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	if in.Status == "supported" && !cyberHuman(w, r) {
		return
	}
	item, err := s.Store.UpdateHypothesis(r.Context(), r.PathValue("id"), in)
	s.respond(w, r, item, err, http.StatusOK)
}

// publicCyberGuardCoverage is the only CyberGuard route without
// authentication. It answers for a project whose website is public, and
// says nothing about the organization: only which techniques the product's
// rules can observe. Private sites get the same 404 as unknown ones.
func (s *Server) publicCyberGuardCoverage(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if len(id) > 128 {
		write(w, http.StatusNotFound, map[string]string{"error": "record not found"})
		return
	}
	required, err := s.Store.PublicProjectSiteRequiresAuth(r.Context(), id)
	if err != nil {
		write(w, http.StatusServiceUnavailable, map[string]string{"error": "site access policy unavailable"})
		return
	}
	if required {
		write(w, http.StatusNotFound, map[string]string{"error": "record not found"})
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=300")
	write(w, http.StatusOK, map[string]any{"public": true, "techniques": sentinel.Coverage()})
}
