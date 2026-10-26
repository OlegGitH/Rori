package state

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// ProviderUsage describes recorded attempts only; it is not a provider invoice
// or an account quota. Historical model references and settled cost are kept.
type ProviderUsage struct {
	Provider             string     `json:"provider"`
	Attempts             int64      `json:"attempts"`
	Completed            int64      `json:"completed"`
	Failed               int64      `json:"failed"`
	Running              int64      `json:"running"`
	InputTokens          int64      `json:"input_tokens"`
	OutputTokens         int64      `json:"output_tokens"`
	TotalTokens          int64      `json:"total_tokens"`
	PricedCostUSD        float64    `json:"priced_cost_usd"`
	ConservativeCostUSD  float64    `json:"conservative_cost_usd"`
	UnpricedTokens       int64      `json:"unpriced_tokens"`
	MissingUsageAttempts int64      `json:"missing_usage_attempts"`
	LastAttemptAt        *time.Time `json:"last_attempt_at"`
}
type ProviderUsageReport struct {
	Days      int             `json:"days"`
	From      time.Time       `json:"from"`
	AsOf      time.Time       `json:"as_of"`
	Providers []ProviderUsage `json:"providers"`
	Totals    ProviderUsage   `json:"totals"`
	Note      string          `json:"note"`
}
type ProviderReadiness struct {
	Provider       string     `json:"provider"`
	Configured     bool       `json:"configured"`
	Source         string     `json:"source"`
	LastTestStatus *string    `json:"last_test_status"`
	LastTestModel  string     `json:"last_test_model"`
	LastTestedAt   *time.Time `json:"last_tested_at"`
}

func (s *Store) ProviderUsage(ctx context.Context, days int) (ProviderUsageReport, error) {
	out := ProviderUsageReport{Days: days, Providers: []ProviderUsage{}, Note: "Recorded model attempts only. Missing provider usage, interrupted requests, credential tests, external account activity, tool fees, credits and taxes may not be reflected. Priced cost uses saved attempt prices; conservative cost is an unpriced-route estimate. Live reservations appear in budget usage, not settled usage."}
	if days < 1 || days > 90 {
		return out, ErrInvalid
	}
	e := s.tx(ctx, func(tx pgx.Tx) error {
		if e := tx.QueryRow(ctx, "SELECT now()").Scan(&out.AsOf); e != nil {
			return e
		}
		out.From = out.AsOf.Add(-time.Duration(days) * 24 * time.Hour)
		rows, e := tx.Query(ctx, `SELECT CASE WHEN model_ref='' THEN 'legacy-unknown' WHEN strpos(model_ref,'::')>0 THEN split_part(model_ref,'::',1) ELSE 'openai' END,
 count(*),count(*) FILTER(WHERE status='completed'),count(*) FILTER(WHERE status IN ('failed','interrupted')),count(*) FILTER(WHERE status='running'),
 COALESCE(sum(input_tokens),0)::bigint,COALESCE(sum(output_tokens),0)::bigint,
 COALESCE(sum(cost_usd) FILTER(WHERE NOT cost_estimated AND model_ref<>''),0)::float8,
 COALESCE(sum(cost_usd) FILTER(WHERE cost_estimated),0)::float8,
 COALESCE(sum(COALESCE(input_tokens,0)+COALESCE(output_tokens,0)) FILTER(WHERE cost_estimated OR model_ref=''),0)::bigint,
 count(*) FILTER(WHERE status<>'running' AND (input_tokens IS NULL OR output_tokens IS NULL)),max(created_at)
 FROM job_attempts WHERE organization_id=jarvis_current_organization() AND created_at>=$1 AND created_at<=$2 GROUP BY 1 ORDER BY 1`, out.From, out.AsOf)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var p ProviderUsage
			if e := rows.Scan(&p.Provider, &p.Attempts, &p.Completed, &p.Failed, &p.Running, &p.InputTokens, &p.OutputTokens, &p.PricedCostUSD, &p.ConservativeCostUSD, &p.UnpricedTokens, &p.MissingUsageAttempts, &p.LastAttemptAt); e != nil {
				return e
			}
			p.TotalTokens = p.InputTokens + p.OutputTokens
			out.Providers = append(out.Providers, p)
			sumProviderUsage(&out.Totals, p)
		}
		return rows.Err()
	})
	return out, normalize(e)
}
func sumProviderUsage(total *ProviderUsage, p ProviderUsage) {
	total.Attempts += p.Attempts
	total.Completed += p.Completed
	total.Failed += p.Failed
	total.Running += p.Running
	total.InputTokens += p.InputTokens
	total.OutputTokens += p.OutputTokens
	total.TotalTokens += p.TotalTokens
	total.PricedCostUSD += p.PricedCostUSD
	total.ConservativeCostUSD += p.ConservativeCostUSD
	total.UnpricedTokens += p.UnpricedTokens
	total.MissingUsageAttempts += p.MissingUsageAttempts
	if p.LastAttemptAt != nil && (total.LastAttemptAt == nil || p.LastAttemptAt.After(*total.LastAttemptAt)) {
		total.LastAttemptAt = p.LastAttemptAt
	}
}

// ProviderReadiness returns non-secret status from each provider's newest active
// credential by runtime selection order. A past test is a dated observation, not a live health guarantee.
func (s *Store) ProviderReadiness(ctx context.Context) ([]ProviderReadiness, error) {
	out := []ProviderReadiness{}
	e := s.tx(ctx, func(tx pgx.Tx) error {
		rows, e := tx.Query(ctx, `SELECT DISTINCT ON(provider) provider,last_test_status,last_test_model,last_tested_at FROM provider_credentials WHERE organization_id=jarvis_current_organization() AND status='active' ORDER BY provider,updated_at DESC,id DESC`)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var p ProviderReadiness
			p.Configured = true
			p.Source = "vault"
			if e := rows.Scan(&p.Provider, &p.LastTestStatus, &p.LastTestModel, &p.LastTestedAt); e != nil {
				return e
			}
			out = append(out, p)
		}
		return rows.Err()
	})
	return out, normalize(e)
}
