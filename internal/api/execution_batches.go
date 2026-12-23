package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/OlegGitH/Rori/internal/state"
)

func (s *Server) executionBatches(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		data, err := s.Store.ExecutionBatches(r.Context())
		s.respond(w, r, data, err, 200)
		return
	}
	p, ok := principalFrom(r.Context())
	if !ok || !hasPermission(p, "execute") {
		write(w, 403, map[string]string{"error": "execute permission is required"})
		return
	}
	var in state.BatchInput
	if err := decode(w, r, &in); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	in.Key = r.Header.Get("Idempotency-Key")
	data, err := s.Store.CreateExecutionBatch(r.Context(), in)
	s.respond(w, r, data, err, 201)
}
func (s *Server) controlExecutionBatch(w http.ResponseWriter, r *http.Request) {
	p, ok := principalFrom(r.Context())
	if !ok || !hasPermission(p, "execute") {
		write(w, 403, map[string]string{"error": "execute permission is required"})
		return
	}
	if err := s.Store.ControlExecutionBatch(r.Context(), r.PathValue("id"), r.PathValue("action")); err != nil {
		s.respond(w, r, nil, err, 0)
		return
	}
	data, err := s.Store.ExecutionBatch(r.Context(), r.PathValue("id"))
	s.respond(w, r, data, err, 200)
}

// ServeExecutionBatches resumes from PostgreSQL on every API start. Replicas
// may discover the same task; transactional admission and a stable key fence duplicates.
// Temporal owns the admitted run; this loop never invokes a model itself.
func (s *Server) ServeExecutionBatches(ctx context.Context) {
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	for {
		if err := s.TickExecutionBatches(ctx); err != nil && ctx.Err() == nil && s.Log != nil {
			s.Log.Error("execution_batch.tick", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
func (s *Server) TickExecutionBatches(ctx context.Context) error {
	organizations, err := s.Store.OrganizationIDs(ctx)
	if err != nil {
		return err
	}
	var failures []error
	for _, org := range organizations {
		scoped := state.WithOrganization(ctx, org)
		batches, e := s.Store.PendingExecutionBatches(scoped)
		if e != nil {
			failures = append(failures, e)
			continue
		}
		for _, batch := range batches {
			if batch.Status != "running" && !(batch.Status == "paused" && batch.DeadlineAt != nil) {
				continue
			}
			if e = s.tickExecutionBatch(scoped, batch); e != nil {
				failures = append(failures, e)
			}
		}
	}
	return errors.Join(failures...)
}
func (s *Server) tickExecutionBatch(ctx context.Context, batch state.ExecutionBatch) error {
	ctx = state.WithActor(ctx, "user:"+batch.CreatedBy)
	work, err := s.Store.NextBatchWork(ctx, batch.ID)
	if err != nil || work == "" {
		return err
	}
	user, err := s.Store.User(ctx, batch.CreatedBy)
	if err != nil && !errors.Is(err, state.ErrNotFound) {
		return err
	}
	if errors.Is(err, state.ErrNotFound) || user.Status != "active" || (user.Role != "admin" && user.Role != "operator") {
		return s.Store.BatchAdmissionError(ctx, batch.ID)
	}
	ctx = context.WithValue(ctx, principalKey{}, principalFor(user, "execution_policy", batch.ID))
	allowed, err := s.batchRateAllowed(ctx)
	if err != nil || !allowed {
		return err
	}
	_, err = s.submitRun(ctx, state.Submit{BatchID: batch.ID, WorkID: work, Key: "execution-batch/" + batch.ID + "/" + work})
	if err == nil {
		return nil
	}
	var conflict *state.Conflict
	var budget *state.BudgetError
	if errors.As(err, &conflict) || errors.As(err, &budget) || errors.Is(err, state.ErrInvalid) || errors.Is(err, state.ErrNotFound) {
		// Another replica may have won admission or an operator may have paused it.
		// Reconcile first; capacity/provider configuration failures pause for inspection.
		current, e := s.Store.ExecutionBatch(ctx, batch.ID)
		if e != nil {
			return e
		}
		if current.Status != "running" {
			return nil
		}
		for _, item := range current.Items {
			if item.WorkID == work && item.RunID != nil {
				return nil
			}
		}
		return s.Store.BatchAdmissionError(ctx, batch.ID)
	}
	return err // Infrastructure failures retry on the next tick without losing state.
}

// Queue admissions use the same distributed principal/organization quotas as HTTP submissions.
func (s *Server) batchRateAllowed(ctx context.Context) (bool, error) {
	if s.Limiter == nil {
		return true, nil
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://internal/v1/runs", nil)
	if err != nil {
		return false, err
	}
	for _, limit := range requestPolicies(request) {
		result, err := s.Limiter.Allow(ctx, limit.key, limit.policy)
		if err != nil {
			return false, err
		}
		if !result.Allowed {
			return false, s.Store.RecordRateLimitRejection(ctx, "execution_batch."+limit.policy.Name, limit.key)
		}
	}
	return true, nil
}
