package api

import (
	"net/http"
	"paro/internal/state"
)

func (s *Server) investmentIdeas(w http.ResponseWriter, r *http.Request) {
	out, err := s.Store.InvestmentIdeas(r.Context(), r.PathValue("id"))
	s.respond(w, r, map[string]any{"items": out, "execution_mode": "research_only"}, err, http.StatusOK)
}
func (s *Server) createInvestmentIdea(w http.ResponseWriter, r *http.Request) {
	var in state.InvestmentIdeaInput
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	in.Key = r.Header.Get("Idempotency-Key")
	out, err := s.Store.CreateInvestmentIdea(r.Context(), r.PathValue("id"), in)
	s.respond(w, r, out, err, http.StatusCreated)
}
func (s *Server) investmentIdea(w http.ResponseWriter, r *http.Request) {
	out, err := s.Store.InvestmentIdea(r.Context(), r.PathValue("id"))
	s.respond(w, r, out, err, http.StatusOK)
}
func (s *Server) investmentIdeaTracking(w http.ResponseWriter, r *http.Request) {
	out, err := s.Store.InvestmentIdeaTracking(r.Context(), r.PathValue("id"))
	s.respond(w, r, out, err, http.StatusOK)
}
