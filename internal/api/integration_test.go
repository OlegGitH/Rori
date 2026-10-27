package api

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"paro/internal/device"
	"paro/internal/state"
	"paro/internal/vault"
)

func integrationServer(t *testing.T, configure ...func(*Server)) (*httptest.Server, string) {
	t.Helper()
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}
	if err := state.Migrate(context.Background(), databaseURL); err != nil {
		t.Fatal(err)
	}
	store, err := state.Open(context.Background(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	token := "integration-token-with-at-least-thirty-two-bytes"
	secretVault, err := vault.New(bytes.Repeat([]byte{0x42}, 32))
	if err != nil {
		t.Fatal(err)
	}
	application := &Server{Store: store, Token: token, Model: "mock", Vault: secretVault}
	for _, option := range configure {
		option(application)
	}
	server := httptest.NewServer(application.Handler())
	t.Cleanup(func() {
		server.Close()
		store.Close()
	})
	return server, token
}

func TestIntegrationCredentialVaultNeverReturnsSecrets(t *testing.T) {
	server, token := integrationServer(t)
	secret := "sk-integration-secret-1234"
	status, created := call(t, server.URL, token, http.MethodPost, "/v1/vault/credentials", map[string]string{
		"provider": "custom", "label": "Integration " + state.ID(), "base_url": "https://provider.example/v1", "secret": secret,
	}, nil)
	if status != http.StatusCreated {
		t.Fatalf("create credential = %d %#v", status, created)
	}
	encoded, err := json.Marshal(created)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(encoded, []byte(secret)) || created["ciphertext"] != nil || created["nonce"] != nil {
		t.Fatalf("credential response exposed secret material: %s", encoded)
	}
	if created["last_four"] != "1234" || created["status"] != "active" {
		t.Fatalf("credential metadata = %#v", created)
	}

	id := created["id"].(string)
	rotatedSecret := "sk-rotated-integration-9876"
	status, rotated := call(t, server.URL, token, http.MethodPost, "/v1/vault/credentials/"+id+"/rotate", map[string]string{
		"secret": rotatedSecret, "base_url": "https://provider.example/v2",
	}, nil)
	if status != http.StatusOK || rotated["last_four"] != "9876" {
		t.Fatalf("rotate credential = %d %#v", status, rotated)
	}
	status, revoked := call(t, server.URL, token, http.MethodDelete, "/v1/vault/credentials/"+id, nil, nil)
	if status != http.StatusOK || revoked["status"] != "revoked" {
		t.Fatalf("revoke credential = %d %#v", status, revoked)
	}
}

func call(t *testing.T, server, token, method, path string, body any, headers map[string]string) (int, map[string]any) {
	t.Helper()
	var encoded []byte
	if body != nil {
		var err error
		encoded, err = json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
	}
	req, err := http.NewRequest(method, server+path, bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	result := map[string]any{}
	if err = json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, result
}

func callJSON(t *testing.T, server, token, method, path string, body any) (int, any) {
	t.Helper()
	var encoded []byte
	if body != nil {
		var err error
		encoded, err = json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
	}
	req, err := http.NewRequest(method, server+path, bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNoContent {
		return response.StatusCode, nil
	}
	var result any
	if err = json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, result
}

func TestIntegrationReadSurfacesAndOrganizationTokenLifecycle(t *testing.T) {
	server, bootstrap := integrationServer(t)

	for _, path := range []string{"/v1/users", "/v1/organizations", "/v1/vault/credentials"} {
		status, payload := callJSON(t, server.URL, bootstrap, http.MethodGet, path, nil)
		if status != http.StatusOK {
			t.Fatalf("GET %s = %d %#v", path, status, payload)
		}
	}

	expires := time.Now().UTC().Add(time.Hour).Format(time.RFC3339)
	tokenPath := "/v1/organizations/" + state.BootstrapOrganizationID + "/tokens"
	status, payload := callJSON(t, server.URL, bootstrap, http.MethodPost, tokenPath, map[string]any{
		"name": "quality gate service", "type": "service", "scopes": []string{"read"}, "expires_at": expires,
	})
	issued, ok := payload.(map[string]any)
	if status != http.StatusCreated || !ok || issued["token"] == "" || issued["id"] == "" {
		t.Fatalf("issue organization token = %d %#v", status, payload)
	}
	serviceToken := issued["token"].(string)
	status, payload = callJSON(t, server.URL, serviceToken, http.MethodGet, "/v1/auth/me", nil)
	if status != http.StatusOK || payload.(map[string]any)["organization_id"] != state.BootstrapOrganizationID {
		t.Fatalf("service token authentication = %d %#v", status, payload)
	}
	status, payload = callJSON(t, server.URL, bootstrap, http.MethodGet, tokenPath, nil)
	if status != http.StatusOK || len(payload.([]any)) == 0 {
		t.Fatalf("list organization tokens = %d %#v", status, payload)
	}
	status, _ = callJSON(t, server.URL, bootstrap, http.MethodDelete, tokenPath+"/"+issued["id"].(string), nil)
	if status != http.StatusNoContent {
		t.Fatalf("revoke organization token = %d", status)
	}
	status, _ = callJSON(t, server.URL, serviceToken, http.MethodGet, "/v1/auth/me", nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("revoked service token status = %d", status)
	}

	status, project := call(t, server.URL, bootstrap, http.MethodPost, "/v1/projects", map[string]any{"title": "Coverage project " + state.ID()}, nil)
	if status != http.StatusCreated {
		t.Fatalf("create usage project = %d %#v", status, project)
	}
	status, payload = callJSON(t, server.URL, bootstrap, http.MethodGet, "/v1/projects/"+project["id"].(string)+"/usage", nil)
	if status != http.StatusOK || payload.(map[string]any)["orchestration"] == nil {
		t.Fatalf("project usage = %d %#v", status, payload)
	}

	status, eventsPayload := callJSON(t, server.URL, bootstrap, http.MethodGet, "/v1/radar/events?limit=3", nil)
	events, ok := eventsPayload.([]any)
	if status != http.StatusOK || !ok || len(events) == 0 {
		t.Fatalf("radar events = %d %#v", status, eventsPayload)
	}
	eventID := events[0].(map[string]any)["id"].(string)
	status, forecastsPayload := callJSON(t, server.URL, bootstrap, http.MethodGet, "/v1/radar/forecasts?limit=3", nil)
	forecasts, ok := forecastsPayload.([]any)
	if status != http.StatusOK || !ok || len(forecasts) == 0 {
		t.Fatalf("radar forecasts = %d %#v", status, forecastsPayload)
	}
	forecastID := forecasts[0].(map[string]any)["id"].(string)
	for _, path := range []string{
		"/v1/radar?period=30d",
		"/v1/radar/events/" + eventID,
		"/v1/radar/forecasts/" + forecastID,
		"/v1/radar/forecasts/" + forecastID + "/history",
		"/v1/radar/timeline?query=AI&limit=5",
		"/v1/radar/changes?period=6m",
		"/v1/radar/reports/weekly",
		"/v1/radar/reports/weekly/latest",
		"/v1/radar/topics/agent-security",
	} {
		status, payload = callJSON(t, server.URL, bootstrap, http.MethodGet, path, nil)
		if status != http.StatusOK || payload == nil {
			t.Fatalf("GET %s = %d %#v", path, status, payload)
		}
	}
	status, _ = callJSON(t, server.URL, bootstrap, http.MethodGet, "/v1/radar/events?limit=101", nil)
	if status != http.StatusBadRequest {
		t.Fatalf("invalid radar page status = %d", status)
	}
}

func signedCall(t *testing.T, server, deviceID string, private ed25519.PrivateKey, method, path string, body any) (int, []byte) {
	t.Helper()
	var encoded []byte
	if body != nil {
		var err error
		encoded, err = json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
	}
	req, err := http.NewRequest(method, server+path, bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if err = device.SignRequest(req, encoded, deviceID, private, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	data := new(bytes.Buffer)
	if _, err = data.ReadFrom(response.Body); err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, data.Bytes()
}

func TestIntegrationAuthSubmissionAndConflict(t *testing.T) {
	server, token := integrationServer(t)
	status, _ := call(t, server.URL, "", http.MethodGet, "/v1/sessions", nil, nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d", status)
	}
	status, session := call(t, server.URL, token, http.MethodPost, "/v1/sessions", map[string]string{"title": "API integration"}, nil)
	if status != http.StatusCreated {
		t.Fatalf("create session status = %d: %#v", status, session)
	}
	body := map[string]string{"session_id": session["id"].(string), "message": "hello"}
	headers := map[string]string{"Idempotency-Key": state.ID()}
	status, first := call(t, server.URL, token, http.MethodPost, "/v1/runs", body, headers)
	if status != http.StatusAccepted {
		t.Fatalf("submit status = %d: %#v", status, first)
	}
	status, second := call(t, server.URL, token, http.MethodPost, "/v1/runs", body, headers)
	if status != http.StatusAccepted || second["id"] != first["id"] {
		t.Fatalf("idempotent retry = %d %#v", status, second)
	}
	body["message"] = "different"
	status, _ = call(t, server.URL, token, http.MethodPost, "/v1/runs", body, headers)
	if status != http.StatusConflict {
		t.Fatalf("idempotency mismatch status = %d", status)
	}
	body["message"] = "another active run"
	status, conflict := call(t, server.URL, token, http.MethodPost, "/v1/runs", body, map[string]string{"Idempotency-Key": state.ID()})
	if status != http.StatusConflict || conflict["active_run_id"] != first["id"] {
		t.Fatalf("active run conflict = %d %#v", status, conflict)
	}
}

func TestIntegrationControlPlaneSnapshotUsesFixedProjection(t *testing.T) {
	server, token := integrationServer(t)
	status, snapshot := call(t, server.URL, token, http.MethodGet, "/v1/control-plane/snapshot", nil, nil)
	if status != http.StatusOK {
		t.Fatalf("snapshot status = %d: %#v", status, snapshot)
	}
	for _, key := range []string{
		"projects", "objectives", "runs", "jobs", "decisions", "approvals", "sessions",
		"results", "evidence", "artifacts", "devices", "device_jobs", "device_receipts", "events", "project_usage",
	} {
		if _, ok := snapshot[key].([]any); !ok {
			t.Errorf("snapshot field %q is missing or not an array: %#v", key, snapshot[key])
		}
	}
}

func TestIntegrationTypedProjectAndObjectiveRoutesRemainCompatible(t *testing.T) {
	server, token := integrationServer(t)
	status, project := call(t, server.URL, token, http.MethodPost, "/v1/projects", map[string]any{
		"title": "Typed repository project", "description": "Initial", "project_type": "software_delivery",
	}, nil)
	if status != http.StatusCreated || project["title"] != "Typed repository project" {
		t.Fatalf("project create = %d %#v", status, project)
	}
	projectID := project["id"].(string)
	status, project = call(t, server.URL, token, http.MethodPatch, "/v1/projects/"+projectID, map[string]any{
		"development_status": "testing", "deployment_status": "online", "version": "0.2.0",
	}, nil)
	if status != http.StatusOK || project["development_status"] != "testing" || project["version"] != "0.2.0" {
		t.Fatalf("project update = %d %#v", status, project)
	}
	status, objective := call(t, server.URL, token, http.MethodPost, "/v1/objectives", map[string]any{
		"title": "Typed objective", "project_id": projectID,
	}, nil)
	if status != http.StatusCreated || objective["project_id"] != projectID {
		t.Fatalf("objective create = %d %#v", status, objective)
	}
	status, objective = call(t, server.URL, token, http.MethodPatch, "/v1/objectives/"+objective["id"].(string), map[string]any{"status": "completed"}, nil)
	if status != http.StatusOK || objective["status"] != "completed" {
		t.Fatalf("objective update = %d %#v", status, objective)
	}
	status, response := call(t, server.URL, token, http.MethodPost, "/v1/projects", map[string]any{
		"title": "Invalid project", "project_id": projectID,
	}, nil)
	if status != http.StatusBadRequest || response["error"] == nil {
		t.Fatalf("unknown project field = %d %#v", status, response)
	}
}

func TestIntegrationDecisionRequiresAuthenticatedUserRoute(t *testing.T) {
	server, token := integrationServer(t)
	proposal := map[string]any{
		"title": "Database", "recommendation": "PostgreSQL", "rationale": "Transactions",
		"project_id": "", "result_ids": []string{}, "evidence_ids": []string{}, "supersedes_id": "",
	}
	status, decision := call(t, server.URL, token, http.MethodPost, "/v1/decisions", proposal, nil)
	if status != http.StatusCreated || decision["status"] != "proposed" {
		t.Fatalf("proposal = %d %#v", status, decision)
	}
	path := "/v1/decisions/" + decision["id"].(string) + "/accept"
	status, _ = call(t, server.URL, "", http.MethodPost, path, nil, nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("unauthenticated acceptance status = %d", status)
	}
	status, accepted := call(t, server.URL, token, http.MethodPost, path, nil, nil)
	if status != http.StatusOK || accepted["status"] != "accepted" {
		t.Fatalf("accepted = %d %#v", status, accepted)
	}
}

func TestIntegrationPerUserTokensAndRoles(t *testing.T) {
	server, bootstrap := integrationServer(t)
	suffix := state.ID()
	status, viewer := call(t, server.URL, bootstrap, http.MethodPost, "/v1/users", map[string]string{
		"name": "Read Only", "email": "viewer-" + suffix + "@example.test", "role": "viewer",
	}, nil)
	if status != http.StatusCreated || viewer["role"] != "viewer" {
		t.Fatalf("create viewer = %d %#v", status, viewer)
	}
	status, issued := call(t, server.URL, bootstrap, http.MethodPost, "/v1/users/"+viewer["id"].(string)+"/tokens", map[string]string{
		"name": "integration browser",
	}, nil)
	personal, _ := issued["token"].(string)
	if status != http.StatusCreated || len(personal) < 32 {
		t.Fatalf("issue token = %d %#v", status, issued)
	}
	status, me := call(t, server.URL, personal, http.MethodGet, "/v1/auth/me", nil, nil)
	if status != http.StatusOK || me["id"] != viewer["id"] || me["role"] != "viewer" {
		t.Fatalf("personal authentication = %d %#v", status, me)
	}
	status, _ = call(t, server.URL, personal, http.MethodPost, "/v1/sessions", map[string]string{"title": "forbidden"}, nil)
	if status != http.StatusForbidden {
		t.Fatalf("viewer mutation status = %d", status)
	}
	status, _ = call(t, server.URL, personal, http.MethodGet, "/v1/vault/credentials", nil, nil)
	if status != http.StatusForbidden {
		t.Fatalf("viewer vault status = %d", status)
	}
	status, updated := call(t, server.URL, bootstrap, http.MethodPatch, "/v1/users/"+viewer["id"].(string), map[string]string{"status": "suspended"}, nil)
	if status != http.StatusOK || updated["status"] != "suspended" {
		t.Fatalf("suspend user = %d %#v", status, updated)
	}
	status, _ = call(t, server.URL, personal, http.MethodGet, "/v1/auth/me", nil, nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("suspended token status = %d", status)
	}
}

func TestIntegrationSingleUseDeviceEnrollment(t *testing.T) {
	server, admin := integrationServer(t)
	status, enrollment := call(t, server.URL, admin, http.MethodPost, "/v1/device-enrollments", map[string]any{
		"name": "Integration computer", "capabilities": []string{"system.info", "workspace.list", "command.run"},
		"workspace": "~/Projects", "server_url": server.URL, "temporal_address": "temporal:7233",
		"temporal_namespace": "jarvis", "expires_minutes": 15,
	}, nil)
	code, _ := enrollment["code"].(string)
	if status != http.StatusCreated || code == "" || enrollment["status"] != "pending" {
		t.Fatalf("create enrollment = %d %#v", status, enrollment)
	}
	public, private, err := device.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	body := map[string]string{
		"enrollment_id": enrollment["id"].(string), "code": code, "hostname": "integration-host",
		"platform": "linux/amd64", "version": device.Version, "public_key": base64.RawStdEncoding.EncodeToString(public),
	}
	status, registered := call(t, server.URL, "", http.MethodPost, "/v1/device/enroll", body, nil)
	if status != http.StatusCreated || registered["status"] != "pending" || registered["owner_id"] != "owner" {
		t.Fatalf("consume enrollment = %d %#v", status, registered)
	}
	status, _ = call(t, server.URL, "", http.MethodPost, "/v1/device/enroll", body, nil)
	if status != http.StatusNotFound {
		t.Fatalf("reused enrollment status = %d", status)
	}
	status, activated := call(t, server.URL, admin, http.MethodPatch, "/v1/devices/"+registered["id"].(string), map[string]string{"status": "active"}, nil)
	if status != http.StatusOK || activated["status"] != "active" {
		t.Fatalf("activate device = %d %#v", status, activated)
	}

	deviceID := registered["id"].(string)
	status, job := call(t, server.URL, admin, http.MethodPost, "/v1/device-jobs", map[string]any{
		"device_id": deviceID, "action": "system.info", "input": map[string]any{}, "timeout_seconds": 30,
	}, map[string]string{"Idempotency-Key": state.ID()})
	if status != http.StatusAccepted {
		t.Fatalf("submit device job = %d %#v", status, job)
	}
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	store, err := state.Open(context.Background(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if _, err = store.PrepareDeviceJob(context.Background(), job["id"].(string)); err != nil {
		t.Fatal(err)
	}

	status, claimedBody := signedCall(t, server.URL, deviceID, private, http.MethodGet, "/v1/device/jobs/next", nil)
	var spec device.JobSpec
	if status != http.StatusOK || json.Unmarshal(claimedBody, &spec) != nil || spec.JobID != job["id"] {
		t.Fatalf("claim device job = %d %s", status, claimedBody)
	}
	status, _ = signedCall(t, server.URL, deviceID, private, http.MethodPost, "/v1/device/jobs/"+spec.JobID+"/started", map[string]string{"job_id": spec.JobID})
	if status != http.StatusOK {
		t.Fatalf("start device job = %d", status)
	}
	executor := &device.Executor{DeviceID: deviceID, Workspace: t.TempDir(), PrivateKey: private}
	receipt, err := executor.Execute(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	status, receiptBody := signedCall(t, server.URL, deviceID, private, http.MethodPost, "/v1/device/jobs/"+spec.JobID+"/receipt", receipt)
	if status != http.StatusOK {
		t.Fatalf("submit receipt = %d %s", status, receiptBody)
	}
	status, completed := call(t, server.URL, admin, http.MethodGet, "/v1/device-jobs/"+spec.JobID, nil, nil)
	if status != http.StatusOK || completed["status"] != "completed" || completed["receipt_id"] == nil {
		t.Fatalf("completed device job = %d %#v", status, completed)
	}

	command := map[string]any{
		"device_id": deviceID, "action": "command.run", "input": map[string]any{"argv": []string{"git", "status", "--short"}}, "timeout_seconds": 30,
	}
	commandKey := state.ID()
	commandHeaders := map[string]string{"Idempotency-Key": commandKey}
	status, approval := call(t, server.URL, admin, http.MethodPost, "/v1/device-jobs", command, commandHeaders)
	if status != http.StatusAccepted || approval["status"] != "pending" || approval["proposal_hash"] == "" || approval["device_job_id"] != nil {
		t.Fatalf("request command approval = %d %#v", status, approval)
	}
	status, replayed := call(t, server.URL, admin, http.MethodPost, "/v1/device-jobs", command, commandHeaders)
	if status != http.StatusAccepted || replayed["id"] != approval["id"] {
		t.Fatalf("idempotent command proposal = %d %#v", status, replayed)
	}
	changed := map[string]any{
		"device_id": deviceID, "action": "command.run", "input": map[string]any{"argv": []string{"git", "diff"}}, "timeout_seconds": 30,
	}
	status, _ = call(t, server.URL, admin, http.MethodPost, "/v1/device-jobs", changed, commandHeaders)
	if status != http.StatusConflict {
		t.Fatalf("changed command under same key status = %d", status)
	}
	approvalPath := "/v1/approvals/" + approval["id"].(string) + "/approve"
	status, _ = call(t, server.URL, "", http.MethodPost, approvalPath, nil, nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("unauthenticated approval status = %d", status)
	}
	status, approved := call(t, server.URL, admin, http.MethodPost, approvalPath, nil, nil)
	deviceJobID, _ := approved["device_job_id"].(string)
	if status != http.StatusOK || approved["status"] != "approved" || deviceJobID == "" {
		t.Fatalf("approve command = %d %#v", status, approved)
	}
	status, commandJob := call(t, server.URL, admin, http.MethodGet, "/v1/device-jobs/"+deviceJobID, nil, nil)
	if status != http.StatusOK || commandJob["status"] != "queued" || commandJob["action"] != "command.run" {
		t.Fatalf("approved command job = %d %#v", status, commandJob)
	}
	status, approvedAgain := call(t, server.URL, admin, http.MethodPost, approvalPath, nil, nil)
	if status != http.StatusOK || approvedAgain["device_job_id"] != deviceJobID {
		t.Fatalf("idempotent approval = %d %#v", status, approvedAgain)
	}

	denyHeaders := map[string]string{"Idempotency-Key": state.ID()}
	status, denial := call(t, server.URL, admin, http.MethodPost, "/v1/device-jobs", changed, denyHeaders)
	if status != http.StatusAccepted || denial["status"] != "pending" {
		t.Fatalf("request denied command = %d %#v", status, denial)
	}
	status, denied := call(t, server.URL, admin, http.MethodPost, "/v1/approvals/"+denial["id"].(string)+"/deny", nil, nil)
	if status != http.StatusOK || denied["status"] != "denied" || denied["device_job_id"] != nil {
		t.Fatalf("deny command = %d %#v", status, denied)
	}
}
