package durable

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"syscall"
	"testing"
	"time"

	"github.com/OlegGitH/Rori/internal/egress"
	"github.com/OlegGitH/Rori/internal/model"
	"github.com/OlegGitH/Rori/internal/modelcatalog"
	"github.com/OlegGitH/Rori/internal/provider"
	"github.com/OlegGitH/Rori/internal/providercontrol"
	"github.com/OlegGitH/Rori/internal/state"
)

type generationRepositoryFake struct {
	generation      state.Generation
	prepareErr      error
	generationErr   error
	waitErr         error
	beginErr        error
	saveErr         error
	prepared        model.Request
	prepareCalls    int
	waitCalls       int
	beginCalls      int
	retryCalls      int
	saveCalls       int
	waitReason      string
	waitAt, retryAt time.Time
	retryReason     string
	savedReason     string
	savedTerminal   bool
	plans           []state.AttemptPlan
	prices          map[string]modelcatalog.Price
	budget          *budgetFake
}

type budgetFake struct {
	tokens    bool
	remaining float64
	limit     string
	until     time.Time
}

func (f *generationRepositoryFake) PrepareGeneration(_ context.Context, _, _, _, _ string, request model.Request) error {
	f.prepareCalls++
	f.prepared = request
	if f.generation.Request.RequestID == "" {
		f.generation.Request = request
	}
	return f.prepareErr
}
func (f *generationRepositoryFake) Generation(context.Context, string, string) (state.Generation, error) {
	return f.generation, f.generationErr
}
func (f *generationRepositoryFake) SetProviderWaiting(_ context.Context, _ string, reason string, at time.Time) error {
	f.waitCalls++
	f.waitReason, f.waitAt = reason, at
	return f.waitErr
}
func (f *generationRepositoryFake) BeginAttemptOn(_ context.Context, _, _ string, plan state.AttemptPlan) (string, error) {
	f.beginCalls++
	f.plans = append(f.plans, plan)
	if f.budget != nil && (plan.EstimatedUSD > f.budget.remaining || f.budget.tokens) {
		limit := &state.BudgetError{Limit: f.budget.limit, LimitUSD: 1, Until: f.budget.until}
		if f.budget.tokens {
			limit.LimitUSD, limit.LimitTokens = 0, 1000
		}
		return "", limit
	}
	return "attempt-1", f.beginErr
}
func (f *generationRepositoryFake) ModelPrices(_ context.Context, references []string) (map[string]state.RoutePrice, error) {
	prices := map[string]state.RoutePrice{}
	for _, reference := range references {
		prices[reference] = state.RoutePrice{Price: f.prices[reference], Priced: true}
	}
	return prices, nil
}
func (f *generationRepositoryFake) SaveGenerationRetry(_ context.Context, _, _, _ string, reason string, at time.Time) error {
	f.retryCalls++
	f.retryReason, f.retryAt = reason, at
	return f.saveErr
}
func (f *generationRepositoryFake) SaveGeneration(_ context.Context, _, _, _ string, response *model.Response, reason string, terminal bool) error {
	f.saveCalls++
	f.savedReason, f.savedTerminal = reason, terminal
	if response != nil {
		copy := *response
		f.generation.Response = &copy
		f.generation.Status = "completed"
	}
	return f.saveErr
}

type generationClientFake struct {
	response     model.Response
	err          error
	calls        int
	request      model.Request
	credentialID string
	respond      func(context.Context, model.Request) (model.Response, error)
}

func (f *generationClientFake) Respond(ctx context.Context, request model.Request) (model.Response, error) {
	f.calls++
	f.request = request
	if f.respond != nil {
		return f.respond(ctx, request)
	}
	return f.response, f.err
}
func (f *generationClientFake) CredentialID() string { return f.credentialID }

type generationLeaseFake struct {
	released bool
	recorded []bool
}

func (f *generationLeaseFake) Release(context.Context)          { f.released = true }
func (f *generationLeaseFake) Record(_ context.Context, v bool) { f.recorded = append(f.recorded, v) }

type generationControlFake struct {
	lease                            providercontrol.Lease
	err                              error
	calls                            int
	org, credential, provider, model string
}

