package api

import (
	"strings"
	"testing"
	"time"

	"github.com/OlegGitH/Rori/internal/state"
)

// Refused sign-ins are recorded with the method and a hint, never the token,
// and are attributed only to the organization whose token was presented.
func TestIntegrationRefusedSignInsAreRecordedAndAttributed(t *testing.T) {
	var store *state.Store
	server, bootstrap := applicationRoleServer(t, func(s *Server) { store = s.Store })
	suffix := state.ID()[:8]
	_, other := call(t, server.URL, bootstrap, "POST", "/v1/platform/organizations", map[string]any{"name": "Signals " + suffix, "slug": "signals-" + suffix, "admin_name": "O", "admin_email": "signals-" + suffix + "@example.test"}, nil)
	organization := other["organization"].(map[string]any)["id"].(string)
	issued := other["token"].(map[string]any)
	token := issued["token"].(string)
	if status, _ := callJSON(t, server.URL, token, "DELETE", "/v1/organizations/"+organization+"/tokens/"+issued["id"].(string), nil); status != 204 {
		t.Fatalf("revoke = %d", status)
	}
	if status, body := call(t, server.URL, token, "GET", "/v1/projects", nil, nil); status != 401 || body["error"] != "unauthorized" {
		t.Fatalf("a revoked token = %d %#v", status, body)
	}
	hint := state.TokenHint(token)
	find := func(organization string) *state.AuthFailure {
		failures, err := store.AuthFailures(state.WithOrganization(t.Context(), organization), 1, 500)
		if err != nil {
			t.Fatal(err)
		}
		for i := range failures {
			if failures[i].TokenHint == hint {
				return &failures[i]
			}
		}
		return nil
	}
	var failure *state.AuthFailure
	for deadline := time.Now().Add(5 * time.Second); failure == nil && time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		failure = find(organization)
	}
	if failure == nil || failure.Method != "bearer" || failure.Path != "/v1/projects" || strings.Contains(mustJSONString(failure), token) {
		t.Fatalf("failure = %+v", failure)
	}
	if find(state.BootstrapOrganizationID) != nil {
		t.Fatal("another organization sees the refused sign-in")
	}
}

// Only these paths answer without a credential. Everything else, including
// prefixes older versions left open, is refused before routing.
func TestIntegrationOnlyListedRoutesArePublic(t *testing.T) {
	server, _ := applicationRoleServer(t)
	for path, want := range map[string]int{
		"/healthz": 200, "/v1/project-sites/unknown/policy": 200,
		"/v1/project-sites/unknown/other": 401, "/v1/projects": 401,
		"/v1/alien/tasks": 401, "/v1/findings": 401, "/v1/anything": 401,
	} {
		if status, _ := call(t, server.URL, "", "GET", path, nil, nil); status != want {
			t.Errorf("GET %s without a credential = %d, want %d", path, status, want)
		}
	}
	for _, token := range []string{"jv_col_" + strings.Repeat("x", 40), "jv_pat_" + strings.Repeat("x", 40)} {
		if status, _ := call(t, server.URL, token, "GET", "/v1/projects", nil, nil); status != 401 {
			t.Errorf("an unknown credential = %d", status)
		}
	}
}
