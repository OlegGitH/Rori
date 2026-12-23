package durable

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/OlegGitH/Rori/internal/model"
	"github.com/OlegGitH/Rori/internal/modelcatalog"
	"github.com/OlegGitH/Rori/internal/provider"
	"github.com/OlegGitH/Rori/internal/state"
	"go.temporal.io/sdk/temporal"
)

// routeRepositoryFake applies route decisions to the shared generation fake
// the way PostgreSQL does: a switch moves the route and resets attempts; a
// park returns to the primary route and records the wake-up time.
type routeRepositoryFake struct {
	repository *generationRepositoryFake
	switches   []string
	parked     []string
	parkedAt   time.Time
}

func (f *routeRepositoryFake) SwitchGenerationRoute(_ context.Context, _, _, _ string, from, to int, reason string) error {
	f.switches = append(f.switches, fmt.Sprintf("%d->%d", from, to))
	f.repository.generation.FallbackIndex, f.repository.generation.Attempts = to, 0
	return nil
}

func (f *routeRepositoryFake) ParkGeneration(_ context.Context, _, step, _, reason string, until time.Time) error {
	f.parked = append(f.parked, step+": "+reason)
	f.parkedAt = until
	f.repository.generation.FallbackIndex, f.repository.generation.Attempts = 0, 0
	return nil
}

func recoveryRun() state.Run {
	return state.Run{ID: "run-1", Config: state.Config{Model: "openai::primary", FallbackModels: map[string][]string{"jarvis": {"anthropic::backup", "google-gemini::last"}}}}
}

// routedRuntime returns one client per route so a test can see which route
// answered each attempt.
func routedRuntime(repository *generationRepositoryFake, clients map[string]*generationClientFake) (generationRuntime, *routeRepositoryFake) {
	routes := &routeRepositoryFake{repository: repository}
	runtime := generationTestRuntime(repository, nil)
	runtime.model = func(_ context.Context, reference string) (model.Client, error) {
		if client, ok := clients[reference]; ok {
			return client, nil
		}
		return nil, errors.New("route is not connected")
	}
	runtime.routes = routes
	return runtime, routes
}

func quotaError(name string) error {
	return provider.NewHTTPError(name, http.StatusTooManyRequests, "", nil, []byte(`{"error":{"code":"insufficient_quota"}}`))
}

func TestModelChainPutsPrimaryFirst(t *testing.T) {
	chain := modelChain(recoveryRun(), "jarvis")
	if strings.Join(chain, ",") != "openai::primary,anthropic::backup,google-gemini::last" {
		t.Fatalf("chain=%v", chain)
	}
	if chain := modelChain(recoveryRun(), "critic"); len(chain) != 1 {
		t.Fatalf("role without fallbacks: %v", chain)
	}
}

// Exhausted quota on the primary route fails over to the next route in the
// same activity; the reasoning of the primary model is not replayed.
func TestExhaustedQuotaFailsOverToNextRoute(t *testing.T) {
	repository := &generationRepositoryFake{generation: state.Generation{Status: "pending"}}
	primary := &generationClientFake{err: quotaError("openai")}
	backup := &generationClientFake{response: model.Response{ID: "backup-response", Status: "completed"}}
	runtime, routes := routedRuntime(repository, map[string]*generationClientFake{"openai::primary": primary, "anthropic::backup": backup})
	input := []json.RawMessage{model.Message("user", "hi"), json.RawMessage(`{"type":"reasoning","encrypted_content":"x"}`)}
	response, err := runtime.execute(context.Background(), recoveryRun(), "manager/00", "jarvis", "", model.Request{Input: input})
	if err != nil || response.ID != "backup-response" {
		t.Fatalf("response=%+v err=%v", response, err)
	}
	if strings.Join(routes.switches, ",") != "0->1" || len(routes.parked) != 0 || primary.calls != 1 || backup.calls != 1 {
		t.Fatalf("switches=%v parked=%v primary=%d backup=%d", routes.switches, routes.parked, primary.calls, backup.calls)
	}
	if len(backup.request.Input) != 1 {
		t.Fatalf("fallback route received reasoning items: %s", backup.request.Input)
	}
}

