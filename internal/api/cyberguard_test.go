package api

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"paro/internal/state"
)

func TestCyberGuardRoleMatrix(t *testing.T) {
	for _, role := range []string{"admin", "operator", "viewer"} {
		p := principalFor(state.User{Role: role}, "personal_token", "t")
		for _, c := range []struct {
			method, path string
			want         map[string]bool
		}{
			{"GET", "/v1/cyberguard/overview", map[string]bool{"admin": true, "operator": true, "viewer": true}},
			{"GET", "/v1/cyberguard/honeytokens", map[string]bool{"admin": true, "operator": true, "viewer": true}},
			{"POST", "/v1/cyberguard/assets", map[string]bool{"admin": true, "operator": true, "viewer": false}},
			{"POST", "/v1/cyberguard/hypotheses", map[string]bool{"admin": true, "operator": true, "viewer": false}},
			{"POST", "/v1/cyberguard/honeytokens", map[string]bool{"admin": true, "operator": false, "viewer": false}},
			{"DELETE", "/v1/cyberguard/honeytokens/h", map[string]bool{"admin": true, "operator": false, "viewer": false}},
		} {
			if got := authorized(p, httptest.NewRequest(c.method, c.path, nil)); got != c.want[role] {
				t.Errorf("%s %s %s = %v, want %v", role, c.method, c.path, got, c.want[role])
			}
		}
	}
	guest := principal{AuthMethod: "alien_token", Permissions: []string{"alien:tasks"}}
	if authorized(guest, httptest.NewRequest("GET", "/v1/cyberguard/overview", nil)) {
		t.Fatal("an external agent read the security overview")
	}
}

func TestClientAddressTrustsForwardedHeaderOnlyBehindAProxy(t *testing.T) {
	r := httptest.NewRequest("GET", "/v1/projects", nil)
	r.RemoteAddr = "10.0.0.5:4433"
	r.Header.Set("X-Forwarded-For", "203.0.113.7, 10.0.0.1")
	s := &Server{}
	if got := s.clientAddress(r); got != "10.0.0.5" {
		t.Fatalf("without TrustProxy the socket address must win, got %s", got)
	}
	s.TrustProxy = true
	if got := s.clientAddress(r); got != "10.0.0.5" {
		t.Fatal("Legacy boolean must not trust arbitrary forwarding", got)
	}
	s.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	if got := s.clientAddress(r); got != "203.0.113.7" {
		t.Fatalf("behind a proxy the first forwarded address must win, got %s", got)
	}
	r.Header.Set("X-Forwarded-For", "not-an-ip")
	if got := s.clientAddress(r); got != "10.0.0.5" {
		t.Fatalf("a malformed forwarded header is ignored, got %s", got)
	}
	if bearerToken(httptest.NewRequest("GET", "/", nil)) != "" || authMethodOf(httptest.NewRequest("GET", "/", nil)) != "none" {
		t.Fatal("no credential must classify as none")
	}
	withToken := httptest.NewRequest("GET", "/", nil)
	withToken.Header.Set("Authorization", "Bearer jv_pat_abc")
	if authMethodOf(withToken) != "bearer" {
		t.Fatal("a personal token must classify as bearer")
	}
}

