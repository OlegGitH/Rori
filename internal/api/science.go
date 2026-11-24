package api

import (
	"net/http"
	"paro/internal/science"
	"paro/internal/state"
	"strconv"
)

func (s *Server) scienceBoard(w http.ResponseWriter, r *http.Request) {
	project := r.PathValue("id")
	records, err := s.Store.ScienceRecords(r.Context(), project, state.ScienceFilter{Limit: 500})
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	relations, err := s.Store.ScienceRelations(r.Context(), project)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	counts, err := s.Store.ScienceCounts(r.Context(), project)
	builder, _ := scienceBuilder()
	s.respond(w, r, map[string]any{"schema": science.Schema(), "records": records, "relations": relations, "counts": counts, "capabilities": map[string]any{"local_fixtures": true, "external_agent_runner": false, "measured_process_runner": scienceRunnerAvailable(), "publication_submission": false, "max_workspace_records": 500, "articles": true, "pdf_builder": builder.Kind, "doi_registry": "Crossref"}}, err, 200)
}
func (s *Server) scienceRecords(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	records, err := s.Store.ScienceRecords(r.Context(), r.PathValue("id"), state.ScienceFilter{Kind: r.URL.Query().Get("kind"), Query: r.URL.Query().Get("q"), Status: r.URL.Query().Get("status"), After: r.URL.Query().Get("after"), Archived: r.URL.Query().Get("archived") == "true", Limit: limit})
	s.respond(w, r, map[string]any{"items": records}, err, 200)
}
func (s *Server) scienceRecord(w http.ResponseWriter, r *http.Request) {
	record, err := s.Store.ScienceRecord(r.Context(), r.PathValue("id"), r.PathValue("record"))
	s.respond(w, r, record, err, 200)
}
func (s *Server) saveScienceRecord(w http.ResponseWriter, r *http.Request) {
	var in state.ScienceInput
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	in.Key = r.Header.Get("Idempotency-Key")
	p, _ := principalFrom(r.Context())
	if r.Method == http.MethodPost && in.Origin == "seed" && p.Role != "admin" {
		write(w, 403, map[string]string{"error": "only administrators can install starter data"})
		return
	}
	record, err := s.Store.SaveScienceRecord(r.Context(), r.PathValue("id"), r.PathValue("record"), in)
	s.respond(w, r, record, err, 200)
}
func (s *Server) changeScienceRecord(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Version int    `json:"version"`
		Action  string `json:"action"`
	}
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	record, err := s.Store.ChangeScienceRecord(r.Context(), r.PathValue("id"), r.PathValue("record"), r.Header.Get("Idempotency-Key"), in.Action, in.Version)
	s.respond(w, r, record, err, 200)
}
func (s *Server) scienceVersions(w http.ResponseWriter, r *http.Request) {
	out, err := s.Store.ScienceVersions(r.Context(), r.PathValue("id"), r.PathValue("record"))
	s.respond(w, r, map[string]any{"items": out}, err, 200)
}
func (s *Server) scienceRelation(w http.ResponseWriter, r *http.Request) {
	var in state.ScienceRelationInput
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	out, err := s.Store.SaveScienceRelation(r.Context(), r.PathValue("id"), in)
	s.respond(w, r, out, err, 200)
}
func (s *Server) deleteScienceRelation(w http.ResponseWriter, r *http.Request) {
	s.respond(w, r, nil, s.Store.DeleteScienceRelation(r.Context(), r.PathValue("id"), r.PathValue("relation")), 204)
}
func (s *Server) scienceFixture(w http.ResponseWriter, r *http.Request) {
	var in state.ScienceFixtureInput
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	in.Key = r.Header.Get("Idempotency-Key")
	out, err := s.Store.RunScienceFixture(r.Context(), r.PathValue("id"), r.PathValue("record"), in)
	s.respond(w, r, out, err, 201)
}
func (s *Server) scienceTrials(w http.ResponseWriter, r *http.Request) {
	out, err := s.Store.ScienceTrials(r.Context(), r.PathValue("id"), r.PathValue("record"))
	s.respond(w, r, map[string]any{"items": out}, err, 200)
}

func (s *Server) scienceReplay(w http.ResponseWriter, r *http.Request) {
	out, err := s.Store.ReplayScienceFixture(r.Context(), r.PathValue("id"), r.PathValue("record"))
	s.respond(w, r, out, err, 200)
}
