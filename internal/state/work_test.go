package state

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
)

func sampleWork() WorkInput {
	return WorkInput{Kind: "task", Title: "Compare deployment options", Key: ID(), Brief: WorkBrief{Outcome: "Choose a recovery strategy", Criteria: []string{"Compare three options with recovery evidence"}, Deliverable: "Comparison table", Priority: "normal", Sensitivity: "internal", Uncertainty: "report_blockers"}}
}
func TestWorkValidation(t *testing.T) {
	for name, mutate := range map[string]func(*WorkInput){
		"unknown type":        func(in *WorkInput) { in.Kind = "agent" },
		"empty title":         func(in *WorkInput) { in.Title = "  " },
		"missing outcome":     func(in *WorkInput) { in.Brief.Outcome = "" },
		"missing criteria":    func(in *WorkInput) { in.Brief.Criteria = nil },
		"blank criterion":     func(in *WorkInput) { in.Brief.Criteria = []string{" "} },
		"missing deliverable": func(in *WorkInput) { in.Brief.Deliverable = "" },
		"orphan subtask":      func(in *WorkInput) { in.Kind = "subtask" },
		"task parent":         func(in *WorkInput) { in.ParentID = "parent" },
		"invalid uncertainty": func(in *WorkInput) { in.Brief.Uncertainty = "grant_permissions" },
		"invalid date":        func(in *WorkInput) { in.Brief.TargetDate = "2026-02-30" },
		"oversized brief":     func(in *WorkInput) { in.Brief.Context = strings.Repeat("x", 16001) },
		"duplicate inputs":    func(in *WorkInput) { in.Brief.InputIDs = []string{"a", "a"} },
		"missing source":      func(in *WorkInput) { in.Kind = "input"; in.Brief.Content = "material" },
		"missing content":     func(in *WorkInput) { in.Kind = "input"; in.Brief.Source = "source" },
		"nested inputs": func(in *WorkInput) {
			in.Kind = "input"
			in.Brief.Source = "a"
			in.Brief.Content = "b"
			in.Brief.InputIDs = []string{"c"}
		},
		"invalid priority": func(in *WorkInput) { in.Brief.Priority = "urgent" },
		"missing key":      func(in *WorkInput) { in.Key = "" },
	} {
		t.Run(name, func(t *testing.T) {
			in := sampleWork()
			mutate(&in)
			if err := in.Validate(); !errors.Is(err, ErrInvalid) {
				t.Fatalf("got %v", err)
			}
		})
	}
	for _, kind := range []string{"project", "task", "subtask", "input"} {
		t.Run("valid "+kind, func(t *testing.T) {
			in := sampleWork()
			in.Kind = kind
			if kind == "subtask" {
				in.ParentID = "parent"
			}
			if kind == "input" {
				in.Brief.Source = "supplied text"
				in.Brief.Content = "observation"
			}
			if err := in.Validate(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestIntegrationWorkLifecycle(t *testing.T) {
	s := integrationStore(t)
	ctx := context.Background()
	create := func(in WorkInput) map[string]any {
		t.Helper()
		raw, err := s.CreateWork(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		var record map[string]any
		if err = json.Unmarshal(raw, &record); err != nil {
			t.Fatal(err)
		}
		return record
	}
	projectIn := sampleWork()
	projectIn.Kind = "project"
	project := create(projectIn)
	projectID := project["project_id"].(string)
	input := sampleWork()
	input.Kind = "input"
	input.ProjectID = projectID
	input.Brief.Source = "test document"
	input.Brief.Content = "Recovery measured at 42 seconds"
	source := create(input)
	task := sampleWork()
	task.ProjectID = projectID
	task.Brief.InputIDs = []string{source["id"].(string)}
	saved := create(task)
	if again := create(task); again["id"] != saved["id"] {
		t.Fatal("duplicate saved work")
	}
	task.Title = "different"
	if _, err := s.CreateWork(ctx, task); !errors.Is(err, ErrConflict) {
		t.Fatalf("changed idempotency content: %v", err)
	}
	if !strings.Contains(saved["prompt"].(string), "42 seconds") || !strings.Contains(saved["prompt"].(string), source["ref"].(string)) {
		t.Fatal("missing cited input snapshot")
	}
	// Changing a project after the task was saved cannot change the frozen brief.
	description := "CHANGED PROJECT CONTEXT"
	if _, err := s.UpdateProject(ctx, projectID, ProjectInput{Description: &description}); err != nil {
		t.Fatal(err)
	}
	launch := Submit{WorkID: saved["id"].(string), Key: ID()}
	var wg sync.WaitGroup
	results := make(chan Run, 4)
	errs := make(chan error, 4)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := s.Submit(ctx, launch, integrationConfig())
			results <- r
			errs <- err
		}()
	}
	wg.Wait()
	close(results)
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	var run Run
	for r := range results {
		if run.ID != "" && run.ID != r.ID {
			t.Fatal("duplicate runs")
		}
		run = r
	}
	if run.Message != saved["prompt"] || strings.Contains(run.Message, description) {
		t.Fatal("run did not freeze saved snapshot")
	}
	var n int
	if err := s.Pool.QueryRow(ctx, "SELECT count(*) FROM events WHERE record_id=$1 AND type='work.launched'", launch.WorkID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("launch events=%d: %v", n, err)
	}
	if err := s.Finish(ctx, run.ID, "completed", "Review complete", ""); err != nil {
		t.Fatal(err)
	}
	raw, err := s.Get(ctx, "work_items", launch.WorkID)
	if err != nil || !strings.Contains(string(raw), `"status": "completed"`) {
		t.Fatalf("status projection: %s %v", raw, err)
	}
	// New process/pool sees the same saved work and results.
	reopened, err := Open(ctx, s.Pool.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if r, err := reopened.Run(ctx, run.ID); err != nil || r.Answer != "Review complete" {
		t.Fatalf("recovery: %v", err)
	}
	sub := sampleWork()
	sub.Kind = "subtask"
	sub.ParentID = launch.WorkID
	sub.Brief.Outcome = "Verify recovery measurements"
	child := create(sub)
	if child["project_id"] != projectID || !strings.Contains(child["prompt"].(string), launch.WorkID) {
		t.Fatal("parent context missing")
	}
	sub.Key = ID()
	sub.ParentID = child["id"].(string)
	if _, err = s.CreateWork(ctx, sub); !errors.Is(err, ErrInvalid) {
		t.Fatal("nested subtask accepted", err)
	}
	other := sampleWork()
	other.Brief.InputIDs = []string{source["id"].(string)}
	if _, err = s.CreateWork(ctx, other); !errors.Is(err, ErrInvalid) {
		t.Fatal("cross-project input accepted", err)
	}
	if _, err = s.Submit(ctx, Submit{WorkID: source["id"].(string), Key: ID()}, integrationConfig()); !errors.Is(err, ErrInvalid) {
		t.Fatal("input launched", err)
	}
	if _, err = s.Pool.Exec(ctx, "UPDATE work_items SET prompt='tampered' WHERE id=$1", launch.WorkID); err == nil {
		t.Fatal("mutable saved brief")
	}
}
