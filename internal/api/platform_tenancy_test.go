package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"paro/internal/state"
)

func TestPlatformRoutesNeedThePlatformFlag(t *testing.T) {
	routes := []struct{ method, path string }{
		{"GET", "/v1/platform/organizations"},
		{"POST", "/v1/platform/organizations"},
		{"PATCH", "/v1/platform/organizations/o"},
		{"POST", "/v1/platform/organizations/o/onboarding-token"},
		{"GET", "/v1/platform/grants"},
		{"POST", "/v1/platform/grants"},
		{"DELETE", "/v1/platform/grants/g"},
		{"GET", "/v1/platform/admins"},
		{"POST", "/v1/platform/admins"},
	}
	for _, role := range []string{"admin", "operator", "viewer"} {
		ordinary := principalFor(state.User{Role: role}, "personal_token", "t")
		platform := ordinary
		platform.Platform = true
		for _, route := range routes {
			request := httptest.NewRequest(route.method, route.path, nil)
			if authorized(ordinary, request) {
				t.Errorf("%s without the platform flag reached %s %s", role, route.method, route.path)
			}
			// Even a platform person needs the admin role and permission here.
			if want := role == "admin"; authorized(platform, request) != want {
				t.Errorf("%s with the platform flag on %s %s: want %v", role, route.method, route.path, want)
			}
		}
	}
	scoped := principalFor(state.User{Role: "admin", Scopes: []string{"read"}}, "personal_token", "t")
	scoped.Platform = true
	if authorized(scoped, httptest.NewRequest("POST", "/v1/platform/organizations", nil)) {
		t.Error("a read-scoped token created an organization")
	}
	guest := principal{AuthMethod: "alien_token", Permissions: []string{"alien:tasks"}, Platform: true}
	if authorized(guest, httptest.NewRequest("GET", "/v1/platform/organizations", nil)) {
		t.Error("an external agent reached the platform")
	}
}

func TestRoleMatrixComesFromTheAuthorizer(t *testing.T) {
	rows := map[string]roleRow{}
	for _, row := range roleMatrix() {
		rows[row.ID] = row
	}
	if len(rows) != len(roleCapabilities) {
		t.Fatalf("matrix has %d rows for %d capabilities", len(rows), len(roleCapabilities))
	}
	for id, want := range map[string][3]bool{
		// admin, operator, viewer
		"read":        {true, true, true},
		"run":         {true, true, false},
		"project":     {true, true, false},
		"approve":     {true, true, false},
		"notify_read": {true, true, true},
		"channels":    {true, false, false},
		"settings":    {true, false, false},
		"network":     {true, false, false},
		"users":       {true, false, false},
		"vault":       {true, false, false},
		"export":      {true, false, false},
	} {
		row := rows[id]
		if got := [3]bool{row.Admin, row.Oper, row.Viewer}; got != want {
			t.Errorf("%s: admin/operator/viewer = %v, want %v", id, got, want)
		}
	}
}

