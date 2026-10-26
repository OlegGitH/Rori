package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMobileStudioAuthorityAndExecutionQuota(t *testing.T) {
	paths := []string{"/v1/projects/p/mobile-studio/scans", "/v1/projects/p/mobile-studio/ideas/i/implement", "/v1/projects/p/mobile-studio/ideas/i/decision"}
	for _, path := range paths {
		r := httptest.NewRequest(http.MethodPost, path, nil)
		if authorized(principal{Role: "viewer", Permissions: []string{"read"}}, r) || authorized(principal{AuthMethod: "alien_token", Permissions: []string{"alien:tasks"}}, r) {
			t.Fatal("unauthorized action", path)
		}
		if !authorized(principal{Role: "operator", Permissions: []string{"read", "write", "execute"}}, r) {
			t.Fatal("operator denied")
		}
	}
	for _, path := range paths[:2] {
		r := httptest.NewRequest(http.MethodPost, path, nil)
		r = r.WithContext(context.WithValue(r.Context(), principalKey{}, principal{OrganizationID: "o"}))
		limits := requestPolicies(r)
		if len(limits) != 2 || limits[0].policy.Limit != 5 || !limits[0].audit {
			t.Fatal("execution quota bypass", limits)
		}
	}
}
