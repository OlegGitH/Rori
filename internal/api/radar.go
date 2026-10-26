package api

import (
	"net/http"

	"paro/internal/state"
)

func radarFilter(r *http.Request) (state.RadarFilter, error) {
	limit, err := number(r, "limit", 50)
	if err != nil {
		return state.RadarFilter{}, err
	}
	offset, err := number(r, "offset", 0)
	if err != nil {
		return state.RadarFilter{}, err
	}
	query := r.URL.Query()
	return state.RadarFilter{
		Domain: query.Get("domain"), Status: query.Get("status"), Classification: query.Get("classification"),
		Horizon: query.Get("horizon"), Query: query.Get("query"), Limit: limit, Offset: offset,
	}, nil
}

func (s *Server) radarOverview(w http.ResponseWriter, r *http.Request) {
	data, err := s.Store.RadarOverview(r.Context(), r.URL.Query().Get("period"))
	s.respond(w, r, data, err, http.StatusOK)
}

func (s *Server) radarEvents(w http.ResponseWriter, r *http.Request) {
	filter, err := radarFilter(r)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	data, err := s.Store.RadarEvents(r.Context(), filter)
	s.respond(w, r, data, err, http.StatusOK)
}

func (s *Server) radarEvent(w http.ResponseWriter, r *http.Request) {
	data, err := s.Store.RadarEvent(r.Context(), r.PathValue("id"))
	s.respond(w, r, data, err, http.StatusOK)
}

func (s *Server) radarForecasts(w http.ResponseWriter, r *http.Request) {
	filter, err := radarFilter(r)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	data, err := s.Store.RadarForecasts(r.Context(), filter)
	s.respond(w, r, data, err, http.StatusOK)
}

func (s *Server) radarForecast(w http.ResponseWriter, r *http.Request) {
	data, err := s.Store.RadarForecast(r.Context(), r.PathValue("id"))
	s.respond(w, r, data, err, http.StatusOK)
}

func (s *Server) radarForecastHistory(w http.ResponseWriter, r *http.Request) {
	data, err := s.Store.RadarForecastHistory(r.Context(), r.PathValue("id"))
	s.respond(w, r, data, err, http.StatusOK)
}

func (s *Server) radarTimeline(w http.ResponseWriter, r *http.Request) {
	filter, err := radarFilter(r)
	if err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	data, err := s.Store.RadarTimeline(r.Context(), filter)
	s.respond(w, r, data, err, http.StatusOK)
}

func (s *Server) radarChanges(w http.ResponseWriter, r *http.Request) {
	data, err := s.Store.RadarChanges(r.Context(), r.URL.Query().Get("period"))
	s.respond(w, r, data, err, http.StatusOK)
}

func (s *Server) radarWeeklyReports(w http.ResponseWriter, r *http.Request) {
	data, err := s.Store.RadarWeeklyReports(r.Context())
	s.respond(w, r, data, err, http.StatusOK)
}

func (s *Server) radarWeeklyReport(w http.ResponseWriter, r *http.Request) {
	data, err := s.Store.RadarWeeklyReport(r.Context(), r.PathValue("id"))
	s.respond(w, r, data, err, http.StatusOK)
}

func (s *Server) radarTopic(w http.ResponseWriter, r *http.Request) {
	data, err := s.Store.RadarTopic(r.Context(), r.PathValue("slug"))
	s.respond(w, r, data, err, http.StatusOK)
}
