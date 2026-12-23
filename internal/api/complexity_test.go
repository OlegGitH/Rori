package api

import "testing"

func TestChooseComplexityRoutesHardWorkToFrontierModel(t *testing.T) {
	policy := ModelPolicy{Quick: "openai::luna", Standard: "openai::terra", Hard: "openai::sol"}
	quick := chooseComplexity("Summarize this note.", false, false, policy)
	if quick.Tier != "quick" || quick.Model != policy.Quick || quick.Effort != "low" {
		t.Fatalf("quick = %#v", quick)
	}
	hard := chooseComplexity("Design and implement a complete production architecture. Include security audit, multi-agent research, migration strategy, scientific validation, critical risks, and full scope acceptance criteria.\n1. design\n2. implement\n3. audit\n4. investigate\n5. validate\n6. deliver", true, true, policy)
	if hard.Tier != "hard" || hard.Model != policy.Hard || hard.Effort != "max" {
		t.Fatalf("hard = %#v", hard)
	}
}
