// Package insight computes the console's derived judgments from saved
// records: authority, trust and risk, red-team verdicts, configuration
// invariants, and what-if simulations. Every number comes with the factors
// that produced it.
package insight

import (
	"math"
	"sort"

	"github.com/OlegGitH/Rori/internal/agents"
	"github.com/OlegGitH/Rori/internal/state"
)

// Factor is one contribution to a score.
type Factor struct {
	Label  string  `json:"label"`
	Points float64 `json:"points"`
}

// IdentityScore is the risk and trust of one agent or computer. Trust is nil
// until there are at least three outcomes to judge.
type IdentityScore struct {
	ID           string   `json:"id"`
	Label        string   `json:"label"`
	Kind         string   `json:"kind"`
	Risk         int      `json:"risk"`
	RiskFactors  []Factor `json:"risk_factors"`
	Trust        *int     `json:"trust"`
	TrustFactors []Factor `json:"trust_factors"`
	Samples      int      `json:"samples"`
}

// Grants are what an identity may currently do.
type Grants struct {
	MemoryRead    bool
	DeviceRead    bool
	DeviceCommand bool
	Delegation    bool
}

const minimumSamples = 3

// Score computes risk from capability and recent signals, and trust from
// outcomes, for one identity.
func Score(id, label, kind string, grants Grants, facts state.IdentityFacts, scoredRole bool) IdentityScore {
	score := IdentityScore{ID: id, Label: label, Kind: kind, RiskFactors: []Factor{}, TrustFactors: []Factor{}, Samples: facts.Total}
	risk := 0.0
	addRisk := func(label string, points float64) {
		if points > 0 {
			score.RiskFactors = append(score.RiskFactors, Factor{Label: label, Points: math.Round(points*10) / 10})
			risk += points
		}
	}
	if grants.Delegation {
		addRisk("Can delegate work to other agents", 10)
	}
	if grants.MemoryRead {
		addRisk("Reads saved jobs and decisions", 5)
	}
	if grants.DeviceRead {
		addRisk("Reads files on registered computers", 15)
	}
	if grants.DeviceCommand {
		addRisk("Can request command execution (approval required)", 30)
	}
	addRisk("Open security findings", math.Min(30, float64(facts.OpenFindings)*8+float64(facts.SevereFindings)*7))
	addRisk("Actions denied by an operator (30 days)", math.Min(20, float64(facts.DeniedActions)*5))
	if facts.Total >= minimumSamples {
		addRisk("Failure rate (30 days)", 20*float64(facts.Failed)/float64(facts.Total))
	}
	score.Risk = int(math.Round(math.Min(100, risk)))

	if facts.Total < minimumSamples {
		return score
	}
	trust := 0.0
	addTrust := func(label string, points float64) {
		if points != 0 {
			score.TrustFactors = append(score.TrustFactors, Factor{Label: label, Points: math.Round(points*10) / 10})
			trust += points
		}
	}
	success := float64(facts.Completed) / float64(facts.Total)
	addTrust("Baseline", 10)
	if scoredRole && facts.Scored > 0 {
		addTrust("Completion rate", 50*success)
		addTrust("Mean critic score", 40*facts.ScoreSum/float64(facts.Scored)/10)
	} else {
		addTrust("Completion rate", 90*success)
	}
	addTrust("Memory firewall detections", -math.Min(20, float64(facts.FirewallHits)*5))
	addTrust("Critic verdicts overturned by a human", -math.Min(15, float64(facts.Overturned)*3))
	addTrust("Actions denied by an operator", -math.Min(10, float64(facts.DeniedActions)*2))
	value := int(math.Round(math.Max(0, math.Min(100, trust))))
	score.Trust = &value
	return score
}

// RoleGrants derives a specialist role's grants from its frozen tools.
func RoleGrants(tools []string) Grants {
	has := map[string]bool{}
	for _, tool := range tools {
		has[tool] = true
	}
	return Grants{
		MemoryRead:    has[agents.ToolSearchJobs] || has[agents.ToolGetJob],
		DeviceRead:    has[agents.ToolDeviceReadFile] || has[agents.ToolDeviceListFiles],
		DeviceCommand: has[agents.ToolDeviceRun],
	}
}

// DeviceGrants derives a computer's grants from its capabilities.
func DeviceGrants(capabilities []string) Grants {
	has := map[string]bool{}
	for _, capability := range capabilities {
		has[capability] = true
	}
	return Grants{DeviceRead: has["workspace.read"] || has["workspace.list"], DeviceCommand: has["command.run"]}
}

// SortScores orders identities by risk, highest first.
func SortScores(scores []IdentityScore) {
	sort.SliceStable(scores, func(i, j int) bool { return scores[i].Risk > scores[j].Risk })
}
