package api

import (
	"net/http"

	"github.com/OlegGitH/Rori/internal/state"
)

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
