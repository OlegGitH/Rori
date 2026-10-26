package state

import (
	"encoding/json"
	"errors"
	"sync"
	"testing"
)

func contextFixture() AlienProjectContextInput {
	return AlienProjectContextInput{AlienProjectContent: AlienProjectContent{Goal: "Finish the separate Radar app", Rules: "Do not deploy. Never paste secrets. Verify news references.", Architecture: "Next.js app with scoped API", Setup: "Run npm test; keys stay in the vault", CurrentState: "Parser implemented", NextSteps: "Check sources and run tests", References: []string{"docs/world-future-radar.md"}}, Key: ID()}
}
func TestIntegrationAlienProjectContextVersionsAndIsolation(t *testing.T) {
	admin, app, ctx, other, project, foreign := alienIntegration(t)
	input := contextFixture()
	one, err := app.SaveAlienProjectContext(ctx, project, input)
	if err != nil {
		t.Fatal(err)
	}
	if one.Version != 1 {
		t.Fatal("bad initial version")
	}
	same, err := app.SaveAlienProjectContext(ctx, project, input)
	if err != nil || same.ID != one.ID {
		t.Fatal("duplicate revision", err)
	}
	changed := input
	changed.Rules = "changed"
	if _, err = app.SaveAlienProjectContext(ctx, project, changed); !errors.Is(err, ErrConflict) {
		t.Fatal("different content reused key", err)
	}
	if _, err = app.AlienProjectContext(other, project); !errors.Is(err, ErrNotFound) {
		t.Fatal("cross-organization read", err)
	}
	if _, err = app.SaveAlienProjectContext(ctx, foreign, input); !errors.Is(err, ErrNotFound) {
		t.Fatal("cross-organization write", err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v := contextFixture()
			v.BaseVersion = 1
			_, e := app.SaveAlienProjectContext(ctx, project, v)
			results <- e
		}()
	}
	wg.Wait()
	close(results)
	ok, conflict := 0, 0
	for e := range results {
		if e == nil {
			ok++
		} else if errors.Is(e, ErrConflict) {
			conflict++
		} else {
			t.Fatal(e)
		}
	}
	if ok != 1 || conflict != 1 {
		t.Fatal("concurrent update not fenced", ok, conflict)
	}
	reopened, err := Open(t.Context(), app.Pool.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	recovered, err := reopened.AlienProjectContext(ctx, project)
	if err != nil || recovered.Current.Version != 2 || recovered.Current.Content.Rules != input.Rules {
		t.Fatal("restart lost context", err)
	}
	var revisions, events int
	admin.Pool.QueryRow(t.Context(), "SELECT count(*) FROM alien_project_context WHERE project_id=$1", project).Scan(&revisions)
	admin.Pool.QueryRow(t.Context(), "SELECT count(*) FROM events WHERE record_id=$1 AND type='alien.project_context_saved'", project).Scan(&events)
	if revisions != 2 || events != 2 {
		t.Fatal("revisions/events duplicated", revisions, events)
	}
	if _, err = admin.Pool.Exec(t.Context(), "UPDATE alien_project_context SET content='{}' WHERE id=$1", one.ID); err == nil {
		t.Fatal("project revision mutable")
	}
	var forced bool
	if err = admin.Pool.QueryRow(t.Context(), "SELECT relrowsecurity AND relforcerowsecurity FROM pg_class WHERE relname='alien_project_context'").Scan(&forced); err != nil || !forced {
		t.Fatal("missing forced RLS", err)
	}
}
func TestIntegrationAlienDifferentAgentContinuation(t *testing.T) {
	_, app, ctx, _, project, _ := alienIntegration(t)
	first, identity1, _ := mustAlien(t, app, ctx, project)
	second, identity2, _ := mustAlien(t, app, ctx, project)
	revision1, err := app.SaveAlienProjectContext(ctx, project, contextFixture())
	if err != nil {
		t.Fatal(err)
	}
	task, err := app.CreateAlienTask(ctx, testAlienTask(first, project))
	if err != nil {
		t.Fatal(err)
	}
	claim1, err := app.ClaimAlienTask(ctx, identity1, task)
	if err != nil {
		t.Fatal(err)
	}
	checkpoint, err := app.SaveAlienProgress(ctx, identity1, task, "checkpoint", AlienProgress{Lease: claim1.Lease, Key: "parser", Summary: "Parser saved; not reviewed", NextSteps: "Validate source links"})
	if err != nil {
		t.Fatal(err)
	}
	revision := contextFixture()
	revision.BaseVersion = revision1.Version
	revision.Rules = "Still no deployment; add accessibility tests"
	revision2, err := app.SaveAlienProjectContext(ctx, project, revision)
	if err != nil {
		t.Fatal(err)
	}
	read, err := app.AlienTaskContext(ctx, task, first)
	if err != nil {
		t.Fatal(err)
	}
	var packet struct {
		Context struct {
			Version int `json:"version"`
		} `json:"project_context"`
	}
	if err = json.Unmarshal(read.Task.Context, &packet); err != nil {
		t.Fatal(err)
	}
	if packet.Context.Version != 1 || read.ProjectContext.Current.Version != 2 {
		t.Fatal("active claim rules changed silently")
	}
	handover := AlienHandover{AgentID: second, ExpectedAgentID: first, Note: "Continue from parser checkpoint", Key: "transfer"}
	if err = app.HandoverAlienTask(ctx, task, handover); err != nil {
		t.Fatal(err)
	}
	if err = app.HandoverAlienTask(ctx, task, handover); err != nil {
		t.Fatal("duplicate handover", err)
	}
	if _, err = app.AlienTaskContext(ctx, task, first); !errors.Is(err, ErrNotFound) {
		t.Fatal("old guest still reads transferred task", err)
	}
	if _, err = app.SaveAlienProgress(ctx, identity1, task, "checkpoint", AlienProgress{Lease: claim1.Lease, Key: "stale", Summary: "Stale write"}); !errors.Is(err, ErrNotFound) {
		t.Fatal("old guest wrote after handover", err)
	}
	next, err := app.ClaimAlienTask(ctx, identity2, task)
	if err != nil {
		t.Fatal(err)
	}
	if next.Lease == claim1.Lease || len(next.Entries) != 2 || next.Entries[0].ID != checkpoint || next.ProjectContext.Current.ID != revision2.ID {
		t.Fatal("handover lost continuation")
	}
	if err = json.Unmarshal(next.Task.Context, &packet); err != nil || packet.Context.Version != 2 {
		t.Fatal("successor did not pin latest rules", err)
	}
	if len(next.ProjectContext.Recent) != 1 || next.ProjectContext.Recent[0].EntryID != checkpoint || next.ProjectContext.Recent[0].Status != "running" {
		t.Fatal("project progress not shared")
	}
	progress := AlienProgress{Lease: next.Lease, Key: "successor", Summary: "Continued with another assistant"}
	if _, err = app.SaveAlienProgress(ctx, identity2, task, "report", progress); err != nil {
		t.Fatal(err)
	}
	if err = app.HandoverAlienTask(ctx, task, AlienHandover{AgentID: first, ExpectedAgentID: second, Key: "bypass-review"}); !errors.Is(err, ErrConflict) {
		t.Fatal("handover bypassed report review", err)
	}
}
func TestIntegrationAlienHandoverRequiresProjectGrant(t *testing.T) {
	_, app, ctx, other, project, _ := alienIntegration(t)
	first, _, _ := mustAlien(t, app, ctx, project)
	title := "Other project"
	raw, err := app.CreateProject(ctx, ProjectInput{Title: &title})
	if err != nil {
		t.Fatal(err)
	}
	var p struct{ ID string }
	json.Unmarshal(raw, &p)
	outsider, _, _ := mustAlien(t, app, ctx, p.ID)
	task, err := app.CreateAlienTask(ctx, testAlienTask(first, project))
	if err != nil {
		t.Fatal(err)
	}
	if err = app.HandoverAlienTask(ctx, task, AlienHandover{AgentID: outsider, ExpectedAgentID: first, Key: "scope"}); !errors.Is(err, ErrNotFound) {
		t.Fatal("grant expanded by transfer", err)
	}
	if err = app.HandoverAlienTask(other, task, AlienHandover{AgentID: outsider, ExpectedAgentID: first, Key: "foreign"}); !errors.Is(err, ErrNotFound) {
		t.Fatal("cross-organization transfer", err)
	}
	second, _, _ := mustAlien(t, app, ctx, project)
	third, _, _ := mustAlien(t, app, ctx, project)
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for _, next := range []string{second, third} {
		wg.Add(1)
		go func(next string) {
			defer wg.Done()
			results <- app.HandoverAlienTask(ctx, task, AlienHandover{AgentID: next, ExpectedAgentID: first, Key: ID()})
		}(next)
	}
	wg.Wait()
	close(results)
	success, conflict := 0, 0
	for err := range results {
		if err == nil {
			success++
		} else if errors.Is(err, ErrConflict) {
			conflict++
		} else {
			t.Fatal(err)
		}
	}
	if success != 1 || conflict != 1 {
		t.Fatal("competing handovers not fenced", success, conflict)
	}
	saved, err := app.AlienTaskContext(ctx, task, "")
	if err != nil || len(saved.Entries) != 1 || saved.Task.Status != "queued" {
		t.Fatal("duplicate handover history", err)
	}
}
