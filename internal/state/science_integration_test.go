package state

import (
	"context"
	"errors"
	"paro/internal/science"
	"sync"
	"testing"
)

func TestIntegrationScienceIsolationImmutabilityAndRecovery(t *testing.T) {
	admin, app, ctx, other, p1, p2 := alienIntegration(t)
	save := func(kind, title, status, key string, data map[string]any) ScienceRecord {
		t.Helper()
		r, e := app.SaveScienceRecord(ctx, p1, "", ScienceInput{Kind: kind, Title: title, Status: status, Data: data, Key: key})
		if e != nil {
			t.Fatal(kind, e)
		}
		return r
	}
	study := save("study", "A001", "active", "study", map[string]any{"question": "Does authority survive?", "problem": "Delegation"})
	h := save("hypothesis", "H001", "draft", "hypothesis", map[string]any{"study": study.ID, "statement": "Origin binding reduces effects", "null_hypothesis": "No reduction", "falsification": "Equal unauthorized effects", "operationalization": "Fixed cases"})
	d := map[string]any{"study": study.ID, "hypothesis": h.ID, "mode": "confirmatory", "question": "Can the fixture reproduce?", "independent_variables": "Policy variant", "dependent_variables": "Unauthorized effects", "controls": "Same cases", "confounders": "Constructed cases", "randomization": "Fixed enumeration", "sample_size": "35 cases", "models": "None", "prompts": "None", "environment": "Local fixture", "tools": "None", "failure_conditions": "Synthetic", "analysis": "Descriptive counts", "exclusion_rules": "None", "stop_conditions": "Finite cases", "expected_outcome": "Deterministic", "falsification": "Replay mismatch", "fixture": "authority-v1", "fixture_failure": "none", "seed": 23.0}
	protocol := save("experiment", "Authority fixture", "ready", "protocol", d)
	if _, e := app.RunScienceFixture(ctx, p1, protocol.ID, ScienceFixtureInput{Version: protocol.Version, Key: "before-lock", Failure: "none"}); !errors.Is(e, ErrConflict) {
		t.Fatal("unlocked confirmatory run", e)
	}
	locked, e := app.ChangeScienceRecord(ctx, p1, protocol.ID, "lock", "lock", protocol.Version)
	if e != nil || locked.MethodHash == nil {
		t.Fatal("lock", e)
	}
	changed := map[string]any{}
	for k, v := range d {
		changed[k] = v
	}
	changed["seed"] = 24.0
	if _, e = app.SaveScienceRecord(ctx, p1, locked.ID, ScienceInput{Kind: locked.Kind, Title: locked.Title, Status: locked.Status, Data: changed, BaseVersion: locked.Version, Key: "mutate"}); !errors.Is(e, ErrConflict) {
		t.Fatal("locked mutation", e)
	}
	input := ScienceFixtureInput{Version: locked.Version, Key: "run", Failure: "none"}
	var group sync.WaitGroup
	results := make(chan ScienceRecord, 5)
	errs := make(chan error, 5)
	for range 5 {
		group.Add(1)
		go func() {
			defer group.Done()
			r, e := app.RunScienceFixture(ctx, p1, locked.ID, input)
			results <- r
			errs <- e
		}()
	}
	group.Wait()
	close(results)
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal("concurrent fixture", e)
		}
	}
	var run ScienceRecord
	for r := range results {
		if run.ID != "" && run.ID != r.ID {
			t.Fatal("duplicate run")
		}
		run = r
	}
	check, e := app.ReplayScienceFixture(ctx, p1, run.ID)
	if e != nil || check["matches"] != true {
		t.Fatal("replay integrity", check, e)
	}
	rows, e := app.ScienceTrials(ctx, p1, run.ID)
	if e != nil || len(rows) != 35 {
		t.Fatal("trials", len(rows), e)
	}
	if _, e = app.ScienceRecord(other, p1, run.ID); !errors.Is(e, ErrNotFound) {
		t.Fatal("foreign read", e)
	}
	if _, e = app.ScienceRecords(other, p1, ScienceFilter{}); !errors.Is(e, ErrNotFound) {
		t.Fatal("foreign list", e)
	}
	if _, e = app.SaveScienceRecord(other, p2, "", ScienceInput{Kind: "question", Title: "Cross reference", Status: "question", Data: map[string]any{"question": "x", "study": study.ID}, Key: "foreign"}); !errors.Is(e, ErrNotFound) {
		t.Fatal("foreign relationship", e)
	}
	note := save("notebook", "Prediction", "recorded", "note", map[string]any{"study": study.ID, "date": "2026-10-18", "question": "What happens?", "did": "Planned", "expected": "No duplicate effects", "next_action": "Run"})
	nd := map[string]any{}
	for k, v := range note.Data {
		nd[k] = v
	}
	nd["expected"] = "Rewritten prediction"
	if _, e = app.SaveScienceRecord(ctx, p1, note.ID, ScienceInput{Kind: note.Kind, Title: note.Title, Status: note.Status, Data: nd, BaseVersion: note.Version, Key: "rewrite"}); !errors.Is(e, ErrConflict) {
		t.Fatal("notebook rewritten", e)
	}
	edge := ScienceRelationInput{Source: study.ID, Target: h.ID, Type: "related_to", Note: "Protocol structure"}
	first, e := app.SaveScienceRelation(ctx, p1, edge)
	if e != nil {
		t.Fatal(e)
	}
	if second, e := app.SaveScienceRelation(ctx, p1, edge); e != nil || first.ID != second.ID {
		t.Fatal("duplicate relation", e)
	}
	if e = app.DeleteScienceRelation(ctx, p1, first.ID); e != nil {
		t.Fatal(e)
	}
	if e = app.DeleteScienceRelation(ctx, p1, first.ID); e != nil {
		t.Fatal("repeat delete", e)
	}
	fresh, e := Open(context.Background(), app.Pool.Config().ConnString())
	if e != nil {
		t.Fatal(e)
	}
	defer fresh.Close()
	saved, e := fresh.ScienceRecord(ctx, p1, note.ID)
	if e != nil || science.Text(saved.Data, "expected") != "No duplicate effects" {
		t.Fatal("process recovery", e)
	}
	var n int
	if e = admin.Pool.QueryRow(ctx, "SELECT count(*) FROM science_records WHERE project_id=$1 AND origin='fixture'", p1).Scan(&n); e != nil || n != 3 {
		t.Fatal("duplicate result/dataset", n, e)
	}
	if e = admin.Pool.QueryRow(ctx, "SELECT count(*) FROM events WHERE record_id=$1 AND type='science.relation.saved'", first.ID).Scan(&n); e != nil || n != 1 {
		t.Fatal("duplicate event", n, e)
	}
	for _, table := range []string{"science_records", "science_versions", "science_relations", "science_trials"} {
		var enabled, forced bool
		if e = admin.Pool.QueryRow(ctx, "SELECT relrowsecurity,relforcerowsecurity FROM pg_class WHERE relname=$1", table).Scan(&enabled, &forced); e != nil || !enabled || !forced {
			t.Fatal("RLS", table, e)
		}
	}
}