// When every route is exhausted, the step parks: the run waits for quota
// instead of failing, and the workflow learns which step to wait for.
func TestExhaustedQuotaOnEveryRouteParksStep(t *testing.T) {
	repository := &generationRepositoryFake{generation: state.Generation{Status: "pending"}}
	clients := map[string]*generationClientFake{
		"openai::primary":     {err: quotaError("openai")},
		"anthropic::backup":   {err: quotaError("anthropic")},
		"google-gemini::last": {err: quotaError("google-gemini")},
	}
	runtime, routes := routedRuntime(repository, clients)
	_, err := runtime.execute(context.Background(), recoveryRun(), "manager/03", "jarvis", "", model.Request{})
	var applicationErr *temporal.ApplicationError
	if !errors.As(err, &applicationErr) || applicationErr.Type() != ExhaustedErrorType || applicationErr.NonRetryable() == false {
		t.Fatalf("err=%v", err)
	}
	var step string
	if detailErr := applicationErr.Details(&step); detailErr != nil || step != "manager/03" {
		t.Fatalf("parked step detail=%q err=%v", step, detailErr)
	}
	if strings.Join(routes.switches, ",") != "0->1,1->2" || len(routes.parked) != 1 || routes.parkedAt.Sub(runtime.now()) != providerParkDelay {
		t.Fatalf("switches=%v parked=%v at=%v", routes.switches, routes.parked, routes.parkedAt)
	}
	if repository.generation.FallbackIndex != 0 {
		t.Fatalf("parked step did not return to its primary route")
	}
}

// Repeated transient failures on the final attempt of a route are treated as
// exhaustion, so rate-limit storms move to another route instead of failing.
func TestTransientFailureOnFinalAttemptFailsOver(t *testing.T) {
	repository := &generationRepositoryFake{generation: state.Generation{Status: "pending", Attempts: maxGenerationAttempts - 1}}
	primary := &generationClientFake{err: provider.NewHTTPError("openai", http.StatusServiceUnavailable, "", nil, nil)}
	backup := &generationClientFake{response: model.Response{ID: "ok", Status: "completed"}}
	runtime, routes := routedRuntime(repository, map[string]*generationClientFake{"openai::primary": primary, "anthropic::backup": backup})
	if _, err := runtime.execute(context.Background(), recoveryRun(), "manager/00", "jarvis", "", model.Request{}); err != nil {
		t.Fatal(err)
	}
	if strings.Join(routes.switches, ",") != "0->1" || repository.retryCalls != 0 {
		t.Fatalf("switches=%v retries=%d", routes.switches, repository.retryCalls)
	}
}

// An earlier transient failure keeps its normal retry and attempt budget.
func TestTransientFailureBeforeFinalAttemptRetriesSameRoute(t *testing.T) {
	repository := &generationRepositoryFake{generation: state.Generation{Status: "pending"}}
	primary := &generationClientFake{err: provider.NewHTTPError("openai", http.StatusServiceUnavailable, "", nil, nil)}
	runtime, routes := routedRuntime(repository, map[string]*generationClientFake{"openai::primary": primary})
	if _, err := runtime.execute(context.Background(), recoveryRun(), "manager/00", "jarvis", "", model.Request{}); err == nil {
		t.Fatal("transient failure was not returned for retry")
	}
	if len(routes.switches) != 0 || repository.retryCalls != 1 {
		t.Fatalf("switches=%v retries=%d", routes.switches, repository.retryCalls)
	}
}

