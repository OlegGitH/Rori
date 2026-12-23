package api

import (
	"encoding/json"
	"github.com/OlegGitH/Rori/internal/state"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestProjectSiteAccessRoleMatrix(t *testing.T) {
	for _, role := range []string{"admin", "operator", "viewer"} {
		p := principalFor(state.User{Role: role}, "personal_token", "test")
		for _, method := range []string{"GET", "PUT"} {
			want := method == "GET" || role == "admin"
			if authorized(p, httptest.NewRequest(method, "/v1/projects/p/site-access", nil)) != want {
				t.Fatal(role, method)
			}
		}
	}
	guest := principal{AuthMethod: "alien_token", Permissions: []string{"alien:tasks"}}
	if authorized(guest, httptest.NewRequest("PUT", "/v1/projects/p/site-access", nil)) {
		t.Fatal("alien authority expansion")
	}
	p := principalFor(state.User{Role: "admin", Scopes: []string{"read"}}, "personal_token", "test")
	if authorized(p, httptest.NewRequest("PUT", "/v1/projects/p/site-access", nil)) {
		t.Fatal("read-scoped admin")
	}
}
func TestProjectSitePublicPolicyQuota(t *testing.T) {
	r := httptest.NewRequest("GET", "/v1/project-sites/p/policy", nil)
	r.RemoteAddr = "127.0.0.1:5555"
	a := requestPolicies(r)
	r.RemoteAddr = "127.0.0.1:4444"
	b := requestPolicies(r)
	if len(a) != 1 || len(b) != 1 || a[0].key != b[0].key {
		t.Fatal("quota can be bypassed by port")
	}
}
func TestIntegrationProjectSiteAccessHTTP(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL required")
	}
	if err := state.Migrate(t.Context(), dsn); err != nil {
		t.Fatal(err)
	}
	store, err := state.Open(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	server := httptest.NewServer((&Server{Store: store, Token: "site-admin"}).Handler())
	defer server.Close()
	status, p := call(t, server.URL, "site-admin", "POST", "/v1/projects", map[string]string{"title": "Project site API test"}, nil)
	if status != 201 {
		t.Fatal(status, p)
	}
	id := p["id"].(string)
	path := "/v1/projects/" + id + "/site-access"
	status, policy := siteAccessJSON(t, server.URL, "", "GET", "/v1/project-sites/"+id+"/policy", nil)
	if status != 200 || policy["require_auth"] != true || len(policy) != 1 {
		t.Fatal("public projection", status, policy)
	}
	status, _ = siteAccessJSON(t, server.URL, "", "GET", path, nil)
	if status != 401 {
		t.Fatal(status)
	}
	for _, role := range []string{"operator", "viewer"} {
		_, u := call(t, server.URL, "site-admin", "POST", "/v1/users", map[string]string{"name": "Site tester", "email": state.ID() + "@example.test", "role": role}, nil)
		_, tok := call(t, server.URL, "site-admin", "POST", "/v1/users/"+u["id"].(string)+"/tokens", map[string]string{"name": "Site fixture"}, nil)
		status, _ = siteAccessJSON(t, server.URL, tok["token"].(string), "PUT", path, map[string]any{"require_auth": false, "version": 0, "operation_key": state.ID()})
		if status != 403 {
			t.Fatal(role, status)
		}
	}
	status, updated := siteAccessJSON(t, server.URL, "site-admin", "PUT", path, map[string]any{"require_auth": false, "version": 0, "operation_key": state.ID()})
	if status != 200 || updated["version"] != float64(1) {
		t.Fatal(status, updated)
	}
	status, policy = siteAccessJSON(t, server.URL, "", "GET", "/v1/project-sites/"+id+"/policy", nil)
	bytes, _ := json.Marshal(policy)
	if status != 200 || policy["require_auth"] != false || strings.Contains(string(bytes), id) {
		t.Fatal(status, policy)
	}
	status, _ = siteAccessJSON(t, server.URL, "site-admin", "PUT", path, map[string]any{"require_auth": true, "version": 0, "operation_key": state.ID()})
	if status != 409 {
		t.Fatal("stale", status)
	}
	status, _ = siteAccessJSON(t, server.URL, "site-admin", "PUT", path, map[string]any{"version": 1, "operation_key": state.ID()})
	if status != 400 {
		t.Fatal("missing required bool", status)
	}
	status, _ = siteAccessJSON(t, server.URL, "", "POST", "/v1/project-sites/"+id+"/policy", map[string]bool{"require_auth": false})
	if status != 401 {
		t.Fatal("anonymous write", status)
	}
}

func siteAccessJSON(t *testing.T, server, token, method, path string, body any) (int, map[string]any) {
	return call(t, server, token, method, path, body, nil)
}
