package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestInvestmentAuthority(t *testing.T) {
	for _, role := range []string{"admin", "operator", "viewer"} {
		permissions := []string{"read"}
		if role != "viewer" {
			permissions = append(permissions, "write")
		}
		if role == "admin" {
			permissions = append(permissions, "admin")
		}
		p := principal{Role: role, Permissions: permissions}
		for _, path := range []string{"/v1/projects/p/investment-ideas", "/v1/investment/ideas/x", "/v1/investment/ideas/x/status"} {
			if !authorized(p, httptest.NewRequest(http.MethodGet, path, nil)) {
				t.Fatal("read denied", role)
			}
		}
		if authorized(p, httptest.NewRequest(http.MethodPost, "/v1/projects/p/investment-ideas", nil)) != (role != "viewer") {
			t.Fatal("write authority", role)
		}
	}
	guest := principal{AuthMethod: "alien_token", Permissions: []string{"alien:tasks"}}
	if authorized(guest, httptest.NewRequest(http.MethodPost, "/v1/projects/p/investment-ideas", nil)) {
		t.Fatal("guest escaped task authority")
	}
	if authorized(guest, httptest.NewRequest(http.MethodGet, "/v1/investment/ideas/x/status", nil)) {
		t.Fatal("guest read escaped task scope")
	}
}