func TestIntegrationPlatformTenancy(t *testing.T) {
	server, bootstrap := applicationRoleServer(t)
	suffix := state.ID()[:10]
	create := func(name string, extra map[string]any) (string, string, string) {
		email := strings.ToLower(name) + "-" + suffix + "@example.test"
		body := map[string]any{"name": name + " " + suffix, "slug": strings.ToLower(name) + "-" + suffix, "admin_name": name + " Admin", "admin_email": email}
		for key, value := range extra {
			body[key] = value
		}
		status, created := call(t, server.URL, bootstrap, "POST", "/v1/platform/organizations", body, nil)
		if status != http.StatusCreated {
			t.Fatalf("create %s = %d %#v", name, status, created)
		}
		token, _ := created["token"].(map[string]any)
		organization, _ := created["organization"].(map[string]any)
		if token["token"] == nil || organization["id"] == nil {
			t.Fatalf("create %s returned no token or id: %#v", name, created)
		}
		return organization["id"].(string), token["token"].(string), email
	}
	acme, acmeToken, acmeEmail := create("Acme", nil)
	beta, betaToken, _ := create("Beta", map[string]any{"max_projects": 1})

	// Bad input is refused with a reason, and a slug is unique.
	for name, bad := range map[string]map[string]any{
		"bad slug":    {"name": "X", "slug": "Bad Slug", "admin_name": "A", "admin_email": "a@example.test"},
		"bad email":   {"name": "X", "slug": "x-" + suffix, "admin_name": "A", "admin_email": "nope"},
		"no name":     {"name": " ", "slug": "y-" + suffix, "admin_name": "A", "admin_email": "a@example.test"},
		"bad limit":   {"name": "X", "slug": "z-" + suffix, "admin_name": "A", "admin_email": "a@example.test", "max_users": -1},
		"unknown key": {"name": "X", "slug": "w-" + suffix, "admin_name": "A", "admin_email": "a@example.test", "role": "root"},
	} {
		if status, _ := call(t, server.URL, bootstrap, "POST", "/v1/platform/organizations", bad, nil); status != 400 {
			t.Errorf("%s = %d", name, status)
		}
	}
	if status, _ := call(t, server.URL, bootstrap, "POST", "/v1/platform/organizations", map[string]any{
		"name": "Dup", "slug": "acme-" + suffix, "admin_name": "D", "admin_email": "dup-" + suffix + "@example.test"}, nil); status != 409 {
		t.Errorf("duplicate slug = %d", status)
	}

	// An organization administrator is not a platform administrator.
	if status, _ := call(t, server.URL, acmeToken, "GET", "/v1/platform/organizations", nil, nil); status != 403 {
		t.Fatalf("org admin on platform route = %d", status)
	}
	if status, me := call(t, server.URL, acmeToken, "GET", "/v1/auth/me", nil, nil); status != 200 || me["platform"] != false {
		t.Fatalf("org admin /v1/auth/me = %d platform=%v", status, me["platform"])
	}
	if status, me := call(t, server.URL, bootstrap, "GET", "/v1/auth/me", nil, nil); status != 200 || me["platform"] != true {
		t.Fatalf("bootstrap /v1/auth/me = %d platform=%v", status, me["platform"])
	}
	if status, _ := call(t, server.URL, "", "GET", "/v1/platform/organizations", nil, nil); status != 401 {
		t.Fatalf("anonymous platform route = %d", status)
	}

	// User limit: Acme has one administrator, so a limit of two allows exactly one more.
	if status, _ := call(t, server.URL, bootstrap, "PATCH", "/v1/platform/organizations/"+acme, map[string]any{"max_users": 2}, nil); status != 200 {
		t.Fatalf("set user limit = %d", status)
	}
	user := func(n string) int {
		status, _ := call(t, server.URL, acmeToken, "POST", "/v1/users", map[string]string{"name": n, "email": n + "-" + suffix + "@example.test", "role": "viewer"}, nil)
		return status
	}
	if status := user("first"); status != 201 {
		t.Fatalf("user within limit = %d", status)
	}
	if status := user("second"); status != 409 {
		t.Fatalf("user over limit = %d", status)
	}
	if status, own := call(t, server.URL, acmeToken, "GET", "/v1/organization", nil, nil); status != 200 || own["users"] != float64(2) || own["max_users"] != float64(2) {
		t.Fatalf("own usage = %d %#v", status, own)
	}

	// Project limit.
	if status, _ := call(t, server.URL, betaToken, "POST", "/v1/projects", map[string]string{"title": "Beta one"}, nil); status != 201 {
		t.Fatalf("project within limit = %d", status)
	}
	if status, _ := call(t, server.URL, betaToken, "POST", "/v1/projects", map[string]string{"title": "Beta two"}, nil); status != 409 {
		t.Fatalf("project over limit = %d", status)
	}

	// Sharing a project: the tenant sees a narrow projection and nothing else.
	status, project := call(t, server.URL, bootstrap, "POST", "/v1/projects", map[string]string{"title": "Shared " + suffix, "repository_url": "https://example.test/private-repo"}, nil)
	if status != 201 {
		t.Fatalf("source project = %d %#v", status, project)
	}
	projectID := project["id"].(string)
	grantBody := map[string]any{"project_id": projectID, "source_organization_id": state.BootstrapOrganizationID, "target_organization_id": acme, "note": "pilot"}
	status, grant := call(t, server.URL, bootstrap, "POST", "/v1/platform/grants", grantBody, nil)
	if status != 201 {
		t.Fatalf("grant = %d %#v", status, grant)
	}
	if status, _ = call(t, server.URL, bootstrap, "POST", "/v1/platform/grants", grantBody, nil); status != 409 {
		t.Errorf("duplicate grant = %d", status)
	}
	self := map[string]any{"project_id": projectID, "source_organization_id": acme, "target_organization_id": acme}
	if status, _ = call(t, server.URL, bootstrap, "POST", "/v1/platform/grants", self, nil); status != 400 {
		t.Errorf("grant to the same organization = %d", status)
	}
	missing := map[string]any{"project_id": "nope", "source_organization_id": state.BootstrapOrganizationID, "target_organization_id": acme}
	if status, _ = call(t, server.URL, bootstrap, "POST", "/v1/platform/grants", missing, nil); status != 404 {
		t.Errorf("grant of an unknown project = %d", status)
	}
	wrongOwner := map[string]any{"project_id": projectID, "source_organization_id": beta, "target_organization_id": acme}
	if status, _ = call(t, server.URL, bootstrap, "POST", "/v1/platform/grants", wrongOwner, nil); status != 404 {
		t.Errorf("grant of a project the source does not own = %d", status)
	}

	status, shared := callJSON(t, server.URL, acmeToken, "GET", "/v1/shared-projects", nil)
	items, _ := shared.([]any)
	if status != 200 || len(items) != 1 {
		t.Fatalf("tenant shared list = %d %#v", status, shared)
	}
	encoded, _ := json.Marshal(items[0])
	for _, leaked := range []string{"repository_url", "private-repo", "owner", "logs_url", "organization_id"} {
		if strings.Contains(string(encoded), leaked) {
			t.Errorf("shared projection leaks %q: %s", leaked, encoded)
		}
	}
	if item := items[0].(map[string]any); item["title"] != "Shared "+suffix || item["source_organization_name"] == "" {
		t.Errorf("shared projection = %s", encoded)
	}
	if _, other := callJSON(t, server.URL, betaToken, "GET", "/v1/shared-projects", nil); len(other.([]any)) != 0 {
		t.Errorf("another tenant sees the share: %#v", other)
	}
	// Sharing reads; it never gives access to the source rows.
	if status, _ = call(t, server.URL, acmeToken, "GET", "/v1/projects/"+projectID, nil, nil); status != 404 {
		t.Errorf("tenant read the source project directly = %d", status)
	}
	if _, own := callJSON(t, server.URL, acmeToken, "GET", "/v1/projects", nil); strings.Contains(mustJSONString(own), projectID) {
		t.Errorf("tenant project list contains the shared project")
	}

	// A platform administrator lists a tenant's projects and every grant.
	if status, list := callJSON(t, server.URL, bootstrap, "GET", "/v1/platform/organizations/"+state.BootstrapOrganizationID+"/projects", nil); status != 200 || !strings.Contains(mustJSONString(list), projectID) {
		t.Errorf("platform project list = %d", status)
	}
	if status, list := callJSON(t, server.URL, bootstrap, "GET", "/v1/platform/grants", nil); status != 200 || !strings.Contains(mustJSONString(list), grant["id"].(string)) {
		t.Errorf("platform grants = %d", status)
	}
	if status, _ = call(t, server.URL, bootstrap, "DELETE", "/v1/platform/grants/"+grant["id"].(string), nil, nil); status != 200 {
		t.Fatalf("revoke = %d", status)
	}
	if status, _ = call(t, server.URL, bootstrap, "DELETE", "/v1/platform/grants/"+grant["id"].(string), nil, nil); status != 404 {
		t.Errorf("revoke twice = %d", status)
	}
	if _, after := callJSON(t, server.URL, acmeToken, "GET", "/v1/shared-projects", nil); len(after.([]any)) != 0 {
		t.Errorf("revoked share still visible: %#v", after)
	}

	// Suspending a tenant locks its people out at once; reactivating restores them.
	if status, _ = call(t, server.URL, bootstrap, "PATCH", "/v1/platform/organizations/"+acme, map[string]any{"status": "suspended", "reason": "unpaid"}, nil); status != 200 {
		t.Fatalf("suspend = %d", status)
	}
	if status, _ = call(t, server.URL, acmeToken, "GET", "/v1/projects", nil, nil); status != 401 {
		t.Errorf("suspended tenant request = %d", status)
	}
	if status, _ = call(t, server.URL, bootstrap, "PATCH", "/v1/platform/organizations/"+acme, map[string]any{"status": "active"}, nil); status != 200 {
		t.Fatalf("reactivate = %d", status)
	}
	if status, _ = callJSON(t, server.URL, acmeToken, "GET", "/v1/projects", nil); status != 200 {
		t.Errorf("reactivated tenant request = %d", status)
	}
	if status, _ = call(t, server.URL, bootstrap, "PATCH", "/v1/platform/organizations/"+state.BootstrapOrganizationID, map[string]any{"status": "suspended"}, nil); status != 409 {
		t.Errorf("suspending your own organization = %d", status)
	}
	if status, _ = call(t, server.URL, bootstrap, "PATCH", "/v1/platform/organizations/"+acme, map[string]any{}, nil); status != 400 {
		t.Errorf("empty update = %d", status)
	}

	// A lost first token can be replaced, but only for an active administrator.
	if status, issued := call(t, server.URL, bootstrap, "POST", "/v1/platform/organizations/"+acme+"/onboarding-token", map[string]string{"email": acmeEmail}, nil); status != 201 || issued["token"] == nil {
		t.Errorf("onboarding token = %d", status)
	}
	if status, _ = call(t, server.URL, bootstrap, "POST", "/v1/platform/organizations/"+acme+"/onboarding-token", map[string]string{"email": "first-" + suffix + "@example.test"}, nil); status != 404 {
		t.Errorf("onboarding token for a viewer = %d", status)
	}

	// Promoting a person to the platform level is explicit, and the last one stays.
	if status, _ = call(t, server.URL, bootstrap, "POST", "/v1/platform/admins", map[string]string{"email": "nobody-" + suffix + "@example.test"}, nil); status != 404 {
		t.Errorf("promote an unknown user = %d", status)
	}
	status, admin := call(t, server.URL, bootstrap, "POST", "/v1/platform/admins", map[string]string{"email": acmeEmail}, nil)
	if status != 201 {
		t.Fatalf("promote = %d %#v", status, admin)
	}
	if status, _ = callJSON(t, server.URL, acmeToken, "GET", "/v1/platform/organizations", nil); status != 200 {
		t.Errorf("promoted administrator on platform route = %d", status)
	}
	if status, me := call(t, server.URL, acmeToken, "GET", "/v1/auth/me", nil, nil); status != 200 || me["platform"] != true {
		t.Errorf("promoted /v1/auth/me platform = %v", me["platform"])
	}
	if status, _ = call(t, server.URL, acmeToken, "DELETE", "/v1/platform/admins/"+admin["user_id"].(string), nil, nil); status != 409 {
		t.Errorf("revoking the last platform administrator = %d", status)
	}
	if status, _ = callJSON(t, server.URL, betaToken, "GET", "/v1/platform/organizations", nil); status != 403 {
		t.Errorf("unpromoted administrator on platform route = %d", status)
	}
}

