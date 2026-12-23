package durable

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"

	"github.com/OlegGitH/Rori/internal/domain"
	"github.com/OlegGitH/Rori/internal/egress"
	"github.com/OlegGitH/Rori/internal/model"
	"github.com/OlegGitH/Rori/internal/modelcatalog"
	"github.com/OlegGitH/Rori/internal/provider"
	"github.com/OlegGitH/Rori/internal/providercontrol"
	"github.com/OlegGitH/Rori/internal/state"
	"go.temporal.io/sdk/temporal"
)

type generationRepository interface {
	PrepareGeneration(context.Context, string, string, string, string, model.Request) error
	Generation(context.Context, string, string) (state.Generation, error)
	SetProviderWaiting(context.Context, string, string, time.Time) error
	BeginAttemptOn(context.Context, string, string, state.AttemptPlan) (string, error)
	ModelPrices(context.Context, []string) (map[string]state.RoutePrice, error)
	SaveGenerationRetry(context.Context, string, string, string, string, time.Time) error
	SaveGeneration(context.Context, string, string, string, *model.Response, string, bool) error
}

// routeRepository persists recovery decisions of resumable runs: switching
// to a fallback route and parking a step until quota returns.
type routeRepository interface {
	SwitchGenerationRoute(context.Context, string, string, string, int, int, string) error
	ParkGeneration(context.Context, string, string, string, string, time.Time) error
}

type generationRuntime struct {
	repository generationRepository
	model      func(context.Context, string) (model.Client, error)
	control    providercontrol.Control
	now        func() time.Time
	timeout    func(string, model.Request) time.Duration
	// routes enables failover, parking, and limit recovery. V1/V2 runs leave
	// it nil, which keeps a provider failure final for the step.
	routes routeRepository
	// faults lists active chaos drills; a faulted route behaves as if its
	// quota were exhausted. Only resumable runs are subject to drills.
	faults func(context.Context) ([]state.Fault, error)
}

const (
	// ExhaustedErrorType marks a parked step. The workflow waits for the park
	// to end and then repeats the activity, which resumes at the checkpoint.
	ExhaustedErrorType = "provider_exhausted"
	// LimitErrorType marks a request too large for the model. The caller
	// retries the step under a new name with a compacted context.
	LimitErrorType        = "limit_exceeded"
	limitReasonPrefix     = "limit_exceeded: "
	providerParkDelay     = 15 * time.Minute
	maxGenerationAttempts = 3
)

type providerFailure struct {
	transient bool
	delay     time.Duration
}

func (a *Activities) generate(ctx context.Context, run state.Run, step, role, jobID string, request model.Request) (model.Response, error) {
	runtime := generationRuntime{
		repository: a.Store,
		model:      a.Model,
		control:    a.ProviderControl,
		now:        func() time.Time { return time.Now().UTC() },
		timeout:    generationTimeout,
	}
	return runtime.execute(ctx, run, step, role, jobID, request)
}

func (r generationRuntime) execute(ctx context.Context, run state.Run, step, role, jobID string, request model.Request) (model.Response, error) {
	request = freezeGenerationRequest(run, step, role, request)
	if err := r.repository.PrepareGeneration(ctx, run.ID, step, role, jobID, request); err != nil {
		return model.Response{}, classify(err)
	}
	chain := []string{generationModelReference(run, role)}
	if r.routes != nil {
		chain = modelChain(run, role)
	}
	for {
		checkpoint, err := r.repository.Generation(ctx, run.ID, step)
		if err != nil {
			return model.Response{}, classify(err)
		}
		if checkpoint.Response != nil {
			return *checkpoint.Response, nil
		}
		if checkpoint.Status == "failed" {
			if r.routes != nil && strings.HasPrefix(checkpoint.Error, limitReasonPrefix) {
				return model.Response{}, limitError(checkpoint.Error)
			}
			return model.Response{}, terminal(errors.New(checkpoint.Error))
		}
		route := checkpoint.FallbackIndex
		if route < 0 || route >= len(chain) {
			route = 0
		}
		response, again, err := r.attempt(ctx, run, step, role, chain, route, checkpoint)
		if !again {
			return response, err
		}
	}
}

