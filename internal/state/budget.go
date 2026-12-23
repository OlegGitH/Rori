package state

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/OlegGitH/Rori/internal/modelcatalog"
	"github.com/OlegGitH/Rori/internal/provider"
	"github.com/jackc/pgx/v5"
)

// ErrBudget identifies a call or run that would exceed a spending limit.
var ErrBudget = errors.New("budget exhausted")

// BudgetError names the limit that blocked a call and when it resets. A zero
// Until means only an operator can lift the limit.
type BudgetError struct {
	Limit       string    `json:"limit"`
	LimitUSD    float64   `json:"limit_usd,omitempty"`
	SpentUSD    float64   `json:"spent_usd,omitempty"`
	LimitTokens int64     `json:"limit_tokens,omitempty"`
	SpentTokens int64     `json:"spent_tokens,omitempty"`
	Until       time.Time `json:"until"`
}

func (e *BudgetError) Error() string {
	if e.LimitTokens > 0 {
		return fmt.Sprintf("%s budget of %d tokens reached (%d used)", strings.ReplaceAll(e.Limit, "_", " "), e.LimitTokens, e.SpentTokens)
	}
	return fmt.Sprintf("%s budget of $%.2f reached ($%.2f spent)", strings.ReplaceAll(e.Limit, "_", " "), e.LimitUSD, e.SpentUSD)
}
func (e *BudgetError) Unwrap() error { return ErrBudget }

// BudgetSettings are an organization's spending limits. A nil limit is
// unlimited. Run limits are copied onto each run at submission.
type BudgetSettings struct {
	RunUSD             *float64           `json:"run_usd"`
	RunTokens          *int64             `json:"run_tokens"`
	DailyUSD           *float64           `json:"daily_usd"`
	MonthlyUSD         *float64           `json:"monthly_usd"`
	ProviderMonthlyUSD map[string]float64 `json:"provider_monthly_usd"`
	ExplorationRate    float64            `json:"exploration_rate"`
}

// BudgetStatus reports limits with committed spend plus in-flight
// reservations for the current UTC day and month.
type BudgetStatus struct {
	Settings         BudgetSettings     `json:"settings"`
	Configured       bool               `json:"configured"`
	SpentTodayUSD    float64            `json:"spent_today_usd"`
	SpentMonthUSD    float64            `json:"spent_month_usd"`
	ProviderMonthUSD map[string]float64 `json:"provider_month_usd"`
	DayResetsAt      time.Time          `json:"day_resets_at"`
	MonthResetsAt    time.Time          `json:"month_resets_at"`
	UpdatedBy        string             `json:"updated_by"`
	UpdatedAt        *time.Time         `json:"updated_at"`
}

// spendSQL counts committed cost and the reservation of attempts still in
// flight. A reservation older than the attempt fence belongs to a lost
// worker and no longer counts.
const spendSQL = "cost_usd+CASE WHEN status='running' AND created_at>now()-interval '10 minutes' THEN reserved_usd ELSE 0 END"
const tokenSQL = "COALESCE(input_tokens,0)+COALESCE(output_tokens,0)+CASE WHEN status='running' AND created_at>now()-interval '10 minutes' THEN reserved_tokens ELSE 0 END"

func nextDay(now time.Time) time.Time {
	now = now.UTC()
	return time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, time.UTC)
}
func nextMonth(now time.Time) time.Time {
	now = now.UTC()
	return time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, time.UTC)
}

func providerOf(reference string) string {
	if name, _, found := strings.Cut(modelcatalog.Normalize(reference), "::"); found {
		return name
	}
	return reference
}

