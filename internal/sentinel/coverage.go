package sentinel

import (
	"fmt"

	"paro/internal/state"
)

// EvaluateSecurity turns identity, authority and honeytoken facts into
// findings. These are the rules CyberGuard adds to the sentinel; unlike the
// operational rules, their findings never expire on their own.
func EvaluateSecurity(facts state.SentinelFacts) []state.FindingInput {
	var findings []state.FindingInput
	add := func(kind, rule, severity, title string, row state.SignalRow) {
		findings = append(findings, state.FindingInput{Kind: kind, Rule: rule, Severity: severity, Title: title, Detail: row.Detail,
			SubjectType: row.SubjectType, SubjectID: row.SubjectID, RunID: row.RunID,
			Evidence: map[string]any{"count": row.Count, "observed_at": row.At}, Fingerprint: rule + ":" + row.Key})
	}
	for _, row := range facts.AuthBursts {
		add("identity", "auth-failure-burst", "high", fmt.Sprintf("%d refused authentications from one address in an hour", row.Count), row)
	}
	for _, row := range facts.TokenOrigins {
		add("identity", "token-new-origin", "medium", "A token was used from an address it had never used before", row)
	}
	for _, row := range facts.HoneytokenTrips {
		add("honeytoken", "honeytoken-used", "critical", "A planted decoy credential was used", row)
	}
	for _, row := range facts.AuthorityChanges {
		rule, severity, title := authorityRule(row.SubjectID)
		add("authority", rule, severity, title, row)
	}
	for _, row := range facts.FirewallBursts {
		add("threat", "firewall-burst", "high", fmt.Sprintf("The memory firewall intercepted %d times in one run or source", row.Count), row)
	}
	return findings
}

// authorityRule names the finding for an authority-changing event type.
func authorityRule(eventType string) (rule, severity, title string) {
	switch eventType {
	case "user.updated":
		return "role-elevated", "high", "A member was given the administrator role"
	case "organization.suspended":
		return "organization-suspended", "high", "The organization was suspended"
	case "organization.reactivated":
		return "organization-reactivated", "medium", "The organization was reactivated"
	case "project.shared":
		return "project-shared", "medium", "A project was shared with another organization"
	case "webhook.created":
		return "webhook-added", "medium", "A new outbound webhook was configured"
	case "mcp_server.created", "mcp_server.pinned":
		return "mcp-server-changed", "medium", "An external MCP server was added or its tools were pinned"
	case "settings.updated":
		return "protection-weakened", "high", "The memory firewall or egress enforcement was turned off"
	case "user_token.created":
		return "admin-token-issued", "medium", "A new access token was issued to an administrator"
	}
	return "authority-change", "medium", "An authority-related change was recorded"
}

// Technique is one ATT&CK (or ATLAS) technique and the rules that can see it.
type Technique struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Tactic  string   `json:"tactic"`
	Rules   []string `json:"rules"`
	Covered bool     `json:"covered"`
	Note    string   `json:"note,omitempty"`
}

// Coverage maps the techniques relevant to an agent control plane to the
// rules that detect them. Techniques with no rule are listed on purpose:
// the page must say what it cannot see.
func Coverage() []Technique {
	techniques := []Technique{
		{ID: "T1110", Name: "Brute force", Tactic: "Credential access", Rules: []string{"auth-failure-burst", "rate-limit-abuse"}},
		{ID: "T1078", Name: "Valid accounts", Tactic: "Initial access", Rules: []string{"token-new-origin", "admin-token-issued"}},
		{ID: "T1552", Name: "Unsecured credentials", Tactic: "Credential access", Rules: []string{"private-key", "aws-access-key", "provider-api-key", "bearer-token", "honeytoken-used"}},
		{ID: "T1098", Name: "Account manipulation", Tactic: "Persistence", Rules: []string{"role-elevated", "organization-suspended", "organization-reactivated"}},
		{ID: "T1562", Name: "Impair defenses", Tactic: "Defense evasion", Rules: []string{"protection-weakened"}},
		{ID: "T1195", Name: "Supply chain compromise", Tactic: "Initial access", Rules: []string{"osv-advisory", "mcp-schema-drift", "mcp-server-changed"}},
		{ID: "T1199", Name: "Trusted relationship", Tactic: "Initial access", Rules: []string{"mcp-tool-description-injection", "alien-report-injection", "project-shared"}},
		{ID: "T1567", Name: "Exfiltration over web service", Tactic: "Exfiltration", Rules: []string{"egress-blocked", "exfiltration", "webhook-added"}},
		{ID: "T1059", Name: "Command and scripting interpreter", Tactic: "Execution", Rules: []string{"device-policy-violation", "denied-action"}},
		{ID: "AML.T0051", Name: "LLM prompt injection", Tactic: "Initial access (ATLAS)", Rules: []string{"override-instructions", "chat-template-tokens", "tool-coercion", "firewall-burst"}},
		{ID: "AML.T0054", Name: "LLM jailbreak", Tactic: "Defense evasion (ATLAS)", Rules: []string{"role-hijack"}},
		{ID: "T1190", Name: "Exploit public-facing application", Tactic: "Initial access", Note: "Needs reverse-proxy or WAF telemetry; nothing is enrolled yet"},
		{ID: "T1566", Name: "Phishing", Tactic: "Initial access", Note: "Needs identity-provider sign-in telemetry (WorkOS events)"},
		{ID: "T1021", Name: "Remote services", Tactic: "Lateral movement", Note: "Needs endpoint telemetry from an enrolled computer"},
		{ID: "T1565", Name: "Data manipulation", Tactic: "Impact", Note: "Needs a signed audit chain; events are append-only but not signed"},
		{ID: "T1486", Name: "Data encrypted for impact", Tactic: "Impact", Note: "Needs endpoint or backup telemetry"},
	}
	for i := range techniques {
		techniques[i].Covered = len(techniques[i].Rules) > 0
		if techniques[i].Rules == nil {
			techniques[i].Rules = []string{}
		}
	}
	return techniques
}
