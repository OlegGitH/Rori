package steward

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/OlegGitH/Rori/internal/modelcatalog"
	"github.com/OlegGitH/Rori/internal/state"
)

const (
	learningWindow = 30 * 24 * time.Hour
	probeInterval  = 30 * time.Minute
	maxProbes      = 5
)

// Repository is the persistence the steward reads and writes.
type Repository interface {
	ModelProfiles(context.Context) ([]state.ModelProfile, error)
	ModelOutcomes(context.Context, time.Time) ([]state.RouteOutcome, error)
	ProviderConnected(context.Context, string) (bool, error)
	SaveModelObservations(context.Context, []state.ModelObservation) error
	PublishModelPolicy(context.Context, any, any) (state.ModelPolicyRecord, bool, error)
	Budget(context.Context) (state.BudgetStatus, error)
	RecordBudgetAlert(context.Context, string, map[string]any) (bool, error)
}

// Prober sends a minimal request to a route. A nil Prober disables probes.
type Prober func(context.Context, string) error

// Config is what a cycle needs besides the repository.
type Config struct {
	// Defaults are the operator-configured routes per slot.
	Defaults Defaults
	// Probe checks routes that recently failed; nil disables probes.
	Probe Prober
	// EnvironmentProviders have a key in the process environment and are
	// usable without a vault credential.
	EnvironmentProviders map[string]bool
}

type Result struct {
	Policy    state.ModelPolicyRecord `json:"policy"`
	Published bool                    `json:"published"`
	Routes    int                     `json:"routes"`
	Probes    int                     `json:"probes"`
	Alerts    []string                `json:"alerts"`
}

// Cycle is one learning pass for the organization bound to ctx: it refreshes
// every route's status (probing routes that recently failed), ranks routes
// per slot, publishes the policy when it changed, and raises budget alerts.
func Cycle(ctx context.Context, repository Repository, config Config, now time.Time) (Result, error) {
	var result Result
	probe := config.Probe
	normalized := Defaults{}
	for key, routes := range config.Defaults {
		for _, reference := range routes {
			normalized[key] = append(normalized[key], modelcatalog.Normalize(reference))
		}
	}
	defaults := normalized
	var apinexRule state.APINexRoutingRule
	if reader, ok := repository.(interface {
		APINexRouting(context.Context) (state.APINexRoutingRule, error)
	}); ok {
		var err error
		apinexRule, err = reader.APINexRouting(ctx)
		if err != nil {
			return result, err
		}
	}
	profiles, err := repository.ModelProfiles(ctx)
	if err != nil {
		return result, err
	}
	outcomes, err := repository.ModelOutcomes(ctx, now.Add(-learningWindow))
	if err != nil {
		return result, err
	}
	profileByRef := map[string]state.ModelProfile{}
	references := []string{}
	add := func(reference string) {
		reference = modelcatalog.Normalize(reference)
		if reference != "" && !slices.Contains(references, reference) && strings.Contains(reference, "::") {
			references = append(references, reference)
		}
	}
	for _, routes := range defaults {
		for _, reference := range routes {
			add(reference)
		}
	}
	for _, profile := range profiles {
		profileByRef[profile.Reference] = profile
		add(profile.Reference)
	}
	for _, o := range outcomes {
		add(o.Reference)
	}
	connected := map[string]bool{}
	isConnected := func(reference string) (bool, error) {
		providerName, _, _ := strings.Cut(reference, "::")
		if value, ok := connected[providerName]; ok {
			return value, nil
		}
		if config.EnvironmentProviders[providerName] {
			connected[providerName] = true
			return true, nil
		}
		value, err := repository.ProviderConnected(ctx, providerName)
		connected[providerName] = value
		return value, err
	}
	// Built-in routes join the candidates once their provider has a key.
	for _, entry := range modelcatalog.Known() {
		if ok, err := isConnected(entry.Reference); err != nil {
			return result, err
		} else if ok {
			add(entry.Reference)
		}
	}
	slices.Sort(references)
	byRoute := map[string][]state.RouteOutcome{}
	for _, o := range outcomes {
		reference := modelcatalog.Normalize(o.Reference)
		byRoute[reference] = append(byRoute[reference], o)
	}

	candidates := make([]Candidate, 0, len(references))
	observations := make([]state.ModelObservation, 0, len(references))
	for _, reference := range references {
		ok, err := isConnected(reference)
		if err != nil {
			return result, err
		}
		profile, known := profileByRef[reference]
		status, reason := "unavailable", "no credential for this provider"
		var probeAt *time.Time
		var probeOK *bool
		if ok {
			status, reason = Status(byRoute[reference], profile.LastProbeAt, profile.LastProbeOK, now)
			if probe != nil && (status == "exhausted" || status == "degraded") && result.Probes < maxProbes && (profile.LastProbeAt == nil || now.Sub(*profile.LastProbeAt) >= probeInterval) {
				at := now
				success := probe(ctx, reference) == nil
				probeAt, probeOK = &at, &success
				result.Probes++
				status, reason = Status(byRoute[reference], probeAt, probeOK, now)
			}
		}
		providerName, _, _ := strings.Cut(reference, "::")
		candidate := Candidate{Reference: reference, Mode: "auto", Status: status, FunctionTools: modelcatalog.FunctionTools(providerName)}
		if known {
			candidate.Mode = profile.Mode
		}
		switch {
		case known && profile.InputUSDPerM != nil && profile.OutputUSDPerM != nil:
			candidate.Price, candidate.Priced = modelcatalog.Price{InputPerM: *profile.InputUSDPerM, OutputPerM: *profile.OutputUSDPerM}, true
		default:
			candidate.Price, candidate.Priced = modelcatalog.Lookup(reference)
			if !candidate.Priced {
				candidate.Price = modelcatalog.Conservative
			}
		}
		if providerName == "apinex" {
			candidate.AllowedSlots = apinexAllowedSlots(apinexRule, reference)
		}
		candidates = append(candidates, candidate)
		observations = append(observations, state.ModelObservation{Reference: reference, Status: status, StatusReason: reason, ProbeAt: probeAt, ProbeOK: probeOK})
	}
	policy, rationale := Plan(candidates, outcomes, defaults)
	if apinexRule.Enabled && connected["apinex"] {
		constrainAPINex(&policy, rationale, apinexRule, candidates)
	}
	// Each profile keeps its standing in every slot for the console.
	for i := range observations {
		stats := map[string]Assessment{}
		for key, assessments := range rationale.Slots {
			for _, a := range assessments {
				if a.Reference == observations[i].Reference {
					stats[key] = a
				}
			}
		}
		observations[i].Stats = stats
	}
	if err = repository.SaveModelObservations(ctx, observations); err != nil {
		return result, err
	}
	result.Routes = len(references)
	if len(policy.Slots) > 0 {
		if result.Policy, result.Published, err = repository.PublishModelPolicy(ctx, policy, rationale); err != nil {
			return result, err
		}
	}
	result.Alerts, err = budgetAlerts(ctx, repository, now)
	return result, err
}

