package state

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"paro/internal/science"
	"strings"
	"testing"
	"time"
)

func TestIntegrationScienceMeasuredPersistenceProtocolAndIntegrity(t *testing.T) {
	_, app, ctx, other, project, _ := alienIntegration(t)
	study, e := app.SaveScienceRecord(ctx, project, "", ScienceInput{Kind: "study", Title: "Process checkpoint study", Status: "active", Key: "study", Data: map[string]any{"question": "Does checkpointing prevent duplicate local effects?", "problem": "Process death"}})
	if e != nil {
		t.Fatal(e)
	}
	hypothesis, e := app.SaveScienceRecord(ctx, project, "", ScienceInput{Kind: "hypothesis", Title: "Atomic checkpoint hypothesis", Status: "draft", Key: "hypothesis", Data: map[string]any{"study": study.ID, "statement": "Checkpoint prevents duplicate effect", "null_hypothesis": "No difference", "falsification": "Observed duplicates with checkpoint", "operationalization": "Terminate and restart a child"}})
	if e != nil {
		t.Fatal(e)
	}
	protocol, e := app.SaveScienceRecord(ctx, project, "", ScienceInput{Kind: "experiment", Title: "Owned child process recovery", Status: "draft", Origin: "user", Key: "protocol", Data: map[string]any{"study": study.ID, "hypothesis": hypothesis.ID, "independent_variables": "Worker condition and termination boundary", "dependent_variables": "Observed file effect count", "falsification": "Checkpoint worker duplicates an effect", "mode": "exploratory", "question": "Does a saved atomic operation checkpoint prevent repeating a toy file effect after process death?"}})
	if e != nil {
		t.Fatal(e)
	}
	calls := 0
	execute := func(context.Context) (science.EmpiricalResult, error) {
		calls++
		out := science.EmpiricalResult{BinarySHA256: strings.Repeat("0", 64), Suite: science.EmpiricalSuite, Environment: "measured test executor", StartedAt: time.Now().UTC(), CompletedAt: time.Now().UTC(), Limitations: science.EmpiricalLimitations, Trials: []science.Trial{}}
		for i := 0; i < 4; i++ {
			ms := 1.0
			out.Trials = append(out.Trials, science.Trial{TrialID: "trial", LatencyMS: &ms, Output: map[string]any{"observed_effects": 1}})
		}
		out.Hash = science.EmpiricalHash(out)
		return out, nil
	}
	in := ScienceFixtureInput{Version: 1, Key: "measurement"}
	run, e := app.RunScienceMeasurement(ctx, project, protocol.ID, in, execute)
	if e != nil {
		t.Fatal(e)
	}
	again, e := app.RunScienceMeasurement(ctx, project, protocol.ID, in, execute)
	if e != nil || again.ID != run.ID || calls != 1 {
		t.Fatal("saved measurement reexecuted", e, calls)
	}
	check, e := app.VerifyScienceMeasurement(ctx, project, run.ID)
	if e != nil || check["matches"] != true {
		t.Fatal("artifact failed integrity", check, e)
	}
	if _, e = app.ScienceRecord(other, project, run.ID); !errors.Is(e, ErrNotFound) {
		t.Fatal("cross tenant measurement", e)
	}
	if _, e = app.SaveScienceRecord(ctx, project, "", ScienceInput{Kind: "experiment_run", Title: "Faked measurement", Status: "completed", Key: "fake", Data: run.Data}); !errors.Is(e, ErrInvalid) {
		t.Fatal("client forged measurement provenance", e)
	}
	if e = app.tx(ctx, func(tx pgx.Tx) error {
		_, e := tx.Exec(ctx, `UPDATE science_records SET data='{}' WHERE id=$1`, run.ID)
		return e
	}); e == nil {
		t.Fatal("mutable measured record")
	}
	in.Version = 999
	in.Key = "stale"
	if _, e = app.RunScienceMeasurement(ctx, project, protocol.ID, in, execute); !errors.Is(e, ErrConflict) {
		t.Fatal("stale protocol accepted", e)
	}
}
