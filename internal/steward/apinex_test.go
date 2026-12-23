package steward

import (
	"github.com/OlegGitH/Rori/internal/state"
	"reflect"
	"testing"
)

func TestAPINexRoutesHealthAndAllowlist(t *testing.T) {
	routes := []string{"apinex::free/slow", "apinex::free/off", "apinex::free/ready", "apinex::free/missing", "apinex::free/absent"}
	profiles := []state.ModelProfile{
		{Reference: routes[0], Status: "exhausted", Mode: "auto"},
		{Reference: routes[1], Status: "available", Mode: "disabled"},
		{Reference: routes[2], Status: "unknown", Mode: "auto"},
		{Reference: routes[3], Status: "unavailable", Mode: "auto"},
		{Reference: "openai::unlisted", Status: "available", Mode: "preferred"},
	}
	want := []string{routes[2], routes[0]}
	if got := APINexRoutes(routes, profiles); !reflect.DeepEqual(got, want) {
		t.Fatal(got, want)
	}
	candidates := []Candidate{{Reference: routes[2], Status: "available", Mode: "preferred", AllowedSlots: []string{"research/quick"}}}
	policy, _ := Plan(candidates, nil, nil)
	if len(policy.Slots) != 1 || policy.Slots["research/quick"].Routes[0] != routes[2] {
		t.Fatal("escaped slot boundary", policy)
	}
}

func TestAPINexConstraintOverridesExplorationAndCannotExpandSlots(t *testing.T) {
	rule := state.APINexRoutingRule{Enabled: true, Slots: map[string][]string{"research/quick": {"apinex::free/a", "apinex::free/b"}}}
	policy := Policy{Slots: map[string]SlotPolicy{"research/quick": {Routes: []string{"openai::outside"}, Explore: []string{"openai::explore"}}, "engineering/quick": {Routes: []string{"openai::tools"}}}}
	rationale := Rationale{Slots: map[string][]Assessment{"research/quick": {{Reference: "apinex::free/a"}, {Reference: "apinex::free/b"}, {Reference: "openai::outside"}}}}
	candidates := []Candidate{{Reference: "apinex::free/a", Mode: "auto", Status: "exhausted"}, {Reference: "apinex::free/b", Mode: "auto", Status: "available"}}
	constrainAPINex(&policy, rationale, rule, candidates)
	if got := policy.Slots["research/quick"]; len(got.Explore) > 0 || !reflect.DeepEqual(got.Routes, []string{"apinex::free/b", "apinex::free/a"}) {
		t.Fatal(got)
	}
	if policy.Slots["engineering/quick"].Routes[0] != "openai::tools" || rationale.Slots["research/quick"][2].Eligible {
		t.Fatal("expanded scope", policy, rationale)
	}
	candidates[0].Mode = "disabled"
	candidates[1].Mode = "disabled"
	constrainAPINex(&policy, rationale, rule, candidates)
	if _, exists := policy.Slots["research/quick"]; exists {
		t.Fatal("fell back outside the allowlist")
	}
	rule.Enabled = false
	if len(apinexAllowedSlots(rule, "apinex::free/b")) != 0 {
		t.Fatal("disabled rule exposed a candidate")
	}
}