// admitAttempt checks every limit that applies to plan and fails with a
// BudgetError when the estimate does not fit. An advisory lock per
// organization serializes admissions, so concurrent attempts cannot all fit
// into the same remaining budget.
func admitAttempt(ctx context.Context, tx pgx.Tx, runID string, plan AttemptPlan) error {
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('jarvis-budget:'||jarvis_current_organization(),5))"); err != nil {
		return err
	}
	var runUSD *float64
	var runTokens *int64
	var spentUSD float64
	var spentTokens int64
	if err := tx.QueryRow(ctx, `SELECT r.budget_usd::float8,r.budget_tokens,
	 COALESCE((SELECT sum(`+spendSQL+`) FROM job_attempts WHERE run_id=r.id),0)::float8,
	 COALESCE((SELECT sum(`+tokenSQL+`) FROM job_attempts WHERE run_id=r.id),0)::bigint
	 FROM runs r WHERE r.id=$1`, runID).Scan(&runUSD, &runTokens, &spentUSD, &spentTokens); err != nil {
		return err
	}
	if runUSD != nil && spentUSD+plan.EstimatedUSD > *runUSD {
		return &BudgetError{Limit: "run", LimitUSD: *runUSD, SpentUSD: spentUSD}
	}
	if runTokens != nil && spentTokens+plan.EstimatedTokens > *runTokens {
		return &BudgetError{Limit: "run token", LimitTokens: *runTokens, SpentTokens: spentTokens}
	}
	var dailyUSD, monthlyUSD *float64
	var providerLimits []byte
	err := tx.QueryRow(ctx, "SELECT daily_usd::float8,monthly_usd::float8,provider_monthly_usd FROM organization_budgets WHERE organization_id=jarvis_current_organization()").Scan(&dailyUSD, &monthlyUSD, &providerLimits)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	limits := map[string]float64{}
	if err = json.Unmarshal(providerLimits, &limits); err != nil {
		return err
	}
	providerName := providerOf(plan.ModelRef)
	providerLimit, hasProviderLimit := limits[providerName]
	if dailyUSD == nil && monthlyUSD == nil && !hasProviderLimit {
		return nil
	}
	var today, month, providerMonth float64
	if err = tx.QueryRow(ctx, `SELECT
	 COALESCE(sum(`+spendSQL+`) FILTER (WHERE created_at>=date_trunc('day',now(),'UTC')),0)::float8,
	 COALESCE(sum(`+spendSQL+`),0)::float8,
	 COALESCE(sum(`+spendSQL+`) FILTER (WHERE split_part(model_ref,'::',1)=$1),0)::float8
	 FROM job_attempts WHERE organization_id=jarvis_current_organization() AND created_at>=date_trunc('month',now(),'UTC')`, providerName).Scan(&today, &month, &providerMonth); err != nil {
		return err
	}
	now := time.Now()
	switch {
	case dailyUSD != nil && today+plan.EstimatedUSD > *dailyUSD:
		return &BudgetError{Limit: "daily", LimitUSD: *dailyUSD, SpentUSD: today, Until: nextDay(now)}
	case monthlyUSD != nil && month+plan.EstimatedUSD > *monthlyUSD:
		return &BudgetError{Limit: "monthly", LimitUSD: *monthlyUSD, SpentUSD: month, Until: nextMonth(now)}
	case hasProviderLimit && providerMonth+plan.EstimatedUSD > providerLimit:
		return &BudgetError{Limit: providerName + " monthly", LimitUSD: providerLimit, SpentUSD: providerMonth, Until: nextMonth(now)}
	}
	return nil
}

// RoutePrice is the price used for a route and whether anyone priced it.
type RoutePrice struct {
	modelcatalog.Price
	Priced bool `json:"priced"`
}

// routePrice resolves the price of a route: the organization's recorded
// price, then the built-in list price, then the conservative default.
func routePrice(ctx context.Context, tx pgx.Tx, reference string) (modelcatalog.Price, bool, error) {
	var input, output *float64
	err := tx.QueryRow(ctx, "SELECT input_usd_per_m::float8,output_usd_per_m::float8 FROM model_profiles WHERE organization_id=jarvis_current_organization() AND reference=$1", modelcatalog.Normalize(reference)).Scan(&input, &output)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return modelcatalog.Price{}, false, err
	}
	if input != nil && output != nil {
		return modelcatalog.Price{InputPerM: *input, OutputPerM: *output}, true, nil
	}
	if price, ok := modelcatalog.Lookup(reference); ok {
		return price, true, nil
	}
	return modelcatalog.Conservative, false, nil
}

// ModelPrices resolves the price of each route for cost estimates.
func (s *Store) ModelPrices(ctx context.Context, references []string) (map[string]RoutePrice, error) {
	prices := make(map[string]RoutePrice, len(references))
	err := s.tx(ctx, func(tx pgx.Tx) error {
		for _, reference := range references {
			price, priced, err := routePrice(ctx, tx, reference)
			if err != nil {
				return err
			}
			prices[reference] = RoutePrice{Price: price, Priced: priced}
		}
		return nil
	})
	return prices, normalize(err)
}

