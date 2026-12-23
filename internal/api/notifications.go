package api

import (
	"github.com/OlegGitH/Rori/internal/state"
	"net/http"
	"strconv"
)

func (s *Server) eventFeed(w http.ResponseWriter, r *http.Request) {
	p, ok := principalFrom(r.Context())
	if !ok {
		write(w, 401, map[string]string{"error": "Authentication required"})
		return
	}
	q := r.URL.Query()
	limit := 50
	var e error
	if q.Has("limit") {
		limit, e = strconv.Atoi(q.Get("limit"))
		if e != nil || limit < 1 || limit > 100 {
			s.respond(w, r, nil, state.ErrInvalid, 0)
			return
		}
	}
	before := int64(0)
	if q.Has("before") {
		before, e = strconv.ParseInt(q.Get("before"), 10, 64)
		if e != nil || before < 1 {
			s.respond(w, r, nil, state.ErrInvalid, 0)
			return
		}
	}
	for _, key := range []string{"notifications", "unread"} {
		if q.Has(key) && q.Get(key) != "true" && q.Get(key) != "false" {
			s.respond(w, r, nil, state.ErrInvalid, 0)
			return
		}
	}
	data, e := s.Store.EventFeed(r.Context(), p.User.ID, state.EventFeedFilter{Limit: limit, Before: before, ProjectID: q.Get("project_id"), RunID: q.Get("run_id"), Kind: q.Get("type"), NotificationsOnly: q.Get("notifications") == "true", UnreadOnly: q.Get("unread") == "true"})
	s.respond(w, r, data, e, 200)
}
func (s *Server) notificationPreferences(w http.ResponseWriter, r *http.Request) {
	p, ok := principalFrom(r.Context())
	if !ok {
		write(w, 401, map[string]string{"error": "Authentication required"})
		return
	}
	var in state.NotificationPreferences
	if e := decode(w, r, &in); e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	out, e := s.Store.SetNotificationPreferences(r.Context(), p.User.ID, in)
	s.respond(w, r, out, e, 200)
}
func (s *Server) readNotifications(w http.ResponseWriter, r *http.Request) {
	p, ok := principalFrom(r.Context())
	if !ok {
		write(w, 401, map[string]string{"error": "Authentication required"})
		return
	}
	var in struct {
		EventIDs []string `json:"event_ids"`
	}
	if e := decode(w, r, &in); e != nil {
		s.respond(w, r, nil, e, 0)
		return
	}
	e := s.Store.ReadNotifications(r.Context(), p.User.ID, in.EventIDs)
	s.respond(w, r, map[string]bool{"read": true}, e, 200)
}
