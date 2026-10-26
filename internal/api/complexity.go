package api

import "strings"

type ModelPolicy struct{ Quick, Standard, Hard string }
type ComplexityDecision struct {
	Tier   string
	Score  int
	Effort string
	Model  string
}

// chooseComplexity is a deterministic, auditable admission policy. It runs
// before the workflow is created so Temporal replay always sees the same model.
func chooseComplexity(message string, hasProject, hasObjective bool, policy ModelPolicy) ComplexityDecision {
	lower := strings.ToLower(message)
	words := len(strings.Fields(message))
	score := words / 4
	if hasProject {
		score += 8
	}
	if hasObjective {
		score += 6
	}
	for _, signal := range []string{"architecture", "production", "security", "migration", "investigate", "research", "multi-agent", "implement", "design", "audit", "strategy", "scientific", "critical", "complete", "full scope"} {
		if strings.Contains(lower, signal) {
			score += 5
		}
	}
	if strings.Count(message, "\n") >= 6 {
		score += 8
	}
	if score > 100 {
		score = 100
	}
	decision := ComplexityDecision{Tier: "quick", Score: score, Effort: "low", Model: policy.Quick}
	if score >= 28 {
		decision = ComplexityDecision{Tier: "standard", Score: score, Effort: "high", Model: policy.Standard}
	}
	if score >= 58 {
		decision = ComplexityDecision{Tier: "hard", Score: score, Effort: "max", Model: policy.Hard}
	}
	return decision
}