func (f *generationControlFake) Acquire(_ context.Context, org, credential, providerName, modelName string) (providercontrol.Lease, error) {
	f.calls++
	f.org, f.credential, f.provider, f.model = org, credential, providerName, modelName
	return f.lease, f.err
}

func generationRun() state.Run {
	return state.Run{ID: "run-1", Config: state.Config{Model: "openai::standard", RoleModels: map[string]string{"research": "perplexity::sonar"}, ReasoningEffort: "max"}}
}

func generationTestRuntime(repository generationRepository, client model.Client) generationRuntime {
	return generationRuntime{
		repository: repository,
		model:      func(context.Context, string) (model.Client, error) { return client, nil },
		now:        func() time.Time { return time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC) },
		timeout:    func(string, model.Request) time.Duration { return time.Second },
	}
}

func TestFreezeGenerationRequestIsStableAndPreservesExplicitEffort(t *testing.T) {
	run := generationRun()
	first := freezeGenerationRequest(run, "manager/00", "jarvis", model.Request{})
	second := freezeGenerationRequest(run, "manager/00", "jarvis", model.Request{})
	other := freezeGenerationRequest(run, "manager/01", "jarvis", model.Request{})
	if first.RequestID == "" || first.RequestID != second.RequestID || first.RequestID == other.RequestID || first.ReasoningEffort != "max" {
		t.Fatalf("request IDs/effort: first=%+v second=%+v other=%+v", first, second, other)
	}
	specialist := freezeGenerationRequest(run, "work", "engineering", model.Request{})
	if specialist.ReasoningEffort != "medium" {
		t.Fatalf("fallback specialist effort = %q", specialist.ReasoningEffort)
	}
	explicit := freezeGenerationRequest(run, "work", "engineering", model.Request{ReasoningEffort: "high"})
	if explicit.ReasoningEffort != "high" {
		t.Fatalf("explicit effort = %q", explicit.ReasoningEffort)
	}
}

func TestGenerationSelectionAndTimeouts(t *testing.T) {
	run := generationRun()
	if got := generationModelReference(run, "research"); got != "perplexity::sonar" {
		t.Fatal(got)
	}
	if got := generationModelReference(run, "critic"); got != "openai::standard" {
		t.Fatal(got)
	}
	if got := generationTimeout("jarvis", model.Request{Tools: []model.Tool{{Name: "work"}}}); got != 90*time.Second {
		t.Fatal(got)
	}
	if got := generationTimeout("engineering", model.Request{}); got != 120*time.Second {
		t.Fatal(got)
	}
	if got := generationTimeout("jarvis", model.Request{}); got != 180*time.Second {
		t.Fatal(got)
	}
}

func TestProviderFailureClassification(t *testing.T) {
	transient := provider.NewHTTPError("openai", http.StatusTooManyRequests, "request", http.Header{"Retry-After": []string{"7"}}, []byte(`{"error":{"code":"rate_limit"}}`))
	classified := classifyProviderFailure(transient)
	if !classified.transient || classified.delay != 7*time.Second {
		t.Fatalf("429 classification=%+v", classified)
	}
	auth := provider.NewHTTPError("openai", http.StatusUnauthorized, "", nil, []byte(`{"error":{"code":"invalid_api_key"}}`))
	if classified = classifyProviderFailure(auth); classified.transient || classified.delay != 2*time.Second {
		t.Fatalf("auth classification=%+v", classified)
	}
	if classified = classifyProviderFailure(io.ErrUnexpectedEOF); !classified.transient {
		t.Fatalf("EOF classification=%+v", classified)
	}
	if classified = classifyProviderFailure(errors.New("invalid report")); classified.transient {
		t.Fatalf("terminal classification=%+v", classified)
	}
	// A refusal by the egress transport arrives inside a url.Error, which is
	// otherwise a retryable network error.
	blocked := fmt.Errorf("OpenAI request: %w", &url.Error{Op: "Post", URL: "https://evil.test", Err: &egress.BlockedError{Host: "evil.test"}})
	if classified = classifyProviderFailure(blocked); classified.transient {
		t.Fatalf("egress classification=%+v", classified)
	}
}

