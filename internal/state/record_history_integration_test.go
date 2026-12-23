package state

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func historyIDs(t *testing.T, page RecordPage) []string {
	t.Helper()
	ids := []string{}
	for _, raw := range page.Items {
		var r struct {
			ID json.RawMessage `json:"id"`
		}
		if err := json.Unmarshal(raw, &r); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, string(r.ID))
	}
	return ids
}

func TestIntegrationHistoryBeyond100StableTiesAndScope(t *testing.T) {
	admin, app, ctx, other, project, _ := alienIntegration(t)
	prefix := "history-" + ID()
	at := time.Now().UTC().Add(-24 * time.Hour).Truncate(time.Microsecond)
	_, err := admin.Pool.Exec(t.Context(), `INSERT INTO projects(id,organization_id,owner_id,title,created_at,updated_at) SELECT md5($1||g::text),$2,'owner',$1||g::text,$3,$3 FROM generate_series(1,205) g`, prefix, OrganizationID(ctx), at)
	if err != nil {
		t.Fatal(err)
	}
	f := Filter{Limit: 100, Query: prefix}
	first, err := app.RecordHistory(ctx, "projects", f, "")
	if err != nil || len(first.Items) != 100 || !first.HasMore {
		t.Fatalf("first %d %v", len(first.Items), err)
	}
	// A newer insert cannot push rows onto a later page in the existing traversal.
	title := prefix + "-new"
	if _, err = app.CreateProject(ctx, ProjectInput{Title: &title}); err != nil {
		t.Fatal(err)
	}
	second, err := app.RecordHistory(ctx, "projects", f, first.NextCursor)
	if err != nil || len(second.Items) != 100 {
		t.Fatalf("second %d %v", len(second.Items), err)
	}
	third, err := app.RecordHistory(ctx, "projects", f, second.NextCursor)
	if err != nil || len(third.Items) != 5 || third.HasMore || third.NextCursor != "" {
		t.Fatalf("third %+v %v", third, err)
	}
	seen := map[string]bool{}
	for _, p := range []RecordPage{first, second, third} {
		if !p.AsOf.Equal(first.AsOf) {
			t.Fatal("boundary changed")
		}
		for _, id := range historyIDs(t, p) {
			if seen[id] {
				t.Fatal("duplicate ID across pages")
			}
			seen[id] = true
		}
	}
	if len(seen) != 205 {
		t.Fatal("missing records")
	}
	back, err := app.RecordHistory(ctx, "projects", f, first.StartCursor)
	if err != nil || !back.AsOf.Equal(first.AsOf) || string(back.Items[0]) != string(first.Items[0]) {
		t.Fatal("returning to first page lost boundary", err)
	}
	repeat, err := app.RecordHistory(ctx, "projects", f, first.NextCursor)
	if err != nil || string(repeat.Items[0]) != string(second.Items[0]) {
		t.Fatal("redelivery changed page", err)
	}
	if _, err = app.RecordHistory(other, "projects", f, first.NextCursor); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign cursor accepted", err)
	}
	foreign, err := app.RecordHistory(other, "projects", f, "")
	if err != nil || len(foreign.Items) != 0 {
		t.Fatal("foreign records visible", err)
	}
	f.Query = "changed"
	if _, err = app.RecordHistory(ctx, "projects", f, first.NextCursor); !errors.Is(err, ErrInvalid) {
		t.Fatal("cursor accepted changed filters", err)
	}
	// Every supported project relationship and projection must remain valid SQL.
	for resource := range historyResources {
		if _, err := app.RecordHistory(ctx, resource, Filter{Limit: 1, ProjectID: project}, ""); err != nil {
			t.Fatalf("project filter %s: %v", resource, err)
		}
	}
}

func TestIntegrationHistoryNumericEventsAndLiteralSearch(t *testing.T) {
	admin, app, ctx, other, _, foreignProject := alienIntegration(t)
	prefix := "events-" + ID()
	_, err := admin.Pool.Exec(t.Context(), `INSERT INTO events(id,organization_id,actor,type,record_id,outcome,created_at) OVERRIDING SYSTEM VALUE SELECT $3::bigint+g,$1,'test',$2,$2,'succeeded',now()-interval '1 day' FROM generate_series(1,205) g`, OrganizationID(ctx), prefix, time.Now().UnixNano())
	if err != nil {
		t.Fatal(err)
	}
	f := Filter{Limit: 31, Query: prefix}
	cursor := ""
	seen := map[string]bool{}
	for count := 0; count < 10; count++ {
		p, err := app.RecordHistory(ctx, "events", f, cursor)
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range historyIDs(t, p) {
			if seen[id] {
				t.Fatal("duplicated numeric ID")
			}
			seen[id] = true
		}
		if !p.HasMore {
			break
		}
		cursor = p.NextCursor
	}
	if len(seen) != 205 {
		t.Fatalf("got %d events", len(seen))
	}
	if _, err := app.RecordHistory(ctx, "events", Filter{ProjectID: foreignProject}, ""); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign project scope visible", err)
	}
	p, err := app.RecordHistory(other, "events", f, "")
	if err != nil || len(p.Items) != 0 {
		t.Fatal("event scope leaked", err)
	}
	p, err = app.RecordHistory(ctx, "events", Filter{Query: "%' OR true --"}, "")
	if err != nil || len(p.Items) != 0 {
		t.Fatal("search was not literal", err)
	}
	// Bad parameters fail before any database call, without broad table access.
	for _, resource := range []string{"provider_credentials", "organizations", "events; DROP TABLE users"} {
		if _, err := app.RecordHistory(ctx, resource, Filter{}, ""); !errors.Is(err, ErrInvalid) {
			t.Fatal(resource, err)
		}
	}
	cancel, cancelFn := context.WithCancel(ctx)
	cancelFn()
	if _, err := app.RecordHistory(cancel, "projects", Filter{}, ""); err == nil {
		t.Fatal("ignored cancellation")
	}
}

func TestIntegrationHistoryWorkStatusMatchesVisibleStatus(t *testing.T) {
	_, app, ctx, other, project, _ := alienIntegration(t)
	in := sampleWork()
	in.Title = "history-status-" + ID()
	in.ProjectID = project
	raw, err := app.CreateWork(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	var saved struct{ ID string }
	if err = json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	f := Filter{Query: in.Title, Status: "saved", Limit: 1}
	page, err := app.RecordHistory(ctx, "work_items", f, "")
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("saved work was hidden by its visible status: %+v %v", page, err)
	}
	run, err := app.Submit(ctx, Submit{WorkID: saved.ID, Key: ID()}, integrationConfig())
	if err != nil {
		t.Fatal(err)
	}
	f.Status = run.Status
	page, err = app.RecordHistory(ctx, "work_items", f, "")
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("linked execution status did not match: %+v %v", page, err)
	}
	f.Status = "saved"
	page, err = app.RecordHistory(ctx, "work_items", f, "")
	if err != nil || len(page.Items) != 0 {
		t.Fatal("linked work still matched saved status", err)
	}
	f.Status = run.Status
	page, err = app.RecordHistory(other, "work_items", f, "")
	if err != nil || len(page.Items) != 0 {
		t.Fatal("work status filter leaked another organization", err)
	}
}
