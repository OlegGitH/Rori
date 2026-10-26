package engine

import (
	"agentreconcile/internal/domain"
	"agentreconcile/internal/postgres"
	"agentreconcile/internal/provider"
	"context"
	"errors"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"log/slog"
	"math/rand/v2"
	"time"
)

var ErrCrash = errors.New("injected worker interruption")

type Worker struct {
	Store                   *postgres.Store
	Providers               map[string]provider.Adapter
	Owner                   string
	Lease, Timeout, Backoff time.Duration
	Poll                    time.Duration
	Concurrency             int
	Hook                    func(string, domain.Claim) error
	Counter                 metric.Int64Counter
	Latency                 metric.Float64Histogram
	Log                     *slog.Logger
}

func (w *Worker) boundary(stage string, c domain.Claim) error {
	if w.Hook != nil {
		return w.Hook(stage, c)
	}
	return nil
}
func (w *Worker) count(ctx context.Context, phase, provider, outcome string) {
	if w.Counter != nil {
		w.Counter.Add(ctx, 1, metric.WithAttributes(attribute.String("phase", phase), attribute.String("provider", provider), attribute.String("outcome", outcome)))
	}
}
func (w *Worker) log() *slog.Logger {
	if w.Log != nil {
		return w.Log
	}
	return slog.New(slog.DiscardHandler)
}

// Step claims at most one due operation and performs one execute or verify phase.
// Provider I/O happens between two short transactions, never inside one.
func (w *Worker) Step(ctx context.Context) (bool, error) {
	c, e := w.Store.Claim(ctx, w.Owner, w.Lease)
	if e != nil || c == nil {
		return false, e
	}
	if c.Operation.State == domain.Manual {
		w.log().Info("operation escalated", "operation_id", c.Operation.ID, "correlation_id", c.Operation.Input.CorrelationID, "reason", "budget or deadline exhausted")
		return true, nil
	}
	adapter, ok := w.Providers[c.Operation.Input.Provider]
	if !ok {
		return true, errors.New("configured provider missing")
	}
	if e = w.boundary("before_"+c.Phase, *c); e != nil {
		return true, e
	}
	ctx = otel.GetTextMapPropagator().Extract(ctx, propagation.MapCarrier(c.Operation.TraceContext))
	callCtx, cancel := context.WithTimeout(ctx, w.Timeout)
	defer cancel()
	callCtx, span := otel.Tracer("agentreconcile").Start(callCtx, c.Phase)
	defer span.End()
	span.SetAttributes(attribute.String("operation.id", c.Operation.ID), attribute.String("provider", c.Operation.Input.Provider))
	started := time.Now()
	if c.Phase == "execute" {
		result := adapter.Execute(callCtx, c.Operation, c.AttemptID)
		outcome := result.Category
		if result.Transport != domain.TransportResponse {
			outcome = result.Transport
		} else if outcome == "" {
			outcome = "ok"
		}
		w.count(ctx, c.Phase, c.Operation.Input.Provider, outcome)
		if e = w.boundary("after_execute", *c); e != nil {
			return true, e
		}
		w.log().Info("attempt finished", "operation_id", c.Operation.ID, "correlation_id", c.Operation.Input.CorrelationID, "attempt", c.Operation.Attempts, "transport", result.Transport, "http_status", result.HTTPStatus, "category", result.Category)
		return true, w.Store.FinishExecution(ctx, *c, result, max(w.delay(c.Operation.Attempts), result.RetryAfter))
	}
	attempts, e := w.Store.Attempts(ctx, c.Operation.TenantID, c.Operation.ID)
	if e != nil {
		return true, e
	}
	evidence := adapter.Verify(callCtx, c.Operation, attempts)
	w.count(ctx, c.Phase, c.Operation.Input.Provider, map[bool]string{true: "ok", false: evidence.Category}[evidence.Category == ""])
	decision := domain.Decide(c.Operation, attempts, adapter.Capabilities(), evidence, time.Now().UTC())
	if e = w.boundary("after_verify", *c); e != nil {
		return true, e
	}
	if w.Latency != nil {
		w.Latency.Record(callCtx, time.Since(started).Seconds())
	}
	w.log().Info("verification decided", "operation_id", c.Operation.ID, "correlation_id", c.Operation.Input.CorrelationID, "state", decision.State, "action", decision.Action, "evidence_source", evidence.Source)
	return true, w.Store.FinishVerification(ctx, *c, evidence, decision, max(w.delay(c.Operation.Checks), evidence.RetryAfter))
}
func (w *Worker) delay(attempt int) time.Duration {
	if w.Backoff <= 0 {
		return 0
	}
	n := min(max(attempt-1, 0), 6)
	base := min(w.Backoff*time.Duration(1<<n), time.Minute)
	return base/2 + time.Duration(rand.Int64N(int64(base/2)+1))
}

// Run executes Concurrency bounded loops until ctx is cancelled. Shutdown stops
// new claims; a step already in flight finishes, bounded by its lease.
func (w *Worker) Run(ctx context.Context) error {
	n := max(w.Concurrency, 1)
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	done := make(chan struct{}, n)
	for i := 0; i < n; i++ {
		go func() {
			defer func() { done <- struct{}{} }()
			if e := w.loop(ctx); e != nil {
				cancel(e)
			}
		}()
	}
	for i := 0; i < n; i++ {
		<-done
	}
	if e := context.Cause(ctx); !errors.Is(e, context.Canceled) {
		return e
	}
	return nil
}
func (w *Worker) loop(ctx context.Context) error {
	poll := w.Poll
	if poll <= 0 {
		poll = 200 * time.Millisecond
	}
	failures := 0
	for ctx.Err() == nil {
		step, cancel := context.WithTimeout(context.WithoutCancel(ctx), w.Lease)
		did, e := w.Step(step)
		cancel()
		wait := time.Duration(0)
		switch {
		case errors.Is(e, ErrCrash):
			return e
		case errors.Is(e, domain.ErrStale):
			// Another owner or an operator action fenced this claim; its result was discarded.
			w.log().Info("claim fenced; result discarded")
		case e != nil:
			failures++
			wait = min(poll*time.Duration(1<<min(failures, 5)), 10*time.Second)
			w.log().Warn("worker step failed", "error", e.Error(), "consecutive_failures", failures)
		default:
			failures = 0
		}
		if !did && wait == 0 {
			wait = poll
		}
		if wait > 0 {
			timer := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				timer.Stop()
			case <-timer.C:
			}
		}
	}
	return nil
}