func TestGenerationReusesSavedResponseOnRedelivery(t *testing.T) {
	saved := model.Response{ID: "saved-response", Status: "completed"}
	repository := &generationRepositoryFake{generation: state.Generation{Response: &saved, Status: "completed"}}
	client := &generationClientFake{}
	runtime := generationTestRuntime(repository, client)
	for range 2 {
		response, err := runtime.execute(context.Background(), generationRun(), "manager/00", "jarvis", "", model.Request{})
		if err != nil || response.ID != saved.ID {
			t.Fatalf("response=%+v err=%v", response, err)
		}
	}
	if client.calls != 0 || repository.beginCalls != 0 || repository.prepareCalls != 2 {
		t.Fatalf("calls: model=%d begin=%d prepare=%d", client.calls, repository.beginCalls, repository.prepareCalls)
	}
}

func TestSuccessfulGenerationIsPersistedOnceAndThenReused(t *testing.T) {
	repository := &generationRepositoryFake{generation: state.Generation{Status: "pending"}}
	client := &generationClientFake{response: model.Response{ID: "provider-response", Status: "completed"}, credentialID: "credential-1"}
	lease := &generationLeaseFake{}
	control := &generationControlFake{lease: lease}
	runtime := generationTestRuntime(repository, client)
	runtime.control = control
	ctx := state.WithOrganization(context.Background(), "organization-1")
	for range 2 {
		response, err := runtime.execute(ctx, generationRun(), "manager/00", "jarvis", "", model.Request{})
		if err != nil || response.ID != "provider-response" {
			t.Fatalf("response=%+v err=%v", response, err)
		}
	}
	if client.calls != 1 || repository.beginCalls != 1 || repository.saveCalls != 1 {
		t.Fatalf("calls: model=%d begin=%d save=%d", client.calls, repository.beginCalls, repository.saveCalls)
	}
	if control.org != "organization-1" || control.credential != "credential-1" || control.provider != "openai" || control.model != "standard" {
		t.Fatalf("lease identity=%+v", control)
	}
	if !lease.released || len(lease.recorded) != 1 || lease.recorded[0] {
		t.Fatalf("lease released=%v records=%v", lease.released, lease.recorded)
	}
}

func TestProviderBackpressureWaitsWithoutConsumingAttempt(t *testing.T) {
	repository := &generationRepositoryFake{generation: state.Generation{Status: "pending"}}
	client := &generationClientFake{}
	control := &generationControlFake{err: &providercontrol.BackpressureError{Reason: "circuit open", Delay: 9 * time.Second}}
	runtime := generationTestRuntime(repository, client)
	runtime.control = control
	_, err := runtime.execute(state.WithOrganization(context.Background(), "org"), generationRun(), "manager/00", "jarvis", "", model.Request{})
	if err == nil || repository.waitCalls != 1 || repository.beginCalls != 0 || client.calls != 0 {
		t.Fatalf("err=%v wait=%d begin=%d model=%d", err, repository.waitCalls, repository.beginCalls, client.calls)
	}
	if got := repository.waitAt.Sub(runtime.now()); got != 9*time.Second {
		t.Fatalf("wait delay=%v", got)
	}
}

func TestTransientAndTerminalProviderFailuresPersistDifferentStates(t *testing.T) {
	t.Run("transient 429", func(t *testing.T) {
		repository := &generationRepositoryFake{generation: state.Generation{Status: "pending"}}
		client := &generationClientFake{err: provider.NewHTTPError("openai", 429, "request", http.Header{"Retry-After": []string{"5"}}, nil)}
		lease := &generationLeaseFake{}
		runtime := generationTestRuntime(repository, client)
		runtime.control = &generationControlFake{lease: lease}
		_, err := runtime.execute(state.WithOrganization(context.Background(), "org"), generationRun(), "manager/00", "jarvis", "", model.Request{})
		if err == nil || repository.retryCalls != 1 || repository.saveCalls != 0 || repository.retryAt.Sub(runtime.now()) != 5*time.Second {
			t.Fatalf("err=%v retry=%d save=%d delay=%v", err, repository.retryCalls, repository.saveCalls, repository.retryAt.Sub(runtime.now()))
		}
		if len(lease.recorded) != 1 || !lease.recorded[0] || !lease.released {
			t.Fatalf("lease records=%v released=%v", lease.recorded, lease.released)
		}
	})
	t.Run("terminal authentication", func(t *testing.T) {
		repository := &generationRepositoryFake{generation: state.Generation{Status: "pending"}}
		client := &generationClientFake{err: provider.NewHTTPError("openai", 401, "", nil, []byte(`{"error":{"code":"invalid_api_key"}}`))}
		runtime := generationTestRuntime(repository, client)
		_, err := runtime.execute(context.Background(), generationRun(), "manager/00", "jarvis", "", model.Request{})
		if err == nil || repository.retryCalls != 0 || repository.saveCalls != 1 || !repository.savedTerminal {
			t.Fatalf("err=%v retry=%d save=%d terminal=%v", err, repository.retryCalls, repository.saveCalls, repository.savedTerminal)
		}
	})
}

