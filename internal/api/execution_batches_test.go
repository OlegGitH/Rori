package api

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/OlegGitH/Rori/internal/ratelimit"
	"github.com/OlegGitH/Rori/internal/state"
	"net/http"
	"os"
	"testing"
)

func TestExecutionBatchRoles(t *testing.T) {
	for _, role := range []string{"admin", "operator", "viewer"} {
		p := principalFor(state.User{Role: role}, "personal_token", "test")
		for _, method := range []string{"GET", "POST"} {
			r, _ := http.NewRequest(method, "http://localhost/v1/execution-batches", nil)
			want := method == "GET" || role != "viewer"
			if authorized(p, r) != want {
				t.Fatalf("%s %s", role, method)
			}
		}
	}
	guest := principal{AuthMethod: "alien_token", Permissions: []string{"alien:tasks"}}
	r, _ := http.NewRequest("POST", "http://localhost/v1/execution-batches", nil)
	if authorized(guest, r) {
		t.Fatal("Alien guest gained queue authority")
	}
}
func TestIntegrationExecutionBatchHTTP(t *testing.T) {
	server, token := integrationServer(t)
	work := map[string]any{"kind": "task", "title": "Queue HTTP fixture", "brief": map[string]any{"outcome": "Report arithmetic", "criteria": []string{"Calculate 2+2"}, "deliverable": "Short answer", "priority": "normal", "sensitivity": "internal", "uncertainty": "report_blockers"}}
	status, saved := call(t, server.URL, token, "POST", "/v1/work-items", work, map[string]string{"Idempotency-Key": state.ID()})
	if status != 201 {
		t.Fatal(status, saved)
	}
	body := map[string]any{"title": "HTTP queue", "mode": "window", "hours": 2, "concurrency": 1, "pause_on_failure": true, "work_ids": []string{saved["id"].(string)}}
	key := state.ID()
	headers := map[string]string{"Idempotency-Key": key}
	status, b := call(t, server.URL, token, "POST", "/v1/execution-batches", body, headers)
	if status != 201 || b["status"] != "paused" {
		t.Fatal(status, b)
	}
	status, same := call(t, server.URL, token, "POST", "/v1/execution-batches", body, headers)
	if status != 201 || same["id"] != b["id"] {
		t.Fatal("idempotency", status, same)
	}
	status, started := call(t, server.URL, token, "POST", "/v1/execution-batches/"+b["id"].(string)+"/start", nil, nil)
	if status != 200 || started["deadline_at"] == nil {
		t.Fatal(status, started)
	}
	for _, action := range []string{"pause", "resume", "stop"} {
		status, result := call(t, server.URL, token, "POST", "/v1/execution-batches/"+b["id"].(string)+"/"+action, nil, nil)
		if status != 200 {
			t.Fatal(action, status, result)
		}
	}
	body["organization_id"] = "attacker"
	status, _ = call(t, server.URL, token, "POST", "/v1/execution-batches", body, map[string]string{"Idempotency-Key": state.ID()})
	if status != 400 {
		t.Fatal("arbitrary organization field", status)
	}
}

func TestIntegrationExecutionBatchSchedulerNativeOutbox(t *testing.T) {
	database := os.Getenv("TEST_DATABASE_URL")
	if database == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}
	store, err := state.Open(t.Context(), database)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := state.WithActor(state.WithOrganization(t.Context(), state.BootstrapOrganizationID), "user:owner")
	raw, err := store.CreateWork(ctx, state.WorkInput{Kind: "task", Title: "Scheduler contract fixture", Key: state.ID(), Brief: state.WorkBrief{Outcome: "Inspect a supplied arithmetic fact", Criteria: []string{"State two plus two"}, Deliverable: "A concise answer", Priority: "normal", Sensitivity: "internal", Uncertainty: "report_blockers"}})
	if err != nil {
		t.Fatal(err)
	}
	var work struct{ ID string }
	if err = json.Unmarshal(raw, &work); err != nil {
		t.Fatal(err)
	}
	batch, err := store.CreateExecutionBatch(ctx, state.BatchInput{Title: "Native outbox contract", Mode: "chunk", Concurrency: 1, PauseOnFailure: true, WorkIDs: []string{work.ID}, Key: state.ID()})
	if err != nil {
		t.Fatal(err)
	}
	defer store.ControlExecutionBatch(ctx, batch.ID, "stop")
	if err = store.ControlExecutionBatch(ctx, batch.ID, "start"); err != nil {
		t.Fatal(err)
	}
	first := &Server{Store: store, Model: "mock", LegacySpecialists: true}
	first.Limiter = batchLimiterFunc(func(context.Context, string, ratelimit.Policy) (ratelimit.Result, error) {
		return ratelimit.Result{Allowed: false}, nil
	})
	if err = first.tickExecutionBatch(ctx, batch); err != nil {
		t.Fatal(err)
	}
	held, err := store.ExecutionBatch(ctx, batch.ID)
	if err != nil || held.Items[0].RunID != nil {
		t.Fatal("rate limit bypassed", err)
	}
	first.Limiter = nil
	if err = first.tickExecutionBatch(ctx, batch); err != nil {
		t.Fatal(err)
	}
	saved, err := store.ExecutionBatch(ctx, batch.ID)
	if err != nil || saved.Items[0].RunID == nil {
		t.Fatal("scheduler did not persist native run", err)
	}
	id := *saved.Items[0].RunID
	defer store.Finish(ctx, id, "canceled", "", "contract fixture cleanup")
	// A replacement server instance uses only saved state, not an in-memory claim.
	second := &Server{Store: store, Model: "mock", LegacySpecialists: true}
	if err = second.tickExecutionBatch(ctx, batch); err != nil {
		t.Fatal(err)
	}
	pending, err := store.Pending(ctx)
	if err != nil {
		t.Fatal(err)
	}
	starts := 0
	for _, command := range pending {
		if command.RunID == id && command.Command == "start" {
			starts++
		}
	}
	if starts != 1 {
		t.Fatalf("start outbox count=%d", starts)
	}
}

type batchLimiterFunc func(context.Context, string, ratelimit.Policy) (ratelimit.Result, error)

func (f batchLimiterFunc) Allow(ctx context.Context, key string, p ratelimit.Policy) (ratelimit.Result, error) {
	return f(ctx, key, p)
}
func TestExecutionBatchRateLimiterFailsClosed(t *testing.T) {
	ctx := context.WithValue(t.Context(), principalKey{}, principalFor(state.User{ID: "owner", OrganizationID: "org-test", Role: "admin"}, "execution_policy", "batch"))
	server := &Server{Limiter: batchLimiterFunc(func(context.Context, string, ratelimit.Policy) (ratelimit.Result, error) {
		return ratelimit.Result{}, ratelimit.ErrUnavailable
	})}
	if allowed, err := server.batchRateAllowed(ctx); allowed || !errors.Is(err, ratelimit.ErrUnavailable) {
		t.Fatal("limiter outage admitted a run", allowed, err)
	}
	keys := []string{}
	server.Limiter = batchLimiterFunc(func(_ context.Context, key string, p ratelimit.Policy) (ratelimit.Result, error) {
		keys = append(keys, key+"/"+p.Name)
		return ratelimit.Result{Allowed: true}, nil
	})
	if allowed, err := server.batchRateAllowed(ctx); err != nil || !allowed || len(keys) != 2 || keys[0] != "user:owner/runs-user" || keys[1] != "org:org-test/runs-org" {
		t.Fatal("different quotas", keys, err)
	}
}
