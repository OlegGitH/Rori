package steward

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/OlegGitH/Rori/internal/modelcatalog"
	"github.com/OlegGitH/Rori/internal/state"
)

func candidate(reference string, input, output float64) Candidate {
	providerName, _, _ := strings.Cut(reference, "::")
	return Candidate{Reference: reference, Price: modelcatalog.Price{InputPerM: input, OutputPerM: output}, Priced: true, FunctionTools: modelcatalog.FunctionTools(providerName), Mode: "auto", Status: "available"}
}

// scored is evidence for a specialist slot: n reviewed jobs with a mean score.
func scored(reference, role, tier string, jobs int, mean float64) state.RouteOutcome {
	return state.RouteOutcome{Reference: reference, Role: role, Tier: tier, Attempts: jobs * 2, Completed: jobs * 2, Jobs: jobs, JobsCompleted: jobs, Scored: jobs, ScoreSum: mean * float64(jobs)}
}

// With equal evidence of similar quality, quick work goes to the cheaper
// route and hard work to the better one.
func TestPlanTradesQualityForCostByTier(t *testing.T) {
	frontier, economy := candidate("openai::frontier", 4, 20), candidate("google-gemini::economy", .3, 2.5)
	var outcomes []state.RouteOutcome
	for _, tier := range Tiers {
		outcomes = append(outcomes, scored("openai::frontier", "engineering", tier, 20, 8.6), scored("google-gemini::economy", "engineering", tier, 20, 7.8))
	}
	policy, rationale := Plan([]Candidate{frontier, economy}, outcomes, nil)
	if got := policy.Slots["engineering/quick"].Routes; got[0] != "google-gemini::economy" || got[1] != "openai::frontier" {
		t.Fatalf("quick routes=%v", got)
	}
	if got := policy.Slots["engineering/hard"].Routes; got[0] != "openai::frontier" {
		t.Fatalf("hard routes=%v rationale=%+v", got, rationale.Slots["engineering/hard"])
	}
	if policy.Slots["engineering/hard"].Explore != nil {
		t.Fatal("hard work must not explore")
	}
}

// Evidence moves the choice away from the configured default.
func TestPlanLearnsFromCriticScores(t *testing.T) {
	configured, better := candidate("anthropic::configured", 3, 15), candidate("openai::better", 3, 15)
	defaults := Defaults{"engineering/standard": {"anthropic::configured"}}
	policy, _ := Plan([]Candidate{configured, better}, nil, defaults)
	if policy.Slots["engineering/standard"].Routes[0] != "anthropic::configured" {
		t.Fatal("without evidence the configured default must lead")
	}
	outcomes := []state.RouteOutcome{scored("anthropic::configured", "engineering", "standard", 15, 5.5), scored("openai::better", "engineering", "standard", 15, 8.5)}
	policy, _ = Plan([]Candidate{configured, better}, outcomes, defaults)
	if policy.Slots["engineering/standard"].Routes[0] != "openai::better" {
		t.Fatalf("routes=%v", policy.Slots["engineering/standard"].Routes)
	}
	// Failing jobs lower quality even when completed jobs score well.
	failing := scored("openai::better", "engineering", "standard", 15, 8.5)
	failing.Jobs, failing.JobsCompleted = 30, 15
	policy, _ = Plan([]Candidate{configured, better}, []state.RouteOutcome{scored("anthropic::configured", "engineering", "standard", 15, 7.5), failing}, defaults)
	if policy.Slots["engineering/standard"].Routes[0] != "anthropic::configured" {
		t.Fatalf("unreliable route was preferred: %v", policy.Slots["engineering/standard"].Routes)
	}
}