func TestCancellationLeavesAttemptForRecovery(t *testing.T) {
	repository := &generationRepositoryFake{generation: state.Generation{Status: "pending"}}
	client := &generationClientFake{}
	client.err = context.Canceled
	runtime := generationTestRuntime(repository, client)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := runtime.execute(ctx, generationRun(), "manager/00", "jarvis", "", model.Request{})
	if !errors.Is(err, context.Canceled) || repository.beginCalls != 1 || repository.retryCalls != 0 || repository.saveCalls != 0 {
		t.Fatalf("err=%v begin=%d retry=%d save=%d", err, repository.beginCalls, repository.retryCalls, repository.saveCalls)
	}
}

func TestProviderTimeoutIsPersistedAsTransientRetry(t *testing.T) {
	repository := &generationRepositoryFake{generation: state.Generation{Status: "pending"}}
	client := &generationClientFake{respond: func(ctx context.Context, _ model.Request) (model.Response, error) {
		<-ctx.Done()
		return model.Response{}, ctx.Err()
	}}
	runtime := generationTestRuntime(repository, client)
	runtime.timeout = func(string, model.Request) time.Duration { return time.Millisecond }
	_, err := runtime.execute(context.Background(), generationRun(), "manager/00", "jarvis", "", model.Request{})
	if err == nil || repository.retryCalls != 1 || repository.saveCalls != 0 || repository.retryAt.Sub(runtime.now()) != 2*time.Second {
		t.Fatalf("err=%v retry=%d save=%d delay=%v", err, repository.retryCalls, repository.saveCalls, repository.retryAt.Sub(runtime.now()))
	}
}

func TestGenerationConstructionAndCheckpointFailuresAreTerminalOrClassified(t *testing.T) {
	run := generationRun()
	failed := &generationRepositoryFake{generation: state.Generation{Status: "failed", Error: "previous terminal failure"}}
	runtime := generationTestRuntime(failed, &generationClientFake{})
	if _, err := runtime.execute(context.Background(), run, "manager/00", "jarvis", "", model.Request{}); err == nil {
		t.Fatal("saved terminal failure was ignored")
	}
	repository := &generationRepositoryFake{generation: state.Generation{Status: "pending"}}
	runtime = generationTestRuntime(repository, nil)
	runtime.model = func(context.Context, string) (model.Client, error) { return nil, errors.New("credential invalid") }
	if _, err := runtime.execute(context.Background(), run, "manager/00", "jarvis", "", model.Request{}); err == nil || repository.beginCalls != 0 {
		t.Fatalf("factory err=%v begin=%d", err, repository.beginCalls)
	}
	repository.beginErr = state.ErrAttempts
	runtime.model = func(context.Context, string) (model.Client, error) { return &generationClientFake{}, nil }
	if _, err := runtime.execute(context.Background(), run, "manager/00", "jarvis", "", model.Request{}); err == nil {
		t.Fatal("attempt exhaustion was ignored")
	}
}

