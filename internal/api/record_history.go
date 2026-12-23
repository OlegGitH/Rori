package api

import (
	"github.com/OlegGitH/Rori/internal/state"
	"net/http"
)

func (s *Server) recordHistory(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	allowed := map[string]bool{"limit": true, "cursor": true, "project_id": true, "session_id": true, "run_id": true, "device_id": true, "status": true, "query": true}
	query := r.URL.Query()
	for key, values := range query {
		if !allowed[key] || len(values) != 1 {
			s.respond(w, r, nil, state.ErrInvalid, 0)
			return
		}
	}
	limit, err := number(r, "limit", 50)
	if err != nil || limit < 1 || limit > 100 {
		s.respond(w, r, nil, state.ErrInvalid, 0)
		return
	}
	filter := state.Filter{Limit: limit, ProjectID: query.Get("project_id"), SessionID: query.Get("session_id"), RunID: query.Get("run_id"), DeviceID: query.Get("device_id"), Status: query.Get("status"), Query: query.Get("query")}
	if p, ok := principalFrom(r.Context()); ok && p.AuthMethod == "alien_token" {
		if p.AlienAgentID == "" || r.PathValue("resource") != "alien_tasks" {
			s.respond(w, r, nil, state.ErrNotFound, 0)
			return
		}
		filter.AgentID = p.AlienAgentID
	}
	page, err := s.Store.RecordHistory(r.Context(), r.PathValue("resource"), filter, query.Get("cursor"))
	w.Header().Set("Cache-Control", "no-store")
	s.respond(w, r, page, err, http.StatusOK)
}

func (s *Server) alienGuestTaskPage(w http.ResponseWriter, r *http.Request) {
	r.SetPathValue("resource", "alien_tasks")
	s.recordHistory(w, r)
}
