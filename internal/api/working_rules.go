package api

import (
	"github.com/OlegGitH/Rori/internal/state"
	"net/http"
)

func (s *Server) workingRules(w http.ResponseWriter, r *http.Request) {
	rules, err := s.Store.WorkingRules(r.Context())
	s.respond(w, r, rules, err, http.StatusOK)
}
func (s *Server) saveWorkingRules(w http.ResponseWriter, r *http.Request) {
	var in state.WorkingRulesInput
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	rules, err := s.Store.SaveWorkingRules(r.Context(), in)
	s.respond(w, r, rules, err, http.StatusOK)
}
