package api

import (
	"github.com/OlegGitH/Rori/internal/state"
	"net/http"
)

func (s *Server) projectSiteAccess(w http.ResponseWriter, r *http.Request) {
	data, err := s.Store.ProjectSiteAccess(r.Context(), r.PathValue("id"))
	s.respond(w, r, data, err, 200)
}
func (s *Server) updateProjectSiteAccess(w http.ResponseWriter, r *http.Request) {
	p, ok := principalFrom(r.Context())
	if !ok || p.Role != "admin" || !hasPermission(p, "admin") {
		write(w, 403, map[string]string{"error": "administrator access required"})
		return
	}
	var in state.ProjectSiteAccessInput
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	data, err := s.Store.UpdateProjectSiteAccess(r.Context(), r.PathValue("id"), in)
	s.respond(w, r, data, err, 200)
}
func (s *Server) publicProjectSiteAccess(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if len(id) > 128 {
		write(w, 400, map[string]string{"error": "invalid site"})
		return
	}
	required, err := s.Store.PublicProjectSiteRequiresAuth(r.Context(), id)
	if err != nil {
		write(w, 503, map[string]any{"require_auth": true, "error": "site access policy unavailable"})
		return
	}
	write(w, 200, map[string]bool{"require_auth": required})
}
