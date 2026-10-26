package api

import (
	"net/http"
	"paro/internal/state"
	"testing"
)

func TestFlyWorkspaceRoleBoundary(t *testing.T) {
	for _, role := range []string{"admin", "operator", "viewer"} {
		p := principalFor(state.User{ID: "test", Role: role}, "personal_token", "test")
		r, _ := http.NewRequest("GET", "http://localhost/v1/projects/p/fly-workspace", nil)
		if !authorized(p, r) {
			t.Fatal(role)
		}
		r.Method = "PUT"
		if authorized(p, r) != (role != "viewer") {
			t.Fatal("write boundary", role)
		}
	}
	guest := principal{AuthMethod: "alien_token", Permissions: []string{"alien:tasks"}}
	r, _ := http.NewRequest("GET", "http://localhost/v1/projects/p/fly-workspace", nil)
	if authorized(guest, r) {
		t.Fatal("guest bypasses assigned context")
	}
}
func TestIntegrationFlyWorkspaceHTTP(t *testing.T) {
	server, token := integrationServer(t)
	status, p := call(t, server.URL, token, "POST", "/v1/projects", map[string]string{"title": "Fly HTTP persistence"}, nil)
	if status != 201 {
		t.Fatal(status, p)
	}
	path := "/v1/projects/" + p["id"].(string) + "/fly-workspace"
	status, empty := call(t, server.URL, token, "GET", path, nil, nil)
	if status != 200 || empty["version"] != float64(0) {
		t.Fatal(status, empty)
	}
	input := map[string]any{"base_version": 0, "operation_key": "same-submission", "ideas": []map[string]any{{"id": "test", "title": "Explicit user idea", "shortDescription": "Not a demo or experiment."}}}
	status, saved := call(t, server.URL, token, "PUT", path, input, nil)
	if status != 200 || saved["version"] != float64(1) {
		t.Fatal(status, saved)
	}
	idea := saved["ideas"].([]any)[0].(map[string]any)
	if idea["tags"] == nil || idea["dependencies"] == nil {
		t.Fatal("optional collections must remain arrays", idea)
	}
	status, again := call(t, server.URL, token, "PUT", path, input, nil)
	if status != 200 || again["revision_id"] != saved["revision_id"] {
		t.Fatal(status, again)
	}
	input["operation_key"] = "outdated-second-browser"
	status, _ = call(t, server.URL, token, "PUT", path, input, nil)
	if status != 409 {
		t.Fatal("lost update", status)
	}
	input["organization_id"] = "foreign"
	status, _ = call(t, server.URL, token, "PUT", path, input, nil)
	if status != 400 {
		t.Fatal("caller scope injection", status)
	}
	status, _ = call(t, server.URL, "", "GET", path, nil, nil)
	if status != 401 {
		t.Fatal("public persisted data", status)
	}
}
