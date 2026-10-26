package state

import (
	"strings"
	"testing"
)

func testInvestmentIdea() InvestmentIdeaInput {
	return InvestmentIdeaInput{Title: "Volume expansion research", Key: "investment-fixture", Content: InvestmentContent{Kind: "pattern", Universe: "US stocks and ETFs", Horizon: "Weeks", Hypothesis: "Test whether volume adds predictive information.", Logic: "Compare against a matched baseline.", Evidence: "Not tested; hypothesis only.", Risks: "False signals, turnover and selection bias.", Invalidation: "No out-of-sample improvement after costs.", NextCheck: "Acquire licensed historical data.", Sources: []string{"https://docs.alpaca.markets/us/docs/market-data"}, Origin: "manual"}}
}
func TestInvestmentValidation(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*InvestmentIdeaInput)
	}{
		{"empty title", func(in *InvestmentIdeaInput) { in.Title = " " }},
		{"missing key", func(in *InvestmentIdeaInput) { in.Key = "" }},
		{"trading kind", func(in *InvestmentIdeaInput) { in.Content.Kind = "order" }},
		{"invented live origin", func(in *InvestmentIdeaInput) { in.Content.Origin = "live" }},
		{"missing risks", func(in *InvestmentIdeaInput) { in.Content.Risks = "" }},
		{"missing invalidation", func(in *InvestmentIdeaInput) { in.Content.Invalidation = "" }},
		{"oversized field", func(in *InvestmentIdeaInput) { in.Content.Logic = strings.Repeat("a", 1501) }},
		{"secret in url", func(in *InvestmentIdeaInput) { in.Content.Sources = []string{"https://secret:key@example.org"} }},
		{"unsafe scheme", func(in *InvestmentIdeaInput) { in.Content.Sources = []string{"javascript:alert(1)"} }},
		{"local source", func(in *InvestmentIdeaInput) { in.Content.Sources = []string{"https://127.0.0.1/private"} }},
		{"duplicate source", func(in *InvestmentIdeaInput) { in.Content.Sources = append(in.Content.Sources, in.Content.Sources[0]) }},
	}
	if err := testInvestmentIdea().Validate(); err != nil {
		t.Fatal(err)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := testInvestmentIdea()
			tt.mutate(&in)
			if in.Validate() == nil {
				t.Fatal("invalid research accepted")
			}
		})
	}
}
func TestInvestmentTrackingNeverInventsSyncOrConfidence(t *testing.T) {
	v := unassessedInvestmentTracking("Weeks")
	if v.DataState != "not_connected" || v.ModelState != "not_run" || v.Horizon != "Weeks" || v.StatusCheckedAt.IsZero() {
		t.Fatal(v)
	}
	if v.LastSyncedAt != nil || v.LastAnalysisAt != nil || v.Model != nil || v.DataProvider != nil || v.UpsideProbability != nil || v.AnalysisConfidence != nil || v.PreviousUpsideProbability != nil || v.ConfidenceMethod != nil {
		t.Fatal("fabricated market/model facts", v)
	}
}