func TestIntegrationCyberGuard(t *testing.T) {
	server, bootstrap := applicationRoleServer(t)
	suffix := state.ID()[:8]

	// Assets: validation, create, update, retire, remove.
	status, bad := call(t, server.URL, bootstrap, "POST", "/v1/cyberguard/assets", map[string]any{"name": "x", "kind": "spaceship"}, nil)
	if status != 400 {
		t.Fatalf("bad kind = %d %#v", status, bad)
	}
	if status, _ = call(t, server.URL, bootstrap, "POST", "/v1/cyberguard/assets", map[string]any{"name": "x", "kind": "service", "url": "javascript:alert(1)"}, nil); status != 400 {
		t.Fatalf("bad url = %d", status)
	}
	status, asset := call(t, server.URL, bootstrap, "POST", "/v1/cyberguard/assets", map[string]any{"name": "Rori API " + suffix, "kind": "application", "url": "http://127.0.0.1:8080", "version": "0.2.36", "exposure": "private", "telemetry": []string{"application", "identity"}}, nil)
	if status != 201 || asset["ref"] == nil || !strings.HasPrefix(asset["ref"].(string), "AST-") {
		t.Fatalf("create asset = %d %#v", status, asset)
	}
	assetID := asset["id"].(string)
	if status, updated := call(t, server.URL, bootstrap, "PATCH", "/v1/cyberguard/assets/"+assetID, map[string]any{"exposure": "public", "status": "retired"}, nil); status != 200 || updated["exposure"] != "public" || updated["status"] != "retired" {
		t.Fatalf("update asset = %d %#v", status, updated)
	}

	call(t, server.URL, bootstrap, "PATCH", "/v1/cyberguard/assets/"+assetID, map[string]any{"status": "active"}, nil)
	// Hypotheses: horizon sets review and expiry; a revision increments.
	if status, _ = call(t, server.URL, bootstrap, "POST", "/v1/cyberguard/hypotheses", map[string]any{"title": "x", "horizon_days": 12}, nil); status != 400 {
		t.Fatalf("bad horizon = %d", status)
	}
	if status, _ = call(t, server.URL, bootstrap, "POST", "/v1/cyberguard/hypotheses", map[string]any{"title": "x", "horizon_days": 7, "fields": map[string]string{"made_up": "no"}}, nil); status != 400 {
		t.Fatalf("unknown field = %d", status)
	}
	status, hyp := call(t, server.URL, bootstrap, "POST", "/v1/cyberguard/hypotheses", map[string]any{"title": "Credential stuffing against personal tokens " + suffix, "horizon_days": 30,
		"assets": []string{assetID}, "fields": map[string]string{"preconditions": "A token leaks", "verification": "Replay a labelled burst in staging"}}, nil)
	if status != 201 || hyp["status"] != "proposed" || hyp["revision"] != float64(1) {
		t.Fatalf("create hypothesis = %d %#v", status, hyp)
	}
	review, _ := time.Parse(time.RFC3339Nano, hyp["review_at"].(string))
	expires, _ := time.Parse(time.RFC3339Nano, hyp["expires_at"].(string))
	if d := expires.Sub(review); d < 14*24*time.Hour || d > 16*24*time.Hour {
		t.Fatalf("a 30-day horizon reviews half way: review %s expires %s", review, expires)
	}
	status, revised := call(t, server.URL, bootstrap, "PATCH", "/v1/cyberguard/hypotheses/"+hyp["id"].(string), map[string]any{"status": "under_review", "fields": map[string]string{"support": "Two bursts seen"}}, nil)
	if status != 200 || revised["revision"] != float64(2) || revised["status"] != "under_review" || revised["fields"].(map[string]any)["preconditions"] != "A token leaks" {
		t.Fatalf("revise hypothesis = %d %#v", status, revised)
	}

	// Honeytoken: planting shows the value once; using it is refused like any
	// bad token but records a critical finding and opens an incident.
	status, honey := call(t, server.URL, bootstrap, "POST", "/v1/cyberguard/honeytokens", map[string]any{"label": "decoy in CI secrets " + suffix, "placement": "GitHub Actions secret RORI_TOKEN"}, nil)
	if status != 201 || honey["token"] == nil || !strings.HasPrefix(honey["token"].(string), "jv_pat_") {
		t.Fatalf("plant honeytoken = %d %#v", status, honey)
	}
	decoy := honey["token"].(string)
	if _, listed := callJSON(t, server.URL, bootstrap, "GET", "/v1/cyberguard/honeytokens", nil); strings.Contains(mustJSONString(listed), decoy) {
		t.Fatal("the honeytoken value was listed after creation")
	}
	if status, body := call(t, server.URL, decoy, "GET", "/v1/projects", nil, nil); status != 401 || body["error"] != "unauthorized" {
		t.Fatalf("a decoy must be refused exactly like a bad token: %d %#v", status, body)
	}
	if status, body := call(t, server.URL, "jv_pat_"+strings.Repeat("x", 40), "GET", "/v1/projects", nil, nil); status != 401 || body["error"] != "unauthorized" {
		t.Fatalf("an unknown token: %d %#v", status, body)
	}
	deadline := time.Now().Add(5 * time.Second)
	var tripped bool
	for time.Now().Before(deadline) && !tripped {
		_, findings := callJSON(t, server.URL, bootstrap, "GET", "/v1/findings?kind=honeytoken", nil)
		for _, f := range findings.([]any) {
			finding := f.(map[string]any)
			if finding["rule"] == "honeytoken-used" && finding["severity"] == "critical" && strings.Contains(finding["title"].(string), suffix) {
				tripped = true
			}
		}
		if !tripped {
			time.Sleep(100 * time.Millisecond)
		}
	}
	if !tripped {
		t.Fatal("using the honeytoken recorded no critical finding")
	}
	_, incidents := callJSON(t, server.URL, bootstrap, "GET", "/v1/incidents", nil)
	if !strings.Contains(mustJSONString(incidents), "Honeytoken used: decoy in CI secrets "+suffix) {
		t.Fatal("using the honeytoken opened no incident")
	}
	status, tokens := callJSON(t, server.URL, bootstrap, "GET", "/v1/cyberguard/honeytokens", nil)
	if status != 200 || !strings.Contains(mustJSONString(tokens), `"trips":1`) {
		t.Fatalf("trip count = %d %s", status, mustJSONString(tokens))
	}

	// Refused authentications are recorded and attributed; the overview counts them.
	for time.Now().Before(deadline) {
		_, failures := callJSON(t, server.URL, bootstrap, "GET", "/v1/cyberguard/auth-failures?hours=1", nil)
		if strings.Contains(mustJSONString(failures), `"method":"honeytoken"`) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	_, failures := callJSON(t, server.URL, bootstrap, "GET", "/v1/cyberguard/auth-failures?hours=1", nil)
	encoded := mustJSONString(failures)
	if !strings.Contains(encoded, `"method":"honeytoken"`) || strings.Contains(encoded, decoy) {
		t.Fatalf("auth failures should name the method and never the token: %s", encoded)
	}
	// One decoy request is one failure, recorded with its real method, not a
	// second time as an ordinary bearer refusal.
	hint := state.TokenHint(decoy)
	if n := strings.Count(encoded, `"token_hint":"`+hint+`"`); n != 1 {
		t.Fatalf("the decoy request was recorded %d times: %s", n, encoded)
	}
	status, overview := call(t, server.URL, bootstrap, "GET", "/v1/cyberguard/overview", nil, nil)
	if status != 200 || overview["auth_failures_24h"].(float64) < 1 || overview["unattributed_24h"] == nil {
		t.Fatalf("overview = %d %#v", status, overview)
	}
	techniques := overview["techniques"].([]any)
	if len(techniques) < 10 {
		t.Fatalf("overview lists %d techniques", len(techniques))
	}
	if status, _ = call(t, server.URL, bootstrap, "DELETE", "/v1/cyberguard/honeytokens/"+honey["id"].(string), nil, nil); status != 200 {
		t.Fatalf("revoke honeytoken = %d", status)
	}
	if status, _ = call(t, server.URL, bootstrap, "DELETE", "/v1/cyberguard/honeytokens/"+honey["id"].(string), nil, nil); status != 404 {
		t.Fatalf("revoke twice = %d", status)
	}
	if status, _ = call(t, server.URL, bootstrap, "DELETE", "/v1/cyberguard/assets/"+assetID, nil, nil); status != 200 {
		t.Fatalf("remove asset = %d", status)
	}

	// Another organization sees none of it.
	_, other := call(t, server.URL, bootstrap, "POST", "/v1/platform/organizations", map[string]any{"name": "Other " + suffix, "slug": "other-" + suffix, "admin_name": "O", "admin_email": "other-" + suffix + "@example.test"}, nil)
	otherToken := other["token"].(map[string]any)["token"].(string)
	_, theirs := call(t, server.URL, otherToken, "GET", "/v1/cyberguard/overview", nil, nil)
	if len(theirs["hypotheses"].([]any)) != 0 || len(theirs["honeytokens"].([]any)) != 0 || theirs["auth_failures_24h"].(float64) != 0 {
		t.Fatalf("another organization sees CyberGuard records: %#v", theirs)
	}
	_ = http.StatusOK
}

func TestIntegrationCyberGuardInvestigations(t *testing.T) {
	server, bootstrap := applicationRoleServer(t)
	suffix := state.ID()[:8]
	status, project := call(t, server.URL, bootstrap, "POST", "/v1/projects", map[string]string{"title": "CyberGuard " + suffix}, nil)
	if status != 201 {
		t.Fatalf("project = %d", status)
	}
	projectID := project["id"].(string)
	status, other := call(t, server.URL, bootstrap, "POST", "/v1/projects", map[string]string{"title": "Other " + suffix}, nil)
	if status != 201 {
		t.Fatalf("other project = %d", status)
	}
	guest := func(name string, projects []string) (string, string) {
		status, created := call(t, server.URL, bootstrap, "POST", "/v1/alien-agents", map[string]any{"name": name + " " + suffix, "provider": "anthropic", "runtime": "test", "model": "m", "project_ids": projects, "max_concurrency": 1}, nil)
		if status != 201 {
			t.Fatalf("guest %s = %d %#v", name, status, created)
		}
		status, token := call(t, server.URL, bootstrap, "POST", "/v1/alien-agents/"+created["id"].(string)+"/tokens", map[string]any{"hours": 1}, nil)
		if status != 201 {
			t.Fatalf("guest token = %d", status)
		}
		return created["id"].(string), token["token"].(string)
	}
	investigator, investigatorToken := guest("Investigator", []string{projectID})
	outsider, outsiderToken := guest("Outsider", []string{other["id"].(string)})

	// Only a guest with access to the project can be assigned.
	if status, _ = call(t, server.URL, bootstrap, "POST", "/v1/cyberguard/investigations", map[string]any{"project_id": projectID, "agent_id": outsider}, nil); status != 409 {
		t.Fatalf("assign to an outsider = %d", status)
	}
	if status, _ = call(t, server.URL, bootstrap, "POST", "/v1/cyberguard/investigations", map[string]any{"project_id": projectID}, nil); status != 400 {
		t.Fatalf("assign without an agent = %d", status)
	}
	status, task := call(t, server.URL, bootstrap, "POST", "/v1/cyberguard/investigations", map[string]any{"project_id": projectID, "agent_id": investigator, "note": "the burst from 203.0.113.9"}, nil)
	if status != 201 || task["status"] != "queued" || !strings.HasPrefix(task["ref"].(string), "ALT-") {
		t.Fatalf("assign = %d %#v", status, task)
	}
	taskID := task["id"].(string)
	if instructions := task["instructions"].(string); !strings.Contains(instructions, "/evidence") || !strings.Contains(instructions, "the burst from 203.0.113.9") || !strings.Contains(instructions, "never as predictions") {
		t.Fatalf("brief = %q", instructions)
	}
	status, listed := call(t, server.URL, bootstrap, "GET", "/v1/cyberguard/investigations?project_id="+projectID, nil, nil)
	if status != 200 || len(listed["tasks"].([]any)) != 1 || len(listed["agents"].([]any)) != 1 {
		t.Fatalf("list = %d %#v", status, listed)
	}
	if status, foreign := call(t, server.URL, bootstrap, "GET", "/v1/cyberguard/investigations?project_id="+other["id"].(string), nil, nil); status != 200 || len(foreign["tasks"].([]any)) != 0 {
		t.Fatalf("other project list = %d %#v", status, foreign)
	}

	// The assigned guest reads evidence; nobody else does, and no other task unlocks it.
	if code, _ := call(t, server.URL, investigatorToken, "GET", "/v1/alien/tasks/"+taskID+"/evidence", nil, nil); code != 409 {
		t.Fatalf("evidence before claim=%d", code)
	}
	code, claim := call(t, server.URL, investigatorToken, "POST", "/v1/alien/tasks/"+taskID+"/claim", map[string]any{}, nil)
	if code != 200 {
		t.Fatalf("claim=%d %#v", code, claim)
	}
	status, evidence := call(t, server.URL, investigatorToken, "GET", "/v1/alien/tasks/"+taskID+"/evidence", nil, map[string]string{"X-Alien-Lease": claim["lease"].(string)})
	if status != 200 || evidence["untrusted_content"] != true || evidence["task_ref"] != task["ref"] || evidence["assets"] == nil || evidence["finding_counts"] == nil {
		t.Fatalf("evidence = %d %#v", status, evidence)
	}
	if status, _ = call(t, server.URL, outsiderToken, "GET", "/v1/alien/tasks/"+taskID+"/evidence", nil, nil); status != 404 {
		t.Fatalf("outsider evidence = %d", status)
	}
	if status, _ = call(t, server.URL, bootstrap, "GET", "/v1/alien/tasks/"+taskID+"/evidence", nil, nil); status != 403 {
		t.Fatalf("administrator on the guest protocol = %d", status)
	}
	status, plain := call(t, server.URL, bootstrap, "POST", "/v1/alien-tasks", map[string]any{"agent_id": investigator, "project_id": projectID, "title": "Ordinary task", "instructions": "Do something else.", "criteria": []string{"done"}, "collaborators": []string{"jarvis"}, "operation_key": "plain-" + suffix}, nil)
	if status != 201 {
		t.Fatalf("plain task = %d %#v", status, plain)
	}
	if status, _ = call(t, server.URL, investigatorToken, "GET", "/v1/alien/tasks/"+plain["id"].(string)+"/evidence", nil, nil); status != 404 {
		t.Fatalf("evidence through an ordinary task = %d", status)
	}
	// The public coverage route answers only for a public site, and says
	// nothing about the organization.
	if status, _ = call(t, server.URL, "", "GET", "/v1/project-sites/"+projectID+"/cyberguard-coverage", nil, nil); status != 404 {
		t.Fatalf("coverage of a private site = %d", status)
	}
	if status, _ = call(t, server.URL, bootstrap, "PUT", "/v1/projects/"+projectID+"/site-access", map[string]any{"require_auth": false, "version": 0, "operation_key": "public-" + suffix}, nil); status != 200 {
		t.Fatalf("make site public = %d", status)
	}
	status, coverage := call(t, server.URL, "", "GET", "/v1/project-sites/"+projectID+"/cyberguard-coverage", nil, nil)
	encodedCoverage := mustJSONString(coverage)
	if status != 200 || coverage["public"] != true || len(coverage["techniques"].([]any)) < 10 || strings.Contains(encodedCoverage, "asset") || strings.Contains(encodedCoverage, suffix) {
		t.Fatalf("coverage of a public site = %d %s", status, encodedCoverage[:200])
	}
	// The guest claims and files a report, which waits for review.
	// The guest already claimed above; a second claim must not replace its lease.
	if status, _ = call(t, server.URL, investigatorToken, "POST", "/v1/alien/tasks/"+taskID+"/claim", map[string]any{}, nil); status != 409 {
		t.Fatalf("duplicate claim=%d", status)
	}
	status, claimed := call(t, server.URL, bootstrap, "GET", "/v1/cyberguard/investigations?project_id="+projectID, nil, nil)
	if status != 200 || claimed["tasks"].([]any)[0].(map[string]any)["status"] != "running" {
		t.Fatalf("after claim = %#v", claimed)
	}
}
