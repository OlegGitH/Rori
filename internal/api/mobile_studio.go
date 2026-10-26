package api

import (
	"net/http"
	"paro/internal/state"
)

func (s *Server) mobileBoard(w http.ResponseWriter, r *http.Request) {
	out, err := s.Store.MobileBoard(r.Context(), r.PathValue("id"))
	s.respond(w, r, out, err, 200)
}
func (s *Server) mobileIdea(w http.ResponseWriter, r *http.Request) {
	var in state.MobileIdeaInput
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	out, err := s.Store.CreateMobileIdea(r.Context(), r.PathValue("id"), in)
	s.respond(w, r, out, err, 201)
}
func (s *Server) mobileScan(w http.ResponseWriter, r *http.Request) {
	var in state.MobileWorkerInput
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	out, err := s.Store.RequestMobileScan(r.Context(), r.PathValue("id"), in)
	s.respond(w, r, out, err, 202)
}
func (s *Server) mobileDecision(w http.ResponseWriter, r *http.Request) {
	var in state.MobileDecisionInput
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	s.respond(w, r, nil, s.Store.DecideMobileIdea(r.Context(), r.PathValue("id"), r.PathValue("idea"), in), 204)
}
func (s *Server) mobileImplement(w http.ResponseWriter, r *http.Request) {
	var in state.MobileWorkerInput
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	task, err := s.Store.ImplementMobileIdea(r.Context(), r.PathValue("id"), r.PathValue("idea"), in)
	s.respond(w, r, map[string]string{"task_id": task}, err, 202)
}