// attempt performs one provider call on the selected route. again reports
// that the checkpoint moved to another route and should be re-read.
func (r generationRuntime) attempt(ctx context.Context, run state.Run, step, role string, chain []string, route int, checkpoint state.Generation) (response model.Response, again bool, err error) {
	reference := chain[route]
	if r.routes != nil && r.faults != nil {
		faults, err := r.faults(ctx)
		if err != nil {
			return model.Response{}, false, classify(err)
		}
		if fault, down := state.FaultFor(faults, reference); down {
			reason := fmt.Sprintf("quota: chaos drill %s takes %s down", fault.Ref, reference)
			if route+1 < len(chain) {
				return model.Response{}, true, r.failover(ctx, run.ID, step, "", route, route+1, reason)
			}
			parkReason := ExhaustedErrorType + ": chaos drill " + fault.Ref + " takes every route down"
			if err = r.routes.ParkGeneration(ctx, run.ID, step, "", parkReason, fault.EndsAt); err != nil {
				return model.Response{}, false, classify(err)
			}
			return model.Response{}, false, temporal.NewNonRetryableApplicationError(parkReason, ExhaustedErrorType, nil, step)
		}
	}
	client, err := r.model(ctx, reference)
	if err != nil {
		if r.routes != nil && route+1 < len(chain) {
			return model.Response{}, true, r.failover(ctx, run.ID, step, "", route, route+1, "unavailable: "+err.Error())
		}
		return model.Response{}, false, terminal(err)
	}
	lease, err := r.acquireProviderLease(ctx, run.ID, reference, client)
	if err != nil {
		return model.Response{}, false, err
	}
	if lease != nil {
		defer lease.Release(context.WithoutCancel(ctx))
	}
	prices, err := r.repository.ModelPrices(ctx, chain)
	if err != nil {
		return model.Response{}, false, classify(err)
	}
	plan := estimateAttempt(reference, prices[reference], checkpoint.Request)
	if identified, ok := client.(interface{ CredentialID() string }); ok {
		plan.CredentialRef = identified.CredentialID()
	}
	token, err := r.repository.BeginAttemptOn(ctx, run.ID, step, plan)
	var limit *state.BudgetError
	if errors.As(err, &limit) {
		return r.overBudget(ctx, run.ID, step, chain, route, prices, checkpoint.Request, limit)
	}
	if err != nil {
		if r.routes != nil && errors.Is(err, state.ErrAttempts) && route+1 < len(chain) {
			return model.Response{}, true, r.failover(ctx, run.ID, step, "", route, route+1, "attempts: "+err.Error())
		}
		return model.Response{}, false, classify(err)
	}
	request := checkpoint.Request
	if route > 0 {
		// Reasoning items are bound to the model that produced them.
		request.Input = model.WithoutReasoning(request.Input)
	}
	callCtx, cancel := context.WithTimeout(ctx, r.timeout(role, request))
	defer cancel()
	response, callErr := client.Respond(callCtx, request)
	if callErr != nil {
		if r.routes != nil && ctx.Err() == nil {
			if again, handled, err := r.recover(ctx, run.ID, step, token, chain, route, checkpoint.Attempts+1, lease, callErr); handled {
				return model.Response{}, again, err
			}
		}
		return model.Response{}, false, r.persistFailure(ctx, run.ID, step, token, lease, callErr)
	}
	if lease != nil {
		lease.Record(context.WithoutCancel(ctx), false)
	}
	if err = r.repository.SaveGeneration(ctx, run.ID, step, token, &response, "", false); err != nil {
		return model.Response{}, false, classify(err)
	}
	return response, false, nil
}

// recover handles failures that a resumable run survives without losing the
// step: oversized requests, exhausted quota, and repeated transient failures
// on the final attempt of a route.
func (r generationRuntime) recover(ctx context.Context, runID, step, token string, chain []string, route, attempt int, lease providercontrol.Lease, callErr error) (again, handled bool, err error) {
	failure := classifyProviderFailure(callErr)
	if model.LimitExceeded(callErr) {
		if lease != nil {
			lease.Record(context.WithoutCancel(ctx), false)
		}
		reason := limitReasonPrefix + callErr.Error()
		if err = r.repository.SaveGeneration(ctx, runID, step, token, nil, reason, true); err != nil {
			return false, true, classify(err)
		}
		return false, true, limitError(reason)
	}
	if !model.Exhausted(callErr) && !(failure.transient && attempt >= maxGenerationAttempts) {
		return false, false, nil
	}
	if lease != nil {
		lease.Record(context.WithoutCancel(ctx), failure.transient)
	}
	reason := "transient: " + callErr.Error()
	if model.Exhausted(callErr) {
		reason = "quota: " + callErr.Error()
	}
	if route+1 < len(chain) {
		return true, true, r.failover(ctx, runID, step, token, route, route+1, reason)
	}
	reason = ExhaustedErrorType + ": " + callErr.Error()
	if err = r.routes.ParkGeneration(ctx, runID, step, token, reason, r.now().Add(providerParkDelay)); err != nil {
		return false, true, classify(err)
	}
	return false, true, temporal.NewNonRetryableApplicationError(reason, ExhaustedErrorType, nil, step)
}

