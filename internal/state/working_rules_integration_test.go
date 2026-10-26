package state

import (
	"encoding/json"
	"errors"
	"sync"
	"testing"
)

func TestIntegrationWorkingRulesPersistenceIsolationAndConcurrentEdits(t *testing.T) {
	admin, app, ctx, other, _, _ := alienIntegration(t)
	empty, err := app.WorkingRules(ctx)
	if err != nil || empty.Version != 0 {
		t.Fatal("new organization defaults", err)
	}
	in := WorkingRulesInput{WorkingRulesContent: WorkingRulesContent{Rules: "Never export secrets", BumpVersion: true, VerifyDeployment: true}, Key: "same-key"}
	one, err := app.SaveWorkingRules(ctx, in)
	if err != nil || one.Version != 1 {
		t.Fatal("first rules", err)
	}
	again, err := app.SaveWorkingRules(ctx, in)
	if err != nil || again.ID != one.ID {
		t.Fatal("idempotent save", err)
	}
	changed := in
	changed.Rules = "different"
	if _, err = app.SaveWorkingRules(ctx, changed); !errors.Is(err, ErrConflict) {
		t.Fatal("key changed content", err)
	}
	foreign, err := app.WorkingRules(other)
	if err != nil || foreign.Version != 0 {
		t.Fatal("rules crossed organizations", err)
	}
	if foreign, err = app.SaveWorkingRules(other, in); err != nil || foreign.ID == one.ID {
		t.Fatal("idempotency not scoped", err)
	}
	// Explicit query scope also protects administrative/test connections that
	// have BYPASSRLS; the live application role remains subject to forced RLS.
	if selected, err := admin.WorkingRules(ctx); err != nil || selected.ID != one.ID {
		t.Fatal("privileged connection ignored organization context", err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			revision := in
			revision.Key = ID()
			revision.BaseVersion = 1
			_, err := app.SaveWorkingRules(ctx, revision)
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	ok, conflicts := 0, 0
	for err := range results {
		if err == nil {
			ok++
		} else if errors.Is(err, ErrConflict) {
			conflicts++
		} else {
			t.Fatal(err)
		}
	}
	if ok != 1 || conflicts != 1 {
		t.Fatal("concurrent edits not fenced", ok, conflicts)
	}
	reopened, err := Open(t.Context(), app.Pool.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	recovered, err := reopened.WorkingRules(ctx)
	if err != nil || recovered.Version != 2 || recovered.Content.Rules != in.Rules {
		t.Fatal("lost rules after process recreation", err)
	}
	var rows, events int
	if err = admin.Pool.QueryRow(t.Context(), "SELECT count(*) FROM organization_working_rules WHERE organization_id=$1", OrganizationID(ctx)).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if err = admin.Pool.QueryRow(t.Context(), "SELECT count(*) FROM events WHERE organization_id=$1 AND type='working_rules.saved'", OrganizationID(ctx)).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if rows != 2 || events != 2 {
		t.Fatal("revision/event transaction", rows, events)
	}
	var rls, forced bool
	if err = admin.Pool.QueryRow(t.Context(), "SELECT relrowsecurity,relforcerowsecurity FROM pg_class WHERE oid='organization_working_rules'::regclass").Scan(&rls, &forced); err != nil || !rls || !forced {
		t.Fatal("missing forced RLS", err)
	}
	if _, err = admin.Pool.Exec(t.Context(), "UPDATE organization_working_rules SET actor='tampered' WHERE id=$1", one.ID); err == nil {
		t.Fatal("immutable rules changed")
	}
}

func TestIntegrationWorkingRulesFrozenInRunsAndAlienClaims(t *testing.T) {
	admin, app, ctx, _, project, _ := alienIntegration(t)
	first, err := app.SaveWorkingRules(ctx, WorkingRulesInput{WorkingRulesContent: WorkingRulesContent{Rules: "Original rules", BumpVersion: true, VerifyDeployment: true}, Key: ID()})
	if err != nil {
		t.Fatal(err)
	}
	shared, err := app.SaveAlienProjectContext(ctx, project, contextFixture())
	if err != nil {
		t.Fatal(err)
	}
	session, err := app.CreateSession(ctx, "Working rules test")
	if err != nil {
		t.Fatal(err)
	}
	var s struct{ ID string }
	if json.Unmarshal(session, &s) != nil {
		t.Fatal("session")
	}
	submission := Submit{SessionID: s.ID, ProjectID: project, Message: "Review project", Key: ID()}
	run, err := app.Submit(ctx, submission, integrationConfig())
	if err != nil {
		t.Fatal("submit", err)
	}
	if run.Config.WorkingRules.Version != 1 || run.Config.ProjectContext.ID != shared.ID {
		t.Fatal("run context not frozen")
	}
	// A retried submission returns the old context despite new standing rules.
	second, err := app.SaveWorkingRules(ctx, WorkingRulesInput{WorkingRulesContent: WorkingRulesContent{Rules: "New rules"}, BaseVersion: 1, Key: ID()})
	if err != nil {
		t.Fatal(err)
	}
	saved, err := app.Submit(ctx, submission, integrationConfig())
	if err != nil || saved.Config.WorkingRules.ID != first.ID {
		t.Fatal("active run rules changed", err)
	}
	agent, identity, _ := mustAlien(t, app, ctx, project)
	task, err := app.CreateAlienTask(ctx, testAlienTask(agent, project))
	if err != nil {
		t.Fatal(err)
	}
	claim, err := app.ClaimAlienTask(ctx, identity, task)
	if err != nil {
		t.Fatal(err)
	}
	var packet struct {
		WorkingRules WorkingRules `json:"working_rules"`
		Instructions string       `json:"working_rules_instructions"`
	}
	if json.Unmarshal(claim.Task.Context, &packet) != nil || packet.WorkingRules.ID != second.ID || packet.Instructions == "" {
		t.Fatal("guest missing working rules")
	}
	third, err := app.SaveWorkingRules(ctx, WorkingRulesInput{WorkingRulesContent: WorkingRulesContent{Rules: "Resume rules"}, BaseVersion: 2, Key: ID()})
	if err != nil {
		t.Fatal(err)
	}
	current, err := app.AlienTaskContext(ctx, task, "")
	if err != nil {
		t.Fatal(err)
	}
	if json.Unmarshal(current.Task.Context, &packet) != nil || packet.WorkingRules.ID != second.ID {
		t.Fatal("active lease rules changed")
	}
	// Expiration/resumption intentionally picks up the latest revision, just as
	// project context does; the original frozen native run remains unchanged.
	if _, err = admin.Pool.Exec(t.Context(), "UPDATE alien_tasks SET lease_until=now()-interval '1 minute' WHERE id=$1", task); err != nil {
		t.Fatal(err)
	}
	resumed, err := app.ClaimAlienTask(ctx, identity, task)
	if err != nil || json.Unmarshal(resumed.Task.Context, &packet) != nil || packet.WorkingRules.ID != third.ID {
		t.Fatal("resumed claim missing current guidance", err)
	}
}
