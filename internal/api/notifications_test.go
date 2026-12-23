package api

import (
	"context"
	"github.com/OlegGitH/Rori/internal/state"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNotificationAuthority(t *testing.T) {
	for _, role := range []string{"admin", "operator", "viewer"} {
		p := principalFor(state.User{Role: role}, "personal_token", "id")
		for _, action := range []struct{ method, path string }{{"GET", "/v1/event-feed"}, {"POST", "/v1/notifications/read"}, {"PUT", "/v1/notifications/preferences"}} {
			if !authorized(p, httptest.NewRequest(action.method, action.path, nil)) {
				t.Fatal(role, action)
			}
		}
	}
	alien := principal{AuthMethod: "alien_token", Permissions: []string{"alien:tasks"}}
	if authorized(alien, httptest.NewRequest("GET", "/v1/event-feed", nil)) {
		t.Fatal("alien received global events")
	}
}
func TestEventFeedValidation(t *testing.T) {
	s := &Server{}
	for _, query := range []string{"limit=101", "limit=0", "before=x", "before=0", "notifications=yes", "unread=maybe"} {
		r := httptest.NewRequest("GET", "/v1/event-feed?"+query, nil)
		r = r.WithContext(context.WithValue(r.Context(), principalKey{}, principal{User: state.User{ID: "owner"}}))
		w := httptest.NewRecorder()
		s.eventFeed(w, r)
		if w.Code != 400 {
			t.Fatal(query, w.Code)
		}
	}
}
func TestIntegrationNotificationsAPI(t *testing.T) {
	server, token := integrationServer(t)
	status, feed := call(t, server.URL, token, "GET", "/v1/event-feed?limit=2", nil, nil)
	if status != 200 || feed["items"] == nil {
		t.Fatal(status, feed)
	}
	status, _ = call(t, server.URL, "", "GET", "/v1/event-feed", nil, nil)
	if status != http.StatusUnauthorized {
		t.Fatal(status)
	}
	status, _ = call(t, server.URL, token, "PUT", "/v1/notifications/preferences", map[string]any{"categories": []string{"tasks", "providers"}}, nil)
	if status != 200 {
		t.Fatal(status)
	}
	status, _ = call(t, server.URL, token, "PUT", "/v1/notifications/preferences", map[string]any{"categories": []string{"unknown"}}, nil)
	if status != 400 {
		t.Fatal(status)
	}
	status, _ = call(t, server.URL, token, "PUT", "/v1/notifications/preferences", map[string]any{"categories": []string{"tasks"}, "user_id": "another-user"}, nil)
	if status != 400 {
		t.Fatal("accepted caller-selected user", status)
	}
	status, _ = call(t, server.URL, token, "POST", "/v1/notifications/read", map[string]any{"event_ids": []string{"-1"}}, nil)
	if status != 400 {
		t.Fatal(status)
	}
}
