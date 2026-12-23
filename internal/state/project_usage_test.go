package state

import "testing"

func TestEstimatedUsageCostUsesExplicitRateCard(t *testing.T) {
	tests := []struct {
		model         string
		input, output int64
		want          float64
	}{
		{"openai::gpt-5.6-sol", 1_000_000, 1_000_000, 24},
		{"openai::gpt-5.6-terra", 1_000_000, 1_000_000, 14},
		{"openai::gpt-5.6-luna", 1_000_000, 1_000_000, 1.4},
		{"openai::gpt-4.1", 1_000_000, 1_000_000, 10},
		{"anthropic::claude-sonnet-4-6", 1_000_000, 1_000_000, 18},
		{"google-gemini::gemini-3.8-flash", 1_000_000, 1_000_000, 4.5},
		{"google-gemini::gemini-3.5-flash-lite", 1_000_000, 1_000_000, 2.8},
	}
	for _, test := range tests {
		got, ok := estimatedUsageCost(test.model, test.input, test.output)
		if !ok || got != test.want {
			t.Errorf("estimatedUsageCost(%q) = %v, %v; want %v, true", test.model, got, ok, test.want)
		}
	}
	if _, ok := estimatedUsageCost("provider::unknown", 10, 10); ok {
		t.Fatal("unknown model was priced")
	}
}