func TestPlanHonorsOperatorModesHealthAndCapabilities(t *testing.T) {
	preferred := candidate("anthropic::preferred", 15, 75)
	preferred.Mode = "preferred"
	disabled := candidate("openai::disabled", .1, .1)
	disabled.Mode = "disabled"
	exhausted := candidate("openai::exhausted", .1, .2)
	exhausted.Status = "exhausted"
	noTools := candidate("mistral::cheap", .05, .05)
	unavailable := candidate("groq::fast", .01, .01)
	unavailable.Status = "unavailable"
	policy, rationale := Plan([]Candidate{preferred, disabled, exhausted, noTools, unavailable, candidate("openai::normal", 2, 8)}, nil, nil)
	jarvis := policy.Slots["jarvis/standard"].Routes
	if jarvis[0] != "anthropic::preferred" || jarvis[len(jarvis)-1] != "openai::exhausted" {
		t.Fatalf("jarvis routes=%v", jarvis)
	}
	for _, reference := range jarvis {
		if reference == "openai::disabled" || reference == "mistral::cheap" || reference == "groq::fast" {
			t.Fatalf("ineligible route %s in jarvis slot", reference)
		}
	}
	research := policy.Slots["research/quick"].Routes
	if research[0] != "anthropic::preferred" || !strings.Contains(strings.Join(research, ","), "mistral::cheap") {
		t.Fatalf("specialists may use routes without function tools: %v", research)
	}
	reasons := map[string]string{}
	for _, a := range rationale.Slots["jarvis/standard"] {
		reasons[a.Reference] = a.Reason
	}
	if reasons["openai::disabled"] != "disabled by operator" || reasons["mistral::cheap"] != "the executive requires function tools" || reasons["openai::exhausted"] != "standby: quota exhausted" {
		t.Fatalf("reasons=%v", reasons)
	}
}

func TestPlanExploresUnderSampledAffordableRoutes(t *testing.T) {
	known, fresh, pricey := candidate("openai::known", 2, 8), candidate("anthropic::fresh", 3, 15), candidate("anthropic::pricey", 60, 300)
	policy, _ := Plan([]Candidate{known, fresh, pricey}, []state.RouteOutcome{scored("openai::known", "research", "standard", 20, 7)}, nil)
	slot := policy.Slots["research/standard"]
	if slot.Routes[0] != "openai::known" || strings.Join(slot.Explore, ",") != "anthropic::fresh" {
		t.Fatalf("slot=%+v", slot)
	}
	explored := 0
	for i := 0; i < 1000; i++ {
		routes, pick := Choose(policy, "research", "standard", fmt.Sprintf("run-%d", i), 0.1)
		if pick != "" {
			explored++
			if routes[0] != pick || len(routes) != len(slot.Routes) {
				t.Fatalf("explored routes=%v", routes)
			}
		}
	}
	if explored < 60 || explored > 140 {
		t.Fatalf("explored %d of 1000 at rate 0.1", explored)
	}
	first, _ := Choose(policy, "research", "standard", "same-seed", 0.1)
	second, _ := Choose(policy, "research", "standard", "same-seed", 0.1)
	if strings.Join(first, ",") != strings.Join(second, ",") {
		t.Fatal("routing is not deterministic for a seed")
	}
	if _, pick := Choose(policy, "research", "standard", "x", 0); pick != "" {
		t.Fatal("zero rate explored")
	}
	if routes, _ := Choose(policy, "nobody", "standard", "x", 1); routes != nil {
		t.Fatal("unknown slot returned routes")
	}
}

func TestStatusFromOutcomesAndProbes(t *testing.T) {
	now := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	at := func(minutes int) *time.Time { value := now.Add(time.Duration(minutes) * time.Minute); return &value }
	yes, no := true, false
	for name, test := range map[string]struct {
		outcomes []state.RouteOutcome
		probeAt  *time.Time
		probeOK  *bool
		want     string
	}{
		"no evidence":        {nil, nil, nil, "unknown"},
		"healthy":            {[]state.RouteOutcome{{Attempts: 10, Completed: 10, RecentAttempts: 4}}, nil, nil, "available"},
		"recent quota":       {[]state.RouteOutcome{{Attempts: 3, LastQuotaAt: at(-5), LastSuccessAt: at(-60)}}, nil, nil, "exhausted"},
		"quota then success": {[]state.RouteOutcome{{Attempts: 3, LastQuotaAt: at(-20), LastSuccessAt: at(-2)}}, nil, nil, "available"},
		"old quota":          {[]state.RouteOutcome{{Attempts: 3, LastQuotaAt: at(-90)}}, nil, nil, "available"},
		"failing":            {[]state.RouteOutcome{{Attempts: 6, RecentAttempts: 4, RecentFailures: 2}}, nil, nil, "degraded"},
		"probe recovered":    {[]state.RouteOutcome{{Attempts: 3, LastQuotaAt: at(-10)}}, at(-1), &yes, "available"},
		"probe failed":       {[]state.RouteOutcome{{Attempts: 3}}, at(-1), &no, "exhausted"},
	} {
		t.Run(name, func(t *testing.T) {
			if got, _ := Status(test.outcomes, test.probeAt, test.probeOK, now); got != test.want {
				t.Fatalf("status=%s want %s", got, test.want)
			}
		})
	}
}