func (r generationRuntime) failover(ctx context.Context, runID, step, token string, from, to int, reason string) error {
	return classify(r.routes.SwitchGenerationRoute(ctx, runID, step, token, from, to, reason))
}

// overBudget handles a call that does not fit a budget. A resumable run
// moves the step to the cheapest later route whose estimate is lower; when
// none exists the step parks until the limit resets or an operator raises
// it. Without routes (V1/V2) the limit stops the step.
func (r generationRuntime) overBudget(ctx context.Context, runID, step string, chain []string, route int, prices map[string]state.RoutePrice, request model.Request, limit *state.BudgetError) (model.Response, bool, error) {
	if r.routes == nil {
		return model.Response{}, false, terminal(limit)
	}
	if limit.LimitTokens == 0 {
		current := estimateAttempt(chain[route], prices[chain[route]], request).EstimatedUSD
		best, bestUSD := -1, current
		for i := route + 1; i < len(chain); i++ {
			if estimate := estimateAttempt(chain[i], prices[chain[i]], request).EstimatedUSD; estimate < bestUSD {
				best, bestUSD = i, estimate
			}
		}
		if best > 0 {
			reason := fmt.Sprintf("budget: %s; downgrading from $%.4f to $%.4f per call", limit.Error(), current, bestUSD)
			return model.Response{}, true, r.failover(ctx, runID, step, "", route, best, reason)
		}
	}
	until := limit.Until
	if until.IsZero() {
		// Only an operator lifts a run limit; recheck daily meanwhile.
		until = r.now().Add(24 * time.Hour)
	}
	reason := "budget_exhausted: " + limit.Error()
	if err := r.routes.ParkGeneration(ctx, runID, step, "", reason, until); err != nil {
		return model.Response{}, false, classify(err)
	}
	return model.Response{}, false, temporal.NewNonRetryableApplicationError(reason, ExhaustedErrorType, nil, step)
}

// estimateAttempt bounds the cost of one call before it is made: roughly four
// bytes per input token and the adapter's full output cap.
func estimateAttempt(reference string, price state.RoutePrice, request model.Request) state.AttemptPlan {
	size := len(request.Instructions)
	for _, item := range request.Input {
		size += len(item)
	}
	if len(request.Tools) > 0 {
		size += len(encode(request.Tools))
	}
	normalized := modelcatalog.Normalize(reference)
	providerName, _, _ := strings.Cut(normalized, "::")
	input, output := int64(size/4+1), modelcatalog.MaxOutputTokens(providerName)
	return state.AttemptPlan{ModelRef: normalized, EstimatedUSD: price.Cost(input, output), EstimatedTokens: input + output}
}

func limitError(reason string) error {
	return temporal.NewNonRetryableApplicationError(reason, LimitErrorType, nil)
}

// modelChain lists the frozen routes for role: the primary route first, then
// the configured fallbacks without duplicates.
func modelChain(run state.Run, role string) []string {
	chain := []string{generationModelReference(run, role)}
	for _, reference := range run.Config.FallbackModels[role] {
		// Configurations are frozen without duplicates; skipping one here
		// would shift fallback_index away from its frozen route.
		if len(chain) < 9 {
			chain = append(chain, reference)
		}
	}
	return chain
}

func freezeGenerationRequest(run state.Run, step, role string, request model.Request) model.Request {
	digest := sha256.Sum256([]byte(run.ID + ":" + step))
	request.RequestID = "jv_" + hex.EncodeToString(digest[:16])
	if request.ReasoningEffort != "" {
		return request
	}
	request.ReasoningEffort = run.Config.ReasoningEffort
	if role != "jarvis" && run.Config.RoleModels[role] == "" && request.ReasoningEffort == "max" {
		request.ReasoningEffort = "medium"
	}
	return request
}

