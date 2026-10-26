package state

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
)

func testIncome() IncomeOpportunityInput {
	return IncomeOpportunityInput{Title: "Original educational Reels", Key: "starter", Content: IncomeContent{Category: "content", Description: "Original explainers in one niche", Audience: "Local service businesses", Monetization: "Sell a small original video package", UnitsLow: 0, UnitsHigh: 4, PricePLN: 300, MonthlyCostPLN: 50, StartupCostPLN: 100, WeeklyHours: 5, FirstIncome: "1–3 months, uncertain", Assumptions: "Four paying clients is an untested hypothesis, not a measured conversion rate.", Risks: "No clients; rights and platform eligibility; delivery effort.", Agents: []string{"research", "engineering", "critic"}, Steps: []string{"Validate demand", "Draft original assets", "Review before publishing"}, Requirements: []string{"Owner account and explicit publication approval"}, Sources: []string{"https://support.google.com/youtube/answer/72851"}, Origin: "starter"}}
}
func TestIncomeValidation(t *testing.T) {
	if err := testIncome().Validate(); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*IncomeOpportunityInput){
		func(in *IncomeOpportunityInput) { in.Content.UnitsLow = -1 },
		func(in *IncomeOpportunityInput) { in.Content.UnitsLow = 10; in.Content.UnitsHigh = 1 },
		func(in *IncomeOpportunityInput) { in.Content.StartupCostPLN = -1 },
		func(in *IncomeOpportunityInput) { in.Content.Sources = []string{"javascript:alert(1)"} },
		func(in *IncomeOpportunityInput) { in.Content.Origin = "verified_income" },
		func(in *IncomeOpportunityInput) { in.Content.Agents = nil },
		func(in *IncomeOpportunityInput) { in.Key = "" },
	} {
		in := testIncome()
		mutate(&in)
		if !errors.Is(in.Validate(), ErrInvalid) {
			t.Fatal("invalid assumption accepted", in)
		}
	}
	for _, in := range []IncomeResearchInput{{BudgetPLN: -1, WeeklyHours: 5, Focus: "test"}, {BudgetPLN: 100, WeeklyHours: 0, Focus: "test"}, {BudgetPLN: 100, WeeklyHours: 5}} {
		if in.Validate() == nil {
			t.Fatal("invalid research accepted")
		}
	}
	if (IncomeResearchInput{BudgetPLN: 0, WeeklyHours: 1, Focus: "No-cash experiment"}).Validate() != nil {
		t.Fatal("zero budget rejected")
	}
}
func TestIntegrationIncomeIsolationPersistenceAndConcurrentImplementation(t *testing.T) {
	admin, app, ctx, other, p1, p2 := alienIntegration(t)
	idea, err := app.CreateIncomeOpportunity(ctx, p1, testIncome())
	if err != nil {
		t.Fatal(err)
	}
	again, err := app.CreateIncomeOpportunity(ctx, p1, testIncome())
	if err != nil || again.ID != idea.ID {
		t.Fatal("duplicate idea", err)
	}
	changed := testIncome()
	changed.Content.PricePLN++
	if _, err = app.CreateIncomeOpportunity(ctx, p1, changed); !errors.Is(err, ErrConflict) {
		t.Fatal("changed key", err)
	}
	if _, err = app.CreateIncomeOpportunity(other, p2, testIncome()); err != nil {
		t.Fatal("organization key scope", err)
	}
	for _, foreign := range []context.Context{other} {
		if _, err = app.IncomeOpportunities(foreign, p1); !errors.Is(err, ErrNotFound) {
			t.Fatal("foreign read", err)
		}
		if _, err = app.EnsureIncomeImplementation(foreign, p1, idea.ID); !errors.Is(err, ErrNotFound) {
			t.Fatal("foreign implement", err)
		}
	}
	if _, err = app.EnsureIncomeImplementation(ctx, p2, idea.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign project", err)
	}
	if _, err = app.CreateIncomeOpportunity(ctx, p2, testIncome()); !errors.Is(err, ErrConflict) && !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign write", err)
	}
	start := make(chan struct{})
	ids := make(chan string, 8)
	errs := make(chan error, 8)
	var group sync.WaitGroup
	for i := 0; i < 8; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			<-start
			id, e := app.EnsureIncomeImplementation(ctx, p1, idea.ID)
			ids <- id
			errs <- e
		}()
	}
	close(start)
	group.Wait()
	close(ids)
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	var id string
	for got := range ids {
		if id != "" && got != id {
			t.Fatal("duplicate implementation")
		}
		id = got
	}
	// A different actor still finds the same implementation, retaining creator attribution.
	if got, e := app.EnsureIncomeImplementation(WithActor(ctx, "user:another"), p1, idea.ID); e != nil || got != id {
		t.Fatal("cross-user duplicate", e)
	}
	run, err := app.Submit(ctx, Submit{WorkID: id, Key: "income-run:" + id}, integrationConfig())
	if err != nil {
		t.Fatal(err)
	}
	retry, err := app.Submit(ctx, Submit{WorkID: id, Key: "income-run:" + id}, integrationConfig())
	if err != nil || retry.ID != run.ID {
		t.Fatal("duplicate run", err)
	}
	work, err := app.IncomeWork(ctx, p1)
	if err != nil || len(work) != 1 || work[0].RunID != run.ID || work[0].Status != "queued" {
		t.Fatal("work", work, err)
	}
	research := IncomeResearchInput{BudgetPLN: 100, WeeklyHours: 5, Focus: "Original, legitimate products"}
	researchID, err := app.CreateIncomeResearch(ctx, p1, "research", research)
	if err != nil {
		t.Fatal(err)
	}
	repeatID, err := app.CreateIncomeResearch(ctx, p1, "research", research)
	if err != nil || repeatID != researchID {
		t.Fatal("research duplicate", err)
	}
	fresh, err := Open(t.Context(), app.Pool.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	saved, err := fresh.IncomeOpportunities(ctx, p1)
	if err != nil || len(saved) != 1 || saved[0].ID != idea.ID {
		t.Fatal("recovery", err)
	}
	raw, err := fresh.WorkItem(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	var record map[string]any
	if json.Unmarshal(raw, &record) != nil {
		t.Fatal("work record")
	}
	var events int
	if err = admin.Pool.QueryRow(ctx, "SELECT count(*) FROM events WHERE record_id=$1 AND type='work.created'", id).Scan(&events); err != nil || events != 1 {
		t.Fatal("duplicate event", events, err)
	}
}

func TestIntegrationIncomeSavedWorkStartScopeAndRecovery(t *testing.T) {
	admin, app, ctx, other, project, foreignProject := alienIntegration(t)
	workID, err := app.CreateIncomeResearch(ctx, project, ID(), IncomeResearchInput{BudgetPLN: 0, WeeklyHours: 2, Focus: "Saved no-cash research"})
	if err != nil {
		t.Fatal(err)
	}
	saved, err := app.IncomeWorkToStart(ctx, project, workID)
	if err != nil || saved.ID != workID || saved.RunID != "" {
		t.Fatal("saved unstarted research", saved, err)
	}
	for _, tc := range []struct {
		ctx         context.Context
		project, id string
	}{
		{other, project, workID}, {ctx, foreignProject, workID}, {ctx, project, "WRK-000001"}, {ctx, project, ID()},
	} {
		if _, err = app.IncomeWorkToStart(tc.ctx, tc.project, tc.id); !errors.Is(err, ErrNotFound) {
			t.Fatal("out-of-scope identity accepted", tc.project, tc.id, err)
		}
	}
	// Even matching source labels do not make an input launchable.
	idea, err := app.CreateIncomeOpportunity(ctx, project, testIncome())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = app.IncomeWorkToStart(ctx, project, idea.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("input accepted as executable work", err)
	}
	plain := WorkInput{Kind: "task", Title: "Unrelated work", ProjectID: project, Key: ID(), Brief: incomeBrief("Unrelated task")}
	raw, err := app.CreateWork(ctx, plain)
	if err != nil {
		t.Fatal(err)
	}
	var unrelated struct{ ID string }
	if err = json.Unmarshal(raw, &unrelated); err != nil {
		t.Fatal(err)
	}
	if _, err = app.IncomeWorkToStart(ctx, project, unrelated.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("non-Income task accepted", err)
	}
	// A fresh Store recovers the original prompt and configuration, without
	// needing the browser's lost research-creation key.
	fresh, err := Open(t.Context(), app.Pool.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	run, err := fresh.Submit(ctx, Submit{WorkID: saved.ID, Key: "income-run:" + saved.ID}, integrationConfig())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = app.Finish(ctx, run.ID, "failed", "", "Credential-free fixture closed") }()
	recovered, err := fresh.IncomeWorkToStart(ctx, project, saved.ID)
	if err != nil || recovered.RunID != run.ID {
		t.Fatal("linked run not recovered", recovered, err)
	}
	// A corrupt link to another project's run must never be returned by this
	// endpoint, even when both records belong to the same organization.
	title := "Other Income project"
	projectRaw, err := app.CreateProject(ctx, ProjectInput{Title: &title})
	if err != nil {
		t.Fatal(err)
	}
	var second struct{ ID string }
	if err = json.Unmarshal(projectRaw, &second); err != nil {
		t.Fatal(err)
	}
	secondID, err := app.CreateIncomeResearch(ctx, second.ID, ID(), IncomeResearchInput{WeeklyHours: 2, Focus: "Separate research"})
	if err != nil {
		t.Fatal(err)
	}
	// Use an otherwise unlinked session run: existing task/run links are
	// immutable, and one run cannot be attached to multiple tasks.
	sessionRaw, err := app.CreateSession(ctx, "Cross-project link fixture")
	if err != nil {
		t.Fatal(err)
	}
	var session struct{ ID string }
	if err = json.Unmarshal(sessionRaw, &session); err != nil {
		t.Fatal(err)
	}
	orphan, err := app.Submit(ctx, Submit{SessionID: session.ID, ProjectID: project, Message: "Credential-free link fixture", Key: ID()}, integrationConfig())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = app.Finish(ctx, orphan.ID, "failed", "", "Credential-free fixture closed") }()
	if _, err = admin.Pool.Exec(ctx, "UPDATE work_items SET run_id=$2 WHERE id=$1", secondID, orphan.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = fresh.IncomeWorkToStart(ctx, second.ID, secondID); !errors.Is(err, ErrNotFound) {
		t.Fatal("cross-project run accepted", err)
	}
}
