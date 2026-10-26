// Package lab runs deterministic boundary faults against real PostgreSQL and a
// real HTTP ticket provider. It must only run in an agentreconcile_test database.
package lab

import (
	"agentreconcile/internal/domain"
	"agentreconcile/internal/engine"
	"agentreconcile/internal/httpapi"
	"agentreconcile/internal/postgres"
	"agentreconcile/internal/provider"
	"agentreconcile/pkg/client"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"time"
)

type Harness struct {
	Store         *postgres.Store
	Worker        *engine.Worker
	API           *httptest.Server
	Tickets       *httptest.Server
	Client        *client.Client
	LabClient     *client.Client
	Tenant, Token string
	LabToken      string
	Adapters      map[string]provider.Adapter
}

func New(ctx context.Context, dbURL string) (*Harness, error) {
	u, e := url.Parse(dbURL)
	if e != nil || strings.TrimPrefix(u.Path, "/") != "agentreconcile_test" {
		return nil, errors.New("fault harness requires isolated agentreconcile_test database")
	}
	store, e := postgres.Open(ctx, dbURL)
	if e != nil {
		return nil, e
	}
	tenant := "lab-" + uuid.NewString()
	store.TenantFilter = tenant
	token := uuid.NewString() + uuid.NewString()
	secret := uuid.NewString()
	tickets := httptest.NewServer((&provider.Lab{Pool: store.Pool, Token: secret}).Handler())
	adapters := map[string]provider.Adapter{}
	for _, mode := range []string{"native", "plain", "opaque"} {
		adapters[mode] = &provider.Ticket{BaseURL: tickets.URL, Token: secret, Mode: mode, Client: &http.Client{Timeout: time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	}
	hash := sha256.Sum256([]byte(token))
	api := httptest.NewServer((&httpapi.API{Store: store, Providers: map[string]bool{"native": true, "plain": true, "opaque": true}, Credentials: []httpapi.Credential{{TenantID: tenant, SHA256: hex.EncodeToString(hash[:]), Scopes: []string{"read", "write", "approve", "metrics"}}}, Metrics: http.NotFoundHandler()}).Handler())
	h := &Harness{Store: store, API: api, Tickets: tickets, Tenant: tenant, Token: token, LabToken: secret, Client: client.New(api.URL, token), LabClient: client.New(tickets.URL, secret), Adapters: adapters}
	h.Worker = &engine.Worker{Store: store, Providers: adapters, Owner: uuid.NewString(), Lease: 10 * time.Second, Timeout: time.Second}
	return h, nil
}
func (h *Harness) Close() { h.API.Close(); h.Tickets.Close(); h.Store.Close() }
func Input(mode string) domain.Input {
	id := uuid.NewString()
	return domain.Input{WorkflowID: "synthetic-agent", Key: id, Provider: mode, Type: "ticket.create", CorrelationID: id, Payload: domain.Payload{Customer: "synthetic-104", Title: "Synthetic failed payment", Body: "Test-only data"}}
}
func (h *Harness) Register(ctx context.Context, in domain.Input) (domain.Operation, error) {
	var o domain.Operation
	e := h.Client.Do(ctx, "POST", "/v1/operations", in, &o)
	return o, e
}
func (h *Harness) Get(ctx context.Context, id string) (domain.Operation, error) {
	return h.Store.Get(ctx, h.Tenant, id)
}
func (h *Harness) Fault(ctx context.Context, in domain.Input, mode string, n int) error {
	return h.LabClient.Do(ctx, "POST", "/__faults", provider.Fault{Provider: in.Provider, Correlation: in.CorrelationID, Mode: mode, Remaining: n, DelayMS: 60000}, nil)
}
func (h *Harness) Due(ctx context.Context, id string, expire bool) error {
	query := `UPDATE operations SET due_at=clock_timestamp() WHERE tenant_id=$1 AND id=$2`
	if expire {
		query = `UPDATE operations SET due_at=clock_timestamp(),lease_until=clock_timestamp()-interval '1 second' WHERE tenant_id=$1 AND id=$2`
	}
	_, e := h.Store.Pool.Exec(ctx, query, h.Tenant, id)
	return e
}
func (h *Harness) Count(ctx context.Context, id string) (int, error) {
	var n int
	e := h.Store.Pool.QueryRow(ctx, `SELECT count(*) FROM ticketlab.entities WHERE external_reference=$1`, id).Scan(&n)
	return n, e
}
func (h *Harness) Step(ctx context.Context, id string) error {
	if e := h.Due(ctx, id, false); e != nil {
		return e
	}
	did, e := h.Worker.Step(ctx)
	if e != nil {
		return e
	}
	if !did {
		return errors.New("expected due work")
	}
	return nil
}
func (h *Harness) Drain(ctx context.Context, id string) (domain.Operation, error) {
	for i := 0; i < 30; i++ {
		o, e := h.Get(ctx, id)
		if e != nil {
			return o, e
		}
		if domain.Terminal(o.State) || o.State == domain.Manual {
			return o, nil
		}
		if e = h.Step(ctx, id); e != nil {
			return o, e
		}
	}
	return domain.Operation{}, errors.New("bounded drain exhausted")
}

type Result struct {
	Name     string       `json:"name"`
	Passed   bool         `json:"passed"`
	State    domain.State `json:"state"`
	Effects  int          `json:"external_effects"`
	Attempts int          `json:"dispatch_intents"`
	Error    string       `json:"error,omitempty"`
}

var Scenarios = []string{"normal_success", "before_reaching_provider", "commit_lost_response", "commit_then_error", "crash_before_dispatch", "crash_after_commit", "100_concurrent_submissions", "two_workers_race", "temporary_unavailable", "eventual_visibility", "stale_evidence", "payload_conflict", "preexisting_duplicates", "cancel_after_dispatch", "interrupted_reconciliation", "rate_limit", "contradictory_evidence", "opaque_unknown", "stale_worker_fenced", "restart_history", "native_crash_before_dispatch", "opaque_operator_resolution"}

func Run(ctx context.Context, dbURL string, names []string) []Result {
	results := []Result{}
	for _, name := range names {
		r := Result{Name: name}
		h, e := New(ctx, dbURL)
		if e == nil {
			r.State, r.Effects, r.Attempts, e = runCase(ctx, h, name)
			h.Close()
		}
		r.Passed = e == nil
		if e != nil {
			r.Error = e.Error()
		}
		results = append(results, r)
	}
	return results
}
func runCase(ctx context.Context, h *Harness, name string) (domain.State, int, int, error) {
	mode := "plain"
	if name == "100_concurrent_submissions" || name == "rate_limit" || name == "native_crash_before_dispatch" {
		mode = "native"
	}
	if name == "opaque_unknown" || name == "opaque_operator_resolution" {
		mode = "opaque"
	}
	in := Input(mode)
	faults := map[string]string{"commit_lost_response": "lost_response", "commit_then_error": "commit_error", "temporary_unavailable": "unavailable", "eventual_visibility": "delay_visibility", "stale_evidence": "verify_stale", "contradictory_evidence": "verify_contradictory", "opaque_unknown": "lost_response", "rate_limit": "rate_limit", "opaque_operator_resolution": "reject_before_commit"}
	if f := faults[name]; f != "" {
		if e := h.Fault(ctx, in, f, 1); e != nil {
			return "", 0, 0, e
		}
	}
	o, e := h.Register(ctx, in)
	if e != nil {
		return "", 0, 0, e
	}
	expected := domain.Completed
	count := 1
	switch name {
	case "100_concurrent_submissions":
		var wg sync.WaitGroup
		errs := make(chan error, 100)
		for i := 0; i < 100; i++ {
			wg.Go(func() {
				v, e := h.Register(ctx, in)
				if e == nil && v.ID != o.ID {
					e = errors.New("duplicate logical operation")
				}
				errs <- e
			})
		}
		wg.Wait()
		close(errs)
		for e := range errs {
			if e != nil {
				return "", 0, 0, e
			}
		}
		var n int
		if e = h.Store.Pool.QueryRow(ctx, `SELECT count(*) FROM operations WHERE tenant_id=$1`, h.Tenant).Scan(&n); e != nil || n != 1 {
			return "", 0, 0, errors.New("logical uniqueness failed")
		}
	case "payload_conflict":
		other := in
		other.Payload.Title = "Different business action"
		if _, err := h.Register(ctx, other); err == nil {
			return "", 0, 0, errors.New("payload conflict accepted")
		}
	case "before_reaching_provider":
		h.Adapters[mode].(*provider.Ticket).BaseURL = "http://127.0.0.1:1"
		if e = h.Step(ctx, o.ID); e != nil {
			return "", 0, 0, e
		}
		h.Adapters[mode].(*provider.Ticket).BaseURL = h.Tickets.URL
		attempts, err := h.Store.Attempts(ctx, h.Tenant, o.ID)
		if err != nil || len(attempts) != 1 || attempts[0].Transport != domain.TransportNotSent {
			return "", 0, 0, errors.New("refused connection not recorded as provably not sent")
		}
		if e = h.Step(ctx, o.ID); e != nil {
			return "", 0, 0, e
		}
		current, _ := h.Get(ctx, o.ID)
		if current.State != domain.RetryScheduled {
			return "", 0, 0, errors.New("provably unsent request was not retried safely")
		}
	case "native_crash_before_dispatch":
		h.Worker.Hook = func(stage string, c domain.Claim) error {
			if stage == "before_execute" {
				return engine.ErrCrash
			}
			return nil
		}
		if err := h.Step(ctx, o.ID); !errors.Is(err, engine.ErrCrash) {
			return "", 0, 0, errors.New("crash boundary not reached")
		}
		h.Worker.Hook = nil
		if e = h.Due(ctx, o.ID, true); e != nil {
			return "", 0, 0, e
		}
	case "opaque_operator_resolution":
		// Opaque providers can never confirm an outcome automatically. The operator
		// authorizes one retry after an out-of-band check, then attests the result.
		v, err := h.Drain(ctx, o.ID)
		if err != nil || v.State != domain.Manual || v.Attempts != 1 {
			return "", 0, 0, errors.New("opaque rejection not escalated")
		}
		if err = h.Store.Approve(ctx, h.Tenant, o.ID, "operator", domain.Approval{Action: "retry", ExpectedVersion: v.Version}); !errors.Is(err, domain.ErrInvalid) {
			return "", 0, 0, errors.New("retry approval without reason accepted")
		}
		if err = h.Store.Approve(ctx, h.Tenant, o.ID, "operator", domain.Approval{Action: "retry", ExpectedVersion: v.Version, Reason: "provider console shows no ticket"}); err != nil {
			return "", 0, 0, err
		}
		if v, err = h.Drain(ctx, o.ID); err != nil || v.State != domain.Manual || v.Attempts != 2 {
			return "", 0, 0, errors.New("authorized retry did not return to review")
		}
		if err = h.Store.Approve(ctx, h.Tenant, o.ID, "operator", domain.Approval{Action: "attest_completed", ExpectedVersion: v.Version, Reason: "ticket visible in provider console", ProviderEntityID: "TICKET-7582"}); err != nil {
			return "", 0, 0, err
		}
		observations, err := h.Store.Observations(ctx, h.Tenant, o.ID)
		if err != nil || observations[len(observations)-1].Confidence != "operator_attested" {
			return "", 0, 0, errors.New("operator attestation not distinguished from provider evidence")
		}
		events, err := h.Store.Audit(ctx, h.Tenant, o.ID)
		kinds := map[string]bool{}
		for _, ev := range events {
			kinds[ev.Type] = true
		}
		if err != nil || !kinds["manual_approval_received"] || !kinds["retry_authorized"] || !kinds["operation_reconciled"] {
			return "", 0, 0, errors.New("approval audit trail incomplete")
		}
	case "crash_before_dispatch", "crash_after_commit", "interrupted_reconciliation":
		boundary := "before_execute"
		if name == "crash_after_commit" {
			boundary = "after_execute"
		}
		if name == "interrupted_reconciliation" {
			if e = h.Step(ctx, o.ID); e != nil {
				return "", 0, 0, e
			}
			boundary = "after_verify"
		}
		h.Worker.Hook = func(stage string, c domain.Claim) error {
			if stage == boundary {
				return engine.ErrCrash
			}
			return nil
		}
		if err := h.Step(ctx, o.ID); !errors.Is(err, engine.ErrCrash) {
			return "", 0, 0, errors.New("crash boundary not reached")
		}
		h.Worker.Hook = nil
		if e = h.Due(ctx, o.ID, true); e != nil {
			return "", 0, 0, e
		}
		if name == "crash_before_dispatch" {
			expected = domain.Manual
			count = 0
		}
	case "two_workers_race":
		entered, release := make(chan struct{}), make(chan struct{})
		h.Worker.Hook = func(stage string, c domain.Claim) error {
			if stage == "before_execute" {
				close(entered)
				<-release
			}
			return nil
		}
		done := make(chan error, 1)
		go func() { _, err := h.Worker.Step(ctx); done <- err }()
		select {
		case <-ctx.Done():
			return "", 0, 0, ctx.Err()
		case <-entered:
		}
		second := *h.Worker
		second.Owner = uuid.NewString()
		second.Hook = nil
		did, err := second.Step(ctx)
		close(release)
		first := <-done
		h.Worker.Hook = nil
		if err != nil || first != nil || did {
			return "", 0, 0, errors.New("two workers dispatched one logical operation")
		}
	case "preexisting_duplicates":
		for i := 0; i < 2; i++ {
			if e = h.LabClient.Do(ctx, "POST", "/plain/tickets", provider.CreateTicket{Reference: o.ID, AttemptID: uuid.NewString(), Payload: in.Payload, Correlation: in.CorrelationID}, nil); e != nil {
				return "", 0, 0, e
			}
		}
		if e = h.Store.Control(ctx, h.Tenant, o.ID, "lab", "reconcile", 0); e != nil {
			return "", 0, 0, e
		}
		expected = domain.Duplicate
		count = 2
	case "cancel_after_dispatch":
		h.Worker.Hook = func(stage string, c domain.Claim) error {
			if stage == "after_execute" {
				return h.Store.Control(ctx, h.Tenant, o.ID, "lab", "cancel", 0)
			}
			return nil
		}
		if err := h.Step(ctx, o.ID); !errors.Is(err, domain.ErrStale) {
			return "", 0, 0, errors.New("cancel failed to fence old execution result")
		}
		h.Worker.Hook = nil
	case "stale_worker_fenced":
		old, err := h.Store.Claim(ctx, "old-owner", time.Minute)
		if err != nil || old == nil {
			return "", 0, 0, errors.New("claim failed")
		}
		if e = h.Due(ctx, o.ID, true); e != nil {
			return "", 0, 0, e
		}
		newClaim, err := h.Store.Claim(ctx, "new-owner", time.Minute)
		if err != nil || newClaim == nil {
			return "", 0, 0, errors.New("lease recovery failed")
		}
		if err = h.Store.FinishExecution(ctx, *old, domain.Execution{Transport: "response", HTTPStatus: 201}, 0); !errors.Is(err, domain.ErrStale) {
			return "", 0, 0, errors.New("stale worker changed journal")
		}
		if e = h.Due(ctx, o.ID, true); e != nil {
			return "", 0, 0, e
		}
		expected = domain.Manual
		count = 0
	case "eventual_visibility":
		if e = h.Step(ctx, o.ID); e != nil {
			return "", 0, 0, e
		}
		for i := 0; i < 2; i++ {
			if e = h.Step(ctx, o.ID); e != nil {
				return "", 0, 0, e
			}
			v, _ := h.Get(ctx, o.ID)
			if v.State != domain.Unknown || v.Attempts != 1 {
				return "", 0, 0, errors.New("eventually consistent absence triggered unsafe retry")
			}
		}
		if e = h.LabClient.Do(ctx, "POST", "/__visible", map[string]string{"reference": o.ID}, nil); e != nil {
			return "", 0, 0, e
		}
	case "stale_evidence":
		if e = h.Step(ctx, o.ID); e != nil {
			return "", 0, 0, e
		}
		if e = h.Step(ctx, o.ID); e != nil {
			return "", 0, 0, e
		}
		v, _ := h.Get(ctx, o.ID)
		if v.State != domain.Unknown {
			return "", 0, 0, errors.New("stale evidence confirmed outcome")
		}
	case "contradictory_evidence":
		expected = domain.Manual
	case "opaque_unknown":
		if e = h.Step(ctx, o.ID); e != nil {
			return "", 0, 0, e
		}
		if e = h.Step(ctx, o.ID); e != nil {
			return "", 0, 0, e
		}
		v, _ := h.Get(ctx, o.ID)
		if v.State != domain.Unknown || v.Attempts != 1 {
			return "", 0, 0, errors.New("opaque ambiguity retried or confirmed")
		}
		expected = domain.Manual
	case "normal_success", "commit_lost_response", "commit_then_error", "temporary_unavailable", "rate_limit", "restart_history":
	default:
		return "", 0, 0, fmt.Errorf("unknown scenario %s", name)
	}
	final, e := h.Drain(ctx, o.ID)
	if e != nil {
		return "", 0, 0, e
	}
	effects, e := h.Count(ctx, o.ID)
	if e != nil {
		return "", 0, 0, e
	}
	if final.State != expected || effects != count {
		return final.State, effects, final.Attempts, fmt.Errorf("expected %s/%d effects; got %s/%d", expected, count, final.State, effects)
	}
	if final.Attempts > 3 {
		return final.State, effects, final.Attempts, errors.New("attempt budget exceeded")
	}
	observations, e := h.Store.Observations(ctx, h.Tenant, o.ID)
	if e != nil || len(observations) == 0 {
		return final.State, effects, final.Attempts, errors.New("outcome lacks durable observations")
	}
	if name == "restart_history" {
		cfg := h.Store.Pool.Config().ConnString()
		reopened, err := postgres.Open(ctx, cfg)
		if err != nil {
			return final.State, effects, final.Attempts, err
		}
		defer reopened.Close()
		saved, err := reopened.Get(ctx, h.Tenant, o.ID)
		if err != nil || saved.State != domain.Completed {
			return final.State, effects, final.Attempts, errors.New("restart lost completed journal")
		}
	}
	if name == "100_concurrent_submissions" {
		for i := 0; i < 100; i++ {
			var saved domain.Operation
			if e = h.Client.Do(ctx, "GET", "/v1/operations/"+o.ID, nil, &saved); e != nil || saved.State != domain.Completed {
				return final.State, effects, final.Attempts, errors.New("inbound callers cannot retrieve consistent final state")
			}
		}
	}
	return final.State, effects, final.Attempts, nil
}