func generationModelReference(run state.Run, role string) string {
	if selected := run.Config.RoleModels[role]; selected != "" {
		return selected
	}
	return run.Config.Model
}

func generationTimeout(role string, request model.Request) time.Duration {
	if role == "jarvis" && len(request.Tools) == 0 {
		return 180 * time.Second
	}
	if role != "jarvis" {
		return 120 * time.Second
	}
	return 90 * time.Second
}

func (r generationRuntime) acquireProviderLease(ctx context.Context, runID, modelReference string, client model.Client) (providercontrol.Lease, error) {
	if r.control == nil {
		return nil, nil
	}
	providerName, modelName, err := provider.ParseReference(modelReference)
	if err != nil {
		return nil, terminal(err)
	}
	credentialID := "environment:" + providerName
	if identified, ok := client.(interface{ CredentialID() string }); ok && identified.CredentialID() != "" {
		credentialID = identified.CredentialID()
	}
	lease, err := r.control.Acquire(ctx, state.OrganizationID(ctx), credentialID, providerName, modelName)
	if err == nil {
		return lease, nil
	}
	delay := retryDelay(err)
	if waitErr := r.repository.SetProviderWaiting(ctx, runID, err.Error(), r.now().Add(delay)); waitErr != nil {
		return nil, classify(waitErr)
	}
	return nil, temporal.NewApplicationErrorWithOptions(err.Error(), "provider_backpressure", temporal.ApplicationErrorOptions{NextRetryDelay: delay})
}

func (r generationRuntime) persistFailure(ctx context.Context, runID, step, token string, lease providercontrol.Lease, callErr error) error {
	failure := classifyProviderFailure(callErr)
	if lease != nil {
		lease.Record(context.WithoutCancel(ctx), failure.transient)
	}
	// A worker interruption leaves the fenced attempt for recovery. The expired
	// attempt is marked interrupted by the next successful BeginAttempt call.
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var err error
	if failure.transient {
		err = r.repository.SaveGenerationRetry(ctx, runID, step, token, callErr.Error(), r.now().Add(failure.delay))
	} else {
		err = r.repository.SaveGeneration(ctx, runID, step, token, nil, callErr.Error(), true)
	}
	if err != nil {
		return classify(err)
	}
	if !failure.transient {
		return terminal(callErr)
	}
	return temporal.NewApplicationErrorWithOptions(callErr.Error(), "provider_transient", temporal.ApplicationErrorOptions{NextRetryDelay: failure.delay})
}

func classifyProviderFailure(err error) providerFailure {
	transient := false
	var providerErr *provider.Error
	var networkErr net.Error
	var temporaryErr interface{ Temporary() bool }
	if errors.Is(err, egress.ErrBlocked) {
		// The egress transport refuses inside the url.Error that would otherwise
		// read as a network failure; a retry cannot pass the same rules.
		transient = false
	} else if errors.As(err, &providerErr) {
		// Explicit HTTP authentication/billing classifications remain authoritative,
		// even if a caller wraps them in a transport error.
		transient = providerErr.Temporary()
	} else if errors.As(err, &networkErr) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		// url.Error and DNS/connection errors can report Temporary=false despite
		// an unavailable network. Use the existing bounded transport retry path.
		transient = true
	} else if errors.As(err, &temporaryErr) {
		transient = temporaryErr.Temporary()
	}
	return providerFailure{transient: transient, delay: retryDelay(err)}
}

func retryDelay(err error) time.Duration {
	delay := 2 * time.Second
	var delayed interface{ RetryAfter() time.Duration }
	if errors.As(err, &delayed) && delayed.RetryAfter() > delay {
		delay = delayed.RetryAfter()
	}
	return delay
}

func parseSpecialistResponse(response model.Response) (domain.Report, error) {
	text, calls, err := response.Parse()
	if err != nil {
		return domain.Report{}, err
	}
	if len(calls) > 0 {
		return domain.Report{}, errors.New("specialist attempted an unauthorized tool")
	}
	var report domain.Report
	if err = strict(text, &report); err != nil {
		return domain.Report{}, fmt.Errorf("invalid specialist report: %w", err)
	}
	if err = report.Validate(); err != nil {
		return domain.Report{}, fmt.Errorf("invalid specialist report: %w", err)
	}
	return report, nil
}