func mustJSONString(v any) string {
	encoded, _ := json.Marshal(v)
	return string(encoded)
}

// applicationRoleServer runs the API as the restricted `jarvis` database role,
// the way production does. Connecting as the superuser would bypass row-level
// security and make every tenant-isolation assertion meaningless.
func applicationRoleServer(t *testing.T, configure ...func(*Server)) (*httptest.Server, string) {
	t.Helper()
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}
	if err := state.Migrate(t.Context(), databaseURL); err != nil {
		t.Fatal(err)
	}
	admin, err := state.Open(t.Context(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	if _, err = admin.Pool.Exec(t.Context(), `GRANT USAGE ON SCHEMA public TO jarvis; GRANT SELECT,INSERT,UPDATE ON ALL TABLES IN SCHEMA public TO jarvis; GRANT USAGE,SELECT ON ALL SEQUENCES IN SCHEMA public TO jarvis; REVOKE UPDATE,DELETE,TRUNCATE ON events FROM jarvis; GRANT EXECUTE ON FUNCTION jarvis_authenticate_alien(bytea),jarvis_authenticate_token(bytea),jarvis_device_identity(text),jarvis_enrollment_identity(text),jarvis_has_run_capacity(text,text),jarvis_platform_counts(),jarvis_platform_project_grants(),jarvis_shared_projects(text),jarvis_record_auth_failure(bytea,text,text,text,text,text,text),jarvis_honeytoken_identity(bytea),jarvis_auth_failures(text,integer,integer),jarvis_auth_failure_bursts(text),jarvis_unattributed_auth_failures(integer),jarvis_prune_auth_failures(integer) TO jarvis; GRANT DELETE ON protected_assets,honeytokens,threat_hypotheses TO jarvis`); err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	parsed.User = url.UserPassword("jarvis", os.Getenv("RORI_DB_PASSWORD"))
	app, err := state.Open(t.Context(), parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	token := "platform-integration-token-long-enough-1"
	control := &Server{Store: app, Token: token}
	for _, f := range configure {
		f(control)
	}
	server := httptest.NewServer(control.Handler())
	t.Cleanup(func() {
		server.Close()
		app.Close()
	})
	return server, token
}
