package insight

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/OlegGitH/Rori/internal/modelcatalog"
	"github.com/OlegGitH/Rori/internal/state"
	"github.com/OlegGitH/Rori/internal/steward"
)

// Check is one invariant of the organization's configuration.
type Check struct {
	Key    string `json:"key"`
	Title  string `json:"title"`
	Status string `json:"status"` // pass, warn, fail
	Detail string `json:"detail"`
	Action string `json:"action,omitempty"`
}

// TwinInput is the live configuration and recent history the twin mirrors.
type TwinInput struct {
	Policy        *steward.Policy
	Profiles      []state.ModelProfile
	Budget        state.BudgetStatus
	Spend         []state.DaySpend
	Settings      state.OrganizationSettings
	EgressRules   []state.EgressRule
	ProviderHosts map[string]string
	Readiness     state.ReadinessFacts
	Now           time.Time
}

// Invariants checks properties the configuration should always have and
// reports which hold today.
func Invariants(in TwinInput) []Check {
	var checks []Check
	status := map[string]string{}
	tools := map[string]bool{}
	for _, p := range in.Profiles {
		status[p.Reference] = p.Status
		tools[p.Reference] = p.FunctionTools
	}
	healthy := func(reference string) bool { return status[reference] == "available" || status[reference] == "unknown" }

	if in.Policy == nil || len(in.Policy.Slots) == 0 {
		checks = append(checks, Check{"resilience", "Every role has a healthy fallback route", "warn", "No routing policy has been published yet; runs use single configured routes.", "/models"})
	} else {
		var thin []string
		for _, role := range steward.Roles {
			for _, tier := range steward.Tiers {
				slot := in.Policy.Slots[steward.SlotKey(role, tier)]
				count := 0
				for _, route := range slot.Routes {
					if healthy(route) {
						count++
					}
				}
				if count < 2 {
					thin = append(thin, steward.SlotKey(role, tier))
				}
			}
		}
		if len(thin) == 0 {
			checks = append(checks, Check{"resilience", "Every role has a healthy fallback route", "pass", "Each role and tier has at least two healthy routes.", ""})
		} else {
			checks = append(checks, Check{"resilience", "Every role has a healthy fallback route", "fail", fmt.Sprintf("%d slots depend on one healthy route: %s.", len(thin), strings.Join(firstN(thin, 4), ", ")), "/models"})
		}
		executive := in.Policy.Slots[steward.SlotKey("jarvis", "standard")]
		if len(executive.Routes) > 0 && tools[executive.Routes[0]] {
			checks = append(checks, Check{"executive-tools", "The executive runs on a function-tool model", "pass", executive.Routes[0] + " supports function tools.", ""})
		} else {
			checks = append(checks, Check{"executive-tools", "The executive runs on a function-tool model", "fail", "No function-tool route is available for Rori.", "/models"})
		}
	}

	average := 0.0
	for _, d := range in.Spend {
		average += d.USD
	}
	if len(in.Spend) > 0 {
		average /= float64(len(in.Spend))
	}
	switch limit := in.Budget.Settings.DailyUSD; {
	case limit == nil:
		checks = append(checks, Check{"budget-headroom", "Daily budget covers typical spend", "warn", "No daily limit is set; spend is uncapped per day.", "/costs"})
	case average > *limit:
		checks = append(checks, Check{"budget-headroom", "Daily budget covers typical spend", "fail", fmt.Sprintf("Average daily spend $%.2f exceeds the $%.2f limit; work will pause daily.", average, *limit), "/costs"})
	case average > 0.8**limit:
		checks = append(checks, Check{"budget-headroom", "Daily budget covers typical spend", "warn", fmt.Sprintf("Average daily spend $%.2f is over 80%% of the $%.2f limit.", average, *limit), "/costs"})
	default:
		checks = append(checks, Check{"budget-headroom", "Daily budget covers typical spend", "pass", fmt.Sprintf("Average daily spend $%.2f against a $%.2f limit.", average, *limit), ""})
	}

	if in.Settings.EgressEnforced {
		var blocked []string
		for providerName, host := range in.ProviderHosts {
			if !state.HostAllowed(in.EgressRules, host) {
				blocked = append(blocked, providerName+" ("+host+")")
			}
		}
		slices.Sort(blocked)
		if len(blocked) > 0 {
			checks = append(checks, Check{"egress", "Egress rules allow every provider in use", "fail", "Blocked: " + strings.Join(blocked, ", ") + ".", "/network-access"})
		} else {
			checks = append(checks, Check{"egress", "Egress rules allow every provider in use", "pass", "Every connected provider's host is allowed.", ""})
		}
	} else {
		checks = append(checks, Check{"egress", "Egress is restricted to known hosts", "warn", "Egress is not enforced; the worker may contact any host.", "/network-access"})
	}

	if in.Settings.FirewallMode == "off" {
		checks = append(checks, Check{"firewall", "Untrusted content is inspected", "fail", "The memory firewall is off.", "/security/memory"})
	} else {
		checks = append(checks, Check{"firewall", "Untrusted content is inspected", "pass", "The memory firewall runs in " + in.Settings.FirewallMode + " mode; secrets are always stripped.", ""})
	}
	checks = append(checks, Check{"approval", "Command execution requires a human", "pass", "device_run_command always waits for an exact approval; the computer enforces its allowlist.", ""})

	if in.Readiness.LastStewardCycle == nil || in.Now.Sub(*in.Readiness.LastStewardCycle) > 35*time.Minute {
		checks = append(checks, Check{"worker", "A worker is reporting", "fail", "No recent worker heartbeat; runs will not progress.", "/topology"})
	} else {
		checks = append(checks, Check{"worker", "A worker is reporting", "pass", "Last report " + in.Now.Sub(*in.Readiness.LastStewardCycle).Round(time.Minute).String() + " ago.", ""})
	}
	return checks
}

