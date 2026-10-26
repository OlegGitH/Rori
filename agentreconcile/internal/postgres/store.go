package postgres

import (
	"agentreconcile/internal/domain"
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"strings"
	"time"
)

type Store struct {
	Pool         *pgxpool.Pool
	TenantFilter string
}

func Open(ctx context.Context, url string) (*Store, error) {
	p, e := newPool(ctx, url)
	if e != nil {
		return nil, e
	}
	if e = p.Ping(ctx); e != nil {
		p.Close()
		return nil, errors.New("database unavailable")
	}
	return &Store{Pool: p}, nil
}
func newPool(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, e := pgxpool.ParseConfig(url)
	if e != nil {
		return nil, errors.New("invalid database configuration")
	}
	cfg.MaxConns = 8
	return pgxpool.NewWithConfig(ctx, cfg)
}
func (s *Store) Close() { s.Pool.Close() }

const columns = `id::text,tenant_id,input,fingerprint,state,attempts,checks,version,deadline,created_at,updated_at,cancel_requested,recheck_only,allowance,trace_context`

func scan(row pgx.Row) (domain.Operation, error) {
	var o domain.Operation
	var b, carrier []byte
	e := row.Scan(&o.ID, &o.TenantID, &b, &o.Fingerprint, &o.State, &o.Attempts, &o.Checks, &o.Version, &o.Deadline, &o.CreatedAt, &o.UpdatedAt, &o.CancelRequested, &o.RecheckOnly, &o.Allowance, &carrier)
	if errors.Is(e, pgx.ErrNoRows) {
		return o, domain.ErrNotFound
	}
	if e == nil {
		e = json.Unmarshal(b, &o.Input)
		if e == nil {
			e = json.Unmarshal(carrier, &o.TraceContext)
		}
	}
	return o, e
}
func event(ctx context.Context, tx pgx.Tx, o domain.Operation, kind, actor string, data any) error {
	b, e := json.Marshal(data)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO audit_events(tenant_id,operation_id,type,actor,data) VALUES($1,$2,$3,$4,$5)`, o.TenantID, o.ID, kind, actor, b)
	return e
}
func (s *Store) Register(ctx context.Context, tenant string, in domain.Input) (domain.Operation, error) {
	in.TenantID = tenant
	normalized, e := domain.Normalize(in)
	if e != nil {
		return domain.Operation{}, e
	}
	in = normalized
	fingerprint := domain.Digest(in)
	existing, lookupErr := scan(s.Pool.QueryRow(ctx, `SELECT `+columns+` FROM operations WHERE tenant_id=$1 AND logical_key=$2`, tenant, in.Key))
	if lookupErr == nil {
		if existing.Fingerprint != fingerprint {
			return existing, domain.ErrConflict
		}
		return existing, nil
	}
	if !errors.Is(lookupErr, domain.ErrNotFound) {
		return domain.Operation{}, lookupErr
	}
	deadline := time.Now().UTC().Add(30 * time.Minute)
	if in.Deadline != "" {
		deadline, _ = time.Parse(time.RFC3339, in.Deadline)
		if deadline.Before(time.Now()) || deadline.After(time.Now().Add(24*time.Hour)) {
			return domain.Operation{}, domain.ErrInvalid
		}
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return domain.Operation{}, e
	}
	defer tx.Rollback(ctx)
	b, _ := json.Marshal(in)
	carrier := propagation.MapCarrier{}
	otel.GetTextMapPropagator().Inject(ctx, carrier)
	traceJSON, _ := json.Marshal(carrier)
	_, e = tx.Exec(ctx, `INSERT INTO operations(id,tenant_id,logical_key,input,fingerprint,state,deadline,trace_context) VALUES($1,$2,$3,$4,$5,'READY',$6,$7) ON CONFLICT(tenant_id,logical_key) DO NOTHING`, uuid.NewString(), tenant, in.Key, b, fingerprint, deadline, traceJSON)
	if e != nil {
		return domain.Operation{}, e
	}
	o, e := scan(tx.QueryRow(ctx, `SELECT `+columns+` FROM operations WHERE tenant_id=$1 AND logical_key=$2 FOR UPDATE`, tenant, in.Key))
	if e != nil {
		return o, e
	}
	if o.Fingerprint != fingerprint {
		return o, domain.ErrConflict
	}
	var count int
	e = tx.QueryRow(ctx, `SELECT count(*) FROM audit_events WHERE tenant_id=$1 AND operation_id=$2`, tenant, o.ID).Scan(&count)
	if e != nil {
		return o, e
	}
	if count == 0 {
		if e = event(ctx, tx, o, "operation_registered", in.WorkflowID, map[string]any{"state": domain.Registered, "correlation_id": in.CorrelationID}); e != nil {
			return o, e
		}
		if e = event(ctx, tx, o, "operation_ready", in.WorkflowID, map[string]any{"state": domain.Ready}); e != nil {
			return o, e
		}
	}
	return o, tx.Commit(ctx)
}
func (s *Store) Get(ctx context.Context, tenant, id string) (domain.Operation, error) {
	if _, e := uuid.Parse(id); e != nil {
		return domain.Operation{}, domain.ErrNotFound
	}
	return scan(s.Pool.QueryRow(ctx, `SELECT `+columns+` FROM operations WHERE tenant_id=$1 AND id=$2`, tenant, id))
}

// List returns the newest 100 operations, optionally restricted to one state.
func (s *Store) List(ctx context.Context, tenant string, state domain.State) ([]domain.Operation, error) {
	if state != "" && !domain.ValidState(state) {
		return nil, domain.ErrInvalid
	}
	rows, e := s.Pool.Query(ctx, `SELECT `+columns+` FROM operations WHERE tenant_id=$1 AND ($2='' OR state=$2) ORDER BY created_at DESC LIMIT 100`, tenant, string(state))
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []domain.Operation{}
	for rows.Next() {
		o, e := scan(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, o)
	}
	return out, rows.Err()
}
func (s *Store) Attempts(ctx context.Context, tenant, id string) ([]domain.Attempt, error) {
	if _, e := s.Get(ctx, tenant, id); e != nil {
		return nil, e
	}
	rows, e := s.Pool.Query(ctx, `SELECT id::text,operation_id::text,number,state,fence,started_at,completed_at,provider_request_id,transport,http_status,category FROM execution_attempts WHERE tenant_id=$1 AND operation_id=$2 ORDER BY number`, tenant, id)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []domain.Attempt{}
	for rows.Next() {
		var a domain.Attempt
		if e = rows.Scan(&a.ID, &a.OperationID, &a.Number, &a.State, &a.Fence, &a.StartedAt, &a.CompletedAt, &a.ProviderRequestID, &a.Transport, &a.HTTPStatus, &a.Category); e != nil {
			return nil, e
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
func (s *Store) Observations(ctx context.Context, tenant, id string) ([]domain.Observation, error) {
	if _, e := s.Get(ctx, tenant, id); e != nil {
		return nil, e
	}
	rows, e := s.Pool.Query(ctx, `SELECT id::text,evidence,digest,verification,confidence,collected_at FROM outcome_observations WHERE tenant_id=$1 AND operation_id=$2 ORDER BY collected_at,id`, tenant, id)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []domain.Observation{}
	for rows.Next() {
		var o domain.Observation
		var b []byte
		o.OperationID = id
		if e = rows.Scan(&o.ID, &b, &o.Digest, &o.Verification, &o.Confidence, &o.CollectedAt); e != nil {
			return nil, e
		}
		if e = json.Unmarshal(b, &o.Evidence); e != nil {
			return nil, e
		}
		out = append(out, o)
	}
	return out, rows.Err()
}
func (s *Store) Audit(ctx context.Context, tenant, id string) ([]domain.Audit, error) {
	if _, e := s.Get(ctx, tenant, id); e != nil {
		return nil, e
	}
	rows, e := s.Pool.Query(ctx, `SELECT sequence,type,actor,created_at,data FROM audit_events WHERE tenant_id=$1 AND operation_id=$2 ORDER BY sequence`, tenant, id)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []domain.Audit{}
	for rows.Next() {
		a := domain.Audit{OperationID: id}
		if e = rows.Scan(&a.Sequence, &a.Type, &a.Actor, &a.At, &a.Data); e != nil {
			return nil, e
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
func (s *Store) Decisions(ctx context.Context, tenant, id string) ([]domain.Decision, error) {
	if _, e := s.Get(ctx, tenant, id); e != nil {
		return nil, e
	}
	rows, e := s.Pool.Query(ctx, `SELECT id::text,action,state,reason,created_at FROM reconciliation_decisions WHERE tenant_id=$1 AND operation_id=$2 ORDER BY created_at,id`, tenant, id)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []domain.Decision{}
	for rows.Next() {
		d := domain.Decision{OperationID: id}
		if e = rows.Scan(&d.ID, &d.Action, &d.State, &d.Reason, &d.At); e != nil {
			return nil, e
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// Claim commits dispatch intent before any HTTP call. Expired dispatches verify;
// they never directly execute again. No transaction spans provider I/O.
func (s *Store) Claim(ctx context.Context, owner string, lease time.Duration) (*domain.Claim, error) {
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	o, e := scan(tx.QueryRow(ctx, `SELECT `+columns+` FROM operations WHERE ($1='' OR tenant_id=$1) AND state IN ('READY','RETRY_SCHEDULED','DISPATCHING','VERIFYING','UNKNOWN') AND due_at<=clock_timestamp() AND (lease_until IS NULL OR lease_until<=clock_timestamp()) ORDER BY due_at,id FOR UPDATE SKIP LOCKED LIMIT 1`, s.TenantFilter))
	if errors.Is(e, domain.ErrNotFound) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	c := &domain.Claim{Operation: o, Owner: owner, Phase: "verify"}
	next := domain.Verifying
	if o.State == domain.Ready || o.State == domain.RetryScheduled {
		if o.CancelRequested || o.RecheckOnly || o.Attempts >= o.Input.Policy.MaxAttempts || !time.Now().Before(o.Deadline) {
			next = domain.Manual
		} else {
			next = domain.Dispatching
			c.Phase = "execute"
			c.AttemptID = uuid.NewString()
			o.Attempts++
		}
	} else {
		if o.State == domain.Dispatching {
			_, e = tx.Exec(ctx, `UPDATE execution_attempts SET state='abandoned',transport='ambiguous',completed_at=clock_timestamp() WHERE operation_id=$1 AND state='started'`, o.ID)
			if e != nil {
				return nil, e
			}
			if e = event(ctx, tx, o, "attempt_became_ambiguous", owner, map[string]any{"reason": "expired dispatch lease"}); e != nil {
				return nil, e
			}
		}
		if o.Checks >= o.Input.Policy.MaxChecks+o.Allowance {
			next = domain.Manual
		} else {
			o.Checks++
		}
	}
	if !domain.CanTransition(o.State, next) && o.State != next {
		return nil, domain.ErrInvalid
	}
	e = tx.QueryRow(ctx, `UPDATE operations SET state=$2,attempts=$3,checks=$4,fence=fence+1,version=version+1,lease_owner=$5,lease_until=clock_timestamp()+($6 * interval '1 millisecond'),updated_at=clock_timestamp() WHERE id=$1 RETURNING fence,version`, o.ID, next, o.Attempts, o.Checks, owner, lease.Milliseconds()).Scan(&c.Fence, &o.Version)
	if e != nil {
		return nil, e
	}
	o.State = next
	c.Operation = o
	if c.Phase == "execute" {
		_, e = tx.Exec(ctx, `INSERT INTO execution_attempts(id,tenant_id,operation_id,number,state,fence) VALUES($1,$2,$3,$4,'started',$5)`, c.AttemptID, o.TenantID, o.ID, o.Attempts, c.Fence)
		if e != nil {
			return nil, e
		}
	}
	if e = event(ctx, tx, o, "execution_claimed", owner, map[string]any{"phase": c.Phase, "state": next, "fence": c.Fence}); e != nil {
		return nil, e
	}
	if next == domain.Manual {
		_, e = tx.Exec(ctx, `INSERT INTO reconciliation_decisions(id,tenant_id,operation_id,action,state,reason) VALUES($1,$2,$3,'manual_review','MANUAL_REVIEW','active-work budget or deadline exhausted during recovery')`, uuid.NewString(), o.TenantID, o.ID)
		if e != nil {
			return nil, e
		}
		_, e = tx.Exec(ctx, `UPDATE operations SET lease_owner=NULL,lease_until=NULL WHERE id=$1`, o.ID)
		if e != nil {
			return nil, e
		}
	}
	if c.Phase == "execute" {
		if e = event(ctx, tx, o, "attempt_started", owner, map[string]any{"attempt_id": c.AttemptID, "number": o.Attempts}); e != nil {
			return nil, e
		}
	}
	if e = tx.Commit(ctx); e != nil {
		return nil, e
	}
	return c, nil
}
func locked(ctx context.Context, tx pgx.Tx, c domain.Claim) (domain.Operation, error) {
	o, e := scan(tx.QueryRow(ctx, `SELECT `+columns+` FROM operations WHERE tenant_id=$1 AND id=$2 AND fence=$3 AND lease_owner=$4 AND lease_until>clock_timestamp() FOR UPDATE`, c.Operation.TenantID, c.Operation.ID, c.Fence, c.Owner))
	if errors.Is(e, domain.ErrNotFound) {
		return o, domain.ErrStale
	}
	return o, e
}
func (s *Store) FinishExecution(ctx context.Context, c domain.Claim, result domain.Execution, delay time.Duration) error {
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	o, e := locked(ctx, tx, c)
	if e != nil {
		return e
	}
	if o.State != domain.Dispatching {
		return domain.ErrStale
	}
	_, e = tx.Exec(ctx, `UPDATE execution_attempts SET state='finished',completed_at=clock_timestamp(),provider_request_id=$2,transport=$3,http_status=$4,category=$5 WHERE id=$1 AND fence=$6`, c.AttemptID, result.ProviderRequestID, result.Transport, result.HTTPStatus, result.Category, c.Fence)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `UPDATE operations SET state='VERIFYING',version=version+1,lease_owner=NULL,lease_until=NULL,due_at=clock_timestamp()+($2 * interval '1 millisecond'),updated_at=clock_timestamp() WHERE id=$1`, o.ID, delay.Milliseconds())
	if e != nil {
		return e
	}
	kind := "provider_response_received"
	if result.Transport != "response" {
		kind = "attempt_became_ambiguous"
	}
	if e = event(ctx, tx, o, kind, c.Owner, result); e != nil {
		return e
	}
	return tx.Commit(ctx)
}
func (s *Store) FinishVerification(ctx context.Context, c domain.Claim, evidence domain.Evidence, d domain.Decision, delay time.Duration) error {
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	o, e := locked(ctx, tx, c)
	if e != nil {
		return e
	}
	if o.State != domain.Verifying || !domain.CanTransition(o.State, d.State) {
		return domain.ErrInvalid
	}
	confidence := d.Confidence
	if confidence == "" {
		confidence = domain.ConfidenceInsufficient
	}
	b, _ := json.Marshal(evidence)
	_, e = tx.Exec(ctx, `INSERT INTO outcome_observations(id,tenant_id,operation_id,evidence,digest,verification,confidence) VALUES($1,$2,$3,$4,$5,$6,$7)`, uuid.NewString(), o.TenantID, o.ID, b, domain.Digest(evidence), d.Action, confidence)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO reconciliation_decisions(id,tenant_id,operation_id,action,state,reason) VALUES($1,$2,$3,$4,$5,$6)`, uuid.NewString(), o.TenantID, o.ID, d.Action, d.State, d.Reason)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `UPDATE operations SET state=$2,version=version+1,lease_owner=NULL,lease_until=NULL,due_at=clock_timestamp()+($3 * interval '1 millisecond'),updated_at=clock_timestamp() WHERE id=$1`, o.ID, d.State, delay.Milliseconds())
	if e != nil {
		return e
	}
	if e = event(ctx, tx, o, "verification_performed", c.Owner, map[string]any{"decision": d.Action, "state": d.State, "evidence_digest": domain.Digest(evidence)}); e != nil {
		return e
	}
	if e = outcomeEvents(ctx, tx, o, c.Owner, d); e != nil {
		return e
	}
	return tx.Commit(ctx)
}

