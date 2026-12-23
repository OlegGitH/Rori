package state

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/OlegGitH/Rori/internal/domain"
	"github.com/OlegGitH/Rori/internal/model"
)

func ptr[T any](value T) *T { return &value }

// completeAttempt runs one attempt on a route and reports its tokens.
func completeAttempt(t *testing.T, ctx context.Context, s *Store, runID, step, jobID string, plan AttemptPlan, input, output int) {
	t.Helper()
	if err := s.PrepareGeneration(ctx, runID, step, "engineering", jobID, model.Request{}); err != nil {
		t.Fatalf("prepare %s: %v", step, err)
	}
	token, err := s.BeginAttemptOn(ctx, runID, step, plan)
	if err != nil {
		t.Fatalf("begin %s: %v", step, err)
	}
	if err = s.SaveGeneration(ctx, runID, step, token, &model.Response{ID: step, Status: "completed", Output: []json.RawMessage{model.AssistantText("ok")}, Usage: model.Usage{InputTokens: input, OutputTokens: output}}, "", false); err != nil {
		t.Fatalf("save %s: %v", step, err)
	}
}

// Each run records what its attempts cost; run, daily, and provider limits
// admit an attempt only when its estimate fits, counting reservations of
// attempts still in flight.
func TestIntegrationBudgetsCostsAndReservations(t *testing.T) {
	s := integrationStore(t)
	ctx := WithOrganization(context.Background(), integrationOrganization(t, s))
	if err := s.EnsureBudget(ctx, BudgetSettings{RunUSD: ptr(1.0), RunTokens: ptr(int64(1_000_000)), DailyUSD: ptr(5.0), MonthlyUSD: ptr(50.0), ProviderMonthlyUSD: map[string]float64{"anthropic": 0.5}}); err != nil {
		t.Fatal(err)
	}
	// EnsureBudget never overwrites existing settings.
	if err := s.EnsureBudget(ctx, BudgetSettings{DailyUSD: ptr(999.0)}); err != nil {
		t.Fatal(err)
	}
	run := specialistRunIn(t, s, ctx, "budgets")
	if run.ID == "" {
		t.Fatal("run was not created")
	}
	var runUSD float64
	if err := s.Pool.QueryRow(ctx, "SELECT budget_usd::float8 FROM runs WHERE id=$1", run.ID).Scan(&runUSD); err != nil || runUSD != 1 {
		t.Fatalf("run limit=%v err=%v", runUSD, err)
	}
	jobID, err := s.EnsureJob(ctx, run.ID, "tool/00/00/work", "engineering", "", Assignment{Objective: "build", SuccessCriteria: []string{"done"}})
	if err != nil {
		t.Fatal(err)
	}
	// Sonnet list price: 1M input + 100k output = $3 + $1.50; scaled down 10x.
	completeAttempt(t, ctx, s, run.ID, "tool/00/00/work/t00", jobID, AttemptPlan{ModelRef: "anthropic::claude-sonnet-4-6", EstimatedUSD: 0.1, EstimatedTokens: 1000}, 100_000, 10_000)
	var cost float64
	var estimated bool
	if err = s.Pool.QueryRow(ctx, "SELECT cost_usd::float8,cost_estimated FROM job_attempts WHERE run_id=$1", run.ID).Scan(&cost, &estimated); err != nil || cost != 0.45 || estimated {
		t.Fatalf("cost=%v estimated=%v err=%v", cost, estimated, err)
	}
	if job, _ := s.SpecialistJob(ctx, jobID); job.Record == nil {
		t.Fatal("job missing")
	}
	var jobModel string
	_ = s.Pool.QueryRow(ctx, "SELECT model_ref FROM jobs WHERE id=$1", jobID).Scan(&jobModel)
	if jobModel != "anthropic::claude-sonnet-4-6" {
		t.Fatalf("job model=%q", jobModel)
	}

	// The run has $0.55 left: a $0.60 estimate is refused, $0.50 admitted
	// and reserved, after which a second $0.10 estimate is refused too.
	if err = s.PrepareGeneration(ctx, run.ID, "tool/00/00/work/t01", "engineering", jobID, model.Request{}); err != nil {
		t.Fatal(err)
	}
	var limit *BudgetError
	if _, err = s.BeginAttemptOn(ctx, run.ID, "tool/00/00/work/t01", AttemptPlan{ModelRef: "openai::gpt-4.1", EstimatedUSD: 0.6}); !errors.As(err, &limit) || limit.Limit != "run" || !limit.Until.IsZero() {
		t.Fatalf("over-budget attempt: %v", err)
	}
	if _, err = s.BeginAttemptOn(ctx, run.ID, "tool/00/00/work/t01", AttemptPlan{ModelRef: "openai::gpt-4.1", EstimatedUSD: 0.5}); err != nil {
		t.Fatal(err)
	}
	if err = s.PrepareGeneration(ctx, run.ID, "tool/00/00/work/t02", "engineering", jobID, model.Request{}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.BeginAttemptOn(ctx, run.ID, "tool/00/00/work/t02", AttemptPlan{ModelRef: "openai::gpt-4.1", EstimatedUSD: 0.1}); !errors.As(err, &limit) {
		t.Fatalf("reservation was not counted: %v", err)
	}
	// The provider limit applies across runs: anthropic has $0.05 left.
	other := specialistRunIn(t, s, ctx, "provider limit")
	if err = s.PrepareGeneration(ctx, other.ID, "manager/00", "jarvis", "", model.Request{}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.BeginAttemptOn(ctx, other.ID, "manager/00", AttemptPlan{ModelRef: "anthropic::claude-sonnet-4-6", EstimatedUSD: 0.1}); !errors.As(err, &limit) || limit.Limit != "anthropic monthly" {
		t.Fatalf("provider limit: %v", err)
	}
	// Raising the run limit admits the call that was refused.
	budget, err := s.SetRunBudget(ctx, run.ID, ptr(3.0), nil)
	if err != nil || budget.SpentUSD < 0.95 || *budget.LimitUSD != 3 || budget.LimitTokens != nil {
		t.Fatalf("run budget=%+v err=%v", budget, err)
	}
	if _, err = s.BeginAttemptOn(ctx, run.ID, "tool/00/00/work/t02", AttemptPlan{ModelRef: "openai::gpt-4.1", EstimatedUSD: 0.1}); err != nil {
		t.Fatal(err)
	}

	status, err := s.Budget(ctx)
	if err != nil || !status.Configured || *status.Settings.DailyUSD != 5 || status.SpentTodayUSD < 1.04 || status.ProviderMonthUSD["anthropic"] != 0.45 {
		t.Fatalf("status=%+v err=%v", status, err)
	}
	if err = s.AdmitRun(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = s.UpdateBudget(ctx, BudgetSettings{DailyUSD: ptr(1.0), ExplorationRate: 0.2}); err != nil {
		t.Fatal(err)
	}
	if err = s.AdmitRun(ctx); !errors.As(err, &limit) || limit.Limit != "daily" || limit.Until.IsZero() {
		t.Fatalf("spent daily budget admitted a run: %v", err)
	}
	if _, err = s.UpdateBudget(ctx, BudgetSettings{ProviderMonthlyUSD: map[string]float64{"gemini": 5}}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("alias provider name accepted: %v", err)
	}
	if recorded, err := s.RecordBudgetAlert(ctx, "daily:x:80", map[string]any{}); err != nil || !recorded {
		t.Fatalf("alert recorded=%v err=%v", recorded, err)
	}
	if recorded, err := s.RecordBudgetAlert(ctx, "daily:x:80", map[string]any{}); err != nil || recorded {
		t.Fatalf("duplicate alert recorded=%v err=%v", recorded, err)
	}
}

// Steward knowledge: operator prices win over list prices, critic scores are
// attributed to the reviewed job's route, and policies are versioned and
// immutable.
func TestIntegrationModelProfilesOutcomesAndPolicies(t *testing.T) {
	s := integrationStore(t)
	ctx := WithOrganization(context.Background(), integrationOrganization(t, s))
	profile, err := s.UpdateModelProfile(ctx, ModelProfileUpdate{Reference: "gemini::gemini-3.5-flash-lite", Mode: "preferred"})
	if err != nil || profile.Reference != "google-gemini::gemini-3.5-flash-lite" || profile.PriceSource != "builtin" || *profile.InputUSDPerM != 0.3 || profile.Mode != "preferred" {
		t.Fatalf("profile=%+v err=%v", profile, err)
	}
	if profile, err = s.UpdateModelProfile(ctx, ModelProfileUpdate{Reference: "openrouter::meta/llama", InputUSDPerM: ptr(0.1), OutputUSDPerM: ptr(0.2)}); err != nil || profile.PriceSource != "operator" || profile.FunctionTools {
		t.Fatalf("operator price=%+v err=%v", profile, err)
	}
	prices, err := s.ModelPrices(ctx, []string{"openrouter::meta/llama", "openai::gpt-5.6-luna", "mistral::unknown"})
	if err != nil || prices["openrouter::meta/llama"].OutputPerM != 0.2 || prices["openai::gpt-5.6-luna"].InputPerM != 0.2 || prices["mistral::unknown"].Priced {
		t.Fatalf("prices=%+v err=%v", prices, err)
	}
	if _, err = s.UpdateModelProfile(ctx, ModelProfileUpdate{Reference: "openai::x", Mode: "sometimes"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("invalid mode: %v", err)
	}

	run := specialistRunIn(t, s, ctx, "outcomes")
	work, err := s.EnsureJob(ctx, run.ID, "tool/00/00/work", "engineering", "", Assignment{Objective: "build", SuccessCriteria: []string{"done"}})
	if err != nil {
		t.Fatal(err)
	}
	completeAttempt(t, ctx, s, run.ID, "tool/00/00/work/t00", work, AttemptPlan{ModelRef: "openai::gpt-5.6-terra", EstimatedUSD: 0.01}, 1000, 200)
	if err = s.CompleteJob(ctx, run.ID, work, domain.Report{Summary: "built", Findings: []string{}, Evidence: []string{}, Uncertainties: []string{}, FollowUps: []string{}}); err != nil {
		t.Fatal(err)
	}
	review, err := s.EnsureJob(ctx, run.ID, "tool/00/00/review", "critic", work, Assignment{Objective: "review", SuccessCriteria: []string{"rate"}})
	if err != nil {
		t.Fatal(err)
	}
	completeAttempt(t, ctx, s, run.ID, "tool/00/00/review/t00", review, AttemptPlan{ModelRef: "anthropic::claude-sonnet-4-6", EstimatedUSD: 0.01}, 2000, 100)
	if err = s.CompleteJob(ctx, run.ID, review, domain.Report{Summary: "good", Findings: []string{}, Evidence: []string{}, Uncertainties: []string{}, FollowUps: []string{}, Score: ptr(8.0), Verdict: "accept"}); err != nil {
		t.Fatal(err)
	}
	outcomes, err := s.ModelOutcomes(ctx, time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, o := range outcomes {
		if o.Reference == "openai::gpt-5.6-terra" && o.Role == "engineering" {
			found = true
			if o.Tier != "standard" || o.Attempts != 1 || o.Completed != 1 || o.Jobs != 1 || o.Scored != 1 || o.ScoreSum != 8 || o.InputTokens != 1000 || o.JobCostUSD <= 0 || o.CostedJobs != 1 {
				t.Fatalf("engineering outcome=%+v", o)
			}
		}
		if o.Reference == "anthropic::claude-sonnet-4-6" && o.Role == "critic" && o.Scored != 0 {
			t.Fatalf("critic was scored by itself: %+v", o)
		}
	}
	if !found {
		t.Fatalf("outcomes=%+v", outcomes)
	}

	if err = s.SaveModelObservations(ctx, []ModelObservation{{Reference: "openai::gpt-5.6-terra", Status: "exhausted", StatusReason: "quota", Stats: map[string]any{"engineering/standard": map[string]any{"quality": 7.5}}}}); err != nil {
		t.Fatal(err)
	}
	if err = s.SaveModelObservations(ctx, []ModelObservation{{Reference: "openai::gpt-5.6-terra", Status: "exhausted", StatusReason: "quota"}}); err != nil {
		t.Fatal(err)
	}
	var changes int
	if err = s.Pool.QueryRow(ctx, "SELECT count(*) FROM events WHERE type='model.status_changed' AND record_id='openai::gpt-5.6-terra' AND organization_id=$1", OrganizationID(ctx)).Scan(&changes); err != nil || changes != 1 {
		t.Fatalf("status change events=%d err=%v", changes, err)
	}

	first, published, err := s.PublishModelPolicy(ctx, map[string]any{"slots": map[string]any{"jarvis/quick": map[string]any{"routes": []string{"openai::gpt-5.6-luna"}}}}, map[string]any{"why": 1})
	if err != nil || !published || first.Version != 1 {
		t.Fatalf("first=%+v published=%v err=%v", first, published, err)
	}
	same, published, err := s.PublishModelPolicy(ctx, map[string]any{"slots": map[string]any{"jarvis/quick": map[string]any{"routes": []string{"openai::gpt-5.6-luna"}}}}, map[string]any{"why": 2})
	if err != nil || published || same.Version != 1 {
		t.Fatalf("unchanged policy republished: %+v %v %v", same, published, err)
	}
	second, published, err := s.PublishModelPolicy(ctx, map[string]any{"slots": map[string]any{}}, nil)
	if err != nil || !published || second.Version != 2 {
		t.Fatalf("second=%+v published=%v err=%v", second, published, err)
	}
	if active, err := s.ActiveModelPolicy(ctx); err != nil || active.Version != 2 {
		t.Fatalf("active=%+v err=%v", active, err)
	}
	if _, err = s.Pool.Exec(ctx, "UPDATE model_policies SET digest='x' WHERE organization_id=$1", OrganizationID(ctx)); err == nil {
		t.Fatal("published policy was mutable")
	}
}

// integrationOrganization isolates a test's budgets, profiles, and policies.
func integrationOrganization(t *testing.T, s *Store) string {
	t.Helper()
	id := "org_" + ID()[:12]
	if _, err := s.Pool.Exec(context.Background(), "INSERT INTO organizations(id,slug,name) VALUES($1,$2,'Budget test')", id, "t-"+id[4:]); err != nil {
		t.Fatal(err)
	}
	return id
}

func specialistRunIn(t *testing.T, s *Store, ctx context.Context, title string) Run {
	t.Helper()
	raw, err := s.CreateSession(ctx, title)
	if err != nil {
		t.Fatal(err)
	}
	var session struct {
		ID string `json:"id"`
	}
	if err = json.Unmarshal(raw, &session); err != nil {
		t.Fatal(err)
	}
	config := integrationConfig()
	config.SpecialistTurns = 4
	run, err := s.Submit(ctx, Submit{SessionID: session.ID, Message: title, Key: ID()}, config)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.StartRun(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Finish(ctx, run.ID, "failed", "", "integration fixture closed") })
	return run
}
