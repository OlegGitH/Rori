package state

import (
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"sync"
	"sync/atomic"
	"testing"
)

func TestIntegrationProjectSiteAccessIsolationAuditAndRestart(t *testing.T) {
	admin := integrationStore(t)
	parsed, _ := url.Parse(os.Getenv("TEST_DATABASE_URL"))
	parsed.User = url.UserPassword("jarvis", os.Getenv("JARVIS_DB_PASSWORD"))
	app, err := Open(t.Context(), parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	org, other := integrationOrganization(t, admin), integrationOrganization(t, admin)
	ctx, otherCtx := WithActor(WithOrganization(t.Context(), org), "user:owner"), WithOrganization(t.Context(), other)
	title := "Site access test"
	raw, err := app.CreateProject(ctx, ProjectInput{Title: &title})
	if err != nil {
		t.Fatal(err)
	}
	var p struct{ ID string }
	json.Unmarshal(raw, &p)
	initial, err := app.ProjectSiteAccess(ctx, p.ID)
	if err != nil || !initial.RequireAuth || initial.Version != 0 {
		t.Fatal(initial, err)
	}
	for _, id := range []string{p.ID, "unknown"} {
		private, err := app.PublicProjectSiteRequiresAuth(t.Context(), id)
		if err != nil || !private {
			t.Fatal(private, err)
		}
	}
	no := false
	in := ProjectSiteAccessInput{RequireAuth: &no, Version: 0, OperationKey: ID()}
	if _, err = app.UpdateProjectSiteAccess(otherCtx, p.ID, in); !errors.Is(err, ErrNotFound) {
		t.Fatal("cross-org update", err)
	}
	if _, err = app.ProjectSiteAccess(otherCtx, p.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("cross-org read", err)
	}
	changed, err := app.UpdateProjectSiteAccess(ctx, p.ID, in)
	if err != nil || changed.RequireAuth || changed.Version != 1 {
		t.Fatal(changed, err)
	}
	replay, err := app.UpdateProjectSiteAccess(ctx, p.ID, in)
	if err != nil || replay != changed {
		t.Fatal("retry", replay, err)
	}
	in.OperationKey = ID()
	if _, err = app.UpdateProjectSiteAccess(ctx, p.ID, in); !errors.Is(err, ErrConflict) {
		t.Fatal("stale overwrite", err)
	}
	public, err := app.PublicProjectSiteRequiresAuth(t.Context(), p.ID)
	if err != nil || public {
		t.Fatal(public, err)
	}
	recovered, err := Open(t.Context(), parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	defer recovered.Close()
	saved, err := recovered.ProjectSiteAccess(ctx, p.ID)
	if err != nil || saved != changed {
		t.Fatal("persisted", saved, err)
	}
	var count int
	err = admin.Pool.QueryRow(t.Context(), `SELECT count(*) FROM events WHERE organization_id=$1 AND record_id=$2 AND type='project.site_access.changed'`, org, p.ID).Scan(&count)
	if err != nil || count != 1 {
		t.Fatal("duplicate audit", count, err)
	}
	// Competing writers use a locked version check. One must conflict.
	yes := true
	var successes, conflicts atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, e := app.UpdateProjectSiteAccess(ctx, p.ID, ProjectSiteAccessInput{RequireAuth: &yes, Version: 1, OperationKey: ID()})
			if e == nil {
				successes.Add(1)
			} else if errors.Is(e, ErrConflict) {
				conflicts.Add(1)
			} else {
				t.Error(e)
			}
		}()
	}
	wg.Wait()
	if successes.Load() != 1 || conflicts.Load() != 1 {
		t.Fatal(successes.Load(), conflicts.Load())
	}
	private, err := app.PublicProjectSiteRequiresAuth(t.Context(), p.ID)
	if err != nil || !private {
		t.Fatal("disable public", private, err)
	}
	// Public projection cannot expose the site of a suspended organization.
	_, err = admin.Pool.Exec(t.Context(), `UPDATE organizations SET status='suspended' WHERE id=$1`, org)
	if err != nil {
		t.Fatal(err)
	}
	private, err = app.PublicProjectSiteRequiresAuth(t.Context(), p.ID)
	if err != nil || !private {
		t.Fatal("suspension", private, err)
	}
}