// outcomeEvents records the decision-specific audit events named by the spec.
func outcomeEvents(ctx context.Context, tx pgx.Tx, o domain.Operation, actor string, d domain.Decision) error {
	data := map[string]any{"decision": d.Action, "state": d.State}
	switch {
	case d.State == domain.Duplicate:
		if e := event(ctx, tx, o, "duplicate_detected", actor, data); e != nil {
			return e
		}
	case d.State == domain.RetryScheduled:
		return event(ctx, tx, o, "retry_authorized", actor, data)
	}
	if domain.Terminal(d.State) {
		return event(ctx, tx, o, "operation_reconciled", actor, data)
	}
	return nil
}

// Approve applies a version-bound operator decision to an operation in
// MANUAL_REVIEW. It never contacts the provider; attestations are stored as
// operator evidence, distinct from provider evidence.
func (s *Store) Approve(ctx context.Context, tenant, id, actor string, a domain.Approval) error {
	if e := domain.ValidateApproval(a); e != nil {
		return e
	}
	if _, e := uuid.Parse(id); e != nil {
		return domain.ErrNotFound
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	o, e := scan(tx.QueryRow(ctx, `SELECT `+columns+` FROM operations WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, tenant, id))
	if e != nil {
		return e
	}
	if o.State != domain.Manual || o.Version != a.ExpectedVersion {
		return domain.ErrStale
	}
	next, allowance, recheck := domain.Verifying, o.Allowance, o.RecheckOnly
	decision := ""
	switch a.Action {
	case "recheck":
		allowance++
		recheck = true
	case "retry":
		if o.CancelRequested || o.Attempts >= o.Input.Policy.MaxAttempts || !time.Now().Before(o.Deadline) {
			return domain.ErrStale
		}
		// The new attempt gets a full verification budget; total work stays bounded
		// by max_attempts and by each approval being a human action.
		next, recheck, decision, allowance = domain.RetryScheduled, false, "retry_authorized", o.Checks
	case "attest_completed":
		next, decision = domain.Completed, "operator_attested_completed"
	case "attest_not_applied":
		next, decision = domain.NotApplied, "operator_attested_not_applied"
		if o.CancelRequested {
			next = domain.Cancelled
		}
	}
	if !domain.CanTransition(o.State, next) {
		return domain.ErrInvalid
	}
	_, e = tx.Exec(ctx, `UPDATE operations SET state=$3,version=version+1,fence=fence+1,lease_owner=NULL,lease_until=NULL,due_at=clock_timestamp(),allowance=$4,recheck_only=$5,updated_at=clock_timestamp() WHERE tenant_id=$1 AND id=$2`, tenant, id, next, allowance, recheck)
	if e != nil {
		return e
	}
	if e = event(ctx, tx, o, "manual_approval_received", actor, map[string]any{"approval": a.Action, "version": o.Version, "state": next, "reason": a.Reason}); e != nil {
		return e
	}
	if decision == "" {
		return tx.Commit(ctx)
	}
	d := domain.Decision{Action: decision, State: next, Reason: "operator approval: " + a.Reason}
	if strings.HasPrefix(a.Action, "attest_") {
		evidence := domain.Evidence{Source: "operator_attestation", ObservedAt: time.Now().UTC(), Entities: []domain.Entity{}}
		if a.ProviderEntityID != "" {
			evidence.Entities = append(evidence.Entities, domain.Entity{ID: a.ProviderEntityID})
		}
		b, _ := json.Marshal(evidence)
		_, e = tx.Exec(ctx, `INSERT INTO outcome_observations(id,tenant_id,operation_id,evidence,digest,verification,confidence) VALUES($1,$2,$3,$4,$5,$6,$7)`, uuid.NewString(), o.TenantID, o.ID, b, domain.Digest(evidence), decision, domain.ConfidenceOperator)
		if e != nil {
			return e
		}
	}
	_, e = tx.Exec(ctx, `INSERT INTO reconciliation_decisions(id,tenant_id,operation_id,action,state,reason) VALUES($1,$2,$3,$4,$5,$6)`, uuid.NewString(), o.TenantID, o.ID, d.Action, d.State, d.Reason)
	if e != nil {
		return e
	}
	if e = outcomeEvents(ctx, tx, o, actor, d); e != nil {
		return e
	}
	return tx.Commit(ctx)
}

// Control handles cancel and reconcile requests. "approve" is kept as the
// read-only recheck approval; other approvals go through Approve.
func (s *Store) Control(ctx context.Context, tenant, id, actor, action string, version int64) error {
	if action == "approve" {
		return s.Approve(ctx, tenant, id, actor, domain.Approval{Action: "recheck", ExpectedVersion: version})
	}
	if _, e := uuid.Parse(id); e != nil {
		return domain.ErrNotFound
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	o, e := scan(tx.QueryRow(ctx, `SELECT `+columns+` FROM operations WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, tenant, id))
	if e != nil {
		return e
	}
	next := domain.Verifying
	allowance := o.Allowance
	recheck := o.RecheckOnly
	cancel := o.CancelRequested
	switch action {
	case "cancel":
		cancel = true
		if o.Attempts == 0 {
			next = domain.Cancelled
		} else {
			next = domain.Verifying
		}
		recheck = true
	case "reconcile":
		if o.State == domain.Manual {
			return domain.ErrStale
		}
		if o.State == domain.Dispatching {
			return domain.ErrStale
		}
	default:
		return domain.ErrInvalid
	}
	if domain.Terminal(o.State) || (!domain.CanTransition(o.State, next) && o.State != next) {
		return domain.ErrStale
	}
	_, e = tx.Exec(ctx, `UPDATE operations SET state=$3,version=version+1,fence=fence+1,lease_owner=NULL,lease_until=NULL,due_at=clock_timestamp(),cancel_requested=$4,allowance=$5,recheck_only=$6,updated_at=clock_timestamp() WHERE tenant_id=$1 AND id=$2`, tenant, id, next, cancel, allowance, recheck)
	if e != nil {
		return e
	}
	if e = event(ctx, tx, o, "user_"+action, actor, map[string]any{"version": o.Version, "state": next, "read_only_recheck": recheck}); e != nil {
		return e
	}
	return tx.Commit(ctx)
}
