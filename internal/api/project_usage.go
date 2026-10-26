package api

import (
	"net/http"
)

func (s *Server) projectUsage(w http.ResponseWriter, r *http.Request) {
	usage, err := s.Store.UsageForProject(r.Context(), r.PathValue("id"))
	s.respond(w, r, usage, err, http.StatusOK)
}