func firstN(values []string, n int) []string {
	if len(values) <= n {
		return values
	}
	return append(values[:n:n], fmt.Sprintf("and %d more", len(values)-n))
}

// Scenario is a what-if over the current configuration.
type Scenario struct {
	DisabledRoutes []string           `json:"disabled_routes"`
	PreferredRoute string             `json:"preferred_route"`
	RunsPerDay     float64            `json:"runs_per_day"`
	TierMix        map[string]float64 `json:"tier_mix"`
	DailyLimitUSD  *float64           `json:"daily_limit_usd"`
}

// Projection is a scenario's predicted routing and spend.
type Projection struct {
	Primaries      map[string]string  `json:"primaries"`
	Broken         []string           `json:"broken_slots"`
	CostPerRunUSD  map[string]float64 `json:"cost_per_run_usd"`
	DailySpendUSD  float64            `json:"daily_spend_usd"`
	MonthlySpend   float64            `json:"monthly_spend_usd"`
	FitsDailyLimit *bool              `json:"fits_daily_limit,omitempty"`
}

var defaultCallsPerRun = map[string]float64{"jarvis": 2, "research": 3, "engineering": 4, "critic": 2}

// Simulate replans routing with the scenario's changes and projects spend
// from observed calls per run and each primary route's cost per call.
func Simulate(profiles []state.ModelProfile, outcomes []state.RouteOutcome, defaults steward.Defaults, callsPerRun map[string]float64, scenario Scenario) Projection {
	candidates := make([]steward.Candidate, 0, len(profiles))
	for _, p := range profiles {
		c := steward.Candidate{Reference: p.Reference, FunctionTools: p.FunctionTools, Mode: p.Mode, Status: p.Status}
		if p.InputUSDPerM != nil && p.OutputUSDPerM != nil {
			c.Price, c.Priced = modelcatalog.Price{InputPerM: *p.InputUSDPerM, OutputPerM: *p.OutputUSDPerM}, true
		} else {
			c.Price = modelcatalog.Conservative
		}
		if slices.Contains(scenario.DisabledRoutes, p.Reference) {
			c.Mode = "disabled"
		}
		if scenario.PreferredRoute == p.Reference && c.Mode != "disabled" {
			c.Mode = "preferred"
		}
		candidates = append(candidates, c)
	}
	policy, rationale := steward.Plan(candidates, outcomes, defaults)
	projection := Projection{Primaries: map[string]string{}, CostPerRunUSD: map[string]float64{}}
	mix := scenario.TierMix
	if len(mix) == 0 {
		mix = map[string]float64{"quick": 0.5, "standard": 0.4, "hard": 0.1}
	}
	total := 0.0
	for _, share := range mix {
		total += share
	}
	for _, tier := range steward.Tiers {
		runCost := 0.0
		for _, role := range steward.Roles {
			key := steward.SlotKey(role, tier)
			slot, ok := policy.Slots[key]
			if !ok || len(slot.Routes) == 0 {
				projection.Broken = append(projection.Broken, key)
				continue
			}
			projection.Primaries[key] = slot.Routes[0]
			calls := callsPerRun[role]
			if calls == 0 {
				calls = defaultCallsPerRun[role]
			}
			for _, a := range rationale.Slots[key] {
				if a.Reference == slot.Routes[0] {
					runCost += calls * a.CostPerCallUSD
				}
			}
		}
		projection.CostPerRunUSD[tier] = math.Round(runCost*10000) / 10000
		if total > 0 {
			projection.DailySpendUSD += scenario.RunsPerDay * mix[tier] / total * runCost
		}
	}
	projection.DailySpendUSD = math.Round(projection.DailySpendUSD*100) / 100
	projection.MonthlySpend = math.Round(projection.DailySpendUSD*30*100) / 100
	if scenario.DailyLimitUSD != nil {
		fits := projection.DailySpendUSD <= *scenario.DailyLimitUSD
		projection.FitsDailyLimit = &fits
	}
	return projection
}
