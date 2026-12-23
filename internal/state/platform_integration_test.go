package state

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/OlegGitH/Rori/internal/egress"
)

func TestIntegrationOperationsPlatform(t *testing.T) {
	s := integrationStore(t)
	ctx := WithOrganization(context.Background(), integrationOrganization(t, s))

	// Egress enforcement needs a rule, and the last rule cannot be removed
	// while enforcement is on.
	settings, err := s.Settings(ctx)
	if err != nil || settings.MaxJobs == 0 || settings.FirewallMode == "" {
		t.Fatalf("defaults %+v %v", settings, err)
	}
	settings.EgressEnforced = true
	if _, err = s.UpdateSettings(ctx, settings); !errors.Is(err, ErrInvalid) && !errors.Is(err, ErrConflict) {
		t.Fatalf("enforcement without rules: %v", err)
	}
	if _, err = s.AddEgressRule(ctx, "*.example.com", "test"); err != nil {
		t.Fatal(err)
	}
	if settings, err = s.UpdateSettings(ctx, settings); err != nil || !settings.EgressEnforced {
		t.Fatalf("enforce %+v %v", settings, err)
	}
	if err = s.RemoveEgressRule(ctx, "*.example.com"); err == nil {
		t.Fatal("removed the last rule while enforced")
	}
	rules, _ := s.EgressRules(ctx)
	if !HostAllowed(rules, "api.example.com") || HostAllowed(rules, "example.org") {
		t.Fatalf("host matching %+v", rules)
	}

	// Findings deduplicate by fingerprint.
	in := FindingInput{Kind: "threat", Rule: "test-rule", Severity: "high", Title: "Test", SubjectType: "role", SubjectID: "research", Fingerprint: "fp-1"}
	created, err := s.RecordFinding(ctx, in)
	if err != nil || !created {
		t.Fatalf("first finding %v %v", created, err)
	}
	if created, err = s.RecordFinding(ctx, in); err != nil || created {
		t.Fatalf("repeat finding %v %v", created, err)
	}
	findings, err := s.Findings(ctx, FindingFilter{Kinds: []string{"threat"}})
	if err != nil || len(findings) != 1 || findings[0].Occurrences != 2 {
		t.Fatalf("findings %+v %v", findings, err)
	}

	// Quarantining a tool disables it; releasing restores the old mode.
	if _, err = s.SetToolPolicy(ctx, "device_read_file", "approval", "", true); err != nil {
		t.Fatal(err)
	}
	incident, err := s.OpenIncident(ctx, "Suspicious reads", "high", "", []string{findings[0].ID})
	if err != nil || len(incident.Findings) != 1 {
		t.Fatalf("incident %+v %v", incident, err)
	}
	quarantine, err := s.Quarantine(ctx, "tool", "device_read_file", "contain", incident.ID)
	if err != nil || !quarantine.Reversible {
		t.Fatalf("quarantine %+v %v", quarantine, err)
	}
	if _, err = s.Quarantine(ctx, "tool", "device_read_file", "again", ""); err == nil {
		t.Fatal("second active quarantine of the same subject")
	}
	policies, _ := s.ToolPolicies(ctx)
	if policies["device_read_file"].Mode != "disabled" {
		t.Fatalf("quarantined tool policy %+v", policies["device_read_file"])
	}
	if _, err = s.ReleaseQuarantine(ctx, quarantine.ID); err != nil {
		t.Fatal(err)
	}
	policies, _ = s.ToolPolicies(ctx)
	if policies["device_read_file"].Mode != "approval" {
		t.Fatalf("released tool policy %+v", policies["device_read_file"])
	}
	if incident, err = s.UpdateIncident(ctx, incident.ID, "resolved", "contained"); err != nil || incident.Status != "resolved" {
		t.Fatalf("resolve %+v %v", incident, err)
	}
	if findings, _ = s.Findings(ctx, FindingFilter{Kinds: []string{"threat"}}); findings[0].Status != "resolved" {
		t.Fatalf("finding after resolve %+v", findings[0])
	}

	// MCP discovery flags schema drift against the pinned contract.
	server, err := s.CreateMCPServer(ctx, "Docs", "https://mcp.example.com/mcp")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.CreateMCPServer(ctx, "Plain", "http://mcp.example.com/mcp"); err == nil {
		t.Fatal("accepted plain HTTP to a remote host")
	}
	tool := DiscoveredTool{Name: "search", Description: "Search docs", InputSchema: json.RawMessage(`{"type":"object"}`)}
	if _, err = s.RecordMCPDiscovery(ctx, server.ID, json.RawMessage(`{}`), []DiscoveredTool{tool}, ""); err != nil {
		t.Fatal(err)
	}
	if err = s.PinMCPTools(ctx, server.ID, []string{"search"}); err != nil {
		t.Fatal(err)
	}
	tool.InputSchema = json.RawMessage(`{"type":"object","properties":{"q":{"type":"string"}}}`)
	drifted, err := s.RecordMCPDiscovery(ctx, server.ID, json.RawMessage(`{}`), []DiscoveredTool{tool}, "")
	if err != nil || len(drifted) != 1 {
		t.Fatalf("drift %v %v", drifted, err)
	}
	if server, err = s.MCPServer(ctx, server.ID); err != nil || server.Tools[0].State != "drifted" {
		t.Fatalf("server %+v %v", server, err)
	}

	// A chaos drill is an active fault until it is aborted.
	if _, err = s.StartDrill(ctx, "route_outage", "openai/gpt-test", "fails over", 500); err == nil {
		t.Fatal("drill longer than two hours")
	}
	drill, err := s.StartDrill(ctx, "route_outage", "openai/gpt-test", "fails over", 5)
	if err != nil {
		t.Fatal(err)
	}
	faults, err := s.ActiveFaults(ctx)
	_, down := FaultFor(faults, "openai/gpt-test")
	_, other := FaultFor(faults, "anthropic/other")
	if err != nil || !down || other {
		t.Fatalf("faults %+v %v", faults, err)
	}
	if drill, err = s.AbortDrill(ctx, drill.ID); err != nil || drill.Status != "aborted" {
		t.Fatalf("abort %+v %v", drill, err)
	}
	if faults, _ = s.ActiveFaults(ctx); len(faults) != 0 {
		t.Fatalf("faults after abort %+v", faults)
	}

	// Red team budgets are capped.
	if _, err = s.CreateRedTeamCampaign(ctx, 50, ""); err == nil {
		t.Fatal("campaign over the budget cap")
	}

	// A webhook starts after existing events and backs off on failure.
	hook, err := s.CreateWebhook(ctx, ID(), "https://hooks.example.com/jarvis", []string{"security.finding"}, []byte("c"), []byte("n"))
	if err != nil {
		t.Fatal(err)
	}
	if pending, _ := s.PendingWebhookEvents(ctx, hook, 10); len(pending) != 0 {
		t.Fatalf("historic events pending %+v", pending)
	}
	if _, err = s.RecordFinding(ctx, FindingInput{Kind: "threat", Rule: "test-rule", Severity: "low", Title: "Second", SubjectType: "role", SubjectID: "critic", Fingerprint: "fp-2"}); err != nil {
		t.Fatal(err)
	}
	pending, err := s.PendingWebhookEvents(ctx, hook, 10)
	if err != nil || len(pending) != 1 {
		t.Fatalf("pending %+v %v", pending, err)
	}
	if err = s.RecordWebhookDelivery(ctx, hook.ID, pending[0].ID, false, "HTTP 500"); err != nil {
		t.Fatal(err)
	}
	hooks, _ := s.Webhooks(ctx)
	if hooks[0].ConsecutiveFailures != 1 || hooks[0].NextAttemptAt == nil || !hooks[0].NextAttemptAt.After(time.Now()) || hooks[0].CursorEventID != hook.CursorEventID {
		t.Fatalf("after failure %+v", hooks[0])
	}
	if err = s.RecordWebhookDelivery(ctx, hook.ID, pending[0].ID, true, "HTTP 204"); err != nil {
		t.Fatal(err)
	}
	if hooks, _ = s.Webhooks(ctx); hooks[0].CursorEventID != pending[0].ID || hooks[0].ConsecutiveFailures != 0 {
		t.Fatalf("after delivery %+v", hooks[0])
	}

	// Read models answer for an empty organization.
	if _, err = s.SentinelFacts(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = s.TrustFacts(ctx); err != nil {
		t.Fatal(err)
	}
	if inventory, err := s.DataInventory(ctx); err != nil || len(inventory) == 0 {
		t.Fatalf("inventory %v", err)
	}
	if _, _, err = s.InteractionGraph(ctx, time.Now().AddDate(0, 0, -30)); err != nil {
		t.Fatal(err)
	}
	if _, err = s.FabricStats(ctx); err != nil {
		t.Fatal(err)
	}
	exported := 0
	if err = s.ExportCategory(ctx, "security_findings", func(json.RawMessage) error { exported++; return nil }); err != nil || exported != 2 {
		t.Fatalf("export %d %v", exported, err)
	}
	if err = s.ExportCategory(ctx, "tool_outputs", func(json.RawMessage) error { return nil }); err != nil {
		t.Fatal(err)
	}
}

// CheckEgress is the single organization egress decision used by the API,
// worker, and HTTP transport guard.
func TestIntegrationCheckEgress(t *testing.T) {
	s := integrationStore(t)
	ctx := WithOrganization(context.Background(), integrationOrganization(t, s))
	if err := s.CheckEgress(ctx, "anything.test"); err != nil {
		t.Fatalf("unenforced egress refused: %v", err)
	}
	if _, err := s.AddEgressRule(ctx, "*.example.com", "test"); err != nil {
		t.Fatal(err)
	}
	settings, err := s.Settings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	settings.EgressEnforced = true
	if _, err = s.UpdateSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	if err = s.CheckEgress(ctx, "api.example.com"); err != nil {
		t.Fatalf("allowed host refused: %v", err)
	}
	err = s.CheckEgress(ctx, "evil.test")
	if !errors.Is(err, ErrConflict) || !errors.Is(err, egress.ErrBlocked) {
		t.Fatalf("refused host err=%v", err)
	}
	_ = s.CheckEgress(ctx, "evil.test")
	findings, err := s.Findings(ctx, FindingFilter{Kinds: []string{"threat"}})
	if err != nil || len(findings) != 1 || findings[0].Rule != "egress-blocked" || findings[0].SubjectID != "evil.test" || findings[0].Occurrences != 2 {
		t.Fatalf("egress findings %+v %v", findings, err)
	}
}
