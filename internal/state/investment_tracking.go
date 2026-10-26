package state

import (
	"context"
	"time"
)

// InvestmentTracking is a server-owned read model, not user-supplied content.
// This release has no market-data adapter or financial model executions. Never
// interpret card creation, a database read, or MCP preparation as a market sync.
type InvestmentTracking struct {
	DataState                 string     `json:"data_state"`
	DataProvider              *string    `json:"data_provider"`
	ModelState                string     `json:"model_state"`
	Model                     *string    `json:"model"`
	LastSyncedAt              *time.Time `json:"last_synced_at"`
	LastAnalysisAt            *time.Time `json:"last_analysis_at"`
	PriceOutlook              string     `json:"price_outlook"`
	UpsideProbability         *float64   `json:"upside_probability"`
	PreviousUpsideProbability *float64   `json:"previous_upside_probability"`
	AnalysisConfidence        *float64   `json:"analysis_confidence"`
	ConfidenceMethod          *string    `json:"confidence_method"`
	Horizon                   string     `json:"horizon"`
	StatusCheckedAt           time.Time  `json:"status_checked_at"`
	Reason                    string     `json:"reason"`
}

func unassessedInvestmentTracking(horizon string) InvestmentTracking {
	return InvestmentTracking{DataState: "not_connected", ModelState: "not_run", PriceOutlook: "not_assessed", Horizon: horizon, StatusCheckedAt: time.Now().UTC(), Reason: "No market-data adapter or financial analysis is connected to this card. Provider configuration alone does not establish a successful sync or a price forecast."}
}

func (s *Store) InvestmentIdeaTracking(ctx context.Context, id string) (InvestmentTracking, error) {
	idea, err := s.InvestmentIdea(ctx, id)
	if err != nil {
		return InvestmentTracking{}, err
	}
	return idea.Tracking, nil
}