// A request too large for the model is saved as a limit failure and reported
// with a distinct type, so the caller can compact and retry a new step.
func TestContextOverflowIsReportedAsLimit(t *testing.T) {
	for name, callErr := range map[string]error{
		"provider overflow": provider.NewHTTPError("openai", http.StatusBadRequest, "", nil, []byte(`{"error":{"code":"context_length_exceeded"}}`)),
		"output limit":      fmt.Errorf("Anthropic: %w", model.ErrOutputLimit),
	} {
		t.Run(name, func(t *testing.T) {
			repository := &generationRepositoryFake{generation: state.Generation{Status: "pending"}}
			runtime, routes := routedRuntime(repository, map[string]*generationClientFake{"openai::primary": {err: callErr}})
			_, err := runtime.execute(context.Background(), recoveryRun(), "tool/00/00/work/t00", "jarvis", "", model.Request{})
			if !isLimit(err) || !repository.savedTerminal || !strings.HasPrefix(repository.savedReason, limitReasonPrefix) || len(routes.switches) != 0 {
				t.Fatalf("err=%v terminal=%v reason=%q switches=%v", err, repository.savedTerminal, repository.savedReason, routes.switches)
			}
			repository.generation.Status, repository.generation.Error = "failed", repository.savedReason
			if _, err = runtime.execute(context.Background(), recoveryRun(), "tool/00/00/work/t00", "jarvis", "", model.Request{}); !isLimit(err) {
				t.Fatalf("saved limit failure was not reported as a limit on redelivery: %v", err)
			}
		})
	}
}

// Without routes (V1/V2 runs) exhausted quota stays a terminal failure.
func TestLegacyRuntimeKeepsQuotaTerminal(t *testing.T) {
	repository := &generationRepositoryFake{generation: state.Generation{Status: "pending"}}
	runtime := generationTestRuntime(repository, &generationClientFake{err: quotaError("openai")})
	_, err := runtime.execute(context.Background(), recoveryRun(), "manager/00", "jarvis", "", model.Request{})
	if err == nil || !repository.savedTerminal {
		t.Fatalf("err=%v terminal=%v", err, repository.savedTerminal)
	}
}

// A route whose provider cannot be constructed is skipped.
func TestUnavailableRouteIsSkipped(t *testing.T) {
	repository := &generationRepositoryFake{generation: state.Generation{Status: "pending"}}
	backup := &generationClientFake{response: model.Response{ID: "ok", Status: "completed"}}
	runtime, routes := routedRuntime(repository, map[string]*generationClientFake{"anthropic::backup": backup})
	if _, err := runtime.execute(context.Background(), recoveryRun(), "manager/00", "jarvis", "", model.Request{}); err != nil {
		t.Fatal(err)
	}
	if strings.Join(routes.switches, ",") != "0->1" || backup.calls != 1 {
		t.Fatalf("switches=%v backup=%d", routes.switches, backup.calls)
	}
}

func budgetRepository(remaining float64) *generationRepositoryFake {
	return &generationRepositoryFake{generation: state.Generation{Status: "pending"},
		prices: map[string]modelcatalog.Price{"openai::primary": {InputPerM: 10, OutputPerM: 50}, "anthropic::backup": {InputPerM: 1, OutputPerM: 5}, "google-gemini::last": {InputPerM: .1, OutputPerM: .4}},
		budget: &budgetFake{remaining: remaining, limit: "daily", until: time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC)}}
}

// A call that does not fit the budget moves to the cheapest later route
// whose estimate fits, without calling the expensive route.
func TestBudgetDowngradesToCheapestLaterRoute(t *testing.T) {
	repository := budgetRepository(0.01)
	primary := &generationClientFake{}
	last := &generationClientFake{response: model.Response{ID: "cheap", Status: "completed"}}
	runtime, routes := routedRuntime(repository, map[string]*generationClientFake{"openai::primary": primary, "anthropic::backup": {}, "google-gemini::last": last})
	response, err := runtime.execute(context.Background(), recoveryRun(), "manager/00", "jarvis", "", model.Request{Input: []json.RawMessage{model.Message("user", "hi")}})
	if err != nil || response.ID != "cheap" {
		t.Fatalf("response=%+v err=%v", response, err)
	}
	if strings.Join(routes.switches, ",") != "0->2" || primary.calls != 0 || last.calls != 1 {
		t.Fatalf("switches=%v primary=%d last=%d", routes.switches, primary.calls, last.calls)
	}
	if plan := repository.plans[len(repository.plans)-1]; plan.ModelRef != "google-gemini::last" || plan.EstimatedUSD <= 0 || plan.EstimatedTokens <= 4096 {
		t.Fatalf("admitted plan=%+v", plan)
	}
}

