package api

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	cg "paro/internal/cyberguard"
	"paro/internal/state"
	"paro/internal/vault"
	"strings"
	"testing"
	"time"
)

func TestCyberGuardCollectorAuthority(t *testing.T) {
	p := principal{AuthMethod: "collector_token", Role: "admin", Permissions: []string{"admin", "read", "write"}}
	for _, c := range []struct {
		method, path string
		want         bool
	}{{"GET", "/v1/cyberguard/collector/identity", true}, {"POST", "/v1/cyberguard/collector/batches", true}, {"GET", "/v1/cyberguard/collector/enforcement", true}, {"POST", "/v1/cyberguard/collector/receipts", true}, {"GET", "/v1/projects", false}, {"POST", "/v1/cyberguard/responses/x/decision", false}, {"POST", "/v1/cyberguard/collectors", false}, {"GET", "/v1/cyberguard/collector/identity/nested", false}} {
		if got := authorized(p, httptest.NewRequest(c.method, c.path, nil)); got != c.want {
			t.Fatal(c, got)
		}
	}
	for _, method := range []string{"personal_token", "service_token", "bootstrap_token", "alien_token"} {
		p.AuthMethod = method
		if authorized(p, httptest.NewRequest("GET", "/v1/cyberguard/collector/identity", nil)) {
			t.Fatal("noncollector opened protocol", method)
		}
	}
}
func TestCyberGuardHumanApprovalExcludesAutomation(t *testing.T) {
	for _, method := range []string{"service_token", "alien_token", "collector_token"} {
		r := httptest.NewRequest("POST", "/", nil)
		r = r.WithContext(context.WithValue(r.Context(), principalKey{}, principal{Role: "admin", AuthMethod: method}))
		w := httptest.NewRecorder()
		if cyberHuman(w, r) || w.Code != 403 {
			t.Fatal("automation accepted as human", method)
		}
	}
}
func TestIntegrationCyberGuardOperationsAPI(t *testing.T) {
	cipher, _ := vault.New([]byte(strings.Repeat("x", 32)))
	var control *Server
	server, owner := applicationRoleServer(t, func(s *Server) { s.Vault = cipher; control = s })
	status, project := call(t, server.URL, owner, "POST", "/v1/projects", map[string]any{"title": "CyberGuard API fixture"}, nil)
	if status != 201 {
		t.Fatal(status, project)
	}
	projectID := project["id"].(string)
	status, asset := call(t, server.URL, owner, "POST", "/v1/cyberguard/assets", map[string]any{"name": "Gateway fixture", "kind": "application", "url": "http://127.0.0.1:1", "exposure": "private"}, nil)
	if status != 201 {
		t.Fatal(status, asset)
	}
	assetID := asset["id"].(string)
	enroll := func(vendor string) map[string]any {
		t.Helper()
		code, v := call(t, server.URL, owner, "POST", "/v1/cyberguard/collectors", map[string]any{"name": "Fixture " + vendor, "project_id": projectID, "asset_id": assetID, "vendor": vendor}, nil)
		if code != 201 {
			t.Fatal("enroll", code, v)
		}
		return v
	}
	source, gateway, verifier := enroll("application"), enroll("gateway"), enroll("verifier")
	sourceToken, gatewayToken, verifierToken := source["token"].(string), gateway["token"].(string), verifier["token"].(string)
	if code, _ := call(t, server.URL, sourceToken, "GET", "/v1/projects", nil, nil); code != 403 {
		t.Fatal("collector authority expansion", code)
	}
	batch := map[string]any{"operation_key": "fixture", "sequence": 1, "events": []any{map[string]any{"source_id": "one", "kind": "auth.failed", "occurred_at": time.Now().UTC().Format(time.RFC3339Nano), "severity": "medium", "summary": "Isolated synthetic fixture", "synthetic": true}}}
	status, ack := call(t, server.URL, sourceToken, "POST", "/v1/cyberguard/collector/batches", batch, nil)
	if status != 200 {
		t.Fatal("ingest", status, ack)
	}
	status, c := call(t, server.URL, owner, "POST", "/v1/cyberguard/cases", map[string]any{"project_id": projectID, "title": "Fixture", "asset_ids": []string{assetID}, "observation_ids": ack["event_ids"], "operation_key": "api-case-" + projectID}, nil)
	if status != 201 {
		t.Fatal("case", status, c)
	}
	status, p := call(t, server.URL, owner, "POST", "/v1/cyberguard/responses", map[string]any{"project_id": projectID, "case_id": c["id"], "evidence_id": c["evidence_id"], "asset_id": assetID, "action": "block_ip", "address": "192.0.2.10", "duration_seconds": 60, "reason": "Isolated acceptance fixture", "operation_key": "api-response-" + projectID}, nil)
	if status != 201 {
		t.Fatal("proposal", status, p)
	}
	if code, _ := call(t, server.URL, owner, "POST", "/v1/cyberguard/responses/"+p["id"].(string)+"/decision", map[string]any{"action": "approve", "proposal_hash": "changed"}, nil); code != 409 {
		t.Fatal("unbound approval", code)
	}
	exp := time.Now().Add(time.Hour)
	service, e := control.Store.IssueToken(state.WithOrganization(t.Context(), state.BootstrapOrganizationID), "owner", "Shield automation fixture", "service", nil, &exp)
	if e != nil {
		t.Fatal(e)
	}
	if code, _ := call(t, server.URL, service.Token, "POST", "/v1/cyberguard/responses/"+p["id"].(string)+"/decision", map[string]any{"action": "approve", "proposal_hash": p["proposal_hash"]}, nil); code != 403 {
		t.Fatal("service approved protection", code)
	}
	status, _ = call(t, server.URL, owner, "POST", "/v1/cyberguard/responses/"+p["id"].(string)+"/decision", map[string]any{"action": "approve", "proposal_hash": p["proposal_hash"]}, nil)
	if status != 200 {
		t.Fatal("approve", status)
	}
	status, snapshot := call(t, server.URL, gatewayToken, "GET", "/v1/cyberguard/collector/enforcement", nil, nil)
	if status != 200 {
		t.Fatal("enforcement", status, snapshot)
	}
	raw, _ := json.Marshal(snapshot)
	var signed cg.EnforcementSnapshot
	_ = json.Unmarshal(raw, &signed)
	if !signed.Verify(signed.PublicKey) || len(signed.Policies) != 1 {
		t.Fatal("signed enforcement invalid")
	}
	// A new API process resolves the same encrypted key and saved approval.
	second := httptest.NewServer((&Server{Store: control.Store, Vault: cipher, Token: owner}).Handler())
	defer second.Close()
	_, key := call(t, second.URL, owner, "GET", "/v1/cyberguard/signing-key", nil, nil)
	if key["public_key"] != signed.PublicKey {
		t.Fatal("restart changed signing identity")
	}
	report := map[string]any{"proposal_id": p["id"], "proposal_hash": p["proposal_hash"], "operation": "loaded", "observed_at": time.Now().UTC().Format(time.RFC3339Nano), "request_id": "fixture-loaded", "synthetic": true}
	status, receipt := call(t, server.URL, gatewayToken, "POST", "/v1/cyberguard/collector/receipts", report, nil)
	if status != 200 {
		t.Fatal("load receipt", status, receipt)
	}
	raw, _ = json.Marshal(receipt)
	var saved cg.Receipt
	_ = json.Unmarshal(raw, &saved)
	if !cg.VerifyReceipt(saved) {
		t.Fatal("persisted signature invalid")
	}
	report["operation"] = "verify"
	report["request_id"] = "fixture-independent"
	report["client_address"] = "192.0.2.10"
	report["target_origin"] = asset["url"]
	report["response_status"] = 403
	report["outcome"] = "restricted"
	status, _ = call(t, server.URL, verifierToken, "POST", "/v1/cyberguard/collector/receipts", report, nil)
	if status != 200 {
		t.Fatal("verify", status)
	}
}
