package state

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/OlegGitH/Rori/internal/model"
	"math"
	"strings"
	"testing"
	"time"
)

func TestProviderUsageBounds(t *testing.T) {
	s := &Store{}
	for _, days := range []int{-1, 0, 91} {
		if _, e := s.ProviderUsage(context.Background(), days); !errors.Is(e, ErrInvalid) {
			t.Fatal(days, e)
		}
	}
}
func TestProviderUsageTotals(t *testing.T) {
	now := time.Now()
	before := now.Add(-time.Hour)
	var total ProviderUsage
	sumProviderUsage(&total, ProviderUsage{Attempts: 2, Completed: 1, Failed: 1, InputTokens: 5, OutputTokens: 3, TotalTokens: 8, PricedCostUSD: .1, LastAttemptAt: &now})
	sumProviderUsage(&total, ProviderUsage{Attempts: 1, Running: 1, TotalTokens: 2, ConservativeCostUSD: .2, UnpricedTokens: 2, MissingUsageAttempts: 1, LastAttemptAt: &before})
	if total.Attempts != 3 || total.Completed != 1 || total.Failed != 1 || total.Running != 1 || total.TotalTokens != 10 || total.InputTokens != 5 || total.OutputTokens != 3 || total.PricedCostUSD != .1 || total.ConservativeCostUSD != .2 || total.UnpricedTokens != 2 || total.MissingUsageAttempts != 1 || !total.LastAttemptAt.Equal(now) {
		t.Fatal(total)
	}
}
func TestIntegrationProviderUsageIsolationAndAccounting(t *testing.T) {
	admin, app, ctx, other, _, _ := alienIntegration(t)
	run := specialistRunIn(t, app, ctx, "usage")
	completeAttempt(t, ctx, app, run.ID, "priced", "", AttemptPlan{ModelRef: "anthropic::claude-sonnet-4-6"}, 100000, 10000)
	completeAttempt(t, ctx, app, run.ID, "unpriced", "", AttemptPlan{ModelRef: "apinex::free/test"}, 100, 20)
	// Redelivery must reuse the successful checkpoint and not add usage.
	if e := app.SaveGeneration(ctx, run.ID, "priced", "already-completed", &model.Response{ID: "duplicate"}, "", false); e != nil {
		t.Fatal(e)
	}
	for _, step := range []string{"failed", "running"} {
		if e := app.PrepareGeneration(ctx, run.ID, step, "engineering", "", model.Request{}); e != nil {
			t.Fatal(e)
		}
		token, e := app.BeginAttemptOn(ctx, run.ID, step, AttemptPlan{ModelRef: "openai::gpt-4.1", EstimatedUSD: 5})
		if e != nil {
			t.Fatal(e)
		}
		if step == "failed" {
			if e = app.SaveGeneration(ctx, run.ID, step, token, nil, "fixture failure", true); e != nil {
				t.Fatal(e)
			}
		}
	}
	foreign := specialistRunIn(t, app, other, "other usage")
	completeAttempt(t, other, app, foreign.ID, "foreign", "", AttemptPlan{ModelRef: "openai::gpt-4.1"}, 10000, 1000)
	report, e := app.ProviderUsage(ctx, 30)
	if e != nil {
		t.Fatal(e)
	}
	totals := report.Totals
	if totals.Attempts != 4 || totals.Completed != 2 || totals.Failed != 1 || totals.Running != 1 || totals.TotalTokens != 110120 || totals.UnpricedTokens != 120 || totals.MissingUsageAttempts != 1 || math.Abs(totals.PricedCostUSD-.45) > 1e-9 || totals.ConservativeCostUSD <= 0 || totals.ConservativeCostUSD >= 1 {
		t.Fatalf("unexpected accounting %+v", totals)
	}
	// Saved historical cost survives a subsequent route price edit.
	if _, e = admin.Pool.Exec(ctx, "UPDATE model_profiles SET input_usd_per_m=999 WHERE organization_id=$1 AND reference='anthropic::claude-sonnet-4-6'", OrganizationID(ctx)); e != nil {
		t.Fatal(e)
	}
	again, e := app.ProviderUsage(ctx, 30)
	if e != nil || again.Totals.PricedCostUSD != report.Totals.PricedCostUSD {
		t.Fatal(again, e)
	}
	if _, e = admin.Pool.Exec(ctx, "UPDATE job_attempts SET created_at=now()-interval '31 days' WHERE run_id=$1 AND step='priced'", run.ID); e != nil {
		t.Fatal(e)
	}
	shorter, e := app.ProviderUsage(ctx, 30)
	if e != nil || shorter.Totals.Attempts != 3 {
		t.Fatal(shorter, e)
	}
	longer, e := app.ProviderUsage(ctx, 90)
	if e != nil || longer.Totals.Attempts != 4 {
		t.Fatal(longer, e)
	}
	separate, e := app.ProviderUsage(other, 30)
	if e != nil || separate.Totals.Attempts != 1 || separate.Totals.TotalTokens != 11000 {
		t.Fatal(separate, e)
	}
	emptyOrg := WithOrganization(ctx, integrationOrganization(t, admin))
	empty, e := app.ProviderUsage(emptyOrg, 7)
	if e != nil || len(empty.Providers) != 0 || empty.Totals.Attempts != 0 {
		t.Fatal(empty, e)
	}
	raw, _ := json.Marshal(report)
	if len(raw) == 0 {
		t.Fatal("empty report")
	}
}

func TestIntegrationProviderUsageCredentialReadiness(t *testing.T) {
	admin, app, ctx, other, _, _ := alienIntegration(t)
	oldID, newID := ID(), ID()
	input := CredentialInput{Provider: "anthropic", Label: "Readiness fixture", Ciphertext: []byte("not-a-real-envelope"), Nonce: []byte("fixture"), LastFour: "test", KeyVersion: 1}
	for _, id := range []string{oldID, newID} {
		input.Label = "Readiness fixture " + id
		if _, e := app.CreateCredential(ctx, id, input); e != nil {
			t.Fatal(e)
		}
	}
	if e := app.RecordCredentialTest(ctx, oldID, "anthropic", "tested-model", "", "succeeded", 1); e != nil {
		t.Fatal(e)
	}
	// Runtime chooses by updated_at: rotate/update can make an older key current.
	if _, e := admin.Pool.Exec(ctx, "UPDATE provider_credentials SET updated_at=now()+interval '1 second' WHERE id=$1", oldID); e != nil {
		t.Fatal(e)
	}
	ready, e := app.ProviderReadiness(ctx)
	if e != nil || len(ready) != 1 || ready[0].LastTestStatus == nil || *ready[0].LastTestStatus != "connected" || ready[0].LastTestModel != "tested-model" {
		t.Fatal(ready, e)
	}
	raw, _ := json.Marshal(ready)
	for _, value := range []string{oldID, newID, "not-a-real-envelope", "ciphertext", "last_four"} {
		if strings.Contains(string(raw), value) {
			t.Fatal("private credential field exposed", value)
		}
	}
	if _, e = app.RevokeCredential(ctx, oldID); e != nil {
		t.Fatal(e)
	}
	ready, e = app.ProviderReadiness(ctx)
	if e != nil || len(ready) != 1 || ready[0].LastTestStatus != nil || ready[0].LastTestModel != "" {
		t.Fatal("older test reused for new key", ready, e)
	}
	isolated, e := app.ProviderReadiness(other)
	if e != nil || len(isolated) != 0 {
		t.Fatal("readiness leaked", isolated, e)
	}
}
