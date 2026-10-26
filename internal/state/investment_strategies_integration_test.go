package state

import (
	"encoding/json"
	"errors"
	"paro/internal/domain"
	"paro/internal/market"
	"testing"
)

func TestIntegrationStrategySetupIsolationRecoveryAndFrozenRules(t *testing.T) {
	admin, app, ctx, other, p1, p2 := alienIntegration(t)
	setup := StrategySetup{StrategyID: "monaco", Models: map[string]string{"research": "anthropic::test", "critic": "google-gemini::test"}, Rules: testStrategyRules()}
	first, err := app.SaveStrategySetup(ctx, p1, "strategy-team", setup)
	if err != nil {
		t.Fatal(err)
	}
	duplicate, err := app.SaveStrategySetup(ctx, p1, "strategy-team", setup)
	if err != nil || duplicate.ID != first.ID {
		t.Fatal("idempotency", err)
	}
	changed := setup
	changed.Rules = nil
	if _, err = app.SaveStrategySetup(ctx, p1, "strategy-team", changed); !errors.Is(err, ErrConflict) {
		t.Fatal("changed content reused key", err)
	}
	if _, err = app.StrategySetups(other, p1); !errors.Is(err, ErrNotFound) {
		t.Fatal("cross tenant read", err)
	}
	if _, err = app.SaveStrategySetup(ctx, p2, "wrong-project", setup); !errors.Is(err, ErrNotFound) {
		t.Fatal("cross tenant write", err)
	}
	if _, err = app.SaveStrategySetup(other, p2, "strategy-team", setup); err != nil {
		t.Fatal("tenant scoped key", err)
	}
	config, err := app.SaveMarketConfig(ctx, p1, "config", DefaultMarketConfig())
	if err != nil {
		t.Fatal(err)
	}
	request := StrategyResearchRequest{ConfigID: config.ID, Strategy: market.Strategy{ID: "monaco"}, Setup: &first, Instrument: config.Watchlist[0], Model: "openai::test"}
	work, err := app.CreateStrategyResearch(ctx, p1, "frozen-research", request, []string{config.ID, first.ID}, "saved context")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = app.SaveStrategySetup(ctx, p1, "new-version", changed); err != nil {
		t.Fatal(err)
	}
	frozen, err := app.StrategyResearchSelection(ctx, work)
	if err != nil || frozen.Setup.ID != first.ID || frozen.Setup.Rules.Entry != setup.Rules.Entry {
		t.Fatal("changed frozen task", err)
	}
	if _, err = app.StrategyResearchSelection(other, work); !errors.Is(err, ErrNotFound) {
		t.Fatal("cross tenant task", err)
	}
	fresh, err := Open(t.Context(), app.Pool.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	setups, err := fresh.StrategySetups(ctx, p1)
	if err != nil || len(setups) != 1 || setups[0].Rules != nil || setups[0].Models["critic"] != "google-gemini::test" {
		t.Fatal("recovered latest setup", err)
	}
	var count int
	if err = admin.Pool.QueryRow(ctx, "SELECT count(*) FROM events WHERE record_id=$1 AND type='work.created'", first.ID).Scan(&count); err != nil || count != 1 {
		t.Fatal("duplicate audit", count, err)
	}
}

func TestIntegrationStrategyCompletionRequiresAcceptedReview(t *testing.T) {
	admin, app, ctx, _, p1, _ := alienIntegration(t)
	for _, verdict := range []string{"missing", "reject", "accept", "legacy"} {
		t.Run(verdict, func(t *testing.T) {
			config := integrationConfig()
			if verdict != "legacy" {
				config.InvestmentStrategy = &StrategyResearchRequest{Strategy: market.Strategy{ID: "macd"}}
			}
			session, err := app.CreateSession(ctx, "Strategy completion test")
			if err != nil {
				t.Fatal(err)
			}
			var selected struct{ ID string }
			if err = json.Unmarshal(session, &selected); err != nil {
				t.Fatal(err)
			}
			run, err := app.Submit(ctx, Submit{SessionID: selected.ID, ProjectID: p1, Message: "Strategy review fixture", Key: ID()}, config)
			if err != nil {
				t.Fatal(err)
			}
			if verdict == "reject" || verdict == "accept" {
				assignment := Assignment{Objective: "Examine saved hypothesis", Context: "Test fixture", SuccessCriteria: []string{"Disclose unknowns"}}
				research, err := app.EnsureJob(ctx, run.ID, "research", "research", "", assignment)
				if err != nil {
					t.Fatal(err)
				}
				report := domain.Report{Summary: "Fixture research", Findings: []string{}, Evidence: []string{}, Uncertainties: []string{}, FollowUps: []string{}}
				if err = app.CompleteJob(ctx, run.ID, research, report); err != nil {
					t.Fatal(err)
				}
				critic, err := app.EnsureJob(ctx, run.ID, "critic", "critic", research, assignment)
				if err != nil {
					t.Fatal(err)
				}
				report.Verdict = verdict
				if err = app.CompleteJob(ctx, run.ID, critic, report); err != nil {
					t.Fatal(err)
				}
			}
			for i := 0; i < 2; i++ {
				if err = app.Finish(ctx, run.ID, "completed", "Hypothesis research, not trading advice", ""); err != nil {
					t.Fatal(err)
				}
			}
			read, err := app.Run(ctx, run.ID)
			if err != nil {
				t.Fatal(err)
			}
			want := "failed"
			if verdict == "accept" || verdict == "legacy" {
				want = "completed"
			}
			if read.Status != want || (want == "failed" && (read.Answer != "" || read.Error == "")) {
				t.Fatal("unreviewed answer published or compatibility broken", read.Status)
			}
			var count int
			if err = admin.Pool.QueryRow(ctx, "SELECT count(*) FROM events WHERE run_id=$1 AND type=$2", run.ID, "run."+want).Scan(&count); err != nil || count != 1 {
				t.Fatal("duplicate completion", count, err)
			}
		})
	}
}
