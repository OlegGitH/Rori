package state

import (
	"errors"
	"math"
	"testing"
)

func testAlienAgent() AlienAgentInput {
	return AlienAgentInput{Name: "Guest", Provider: "anthropic", Runtime: "Claude Code", ProjectIDs: []string{"project"}, MaxConcurrency: 2}
}
func testAlienTask(agent, project string) AlienTaskInput {
	return AlienTaskInput{AgentID: agent, ProjectID: project, Title: "Continue parser", Instructions: "Edit only the parser; run tests; do not deploy.", Criteria: []string{"Malformed inputs tested"}, Collaborators: []string{"jarvis", "engineering", "critic"}, Key: ID()}
}
func TestValidateAlienAgentBoundaries(t *testing.T) {
	if err := ValidateAlienAgent(testAlienAgent()); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		change func(*AlienAgentInput)
	}{
		{"empty name", func(in *AlienAgentInput) { in.Name = " " }}, {"empty provider", func(in *AlienAgentInput) { in.Provider = "" }}, {"empty runtime", func(in *AlienAgentInput) { in.Runtime = "" }}, {"no projects", func(in *AlienAgentInput) { in.ProjectIDs = nil }}, {"duplicates", func(in *AlienAgentInput) { in.ProjectIDs = []string{"p", "p"} }}, {"unbounded concurrency", func(in *AlienAgentInput) { in.MaxConcurrency = 9 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := testAlienAgent()
			tc.change(&in)
			if !errors.Is(ValidateAlienAgent(in), ErrInvalid) {
				t.Fatal("invalid configuration accepted")
			}
		})
	}
}
func TestValidateAlienTaskAndProgress(t *testing.T) {
	in := testAlienTask("a", "p")
	if err := ValidateAlienTask(in); err != nil {
		t.Fatal(err)
	}
	in.Collaborators = []string{"admin"}
	if !errors.Is(ValidateAlienTask(in), ErrInvalid) {
		t.Fatal("invented authority accepted")
	}
	in = testAlienTask("a", "p")
	in.Criteria = nil
	if !errors.Is(ValidateAlienTask(in), ErrInvalid) {
		t.Fatal("unbounded brief accepted")
	}
	good := AlienProgress{Key: "stable", Lease: "lease", Summary: "Progress", Tokens: 10, CostUSD: .01}
	if err := ValidateAlienProgress(good); err != nil {
		t.Fatal(err)
	}
	for _, cost := range []float64{-1, math.NaN(), math.Inf(1), 1000001} {
		bad := good
		bad.CostUSD = cost
		if !errors.Is(ValidateAlienProgress(bad), ErrInvalid) {
			t.Fatal("invalid usage accepted")
		}
	}
}
