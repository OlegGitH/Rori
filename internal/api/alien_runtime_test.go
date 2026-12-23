package api

import (
	"github.com/OlegGitH/Rori/internal/state"
	"net/http"
	"testing"
)

func TestRuntimeRouteAuthority(t *testing.T) {
	for _, role := range []string{"admin", "operator", "viewer"} {
		p := principalFor(state.User{Role: role}, "personal_token", "test")
		r, _ := http.NewRequest("GET", "http://localhost/v1/alien-runtime-workers", nil)
		if !authorized(p, r) {
			t.Fatal("cannot inspect", role)
		}
		r.Method = "POST"
		if authorized(p, r) != (role != "viewer") {
			t.Fatal("wrong runtime authority", role)
		}
		r.Method = "PUT"
		r.URL.Path = "/v1/alien-runtime-workers/source/fallback"
		if authorized(p, r) != (role == "admin") {
			t.Fatal("wrong fallback policy authority", role)
		}
	}
	guest := principal{AuthMethod: "alien_token", Permissions: []string{"alien:tasks"}}
	r, _ := http.NewRequest("POST", "http://localhost/v1/alien-runtime-workers/id/resume", nil)
	if authorized(guest, r) {
		t.Fatal("guest controls operator policy")
	}
}
func TestIntegrationRuntimeHTTPRegistrationAndPolicy(t *testing.T) {
	server, owner := integrationServer(t)
	status, p := call(t, server.URL, owner, "POST", "/v1/projects", map[string]string{"title": "Runtime HTTP fixture"}, nil)
	if status != 201 {
		t.Fatal(status, p)
	}
	status, a := call(t, server.URL, owner, "POST", "/v1/alien-agents", map[string]any{"name": "Runtime fixture", "provider": "google-gemini", "runtime": "gemini", "project_ids": []string{p["id"].(string)}, "max_concurrency": 1}, nil)
	if status != 201 {
		t.Fatal(status, a)
	}
	agent := a["id"].(string)
	status, issued := call(t, server.URL, owner, "POST", "/v1/alien-agents/"+agent+"/tokens", map[string]int{"hours": 1}, nil)
	if status != 201 {
		t.Fatal(status, issued)
	}
	guest := issued["token"].(string)
	input := map[string]any{"id": state.ID(), "runtime": "gemini", "version": "fixture", "account_ref": "google-account", "workspace_ref": "workspace", "requested_mode": "workspace-write", "hours": 2, "max_tasks": 3, "max_chunks": 3, "chunk_minutes": 15, "instance": state.ID(), "auth_state": "needs_sign_in"}
	status, worker := call(t, server.URL, guest, "POST", "/v1/alien/runtime/register", input, nil)
	if status != 200 || worker["desired_state"] != "paused" || worker["allowed_mode"] != "read-only" {
		t.Fatal("unsafe registration", status, worker)
	}
	for _, field := range []string{"instance_hash", "credential_id", "instance"} {
		if worker[field] != nil {
			t.Fatal("private process fence exposed", field)
		}
	}
	status, _ = call(t, server.URL, guest, "POST", "/v1/alien-runtime-workers/"+worker["id"].(string)+"/allow-edits", nil, nil)
	if status != 403 {
		t.Fatal("guest granted write authority", status)
	}
	request, _ := http.NewRequest("POST", server.URL+"/v1/alien-runtime-workers/"+worker["id"].(string)+"/allow-edits", nil)
	request.Header.Set("Authorization", "Bearer "+owner)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != 204 {
		t.Fatal(response.StatusCode)
	}
	input["organization_id"] = "foreign"
	status, _ = call(t, server.URL, guest, "POST", "/v1/alien/runtime/register", input, nil)
	if status != 400 {
		t.Fatal("arbitrary organization accepted", status)
	}
}
