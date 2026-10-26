package state

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"sync"
	"testing"
)

func TestIntegrationProjectScanRecoveryAndIsolation(t *testing.T) {
	admin := integrationStore(t)
	if _, err := admin.Pool.Exec(t.Context(), `GRANT USAGE ON SCHEMA public TO jarvis; GRANT SELECT,INSERT,UPDATE ON ALL TABLES IN SCHEMA public TO jarvis; GRANT USAGE,SELECT ON ALL SEQUENCES IN SCHEMA public TO jarvis; REVOKE UPDATE,DELETE,TRUNCATE ON events,project_scan_reports FROM jarvis`); err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	parsed.User = url.UserPassword("jarvis", os.Getenv("JARVIS_DB_PASSWORD"))
	app, err := Open(t.Context(), parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	org := integrationOrganization(t, admin)
	other := integrationOrganization(t, admin)
	ctx := WithActor(WithOrganization(t.Context(), org), "user:owner")
	otherCtx := WithOrganization(t.Context(), other)
	project := func(ctx context.Context, title string) string {
		raw, err := app.CreateProject(ctx, ProjectInput{Title: &title})
		if err != nil {
			t.Fatal(err)
		}
		var r struct{ ID string }
		if err := json.Unmarshal(raw, &r); err != nil {
			t.Fatal(err)
		}
		return r.ID
	}
	p1, p2, pOther := project(ctx, "scan one"), project(ctx, "scan two"), project(otherCtx, "other tenant")
	cfg := testScanConfig()
	cfg.ProjectIDs = []string{pOther}
	if _, err := app.SaveProjectScanAgent(ctx, "", cfg); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-tenant target %v", err)
	}
	cfg.ProjectIDs = []string{p1}
	id, err := app.SaveProjectScanAgent(ctx, "", cfg)
	if err != nil {
		t.Fatal(err)
	}
	if agents, err := app.ProjectScanAgents(otherCtx); err != nil || len(agents) != 0 {
		t.Fatalf("leaked agents %+v %v", agents, err)
	}
	if err := app.RequestProjectScan(otherCtx, id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-tenant scan %v", err)
	}
	if err := app.RetireProjectScanAgent(otherCtx, id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-tenant remove %v", err)
	}
	if _, err := app.SaveProjectScanAgent(otherCtx, id, cfg); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-tenant edit %v", err)
	}
	if claim, err := app.ClaimProjectScan(ctx); err != nil || claim != nil {
		t.Fatal("paused watcher ran without request", err)
	}
	for i := 0; i < 2; i++ {
		if err := app.RequestProjectScan(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	var mu sync.Mutex
	var claims []*ProjectScanClaim
	var errs []error
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, e := app.ClaimProjectScan(ctx)
			mu.Lock()
			defer mu.Unlock()
			if c != nil {
				claims = append(claims, c)
			}
			if e != nil {
				errs = append(errs, e)
			}
		}()
	}
	wg.Wait()
	if len(errs) > 0 || len(claims) != 1 {
		t.Fatalf("claims %d errors %v", len(claims), errs)
	}
	first := claims[0]
	if _, err := app.ScanProject(ctx, *first, p2); !errors.Is(err, ErrNotFound) {
		t.Fatalf("watcher read an unselected project: %v", err)
	}
	cfg.ProjectIDs = []string{p2}
	if _, err := app.SaveProjectScanAgent(ctx, id, cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Pool.Exec(t.Context(), "UPDATE project_scan_agents SET lease_until=now()-interval '1 second' WHERE id=$1", id); err != nil {
		t.Fatal(err)
	}
	// Recreate the process/store and recover the exact frozen target and scan ID.
	restarted, err := Open(t.Context(), parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	defer restarted.Close()
	recovered, err := restarted.ClaimProjectScan(ctx)
	if err != nil || recovered == nil {
		t.Fatalf("recovery %v", err)
	}
	if recovered.ScanID != first.ScanID || recovered.LeaseToken == first.LeaseToken || len(recovered.ProjectIDs) != 1 || recovered.ProjectIDs[0] != p1 {
		t.Fatalf("lost frozen configuration %+v", recovered)
	}
	if err := app.FinishProjectScan(ctx, *first, nil, ""); err != nil {
		t.Fatal(err)
	}
	if r, _ := app.ProjectScanReports(ctx, id); len(r) != 0 {
		t.Fatal("stale worker finalized scan")
	}
	p, err := restarted.ScanProject(ctx, *recovered, p1)
	if err != nil {
		t.Fatal(err)
	}
	if err := restarted.FinishProjectScan(ctx, *recovered, nil, ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("missing project silently completed: %v", err)
	}
	for i := 0; i < 2; i++ {
		if err := restarted.FinishProjectScan(ctx, *recovered, []ProjectScanObservation{p}, ""); err != nil {
			t.Fatal(err)
		}
	}
	reports, err := app.ProjectScanReports(ctx, id)
	if err != nil || len(reports) != 1 {
		t.Fatalf("reports %+v %v", reports, err)
	}
	if _, err := app.ProjectScanReports(otherCtx, id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-tenant reports %v", err)
	}
	for _, table := range []string{"project_scan_agents", "project_scan_targets", "project_scan_reports"} {
		var enabled, forced bool
		if err := admin.Pool.QueryRow(t.Context(), "SELECT relrowsecurity,relforcerowsecurity FROM pg_class WHERE relname=$1", table).Scan(&enabled, &forced); err != nil || !enabled || !forced {
			t.Fatalf("RLS %s %v", table, err)
		}
	}
	if _, err := admin.Pool.Exec(t.Context(), "UPDATE project_scan_reports SET status='failed' WHERE id=$1", reports[0].ID); err == nil {
		t.Fatal("report was mutable")
	}
	if err := app.RetireProjectScanAgent(ctx, id); err != nil {
		t.Fatal(err)
	}
	if a, _ := app.ProjectScanAgents(ctx); len(a) != 0 {
		t.Fatal("retired agent listed")
	}
	if r, _ := app.ProjectScanReports(ctx, id); len(r) != 1 {
		t.Fatal("removal deleted history")
	}
	var completed, started, requested int
	if err := admin.Pool.QueryRow(t.Context(), `SELECT count(*) FILTER(WHERE type='project_scan.completed'),count(*) FILTER(WHERE type='project_scan.started'),count(*) FILTER(WHERE type='project_scan.requested') FROM events WHERE organization_id=$1`, org).Scan(&completed, &started, &requested); err != nil || completed != 1 || started != 1 || requested != 1 {
		t.Fatalf("duplicate events %d %d %d %v", completed, started, requested, err)
	}
}

func TestIntegrationProjectScanFacts(t *testing.T) {
	s := integrationStore(t)
	ctx := WithOrganization(t.Context(), integrationOrganization(t, s))
	title := "facts"
	raw, err := s.CreateProject(ctx, ProjectInput{Title: &title})
	if err != nil {
		t.Fatal(err)
	}
	var p struct{ ID string }
	_ = json.Unmarshal(raw, &p)
	c := ProjectScanClaim{ProjectScanConfig: testScanConfig()}
	c.ProjectIDs = []string{p.ID}
	if err := s.Pool.QueryRow(ctx, "SELECT now()").Scan(&c.StartedAt); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RecordFinding(ctx, FindingInput{Kind: "threat", Rule: "test", Severity: "high", Title: "Project finding", SubjectType: "project", SubjectID: p.ID, Fingerprint: ID()}); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"tasks", "spend", "security"} {
		c.Kind = kind
		r, err := s.ScanProject(ctx, c, p.ID)
		if err != nil {
			t.Fatal(kind, err)
		}
		if kind == "security" && (r.Findings != 1 || r.Severe != 1 || r.Status != "attention") {
			t.Fatalf("%+v", r)
		}
		if kind != "security" && r.Status != "healthy" {
			t.Fatalf("%+v", r)
		}
	}
	// Saved failures and real usage must produce actionable observations.
	sessionRaw, err := s.CreateSession(ctx, "project scan usage")
	if err != nil {
		t.Fatal(err)
	}
	var session struct{ ID string }
	_ = json.Unmarshal(sessionRaw, &session)
	run, err := s.Submit(ctx, Submit{SessionID: session.ID, ProjectID: p.ID, Message: "scan fixture", Key: ID()}, integrationConfig())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.StartRun(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	completeAttempt(t, ctx, s, run.ID, "manager/00", "", AttemptPlan{ModelRef: "openai::gpt-4.1", EstimatedUSD: 0.1}, 100000, 10000)
	if err := s.Finish(ctx, run.ID, "failed", "", "fixture failure"); err != nil {
		t.Fatal(err)
	}
	c.Kind = "tasks"
	tasks, err := s.ScanProject(ctx, c, p.ID)
	if err != nil || tasks.FailedRuns != 1 || tasks.Status != "attention" {
		t.Fatalf("missed failed task %+v %v", tasks, err)
	}
	c.Kind = "spend"
	c.CostThresholdUSD = 0.01
	spend, err := s.ScanProject(ctx, c, p.ID)
	if err != nil || spend.Tokens != 110000 || spend.CostUSD <= 0.01 || spend.Status != "attention" {
		t.Fatalf("missed spend threshold %+v %v", spend, err)
	}
	// A token report with an unknown model cannot be presented as free usage.
	if _, err := s.Pool.Exec(ctx, "UPDATE job_attempts SET model_ref='custom::unknown' WHERE run_id=$1", run.ID); err != nil {
		t.Fatal(err)
	}
	spend, err = s.ScanProject(ctx, c, p.ID)
	if err != nil || spend.Unpriced != 110000 || spend.Status != "attention" {
		t.Fatalf("unpriced tokens %+v %v", spend, err)
	}
}
