package api

import (
	"net/http"
	"paro/internal/state"
)

func (s *Server) flyWorkspace(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		out, err := s.Store.FlyWorkspace(r.Context(), r.PathValue("id"))
		s.respond(w, r, out, err, 200)
		return
	}
	var in state.FlyWorkspaceInput
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	out, err := s.Store.SaveFlyWorkspace(r.Context(), r.PathValue("id"), in)
	s.respond(w, r, out, err, 200)
}
