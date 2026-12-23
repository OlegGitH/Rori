package sentinel

import (
	"fmt"

	"github.com/OlegGitH/Rori/internal/state"
)

// EvaluateSecurity turns identity and authority facts into
// findings. Unlike the operational rules, their findings never expire on their own.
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