// EnsureBudget creates the organization's budget from defaults once. Later
// calls never overwrite an operator's settings.
func (s *Store) EnsureBudget(ctx context.Context, defaults BudgetSettings) error {
	if err := validBudget(&defaults); err != nil {
		return err
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO organization_budgets(run_usd,run_tokens,daily_usd,monthly_usd,provider_monthly_usd,exploration_rate)
		 VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT (organization_id) DO NOTHING`,
			defaults.RunUSD, defaults.RunTokens, defaults.DailyUSD, defaults.MonthlyUSD, jsonBytes(defaults.ProviderMonthlyUSD), defaults.ExplorationRate)
		return err
	})
}

func validBudget(settings *BudgetSettings) error {
	for _, value := range []*float64{settings.RunUSD, settings.DailyUSD, settings.MonthlyUSD} {
		if value != nil && (*value <= 0 || *value > 1_000_000) {
			return fmt.Errorf("%w: limits must be positive", ErrInvalid)
		}
	}
	if settings.RunTokens != nil && *settings.RunTokens <= 0 {
		return fmt.Errorf("%w: token limit must be positive", ErrInvalid)
	}
	if settings.ExplorationRate < 0 || settings.ExplorationRate > 0.5 {
		return fmt.Errorf("%w: exploration rate must be between 0 and 0.5", ErrInvalid)
	}
	if settings.ProviderMonthlyUSD == nil {
		settings.ProviderMonthlyUSD = map[string]float64{}
	}
	for providerName, value := range settings.ProviderMonthlyUSD {
		if parsed, _, err := provider.ParseReference(providerName + "::model"); err != nil || parsed != providerName || value <= 0 {
			return fmt.Errorf("%w: invalid provider limit %q", ErrInvalid, providerName)
		}
	}
	return nil
}

func (s *Store) Budget(ctx context.Context) (BudgetStatus, error) {
	var status BudgetStatus
	err := s.tx(ctx, func(tx pgx.Tx) error {
		return s.budgetTx(ctx, tx, &status)
	})
	return status, normalize(err)
}

func (s *Store) budgetTx(ctx context.Context, tx pgx.Tx, status *BudgetStatus) error {
	now := time.Now()
	status.DayResetsAt, status.MonthResetsAt = nextDay(now), nextMonth(now)
	status.ProviderMonthUSD = map[string]float64{}
	status.Settings.ProviderMonthlyUSD = map[string]float64{}
	var providerLimits []byte
	var updatedAt time.Time
	err := tx.QueryRow(ctx, "SELECT run_usd::float8,run_tokens,daily_usd::float8,monthly_usd::float8,provider_monthly_usd,exploration_rate::float8,updated_by,updated_at FROM organization_budgets WHERE organization_id=jarvis_current_organization()").
		Scan(&status.Settings.RunUSD, &status.Settings.RunTokens, &status.Settings.DailyUSD, &status.Settings.MonthlyUSD, &providerLimits, &status.Settings.ExplorationRate, &status.UpdatedBy, &updatedAt)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return err
	default:
		status.Configured, status.UpdatedAt = true, &updatedAt
		if err = json.Unmarshal(providerLimits, &status.Settings.ProviderMonthlyUSD); err != nil {
			return err
		}
	}
	if err = tx.QueryRow(ctx, `SELECT COALESCE(sum(`+spendSQL+`) FILTER (WHERE created_at>=date_trunc('day',now(),'UTC')),0)::float8,COALESCE(sum(`+spendSQL+`),0)::float8
	 FROM job_attempts WHERE organization_id=jarvis_current_organization() AND created_at>=date_trunc('month',now(),'UTC')`).Scan(&status.SpentTodayUSD, &status.SpentMonthUSD); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `SELECT split_part(model_ref,'::',1),COALESCE(sum(`+spendSQL+`),0)::float8 FROM job_attempts
	 WHERE organization_id=jarvis_current_organization() AND created_at>=date_trunc('month',now(),'UTC') AND model_ref<>'' GROUP BY 1`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var providerName string
		var spent float64
		if err = rows.Scan(&providerName, &spent); err != nil {
			return err
		}
		status.ProviderMonthUSD[providerName] = spent
	}
	return rows.Err()
}

func (s *Store) UpdateBudget(ctx context.Context, settings BudgetSettings) (BudgetStatus, error) {
	var status BudgetStatus
	if err := validBudget(&settings); err != nil {
		return status, err
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO organization_budgets(run_usd,run_tokens,daily_usd,monthly_usd,provider_monthly_usd,exploration_rate,updated_by,updated_at)
		 VALUES($1,$2,$3,$4,$5,$6,$7,now()) ON CONFLICT (organization_id) DO UPDATE SET run_usd=$1,run_tokens=$2,daily_usd=$3,monthly_usd=$4,
		 provider_monthly_usd=$5,exploration_rate=$6,updated_by=$7,updated_at=now()`,
			settings.RunUSD, settings.RunTokens, settings.DailyUSD, settings.MonthlyUSD, jsonBytes(settings.ProviderMonthlyUSD), settings.ExplorationRate, auditActor(ctx, "user")); err != nil {
			return err
		}
		if err := event(ctx, tx, "", "user", "budget.updated", OrganizationID(ctx), settings); err != nil {
			return err
		}
		// Steps parked on a budget recheck it now; any still over a limit
		// park again until the next reset.
		if _, err := tx.Exec(ctx, "UPDATE generations SET next_attempt_at=now(),updated_at=now() WHERE organization_id=jarvis_current_organization() AND status='pending' AND next_attempt_at>now() AND starts_with(error,'budget_exhausted:')"); err != nil {
			return err
		}
		return s.budgetTx(ctx, tx, &status)
	})
	return status, normalize(err)
}

