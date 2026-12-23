package api

import (
	"github.com/OlegGitH/Rori/internal/state"
	"net/http"
)

func (s *Server) projectScanAgents(w http.ResponseWriter, r *http.Request) {
	agents, err := s.Store.ProjectScanAgents(r.Context())
	s.respond(w, r, agents, err, http.StatusOK)
}

func (s *Server) saveProjectScanAgent(w http.ResponseWriter, r *http.Request) {
	var in state.ProjectScanConfig
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	id, err := s.Store.SaveProjectScanAgent(r.Context(), r.PathValue("id"), in)
	status := http.StatusOK
	if r.Method == http.MethodPost {
		status = http.StatusCreated
	}
	s.respond(w, r, map[string]string{"id": id}, err, status)
}

func (s *Server) retireProjectScanAgent(w http.ResponseWriter, r *http.Request) {
	s.respond(w, r, nil, s.Store.RetireProjectScanAgent(r.Context(), r.PathValue("id")), http.StatusNoContent)
}

func (s *Server) requestProjectScan(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.respond(w, r, map[string]string{"agent_id": id, "status": "queued"}, s.Store.RequestProjectScan(r.Context(), id), http.StatusAccepted)
}

func (s *Server) projectScanReports(w http.ResponseWriter, r *http.Request) {
	reports, err := s.Store.ProjectScanReports(r.Context(), r.URL.Query().Get("agent_id"))
	s.respond(w, r, reports, err, http.StatusOK)
}
