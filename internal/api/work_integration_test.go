package api

import (
	"github.com/OlegGitH/Rori/internal/state"
	"net/http"
	"testing"
)

func TestIntegrationWorkAPIAndAuthority(t *testing.T) {
	server, token := integrationServer(t)
	input := map[string]any{"kind": "task", "title": "API work intake", "brief": map[string]any{"outcome": "Verify submission", "criteria": []string{"A durable record is created"}, "deliverable": "Test report", "priority": "normal", "sensitivity": "internal", "uncertainty": "report_blockers"}}
	headers := map[string]string{"Idempotency-Key": state.ID()}
	status, record := call(t, server.URL, token, http.MethodPost, "/v1/work-items", input, headers)
	if status != 201 {
		t.Fatalf("create=%d %v", status, record)
	}
	id := record["id"].(string)
	if record["operation_key"] != nil || record["request_hash"] != nil {
		t.Fatal("internal fingerprint exposed")
	}
	status, again := call(t, server.URL, token, http.MethodPost, "/v1/work-items", input, headers)
	if status != 201 || again["id"] != id {
		t.Fatal("idempotency failed")
	}
	status, _ = call(t, server.URL, "", http.MethodGet, "/v1/work-items/"+id, nil, nil)
	if status != 401 {
		t.Fatal("unauthenticated read accepted", status)
	}
	status, user := call(t, server.URL, token, http.MethodPost, "/v1/users", map[string]string{"name": "Work viewer", "email": "work-" + state.ID() + "@example.test", "role": "viewer"}, nil)
	if status != 201 {
		t.Fatal(user)
	}
	_, issued := call(t, server.URL, token, http.MethodPost, "/v1/users/"+user["id"].(string)+"/tokens", map[string]string{"name": "test"}, nil)
	viewer := issued["token"].(string)
	for _, path := range []string{"/v1/work-items", "/v1/runs"} {
		status, _ = call(t, server.URL, viewer, http.MethodPost, path, input, headers)
		if status != 403 {
			t.Fatal("viewer mutation allowed", path, status)
		}
	}
	status, _ = call(t, server.URL, viewer, http.MethodGet, "/v1/work-items/"+id, nil, nil)
	if status != 200 {
		t.Fatal("viewer cannot inspect saved work")
	}
	input["allowed_tools"] = []string{"command.run"}
	status, _ = call(t, server.URL, token, http.MethodPost, "/v1/work-items", input, map[string]string{"Idempotency-Key": state.ID()})
	if status != 400 {
		t.Fatal("unknown authority field accepted", status)
	}
	status, run := call(t, server.URL, token, http.MethodPost, "/v1/runs", map[string]string{"work_id": id}, map[string]string{"Idempotency-Key": "launch/" + id})
	if status != 202 || run["id"] == nil || run["session_id"] == nil {
		t.Fatalf("launch=%d %v", status, run)
	}
	status, saved := call(t, server.URL, token, http.MethodGet, "/v1/work-items/"+id, nil, nil)
	if status != 200 || saved["run_id"] != run["id"] {
		t.Fatal("missing atomic run link")
	}
}
