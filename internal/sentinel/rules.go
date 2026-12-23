package sentinel

import (
	"context"
	"fmt"
	"time"

	"github.com/OlegGitH/Rori/internal/state"
)

// Evaluate turns sentinel facts into findings. Every finding has a
// fingerprint that identifies one occurrence, so repeated scans never
// duplicate it.
func Evaluate(facts state.SentinelFacts, now time.Time) []state.FindingInput {
	var findings []state.FindingInput
	add := func(kind, rule, severity, title string, row state.SignalRow) {
		findings = append(findings, state.FindingInput{Kind: kind, Rule: rule, Severity: severity, Title: title, Detail: row.Detail,
			SubjectType: row.SubjectType, SubjectID: row.SubjectID, RunID: row.RunID,
			Evidence: map[string]any{"count": row.Count, "amount": row.Amount, "observed_at": row.At}, Fingerprint: rule + ":" + row.Key})
	}
	for _, row := range facts.DeniedApprovals {
		add("threat", "denied-action", "medium", "An agent requested an action the operator denied", row)
	}
	for _, row := range facts.DevicePolicy {
		add("threat", "device-policy-violation", "high", "A computer refused an agent action outside its policy", row)
	}
	for _, row := range facts.RateLimited {
		add("threat", "rate-limit-abuse", "medium", fmt.Sprintf("A client was rate-limited %d times in 24 hours", row.Count), row)
	}
	for _, row := range facts.BudgetBreaches {
		add("threat", "budget-exhausted", "medium", "A spending limit was fully used", row)
	}
	for _, row := range facts.StaleDevices {
		add("threat", "stale-device", "low", "An active computer has not reported for over 24 hours", row)
	}
	for _, row := range facts.Exhaustions {
		add("threat", "provider-exhausted", "low", "A run paused because every model route was out of quota", row)
	}
	for _, row := range facts.RunawayRuns {
		add("swarm", "runaway-delegation", "medium", fmt.Sprintf("A run created %d jobs (limit %d)", row.Count, facts.MaxJobs), row)
	}
	for _, row := range facts.RepeatedCalls {
		add("swarm", "tool-call-loop", "medium", fmt.Sprintf("A job repeated the same tool call %d times", row.Count), row)
	}
	for _, row := range facts.RetryStorms {
		add("swarm", "retry-storm", "high", fmt.Sprintf("A model route failed %d times in an hour", row.Count), row)
	}
	for _, row := range facts.CostSpikes {
		add("swarm", "cost-spike", "medium", "A run cost more than five times the weekly median", row)
	}
	for _, row := range facts.RejectChains {
		add("swarm", "reject-chain", "low", fmt.Sprintf("The critic rejected %d jobs in one run", row.Count), row)
	}
	if facts.ActiveRuns >= 8 {
		hour := now.UTC().Format("2006-01-02T15")
		findings = append(findings, state.FindingInput{Kind: "swarm", Rule: "concurrency-burst", Severity: "medium", Title: fmt.Sprintf("%d runs are active at once", facts.ActiveRuns),
			Detail: "A burst of concurrent runs multiplies spend and provider load.", SubjectType: "organization", Evidence: map[string]any{"active_runs": facts.ActiveRuns}, Fingerprint: "concurrency-burst:" + hour})
	}
	return append(findings, EvaluateSecurity(facts)...)
}

// Repository is what a sentinel scan needs.
type Repository interface {
	SentinelFacts(context.Context) (state.SentinelFacts, error)
	RecordFinding(context.Context, state.FindingInput) (bool, error)
}

// Run performs one scan for the organization bound to ctx and returns how
// many new findings it recorded.
func Run(ctx context.Context, repository Repository, now time.Time) (int, error) {
	facts, err := repository.SentinelFacts(ctx)
	if err != nil {
		return 0, err
	}
	created := 0
	for _, finding := range Evaluate(facts, now) {
		isNew, err := repository.RecordFinding(ctx, finding)
		if err != nil {
			return created, err
		}
		if isNew {
			created++
		}
	}
	return created, nil
}
