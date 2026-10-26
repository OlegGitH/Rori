package api

import (
	"net/http"
	"net/http/httptest"
	"paro/internal/state"
	"testing"
)

func TestRadarArticleRoleMatrix(t *testing.T) {
	for _, role := range []string{"admin", "operator", "viewer"} {
		permissions := []string{"read"}
		if role != "viewer" {
			permissions = append(permissions, "write")
		}
		if role == "admin" {
			permissions = append(permissions, "admin")
		}
		p := principal{Role: role, Permissions: permissions}
		for _, path := range []string{"/v1/radar/articles", "/v1/radar/articles/phonons", "/v1/radar/articles/phonons/history"} {
			if !authorized(p, httptest.NewRequest(http.MethodGet, path, nil)) {
				t.Errorf("%s cannot read %s", role, path)
			}
		}
		if got := authorized(p, httptest.NewRequest(http.MethodPost, "/v1/radar/articles", nil)); got != (role != "viewer") {
			t.Errorf("write %s: %v", role, got)
		}
	}
	p := principal{AuthMethod: "alien_token", Permissions: []string{"alien:tasks"}, User: state.User{Role: "admin"}}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		if authorized(p, httptest.NewRequest(method, "/v1/radar/articles", nil)) {
			t.Fatal("guest authority escaped protocol")
		}
	}
}
