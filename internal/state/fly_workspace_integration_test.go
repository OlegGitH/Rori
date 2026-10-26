package state

import (
	"errors"
	"sync"
	"testing"
)

func TestIntegrationFlyWorkspaceIsolationReplayAndPersistence(t *testing.T) {
	admin, app, ctx, other, p1, p2 := alienIntegration(t)
	initial, err := app.FlyWorkspace(ctx, p1)
	if err != nil || initial.Version != 0 || len(initial.Ideas) != 0 || initial.Ideas == nil {
		t.Fatal("seeded examples into private data", initial, err)
	}
	if _, err = app.FlyWorkspace(other, p1); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign read", err)
	}
	input := flyTestInput()
	saved, err := app.SaveFlyWorkspace(ctx, p1, input)
	if err != nil || saved.Version != 1 || saved.Ref == "" || saved.UpdatedBy != "user:owner" {
		t.Fatal(saved, err)
	}
	again, err := app.SaveFlyWorkspace(ctx, p1, input)
	if err != nil || again.RevisionID != saved.RevisionID || again.Version != 1 {
		t.Fatal("duplicate revision", again, err)
	}
	changed := flyTestInput()
	changed.Ideas[0].Title = "Changed with same key"
	if _, err = app.SaveFlyWorkspace(ctx, p1, changed); !errors.Is(err, ErrConflict) {
		t.Fatal("idempotency reused", err)
	}
	if _, err = app.SaveFlyWorkspace(other, p1, input); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign write", err)
	}
	// The same operation key in another organization's own project is independent.
	if own, err := app.SaveFlyWorkspace(other, p2, input); err != nil || own.RevisionID == saved.RevisionID {
		t.Fatal("scoped key", own, err)
	}
	url := app.Pool.Config().ConnString()
	replacement, err := Open(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	defer replacement.Close()
	recovered, err := replacement.FlyWorkspace(ctx, p1)
	if err != nil || recovered.Version != 1 || recovered.Ideas[0].Title != input.Ideas[0].Title {
		t.Fatal("recreated process lost data", recovered, err)
	}
	var records, events int
	if err = admin.Pool.QueryRow(ctx, "SELECT count(*) FROM fly_workspace_versions WHERE project_id=$1", p1).Scan(&records); err != nil {
		t.Fatal(err)
	}
	if err = admin.Pool.QueryRow(ctx, "SELECT count(*) FROM events WHERE type='fly.workspace.saved' AND data->>'project_id'=$1", p1).Scan(&events); err != nil || records != 1 || events != 1 {
		t.Fatal("non-atomic/duplicate audit", records, events, err)
	}
	if _, err = admin.Pool.Exec(ctx, "UPDATE fly_workspace_versions SET ideas='[]' WHERE project_id=$1", p1); err == nil {
		t.Fatal("history mutation accepted")
	}
	var forced bool
	if err = admin.Pool.QueryRow(ctx, "SELECT relrowsecurity AND relforcerowsecurity FROM pg_class WHERE relname='fly_workspace_versions'").Scan(&forced); err != nil || !forced {
		t.Fatal("RLS", err)
	}
}
func TestIntegrationFlyWorkspaceConcurrentCASAndHistoricalReplay(t *testing.T) {
	_, app, ctx, _, p, _ := alienIntegration(t)
	input := flyTestInput()
	first, err := app.SaveFlyWorkspace(ctx, p, input)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			next := flyTestInput()
			next.BaseVersion = first.Version
			next.Key = ID()
			next.Ideas[0].Title = next.Key
			_, e := app.SaveFlyWorkspace(ctx, p, next)
			errs <- e
		}()
	}
	wg.Wait()
	close(errs)
	success, conflict := 0, 0
	for e := range errs {
		if e == nil {
			success++
		} else if errors.Is(e, ErrConflict) {
			conflict++
		} else {
			t.Fatal(e)
		}
	}
	if success != 1 || conflict != 1 {
		t.Fatal(success, conflict)
	}
	replay, err := app.SaveFlyWorkspace(ctx, p, input)
	if err != nil || replay.Version != 1 || replay.RevisionID != first.RevisionID {
		t.Fatal("lost-ack replay changed original", replay, err)
	}
	current, err := app.FlyWorkspace(ctx, p)
	if err != nil || current.Version != 2 {
		t.Fatal(current, err)
	}
}
