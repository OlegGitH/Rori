package api

import (
	"net/http"
	"net/http/httptest"
	"paro/internal/state"
	"testing"
)

func TestScienceAuthorizationMatrix(t *testing.T) {
	for _, role := range []string{"admin", "operator", "viewer"} {
		for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete} {
			path := "/v1/projects/project/science/records"
			want := method == http.MethodGet || role != "viewer"
			if got := authorized(principalFor(state.User{Role: role}, "personal_token", "test"), httptest.NewRequest(method, path, nil)); got != want {
				t.Fatalf("%s %s: got%v want%v", role, method, got, want)
			}
		}
	}
}