func TestSpecialistResponseValidationRejectsMalformedAndExecutableOutput(t *testing.T) {
	message := func(text string) model.Response {
		return model.Response{Output: []json.RawMessage{json.RawMessage(`{"type":"message","content":[{"type":"output_text","text":` + string(mustJSON(text)) + `}]}`)}}
	}
	valid := `{"summary":"Done","findings":[],"evidence":[],"uncertainties":[],"follow_ups":[]}`
	report, err := parseSpecialistResponse(message(valid))
	if err != nil || report.Summary != "Done" {
		t.Fatalf("report=%+v err=%v", report, err)
	}
	for name, response := range map[string]model.Response{
		"malformed JSON": message(`{"summary":`),
		"invalid report": message(`{"summary":"","findings":[],"evidence":[],"uncertainties":[],"follow_ups":[]}`),
		"tool call":      {Output: []json.RawMessage{json.RawMessage(`{"type":"function_call","call_id":"call-1","name":"forbidden","arguments":"{}"}`)}},
		"refusal":        {Output: []json.RawMessage{json.RawMessage(`{"type":"message","content":[{"type":"refusal","text":"no"}]}`)}},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := parseSpecialistResponse(response); err == nil {
				t.Fatal("invalid response accepted")
			}
		})
	}
}

func mustJSON(value string) []byte {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return data
}

func TestGenerationPersistsCredentialReferenceBeforeCallingProvider(t *testing.T) {
	repository := &generationRepositoryFake{}
	client := &generationClientFake{credentialID: "vault-credential-reference", response: model.Response{ID: "response", Status: "completed"}}
	runtime := generationTestRuntime(repository, client)
	if _, e := runtime.execute(context.Background(), generationRun(), "step", "jarvis", "", model.Request{}); e != nil {
		t.Fatal(e)
	}
	if len(repository.plans) != 1 || repository.plans[0].CredentialRef != client.credentialID {
		t.Fatal(repository.plans)
	}
	if _, e := runtime.execute(context.Background(), generationRun(), "step", "jarvis", "", model.Request{}); e != nil {
		t.Fatal(e)
	}
	if client.calls != 1 || len(repository.plans) != 1 {
		t.Fatal("checkpoint duplicated provider call or provenance")
	}
}

// A URL transport error implements Temporary even when its wrapped DNS error
// returns false. It must still use the bounded transport retry path.
func TestProviderTransportFailureUsesRetryCheckpoint(t *testing.T) {
	for name, cause := range map[string]error{
		"dns":                &net.DNSError{Err: "no such host", Name: "provider.invalid", IsNotFound: true},
		"connection_refused": &net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED},
	} {
		t.Run(name, func(t *testing.T) {
			repository := &generationRepositoryFake{generation: state.Generation{Status: "pending"}}
			client := &generationClientFake{err: fmt.Errorf("provider request: %w", &url.Error{Op: "Post", URL: "https://provider.invalid", Err: cause})}
			runtime := generationTestRuntime(repository, client)
			_, err := runtime.execute(context.Background(), generationRun(), "manager/00", "jarvis", "", model.Request{})
			if err == nil || repository.retryCalls != 1 || repository.saveCalls != 0 || repository.savedTerminal || client.calls != 1 || repository.beginCalls != 1 {
				t.Fatalf("err=%v retry=%d saved=%d terminal=%v providerCalls=%d attempts=%d", err, repository.retryCalls, repository.saveCalls, repository.savedTerminal, client.calls, repository.beginCalls)
			}
		})
	}
}

func TestProviderHTTPFailureKeepsAuthorityOverTransportWrapper(t *testing.T) {
	for name, failure := range map[string]error{
		"authentication": provider.NewHTTPError("openai", 401, "", nil, nil),
		"billing":        provider.NewHTTPError("openai", 429, "", nil, []byte(`{"error":{"code":"insufficient_quota"}}`)),
	} {
		t.Run(name, func(t *testing.T) {
			repository := &generationRepositoryFake{generation: state.Generation{Status: "pending"}}
			runtime := generationTestRuntime(repository, &generationClientFake{err: &url.Error{Op: "Post", URL: "https://provider.invalid", Err: failure}})
			_, err := runtime.execute(context.Background(), generationRun(), "manager/00", "jarvis", "", model.Request{})
			if err == nil || repository.retryCalls != 0 || repository.saveCalls != 1 || !repository.savedTerminal {
				t.Fatalf("err=%v retry=%d saved=%d terminal=%v", err, repository.retryCalls, repository.saveCalls, repository.savedTerminal)
			}
		})
	}
}