// AdmitRun refuses new work while the organization's daily or monthly
// budget is spent. Runs already admitted keep their own checks.
func (s *Store) AdmitRun(ctx context.Context) error {
	status, err := s.Budget(ctx)
	if err != nil {
		return err
	}
	now := time.Now()
	if limit := status.Settings.DailyUSD; limit != nil && status.SpentTodayUSD >= *limit {
		return &BudgetError{Limit: "daily", LimitUSD: *limit, SpentUSD: status.SpentTodayUSD, Until: nextDay(now)}
	}
	if limit := status.Settings.MonthlyUSD; limit != nil && status.SpentMonthUSD >= *limit {
		return &BudgetError{Limit: "monthly", LimitUSD: *limit, SpentUSD: status.SpentMonthUSD, Until: nextMonth(now)}
	}
	return nil
}

// RunBudget is a run's limits and spend so far.
type RunBudget struct {
	LimitUSD    *float64 `json:"limit_usd"`
	LimitTokens *int64   `json:"limit_tokens"`
	SpentUSD    float64  `json:"spent_usd"`
	SpentTokens int64    `json:"spent_tokens"`
}

// SetRunBudget changes a run's limits; a nil value removes that limit.
// Raising a limit ends any wait parked on it.
func (s *Store) SetRunBudget(ctx context.Context, runID string, usd *float64, tokens *int64) (RunBudget, error) {
	var budget RunBudget
	if (usd != nil && *usd <= 0) || (tokens != nil && *tokens <= 0) {
		return budget, ErrInvalid
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := active(ctx, tx, runID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE runs SET budget_usd=$2,budget_tokens=$3,updated_at=now() WHERE id=$1", runID, usd, tokens); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE generations SET next_attempt_at=now(),updated_at=now() WHERE run_id=$1 AND status='pending' AND next_attempt_at>now() AND starts_with(error,'budget_exhausted:')", runID); err != nil {
			return err
		}
		if err := event(ctx, tx, runID, "user", "run.budget_changed", runID, map[string]any{"limit_usd": usd, "limit_tokens": tokens}); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT budget_usd::float8,budget_tokens,
		 COALESCE((SELECT sum(`+spendSQL+`) FROM job_attempts WHERE run_id=r.id),0)::float8,
		 COALESCE((SELECT sum(`+tokenSQL+`) FROM job_attempts WHERE run_id=r.id),0)::bigint FROM runs r WHERE id=$1`, runID).
			Scan(&budget.LimitUSD, &budget.LimitTokens, &budget.SpentUSD, &budget.SpentTokens)
	})
	return budget, normalize(err)
}

// RecordBudgetAlert records a threshold crossing once per key, so the
// steward reports each period's 80% and 100% marks exactly once.
func (s *Store) RecordBudgetAlert(ctx context.Context, key string, data map[string]any) (bool, error) {
	recorded := false
	err := s.tx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "UPDATE organization_budgets SET alerts=alerts||jsonb_build_object($1::text,now()) WHERE organization_id=jarvis_current_organization() AND NOT alerts ? $1", key)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		recorded = true
		return event(ctx, tx, "", "worker", "budget.threshold", key, data)
	})
	return recorded, normalize(err)
}