// budgetAlerts records 80% and 100% crossings of the daily, monthly, and
// provider budgets once per period.
func budgetAlerts(ctx context.Context, repository Repository, now time.Time) ([]string, error) {
	status, err := repository.Budget(ctx)
	if err != nil || !status.Configured {
		return nil, err
	}
	type limit struct {
		name, period string
		value        *float64
		spent        float64
	}
	day, month := now.UTC().Format("2006-01-02"), now.UTC().Format("2006-01")
	limits := []limit{{"daily", day, status.Settings.DailyUSD, status.SpentTodayUSD}, {"monthly", month, status.Settings.MonthlyUSD, status.SpentMonthUSD}}
	providers := make([]string, 0, len(status.Settings.ProviderMonthlyUSD))
	for providerName := range status.Settings.ProviderMonthlyUSD {
		providers = append(providers, providerName)
	}
	slices.Sort(providers)
	for _, providerName := range providers {
		value := status.Settings.ProviderMonthlyUSD[providerName]
		limits = append(limits, limit{providerName + " monthly", month, &value, status.ProviderMonthUSD[providerName]})
	}
	var alerts []string
	for _, l := range limits {
		if l.value == nil || *l.value <= 0 {
			continue
		}
		for _, threshold := range []int{80, 100} {
			if l.spent < *l.value*float64(threshold)/100 {
				continue
			}
			key := fmt.Sprintf("%s:%s:%d", l.name, l.period, threshold)
			recorded, err := repository.RecordBudgetAlert(ctx, key, map[string]any{"limit": l.name, "limit_usd": *l.value, "spent_usd": l.spent, "threshold_percent": threshold})
			if err != nil {
				return alerts, err
			}
			if recorded {
				alerts = append(alerts, key)
			}
		}
	}
	return alerts, nil
}
