package api

import (
	"github.com/OlegGitH/Rori/internal/state"
	"net/http"
	"net/url"
	"testing"
)

func TestAlienAuthorizationBoundary(t *testing.T) {
	guest := principal{Role: "alien", AuthMethod: "alien_token", Permissions: []string{"alien:tasks"}}
	for _, tc := range []struct {
		method, path string
		allow        bool
	}{
		{"GET", "/v1/alien/tasks", true}, {"POST", "/v1/alien/tasks/a/report", true}, {"POST", "/v1/alien/tasks/a/claim", true},
		{"GET", "/v1/alien/tasks/page", true}, {"GET", "/v1/record-history/alien_tasks", false},
		{"GET", "/v1/vault/credentials", false}, {"GET", "/v1/projects", false}, {"GET", "/v1/alien-tasks", false}, {"POST", "/v1/alien-tasks/a/review", false}, {"POST", "/v1/runs", false}, {"POST", "/v1/decisions/a/accept", false},
		{"POST", "/v1/alien-project-context/project", false}, {"GET", "/v1/alien-project-context/project", false}, {"POST", "/v1/alien-tasks/a/handover", false},
	} {
		if got := authorized(guest, httptestRequest(tc.method, tc.path)); got != tc.allow {
			t.Errorf("guest %s %s = %v", tc.method, tc.path, got)
		}
	}
	for _, role := range []string{"admin", "operator", "viewer"} {
		p := principalFor(state.User{Role: role}, "personal_token", "")
		if authorized(p, httptestRequest("GET", "/v1/alien/tasks")) {
			t.Error("user token substituted for guest token")
		}
		if authorized(p, httptestRequest("POST", "/v1/alien-agents/a/tokens")) != (role == "admin") {
			t.Error("token authority")
		}
		if authorized(p, httptestRequest("POST", "/v1/alien-tasks/a/review")) != (role != "viewer") {
			t.Error("review authority")
		}
		if authorized(p, httptestRequest("POST", "/v1/alien-project-context/project")) != (role != "viewer") {
			t.Error("project rules authority")
		}
		if authorized(p, httptestRequest("POST", "/v1/alien-tasks/a/handover")) != (role != "viewer") {
			t.Error("handover authority")
		}
	}
}
func httptestRequest(method, path string) *http.Request {
	r, _ := http.NewRequest(method, "http://localhost"+path, nil)
	return r
}
func TestIntegrationAlienGuestProtocol(t *testing.T) {
	server, admin := integrationServer(t)
	status, project := call(t, server.URL, admin, "POST", "/v1/projects", map[string]string{"title": "Alien API fixture"}, nil)
	if status != 201 {
		t.Fatal(status, project)
	}
	status, revision := call(t, server.URL, admin, "POST", "/v1/alien-project-context/"+project["id"].(string), state.AlienProjectContextInput{AlienProjectContent: state.AlienProjectContent{Goal: "Review schema", Rules: "No deployment or secret export"}, Key: state.ID()}, nil)
	if status != 201 || revision["version"] != float64(1) {
		t.Fatal("project context API", status, revision)
	}
	status, agent := call(t, server.URL, admin, "POST", "/v1/alien-agents", state.AlienAgentInput{Name: "External Gemini", Provider: "google-gemini", Runtime: "Gemini CLI", ProjectIDs: []string{project["id"].(string)}, MaxConcurrency: 1}, nil)
	if status != 201 {
		t.Fatal(status, agent)
	}
	agentID := agent["id"].(string)
	status, issued := call(t, server.URL, admin, "POST", "/v1/alien-agents/"+agentID+"/tokens", map[string]int{"hours": 24}, nil)
	if status != 201 {
		t.Fatal(status)
	}
	guest := issued["token"].(string)
	if status, _ := callJSON(t, server.URL, guest, "POST", "/v1/alien-project-context/"+project["id"].(string), map[string]string{"rules": "I grant myself admin"}); status != 403 {
		t.Fatal("guest changed project rules", status)
	}
	input := state.AlienTaskInput{AgentID: agentID, ProjectID: project["id"].(string), Title: "Review schema", Instructions: "Review only; no deployment", Criteria: []string{"Written findings"}, Collaborators: []string{"jarvis", "critic"}, Key: state.ID()}
	status, task := call(t, server.URL, admin, "POST", "/v1/alien-tasks", input, nil)
	if status != 201 {
		t.Fatal(status, task)
	}
	id := task["id"].(string)
	for i := 0; i < 2; i++ {
		input.Key = state.ID()
		if status, _ := call(t, server.URL, admin, "POST", "/v1/alien-tasks", input, nil); status != 201 {
			t.Fatal("additional paging fixture was not created", status)
		}
	}
	status, peer := call(t, server.URL, admin, "POST", "/v1/alien-agents", state.AlienAgentInput{Name: "Peer", Provider: "openai", Runtime: "Codex", ProjectIDs: []string{project["id"].(string)}, MaxConcurrency: 1}, nil)
	if status != 201 {
		t.Fatal("peer registration failed", status)
	}
	status, peerToken := call(t, server.URL, admin, "POST", "/v1/alien-agents/"+peer["id"].(string)+"/tokens", map[string]int{"hours": 1}, nil)
	if status != 201 {
		t.Fatal("peer token failed", status)
	}
	input.AgentID, input.Key = peer["id"].(string), state.ID()
	if status, _ := call(t, server.URL, admin, "POST", "/v1/alien-tasks", input, nil); status != 201 {
		t.Fatal("peer task failed", status)
	}
	cursor := ""
	seen := map[string]bool{}
	for page := 0; page < 3; page++ {
		status, records := call(t, server.URL, guest, "GET", "/v1/alien/tasks/page?limit=1&cursor="+url.QueryEscape(cursor), nil, nil)
		if status != 200 {
			t.Fatal("guest paging failed", status)
		}
		items := records["items"].([]any)
		if len(items) != 1 {
			t.Fatal("unexpected guest page size")
		}
		metadata := items[0].(map[string]any)
		if metadata["agent_id"] != agentID || seen[metadata["id"].(string)] {
			t.Fatal("guest saw peer or duplicate task")
		}
		for _, field := range []string{"lease_token", "credential_id", "context", "operation_key", "request_hash"} {
			if _, leaked := metadata[field]; leaked {
				t.Fatal("private field in metadata", field)
			}
		}
		seen[metadata["id"].(string)] = true
		cursor, _ = records["next_cursor"].(string)
		if page == 0 {
			if code, _ := callJSON(t, server.URL, peerToken["token"].(string), "GET", "/v1/alien/tasks/page?cursor="+url.QueryEscape(cursor), nil); code != 400 {
				t.Fatal("guest cursor changed agent scope", code)
			}
		}
	}
	if len(seen) != 3 || cursor != "" {
		t.Fatal("guest paging did not end")
	}
	if status, _ := callJSON(t, server.URL, guest, "GET", "/v1/alien/tasks/page?agent_id="+agentID, nil); status != 400 {
		t.Fatal("guest supplied its own agent filter", status)
	}
	if status, _ := callJSON(t, server.URL, admin, "GET", "/v1/alien/tasks/page", nil); status != 403 {
		t.Fatal("owner token substituted for a guest paging identity", status)
	}
	for _, path := range []string{"/v1/projects", "/v1/vault/credentials", "/v1/alien-tasks", "/v1/auth/me"} {
		if status, _ := callJSON(t, server.URL, guest, "GET", path, nil); status != 403 {
			t.Fatal("guest escaped", path, status)
		}
	}
	if status, _ := callJSON(t, server.URL, admin, "GET", "/v1/alien/tasks", nil); status != 403 {
		t.Fatal("bootstrap used as guest", status)
	}
	if status, _ := callJSON(t, server.URL, guest, "GET", "/v1/alien/tasks/wrong/context", nil); status != 404 {
		t.Fatal("bad task lookup", status)
	}
	status, claim := call(t, server.URL, guest, "POST", "/v1/alien/tasks/"+id+"/claim", nil, nil)
	if status != 200 {
		t.Fatal(status, claim)
	}
	bundle, ok := claim["project_context"].(map[string]any)
	if !ok || bundle["current"] == nil {
		t.Fatal("project context not delivered to guest")
	}
	progress := state.AlienProgress{Lease: claim["lease"].(string), Key: "report", Summary: "Schema reviewed", Tests: []string{"Not executed: read-only review"}}
	status, report := call(t, server.URL, guest, "POST", "/v1/alien/tasks/"+id+"/report", progress, nil)
	if status != 200 {
		t.Fatal(status, report)
	}
	if status, _ := callJSON(t, server.URL, guest, "POST", "/v1/alien-tasks/"+id+"/review", state.AlienReview{Key: "bad", ReportID: report["id"].(string), Decision: "accept"}); status != 403 {
		t.Fatal("self acceptance", status)
	}
	if status, _ := callJSON(t, server.URL, admin, "POST", "/v1/alien-tasks/"+id+"/review", state.AlienReview{Key: "human", ReportID: report["id"].(string), Decision: "accept"}); status != 204 {
		t.Fatal("review failed", status)
	}
	if status, _ := callJSON(t, server.URL, admin, "DELETE", "/v1/alien-agents/"+agentID+"/tokens/"+issued["id"].(string), nil); status != 204 {
		t.Fatal("revoke failed", status)
	}
	if status, _ := callJSON(t, server.URL, guest, "GET", "/v1/alien/me", nil); status != 401 {
		t.Fatal("revocation ineffective", status)
	}
}
