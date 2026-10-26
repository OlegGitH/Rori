package api

import (
	"net/http"
	"paro/internal/state"
)

func (s *Server) radarArticles(w http.ResponseWriter, r *http.Request) {
	limit, err := number(r, "limit", 50)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	items, err := s.Store.RadarArticles(r.Context(), r.URL.Query().Get("discipline"), r.URL.Query().Get("query"), limit)
	s.respond(w, r, map[string]any{"items": items, "editorial_status": "review_pending"}, err, http.StatusOK)
}
func (s *Server) radarArticle(w http.ResponseWriter, r *http.Request) {
	out, err := s.Store.RadarArticle(r.Context(), r.PathValue("slug"))
	s.respond(w, r, out, err, http.StatusOK)
}
func (s *Server) saveRadarArticle(w http.ResponseWriter, r *http.Request) {
	var in state.RadarArticleInput
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	out, err := s.Store.SaveRadarArticle(r.Context(), in)
	s.respond(w, r, out, err, http.StatusCreated)
}
func (s *Server) radarArticleHistory(w http.ResponseWriter, r *http.Request) {
	out, err := s.Store.RadarArticleHistory(r.Context(), r.PathValue("slug"))
	s.respond(w, r, map[string]any{"items": out}, err, http.StatusOK)
}
