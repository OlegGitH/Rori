package state

import (
	"strings"
	"testing"
)

func testStrategyRules() *StrategyRules {
	return &StrategyRules{Source: "User hypothesis v1", Universe: "US equities", Timeframe: "Daily", Entry: "Close above prior high", Exit: "Close below invalidation", Sizing: "Paper only; 1% risk", Invalidation: "Evidence fails after costs"}
}

func TestStrategySetupValidation(t *testing.T) {
	valid := StrategySetup{StrategyID: "monaco", Models: map[string]string{"jarvis": "openai::test", "research": "anthropic::test", "critic": "google-gemini::test"}, Rules: testStrategyRules()}
	if err := valid.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*StrategySetup){
		func(s *StrategySetup) { s.StrategyID = "fake" },
		func(s *StrategySetup) { s.Models = map[string]string{"engineering": "openai::test"} },
		func(s *StrategySetup) { s.Models = map[string]string{"jarvis": "anthropic::test"} },
		func(s *StrategySetup) { s.Models = map[string]string{"critic": "unrecognized::test"} },
		func(s *StrategySetup) { r := *s.Rules; r.Exit = ""; s.Rules = &r },
		func(s *StrategySetup) { r := *s.Rules; r.Entry = strings.Repeat("a", 701); s.Rules = &r },
		func(s *StrategySetup) { r := *s.Rules; r.Source = "http://example.com/rules"; s.Rules = &r },
		func(s *StrategySetup) { r := *s.Rules; r.Source = "https://secret@example.com"; s.Rules = &r },
	} {
		candidate := valid
		change(&candidate)
		if candidate.Validate() == nil {
			t.Fatal("accepted invalid setup", candidate)
		}
	}
	valid.Rules = nil
	valid.Models = map[string]string{"research": ""}
	if valid.Validate() != nil {
		t.Fatal("automatic model choice should remain valid")
	}
}