// When no later route is cheaper the step parks until the limit resets;
// the workflow waits on the parked step.
func TestBudgetParksWhenNothingFits(t *testing.T) {
	repository := budgetRepository(0)
	runtime, routes := routedRuntime(repository, map[string]*generationClientFake{"openai::primary": {}, "anthropic::backup": {}, "google-gemini::last": {}})
	_, err := runtime.execute(context.Background(), recoveryRun(), "manager/01", "jarvis", "", model.Request{})
	var applicationErr *temporal.ApplicationError
	if !errors.As(err, &applicationErr) || applicationErr.Type() != ExhaustedErrorType || !strings.HasPrefix(applicationErr.Message(), "budget_exhausted: daily") {
		t.Fatalf("err=%v", err)
	}
	if strings.Join(routes.switches, ",") != "0->2" || len(routes.parked) != 1 || !routes.parkedAt.Equal(repository.budget.until) {
		t.Fatalf("switches=%v parked=%v at=%v", routes.switches, routes.parked, routes.parkedAt)
	}
}

// A token limit is not helped by a cheaper route; the step parks for an
// operator and is rechecked daily.
func TestRunTokenLimitParksWithoutDowngrade(t *testing.T) {
	repository := budgetRepository(100)
	repository.budget.tokens, repository.budget.until = true, time.Time{}
	runtime, routes := routedRuntime(repository, map[string]*generationClientFake{"openai::primary": {}})
	if _, err := runtime.execute(context.Background(), recoveryRun(), "manager/00", "jarvis", "", model.Request{}); err == nil {
		t.Fatal("token limit did not stop the call")
	}
	if len(routes.switches) != 0 || len(routes.parked) != 1 || routes.parkedAt.Sub(runtime.now()) != 24*time.Hour {
		t.Fatalf("switches=%v parked=%v at=%v", routes.switches, routes.parked, routes.parkedAt)
	}
}

// V1/V2 runs stop at a budget limit.
func TestLegacyRuntimeStopsAtBudget(t *testing.T) {
	repository := budgetRepository(0)
	runtime := generationTestRuntime(repository, &generationClientFake{})
	runtime.model = func(context.Context, string) (model.Client, error) { return &generationClientFake{}, nil }
	_, err := runtime.execute(context.Background(), recoveryRun(), "manager/00", "jarvis", "", model.Request{})
	var applicationErr *temporal.ApplicationError
	if !errors.As(err, &applicationErr) || !applicationErr.NonRetryable() || !errors.Is(err, state.ErrBudget) && !strings.Contains(err.Error(), "budget") {
		t.Fatalf("err=%v", err)
	}
}

func TestEstimateAttemptBoundsCallCost(t *testing.T) {
	request := model.Request{Instructions: strings.Repeat("i", 400), Input: []json.RawMessage{model.Message("user", strings.Repeat("x", 3600))}}
	plan := estimateAttempt("anthropic::claude-sonnet-4-6", state.RoutePrice{Price: modelcatalog.Price{InputPerM: 3, OutputPerM: 15}}, request)
	if plan.ModelRef != "anthropic::claude-sonnet-4-6" || plan.EstimatedTokens < 1000+4096 || plan.EstimatedTokens > 1100+4096 {
		t.Fatalf("plan=%+v", plan)
	}
	want := (float64(plan.EstimatedTokens-4096)*3 + 4096*15) / 1_000_000
	if diff := plan.EstimatedUSD - want; diff > 1e-9 || diff < -1e-9 {
		t.Fatalf("estimate=%v want %v", plan.EstimatedUSD, want)
	}
	if openai := estimateAttempt("gpt-4.1", state.RoutePrice{}, model.Request{}); openai.ModelRef != "openai::gpt-4.1" || openai.EstimatedTokens != 8193 {
		t.Fatalf("openai plan=%+v", openai)
	}
}