type repositoryFake struct {
	profiles     []state.ModelProfile
	outcomes     []state.RouteOutcome
	connected    map[string]bool
	observations []state.ModelObservation
	policies     []any
	budget       state.BudgetStatus
	alerts       map[string]bool
}

func (f *repositoryFake) ModelProfiles(context.Context) ([]state.ModelProfile, error) {
	return f.profiles, nil
}
func (f *repositoryFake) ModelOutcomes(context.Context, time.Time) ([]state.RouteOutcome, error) {
	return f.outcomes, nil
}
func (f *repositoryFake) ProviderConnected(_ context.Context, name string) (bool, error) {
	return f.connected[name], nil
}
func (f *repositoryFake) SaveModelObservations(_ context.Context, observations []state.ModelObservation) error {
	f.observations = observations
	return nil
}
func (f *repositoryFake) PublishModelPolicy(_ context.Context, policy, _ any) (state.ModelPolicyRecord, bool, error) {
	f.policies = append(f.policies, policy)
	return state.ModelPolicyRecord{Version: int64(len(f.policies))}, true, nil
}
func (f *repositoryFake) Budget(context.Context) (state.BudgetStatus, error) { return f.budget, nil }
func (f *repositoryFake) RecordBudgetAlert(_ context.Context, key string, _ map[string]any) (bool, error) {
	if f.alerts[key] {
		return false, nil
	}
	f.alerts[key] = true
	return true, nil
}

func TestCycleObservesProbesPublishesAndAlerts(t *testing.T) {
	now := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	quotaAt := now.Add(-5 * time.Minute)
	daily, monthly := 10.0, 100.0
	repository := &repositoryFake{
		profiles:  []state.ModelProfile{{Reference: "anthropic::claude-sonnet-4-6", Mode: "auto"}},
		outcomes:  []state.RouteOutcome{{Reference: "anthropic::claude-sonnet-4-6", Role: "engineering", Tier: "standard", Attempts: 4, LastQuotaAt: &quotaAt}},
		connected: map[string]bool{"anthropic": true},
		budget: state.BudgetStatus{Configured: true, SpentTodayUSD: 8.5, SpentMonthUSD: 20,
			Settings: state.BudgetSettings{DailyUSD: &daily, MonthlyUSD: &monthly, ProviderMonthlyUSD: map[string]float64{"anthropic": 15}}, ProviderMonthUSD: map[string]float64{"anthropic": 16}},
		alerts: map[string]bool{},
	}
	probed := []string{}
	config := Config{
		Defaults:             Defaults{"jarvis/standard": {"gpt-5.6-terra"}, "engineering/standard": {"anthropic::claude-sonnet-4-6"}},
		EnvironmentProviders: map[string]bool{"openai": true},
		Probe: func(_ context.Context, reference string) error {
			probed = append(probed, reference)
			return errors.New("still out of credits")
		},
	}
	result, err := Cycle(context.Background(), repository, config, now)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(probed, ",") != "anthropic::claude-sonnet-4-6" || result.Probes != 1 || !result.Published {
		t.Fatalf("probed=%v result=%+v", probed, result)
	}
	status := map[string]state.ModelObservation{}
	for _, o := range repository.observations {
		status[o.Reference] = o
	}
	if status["anthropic::claude-sonnet-4-6"].Status != "exhausted" || status["anthropic::claude-sonnet-4-6"].ProbeOK == nil {
		t.Fatalf("anthropic observation=%+v", status["anthropic::claude-sonnet-4-6"])
	}
	if status["openai::gpt-5.6-terra"].Status != "unknown" || status["google-gemini::gemini-3.5-flash-lite"].Reference != "" {
		t.Fatalf("environment provider must be connected and unconnected built-ins skipped: %+v", status)
	}
	policy := repository.policies[0].(Policy)
	if routes := policy.Slots["engineering/standard"].Routes; routes[0] == "anthropic::claude-sonnet-4-6" {
		t.Fatalf("exhausted route kept as primary: %v", routes)
	}
	if strings.Join(result.Alerts, ",") != "daily:2026-10-01:80,anthropic monthly:2026-10:80,anthropic monthly:2026-10:100" {
		t.Fatalf("alerts=%v", result.Alerts)
	}
	again, err := Cycle(context.Background(), repository, Config{Defaults: config.Defaults, EnvironmentProviders: config.EnvironmentProviders}, now)
	if err != nil || len(again.Alerts) != 0 || again.Probes != 0 {
		t.Fatalf("second cycle alerts=%v probes=%d err=%v", again.Alerts, again.Probes, err)
	}
}
