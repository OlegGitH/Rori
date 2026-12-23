package state

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
)

func sampleBatch() BatchInput {
	return BatchInput{Title: "Focused work", Mode: "chunk", Concurrency: 1, PauseOnFailure: true, WorkIDs: []string{"a"}, Key: ID()}
}
func TestExecutionBatchValidation(t *testing.T) {
	for _, hours := range []int{1, 2, 3, 4, 5, 6, 7} {
		in := sampleBatch()
		in.Mode = "window"
		in.Hours = hours
		if err := in.Validate(); err != nil {
			t.Fatal(hours, err)
		}
	}
	for name, mutate := range map[string]func(*BatchInput){"empty": func(in *BatchInput) { in.Title = " " }, "unbounded": func(in *BatchInput) { in.WorkIDs = nil }, "duplicate": func(in *BatchInput) { in.WorkIDs = []string{"a", "a"} }, "too many": func(in *BatchInput) { in.WorkIDs = make([]string, 51) }, "hours chunk": func(in *BatchInput) { in.Hours = 1 }, "window zero": func(in *BatchInput) { in.Mode = "window" }, "window eight": func(in *BatchInput) { in.Mode = "window"; in.Hours = 8 }, "concurrency": func(in *BatchInput) { in.Concurrency = 4 }, "zero concurrency": func(in *BatchInput) { in.Concurrency = 0 }, "unknown mode": func(in *BatchInput) { in.Mode = "all" }, "missing key": func(in *BatchInput) { in.Key = "" }} {
		t.Run(name, func(t *testing.T) {
			in := sampleBatch()
			mutate(&in)
			if !errors.Is(in.Validate(), ErrInvalid) {
				t.Fatal("accepted invalid policy")
			}
		})
	}
}
func batchWork(t *testing.T, s *Store, ctx context.Context, project string) string {
	t.Helper()
	in := sampleWork()
	in.ProjectID = project
	in.Key = ID()
	raw, err := s.CreateWork(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	var out struct{ ID string }
	if err = json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out.ID
}
func createBatch(t *testing.T, s *Store, ctx context.Context, works ...string) ExecutionBatch {
	t.Helper()
	in := sampleBatch()
	in.WorkIDs = works
	b, err := s.CreateExecutionBatch(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func admitBatch(t *testing.T, s *Store, ctx context.Context, b ExecutionBatch, work string) Run {
	t.Helper()
	r, err := s.Submit(ctx, Submit{BatchID: b.ID, WorkID: work, Key: "batch-test/" + b.ID + "/" + work}, integrationConfig())
	if err != nil {
		t.Fatal(err)
	}
	return r
}
func TestIntegrationExecutionBatchIsolationAndIdempotency(t *testing.T) {
	admin, app, ctx, other, project, foreign := alienIntegration(t)
	w := batchWork(t, app, ctx, project)
	in := sampleBatch()
	in.WorkIDs = []string{w}
	b, err := app.CreateExecutionBatch(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	same, err := app.CreateExecutionBatch(ctx, in)
	if err != nil || same.ID != b.ID {
		t.Fatal("duplicate", err)
	}
	in.Title = "Changed"
	if _, err = app.CreateExecutionBatch(ctx, in); err == nil {
		t.Fatal("changed key accepted")
	}
	if _, err = app.ExecutionBatch(other, b.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign read", err)
	}
	if err = app.ControlExecutionBatch(other, b.ID, "start"); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign control", err)
	}
	in = sampleBatch()
	in.WorkIDs = []string{batchWork(t, app, other, foreign)}
	if _, err = app.CreateExecutionBatch(ctx, in); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign task", err)
	}
	for _, table := range []string{"execution_batches", "execution_batch_items"} {
		var forced bool
		if err = admin.Pool.QueryRow(ctx, "SELECT relrowsecurity AND relforcerowsecurity FROM pg_class WHERE relname=$1", table).Scan(&forced); err != nil || !forced {
			t.Fatal("missing forced RLS", table, err)
		}
	}
	if _, err = app.Submit(ctx, Submit{WorkID: w, Key: ID()}, integrationConfig()); err == nil {
		t.Fatal("direct launch bypassed paused queue")
	}
	if next, err := app.NextBatchWork(ctx, b.ID); err != nil || next != "" {
		t.Fatal("paused admission", err)
	}
	if _, err = app.Submit(ctx, Submit{BatchID: b.ID, WorkID: w, Key: ID()}, integrationConfig()); err == nil {
		t.Fatal("paused submit allowed")
	}
}
func TestIntegrationExecutionBatchConcurrentAdmissionRestartAndCancel(t *testing.T) {
	_, app, ctx, _, project, _ := alienIntegration(t)
	w1, w2 := batchWork(t, app, ctx, project), batchWork(t, app, ctx, project)
	b := createBatch(t, app, ctx, w1, w2)
	if err := app.ControlExecutionBatch(ctx, b.ID, "start"); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan Run, 8)
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, e := app.Submit(ctx, Submit{BatchID: b.ID, WorkID: w1, Key: "duplicate/" + b.ID}, integrationConfig())
			results <- r
			errs <- e
		}()
	}
	wg.Wait()
	close(results)
	close(errs)
	var runID string
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	for r := range results {
		if runID != "" && runID != r.ID {
			t.Fatal("duplicated run")
		}
		runID = r.ID
	}
	if next, err := app.NextBatchWork(ctx, b.ID); err != nil || next != "" {
		t.Fatal("concurrency not held", err)
	}
	// A fresh repository has no in-memory queue state and recovers the exact run link.
	recreated := &Store{Pool: app.Pool}
	saved, err := recreated.ExecutionBatch(ctx, b.ID)
	if err != nil || saved.Items[0].RunID == nil || *saved.Items[0].RunID != runID {
		t.Fatal("restart lost link", err)
	}
	if err = app.ControlExecutionBatch(ctx, b.ID, "pause"); err != nil {
		t.Fatal(err)
	}
	if err = app.Finish(ctx, runID, "completed", "saved answer", ""); err != nil {
		t.Fatal(err)
	}
	if next, _ := app.NextBatchWork(ctx, b.ID); next != "" {
		t.Fatal("pause admitted after settling")
	}
	if err = app.ControlExecutionBatch(ctx, b.ID, "resume"); err != nil {
		t.Fatal(err)
	}
	if next, _ := app.NextBatchWork(ctx, b.ID); next != w2 {
		t.Fatal("lost ordered pending work")
	}
	run2 := admitBatch(t, app, ctx, b, w2)
	if err = app.ControlExecutionBatch(ctx, b.ID, "cancel-active"); err != nil {
		t.Fatal(err)
	}
	if err = app.ControlExecutionBatch(ctx, b.ID, "cancel-active"); err != nil {
		t.Fatal("cancel redelivery", err)
	}
	r, err := app.Run(ctx, run2.ID)
	if err != nil || r.Status != "cancel_requested" {
		t.Fatal("cancel not durable", err)
	}
	saved, _ = app.ExecutionBatch(ctx, b.ID)
	if saved.Status != "stopped" {
		t.Fatal("queue not stopped")
	}
	if err = app.tx(ctx, func(tx pgx.Tx) error {
		var count int
		if e := tx.QueryRow(ctx, "SELECT count(*) FROM outbox WHERE run_id=$1 AND command='cancel'", run2.ID).Scan(&count); e != nil {
			return e
		}
		if count != 1 {
			t.Fatal("duplicate cancel outbox")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
func TestIntegrationExecutionBatchExpiryFailureAndAuthority(t *testing.T) {
	admin, app, ctx, _, project, _ := alienIntegration(t)
	w1, w2 := batchWork(t, app, ctx, project), batchWork(t, app, ctx, project)
	in := sampleBatch()
	in.Mode = "window"
	in.Hours = 7
	in.WorkIDs = []string{w1, w2}
	b, err := app.CreateExecutionBatch(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if err = app.ControlExecutionBatch(ctx, b.ID, "start"); err != nil {
		t.Fatal(err)
	}
	r := admitBatch(t, app, ctx, b, w1)
	if err = app.Finish(ctx, r.ID, "failed", "", "provider error"); err != nil {
		t.Fatal(err)
	}
	if next, err := app.NextBatchWork(ctx, b.ID); err != nil || next != "" {
		t.Fatal(err)
	}
	saved, _ := app.ExecutionBatch(ctx, b.ID)
	if saved.Status != "paused" {
		t.Fatal("failure did not pause")
	}
	if err = app.ControlExecutionBatch(ctx, b.ID, "resume"); err != nil {
		t.Fatal(err)
	}
	if next, _ := app.NextBatchWork(ctx, b.ID); next != w2 {
		t.Fatal("acknowledged failure keeps pausing")
	}
	if _, err = admin.Pool.Exec(ctx, "UPDATE execution_batches SET deadline_at=now()-interval '1 second' WHERE id=$1", b.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = app.Submit(ctx, Submit{BatchID: b.ID, WorkID: w2, Key: ID()}, integrationConfig()); err == nil {
		t.Fatal("expired admission")
	}
	if next, err := app.NextBatchWork(ctx, b.ID); err != nil || next != "" {
		t.Fatal(err)
	}
	saved, _ = app.ExecutionBatch(ctx, b.ID)
	if saved.Status != "expired" {
		t.Fatal("not expired")
	}
	// Unstarted entries may be explicitly selected into a new queue; old history remains.
	nextBatch := createBatch(t, app, ctx, w2)
	if err = app.ControlExecutionBatch(ctx, nextBatch.ID, "start"); err != nil {
		t.Fatal(err)
	}
	if _, err = admin.Pool.Exec(ctx, "UPDATE organization_memberships SET role='viewer' WHERE organization_id=$1 AND user_id='owner'", OrganizationID(ctx)); err != nil {
		t.Fatal(err)
	}
	if _, err = app.Submit(ctx, Submit{BatchID: nextBatch.ID, WorkID: w2, Key: ID()}, integrationConfig()); err == nil {
		t.Fatal("downgraded creator retained authority")
	}
}
func TestIntegrationExecutionBatchStopAndCompletion(t *testing.T) {
	_, app, ctx, _, project, _ := alienIntegration(t)
	w1, w2 := batchWork(t, app, ctx, project), batchWork(t, app, ctx, project)
	b := createBatch(t, app, ctx, w1, w2)
	if err := app.ControlExecutionBatch(ctx, b.ID, "start"); err != nil {
		t.Fatal(err)
	}
	r := admitBatch(t, app, ctx, b, w1)
	if err := app.ControlExecutionBatch(ctx, b.ID, "stop"); err != nil {
		t.Fatal(err)
	}
	saved, _ := app.Run(ctx, r.ID)
	if saved.Status != "queued" {
		t.Fatal("stop canceled active work")
	}
	if _, err := app.Submit(ctx, Submit{BatchID: b.ID, WorkID: w2, Key: ID()}, integrationConfig()); err == nil {
		t.Fatal("stopped admission")
	}
	b2 := createBatch(t, app, ctx, w2)
	if err := app.ControlExecutionBatch(ctx, b2.ID, "start"); err != nil {
		t.Fatal(err)
	}
	r2 := admitBatch(t, app, ctx, b2, w2)
	if err := app.Finish(ctx, r2.ID, "completed", "done", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := app.NextBatchWork(ctx, b2.ID); err != nil {
		t.Fatal(err)
	}
	complete, _ := app.ExecutionBatch(ctx, b2.ID)
	if complete.Status != "completed" {
		t.Fatal("queue not settled")
	}
	if err := app.ControlExecutionBatch(ctx, b2.ID, "resume"); err == nil {
		t.Fatal("completed queue restarted")
	}
}

func TestIntegrationExecutionBatchEligibilityAndAlienReview(t *testing.T) {
	_, app, ctx, _, project, _ := alienIntegration(t)
	parent := batchWork(t, app, ctx, project)
	childInput := sampleWork()
	childInput.Kind = "subtask"
	childInput.ParentID = parent
	childInput.ProjectID = project
	childInput.Key = ID()
	raw, err := app.CreateWork(ctx, childInput)
	if err != nil {
		t.Fatal(err)
	}
	var child struct{ ID string }
	if err = json.Unmarshal(raw, &child); err != nil {
		t.Fatal(err)
	}
	agent, _, _ := mustAlien(t, app, ctx, project)
	assignment := testAlienTask(agent, project)
	assignment.WorkID = parent
	if _, err = app.CreateAlienTask(ctx, assignment); err != nil {
		t.Fatal(err)
	}
	in := sampleBatch()
	in.WorkIDs = []string{child.ID}
	if _, err = app.CreateExecutionBatch(ctx, in); err == nil {
		t.Fatal("parent Alien handoff duplicated")
	}
	candidates, err := app.BatchCandidates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range candidates {
		if c.ID == parent || c.ID == child.ID {
			t.Fatal("assigned work exposed as eligible")
		}
	}
	fresh := batchWork(t, app, ctx, project)
	b := createBatch(t, app, ctx, fresh)
	candidates, err = app.BatchCandidates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range candidates {
		if c.ID == fresh {
			t.Fatal("reserved work exposed as eligible")
		}
	}
	if err = app.ControlExecutionBatch(ctx, b.ID, "stop"); err != nil {
		t.Fatal(err)
	}
	candidates, err = app.BatchCandidates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range candidates {
		found = found || c.ID == fresh
	}
	if !found {
		t.Fatal("stopped pending work cannot be explicitly reselected")
	}
}
