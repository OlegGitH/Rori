package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/OlegGitH/Rori/internal/state"
	"github.com/OlegGitH/Rori/internal/steward"
	"github.com/OlegGitH/Rori/internal/vault"
)

// An operator sets budgets and model modes, the steward publishes a policy,
// and new runs are routed by it with the organization's run limits.
func TestIntegrationModelStewardRoutingAndBudgets(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}
	ctx := context.Background()
	if err := state.Migrate(ctx, databaseURL); err != nil {
		t.Fatal(err)
	}
	store, err := state.Open(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	secretVault, _ := vault.New(bytes.Repeat([]byte{0x42}, 32))
	token := "integration-token-with-at-least-thirty-two-bytes"
	server := httptest.NewServer((&Server{Store: store, Token: token, Model: "openai::gpt-5.6-terra", Vault: secretVault,
		Steward:        steward.Config{Defaults: steward.Defaults{"engineering/quick": {"openai::gpt-5.6-terra"}}, EnvironmentProviders: map[string]bool{"openai": true, "anthropic": true}},
		BudgetDefaults: state.BudgetSettings{RunUSD: ptrTo(2.0), DailyUSD: ptrTo(25.0)}}).Handler())
	t.Cleanup(server.Close)
	// Leave later suites unrouted.
	t.Cleanup(func() {
		_, _, _ = store.PublishModelPolicy(ctx, steward.Policy{Slots: map[string]steward.SlotPolicy{}}, nil)
	})

	status, budget := call(t, server.URL, token, http.MethodGet, "/v1/budgets", nil, nil)
	if status != http.StatusOK || budget["configured"] != true {
		t.Fatalf("budget=%d %#v", status, budget)
	}
	status, budget = call(t, server.URL, token, http.MethodPut, "/v1/budgets", map[string]any{"run_usd": 3, "run_tokens": 1_000_000, "daily_usd": 50, "monthly_usd": 500, "provider_monthly_usd": map[string]float64{"anthropic": 20}, "exploration_rate": 0}, nil)
	if status != http.StatusOK || budget["settings"].(map[string]any)["run_usd"] != 3.0 {
		t.Fatalf("update budget=%d %#v", status, budget)
	}
	if status, _ = call(t, server.URL, token, http.MethodPut, "/v1/budgets", map[string]any{"exploration_rate": 0.9}, nil); status != http.StatusBadRequest {
		t.Fatalf("invalid exploration rate=%d", status)
	}
	status, profile := call(t, server.URL, token, http.MethodPut, "/v1/models", map[string]any{"reference": "anthropic::claude-sonnet-4-6", "mode": "preferred"}, nil)
	if status != http.StatusOK || profile["mode"] != "preferred" {
		t.Fatalf("profile=%d %#v", status, profile)
	}
	status, refreshed := call(t, server.URL, token, http.MethodPost, "/v1/models/refresh", nil, nil)
	if status != http.StatusOK || refreshed["routes"].(float64) < 4 {
		t.Fatalf("refresh=%d %#v", status, refreshed)
	}

	status, session := call(t, server.URL, token, http.MethodPost, "/v1/sessions", map[string]string{"title": "routing"}, nil)
	if status != http.StatusCreated {
		t.Fatal(status)
	}
	status, run := call(t, server.URL, token, http.MethodPost, "/v1/runs", map[string]string{"session_id": session["id"].(string), "message": "hello"}, map[string]string{"Idempotency-Key": state.ID()})
	if status != http.StatusAccepted {
		t.Fatalf("submit=%d %#v", status, run)
	}
	runID := run["id"].(string)
	t.Cleanup(func() { _ = store.Finish(ctx, runID, "failed", "", "integration fixture closed") })
	saved, err := store.Run(ctx, runID)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Config.Routing == nil || saved.Config.Routing.PolicyVersion == 0 || saved.Config.Routing.Tier != "quick" {
		t.Fatalf("routing=%+v", saved.Config.Routing)
	}
	if saved.Config.Model != "anthropic::claude-sonnet-4-6" || saved.Config.RoleModels["engineering"] != "anthropic::claude-sonnet-4-6" {
		t.Fatalf("preferred route not applied: model=%s roles=%v", saved.Config.Model, saved.Config.RoleModels)
	}
	var runLimit float64
	if err = store.Pool.QueryRow(ctx, "SELECT budget_usd::float8 FROM runs WHERE id=$1", runID).Scan(&runLimit); err != nil || runLimit != 3 {
		t.Fatalf("run limit=%v err=%v", runLimit, err)
	}
	status, runBudget := call(t, server.URL, token, http.MethodPatch, "/v1/runs/"+runID+"/budget", map[string]any{"limit_usd": 10, "limit_tokens": nil}, nil)
	if status != http.StatusOK || runBudget["limit_usd"] != 10.0 || runBudget["limit_tokens"] != nil {
		t.Fatalf("run budget=%d %#v", status, runBudget)
	}

	status, raw := callJSON(t, server.URL, token, http.MethodGet, "/v1/models", nil)
	encoded, _ := json.Marshal(raw)
	var overview modelOverview
	if status != http.StatusOK || json.Unmarshal(encoded, &overview) != nil || len(overview.Policies) == 0 || !overview.Budget.Configured {
		t.Fatalf("overview=%d %s", status, encoded)
	}
	found := false
	for _, p := range overview.Profiles {
		if p.Reference == "anthropic::claude-sonnet-4-6" {
			found = p.Mode == "preferred" && p.Status == "unknown" && len(p.Stats) > 2
		}
	}
	if !found {
		t.Fatalf("profiles=%s", encoded)
	}
}

func ptrTo[T any](value T) *T { return &value }

// Budget refusals are reported as 402 with the limit and its reset time.
func TestBudgetErrorsMapToPaymentRequired(t *testing.T) {
	recorder := httptest.NewRecorder()
	until := time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC)
	(&Server{}).respond(recorder, httptest.NewRequest(http.MethodPost, "/v1/runs", nil), nil, &state.BudgetError{Limit: "daily", LimitUSD: 25, SpentUSD: 25.1, Until: until}, 0)
	var body map[string]any
	_ = json.Unmarshal(recorder.Body.Bytes(), &body)
	if recorder.Code != http.StatusPaymentRequired || body["limit"] != "daily" || body["until"] != "2026-10-02T00:00:00Z" || body["error"] != "daily budget of $25.00 reached ($25.10 spent)" {
		t.Fatalf("status=%d body=%v", recorder.Code, body)
	}
}
