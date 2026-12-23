package api

import (
	"github.com/OlegGitH/Rori/internal/state"
	"net/http"
	"testing"
)

func TestWorkingRulesAuthorization(t *testing.T) {
	for _, role := range []string{"admin", "operator", "viewer"} {
		p := principalFor(state.User{Role: role}, "personal_token", "")
		if !authorized(p, httptestRequest("GET", "/v1/settings/working-rules")) {
			t.Fatal("member cannot read rules", role)
		}
		if authorized(p, httptestRequest("PUT", "/v1/settings/working-rules")) != (role == "admin") {
			t.Fatal("rules write authority", role)
		}
	}
	guest := principal{Role: "alien", AuthMethod: "alien_token", Permissions: []string{"alien:tasks"}}
	for _, method := range []string{"GET", "PUT"} {
		if authorized(guest, httptestRequest(method, "/v1/settings/working-rules")) {
			t.Fatal("guest can manage global rules")
		}
	}
}

func TestIntegrationWorkingRulesAPI(t *testing.T) {
	server, token := integrationServer(t)
	status, current := call(t, server.URL, token, http.MethodGet, "/v1/settings/working-rules", nil, nil)
	if status != 200 {
		t.Fatal(status, current)
	}
	in := state.WorkingRulesInput{WorkingRulesContent: state.WorkingRulesContent{Rules: "Run tests and preserve project boundaries", BumpVersion: true, VerifyDeployment: true}, BaseVersion: int(current["version"].(float64)), Key: state.ID()}
	status, saved := call(t, server.URL, token, http.MethodPut, "/v1/settings/working-rules", in, nil)
	if status != 200 {
		t.Fatal(status, saved)
	}
	status, repeat := call(t, server.URL, token, http.MethodPut, "/v1/settings/working-rules", in, nil)
	if status != 200 || repeat["id"] != saved["id"] {
		t.Fatal("duplicate rule revision", status, repeat)
	}
	in.Key = state.ID()
	status, _ = call(t, server.URL, token, http.MethodPut, "/v1/settings/working-rules", in, nil)
	if status != 409 {
		t.Fatal("stale revision accepted", status)
	}
	// Leave the shared test organization's defaults unchanged for other tests.
	clear := state.WorkingRulesInput{BaseVersion: int(saved["version"].(float64)), Key: state.ID()}
	status, _ = call(t, server.URL, token, http.MethodPut, "/v1/settings/working-rules", clear, nil)
	if status != 200 {
		t.Fatal("clear revision", status)
	}
}
